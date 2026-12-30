package refdata

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// Round 743's review, F3: item rows are cached once read, and an import
// replaces what the cache holds. Every reader gets the one record, no copy
// (round 1299).
func TestItemCache(t *testing.T) {
	s := openTestSQLStore(t)
	ctx := context.Background()
	if err := s.ImportItems(ctx, []Item{{ID: 7, MaxStack: 5, DurabilityMin: 10, DurabilityMax: 20}}); err != nil {
		t.Fatalf("ImportItems: %v", err)
	}
	a, err := s.GetItem(ctx, 7)
	if err != nil || a.MaxStack != 5 {
		t.Fatalf("GetItem: %+v %v", a, err)
	}
	if b, _ := s.GetItem(ctx, 7); b != a {
		t.Fatal("a second read made another record")
	}
	if n := testing.AllocsPerRun(100, func() { _, _ = s.GetItem(ctx, 7) }); n != 0 {
		t.Fatalf("a read asks for memory %v times", n)
	}
	if _, err := s.db.Exec(`UPDATE items SET max_stack = 50 WHERE id = 7`); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.GetMaxStack(ctx, 7); n != 5 {
		t.Fatalf("GetMaxStack read the table again: %d, want the cached 5", n)
	}
	if err := s.ImportItems(ctx, []Item{{ID: 7, MaxStack: 8}}); err != nil {
		t.Fatalf("ImportItems: %v", err)
	}
	if n, _ := s.GetMaxStack(ctx, 7); n != 8 {
		t.Fatalf("after an import: %d, want 8", n)
	}
	if _, _, ok, _ := s.DurabilityRange(ctx, 7); ok {
		t.Fatal("the imported row has no durability")
	}
	if n, err := s.GetMaxStack(ctx, 12345); n != 0 || err != nil {
		t.Fatalf("an unknown item: %d %v, want 0 and no error", n, err)
	}
}

// The live stack sizes reach a shared record as soon as they are set, and are
// gone from it when they are taken back; a record already handed out keeps
// what it said, and an item of no category is the table's own (round 1299).
func TestSharedItemsFollowTheStackSizes(t *testing.T) {
	s := openTestSQLStore(t)
	ctx := context.Background()
	if err := s.ImportItems(ctx, []Item{
		{ID: 7, MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1},
		{ID: 8, MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(settings.Reset)
	set := func(raw string) {
		t.Helper()
		var bad error
		_, err := settings.Update(func(s *settings.Settings) {
			bad = settings.Apply(s, map[string]json.RawMessage{"stack_sizes": json.RawMessage(raw)})
		})
		if err != nil || bad != nil {
			t.Fatal(err, bad)
		}
	}
	max := func(id int64) (*Item, int) {
		t.Helper()
		it, err := s.GetItem(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return it, it.MaxStack
	}
	potion, n := max(7)
	sword, _ := max(8)
	if n != 50 {
		t.Fatalf("a potion stacks to %d, want its own 50", n)
	}
	set(`{"hp_potions": 1000}`)
	if _, n := max(7); n != 1000 || potion.MaxStack != 50 {
		t.Fatalf("set to 1000: %d, and the record read before says %d", n, potion.MaxStack)
	}
	if it, _ := max(8); it != sword {
		t.Fatal("a sword was copied for a setting that is not its own")
	}
	set(`{"hp_potions": 2000}`)
	if _, n := max(7); n != 2000 {
		t.Fatalf("set to 2000: %d", n)
	}
	settings.Reset()
	if it, n := max(7); n != 50 || it != potion {
		t.Fatalf("taken back: %d, the table's own record: %v", n, it == potion)
	}
}
