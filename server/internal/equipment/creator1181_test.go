package equipment

import (
	"context"
	"errors"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1181: the instance's name string stays with a piece put on, read,
// changed and taken off, in both stores; PutWorn takes an empty slot only.
func TestCreator1181StaysWithWornGear(t *testing.T) {
	ctx := context.Background()
	mem := inventory.NewMemStore(stubMaxStacks{100: 1, 200: 1})
	sqlEq, sqlInv := openTestStores(t)
	for name, s := range map[string]struct {
		eq interface {
			Store
			Dresser
			InstanceSetter
		}
		inv inventory.Store
	}{"mem": {NewMemStore(mem), mem}, "sql": {sqlEq, sqlInv}} {
		mark := inventory.Instance{Durability: 50, OptLevel: 5, Creator: inventory.AutoGear}
		if err := s.inv.AddItemInstance(ctx, 1, 100, 1, mark); err != nil {
			t.Fatal(name, err)
		}
		if err := s.eq.Equip(ctx, 1, SlotWeapon, 0); err != nil {
			t.Fatal(name, err)
		}
		on, err := s.eq.Get(ctx, 1)
		if err != nil || len(on) != 1 || !on[0].Instance().Equal(mark) {
			t.Fatalf("%s: worn %+v %v", name, on, err)
		}
		if err := s.eq.PutWorn(ctx, 1, SlotWeapon, 200, mark); !errors.Is(err, ErrSlotTaken) {
			t.Fatalf("%s: a worn slot: %v", name, err)
		}
		mark.OptLevel = 6
		if err := s.eq.SetInstance(ctx, 1, SlotWeapon, mark); err != nil {
			t.Fatal(name, err)
		}
		if err := s.eq.Unequip(ctx, 1, SlotWeapon); err != nil {
			t.Fatal(name, err)
		}
		if b, err := s.inv.List(ctx, 1); err != nil || len(b) != 1 || !b[0].Instance().Equal(mark) {
			t.Fatalf("%s: taken off %+v %v", name, b, err)
		}
		if err := s.eq.PutWorn(ctx, 1, SlotHelm, 200, mark); err != nil {
			t.Fatal(name, err)
		}
		if on, _ := s.eq.Get(ctx, 1); len(on) != 1 || on[0].Slot != SlotHelm || on[0].ItemID != 200 || on[0].Count() != 1 || !on[0].Instance().Equal(mark) {
			t.Fatalf("%s: put on %+v", name, on)
		}
	}
	// In a transaction that fails, neither PutWorn nor DiscardWorn stays.
	boom := errors.New("boom")
	err := txn.For(sqlEq).Run(ctx, func(ctx context.Context) error {
		if err := sqlEq.DiscardWorn(ctx, 1, SlotHelm); err != nil {
			return err
		}
		if err := sqlEq.PutWorn(ctx, 1, SlotMail, 200, inventory.Instance{}); err != nil {
			return err
		}
		return boom
	})
	if on, _ := sqlEq.Get(ctx, 1); !errors.Is(err, boom) || len(on) != 1 || on[0].Slot != SlotHelm {
		t.Fatalf("rolled back: %v %+v", err, on)
	}
}
