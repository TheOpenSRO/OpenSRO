package jobs

import "testing"

func TestSharePartySale1267(t *testing.T) {
	// A trader alone in a party: exactly the sale.
	alone := SharePartySale(byte(KindTrader), 1, 10000, 4000, 1, 0, 0)
	if alone.SellerGold != 10000 || alone.SellerProfit != 4000 || alone.HunterGold != 0 {
		t.Errorf("trader alone: %+v", alone)
	}
	// Two traders, two hunters: profit x1.05, seller 4/6, each hunter
	// 4200 x 2/6 x 1.05 / 2 = 735 and its exp 4200 x 1.05 / 6 = 735.
	two := SharePartySale(byte(KindTrader), 1, 10000, 4000, 2, 2, 0)
	if two.SellerProfit != 4200 || two.SellerGold != 10000+2800-4000 {
		t.Errorf("two traders: %+v", two)
	}
	if two.HunterGold != 735 || two.HunterExp != 735 {
		t.Errorf("two hunters: %+v", two)
	}
	// Three thieves: gold 10000 x 1.1 / 3 = 3666, exp 1600 x 1.1 / 3 = 586.
	thr := SharePartySale(byte(KindThief), 1, 10000, 4000, 0, 0, 3)
	if thr.ThiefGold != 3666 || thr.ThiefExp != 586 || thr.SellerGold != 3666 || thr.SellerExp != 586 {
		t.Errorf("three thieves: %+v", thr)
	}
}
