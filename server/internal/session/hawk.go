package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A summon follows the object marked by its owner. READ 0x582750
// requires a living character object, excluding fortress structures
// (slots 0x18, 0x3e0, 0xf8). A COS has its own UID and defence, but its
// owner's PvP relation. Check both before announcing a dive and on impact.
func hawkPlayerTarget(ctx context.Context, d combatDeps, caster world.Entity, target int64, ref *refdata.Skill) (pvpTarget, bool) {
	kind := PvPTargetCharacter
	if isCOSUID(target) {
		kind = PvPTargetCOS
	}
	t, ok := resolvePvPTarget(d.hub, caster, kind, target)
	if !ok || t.owner.CharacterID == caster.CharacterID || t.downRefuses(ref) {
		return pvpTarget{}, false
	}
	_, _, allowed := delayedOpponents(ctx, d, caster.CharacterID, t.owner.CharacterID)
	if !allowed || !pvpInReach(ctx, d, caster, t, 0) {
		return pvpTarget{}, false
	}
	return t, true
}

// Only direct swings and skill primaries mark the target (0x582750).
// OURS: one timer per active attacker with pending work, instead of polling
// every idle summon. No world lookup or task allocation for ordinary buffs.
func queueHawk(d combatDeps, owner world.Entity, target int64, player, alive bool) {
	if !alive {
		target = 0
	}
	id := owner.CharacterID
	books := buffBooks
	token, wait := books.MarkSummon(id, target, player, time.Now())
	if token == 0 {
		return
	}
	time.AfterFunc(max(buffPoll, wait), func() {
		skill, victim, pvp := books.TakeSummon(id, token, time.Now())
		if victim == 0 {
			return
		}
		caster, ok := d.hub.EntityByCharacterID(id)
		if !ok || caster.Arrival != owner.Arrival || caster.Zone != owner.Zone || caster.Life != world.LifeAlive {
			return
		}
		ref := rowOf(false, id, skill)
		if ref == nil {
			return
		}
		msg := SkillCast{CasterID: id, CasterKind: OwnerCharacter, SkillID: ref.ID, CastID: nextCastID(), Phase: CastPhaseSummon, TargetType: TargetEntity, TargetID: victim}
		var arrival uint64
		var ownerID int64
		if pvp {
			t, in := hawkPlayerTarget(context.Background(), d, caster, victim, ref)
			if !in {
				return
			}
			ownerID, arrival = t.owner.CharacterID, t.owner.Arrival
			if t.cos == nil {
				msg.TargetType = TargetCharacter
			}
		} else if m, in := d.monsters.Get(victim); !in || m.Zone != caster.Zone || m.HP <= 0 {
			return
		}
		// READ 0x582750 stamps the attack and settles its damage in this
		// same update. The flight and contact event belong to the client.
		// A dismissal before launch still cancels the queued attack.
		current, in := d.hub.EntityByCharacterID(id)
		if !in || current.Life != world.LifeAlive || current.Zone != owner.Zone || current.Arrival != owner.Arrival || !hasBuffToken(id, token) {
			return
		}
		if pvp {
			if e, in := d.hub.EntityByCharacterID(ownerID); !in || e.Arrival != arrival {
				return
			}
		}
		sendCast(zoneOf(d.hub, id), msg)
		hawkStrike(d, current, ref, victim, pvp, msg.CastID)
	})
}

// READ at 0x40f1b0 and 0x40f3d0. Each side uses the summon amount
// scaled by the required mastery, not weapon attack. Both stat-ratio
// results are discarded (fstp st(0) at 0x40f2a8 and 0x40f4cb). The
// defender's 174/176 multiplier precedes the low-damage roll, 180/181
// comes after it, then truncation. Keep the fractions until that point.
type hawkDefence struct {
	flat        float64
	pct, factor float64
}

func hawkDamage(row *refdata.Skill, phys, mag hawkDefence, taken float64) int {
	r := row.Runs()
	part := func(raw int32, def hawkDefence) int {
		if raw <= 0 {
			return 0
		}
		base := float64(raw) * (1 + float64(row.MasteryLevel1)/100)
		dmg := max(0, base/(1+def.pct/100)-def.flat) * def.factor
		if dmg < base*combat.FloorBandThreshold {
			// Like combat.ApplyFloorBand, but rounded only after dissociation.
			frac := float64(rollDamage(0, combat.FloorBandRandMax)) / combat.FloorBandRandMax
			dmg = 1 + (base*combat.FloorBandScale/100-1)*frac
		}
		return combat.CapDamage(int(dmg * taken))
	}
	return max(1, part(r.Value("summ", 3), phys)+part(r.Value("summ", 4), mag))
}

