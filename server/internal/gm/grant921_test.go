package gm

import (
	"context"
	"errors"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 921: the control API's silk grant -- any account, by its name or a
// character's, online or not; a negative amount floored at 0; a claim key
// that makes a retry change nothing, also after a commit whose answer was
// lost.
func TestGrantSilk921(t *testing.T) {
	ctx := context.Background()
	accts := account.NewMemStore()
	alice, _ := accts.Add("alice", "pw")
	chars := character.NewMemStore()
	if _, err := chars.Create(ctx, alice.ID, "Aria"); err != nil {
		t.Fatal(err)
	}
	d := &Deps{Chars: chars, AccountLookup: accts}
	if _, err := d.GrantSilk(ctx, "alice", "", account.SilkOwn, 0, 10, ""); !errors.Is(err, ErrNoStore) {
		t.Fatalf("no store: %v", err)
	}
	d.Silk = accts

	g, err := d.GrantSilk(ctx, "alice", "", account.SilkOwn, 0, 500, "")
	if err != nil || g.AccountID != alice.ID || g.Account != "alice" || g.Character != "" || g.After.Own != 500 ||
		g.Change == nil || *g.Change != (SilkChange{Reason: 2, CashType: 0, Offset: 500, After: account.Silk{Own: 500}}) {
		t.Fatalf("500 to alice: %+v %v", g, err)
	}
	// By a character's name, the point balance.
	g, err = d.GrantSilk(ctx, "", "Aria", account.SilkPoint, 2, 40, "")
	if err != nil || g.Character != "Aria" || g.Account != "alice" || g.After.Point != 40 || g.Change.CashType != 2 {
		t.Fatalf("40 points to Aria: %+v %v", g, err)
	}
	// Taken away: never below 0; what moved is what was there.
	g, err = d.GrantSilk(ctx, "alice", "", account.SilkOwn, 0, -9000, "")
	if err != nil || g.After.Own != 0 || g.Change == nil || g.Change.Delta() != -500 || g.Change.Reason != 1 {
		t.Fatalf("-9000: %+v %v", g, err)
	}
	g, err = d.GrantSilk(ctx, "alice", "", account.SilkOwn, 0, -1, "")
	if err != nil || g.Change != nil || g.After.Own != 0 {
		t.Fatalf("-1 from 0: %+v %v", g, err)
	}
	for _, c := range []struct{ acc, char string }{{"nobody", ""}, {"", "Nobody"}} {
		if _, err := d.GrantSilk(ctx, c.acc, c.char, account.SilkOwn, 0, 1, ""); !errors.Is(err, ErrNoSuchTarget) {
			t.Fatalf("%+v: %v", c, err)
		}
	}

	// A claim: the second grant with it is a Duplicate and changes nothing.
	g, err = d.GrantSilk(ctx, "alice", "", account.SilkGift, 1, 70, "control921:silk:panel:grant-1")
	if err != nil || g.Duplicate || g.After.Gift != 70 {
		t.Fatalf("claimed grant: %+v %v", g, err)
	}
	g, err = d.GrantSilk(ctx, "alice", "", account.SilkGift, 1, 70, "control921:silk:panel:grant-1")
	if err != nil || !g.Duplicate || g.Change != nil || g.After.Gift != 70 {
		t.Fatalf("its retry: %+v %v", g, err)
	}

	// The commit's acknowledgement lost (a timeout after the commit): the
	// ledger shows the grant stands, so it is answered as done; the retry
	// grants nothing more.
	restore := txn.SetAfterCommitHookForTest(func(context.Context) error { return errors.New("timeout after the commit") })
	g, err = d.GrantSilk(ctx, "alice", "", account.SilkGift, 1, 30, "control921:silk:panel:grant-2")
	restore()
	if err != nil || g.Duplicate || g.After.Gift != 100 || g.Change == nil || g.Change.Offset != 30 {
		t.Fatalf("the lost acknowledgement: %+v %v", g, err)
	}
	g, err = d.GrantSilk(ctx, "alice", "", account.SilkGift, 1, 30, "control921:silk:panel:grant-2")
	if err != nil || !g.Duplicate || g.After.Gift != 100 {
		t.Fatalf("the retry after the lost answer: %+v %v (want gift 100: granted once)", g, err)
	}
	// Without a claim the error stands (nothing to tell it by).
	restore = txn.SetAfterCommitHookForTest(func(context.Context) error { return errors.New("timeout after the commit") })
	_, err = d.GrantSilk(ctx, "alice", "", account.SilkGift, 1, 1, "")
	restore()
	if err == nil {
		t.Fatal("an unclaimed grant's lost acknowledgement answered success")
	}
}
