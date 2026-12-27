package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/stall"
)

// A kill with -player-dead-state off respawns the character at once, but the
// death cleanup is the engine's either way: CGObjPC slots 306 / 307 close the
// character's exchange (0x182b) and stall (0x3c0e), and GObjPC::FUN_004e67b0
// empties its potion lists (deadstate.go markDead has the dead-state path).
func TestDeathWithFlagOffCleansUpExchangeAndPotions(t *testing.T) {
	deadStateForTest(t, false)
	f := setupTradeTest(t)
	ctx := context.Background()
	startTrade(t, f)
	if !exchangeEstablished(f.ariaID) {
		t.Fatal("setup: the exchange is not established")
	}
	// A queued recovery potion (an absolute potion's steps live in the queue).
	aria, err := f.chars.GetByID(ctx, f.ariaID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.chars.ApplyDamage(ctx, f.ariaID, 50); err != nil {
		t.Fatal(err)
	}
	q := NewPotionQueue()
	if _, _, _, _, err := q.drink(ctx, f.chars, nil, nil, f.ariaID, true, 100, 0, aria.MaxHP(), aria.MaxMP()); err != nil {
		t.Fatal(err)
	}
	if len(q.characters()) == 0 {
		t.Fatal("setup: no potion queued")
	}
	out, err := landMonsterBlow(ctx, strikeDeps{chars: f.chars, hub: f.hub, potions: q}, combat.Monster{}, f.ariaID,
		monsterStrikeOutcome{damage: 1 << 30})
	if err != nil || !out.died {
		t.Fatalf("setup: the kill %+v (err %v)", out, err)
	}
	if exchangeEstablished(f.ariaID) || f.trades.SessionOf(f.ariaID) != 0 {
		t.Error("the exchange stayed open after a death with -player-dead-state off")
	}
	if len(q.characters()) != 0 {
		t.Errorf("the potion queue stayed: %v", q.characters())
	}
}

func TestDeathWithFlagOffClosesAStall(t *testing.T) {
	deadStateForTest(t, false)
	f := setupStallTest(t)
	f.openStall(t)
	if f.stalls.Mode(f.ariaID) != stall.ModeOwner {
		t.Fatalf("setup: stall mode %d, want owner", f.stalls.Mode(f.ariaID))
	}
	out, err := landMonsterBlow(context.Background(), strikeDeps{chars: f.chars, hub: f.hub}, combat.Monster{}, f.ariaID,
		monsterStrikeOutcome{damage: 1 << 30})
	if err != nil || !out.died {
		t.Fatalf("setup: the kill %+v (err %v)", out, err)
	}
	if m := f.stalls.Mode(f.ariaID); m != stall.ModeNone {
		t.Errorf("the stall stayed open after a death with -player-dead-state off: mode %d", m)
	}
}
