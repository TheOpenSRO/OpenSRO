package character

import (
	"context"
	"testing"
)

// Round 1265: a bag's size is kept between reads, and a change of it, one
// refused and one made elsewhere are all seen as they should be.
func TestKeptBagSizes(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	ctx := context.Background()
	c, err := s.Create(ctx, 1, "Bagger")
	if err != nil {
		t.Fatal(err)
	}
	want := func(when string, n int) {
		t.Helper()
		if got, err := s.InventorySize(ctx, c.ID); err != nil || got != n {
			t.Fatalf("%s: %d %v, want %d", when, got, err, n)
		}
	}
	want("a new character", 0)
	if err := s.SetInventorySize(ctx, c.ID, 64); err != nil {
		t.Fatal(err)
	}
	want("set", 64)
	want("kept", 64)
	if n, err := s.ExpandInventory(ctx, c.ID, 32, 32, 96); err != nil || n != 96 {
		t.Fatal(n, err)
	}
	want("expanded", 96)
	if _, err := s.ExpandInventory(ctx, c.ID, 32, 32, 96); err == nil {
		t.Fatal("expanded past the ceiling")
	}
	want("a refused one", 96)
	if _, err := s.db.ExecContext(ctx, `UPDATE characters SET inventory_size = 40 WHERE id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	want("changed outside", 96)
	s.ForgetRow(c.ID)
	want("after an entry", 40)
}
