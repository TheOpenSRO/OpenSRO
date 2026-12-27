package ai

import (
	"math"
	"math/rand"
)

// The attacker accounting -- who a monster fights when more than one thing
// hits it. Read off AITactics_CreditAttacker (0x5473c0, behaviour +0xec),
// AITactics_ResolveTarget (0x545680), AITactics_Handler_0fc (0x548090) and
// AI::CAISkill_Basic::ArmNextAttack (0x5619e0) on 2026-09-19, round 259
// (docs/protocol/monster_ai.md "The threat table").
//
// A monster keeps exactly TWO attackers: its TARGET (ctx+0xbc..+0xcc) and one
// CHALLENGER (ctx+0xd0..+0xe0), each {id, damage, hate, hits, lastHitTick},
// plus the total damage it has taken (ctx+0xb0). A third attacker is not
// tracked at all. Every blow arrives as a record {attacker, damage, hate,
// hatePercent} and is credited as
//
//	slot.damage += damage
//	slot.hate    = clamp(slot.hate + slot.hate*hatePercent/100 + hate, 0, INT_MAX)
//	slot.hits++ ; slot.lastHit = now
//
// with a code saying which slot took it: 0 the target, 1 the challenger
// (empty or already this attacker), 2 nobody. A target whose hate is below
// 1 after the credit is DROPPED (the credit returns 1, BATTLE goes to IDLE).
//
// Which attacker the monster then faces is the tactics row's RETARGET RULE
// (`_RefTactics+0x20`, column 9), applied while in BATTLE by Handler_0fc:
//
//	0  keep the first attacker
//	1  always face the latest attacker
//	2  by hate: a challenger takes over when its hate exceeds the target's, or
//	   when the target has not hit for two attack intervals; a third attacker
//	   (code 2) takes over only when it stands FARTHER than the target
//	   (fcomp at 0x545720: keep when d_candidate <= d_target); an invalid
//	   target is replaced by the challenger outright
//
// The attack interval the idle test doubles is the selector's +0x48:
// ReuseDelay + rand % (J + 1), J = clamp(previous interval / 5, 500, 2000) ms.
//
// It does not pace the swings (round 545's timer read, monster_ai.md "The
// pure BATTLE rules and the timer read"). Its readers found are this idle
// window, BATTLE::OnEnter's arming of tactics timer 5 (0x55a018) and
// Handler_0e8's re-arm of it after each pick (0x547342), and timer 5 is a
// first-table timer, which every arming marks fired (ArmTimer 0x53d6c7): the
// next check is due at once. The cadence between swings is the action
// machine's ReuseDelay (round 254), and round 259's "3000..3600 ms" for a
// Mangyang is corrected to 3000 there.

// Retarget rules, the tactics row's column 9.
const (
	RetargetKeepFirst = 0
	RetargetLatest    = 1
	RetargetByHate    = 2
)

// Credit codes: which slot a blow landed in.
const (
	CreditTarget     = 0
	CreditChallenger = 1
	CreditUntracked  = 2
)

// ThreatIdleIntervals is how many attack intervals a target may go without
// hitting before a challenger overtakes it under RetargetByHate (2 x the
// selector's +0x48, 0x5456xx `iVar2 * 2`).
const ThreatIdleIntervals = 2

// The attack interval's jitter: ArmNextAttack adds rand % (J + 1) ms to the
// skill's ReuseDelay, J being a fifth of the previous interval clamped to
// [500, 2000].
const (
	AttackJitterDivisor = 5
	AttackJitterMinMs   = 500
	AttackJitterMaxMs   = 2000
)

// AttackJitterMs is J for a previous interval.
func AttackJitterMs(previousIntervalMs int) int {
	j := previousIntervalMs / AttackJitterDivisor
	if j < AttackJitterMinMs {
		return AttackJitterMinMs
	}
	if j > AttackJitterMaxMs {
		return AttackJitterMaxMs
	}
	return j
}

