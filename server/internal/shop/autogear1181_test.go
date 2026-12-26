package shop

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
)

// Round 1181: a piece auto-equip gave sells for 1 gold, taxed or not, and is
// bought back for 1; the same item without the mark sells for its price.
func TestAutoGear1181SellsForOneGold(t *testing.T) {
	ctx := context.Background()
	for _, tax := range []Tax{nil, func(p int64) int64 { return p / 2 }} {
		svc, chars, id := newTestService(t, stubItems{100: {ID: 100, SellPrice: 427, CanSell: true}})
		mark := inventory.Instance{Durability: 10, OptLevel: 5, Creator: inventory.AutoGear}
		if err := svc.Inv.AddItemInstance(ctx, id, 100, 1, mark); err != nil {
			t.Fatal(err)
		}
		if err := svc.Inv.AddItemInstance(ctx, id, 100, 1, inventory.Instance{Durability: 10}); err != nil {
			t.Fatal(err)
		}
		before, _ := chars.GetByID(ctx, id)
		if gold, _, err := svc.SellTaxed(ctx, id, 0, 1, tax); err != nil || gold != 1 {
			t.Fatalf("the marked piece sold for %d, %v", gold, err)
		}
		if got, err := svc.Buyback(ctx, id, 0); err != nil || got.Paid != 1 {
			t.Fatalf("bought back: %+v %v", got, err)
		}
		if after, _ := chars.GetByID(ctx, id); after.Gold != before.Gold {
			t.Fatalf("gold %d -> %d", before.Gold, after.Gold)
		}
		if b, _ := svc.Inv.List(ctx, id); len(b) != 2 || b[0].Creator != inventory.AutoGear {
			t.Fatalf("the mark after the buy back: %+v", b)
		}
		if gold, _, err := svc.SellTaxed(ctx, id, 1, 1, tax); err != nil || gold < 200 {
			t.Fatalf("the ordinary piece sold for %d, %v", gold, err)
		}
	}
}
