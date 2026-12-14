package species

import (
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// KnockOf is a skill row's knock params (round 894, combat.SkillKnock): its
// 'ko', 'kb' and 'da' runs from the Param block (CSV 91, refdata.Skill.Runs)
// and its ActionDuration. A row without the block (an export predating round
// 785's column) knocks nothing.
func KnockOf(sk *refdata.Skill) combat.SkillKnock {
	if sk == nil {
		return combat.SkillKnock{}
	}
	k := combat.SkillKnock{ActionDurationMs: sk.ActionDurationMs}
	if !sk.HasParams() {
		return k
	}
	runs := sk.Runs()
	if v, ok := runs.Values(skillparam.Code("ko")); ok {
		k.KO, k.HasKO = pairOf(v), true
	}
	if v, ok := runs.Values(skillparam.Code("kb")); ok {
		k.KB, k.HasKB = pairOf(v), true
	}
	if v, ok := runs.Values(skillparam.Code("da")); ok && len(v) > 0 {
		k.Da = int(v[0])
	}
	return k
}

// pairOf is a run's first two values, 0 for a missing one.
func pairOf(v []int32) [2]int {
	var p [2]int
	for i := 0; i < 2 && i < len(v); i++ {
		p[i] = int(v[i])
	}
	return p
}
