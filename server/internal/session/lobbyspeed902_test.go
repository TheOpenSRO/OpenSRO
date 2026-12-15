package session

import (
	"context"
	"fmt"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 902: the character list re-read the skill reference rows one query
// at a time. Each record's MaxMP / TotalStr / TotalInt reach the character's
// passive set (character.BonusOf -> liveBonus -> charTotals -> passiveOf),
// and computePassives asked GetSkill for every skill id the character ever
// learned: one SELECT per id, per character, again each time the 30 s
// passive cache had lapsed. MEASURED on a live deployment: 22,432 skill
// SELECTs in 22 minutes, about 1.7 ms each, a list of a 3-character account
// taking 1-5 s.
//
// The fix keeps the reference tables in memory once read (refdata.SQLStore:
// one SELECT loads every skill row, and every later GetSkill /
// GetSkillByCode / ListAllSkills is a map read). This test lists a
// 3-character account whose characters each know 300 skill rows (synthetic
// ids and values) through the PostgreSQL refdata store on its own counted
// pool.
//
// N, the bound on the first list's refdata statements, is 1: the one SELECT
// that loads the skills table, shared by every character and every later
// caller. The second list, with the passive sets forgotten again (as after
// their 30 s), issues none. NEGATIVE: before round 902 the first list ran
// 900 skill SELECTs (3 characters x 300 rows) and the second 900 again.
func TestLobbyListRefdataQueries902(t *testing.T) {
	ctx := context.Background()
	const pool = "refdata_r902"
	db, err := txn.OpenNamedPool(inventoryTestDSN(), 8, pool)
	if err != nil {
		t.Fatalf("OpenNamedPool: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ref, err := refdata.NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`TRUNCATE skills`); err != nil {
		t.Fatal(err)
	}
	// 100 skill groups at 3 levels each: two groups in three passive
	// (Basic_Activity 0, a 'cr' run), the rest active rows.
	var rows []refdata.Skill
	var ids []int64
	for g := 0; g < 100; g++ {
		for lvl := 1; lvl <= 3; lvl++ {
			id := int64(902000 + g*10 + lvl)
			row := refdata.Skill{ID: id, GroupID: int64(902000 + g*10), BasicCode: fmt.Sprintf("SKILL_R902_%d_%d", g, lvl),
				BasicLevel: lvl, Activity: 1, ActionKind: 1}
			if g%3 != 0 {
				row.Activity, row.ActionKind = 0, 4
				row.ParamWords = []int32{4, word881("cr"), int32(lvl)}
			}
			rows = append(rows, row)
			ids = append(ids, id)
		}
	}
	if err := ref.ImportSkills(ctx, rows); err != nil {
		t.Fatal(err)
	}

	h := newLobbyHarness(t, testCatalogue(), true)
	known := skill.NewMemStore()
	var firstID int64
	for _, name := range []string{"Aria", "Bram", "Cleo"} {
		c, err := h.chars.Create(ctx, 1, name) // alice is the harness's account 1
		if err != nil {
			t.Fatal(err)
		}
		if firstID == 0 {
			firstID = c.ID
		}
		for _, id := range ids {
			if err := known.Learn(ctx, c.ID, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	passives.Lock()
	oldSkills, oldRef := passives.skills, passives.ref
	passives.skills, passives.ref = known, ref
	passives.m = map[int64]passiveState{}
	passives.Unlock()
	t.Cleanup(func() {
		passives.Lock()
		passives.skills, passives.ref = oldSkills, oldRef
		passives.m = map[int64]passiveState{}
		passives.Unlock()
	})

	count := func() float64 { return metrics.Value("db_queries_total", "pool", pool) }
	list := func() (int, float64) {
		before := count()
		n := len(h.list())
		return n, count() - before
	}
	n, first := list()
	if n != 3 {
		t.Fatalf("listed %d characters, want 3", n)
	}
	const maxFirst = 1
	if first > maxFirst {
		t.Errorf("the first list ran %v refdata statements, want at most %d (one load of the skills table)", first, maxFirst)
	}
	passives.Lock()
	passives.m = map[int64]passiveState{} // as after the passive sets' 30 s
	passives.Unlock()
	_, second := list()
	if second != 0 {
		t.Errorf("the second list ran %v refdata statements, want 0", second)
	}
	t.Logf("refdata statements: the first list %v, the second %v", first, second)
	// The passives really were computed from those rows.
	if got := passiveOf(firstID).totals; len(got) == 0 {
		t.Error("no passive totals: the rows were not read")
	}
}
