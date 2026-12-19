package session

// Hate (round 785, re-read in round 894): what a skill's blow tells the
// monster's AI. The record is built in two places of the damage pass, both
// READ in SR_GameServer.exe:
//
//  1. Per HIT, inside Combat_ResolveDamage's hit loop (s:0x5903ec..0x590589;
//     the loop's tail `cmp eax,[hit count]; jl 0x58ecf0` at s:0x590610..
//     0x590616 runs it once a hit, and the accumulator is the target's result
//     record, res+0x1c, which persists across the hits): only a hit that
//     resolves damage reaches it -- a blocked hit (kind 2, s:0x58f0ef) and
//     the void hits after the target fell jump straight to the loop's tail
//     (s:0x5905fb) -- and only when the target is AI-driven (FUN_00589cc0 at
//     s:0x5903df):
//
//     hate += hit damage                                 ; s:0x5903ef
//     tant (skill+0x3c8), else tnt2 (+0x3cc):
//     hate = chop(hate x (1 + v[1]/100)) + v[0]          ; s:0x590402..0x5904d3
//     pwtt (+0x3c0), mwtt (+0x3c4): + a weapon term each ; s:0x5904d6..0x590531
//     hate = chop(hate x (1 + attacker p187/100))        ; s:0x590534..0x590586
//
//     The multiplications run on the x87 with the rounding control forced to
//     CHOP (`or eax,0xc00; fldcw; fistp QWORD`), the int operands widened as
//     UNSIGNED (`test; jge; fadd DWORD [0xb45ba4]`, 0xb45ba4 = 2^32), and 100.0
//     and 1.0 are the doubles at 0xb45af0 / 0xb45ac0 (read with objdump -s).
//     So the per-hit terms COMPOUND: a three-hit tant skill multiplies the
//     running total three times and adds tant[0] three times. Round 785 read
//     this as math.Round over the cast's total, once; both were wrong.
//
//  2. Per TARGET, in Combat_ApplyActionEffects (s:0x593800): the record
//     {attacker, damage, hate, hatePercent} is the actor's own id (param_2[2]),
//     the accumulated damage (res+0x18), the hate above (res+0x1c) less
//     dtnt[0] (skill+0x3d0), and -dtnt[1] as the percent; it is posted
//     (command 2, the monster's OnAttacked) only when the damage, the hate or
//     the percent is non-zero -- a fully blocked blow tells the AI nothing.
//
//     A reduction can name an ally (+0x14, s:0x593d7a). Weapon threat
//     is calculated from the caster's weapon even then. The AI receives
//     the record through noteBlow. Positive hate can be shared by a link.

