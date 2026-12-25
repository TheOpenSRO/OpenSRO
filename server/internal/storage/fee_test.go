package storage

import (
	"context"
	"errors"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

type feeItems map[int64]int64

func (f feeItems) GetItem(_ context.Context, id int64) (*refdata.Item, error) {
	fee, ok := f[id]
	if !ok {
		return nil, errors.New("no such item")
	}
	return &refdata.Item{ID: id, KeepingFee: fee, CanTrade: true, StoreFlags: refdata.StoreFlagsDefault}, nil
}

// Round 728: the server's fee, KeepingFee x the count clamped to
// 1..10,000,000 (READ, gs:0x524160 / 0x524300).
func TestDepositFeeArithmetic(t *testing.T) {
	cases := []struct {
		fee   int64
		count int
		want  int64
	}{
		{0, 1, 1}, {0, 50, 1}, {11, 1, 11}, {11, 3, 33}, {21, 0, 1},
		// ITEM_ETC_ARCHEMY_ATTRSTONE_ER_11: 2,500 x 10,000 is charged the cap.
		{2500, 10000, DepositFeeCap}, {1000, 10000, DepositFeeCap}, {999, 10000, 9_990_000},
	}
	for _, c := range cases {
		if got := DepositFee(c.fee, c.count); got != c.want {
			t.Errorf("DepositFee(%d, %d) = %d, want %d", c.fee, c.count, got, c.want)
		}
	}
}

func TestDepositChargesTheFeeOnWhatMoves(t *testing.T) {
	ctx := context.Background()
	const item = int64(100)
	f := newFixture(t)
	f.svc.Items = feeItems{item: 11}
	cid := f.aria.ID
	if err := f.svc.Bag.AddItem(ctx, cid, item, 5); err != nil {
		t.Fatal(err)
	}
	before, _ := f.chars.GetByID(ctx, cid)
	// Asking for 9 of a stack of 5 moves 5 and is charged for 5.
	if err := f.svc.Deposit(ctx, cid, slotOf(t, f.svc.Bag, cid, item).Index, 9); err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	after, _ := f.chars.GetByID(ctx, cid)
	if before.Gold-after.Gold != 55 {
		t.Fatalf("charged %d, want 55 (11 x 5)", before.Gold-after.Gold)
	}
}

func TestDepositShortOfTheFeeMovesNothing(t *testing.T) {
	ctx := context.Background()
	const item = int64(100)
	f := newFixture(t)
	f.svc.Items = feeItems{item: 1_000_000_000}
	cid := f.aria.ID
	if err := f.svc.Bag.AddItem(ctx, cid, item, 1); err != nil {
		t.Fatal(err)
	}
	err := f.svc.Deposit(ctx, cid, slotOf(t, f.svc.Bag, cid, item).Index, 1)
	if !errors.Is(err, character.ErrInsufficientGold) {
		t.Fatalf("Deposit = %v, want ErrInsufficientGold", err)
	}
	if got := slotOf(t, f.svc.Bag, cid, item).Quantity; got != 1 {
		t.Fatalf("bag has %d after a refused deposit, want 1", got)
	}
	if rows, _ := f.svc.Warehouse.List(ctx, f.account.ID); len(rows) != 0 {
		t.Fatalf("warehouse got %+v from a refused deposit", rows)
	}
}

// With no item lookup the warehouse charges nothing, as before the fee.
func TestDepositWithoutItemsChargesNothing(t *testing.T) {
	ctx := context.Background()
	const item = int64(100)
	f := newFixture(t)
	cid := f.aria.ID
	if err := f.svc.Bag.AddItem(ctx, cid, item, 1); err != nil {
		t.Fatal(err)
	}
	before, _ := f.chars.GetByID(ctx, cid)
	if err := f.svc.Deposit(ctx, cid, slotOf(t, f.svc.Bag, cid, item).Index, 1); err != nil {
		t.Fatal(err)
	}
	after, _ := f.chars.GetByID(ctx, cid)
	if before.Gold != after.Gold {
		t.Fatalf("charged %d with no item lookup", before.Gold-after.Gold)
	}
}

// The retail deposit (0x7034 type 2): the whole stack into the named warehouse
// slot, the fee for the whole stack, the gold taken after the move.
func TestDepositStackMovesTheWholeStackIntoTheSlot(t *testing.T) {
	ctx := context.Background()
	const item = int64(100)
	f := newFixture(t)
	f.svc.Items = feeItems{item: 11}
	cid := f.aria.ID
	if err := f.svc.Bag.AddItem(ctx, cid, item, 5); err != nil {
		t.Fatal(err)
	}
	before, _ := f.chars.GetByID(ctx, cid)
	if err := f.svc.DepositStack(ctx, cid, slotOf(t, f.svc.Bag, cid, item).Index, 3); err != nil {
		t.Fatalf("DepositStack: %v", err)
	}
	after, _ := f.chars.GetByID(ctx, cid)
	if before.Gold-after.Gold != 55 {
		t.Fatalf("charged %d, want 55 (11 x the whole 5)", before.Gold-after.Gold)
	}
	list, _ := f.svc.List(ctx, cid)
	if len(list) != 1 || list[0].Index != 3 || list[0].Quantity != 5 {
		t.Fatalf("warehouse %+v, want 5 in slot 3", list)
	}
}

// flagItems is an item table with the capability flags the deposit test reads.
type flagItems map[int64]refdata.Item

func (f flagItems) GetItem(_ context.Context, id int64) (*refdata.Item, error) {
	it, ok := f[id]
	if !ok {
		return nil, errors.New("no such item")
	}
	return &it, nil
}

// The personal warehouse refuses only when itemdata column 19's 0x80 bit is
// clear (READ s:0x524160 -> vslot 0x484, ref +0x8c bit 12, s:0x52423f..0x52424d),
// with 0x1843 and nothing moved or charged. There is no quest or CanTrade
// test there: an untradeable item and a quest item with 0x80 set are stored.
func TestDepositRefusesUnstorableItems(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.svc.Items = flagItems{
		300: {ID: 300, CanTrade: true, TypeID1: 3, TypeID2: 3, TypeID3: 9, StoreFlags: 0x40},
		400: {ID: 400, CanTrade: false},
		500: {ID: 500, CanTrade: true, TypeID1: 3, TypeID2: 3, TypeID3: 9},
	}
	cid := f.aria.ID
	if err := f.chars.AddGold(ctx, cid, 100); err != nil {
		t.Fatal(err)
	}
	for _, item := range []int64{300, 400, 500} {
		if err := f.svc.Bag.AddItem(ctx, cid, item, 2); err != nil {
			t.Fatal(err)
		}
	}
	bagSlot := func(item int64) int { return slotOf(t, f.svc.Bag, cid, item).Index }
	before, _ := f.chars.GetByID(ctx, cid)
	// 400 has no flags at all, so bit 12 is clear: refused, nothing charged.
	err := f.svc.Deposit(ctx, cid, bagSlot(400), 1)
	if !errors.Is(err, ErrCannotStore) {
		t.Fatalf("deposit of item 400 = %v, want ErrCannotStore", err)
	}
	if got := slotOf(t, f.svc.Bag, cid, 400).Quantity; got != 2 {
		t.Fatalf("bag has %d of item 400 after a refused deposit, want 2", got)
	}
	if rows, _ := f.svc.Warehouse.List(ctx, f.account.ID); len(rows) != 0 {
		t.Fatalf("warehouse got %+v from a refused deposit", rows)
	}
	after, _ := f.chars.GetByID(ctx, cid)
	if before.Gold != after.Gold {
		t.Fatalf("a refused deposit charged %d gold", before.Gold-after.Gold)
	}
	// 300 is a quest item with only the guild bit set: still refused.
	if err := f.svc.Deposit(ctx, cid, bagSlot(300), 1); !errors.Is(err, ErrCannotStore) {
		t.Fatalf("deposit of item 300 = %v, want ErrCannotStore", err)
	}
	// 400 would be stored only with 0x80 set; make it so and it goes in.
	f.svc.Items = flagItems{
		300: {ID: 300, CanTrade: true, TypeID1: 3, TypeID2: 3, TypeID3: 9, StoreFlags: refdata.StoreFlagsDefault},
		400: {ID: 400, CanTrade: false, StoreFlags: refdata.StoreFlagsDefault},
		500: {ID: 500, CanTrade: true, TypeID1: 3, TypeID2: 3, TypeID3: 9, StoreFlags: refdata.StoreFlagsDefault},
	}
	for _, item := range []int64{300, 400, 500} {
		if err := f.svc.Deposit(ctx, cid, bagSlot(item), 1); err != nil {
			t.Fatalf("deposit of item %d with 0x80 set = %v", item, err)
		}
	}
}
