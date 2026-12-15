package refdata

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
)

// Round 902: the skills table is read once and kept (as the items table is).
// A caller's copy is its own, the table is not read again, a code resolves to
// its lowest id, an unknown id or code is not found, and an import replaces
// what the cache holds. NEGATIVE: before round 902 GetSkill read the row
// again on every call, so the UPDATE below showed through.
func TestSkillTableCache902(t *testing.T) {
	s := openTestSQLStore(t)
	ctx := context.Background()
	rows := []Skill{
		{ID: 9021, BasicCode: "SKILL_R902_A", BasicLevel: 1, ParamWords: []int32{4, 1, 2}},
		{ID: 9022, BasicCode: "SKILL_R902_A", BasicLevel: 2},
		{ID: 9023, BasicCode: "SKILL_R902_B", BasicLevel: 3},
	}
	if err := s.ImportSkills(ctx, rows); err != nil {
		t.Fatalf("ImportSkills: %v", err)
	}
	a, err := s.GetSkill(ctx, 9021)
	if err != nil || a.BasicLevel != 1 || len(a.ParamWords) != 3 {
		t.Fatalf("GetSkill: %+v %v", a, err)
	}
	a.BasicLevel = 99 // a caller's change stays the caller's
	if b, _ := s.GetSkill(ctx, 9021); b.BasicLevel != 1 {
		t.Fatalf("GetSkill after a caller's change: %d, want 1", b.BasicLevel)
	}
	if _, err := s.db.Exec(`UPDATE skills SET basic_level = 50 WHERE id = 9021`); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.GetSkill(ctx, 9021); b.BasicLevel != 1 {
		t.Fatalf("GetSkill read the table again: %d, want the cached 1", b.BasicLevel)
	}
	if b, err := s.GetSkillByCode(ctx, "SKILL_R902_A"); err != nil || b.ID != 9021 {
		t.Fatalf("GetSkillByCode: %+v %v, want the lowest id 9021", b, err)
	}
	if _, err := s.GetSkill(ctx, 12345); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("an unknown skill: %v, want sql.ErrNoRows", err)
	}
	if _, err := s.GetSkillByCode(ctx, "SKILL_R902_NONE"); err == nil {
		t.Fatal("an unknown code was found")
	}
	all, err := s.ListAllSkills(ctx)
	if err != nil || len(all) != 3 || all[0].ID != 9021 || all[2].ID != 9023 {
		t.Fatalf("ListAllSkills: %d rows %v", len(all), err)
	}
	all[0].BasicLevel = 77
	if b, _ := s.GetSkill(ctx, 9021); b.BasicLevel != 1 {
		t.Fatalf("a listed row's change reached the cache: %d", b.BasicLevel)
	}
	if err := s.ImportSkills(ctx, []Skill{{ID: 9021, BasicCode: "SKILL_R902_A", BasicLevel: 7}}); err != nil {
		t.Fatalf("ImportSkills: %v", err)
	}
	if b, _ := s.GetSkill(ctx, 9021); b.BasicLevel != 7 {
		t.Fatalf("after an import: %d, want 7", b.BasicLevel)
	}

	// Concurrent first readers share one load.
	if err := s.ImportSkills(ctx, rows); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b, err := s.GetSkill(ctx, 9023); err != nil || b.BasicLevel != 3 {
				t.Errorf("concurrent GetSkill: %+v %v", b, err)
			}
		}()
	}
	wg.Wait()
}

// Round 902: an item code resolves in memory too, to its lowest id.
func TestItemByCodeCache902(t *testing.T) {
	s := openTestSQLStore(t)
	ctx := context.Background()
	if err := s.ImportItems(ctx, []Item{{ID: 9032, CodeName: "ITEM_R902"}, {ID: 9031, CodeName: "ITEM_R902"}, {ID: 9033}}); err != nil {
		t.Fatal(err)
	}
	if it, err := s.GetItemByCode(ctx, "ITEM_R902"); err != nil || it.ID != 9031 {
		t.Fatalf("GetItemByCode: %+v %v, want the lowest id 9031", it, err)
	}
	if _, err := s.GetItemByCode(ctx, "ITEM_R902_NONE"); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("an unknown code: %v, want ErrItemNotFound", err)
	}
	all, err := s.ListAll(ctx)
	if err != nil || len(all) != 3 || all[0].ID != 9031 {
		t.Fatalf("ListAll: %d %v", len(all), err)
	}
}
