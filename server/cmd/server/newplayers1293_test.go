package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func TestNewPlayerFlags(t *testing.T) {
	ctx := context.Background()
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{{ID: 8, CodeName: "ITEM_A", MaxStack: 50}, {ID: 9, CodeName: "ITEM_B", MaxStack: 1}}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	start := func(args ...string) (int64, int, int64) {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		f := registerNewPlayerFlags(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		accounts := account.NewMemStore()
		gold, kit := f.apply(ctx, logger, accounts, items)
		a, err := accounts.Register(ctx, "new", "pw")
		if err != nil {
			t.Fatal(err)
		}
		silk, _ := accounts.Silk(ctx, a.ID)
		return gold, len(kit), silk.Own
	}
	if gold, kit, silk := start(); gold != 0 || kit != 0 || silk != 0 {
		t.Errorf("by default: %d gold, %d items, %d silk", gold, kit, silk)
	}
	if gold, kit, silk := start("-new-account-silk=700", "-new-character-gold=5000000000", "-new-character-items=ITEM_A:120, ITEM_B"); gold != 5_000_000_000 || kit != 2 || silk != 700 {
		t.Errorf("set: %d gold, %d items, %d silk", gold, kit, silk)
	}

	t.Setenv("OPENSRO_NEW_ACCOUNT_SILK", "30")
	if _, _, silk := start(); silk != 30 {
		t.Errorf("by the environment: %d silk", silk)
	}
	kit, err := newCharacterItems(ctx, items, "ITEM_A:120,ITEM_NONE:3,ITEM_B:0,ITEM_B:x,,ITEM_B")
	if len(kit) != 2 || kit[0].ItemID != 8 || kit[0].Quantity != 120 || kit[1].ItemID != 9 || kit[1].Quantity != 1 || kit[0].Worn {
		t.Errorf("the usable entries: %+v", kit)
	}
	for _, bad := range []string{"ITEM_NONE", "ITEM_B:0", "ITEM_B:x"} {
		if err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("%s is not named: %v", bad, err)
		}
	}
}
