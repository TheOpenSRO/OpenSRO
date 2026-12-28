package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
)

func TestPartyTradeShare1267(t *testing.T) {
	ctx := context.Background()
	f := startDeadWorldFixture(t)
	old := jobRT.Load()
	t.Cleanup(func() { jobRT.Store(old) })
	parties := party.NewHub()
	SetJobDeps(JobDeps{Parties: parties, Hub: f.hub, Chars: f.chars})
	if _, err := parties.Form(party.Member{CharacterID: f.aria, Name: "Aria", Level: 30},
		party.Member{CharacterID: f.bram, Name: "Bram", Level: 30}, 0); err != nil {
		t.Fatal(err)
	}
	jobStates.Store(f.aria, byte(jobs.KindTrader))
	jobStates.Store(f.bram, byte(jobs.KindHunter))
	t.Cleanup(func() { jobStates.Delete(f.aria); jobStates.Delete(f.bram) })
	_ = f.chars.AddGold(ctx, f.aria, 100000)
	_ = f.chars.AddGold(ctx, f.bram, 100000)
	a0, _ := f.chars.GetByID(ctx, f.aria)
	b0, _ := f.chars.GetByID(ctx, f.bram)

	if got := tradePartyShare(ctx, f.aria, byte(jobs.KindTrader), 1, 10000, 4000); got != 4000 {
		t.Fatalf("profit %d, want 4000", got)
	}
	a1, _ := f.chars.GetByID(ctx, f.aria)
	b1, _ := f.chars.GetByID(ctx, f.bram)
	if a1.Gold-a0.Gold != -800 {
		t.Errorf("the seller's gold delta %d, want -800", a1.Gold-a0.Gold)
	}
	if b1.Gold-b0.Gold != 840 {
		t.Errorf("the hunter's gold %d, want 840", b1.Gold-b0.Gold)
	}
}
