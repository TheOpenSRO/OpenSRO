package session

// Periodic records (round 785): a timed record whose row carries 'puls'
// (+0x384 value[0], the interval in ms) acts every interval while it runs
// (SkillAction_Buff's sub-state 2, 0x5830b0, READ; the decompiled lines
// ~845 and ~1095..1165 of the RE box's sab.c):
//
//   - a HEAL OVER TIME (a row with 'heal' and no 'eshp'): FUN_005a09f0
//     computes the amounts once at the engage -- hp = v0 + trunc(MaxHP x
//     v1/100), mp = v2 + trunc(MaxMP x v3/100), each scaled by the owner's
//     p170/p171, plus the 'mwhh'/'mwmh' terms -- and every interval
//     ApplyHPMPDelta(owner, hp, mp, 0x40) heals the owner;
//   - a LINKED BLOW (a row with 'lnks' and 'att' -- the Warlock's damage
//     over time): every interval the caster's link resolves a full blow of
//     the row's 'att' and 'mc' on the linked object, its states rolled again
//     (Combat_ResolveDamage, FUN_0059b220, Combat_ApplyActionEffects); the
//     link ends when 'lnks' value[1] is set and the caster is farther.
//
// The first act comes one interval after the engage (INFERRED: the record's
// clock is stamped at the engage and the test is `now - stamp >= puls`).