// AttackIntervalRange is the [min, max] a monster's next attack interval can
// take: ReuseDelay plus 0..J.
func AttackIntervalRange(reuseDelayMs, previousIntervalMs int) (min, max int) {
	return reuseDelayMs, reuseDelayMs + AttackJitterMs(previousIntervalMs)
}

// NextAttackInterval is AI::CAISkill_Basic::ArmNextAttack's +0x48 (READ
// s:0x5619e0, round 894 re-read): on every skill the selector arms,
// `+0x48 = skill.ReuseDelay (+0x7c) + rand() % (J + 1)`, J =
// clamp((uint)(previous +0x48 x 2) / 10, 500, 2000) -- the unsigned divide of
// the doubled interval, which is previous / 5 for any interval a monster
// carries. r is the engine's rand() (0..32767). The interval is 0 until the
// first draw (only ResetArmed s:0x5614c0, at Init, zeroes it) and is NOT
// reset between fights.
func NextAttackInterval(reuseDelayMs, previousIntervalMs, r int) int {
	return reuseDelayMs + r%(AttackJitterMs(previousIntervalMs)+1)
}

// FirstBlowHate is the hate CAIState::OnAttacked (s:0x558ea0, the base the
// states other than BATTLE use) books for the blow that engages a monster:
// ftol(raw x 1.15f) -- the float 1.15f widened (AggroVictimDamageFactor),
// the product truncated toward zero by _ftol2_sse (READ 0x558ebd..0x558ecc;
// 20 books 22, 45 books 51). BATTLE's own OnAttacked (s:0x55a2e0) credits the
// raw hate.
func FirstBlowHate(raw int) int {
	return int(float64(raw) * AggroVictimDamageFactor)
}

// ThreatSlot is one tracked attacker.
type ThreatSlot struct {
	ID      int64
	Damage  int
	Hate    int
	Hits    int
	LastHit int64 // the tick the slot was last credited, in the caller's unit
}

func (s ThreatSlot) empty() bool { return s.ID == 0 }

// ThreatTable is a monster's two-slot attacker accounting.
type ThreatTable struct {
	Target      ThreatSlot
	Challenger  ThreatSlot
	TotalDamage int
}

// Credit books one blow. It returns the slot code and whether the target
// must be dropped (its hate fell below 1) -- the engine's `return 1`.
func (t *ThreatTable) Credit(attacker int64, damage, hate, hatePercent int, now int64) (code int, drop bool) {
	t.TotalDamage += damage
	var slot *ThreatSlot
	switch {
	case t.Target.empty() || t.Target.ID == attacker:
		code, slot = CreditTarget, &t.Target
	case t.Challenger.empty() || t.Challenger.ID == attacker:
		code, slot = CreditChallenger, &t.Challenger
	default:
		return CreditUntracked, false
	}
	slot.Hits++
	slot.ID = attacker
	slot.Damage += damage
	h := slot.Hate + (hatePercent*slot.Hate)/100 + hate
	if h < 0 {
		h = 0
	} else if h > 0x7ffffffe {
		h = 0x7fffffff
	}
	slot.Hate = h
	slot.LastHit = now
	return code, code == CreditTarget && h < 1
}

// ZeroHate clears one attacker's seat hate without touching its identity or
// history (CreditAttacker's immobile-monster refusal).
func (t *ThreatTable) ZeroHate(attacker int64) {
	if t.Target.ID == attacker {
		t.Target.Hate = 0
	}
	if t.Challenger.ID == attacker {
		t.Challenger.Hate = 0
	}
}

// Clear forgets both attackers (SetTarget(0) / the leave paths).
func (t *ThreatTable) Clear() { *t = ThreatTable{} }

// Face is the engine's SetTarget(id): the target slot's id and last-hit
// tick change, and NOTHING else -- the damage, hate and hit count already in
// the seat stay with it. Rule 1 does this on every new attacker, so the seat's
// history carries over to whoever sits in it; that is the engine's, kept.
func (t *ThreatTable) Face(attacker int64, now int64) {
	t.Target.ID = attacker
	t.Target.LastHit = now
}

