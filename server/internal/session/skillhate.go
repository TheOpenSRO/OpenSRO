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
//     pwtt (+0x3c0), mwtt (+0x3c4): + a weapon term each ; s:0x5904d6..0x590531 (OPEN, below)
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
// OPEN, not modelled, each disclosed: the pwtt/mwtt weapon terms (s:0x411000
// / s:0x411080, a percent of the wielder's weapon damage scaled by a
// Str-/Int-level ratio) and the two terms the record subtracts after dtnt
// (skill+0x3d4 / +0x3d8, the same two formulae); the link-skill actor's share
// FUN_005a03a0 takes off the hate first; and the record's attacker under dtnt,
// which is param_3+0x14 when that is set. The record is delivered to the AI by
// noteBlow (monsterai.go), which credits it on the monster's own threat table
// (ai.ThreatTable, round 894); until round 894 a per-monster table was kept
// here that nothing read.

import (
	"math"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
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
		h = hateTerm(h, threat)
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
	return r
}
