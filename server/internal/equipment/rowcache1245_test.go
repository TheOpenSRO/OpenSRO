package equipment

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1245, on the database: readers beside writers that commit and roll
// back never leave a worn set in memory the database does not hold.
func TestKeptWornSetsNeverGoStale(t *testing.T) {
	eq, _ := openTestStores(t)
	eq.CacheRows()
	ctx := context.Background()
	const chars = 3
	for id := int64(1); id <= chars; id++ {
		if err := eq.PutWorn(ctx, id, SlotWeapon, 100, inventory.Instance{Durability: 1, MagParams: []uint64{9}}); err != nil {
			t.Fatal(err)
		}
	}
	undo := errors.New("undone")
	for round := 0; round < 25; round++ {
		var writers, readers sync.WaitGroup
		stop := make(chan struct{})
		for id := int64(1); id <= chars; id++ {
			for r := 0; r < 2; r++ {
				readers.Go(func() {
					for {
						select {
						case <-stop:
							return
						default:
						}
						if _, err := eq.Get(ctx, id); err != nil {
							t.Error(err)
							return
						}
					}
				})
			}
			writers.Go(func() {
				for i := 0; i < 6; i++ {
					n := round*100 + i + 2
					if err := eq.SetDurability(ctx, id, SlotWeapon, n); err != nil {
						t.Error(err)
					}
					// Nothing else writes this character: the writer reads its own.
					if worn, err := eq.Get(ctx, id); err != nil || len(worn) != 1 || worn[0].Durability != n {
						t.Errorf("after writing %d: %+v, %v", n, worn, err)
					}
					err := txn.For(eq).Run(ctx, func(ctx context.Context) error {
						if err := eq.SetDurability(ctx, id, SlotWeapon, n+50); err != nil {
							return err
						}
						if worn, err := eq.Get(ctx, id); err != nil || worn[0].Durability != n+50 {
							t.Errorf("the transaction does not see its own write: %+v, %v", worn, err)
						}
						if i%2 == 0 {
							return undo
						}
						return nil
					})
					want := n
					if i%2 == 1 {
						want = n + 50
					} else if !errors.Is(err, undo) {
						t.Error(err)
					}
					if worn, err := eq.Get(ctx, id); err != nil || worn[0].Durability != want {
						t.Errorf("after the transaction: %+v, %v, want %d", worn, err, want)
					}
				}
			})
		}
		writers.Wait()
		close(stop)
		readers.Wait()
		for id := int64(1); id <= chars; id++ {
			kept, _ := eq.Get(ctx, id)
			held, err := eq.read(ctx, id)
			if err != nil || !reflect.DeepEqual(kept, held) {
				t.Fatalf("round %d, character %d: kept %+v, the database holds %+v (%v)", round, id, kept, held, err)
			}
		}
	}

	// Readers share the kept set (round 1299), an append makes its own, and a
	// row is really kept.
	mine, _ := eq.Get(ctx, 1)
	if again, _ := eq.Get(ctx, 1); &again[0] != &mine[0] {
		t.Fatal("a second read made another set")
	}
	if cap(mine) != len(mine) {
		t.Fatalf("the kept set has room for an append: %d of %d", len(mine), cap(mine))
	}
	if _, err := eq.db.ExecContext(ctx, `UPDATE equipment_slots SET durability = 7777 WHERE character_id = 1`); err != nil {
		t.Fatal(err)
	}
	if worn, _ := eq.Get(ctx, 1); worn[0].Durability == 7777 {
		t.Fatal("the set was read again, nothing is kept")
	}
	eq.ForgetRow(1)
	if worn, _ := eq.Get(ctx, 1); worn[0].Durability != 7777 {
		t.Fatal("ForgetRow did not have it read again")
	}
}

// Round 1262: shots beside each other and in transactions that fail leave the
// count the database has.
func TestSpentAmmunitionIsKeptRight(t *testing.T) {
	eq, _ := openTestStores(t)
	eq.CacheRows()
	ctx := context.Background()
	if err := eq.PutWorn(ctx, 1, SlotShield, 100, inventory.Instance{}); err != nil {
		t.Fatal(err)
	}
	if _, err := eq.db.Exec(`UPDATE equipment_slots SET quantity = 500 WHERE character_id = 1`); err != nil {
		t.Fatal(err)
	}
	check := func(when string, want int) {
		t.Helper()
		for range 2 { // from the store, then from what it kept
			if worn, err := eq.Get(ctx, 1); err != nil || len(worn) != 1 || worn[0].Quantity != want {
				t.Fatalf("%s: %+v %v, want %d", when, worn, err, want)
			}
		}
	}
	check("before", 500)
	held, _ := eq.Get(ctx, 1)
	for i := range 20 {
		if left, err := eq.SpendWorn(ctx, 1, SlotShield, 1); err != nil || left != 499-i {
			t.Fatal(left, err)
		}
		check("after a shot", 499-i)
	}
	if held[0].Quantity != 500 {
		t.Errorf("a set somebody holds changed under them: %d", held[0].Quantity)
	}
	if _, _, ok := eq.rows.Get(ctx, 1); !ok {
		t.Error("a shot dropped the kept set")
	}
	var shots sync.WaitGroup
	for range 4 {
		shots.Go(func() {
			for range 10 {
				if _, err := eq.SpendWorn(ctx, 1, SlotShield, 1); err != nil {
					t.Error(err)
				}
				_, _ = eq.Get(ctx, 1)
			}
		})
	}
	shots.Wait()
	check("after four at once", 440)
	undo := errors.New("undone")
	_ = txn.For(eq).Run(ctx, func(ctx context.Context) error {
		if _, err := eq.SpendWorn(ctx, 1, SlotShield, 5); err != nil {
			t.Error(err)
		}
		return undo
	})
	check("after one undone", 440)
}
