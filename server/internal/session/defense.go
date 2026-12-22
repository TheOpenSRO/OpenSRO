package session

import (
	"context"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A link resolves in its owner's world. It must not send damage or hate
// through a teleport, to a corpse, or outside the row's lnks reach.
func protectiveCaster(h *world.Hub, rec buff.Record, r skillparam.Runs) (world.Entity, bool) {
	if h == nil || rec.CasterID == rec.OwnerID {
		return world.Entity{}, false
	}
	owner, ok := h.EntityByCharacterID(rec.OwnerID)
	if !ok || owner.Life != world.LifeAlive {
		return world.Entity{}, false
	}
	caster, ok := h.EntityByCharacterID(rec.CasterID)
	reach := float64(r.Value("lnks", 1))
	return caster, ok && caster.Life == world.LifeAlive && caster.Zone == owner.Zone && (reach <= 0 || dist3(caster.Pos, owner.Pos) <= reach)
}

// READ 0x5a03a0. Transfer the percentage of positive hate, never damage
// credit (which still belongs to the player who swung).
func transferHate(h *world.Hub, rec *blowRecord) blowRecord {
	for _, b := range buffBooks.Responses(rec.attacker, buff.HateLink, time.Now()) {
		r := rowOf(false, b.OwnerID, b.SkillID).Runs()
		pct := int(r.Value("lkag", 0))
		if pct <= 0 || pct > 100 {
			continue
		}
		if caster, ok := protectiveCaster(h, b, r); ok {
			share := rec.hate * pct / 100
			rec.hate -= share
			return blowRecord{attacker: caster.CharacterID, hate: share}
		}
	}
	return blowRecord{}
}

type protectedShare struct {
	receiver world.Entity
	percent  int
	amount   int
}

type response struct {
	owner              world.Entity
	reflect            []int32
	reflected          int
	stun               *refdata.Skill
	physical, magical  protectedShare
	divide             int
	party              []protectedShare
	snowPercent, maxMP int
	mana               *mana.Tracker
	drained            bool
}

// READ 0x5889f6: the parser expands selectors that specify only
// physical/magical (4/8) or only attack class (1/2) to cover the other
// axis. The damage pass reads the physical subtotal at +0x28 and the
// magical subtotal at +0x24 (0x58f7ea, 0x58f80e). Either class selects
// that same subtotal. A 100% link takes the total instead (0x5a0fab).
func guardTypes(mask, percent int32) combat.AttackType {
	if percent == 100 || mask == 1 || mask == 2 || mask == 3 {
		return combat.AttackPhysical | combat.AttackMagical
	}
	return combat.AttackType(mask) & (combat.AttackPhysical | combat.AttackMagical)
}

// READ 0x5a0b80. An active reflection takes precedence over the
// two-handed passive. The reflect distance is strict. Damage Divide
// requires EXP auto-share and excludes the victim (0x5a11cd, 0xb45c68).
func defenseFor(ctx context.Context, d combatDeps, id int64, from world.Position, attacker *world.Entity) response {
	var v response
	if d.hub == nil {
		return v
	}
	records := buffBooks.Responses(id, buff.Incoming, time.Now())
	passive := passiveOf(id).reflect
	if len(records) == 0 && passive == nil {
		return v
	}
	e, ok := d.hub.EntityByCharacterID(id)
	if !ok || e.Life != world.LifeAlive {
		return v
	}
	v.owner = e
	distance := dist3(e.Pos, from)
	v.reflect, _ = passive.Runs().Values("dmgr")
	eligible := func(other world.Entity) bool {
		if other.CharacterID == id || e.Zone != other.Zone || other.Life != world.LifeAlive || attackerUntouchable(d.hub, other.CharacterID) {
			return false
		}
		// OURS: a link cannot bypass PvP restrictions on a bystander.
		if attacker != nil {
			_, _, eligible := delayedOpponents(ctx, d, attacker.CharacterID, other.CharacterID)
			return eligible
		}
		return true
	}
	for _, rec := range records {
		row := rowOf(false, id, rec.SkillID)
		if row == nil {
			continue
		}
		r := row.Runs()
		if pct := int(r.Value("dgmp", 0)); pct > 0 && d.mp != nil && d.chars != nil {
			if c, err := d.chars.GetByID(ctx, id); err == nil && c != nil {
				v.snowPercent, v.maxMP, v.mana = min(pct, 100), c.MaxMP(), d.mp
			}
		}
		if m, yes := r.Values("dmgr"); yes {
			v.reflect = m
		}
		if r.Has("abnb") && distance < float64(r.Value("abnb", 0)) {
			if _, linked := protectiveCaster(d.hub, rec, r); linked {
				v.stun = row
			}
		}
		if g, yes := r.Values("lkdr"); yes && len(g) >= 2 && g[1] > 0 && g[1] <= 100 {
			if caster, yes := protectiveCaster(d.hub, rec, r); yes && eligible(caster) {
				share := protectedShare{receiver: caster, percent: int(g[1])}
				types := guardTypes(g[0], g[1])
				if types&combat.AttackPhysical != 0 {
					v.physical = share
				}
				if types&combat.AttackMagical != 0 {
					v.magical = share
				}
			}
		}
		if pct := int(r.Value("lkdd", 0)); pct > 0 && pct <= 100 && d.parties != nil {
			if p, yes := d.parties.Get(id); yes && p.Flags.ExpShare() && p.Has(rec.CasterID) {
				if rec.CasterID != id {
					if _, valid := protectiveCaster(d.hub, rec, r); !valid {
						continue
					}
				}
				v.divide = pct
				v.party = nil
				for _, m := range p.Members {
					if member, in := d.hub.EntityByCharacterID(m.CharacterID); in && dist3(e.Pos, member.Pos) <= 1000 && eligible(member) {
						v.party = append(v.party, protectedShare{receiver: member})
					}
				}
			}
		}
	}
	if len(v.reflect) < 4 || distance >= float64(v.reflect[3]) {
		v.reflect = nil
	}
	return v
}

// READ 0x5a0fab..0x5a1193. A full link takes the whole hit. A partial
// link uses its own component but cannot redirect more than remains.
func (s *protectedShare) redirect(amount, component int) int {
	if s.percent <= 0 || amount <= 0 {
		return amount
	}
	n := amount
	if s.percent < 100 {
		n = min(amount, component*s.percent/100)
	}
	s.amount += n
	return amount - n
}

func (v *response) hit(amount int, magical bool) int {
	if magical {
		return v.hitParts(amount, 0, amount)
	}
	return v.hitParts(amount, amount, 0)
}

// READ 0x5a0b80..0x5a13fe. One reflection roll, two independently
// truncated returns. Divide the remainder once after both guards.
func (v *response) hitParts(amount, physical, magical int) int {
	if amount <= 0 || (physical == 0 && magical == 0) {
		return amount
	}
	if v.reflect != nil && ((physical > 0 && v.reflect[1] > 0) || (magical > 0 && v.reflect[2] > 0)) {
		damageRollMu.Lock()
		returnHit := combat.RollChance(int(v.reflect[0]), damageRollNG)
		damageRollMu.Unlock()
		if returnHit {
			v.reflected += physical*int(v.reflect[1])/100 + magical*int(v.reflect[2])/100
		}
	}
	amount = v.physical.redirect(amount, physical)
	amount = v.magical.redirect(amount, magical)
	if len(v.party) > 0 {
		keep := amount * (100 - v.divide) / 100
		each := (amount - keep) / len(v.party)
		if each > 0 {
			for i := range v.party {
				v.party[i].amount += each
			}
			amount = keep
		}
	}
	// READ 0x5a13fa..0x5a14d6. After guard and party division,
	// Snow Shield converts damage to MP at 1.5 (0xb45d78). Truncate
	// both the cost and the unpaid part converted back to damage.
	if v.snowPercent > 0 {
		absorbed := amount * v.snowPercent / 100
		cost := absorbed * 3 / 2
		if cost > 0 {
			spent := v.mana.Drain(v.owner.CharacterID, v.maxMP, cost)
			v.drained = v.drained || spent > 0
			amount = amount - absorbed + (cost-spent)*2/3
		}
	}
	return amount
}

func (v *response) settleShares(apply func(world.Entity, int) bool) int {
	unpaid := 0
	settle := func(s protectedShare) {
		if s.amount > 0 && !apply(s.receiver, s.amount) {
			unpaid += s.amount
		}
	}
	// A guard can also receive a party share. Settle the combined
	// amount once so a death cannot be followed by a second hit.
	physical, magical := v.physical, v.magical
	for _, m := range v.party {
		if m.receiver.CharacterID == physical.receiver.CharacterID {
			physical.amount += m.amount
		} else if m.receiver.CharacterID == magical.receiver.CharacterID {
			magical.amount += m.amount
		} else {
			settle(m)
		}
	}
	if physical.receiver.CharacterID == magical.receiver.CharacterID {
		physical.amount += magical.amount
	} else {
		settle(magical)
	}
	settle(physical)
	return unpaid
}

func pcTarget(e world.Entity) pvpTarget {
	return pvpTarget{kind: PvPTargetCharacter, uid: uint32(e.CharacterID), char: e.CharacterID, owner: e}
}

func defendPlayer(ctx context.Context, d combatDeps, attacker world.Entity, striker uint32, target pvpTarget, hits []pvpHit) bool {
	// The owner takes battle credit for a pet, but the pet itself
	// determines range and receives any return.
	source := pcTarget(attacker)
	if striker != source.uid {
		source, _ = resolvePvPTarget(d.hub, attacker, PvPTargetCOS, int64(striker))
		if source.owner.CharacterID != attacker.CharacterID {
			source = pvpTarget{}
		}
	}
	v := defenseFor(ctx, d, target.char, pvpTargetPos(source, time.Now()), &attacker)
	if v.owner.CharacterID == 0 {
		return false
	}
	struck := false
	for i, h := range hits {
		if h.blocked || h.damage <= 0 {
			continue
		}
		if h.componentsKnown {
			if h.physicalPart == 0 && h.magicPart == 0 {
				continue // READ 0x5a0b9d: pure damage and life drain bypass this pass.
			}
			hits[i].damage = v.hitParts(h.damage, h.physicalPart, h.magicPart)
		} else {
			hits[i].damage = v.hit(h.damage, h.magical)
		}
		struck = true
	}
	for _, h := range hits {
		if h.blocked && (h.physicalPart > 0 || h.magicPart > 0) {
			v.reflected += blockReturn(target.char, dist3(v.owner.Pos, pvpTargetPos(source, time.Now())), h.physicalPart, h.magicPart)
			struck = true
		}
	}
	if !struck {
		return false
	}
	unpaid := v.settleShares(func(member world.Entity, amount int) bool {
		return !settlePvP(ctx, d, attacker, striker, pcTarget(member), []pvpHit{{damage: amount, independent: true}}).dropped
	})
	// As with a monster blow, an unavailable guard cannot absorb damage.
	if unpaid > 0 {
		for i, h := range hits {
			if !h.blocked {
				hits[i].damage += unpaid
				break
			}
		}
	}
	if v.reflected > 0 && source.uid != 0 {
		settlePvP(ctx, d, v.owner, uint32(target.char), source, []pvpHit{{damage: v.reflected, independent: true}})
	}
	if v.stun != nil && source.cos != nil {
		stunPet(target.char, v.owner.Level, source.cos, v.stun, time.Now())
	} else if v.stun != nil && source.kind == PvPTargetCharacter {
		sd := strikeDeps{chars: d.chars, hub: d.hub, eq: d.eq, items: d.items, mp: d.mp, potions: d.potions}
		statusFX.applyStateToPlayer(ctx, sd, target.char, v.owner.Level, false, v.stun.ID, v.stun.StatusParams, attacker.CharacterID, v.stun)
	}
	return v.drained
}

// defendMonster settles what a monster's swing of total damage does to its
// target and to the monster. held is what the target's shield stopped, for
// the block's own return.
func defendMonster(ctx context.Context, sd strikeDeps, id int64, m combat.Monster, magical bool, hits *StrikeHits, total, held int) (int, bool) {
	returned := 0
	if sd.hub == nil {
		return total, false
	}
	var d combatDeps
	if sd.retaliation != nil {
		d = *sd.retaliation
	}
	d.hub, d.chars, d.eq, d.items, d.mp, d.potions = sd.hub, sd.chars, sd.eq, sd.items, sd.mp, sd.potions
	if held > 0 {
		if e, ok := sd.hub.EntityByCharacterID(id); ok && e.Life == world.LifeAlive {
			physical, magic := held, 0
			if magical {
				physical, magic = 0, held
			}
			returned = blockReturn(id, dist3(e.Pos, world.Position{X: m.X, Y: m.Y, Z: m.Z}), physical, magic)
		}
	}
	if total <= 0 {
		if returned > 0 && d.monsters != nil {
			sendReturn(ctx, sd, withRewardStores(d), id, m.ID, returned)
		}
		return total, false
	}
	v := defenseFor(ctx, d, id, world.Position{X: m.X, Y: m.Y, Z: m.Z}, nil)
	v.reflected += returned
	if v.owner.CharacterID == 0 {
		if v.reflected > 0 && d.monsters != nil {
			sendReturn(ctx, sd, withRewardStores(d), id, m.ID, v.reflected)
		}
		return total, false
	}
	// Account for every hit, including any beyond the wire block's cap.
	rest := total
	for i := 0; i < int(hits.N); i++ {
		hit := &hits.Blows[i]
		rest -= int(hit.Damage)
		hit.Damage = int32(v.hit(int(hit.Damage), magical))
	}
	final := v.hit(rest, magical)
	for _, h := range hits.List() {
		final += int(h.Damage)
	}
	unpaid := v.settleShares(func(member world.Entity, amount int) bool {
		return landSharedMonsterDamage(ctx, sd, m, member, amount)
	})
	if unpaid > 0 && hits.N > 0 {
		hits.Blows[0].Damage += int32(unpaid)
	}
	if d.monsters != nil && (v.stun != nil || v.reflected > 0) {
		d = withRewardStores(d)
		if v.reflected > 0 {
			sendReturn(ctx, sd, d, id, m.ID, v.reflected)
		}
		if v.stun != nil {
			statusFX.applyToMonster(d, id, v.stun, m.ID, time.Now())
		}
	}
	return final + unpaid, v.drained
}

// withRewardStores fills in what a returned hit's kill pays from. AI workers
// hold the instance's monster and party hubs. The common reward stores are the
// same ones used for periodic skill kills.
func withRewardStores(d combatDeps) combatDeps {
	if d.skills != nil {
		return d
	}
	if full, ok := skillDeps(); ok && full.chars == d.chars {
		d.skills, d.quests, d.inv, d.zerk, d.ground, d.dropSrc = full.skills, full.quests, full.inv, full.zerk, full.ground, full.dropSrc
		if w := instanceOf(d.hub); w != nil {
			d.ground = w.Ground
		}
	}
	return d
}

// sendReturn lands a returned hit on the monster. The swing's result must
// arrive before its counter's reflected HP/death, or it restores stale HP on
// screen: then the caller lands it.
func sendReturn(ctx context.Context, sd strikeDeps, d combatDeps, id, monsterID int64, amount int) {
	if sd.counterReturn != nil {
		*sd.counterReturn = amount
		return
	}
	returnToMonster(ctx, d, id, monsterID, amount)
}

// blockReturn is what a blocked blow gives back (round 1036): with a 'bldr'
// {reach, physical %, magical %} the engine works the blocked blow out all
// the same and returns those shares, each truncated, to an attacker strictly
// inside the reach; no roll (READ, 0x5a0b80 with its last argument 1, which
// only Combat_ResolveDamage's block branch passes). The defender takes none
// of it.
func blockReturn(id int64, distance float64, physical, magical int) int {
	v, ok := passiveOf(id).blockReturn.Runs().Values("bldr")
	if !ok || len(v) < 3 || distance >= float64(v[0]) {
		return 0
	}
	return physical*int(v[1])/100 + magical*int(v[2])/100
}

// keepsBlocked reports whether id's blocked blows are worked out.
func keepsBlocked(id int64) bool { return passiveOf(id).blockReturn != nil }

func returnToMonster(ctx context.Context, d combatDeps, id, monsterID int64, damage int) {
	tick := statuseffect.Tick{Code: "dmgr", Damage: damage, Source: statuseffect.SourceKept, SourceID: id}
	if err := statusFX.dealMonsterTick(ctx, d, monsterTick{id: monsterID, tick: tick}); err != nil {
		slog.Warn("combat: settling reflected hit", "monster", monsterID, "err", err)
	}
}

// Apply already mitigated damage once. Tick presentation conveys the
// health/death transition without making the monster swing a second time.
func landSharedMonsterDamage(ctx context.Context, d strikeDeps, m combat.Monster, e world.Entity, amount int) bool {
	id := e.CharacterID
	out, err := landMonsterBlow(ctx, d, m, id, monsterStrikeOutcome{damage: amount})
	if err != nil || out.dropped {
		return false
	}
	metrics.Damage("player", "monster", amount)
	markBattle(d.hub, id, time.Now())
	if out.died {
		releaseTargetsOf(id)
	} else {
		standOnHit(d.hub, id, amount)
	}
	msg := out.message(m.ID, id)
	msg.StatusTick = true
	p := &proto.Packet{Opcode: OpMonsterAttacked, Data: msg.Encode()}
	for _, other := range d.hub.ViewOfCharacter(id) {
		if other.Session != nil && buffBooks.CanSee(other.CharacterID, id) {
			sendMonsterPush(other.Session, p)
		}
	}
	if out.died {
		returnAfterKill(ctx, d.chars, d.eq, d.hub, id)
	}
	return true
}

// READ 0x593bea, 0x5a04a0. For each struck target, the attacker's
// active recovery links divide damage before the HP / MP percentages.
// The maximum applies to each pool independently. Bard rows grant MP.
func recoverLinks(ctx context.Context, d combatDeps, dealer int64, damage int) {
	if damage <= 1 || d.hub == nil || d.chars == nil {
		return
	}
	links := buffBooks.Responses(dealer, buff.RecoveryLink, time.Now())
	if len(links) == 0 {
		return
	}
	share := damage / len(links)
	for _, rec := range links {
		r := rowOf(false, dealer, rec.SkillID).Runs()
		cap := int(r.Value("lkdh", 2))
		caster, ok := protectiveCaster(d.hub, rec, r)
		if !ok || cap <= 0 {
			continue
		}
		hp := min(cap, share*int(r.Value("lkdh", 0))/100)
		mp := min(cap, share*int(r.Value("lkdh", 1))/100)
		if hp > 0 || mp > 0 {
			healCharacter(ctx, d.hub, d.chars, d.eq, d.items, d.skills, d.mp, caster, hp, mp)
		}
	}
}
