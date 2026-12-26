package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
)

func TestReturnToFortress1071(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	f := startService1067(t)
	ctx := context.Background()
	fortressStanding.Load().worlds = map[int64]*gameworld.WorldRef{1: {ID: 2}}
	old := recallNetwork.Load()
	t.Cleanup(func() { recallNetwork.Store(old) })
	SetRecallNetwork(&teleport.Table{Points: []teleport.Point{{ID: 3, Code: "GATE_JA_REVIVAL_GATE", Region: 25000, X: 700, Z: 800, WorldID: 2}}})
	rt := fortressRT.Load()
	do := func(id, fortress int64) uint16 {
		e, ok := f.hub.EntityByCharacterID(id)
		if !ok {
			t.Fatal("nobody there")
		}
		return rt.takeToFortress(ctx, e.Session, f.hub, e, fortress)
	}
	for what, got := range map[string]uint16{"without a guild": do(f.bram, 1), "a fortress nobody holds": do(f.aria, 3)} {
		if got != siege.ErrReturnNotHeld {
			t.Errorf("%s: %#x", what, got)
		}
	}
	jobStates.Store(f.aria, jobs.StateTrader)
	if got := do(f.aria, 1); got != siege.ErrReturnInSuit {
		t.Errorf("in a job suit: %#x", got)
	}
	jobStates.Store(f.aria, pcspawn.JobStateNone)
	if got := do(f.aria, 1); got != 0 {
		t.Fatalf("the return: %#x", got)
	}
	e, _ := f.hub.EntityByCharacterID(f.aria)
	if r, x, z := regionLocalOf(e.Zone, e.Pos); x != 700 || z != 800 {
		t.Errorf("arrived at %d %.0f %.0f", r, x, z)
	}
	if left := fortReturnWait(ctx, f.aria, time.Now()); left < 9*time.Minute || left > siege.ReturnWait {
		t.Errorf("the wait is %v", left)
	}
	if got := do(f.aria, 1); got != siege.ErrReturnTooSoon {
		t.Errorf("a second one: %#x", got)
	}
}