func hawkStrike(d combatDeps, caster world.Entity, ref *refdata.Skill, target int64, player bool, castID uint32) {
	ctx := context.Background()
	id := caster.CharacterID
	ch, err := d.chars.GetByID(ctx, id)
	if err != nil || ch == nil || ch.HP <= 0 {
		return
	}
	if player {
		t, ok := hawkPlayerTarget(ctx, d, caster, target, ref)
		if !ok {
			return
		}
		if t.cos != nil {
			// The same COS mitigation as pvpStrike. Never borrow the
			// owner's equipment, buffs, absorption or HP.
			cosWorld.mu.Lock()
			r := t.cos.combatStatsLocked()
			live := cosWorld.byUID[t.uid] == t.cos && !t.cos.dead && t.cos.rec.HP > 0
			cosWorld.mu.Unlock()
			if !live {
				return
			}
			armor := r.defenses
			phys := hawkDefence{armor.Physical.Flat, armor.Physical.Percent, 1}
			mag := hawkDefence{armor.Magical.Flat, armor.Magical.Percent, 1}
			dmg := hawkDamage(ref, phys, mag, 1)
			pvpApply(ctx, d, caster, t, []pvpHit{{damage: dmg, independent: true, hawk: true}})
			return
		}
		def, err := d.chars.GetByID(ctx, target)
		if err != nil || def == nil || def.HP <= 0 {
			return
		}
		var phys, mag hawkDefence
		absorb := 1.0
		if berserkActive(target) {
			absorb -= float64(berserkAbsorption(hwanLevelOf(target))) / 100
		}
		if ref.Runs().Value("summ", 3) > 0 {
			phys.flat, err = defenderArmorExact(ctx, target, def.TotalStr(), d.eq, d.items)
			if err != nil {
				return
			}
			phys.pct = playerMitigationPercent(ctx, target, d.eq, d.items, false)
			phys.factor = buffFactor(target, buff.ParamDefenderMult) * absorb
		}
		if ref.Runs().Value("summ", 4) > 0 {
			mag.flat, err = defenderMagicArmorExact(ctx, target, def.TotalInt(), d.eq, d.items)
			if err != nil {
				return
			}
			mag.pct = playerMitigationPercent(ctx, target, d.eq, d.items, true)
			mag.factor = buffFactor(target, buff.ParamDefenderMult+2) * absorb
		}
		dmg := hawkDamage(ref, phys, mag, statusFX.takenFactor(target))
		pvpApply(ctx, d, caster, t, []pvpHit{{damage: dmg, independent: true, hawk: true}})
		return
	}
	m, ok := d.monsters.Get(target)
	if !ok || m.HP <= 0 || m.Zone != caster.Zone || !uniqueBuildAllows(id, m) || !skillInReach(ctx, caster.Session, d.eq, d.items, d.hub, d.monsters, id, target, 0) {
		return
	}
	if kind := jobMobKind(m.CodeName); kind != 0 && jobs.MonsterAttackCode(jobStateNow(ctx, id), kind) != 0 {
		return
	}
	dmg, fixed := combat.FixedDamagePerHit(combat.KindEventMob, m.CodeName)
	if !fixed {
		defender := monsterDefence(m)
		flat, pct, factor := defender.armour(false, combat.AttackClassA)
		phys := hawkDefence{flat, pct, factor}
		flat, pct, factor = defender.armour(true, combat.AttackClassA)
		mag := hawkDefence{flat, pct, factor}
		dmg = hawkDamage(ref, phys, mag, defender.taken)
	}
	hit := ActionHit{Kind: HitKindDamage, Flags: HitFlagNormal, Damage: uint32(dmg)}
	if dmg >= m.HP {
		hit.Kind |= HitDied
	}
	cc := &castContext{ctx: ctx, d: d, casterID: id, attacker: caster, row: ref, terms: skillBlowTerms{hits: 1}, now: time.Now()}
	finishPeriodicBlow(cc, []targetOutcome{{before: m, ok: true, total: dmg, hits: []ActionHit{hit}}}, CastPhaseSummon, castID)
}
