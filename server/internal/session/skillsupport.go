package session

// Support casts on characters (round 785): the heals a row's 'efr'
// spreads (the party heal, the chain heal), the cures, and the
// resurrection. READ from SR_GameServer.exe (Skill_ApplyEffectsAndNotify
// 0x593f50 and its callees); docs/protocol/skill_support.md.

import (
	"context"
	"log/slog"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// charTarget is one character a support cast lands on, with its share.
type charTarget struct {
	e     world.Entity
	share int
}

// supportTargets is the cast's character vector: the named target (or the
// caster) first, then what the row's 'efr' collector adds over characters
// (READ, docs/protocol/skill_targets.md): kind 5 the caster's party within
// v2 (3-D, no radius terms; the caster when v5 & 1), kind 6 a chain from the
// primary (the party when v5 is 4 or 5, else the PCs v5's bits allow), kinds
// 1/2 the PCs within casterBC + v2 + tBC of the caster / the primary. dead
// lets the dead in (a 'resu' row's party collector, READ).
func supportTargets(hub *world.Hub, parties *party.Hub, row *refdata.Skill, caster world.Entity, named *world.Entity, dead bool) []charTarget {
	var out []charTarget
	primary := caster
	if named != nil {
		primary = *named
	}
	v, ok := efrRun(row)
	if !ok {
		if named != nil {
			return []charTarget{{e: *named, share: 100}}
		}
		return []charTarget{{e: caster, share: 100}}
	}
	kind, radius, maxN, falloff, flags := int(v[1]), float64(v[2]), int(v[3]), int(v[4]), uint32(v[5])
	if isMarch(row) {
		radius += float64(songRangeBonus(caster.CharacterID, row))
	}
	if kind != 5 && kind != 6 && (flags == 4 || flags == 5) {
		kind = 5
	}
	alive := func(e world.Entity) bool {
		return e.Life == world.LifeAlive || (dead && e.Life == world.LifeDead)
	}
	inParty := map[int64]bool{}
	if parties != nil {
		if p, in := parties.Get(caster.CharacterID); in {
			for _, m := range p.Members {
				inParty[m.CharacterID] = true
			}
		}
	}
	allowed := func(e world.Entity) bool {
		if e.CharacterID == caster.CharacterID {
			return flags&efrSelf != 0
		}
		if inParty[e.CharacterID] {
			return flags&efrParty != 0
		}
		return flags&efrOthers != 0
	}
	var cands []world.Entity
	for _, e := range hub.EntitiesInZone(caster.Zone) {
		if !alive(e) || e.CharacterID == primary.CharacterID {
			continue
		}
		switch {
		case kind == 5 || (kind == 6 && (flags == 4 || flags == 5)):
			if e.CharacterID == caster.CharacterID {
				if flags&efrSelf == 0 {
					continue
				}
			} else if !inParty[e.CharacterID] {
				continue
			}
		default:
			if !allowed(e) {
				continue
			}
		}
		cands = append(cands, e)
	}
	sort.Slice(cands, func(i, j int) bool {
		di, dj := dist3(cands[i].Pos, primary.Pos), dist3(cands[j].Pos, primary.Pos)
		if di != dj {
			return di < dj
		}
		return cands[i].CharacterID < cands[j].CharacterID
	})
	if named != nil || kind != 5 || flags&efrSelf != 0 {
		out = append(out, charTarget{e: primary, share: 100})
	}
	full := func() bool { return maxN != 0 && len(out) >= maxN }
	shares := newEfrShares(falloff)
	bc := float64(combat.PlayerBCRadius)
	switch kind {
	case 5:
		// No cap and no falloff (0x58bef0, READ).
		for _, e := range cands {
			if dist3(e.Pos, caster.Pos) <= radius {
				out = append(out, charTarget{e: e, share: 100})
			}
		}
	case 6:
		r := math.Min(radius*float64(maxN+1), efrChainCap)
		var pool []world.Entity
		for _, e := range cands {
			if dist3(e.Pos, caster.Pos) <= r {
				pool = append(pool, e)
			}
		}
		for n := 0; n < maxN-1 && len(pool) > 0; n++ {
			best, bestD := -1, 10000.0
			for i, e := range pool {
				if d := dist3(e.Pos, primary.Pos); d <= radius && d < bestD {
					best, bestD = i, d
				}
			}
			if best < 0 {
				break
			}
			out = append(out, charTarget{e: pool[best], share: shares.take()})
			pool = append(pool[:best], pool[best+1:]...)
		}
	case 1, 2:
		centre := caster.Pos
		if kind == 2 {
			centre = primary.Pos
		}
		for _, e := range cands {
			if full() {
				break
			}
			if dist3(e.Pos, centre) <= bc+radius+bc {
				out = append(out, charTarget{e: e, share: shares.take()})
			}
		}
	}
	return out
}

// healAmounts is one target's heal from a row's 'heal' (heal.md's flat form
// with the percent terms, FUN_005a0850 / 0x59431b..0x594438, READ): v0 +
// trunc(MaxHP x v1/100) and v2 + trunc(MaxMP x v3/100), a chain's v0 and v2
// scaled by the target's share, then x (1 + p170/100) and (1 + p171/100).
func healAmounts(ctx context.Context, d combatDeps, row *refdata.Skill, t charTarget, chain bool, bonus healBonus) (hp, mp int) {
	c, err := d.chars.GetByID(ctx, t.e.CharacterID)
	if err != nil || c == nil {
		return 0, 0
	}
	r := row.Runs()
	v := func(i int) int { return int(r.Value("heal", i)) }
	v0, v2 := v(0), v(2)
	if chain && t.share < 100 {
		v0 = int(math.Round(float64(v0) * float64(t.share) / 100))
		v2 = int(math.Round(float64(v2) * float64(t.share) / 100))
	}
	hp = v0 + c.MaxHP()*(v(1)+bonus.pct)/100
	mp = v2 + c.MaxMP()*(v(3)+bonus.pct)/100
	if tot, ok := buffTotal(c.ID, buff.ParamHealHP); ok {
		hp = int(float64(hp) * (1 + tot.Apply(0)/100))
	}
	if tot, ok := buffTotal(c.ID, buff.ParamHealMP); ok {
		mp = int(float64(mp) * (1 + tot.Apply(0)/100))
	}
	return hp + bonus.hp, mp + bonus.mp
}

// Instant heals use the raw parameters when available. The precomputed
// columns are a fallback for exports without a heal run.
func instantHeal(row *refdata.Skill) bool {
	if row == nil || row.ActionKind != 0 || !row.HasParams() {
		return false
	}
	r := row.Runs()
	return r.Has("heal") && !r.Has("resu")
}

// applySupport returns the caster's HP when healed or -1 otherwise.
func applySupport(ctx context.Context, d combatDeps, characterID int64, row *refdata.Skill, named *world.Entity) int {
	if row == nil || !row.HasParams() {
		return -1
	}

	caster, ok := d.hub.EntityByCharacterID(characterID)
	if !ok {
		return -1
	}
	heals := instantHeal(row)
	cure, cures := cureRuleOf(row)
	if !heals && !cures {
		return -1
	}
	v, spread := efrRun(row)
	chain := spread && v[1] == 6
	// A Cleric's untargeted division heal picks its primary first.
	// Chinese chains also carry eshp, but keep the chosen primary.
	if heals && chain && named == nil && row.Runs().Has("eshp") && (v[5] == 4 || v[5] == 5) {
		primary := lowestPartyHP(ctx, d, caster, float64(v[2]), v[5]&efrSelf != 0)
		if primary.CharacterID == 0 {
			return -1
		}
		named = &primary
	}
	targets := supportTargets(d.hub, d.parties, row, caster, named, false)
	bonus := casterHealing(ctx, d, characterID, row)
	casterHP := -1
	for _, t := range targets {
		if heals {
			hp, mp := healAmounts(ctx, d, row, t, chain, bonus)
			if got := healCharacter(ctx, d.hub, d.chars, d.eq, d.items, d.skills, d.mp, t.e, hp, mp); got >= 0 && t.e.CharacterID == characterID {
				casterHP = got
			}
		}
		if cures {
			statusFX.cureCharacter(d.hub, t.e.CharacterID, cure)
		}
	}
	return casterHP
}

// cureRuleOf is a row's 'curl'/'curt'/'rcur' runs.
func cureRuleOf(row *refdata.Skill) (statuseffect.CureRule, bool) {
	if row == nil || !row.HasParams() {
		return statuseffect.CureRule{}, false
	}
	r := row.Runs()
	var c statuseffect.CureRule
	if v, ok := r.Values("curl"); ok && len(v) >= 3 {
		c.HasCurl, c.CurlMask, c.CurlChance, c.CurlLevel = true, uint32(v[0]), uint32(v[1]), uint32(v[2])
	}
	if v, ok := r.Values("curt"); ok && len(v) >= 2 {
		c.HasCurt, c.CurtMask, c.CurtStrength = true, uint32(v[0]), uint32(v[1])
	}
	if v, ok := r.Values("rcur"); ok && len(v) >= 1 {
		c.Rcur = int(v[0])
	}
	return c, c.HasCurl || c.HasCurt
}

// cureCharacter applies a cure to a character's states and tells its view
// when the mask changed (0x4a5c60 notifies, INFERRED the state broadcast).
func (s *statusRuntime) cureCharacter(hub *world.Hub, id int64, rule statuseffect.CureRule) {
	s.mu.Lock()
	h := s.pcs[id]
	if h == nil {
		s.mu.Unlock()
		return
	}
	before := h.Mask()
	h.Cure(rule, s.ms(time.Now()), func(chance int) bool {
		damageRollMu.Lock()
		defer damageRollMu.Unlock()
		return combat.RollChance(chance, damageRollNG)
	}, func(c []int) {
		damageRollMu.Lock()
		defer damageRollMu.Unlock()
		// A nil source is the tests' fixed dice (combat.RollChance's own
		// convention): the candidates keep their slot order.
		if damageRollNG == nil {
			return
		}
		rand.New(rand.NewSource(damageRollNG.Int63())).Shuffle(len(c), func(i, j int) { c[i], c[j] = c[j], c[i] })
	})
	msg := characterStatus(id, h)
	d, st := s.sdeps, s.stats
	s.mu.Unlock()
	if msg.Mask != before {
		broadcastStatus(hub, "", msg)
		if (before&^msg.Mask)&statMovingStates != 0 {
			d.hub = hub
			pushStats(context.Background(), d, st, id)
		}
	}
}

// rowHasResu reports whether a row resurrects ('resu', +0x330).
func rowHasResu(row *refdata.Skill) bool {
	return row != nil && row.HasParams() && row.Runs().Has("resu")
}

// THE RESURRECTION (READ 0x5946c1..0x5949b8; trs_wait_response 0x46c8e0 /
// 0x46cb30): a dead PC of level <= resu[0] is OFFERED a revive -- 0x3080
// {u8 kind (4, or 8 when the row has 'rmut'), u32 the caster's uid} -- and
// on its "yes" (a non-zero u8 on 0x3080, while it is still dead) it is
// revived where it lies with hp = v0 + trunc(MaxHP x v1/100), mp = v2 +
// trunc(MaxMP x v3/100) (the row's 'heal'), and ceil(the EXP its death took x
// resu[1]/100) back. Round 874: that EXP is given back now -- read from the
// death's record when the offer is made (s:0x59483c, pc+0x1ce0 into the
// transaction's +0x34) and added after Revive(1) through GainExpAndLevel
// (trs_wait_response::vslot_002 s:0x46cb30, returnExp), so a level the death
// took comes back with it; the halving under the PK state 2 (s:0x594824) is
// n/a (no murderers here). The offer waits 30 s (the transaction's timeout,
// party invitations' 0xb45b48, INFERRED the same box).
//
// Round 785 review: an offer lives until its answer, its 30 s, the target's
// revive by any path, or its logout -- whichever comes first -- and an
// expired one is absent. The 0x3080 answer is the party invitation's first
// (handlePartyAnswer; a leftover offer must never take an answer meant
// for an invitation).

// resurrectOfferTimeout is how long an offer waits for its answer.
const resurrectOfferTimeout = 30 * time.Second

type resurrectOffer struct {
	mutation *refdata.Skill
	casterID int64
	row      *refdata.Skill
	expires  time.Time
	seq      uint64
	// exp is the EXP the revive gives back, fixed at the offer (round 874).
	exp int64
}

var resurrectOffers = struct {
	sync.Mutex
	seq uint64
	m   map[int64]resurrectOffer
}{m: map[int64]resurrectOffer{}}

// dropResurrectOffer forgets the offer pending for characterID, if any (its
// revive by another path, its logout).
func dropResurrectOffer(characterID int64) {
	resurrectOffers.Lock()
	delete(resurrectOffers.m, characterID)
	resurrectOffers.Unlock()
}

// offerResurrection sends target the offer; false when the row's level cap
// refuses the target.
func offerResurrection(ctx context.Context, chars character.Store, refs SkillRefStore, casterID int64, row *refdata.Skill, target world.Entity) bool {
	c, err := chars.GetByID(ctx, target.CharacterID)
	if err != nil || c == nil || target.Session == nil {
		return false
	}
	if cap := int(row.Runs().Value("resu", 0)); cap > 0 && c.Level > cap {
		return false
	}
	kind := byte(4)
	var mutation *refdata.Skill
	if row.Runs().Has("rmut") {
		kind = 8
		mutation = resurrectionMutation(ctx, refs, row)
	}
	resurrectOffers.Lock()
	// An answer carries no skill or sender. Keep the first pending
	// question or a second cast could silently change its type (0x46f420).
	if old, ok := resurrectOffers.m[target.CharacterID]; ok && time.Now().Before(old.expires) {
		resurrectOffers.Unlock()
		return true
	}
	resurrectOffers.seq++
	seq, id := resurrectOffers.seq, target.CharacterID
	exp := resurrectionExp(deathLossOf(id), int(row.Runs().Value("resu", 1)))
	resurrectOffers.m[id] = resurrectOffer{casterID: casterID, row: row, mutation: mutation, expires: time.Now().Add(resurrectOfferTimeout), seq: seq, exp: exp}
	resurrectOffers.Unlock()
	// The timeout frees the entry (a newer offer is left alone).
	time.AfterFunc(resurrectOfferTimeout, func() {
		resurrectOffers.Lock()
		if o, ok := resurrectOffers.m[id]; ok && o.seq == seq {
			delete(resurrectOffers.m, id)
		}
		resurrectOffers.Unlock()
	})
	data := []byte{kind, byte(casterID), byte(casterID >> 8), byte(casterID >> 16), byte(casterID >> 24)}
	_ = target.Session.Send(&proto.Packet{Opcode: party.OpInvitation, Data: data})
	return true
}

// resurrectAnswerAccepts reads the offer box's answer (round 874): the
// original client sends 0x3080 {01, result} -- 1 from the box's OK, 0 from
// its Cancel (READ c:0x798101) -- and the server's transaction reads the
// result after the 01 (trs_wait_response::vslot_002 s:0x46cb30, `bVar1 !=
// 0`). Until round 874 OpenSRO took the first byte alone, so a "no" ({01,
// 00}) revived. A one-byte answer (a client before round 874 had no box) is
// read as before.
func resurrectAnswerAccepts(data []byte, first bool) bool {
	if len(data) >= 2 {
		return data[0] == 1 && data[1] != 0
	}
	return first
}

// takeResurrection answers a pending offer to the session's character: it
// reports whether there was one (the 0x3080 answer belongs to it). An
// expired offer is no offer (round 785 review). A "yes" revives.
func takeResurrection(ctx context.Context, sess *gateway.Session, characterID int64, accept bool) bool {
	resurrectOffers.Lock()
	o, ok := resurrectOffers.m[characterID]
	if ok {
		delete(resurrectOffers.m, characterID)
	}
	resurrectOffers.Unlock()
	if !ok || time.Now().After(o.expires) {
		return false
	}
	if !accept {
		return true
	}
	d, have := skillDeps()
	if !have {
		return true
	}
	// Round 873: the hub the dead character is in (a layer's, inside an
	// instanced world); the deps' is the open world's.
	hub := d.hub.For(sess)
	c, mpNow, err := reviveWith(ctx, d.chars, d.mp, hub, characterID, false)
	if err != nil || c == nil {
		return true
	}
	noteDeathLoss(characterID, 0) // Revive clears the record (s:0x4df2e8)
	// The EXP back (round 874): GainExpAndLevel after Revive(1), before the
	// row's heal, as vslot_002 does.
	ret, err := returnExp(ctx, d.chars, hub, d.mp, characterID, o.exp)
	if err != nil {
		slog.Warn("resurrection: the EXP was not given back", "character_id", characterID, "exp", o.exp, "err", err)
	}
	if ret.levelUp != nil {
		if fresh, err := d.chars.GetByID(ctx, characterID); err == nil {
			c = fresh
		}
		if d.mp != nil {
			mpNow = d.mp.Current(characterID, c.MaxMP())
		}
	}
	// The row's own amounts on top of Revive(1)'s, through ApplyHPMPDelta
	// (flag 8, READ); the pools clamp at their maxima.
	r := o.row.Runs()
	v := func(i int) int { return int(r.Value("heal", i)) }
	if hp := v(0) + c.MaxHP()*v(1)/100; hp > 0 {
		if h, err := d.chars.Heal(ctx, characterID, hp, c.MaxHP()); err == nil {
			c.HP = h
		}
	}
	if mp := v(2) + c.MaxMP()*v(3)/100; mp > 0 && d.mp != nil {
		mpNow = d.mp.Restore(characterID, c.MaxMP(), mp)
	}
	_ = sendRevived(ctx, sess, c, mpNow, RegenDeps{Equipment: d.eq, Items: d.items, Skills: d.skills, Mana: d.mp})
	tellExpReturned(sess, hub, characterID, ret)
	if o.mutation != nil {
		// The answer applies the linked skill to the revived player's
		// own book after the heal (0x46cd02..0x46cd37).
		l := buffLock(characterID)
		l.Lock()
		if e, ok := hub.EntityByCharacterID(characterID); ok && e.Session == sess && e.Life == world.LifeAlive {
			zone := zoneOf(hub, characterID)
			if startCasterBuffLocked(zone, o.mutation, characterID, time.Now()) == startDone {
				// The revived player never requested a cast. Send only the
				// activation (ACT_S and sound) after the token carrying ACT_L.
				// Late observers get just the continuing aura.
				sendCast(zone, SkillCast{CasterID: characterID, CasterKind: OwnerCharacter, SkillID: o.mutation.ID,
					CastID: nextCastID(), Phase: CastPhaseAct, TargetType: TargetNone})
			}
		}
		l.Unlock()
	}
	return true
}
