package main

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

// Round 1031: a Summon_C boss's columns are filed by shape, its shape change
// is known, and a trigger that summons keeps its tuples.
func TestBuildUniqueAIByShape(t *testing.T) {
	tab := synthSpeciesSkills(t, [][6]string{
		{"7301", "MOB_SD_SYNMASK", "3", "110", "299360", "1"},
		{"7302", "MOB_SD_SYNHELPER", "0", "30", "2000", "1"},
	}, [][species.NumSkills]int64{{1, 2, 3, 4}, {1}})
	lookup := func(id int64) (species.SkillRow, bool) {
		return species.SkillRow{ReuseMs: 3000, Range: 200, AttMin: int(id), AttMax: int(id), Chance: 100, ChanceKnown: true}, id >= 1 && id <= 4
	}
	db := nest.NewDB(nil, nil, nil)
	db.SetSkills(map[int64]*nest.SkillRow{
		1: {ID: 1, Code: "FIRST", AIType: 'P'},
		2: {ID: 2, Code: "CHANGE", AIType: 'P', Shape: nest.ShapeSecond},
		3: {ID: 3, Code: "SECOND", AIType: 'X'},
		4: {ID: 4, Code: "CALL", AIType: 'X', Summon: true, Tuples: []nest.SummonTuple{{RefObjID: 7302, Min: 3, Max: 3}, {}}},
	})
	const tacID = 0x970e
	db.AISkills = map[int64][]nest.AISkillRow{tacID: {
		{TacticsID: tacID, SkillCode: "CHANGE", Data: 60}, {TacticsID: tacID, SkillCode: "CALL", Type: 1, Data: 1000}}}
	row, _ := tab.ByID(7301)
	minions := &minionCatalog{table: tab, lookup: lookup, db: db, byID: map[int64]*combat.MinionSpec{}}
	u := buildUniqueAI(row, &nest.TacticsRow{ID: tacID}, db, lookup, minions)
	if u.summon == nil || u.summon.Kind != combat.SummonKindC {
		t.Fatalf("selector %+v, want Summon_C", u.summon)
	}
	if len(u.attacks) != 2 || u.attacks[0].ID != 1 || u.attacks[0].Form != 0 || u.attacks[1].ID != 3 || u.attacks[1].Form != nest.ShapeSecond {
		t.Fatalf("attacks %+v", u.attacks)
	}
	if len(u.triggers) != 2 || u.triggers[0].Skill.Shape != nest.ShapeSecond || u.triggers[0].Skill.Form != 0 || u.triggers[0].Summon != nil {
		t.Fatalf("triggers %+v", u.triggers)
	}
	call := u.triggers[1]
	if call.Skill.Form != nest.ShapeSecond || call.Summon == nil || len(call.Summon.Tuples) != 1 || call.Summon.Tuples[0].Max != 3 || call.Summon.Tuples[0].Minion == nil {
		t.Fatalf("the summoning trigger %+v", call)
	}
}

// An instance's boss gets them whichever way it comes in; a lesser monster and
// a boss with nothing filed keep their plain list.
func TestInstanceBossAI(t *testing.T) {
	tab := synthSpeciesSkills(t, [][6]string{
		{"7301", "MOB_SD_SYNMASK", "3", "110", "299360", "1"},
		{"7302", "MOB_SD_SYNHELPER", "0", "30", "2000", "1"},
	}, [][species.NumSkills]int64{{1, 2}, {1, 2}})
	lookup := func(id int64) (species.SkillRow, bool) {
		return species.SkillRow{ReuseMs: 3000, Range: 200, Chance: 100, ChanceKnown: true}, id == 1 || id == 2
	}
	db := nest.NewDB(nil, nil, nil)
	db.SetSkills(map[int64]*nest.SkillRow{1: {ID: 1, Code: "HIT", AIType: 'P'}, 2: {ID: 2, Code: "RAGE", AIType: 'P'}})
	db.AISkills = map[int64][]nest.AISkillRow{50: {{TacticsID: 50, SkillCode: "RAGE", Data: 30}}}
	b := &gameWorldBuild{db: db, table: tab, lookup: lookup}
	for _, c := range []struct {
		id, tactics        int64
		attacks, triggered int
		byShape            bool
	}{{7301, 0x9722, 2, 0, true}, {7301, 50, 1, 1, false}, {7301, 51, 2, 0, false}, {7302, 50, 2, 0, false}} {
		row, _ := tab.ByID(c.id)
		spec, _ := specFromRow(monsterSpec{}, row, lookup)
		d := hatchDataOf(spec)
		b.applyBossAI(d, row, &nest.TacticsRow{ID: c.tactics})
		byShape := d.species.Summon != nil && d.species.Summon.Kind == combat.SummonKindC
		if len(d.species.Skills) != c.attacks || len(d.species.Triggers) != c.triggered || byShape != c.byShape {
			t.Errorf("species %d under tactics %d: %d attacks, %d triggers, by shape %v; want %+v",
				c.id, c.tactics, len(d.species.Skills), len(d.species.Triggers), byShape, c)
		}
	}
}
