package main

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

// Round 1292: a unique a GM spawns fights with its own row's skills, filed as
// the rotation files them, and keeps the plain name /spawnunique is typed with.
func TestGMUniquesFight1292(t *testing.T) {
	tab := synthSpeciesSkills(t, [][6]string{
		{"1954", "MOB_CH_TIGERWOMAN", "3", "110", "299360", "1"},
		{"7201", "MOB_CH_SYNWHITETIGER", "0", "30", "2000", "1"},
	}, [][species.NumSkills]int64{{196, 3049, 3050, 12087}, {196}})
	skills := map[int64]species.SkillRow{
		196:   {ReuseMs: 3000, Range: 10, AttMin: 5, AttMax: 6, Chance: 100, ChanceKnown: true},
		3049:  {ReuseMs: 500, Chance: 80, ChanceKnown: true},
		3050:  {ReuseMs: 500, Chance: 60, ChanceKnown: true},
		12087: {ReuseMs: 2666, Range: 10, AttMin: 9, AttMax: 9, Chance: 100, ChanceKnown: true},
	}
	lookup := func(id int64) (species.SkillRow, bool) { r, ok := skills[id]; return r, ok }
	summons := map[int64]*nest.SkillRow{
		196:   {ID: 196, Code: "MSKILL_SYN_ATTACK01"},
		12087: {ID: 12087, Code: "MSKILL_SYN_ATTACK05"},
		3049:  {ID: 3049, Code: "MSKILL_SYN_SUMMON01", Summon: true, Tuples: []nest.SummonTuple{{RefObjID: 7201, Min: 2, Max: 3}}},
		3050:  {ID: 3050, Code: "MSKILL_SYN_SUMMON02", Summon: true, Tuples: []nest.SummonTuple{{RefObjID: 7201}}},
	}
	nests := func(obj int64, withSkills bool) *nest.DB {
		db := nest.NewDB(map[int64]*nest.TacticsRow{33: {ID: 33, ObjID: obj}}, nil, nil)
		if withSkills {
			db.SetSkills(summons)
			db.AISkills = map[int64][]nest.AISkillRow{33: {{TacticsID: 33, SkillCode: "MSKILL_SYN_ATTACK05", Type: 0, Data: 50}}}
		}
		return db
	}
	tiger := func(us []gm.Species) gm.Species {
		t.Helper()
		if len(us) != len(uniqueSpecs) {
			t.Fatalf("%d uniques, want %d", len(us), len(uniqueSpecs))
		}
		if us[0].RefObjID != 1954 || us[0].Name != "Tiger Girl" {
			t.Fatalf("the first unique is %q (%d)", us[0].Name, us[0].RefObjID)
		}
		return us[0]
	}
	attacks := func(sp combat.Species) (ids []int64) {
		for _, sk := range sp.Skills {
			ids = append(ids, sk.ID)
		}
		return ids
	}

	// With the nest database: the attack alone on the list, the summons and
	// the trigger in their own places.
	u := tiger(gmUniques(tab, lookup, nests(1954, true)))
	if u.AttackReuseMs != 3000 || u.AttackRange != 10 || u.AttackMin != 5 || u.AttackMax != 6 {
		t.Errorf("the attack %d ms, range %d, %d-%d", u.AttackReuseMs, u.AttackRange, u.AttackMin, u.AttackMax)
	}
	if ids := attacks(u.Species); len(ids) != 1 || ids[0] != 196 {
		t.Errorf("the attack list %v, want only 196", ids)
	}
	if u.Summon == nil || u.Summon.Kind != combat.SummonKindA || len(u.Triggers) != 1 {
		t.Errorf("summon %+v, %d triggers", u.Summon, len(u.Triggers))
	}

	// Without one, without its skills, or with no tactics row for the unique:
	// only the skills with an attack value.
	for name, db := range map[string]*nest.DB{"no nest database": nil, "no skills in it": nests(1954, false), "no tactics row": nests(7201, true)} {
		u := tiger(gmUniques(tab, lookup, db))
		if ids := attacks(u.Species); len(ids) != 2 || ids[0] != 196 || ids[1] != 12087 || u.AttackReuseMs != 3000 {
			t.Errorf("%s: the attack list %v, reuse %d", name, ids, u.AttackReuseMs)
		}
		if u.Summon != nil || len(u.Triggers) != 0 {
			t.Errorf("%s: summon %+v, %d triggers", name, u.Summon, len(u.Triggers))
		}
	}

	// Without the monster table: the typed numbers, as before.
	for i, u := range gmUniques(nil, nil, nil) {
		s := uniqueSpecs[i]
		attack, gold := monsterStatsForLevel(s.Level, s.Rarity)
		if u.Name != s.Name || u.MaxHP != s.MaxHP || u.Defense != s.Defense || u.Attack != attack || u.Gold != gold || u.AttackReuseMs != 0 || len(u.Skills) != 0 {
			t.Errorf("%s changed without a table: %+v", s.Name, u)
		}
	}

	// The command finds it by its plain name, and what it puts down can swing.
	hub := combat.NewHub()
	deps := &gm.Deps{Monsters: hub, Uniques: gmUniques(tab, lookup, nests(1954, true))}
	r := deps.Run(context.Background(), gm.Actor{Name: "Tess", Zone: "jangan"}, "/spawnunique tiger girl")
	if r.Refused || len(r.SpawnedMonsterIDs) != 1 {
		t.Fatalf("/spawnunique tiger girl: %+v", r)
	}
	m, ok := hub.Get(r.SpawnedMonsterIDs[0])
	if !ok || m.AttackReuseMs != 3000 || len(m.Skills) != 1 || m.Summon == nil {
		t.Errorf("the spawned unique %+v", m)
	}
}