import (
	"context"
	"math"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The stores a periodic act resolves through: the latest cast's (each
// passes the process's one set, so the latest is the first).
var periodicDeps atomic.Pointer[combatDeps]

func noteSkillDeps(d combatDeps) {
	if d.monsters == nil || d.hub == nil || d.chars == nil {
		return
	}
	periodicDeps.Store(&d)
}

func skillDeps() (combatDeps, bool) {
	p := periodicDeps.Load()
	if p == nil {
		return combatDeps{}, false
	}
	return *p, true
}

// pulsMs is the row's 'puls' value[0], 0 without one.
func pulsMs(ref *refdata.Skill) int {
	if ref == nil || !ref.HasParams() {
		return 0
	}
	return int(ref.Runs().Value("puls", 0))
}

// startPeriodic schedules a record's periodic acts, when its row has any.
func startPeriodic(d combatDeps, monster bool, ownerID, casterID int64, ref *refdata.Skill, rec buff.Record) {
	interval := pulsMs(ref)
	if interval <= 0 || !rec.Timed() || ref == nil || !ref.HasParams() {
		return
	}
	r := ref.Runs()
	switch {
	case !monster && ownerID == casterID && (r.Has("pdmg") || r.Has("ps") && !r.Has("att")):
		origin, ok := d.hub.EntityByCharacterID(ownerID)
		if !ok {
			return
		}
		for _, v := range r.All("efr") {
			if len(v) < 6 || v[1] != 1 || v[5]&efrObjects == 0 || (v[0] != 2 && v[0] != 3) {
				continue
			}
			runPeriodic(d, false, ownerID, rec.Token, interval, func(d combatDeps) bool {
				caster, live := d.hub.EntityByCharacterID(ownerID)
				if !live || caster.Arrival != origin.Arrival || caster.Zone != origin.Zone || caster.Life != world.LifeAlive {
					return false
				}
				center := origin
				if v[0] == 2 {
					center = caster
				}
				detonate(d, center, ref, hostileCircle(d, center, caster, v, float64(v[2]), v[5]))
				return true
			})
			return
		}
	case !monster && r.Has("heal") && r.Has("eshp"):
		for _, v := range r.All("efr") {
			if len(v) >= 6 && v[0] == 2 && v[1] == 1 && v[5] == 5 {
				radius := float64(v[2])
				runPeriodic(d, false, ownerID, rec.Token, interval, func(d combatDeps) bool { return recoveryPulse(d, ownerID, ref, radius) })
				return
			}
		}
	case !monster && r.Has("heal"):
		hp, mp := hotAmounts(d, ownerID, casterID, ref)
		if hp <= 0 && mp <= 0 {
			return
		}
		runPeriodic(d, monster, ownerID, rec.Token, interval, func(d combatDeps) bool {
			return hotTick(d, ownerID, hp, mp)
		})
	case !monster && ownerID != casterID && r.Has("lnks") && r.Has("att") && ref.Offensive:
		reach := float64(r.Value("lnks", 1))
		caster, in := d.hub.EntityByCharacterID(casterID)
		if !in {
			return
		}
		runPeriodic(d, false, ownerID, rec.Token, interval, func(d combatDeps) bool {
			return linkedPlayerTick(d, caster, ownerID, rec.Token, ref, reach)
		})
	case monster && r.Has("lnks") && r.Has("att"):
		reach := float64(r.Value("lnks", 1))
		token := rec.Token
		runPeriodic(d, monster, ownerID, rec.Token, interval, func(d combatDeps) bool {
			return linkedBlowTick(d, casterID, ownerID, token, ref, reach)
		})
	}
}

// Pin the world at engage. Another cast may be inside a different instance.
func runPeriodic(d combatDeps, monster bool, ownerID int64, token uint32, interval int, act func(combatDeps) bool) {
	var tick func()
	tick = func() {
		active := buffBooks.Active
		if monster {
			active = monsterBooks.Active
		}
		alive := false
		for _, r := range active(ownerID) {
			if r.Token == token && !r.Expired(time.Now()) {
				alive = true
			}
		}
		if !alive {
			return
		}
		if !act(d) {
			return
		}
		time.AfterFunc(time.Duration(interval)*time.Millisecond, tick)
	}
	time.AfterFunc(time.Duration(interval)*time.Millisecond, tick)
}

// Snapshot the two amounts at engage (0x5a09f0), including the weapon.
func hotAmounts(d combatDeps, ownerID, casterID int64, ref *refdata.Skill) (hp, mp int) {
	ctx := context.Background()
	return healAmounts(ctx, d, ref, charTarget{e: world.Entity{CharacterID: ownerID}}, false, casterHealing(ctx, d, casterID, ref))
}

// hotTick heals the owner once; false ends the schedule (the owner is gone).
func hotTick(d combatDeps, ownerID int64, hp, mp int) bool {
	e, ok := d.hub.EntityByCharacterID(ownerID)
	if !ok {
		return false
	}
	healCharacter(context.Background(), d.hub, d.chars, d.eq, d.items, d.skills, d.mp, e, hp, mp)
	return true
}

// linkedBlowTick is one pulse of a linked blow from casterID to monster
// ownerID, the record token's; false ends the schedule.
func linkedBlowTick(d combatDeps, casterID, monsterID int64, token uint32, ref *refdata.Skill, reach float64) bool {
	m, ok := d.monsters.Get(monsterID)
	if !ok || m.HP <= 0 {
		return false
	}
	caster, in := d.hub.EntityByCharacterID(casterID)
	if !in || caster.Zone != m.Zone || caster.Life != world.LifeAlive {
		endMonsterRecord(d, m, token)
		return false
	}
	if reach > 0 && math.Hypot(caster.Pos.X-m.X, caster.Pos.Z-m.Z) > reach {
		endMonsterRecord(d, m, token)
		return false
	}
	return periodicBlow(d, caster, ref, []skillTarget{{ID: m.ID, Share: 100}})
}

func periodicTerms(ctx context.Context, d combatDeps, casterID int64, ref *refdata.Skill) skillBlowTerms {
	if r := ref.Runs(); r.Has("pdmg") {
		return skillBlowTerms{pureDamage: int(r.Value("pdmg", 0)) + skillVar(casterID, r, "SAAA"), hits: 1}
	}
	flat, pct := skillDamageBonus(ref)
	return skillBlowTerms{damageBonus: flat, damagePercent: pct, hits: ref.HitsFor(),
		attackType: combat.AttackType(ref.AttackType), masteryPercent: skillMasteryPercent(ctx, d.skills, casterID, ref)}
}

// periodicBlow shares hit resolution, status rolls, rewards and the action
// packet between a linked pulse and a triggered area attack.
func periodicBlow(d combatDeps, caster world.Entity, ref *refdata.Skill, targets []skillTarget) bool {
	ctx := context.Background()
	casterID := caster.CharacterID
	terms := periodicTerms(ctx, d, casterID, ref)
	cc := newCastContext(ctx, d, casterID, caster, ref, terms)
	var outcomes []targetOutcome
	for _, tg := range targets {
		o, err := cc.strike(tg)
		if err != nil {
			return false
		}
		if o.ok {
			outcomes = append(outcomes, o)
		}
	}
	if len(outcomes) == 0 {
		return false
	}
	return finishPeriodicBlow(cc, outcomes, CastPhaseAct, nextCastID())
}

// Summoned hits reuse the same threat, kill, drops and XP path, without
// rolling the archer's weapon damage, imbue, block or crit a second time.
func finishPeriodicBlow(cc *castContext, outcomes []targetOutcome, phase byte, castID uint32) bool {
	ctx, d, casterID, caster, ref := cc.ctx, cc.d, cc.casterID, cc.attacker, cc.row
	m := outcomes[0].before
	action := &ActionBlock{Target: uint32(m.ID), TargetKind: ActionTargetMonster, HitCount: uint8(cc.terms.hits)}
	cc.apply(outcomes, action)
	sess := caster.Session
	levelUps, kills, err := payKills(ctx, d, casterID, outcomes, nil)
	if err != nil {
		return false
	}
	// The pulse's blow to the zone, the caster included (no request answers
	// it): OpSkillCast's act with the action block.
	msg := SkillCast{CasterID: casterID, CasterKind: OwnerCharacter, SkillID: ref.ID, CastID: castID,
		Phase: phase, TargetType: TargetEntity, TargetID: m.ID, Action: action}
	p := &proto.Packet{Opcode: OpSkillCast, Data: msg.Encode()}
	for _, e := range outcomes[0].watchers {
		if e.Session != nil && buffBooks.CanSee(e.CharacterID, casterID) {
			sendMonsterPush(e.Session, p)
		}
	}
	// A pulse's kill levels its caster as a link's does (round 785 review:
	// the level-ups were dropped): OpLevelUp, then the 0x3056.
	if sess != nil {
		for _, lu := range levelUps {
			announceLevelUp(d.hub, casterID, lu, d.chars)
			_ = sess.Send(&proto.Packet{Opcode: OpLevelUp, Data: lu.Encode()})
		}
	}
	for _, k := range kills {
		if k.exp != nil && sess != nil {
			sendExpGainTo(sess, *k.exp)
		}
	}
	_ = announceOutcomes(ctx, d, sess, casterID, outcomes, kills, false)
	return !outcomes[0].died
}

// endMonsterRecord ends m's record of token: the one link that broke
// (round 785 review: matching the skill id ended every caster's record of
// that skill on m).
func endMonsterRecord(d combatDeps, m combat.Monster, token uint32) {
	ended, _ := monsterBooks.EndToken(m.ID, token)
	if len(ended) > 0 {
		pushMonsterBuffEnd(d, m, ended)
	}
}

// Warlock links hit on each pulse. A disconnect, instance change, broken
// link or ended PvP relationship invalidates only this cast's token.
func linkedPlayerTick(d combatDeps, origin world.Entity, id int64, token uint32, row *refdata.Skill, reach float64) bool {
	ctx := context.Background()
	caster, v, ok := delayedOpponents(ctx, d, origin.CharacterID, id)
	if !ok || caster.Arrival != origin.Arrival || caster.Zone != origin.Zone || reach > 0 && math.Hypot(caster.Pos.X-v.Pos.X, caster.Pos.Z-v.Pos.Z) > reach {
		l := buffLock(id)
		l.Lock()
		ended, sp := buffBooks.EndToken(id, token)
		if len(ended) > 0 {
			broadcastBuffEnd(zoneOf(d.hub, id), id, ended, sp)
		}
		l.Unlock()
		return false
	}
	t := pcTarget(v)
	hits, err := pvpStrike(ctx, d, caster, row, periodicTerms(ctx, d, caster.CharacterID, row), t)
	if err != nil {
		return false
	}
	for i := range hits {
		hits[i].independent = true
	}
	if !hasBuffToken(id, token) {
		return false
	}
	out := pvpApply(ctx, d, caster, t, hits)
	if !out.dropped && !out.died && !out.blocked {
		playerStates(ctx, d, caster.CharacterID, t, row)
	}
	return !out.dropped && !out.died
}
