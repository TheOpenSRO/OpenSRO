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

// SharePartySale computes the split. A trader's profit is multiplied by
// 1 + 0.05*(traders-1); the seller takes 4/(hunters+4) of it and each
// hunter (profit * hunters/(hunters+4) * 1.05 / hunters) with its reduced
// exp. A thief's gold and exp are shared as x(1+0.05*(thieves-1))/thieves.
func SharePartySale(state, scale byte, gold, profit int64, traders, hunters, thieves int) PartySale {
	p := PartySale{SellerGold: gold, SellerProfit: profit, SellerExp: SaleExp(profit, state, scale)}
	switch Kind(state) {
	case KindTrader:
		if traders < 1 {
			traders = 1
		}
		boost := 1 + 0.05*float64(traders-1)
		profit2 := int64(float64(profit) * boost)
		p.SellerProfit = profit2
		nTrader := int64(4.0 / float64(hunters+4) * float64(profit2))
		p.SellerGold = gold + nTrader - profit
		p.SellerExp = SaleExp(profit2, state, scale)
		if hunters > 0 {
			h := float64(hunters)
			p.HunterGold = int64(float64(profit2) * (h / (h + 4)) * 1.05 / h)
			p.HunterExp = int64(float64(SaleExp(profit2, byte(KindHunter), scale)) * ((1 + 0.05*(h-1)) / (h + 4)))
		}
	case KindThief:
		if thieves < 1 {
			thieves = 1
		}
		n := float64(thieves)
		rate := 1 + 0.05*(n-1)
		p.ThiefGold = int64(float64(gold) * rate / n)
		p.ThiefExp = int64(float64(SaleExp(profit, state, scale)) * rate / n)
		p.SellerGold = p.ThiefGold
		p.SellerExp = p.ThiefExp
	}
	return p
}
