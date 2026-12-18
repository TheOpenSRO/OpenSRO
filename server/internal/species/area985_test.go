package species

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

func TestMonsterAreaInSkillList(t *testing.T) {
	efr := skillparam.WordOf("efr")
	rows := map[int64]*refdata.Skill{
		100: {Offensive: true, ParamWords: []int32{0, efr, 1, 1, 5, 1, 0, 24, efr, 1, 2, 20, 4, 35, 24, efr, 2, 1, 1, 1, 1, 1}},
		101: {Offensive: true, ParamWords: []int32{0, efr, 1, 1, 20, 4, 0, 16}},
		102: {Offensive: false, ParamWords: []int32{0, efr, 1, 1, 20, 4, 0, 24}},
		103: {Offensive: true, ParamWords: []int32{0, efr, 3, 1, 20, 4, 0, 24}},
		104: {Offensive: true},
	}
	lookup := RefdataLookup(func(id int64) (*refdata.Skill, error) { return rows[id], nil })
	a := Row{Skills: [10]int64{100, 101, 102, 103, 104}}.Attacks(lookup)
	if got, want := a.Primary.Area, (combat.SkillArea{Kind: 2, Radius: 20, Limit: 4, Falloff: 35}); got != want {
		t.Fatalf("primary area %+v, want %+v", got, want)
	}
	for _, sk := range a.Skills[1:] {
		if sk.Area.Kind != 0 {
			t.Errorf("skill %d must stay single-target: %+v", sk.ID, sk.Area)
		}
	}
}
