package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

func TestUniqueBuildGate(t *testing.T) {
	c := character.Character{ID: 985311}
	for _, tc := range []struct {
		str, intel             int
		strength, intelligence bool
	}{
		{31, 30, true, false}, {30, 31, false, true}, {30, 30, true, true},
	} {
		c.Str, c.Int = tc.str, tc.intel
		c.CacheBaseStats()
		for build, want := range map[combat.UniqueBuild]bool{combat.UniqueSTR: tc.strength, combat.UniqueINT: tc.intelligence, combat.UniqueAny: true} {
			m := combat.Monster{UniqueBuild: build, Name: "Custom [INT]", CodeName: "MOB_TEST_STR", Rarity: combat.RarityUnique}
			if uniqueBuildAllows(c.ID, m) != want {
				t.Errorf("build %d/%d vs %d, want %v", tc.str, tc.intel, build, want)
			}
		}
	}
}

func TestUniqueBuildDirectAndSplash(t *testing.T) {
	w := startR785World(t)
	if err := w.chars.SetLeveling(context.Background(), w.aria, 1, 0, 0, 23, 20); err != nil {
		t.Fatal(err)
	}
	boss := func(build combat.UniqueBuild, x float64) *combat.Monster {
		return w.monsters.SpawnSpecies(w.me.Zone, combat.Species{Name: "Synthetic", Level: 1, Rarity: combat.RarityUnique, UniqueBuild: build}, w.me.Pos.X+x, w.me.Pos.Y, w.me.Pos.Z, 100000, 0, 0, 0)
	}
	wrong, right := boss(combat.UniqueINT, 10), boss(combat.UniqueSTR, 15)
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: r785AoE, TargetMonsterID: wrong.ID}).Encode())
	result, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || result.Error != uniqueBuildRefusal(*wrong) {
		t.Fatalf("wrong build: %+v %v", result, err)
	}
	a := w.spawn(18, 0, 100000)
	b := w.spawn(20, 0, 100000)
	ar := w.cast(t, &UseSkillRequest{SkillID: r785AoE, TargetMonsterID: right.ID})
	if ar.Action == nil || len(ar.Action.Targets) != 3 {
		t.Fatalf("wrong build consumed an area slot: %+v", ar.Action)
	}
	for _, id := range []int64{wrong.ID, right.ID, a, b} {
		m, _ := w.monsters.Get(id)
		if (m.HP == m.MaxHP) != (id == wrong.ID) {
			t.Errorf("target %d has %d / %d", id, m.HP, m.MaxHP)
		}
	}
}
