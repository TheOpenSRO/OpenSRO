package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A warp ends an open market search, as the original's cleanup does
// (s:0x4def7a) for INTERACTMODE 9.
func TestWarpEndsOpenMarketSearch(t *testing.T) {
	f := setupMarketTest(t)
	sess := f.open(t, "A")
	rt := marketRT.Load()
	if rt == nil || !rt.isOpen(f.ariaID) {
		t.Fatal("setup: the market is not open")
	}
	if _, err := warpTo(context.Background(), sess, nil, f.chars, f.hub, nil, "donwhang", "donwhang",
		world.Position{X: 100, Z: 100}, ""); err != nil {
		t.Fatal(err)
	}
	if rt.isOpen(f.ariaID) {
		t.Fatal("the warp left the market search open")
	}
	if _, still := rt.views[sess.ID()]; still {
		t.Fatal("the warp left the market view behind")
	}
}

// A death ends an open market search too (s:0x529d0a, INTERACTMODE 9).
func TestDeathEndsOpenMarketSearch(t *testing.T) {
	f := setupMarketTest(t)
	f.open(t, "A")
	if !marketRT.Load().isOpen(f.ariaID) {
		t.Fatal("setup: the market is not open")
	}
	markDead(strikeDeps{hub: f.hub}, f.ariaID, time.Now())
	if marketRT.Load().isOpen(f.ariaID) {
		t.Fatal("death left the market search open")
	}
}

// The logout countdown's start ends an open market search (s:0x50efe1, the
// warp's cleanup).
func TestLogoutEndsOpenMarketSearch(t *testing.T) {
	f := setupMarketTest(t)
	sess := f.open(t, "A")
	t.Cleanup(func() { stopLogout(sess) })
	handleLogoutRequest(sess, f.hub, []byte{1})
	if marketRT.Load().isOpen(f.ariaID) {
		t.Fatal("the logout countdown left the market search open")
	}
}
