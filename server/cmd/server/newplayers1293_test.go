package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

func TestNewPlayerFlags(t *testing.T) {
	ctx := context.Background()
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{{ID: 8, CodeName: "ITEM_A", MaxStack: 50}, {ID: 9, CodeName: "ITEM_B", MaxStack: 1}}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	setRuleCatalog(items, logger)
	t.Cleanup(func() { settings.SetCatalog(nil); settings.Reset() })
	accounts := account.NewMemStore()
	giveNewAccountsSilk(accounts, logger)
	n := 0
	silkNow := func() int64 {
		n++
		a, err := accounts.Register(ctx, string(rune('a'+n)), "pw")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := accounts.Silk(ctx, a.ID)
		return b.Own
	}
	start := func(args ...string) settings.Settings {
		settings.Reset()
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		f := registerNewPlayerFlags(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		f.apply(logger)
		return settings.Get()
	}
	if s := start(); s != settings.Default() || silkNow() != 0 {
		t.Errorf("no flag changes something: %+v", s)
	}
	s := start("-new-account-silk=700", "-new-character-gold=5000000000", "-new-character-items=ITEM_A:120, ITEM_NONE:3,ITEM_B")
	if !s.NewPlayerGifts || s.NewCharacterGold != 5_000_000_000 || s.NewCharacterItems.String() != "ITEM_A:120,ITEM_B:1" || silkNow() != 700 {
		t.Errorf("set: %+v", s)
	}
	// The control API's switch counts for the next registration.
	if _, err := settings.Update(func(s *settings.Settings) { s.NewPlayerGifts = false }); err != nil || silkNow() != 0 {
		t.Errorf("switched off, silk is given (%v)", err)
	}
	if s := start("-new-account-silk=-4"); s.NewPlayerGifts || s.NewAccountSilk != 0 {
		t.Errorf("a bad amount: %+v", s)
	}
	t.Setenv("OPENSRO_NEW_ACCOUNT_SILK", "30")
	if s := start(); !s.NewPlayerGifts || silkNow() != 30 {
		t.Errorf("by the environment: %+v", s)
	}
}