// replaceTarget is the untracked-attacker takeover (0x5456d9..0x5456f6): the
// seat is zeroed and the newcomer starts at one hit.
func (t *ThreatTable) replaceTarget(attacker int64, now int64) {
	t.Target = ThreatSlot{ID: attacker, Hits: 1, LastHit: now}
}

// Resolve applies retarget rule 2 after a blow with the given credit code
// and returns the id the monster should face. targetValid is whether the
// current target still exists and can be attacked; candidateDist and
// targetDist are the monster's distances to the new attacker and to its
// target (used only for an untracked attacker); intervalMs is the current
// attack interval.
func (t *ThreatTable) Resolve(code int, attacker int64, targetValid bool, candidateDist, targetDist float64, now int64, intervalMs int) int64 {
	switch code {
	case CreditTarget:
		return t.Target.ID
	case CreditChallenger:
		if !targetValid {
			// Promote the challenger into the empty seat.
			t.Target, t.Challenger = t.Challenger, ThreatSlot{}
			return t.Target.ID
		}
		// The idle test compares UNSIGNED (READ s:0x545680's tail:
		// `(uint)(interval * 2) <= (uint)(g_tickMs - target.lastHit)`), so an
		// interval of 0 -- no skill drawn yet -- lets any challenger blow in.
		if t.Target.Hate < t.Challenger.Hate || uint32(ThreatIdleIntervals*intervalMs) <= uint32(now-t.Target.LastHit) {
			t.Target, t.Challenger = t.Challenger, t.Target
		}
		return t.Target.ID
	default:
		if !targetValid {
			t.replaceTarget(attacker, now)
			return attacker
		}
		if candidateDist <= targetDist {
			return t.Target.ID
		}
		// A farther third attacker takes the seat; the old target becomes
		// the challenger (0x545550 moves the slot down).
		t.Challenger = t.Target
		t.replaceTarget(attacker, now)
		return attacker
	}
}

// FaceAfterHit is the whole in-BATTLE rule: which attacker the monster faces
// after a blow, by the tactics row's retarget rule. Rule 0 never moves, rule
// 1 follows the latest attacker, rule 2 is Resolve.
func (t *ThreatTable) FaceAfterHit(rule, code int, attacker int64, targetValid bool, candidateDist, targetDist float64, now int64, intervalMs int) int64 {
	switch rule {
	case RetargetLatest:
		if t.Target.ID != attacker {
			t.Face(attacker, now)
		}
		return attacker
	case RetargetByHate:
		return t.Resolve(code, attacker, targetValid, candidateDist, targetDist, now, intervalMs)
	}
	return t.Target.ID
}

// The skill choice, read off AI::CAISkill_Basic::PickSkill (0x561b00) and its
// trigger evaluators (0x5611d0, 0x561210), round 260 (docs/protocol/
// monster_ai.md "The skill choice"); the weight and the draw re-read in
// srv.asm and .rdata in round 554. Triggers -- skills bound to the tactics
// row by a _RefAISkill row -- are checked first; otherwise one attack skill
// is drawn at random in proportion to its weight.

// AISkill trigger types, _RefAISkill column 3.
const (
	TriggerHPBelow  = 0 // once, when HP % <= column 4
	TriggerPeriodic = 1 // every column-4 ms; column 5 bit 0 fires at once the first time
)

// The reach margin's scale in SkillWeight: the engine multiplies the margin
// by the double at .rdata 0xb45b00 and divides by the one at 0xb45c60 before
// the ftol (`fmul QWORD [0xb45b00]; fdiv QWORD [0xb45c60]; call 0x9fbb40` at
// 0x561c93..0x561c9f). Read with objdump -s, 2026-09-25: 0xb45b00 is
// 0x4014000000000000 = 5.0 and 0xb45c60 is 0x4024000000000000 = 10.0, so a
// skill gains HALF its margin in whole units. Round 260 recorded the whole
// margin: the decompile drops the two FPU-stack operations between the
// compare and the call (the same trap as round 535's ftol2 pop).
const (
	skillMarginMul = 5.0
	skillMarginDiv = 10.0
)

