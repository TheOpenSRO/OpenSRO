package inventory

import (
	"context"
	"testing"
)

// Round 1262: a slot within the bag's size, and a listing in hand, answer
// what asking for the highest held slot answers.
func TestReachWithoutAskingAgain(t *testing.T) {
	s := openTestSQLStore(t, stubMaxStacks{3400: 1})
	ctx := context.Background()
	s.SetKeepHeld(nil)
	size := 10
	s.SetCapacityFunc(func(context.Context, int64) int { return size })
	for range 7 {
		if err := s.AddItemInstance(ctx, 1, 3400, 1, Instance{Durability: 5}); err != nil {
			t.Fatal(err)
		}
	}
	for _, size = range []int{3, 7, 10} { // below, at and above what it holds
		slots, err := s.List(ctx, 1)
		if err != nil || len(slots) != 7 {
			t.Fatalf("the bag: %d slots, %v", len(slots), err)
		}
		reach := s.CapacityFor(ctx, 1)
		if want := max(size, 7); reach != want {
			t.Fatalf("size %d: reach %d, want %d", size, reach, want)
		}
		if got := CapacityHolding(ctx, s, 1, slots); got != reach {
			t.Errorf("size %d: %d from the listing, %d from the store", size, got, reach)
		}
		for slot := -1; slot < 13; slot++ {
			if got, want := s.reachable(ctx, 1, slot), slot >= 0 && slot < reach; got != want {
				t.Errorf("size %d slot %d: reachable %v, want %v", size, slot, got, want)
			}
		}
	}
}
