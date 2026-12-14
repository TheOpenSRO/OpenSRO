package species

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// Round 894: a monster skill's 'cr' (value[0] added, value[1] a percent of
// p12) reaches its combat.MonsterSkill, so its blows crit by it.
func TestRound894SkillRowCarriesItsCr(t *testing.T) {
	rows := map[int64]*refdata.Skill{
		894401: {ID: 894401, AIAttackChance: 100, ParamWords: []int32{0, skillparam.WordOf("cr"), 10, 25}},
		894402: {ID: 894402, AIAttackChance: 100}, // no Params column: no 'cr'
	}
	lookup := RefdataLookup(func(id int64) (*refdata.Skill, error) { return rows[id], nil })
	if r, ok := lookup(894401); !ok || r.CritAdd != 10 || r.CritPct != 25 {
		t.Errorf("cr 10,25: %+v (ok %v)", r, ok)
	}
	if r, ok := lookup(894402); !ok || r.CritAdd != 0 || r.CritPct != 0 {
		t.Errorf("no params: %+v (ok %v)", r, ok)
	}
	a := Row{Skills: [10]int64{894401}}.Attacks(lookup)
	if !a.HasPrimary || a.Primary.CritAdd != 10 || a.Primary.CritPct != 25 {
		t.Errorf("the attack list's skill %+v, want cr 10 and 25", a.Primary)
	}
}