// SkillWeight is an attack skill's share of the draw: its AI_AttackChance
// (skilldata column 66, CRefSkill+0x164) plus, when the target is inside the
// skill's reach, HALF the margin in whole units -- trunc((skill Range +
// ownerBC + targetBC - distance) x 5 / 10), the margin computed in floats
// (`fstp DWORD` at 0x561c72 and 0x561c7e; the distance is the float
// GObj_DistanceBetween stored at 0x561bae) and added only when it is above
// 0 (`fcom; fnstsw; test ah,0x41; jne` 0x561c88..0x561c91). A skill with
// AI_AttackChance 0 is never in the draw (`cmp word [esi+0x164],0; je`
// 0x561c26) and weighs 0 here.
func SkillWeight(attackChance, skillRange, ownerBC, targetBC int, distance float64) int {
	if attackChance == 0 {
		return 0
	}
	w := attackChance
	if margin := float32(skillRange+ownerBC+targetBC) - float32(distance); margin > 0 {
		w += int(math.Trunc(float64(margin) * skillMarginMul / skillMarginDiv))
	}
	return w
}

// AttackSkill is what the draw reads of one attack-list skill: its
// AI_AttackChance (skilldata column 66) and Range (column 21).
type AttackSkill struct {
	Chance, Range int
}

// PickSkill is the attack-list draw of AI::CAISkill_Basic::PickSkill
// (0x561b00, the loop at 0x561c00..0x561ce3 and the draw at
// 0x561ce9..0x561d61), once the triggers have declined: every skill with an
// AI_AttackChance is entered with SkillWeight as its share and the running
// total recorded beside it ({skill, cumulative} pairs, 8 bytes each), then
//
//	r = |rand()| % (total + 1)              ; 0x561cee..0x561cfc
//	the first entry whose cumulative >= r    ; `cmp [esi],eax; jae` 0x561d2e
//
// is the pick. The modulus is total + 1 and the compare inclusive, so r runs
// 0..total and the first entry takes one outcome more than its weight (r = 0
// as well as 1..w1); the last entry's cumulative is the total, so some entry
// is always picked once any is entered. It returns the index into skills of
// the pick, or -1 when no skill has a chance (the engine's PickSkill leaves
// the pick empty and returns false: Handler_0e8 0x5472a0 makes no swing).
// ownerBC and targetBC are the two collision radii (ctx+0x158 and the
// target's slot 344) and distance the ground distance between the two.
func PickSkill(rng *rand.Rand, skills []AttackSkill, ownerBC, targetBC int, distance float64) int {
	weights := make([]int, len(skills))
	for i, s := range skills {
		weights[i] = SkillWeight(s.Chance, s.Range, ownerBC, targetBC, distance)
	}
	return pickByWeight(crand(rng), weights)
}

// pickByWeight is PickSkill's draw over the entered skills' weights, given
// the engine's rand() value: a weight of 0 is a skill not entered (no
// AI_AttackChance), and -1 is no pick.
func pickByWeight(r int, weights []int) int {
	total := 0
	for _, w := range weights {
		total += w
	}
	if total == 0 {
		return -1
	}
	r %= total + 1
	cumulative := 0
	for i, w := range weights {
		if w == 0 {
			continue
		}
		cumulative += w
		if cumulative >= r {
			return i
		}
	}
	return -1
}

// TriggerHPBelowHolds is trigger type 0: the owner's HP percentage
// (CurHP*100/MaxHP, as the engine computes it in floats) at or below the
// row's threshold. The caller disables the entry once it fires.
func TriggerHPBelowHolds(curHP, maxHP, threshold int) bool {
	if maxHP <= 0 {
		return false
	}
	pct := float32(curHP) * 100 / float32(maxHP)
	return float32(threshold) >= pct
}
