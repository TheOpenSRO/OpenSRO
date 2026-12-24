package shop

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// Round 1055: a taxed purchase costs the tax more, a taxed sale pays it less,
// and a discount the other way round.
func TestTaxedTrade1055(t *testing.T) {
	ctx := context.Background()
	for _, pct := range []int64{10, -20} {
		svc, chars, id := newTestService(t, stubItems{1: &refdata.Item{ID: 1, Price: 100, SellPrice: 50, CanSell: true}})
		if err := chars.AddGold(ctx, id, 10000); err != nil {
			t.Fatal(err)
		}
		gold := func() int64 { c, _ := chars.GetByID(ctx, id); return c.Gold }
		tax := func(p int64) int64 { return p * pct / 100 }
		had := gold()
		if err := svc.BuyTaxed(ctx, id, 1, 5, tax); err != nil {
			t.Fatal(err)
		}
		if paid := had - gold(); paid != 500+tax(500) {
			t.Errorf("%d%%: 5 at 100 cost %d", pct, paid)
		}
		slots, err := svc.Inv.List(ctx, id)
		if err != nil || len(slots) == 0 {
			t.Fatal(slots, err)
		}
		had = gold()
		plain := SellValue(&refdata.Item{ID: 1, Price: 100, SellPrice: 50, CanSell: true}) * 5
		got, _, err := svc.SellTaxed(ctx, id, slots[0].Index, 5, tax)
		if err != nil || got != plain-tax(plain) || gold()-had != got {
			t.Errorf("%d%%: sold for %d (%v), gold %+d, want %d", pct, got, err, gold()-had, plain-tax(plain))
		}
	}
}
