package character

import (
	"context"
	"testing"
)

// Round 1245: a kept character row follows every change the store makes, and
// a caller's changes to its copy stay its own.
func TestKeptRowsFollowTheStoresWrites(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	ctx := context.Background()
	c, err := s.Create(ctx, 1, "Kept")
	if err != nil {
		t.Fatal(err)
	}
	get := func() *Character {
		t.Helper()
		got, err := s.GetByID(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	start := get()
	get().Gold = -5
	if got := get(); got.Gold != start.Gold {
		t.Fatalf("a caller changed the kept row: %d gold", got.Gold)
	}
	if err := s.AddGold(ctx, c.ID, 40); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.Gold != start.Gold+40 {
		t.Fatalf("gold %d after AddGold, want %d", got.Gold, start.Gold+40)
	}
	left, _, err := s.ApplyDamage(ctx, c.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := get(); got.HP != left {
		t.Fatalf("%d HP after ApplyDamage, want %d", got.HP, left)
	}
	if err := s.SavePosition(ctx, c.ID, "z", "f", 1, 2, 3); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.PosX != 1 || got.Zone != "z" {
		t.Fatalf("the position was not followed: %+v", got)
	}
	if err := s.Rename(ctx, c.ID, "Kept2"); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.Name != "Kept2" {
		t.Fatalf("name %q after Rename", got.Name)
	}
	if err := s.Delete(ctx, 1, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetByID(ctx, c.ID); err != ErrNotFound {
		t.Fatalf("a deleted character: %v, want ErrNotFound", err)
	}
}
