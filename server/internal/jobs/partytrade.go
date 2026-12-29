package jobs

// PartySale is how a specialty sale inside a party splits its gold and job
// exp (CParty::ShareTradeProfit / ShareTradeExp, s:0x5bd180, s:0x5bd510).
// The counts include the seller in the seller's own job.
type PartySale struct {
	SellerGold   int64 // the seller's whole gold (the sale's gold included)
	SellerExp    int64
	SellerProfit int64 // the boosted profit the seller's exp and pool use
	HunterGold   int64 // each hunter
	HunterExp    int64
	ThiefGold    int64 // each thief, the seller included
	ThiefExp     int64
}

// The factors, as the original stores them (float32 values kept as doubles).
const (
	partyTradeBonus  = 0.05000000074505806 // s:0xb45f60, for each further one
	partyHunterBonus = 1.0499999523162842  // s:0xb460d0
)

// partyTradeRate is 1 + 0.05 x (n-1), rounded to float32 as at s:0x5bd339.
func partyTradeRate(n int) float32 {
	return float32(float64(n-1)*partyTradeBonus + 1)
}

// SharePartySale computes the split. A trader's profit is multiplied by the
// rate of the traders; the seller takes 4/(hunters+4) of it and each hunter
// hunters/(hunters+4) x 1.05 / hunters, with a share of the exp. The other
// traders get nothing. A thief's gold and exp are multiplied by the rate of
// the thieves and divided among them. Every float32 step of the original is
// kept: it decides single coins.
func SharePartySale(state, scale byte, gold, profit int64, traders, hunters, thieves int) PartySale {
	p := PartySale{SellerGold: gold, SellerProfit: profit, SellerExp: SaleExp(profit, state, scale)}
	switch Kind(state) {
	case KindTrader:
		p.SellerProfit = int64(float64(profit) * float64(partyTradeRate(max(traders, 1))))
		boosted, h := float64(float32(p.SellerProfit)), float64(hunters)
		p.SellerGold = gold - profit + int64(4/(h+4)*boosted)
		p.SellerExp = SaleExp(p.SellerProfit, state, scale)
		if hunters > 0 {
			p.HunterGold = int64(boosted * float64(float32(h/(h+4))) * partyHunterBonus / h)
			rate := float32(((h-1)*partyTradeBonus + 1) / (h + 4))
			p.HunterExp = int64(float64(SaleExp(p.SellerProfit, byte(KindHunter), scale)) * float64(rate))
		}
	case KindThief:
		n := max(thieves, 1)
		rate := float64(partyTradeRate(n))
		p.ThiefGold = int64(float64(gold) * rate / float64(n))
		p.ThiefExp = int64(float64(p.SellerExp) * rate / float64(n))
		p.SellerGold, p.SellerExp = p.ThiefGold, p.ThiefExp
	}
	return p
}