import (
	"context"
	"math"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// hateTerm is one chopped multiply of the hate loop: chop(uint32(h) x (1 +
// uint32(pct)/100)), the low dword kept (fistp QWORD, then the low half
// stored). pct is a param value; both operands widen as unsigned.
func hateTerm(h int, pct float64) int {
	x := float64(uint32(int32(h))) * (1 + pct/100)
	return int(int32(int64(math.Trunc(x))))
}

// skillHate is one target's hate for the cast's hits (READ, the loop above):
// every hit that resolved damage -- not blocked, not void -- adds its damage
// and then the row's tant (else tnt2) and the caster's p187 terms, on the
// running total.
func skillHate(c *castContext, hits []ActionHit) int {
	tant, hasTant := c.rowValue("tant", 0)
	tant1, _ := c.rowValue("tant", 1)
	if !hasTant {
		tant, hasTant = c.rowValue("tnt2", 0)
		tant1, _ = c.rowValue("tnt2", 1)
	}
	threat := 0.0
	if t, ok := buffTotal(c.casterID, buff.ParamThreat); ok {
		threat = t.Apply(0)
	}
	h := 0
	for _, hit := range hits {
		if k := hit.Kind & 0x7f; k == HitKindBlocked || k == HitKindAbsorbed {
			continue
		}
		h = int(int32(h + int(hit.Damage)))
		if hasTant {
			h = int(int32(hateTerm(h, float64(uint32(int32(tant1)))) + tant))
		}
		h = hateTerm(h+c.weaponHate.perHit, threat)
	}
	return h
}

// blowRecord is the record a blow posts to the monster's AI (command 2, the
// state's OnAttacked): {attacker, damage, hate, hatePercent}
// (AITactics_CreditAttacker s:0x5473c0 reads +4 into the seat's damage, +8 and
// +0xc into its hate).
type blowRecord struct {
	attacker int64
	damage   int
	hate     int
	pct      int
	// dotTick marks a damage-over-time tick's struck event (status.go): OURS,
	// it engages a monster not in BATTLE and is ignored by one in BATTLE --
	// retail posts no record for a tick at all.
	dotTick bool
}

// posted is whether the engine sends the record at all (s:0x593800: damage,
// hate or percent non-zero).
func (r blowRecord) posted() bool { return r.damage != 0 || r.hate != 0 || r.pct != 0 }

// blowRecordFor is the record a cast's blow on one target posts (READ,
// Combat_ApplyActionEffects s:0x593800): the caster, the blow's damage, the
// hate of its hits less dtnt[0], and -dtnt[1].
func (c *castContext) blowRecordFor(o targetOutcome) blowRecord {
	r := blowRecord{attacker: c.casterID, damage: o.total, hate: skillHate(c, o.hits)}
	if v, ok := c.rowValue("dtnt", 0); ok {
		v1, _ := c.rowValue("dtnt", 1)
		r.hate -= v
		r.pct -= v1
	}
	r.hate -= c.weaponHate.reduction
	return r
}

// READ 0x411000, 0x411080. Physical and magical contributions are
// truncated independently. The average and stat ratio pass through
// single-precision temporaries before multiplying by the percentage.
type weaponThreat struct{ perHit, reduction int }

func castWeaponThreat(ctx context.Context, d combatDeps, id int64, row *refdata.Skill, str, intel, level int) weaponThreat {
	if !row.HasParams() || d.eq == nil || d.items == nil {
		return weaponThreat{}
	}
	r := row.Runs()
	p, m := r.Value("pwtt", 0), r.Value("mwtt", 0)
	dp, dm := r.Value("pwdt", 0), r.Value("mwdt", 0)
	if p == 0 && m == 0 && dp == 0 && dm == 0 {
		return weaponThreat{}
	}
	worn, err := countedWorn(ctx, d.eq, id)
	if err != nil {
		return weaponThreat{}
	}
	for _, e := range worn {
		if e.Slot != equipment.SlotWeapon || durability.IsBroken(e.Durability) {
			continue
		}
		item, err := d.items.GetItem(ctx, e.ItemID)
		if err != nil || item == nil {
			break
		}
		inst := weaponInstance(e)
		pl, ph := combat.WeaponPhysicalBounds(item, inst)
		ml, mh := combat.WeaponMagicBounds(item, inst)
		term := func(lo, hi, ratio float64, pct int32) int {
			if pct <= 0 {
				return 0
			}
			avg := float32((float64(float32(lo)) + float64(float32(hi))) * 0.5)
			return int(float64(avg) * float64(float32(ratio)) * float64(pct) / 100)
		}
		phys, mag := combat.StrLevelDamageRatio(str, level), combat.IntLevelDamageRatio(intel, level)
		return weaponThreat{perHit: term(pl, ph, phys, p) + term(ml, mh, mag, m), reduction: term(pl, ph, phys, dp) + term(ml, mh, mag, dm)}
	}
	return weaponThreat{}
}

func hasThreatAction(row *refdata.Skill) bool {
	if !row.HasParams() || row.ActionKind != 0 {
		return false
	}
	r := row.Runs()
	return r.Has("dtnt") || r.Has("pwtt") || r.Has("mwtt") || r.Has("pwdt") || r.Has("mwdt")
}

// A taunt or a threat reduction has one application but no damaging
// strike. Never invent a damage packet, hit credit, or PvP victim.
func castThreat(ctx context.Context, d combatDeps, caster, friend world.Entity, primary int64, row *refdata.Skill, reach int) {
	if d.monsters == nil || d.chars == nil || caster.Life != world.LifeAlive {
		return
	}
	c := castContext{casterID: caster.CharacterID, row: row}
	if ch, err := d.chars.GetByID(ctx, c.casterID); err == nil && ch != nil {
		c.weaponHate = castWeaponThreat(ctx, d, c.casterID, row, ch.TotalStr(), ch.TotalInt(), ch.Level)
	}
	rec := c.blowRecordFor(targetOutcome{hits: []ActionHit{{Kind: HitKindDamage}}})
	if !rec.posted() {
		return
	}
	origin := caster
	if friendlyTargeted(row) {
		if friend.CharacterID == 0 || friend.Zone != caster.Zone || friend.Life != world.LifeAlive {
			return
		}
		origin = friend
		rec.attacker = friend.CharacterID
	} else if row.TargetRequired {
		m, ok := d.monsters.Get(primary)
		if !ok || m.HP <= 0 || m.Zone != caster.Zone || !uniqueBuildAllows(caster.CharacterID, m) {
			return
		}
		for _, tg := range collectSkillTargets(row, caster, m, d.monsters, reach) {
			other, live := d.monsters.Get(tg.ID)
			if !live || other.HP <= 0 || other.Zone != caster.Zone {
				continue
			}
			if kind := jobMobKind(other.CodeName); kind != 0 && jobs.MonsterAttackCode(jobStateNow(ctx, caster.CharacterID), kind) != 0 {
				continue
			}
			if hostileEffect(row) && row.StatusParams == "" {
				statusFX.hitMonster(d, other, false)
			}
			noteBlow(d.monsters, tg.ID, caster.CharacterID, rec)
		}
		return
	}
	v, ok := efrRun(row)
	if !ok || (v[1] != 1 && v[1] != 2) || v[5]&efrObjects == 0 {
		return
	}
	for _, tg := range hostileCircle(d, origin, caster, v, float64(v[2]), efrObjects) {
		if !tg.player {
			if hostileEffect(row) && row.StatusParams == "" {
				if m, ok := d.monsters.Get(tg.ID); ok && m.HP > 0 {
					statusFX.hitMonster(d, m, false)
				}
			}
			noteBlow(d.monsters, tg.ID, caster.CharacterID, rec)
		}
	}
}
