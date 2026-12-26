package character

import (
	"context"
	"fmt"
	"testing"
)

// TestQuickSlots (round 1151): both stores keep a bar by slot, replace a slot,
// and keep an emptied one.
func TestQuickSlots(t *testing.T) {
	ctx := context.Background()
	for name, store := range map[string]interface {
		Store
		QuickSlotStore
	}{"mem": NewMemStore(), "sql": openTestSQLStore(t)} {
		c, err := store.Create(ctx, 1, "Aria")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if bar, err := store.QuickSlots(ctx, c.ID); err != nil || len(bar) != 0 {
			t.Errorf("%s: a new character's bar %v, %v", name, bar, err)
		}
		for _, q := range []QuickSlot{{250, 0x49, 4294967295}, {3, 0x4a, 1006}, {3, 0, 0}} {
			if err := store.SetQuickSlot(ctx, c.ID, q); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		bar, err := store.QuickSlots(ctx, c.ID)
		if got := fmt.Sprint(bar); err != nil || got != "[{3 0 0} {250 73 4294967295}]" {
			t.Errorf("%s: %s, %v", name, got, err)
		}
		if err := store.SetQuickSlot(ctx, 987654, QuickSlot{Slot: 1}); err == nil {
			t.Errorf("%s: a slot of no character was stored", name)
		}
	}
}
