package jobs

import "testing"

func TestSharePartySale1281(t *testing.T) {
	trader, thief := byte(KindTrader), byte(KindThief)
	for _, c := range []struct {
		name                      string
		state                     byte
		traders, hunters, thieves int
		want                      PartySale
	}{
		{"a trader alone: exactly the sale", trader, 1, 0, 0,
			PartySale{SellerGold: 10000, SellerProfit: 4000, SellerExp: 3200}},
		// 4000 x float32(0.2) x 1.04999995 = 839.99997.
		{"a trader and a hunter", trader, 1, 1, 0,
			PartySale{SellerGold: 9200, SellerProfit: 4000, SellerExp: 3200, HunterGold: 839, HunterExp: 800}},
		// 4000 x float32(1.05) = 4199.9998; 4/6 of 4199; 4199 / 3 x 1.05 / 2.
		{"two traders and two hunters", trader, 2, 2, 0,
			PartySale{SellerGold: 8799, SellerProfit: 4199, SellerExp: 3359, HunterGold: 734, HunterExp: 734}},
		{"a thief alone: exactly the sale", thief, 0, 0, 1,
			PartySale{SellerGold: 10000, SellerProfit: 4000, SellerExp: 1600, ThiefGold: 10000, ThiefExp: 1600}},
		// 10000 x 1.1 / 3 and 1600 x 1.1 / 3.
		{"three thieves", thief, 0, 0, 3,
			PartySale{SellerGold: 3666, SellerProfit: 4000, SellerExp: 586, ThiefGold: 3666, ThiefExp: 586}},
	} {
		if got := SharePartySale(c.state, 1, 10000, 4000, c.traders, c.hunters, c.thieves); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
