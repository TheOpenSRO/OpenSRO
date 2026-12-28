package refdata

import (
	"context"
	"testing"
)

// Round 1258: the drop rows are read once, and an import is seen at once.
func TestDropRowsAreKeptUntilAnImport(t *testing.T) {
	s := openTestSQLStore(t)
	ctx := context.Background()
	const monster, group = 12580001, 12580002
	read := func() (int, int) {
		t.Helper()
		d, err := s.GetMonsterDrops(ctx, monster)
		if err != nil {
			t.Fatal(err)
		}
		e, err := s.GetDropGroupEntries(ctx, group)
		if err != nil {
			t.Fatal(err)
		}
		return len(d), len(e)
	}
	if d, e := read(); d != 0 || e != 0 {
		t.Fatalf("%d drops and %d entries before the import", d, e)
	}
	if err := s.ImportMonsterDrops(ctx, []MonsterDrop{{MonsterID: monster, ItemGroupID: group, DropRatio: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportDropGroupEntries(ctx, []DropGroupEntry{{GroupID: group, ItemID: 5, SelectRatio: 1}, {GroupID: group, ItemID: 6, SelectRatio: 1}}); err != nil {
		t.Fatal(err)
	}
	if d, e := read(); d != 1 || e != 2 {
		t.Fatalf("%d drops and %d entries after the import, want 1 and 2", d, e)
	}
	if _, err := s.db.Exec(`DELETE FROM drop_group_entries WHERE group_id = $1`, group); err != nil {
		t.Fatal(err)
	}
	if _, e := read(); e != 2 {
		t.Fatalf("%d entries: they were read again", e)
	}
	if _, err := s.db.Exec(`DELETE FROM monster_drops WHERE monster_id = $1`, monster); err != nil {
		t.Fatal(err)
	}
}
