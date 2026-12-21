package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// An empty layer can be re-entered. Its drops must keep ageing.
func TestGroundSweepIncludesEmptyInstances(t *testing.T) {
	mgr := gameworld.NewManager(gameworld.ManagerConfig{Ref: gwRef(t)})
	ground := grounditem.NewHub()
	ground.SetRulesLookup(func(id int64) grounditem.DropRules {
		if id == 7 {
			return grounditem.DropRules{DecayTimeMs: 1}
		}
		return grounditem.DropRules{DecayTimeMs: 1800000, Bound: true}
	})
	hub := world.NewHub()
	mgr.AttachOpenWorld(hub, combat.NewHub(), ground)
	w, err := mgr.Open(t.Context(), 63, 11, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer w.CloseAsync(gameworld.CloseManual)
	dropForTest(ground, 0, 0, 0)
	dropForTest(w.Ground, 0, 0, 0)
	long := w.Ground.Drop("jangan", 8, 1, false, 0, 0, 0, 11)
	if !long.Bound || long.ExpiresAt.Sub(long.DroppedAt) != 30*time.Minute {
		t.Error("instance lost the longer lifetime or binding of its quest item")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		RunGroundItemSweep(ctx, ground, hub)
	}()
	defer func() {
		cancel()
		<-done
		groundHubs.Delete(hub)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for (ground.Count() != 0 || w.Ground.Count() != 1) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if ground.Count() != 0 || w.Ground.Count() != 1 {
		t.Fatalf("remaining stacks: open world %d, instance %d, want 0 and 1", ground.Count(), w.Ground.Count())
	}
	if _, ok := w.Ground.Get(long.ID); !ok {
		t.Fatal("long-lived item expired early")
	}
}

func TestGroundRemovalDuringViewMove(t *testing.T) {
	t.Run("leave", func(t *testing.T) { testGroundRemovalDuringViewMove(t, false) })
	t.Run("immediate return", func(t *testing.T) { testGroundRemovalDuringViewMove(t, true) })
}

func testGroundRemovalDuringViewMove(t *testing.T, back bool) {
	r, ground, v := newGroundRig(t, true)
	c := r.join(t, 1, 0, 0)
	v.reconcile()
	sess := r.session(1)
	it := dropForTest(ground, cellX(-1), 0, 0)
	snap := snapshotOf(it, time.Now())
	broadcastGroundSpawn(r.hub, it.Zone, snap)
	if n := readGroundNews(t, c); len(n.spawned) != 1 {
		t.Fatalf("initial spawn: %+v", n)
	}
	// The removal sees the new watcher set and the move sees an empty hub.
	old := combat.CellOf(it.Zone, 0, 0)
	next := combat.CellOf(it.Zone, cellX(1), 0)
	v.setView(sess, next)
	gained, _ := windowDiff(old, next, AOIRadius)
	ground.Remove(it.ID)
	broadcastGroundRemoval(r.hub, it, 2)
	if back {
		v.setView(sess, old)
	}
	v.deliverGroundMoves([]groundViewMove{{sess: sess, viewer: 1, gained: gained}})
	if n := readGroundNews(t, c); len(n.removed) != 1 || n.removed[0].ID != it.ID {
		t.Errorf("missing removal: %+v", n)
	}
	v.setView(sess, old)
	broadcastGroundSpawn(r.hub, it.Zone, snap)
	if n := readGroundNews(t, c); !n.empty() {
		t.Errorf("delayed spawn brought back a removed item: %+v", n)
	}
}

func TestGroundExpiryAfterChangingWorlds(t *testing.T) {
	r, ground, v := newGroundRig(t, true)
	c := r.join(t, 1, 0, 0)
	v.reconcile()
	sess := r.session(1)
	it := dropForTest(ground, 0, 0, 0)
	broadcastGroundSpawn(r.hub, it.Zone, snapshotOf(it, time.Now()))
	if n := readGroundNews(t, c); len(n.spawned) != 1 {
		t.Fatalf("first world: %+v", n)
	}
	// A different ground can reuse the same ID before a new list arrives.
	next, other, nv := newGroundRig(t, true)
	next.hub.Enter(sess, 1, "p", 1, "jangan", world.Position{})
	nv.reconcile()
	other.SetRulesLookup(func(int64) grounditem.DropRules { return grounditem.DropRules{DecayTimeMs: 250} })
	second := dropForTest(other, 0, 0, 0)
	if second.ID != it.ID {
		t.Fatal("expected two independent ID spaces")
	}
	broadcastGroundSpawn(next.hub, second.Zone, snapshotOf(second, time.Now()))
	broadcastGroundRemoval(r.hub, it, 2)
	if n := readGroundNews(t, c); len(n.spawned) != 1 || len(n.removed) != 0 {
		t.Fatalf("new world: %+v", n)
	}
	if wait := time.Until(second.ExpiresAt); wait > 0 {
		time.Sleep(wait)
	}
	sweepGround(other, next.hub)
	if n := readGroundNews(t, c); len(n.removed) != 1 || n.removed[0].ID != second.ID || n.removed[0].Reason != GroundItemRemovedExpired {
		t.Fatalf("expiry: %+v", n)
	}
	wire := groundWireLock(sess)
	wire.Lock()
	defer wire.Unlock()
	if len(wire.visible) != 0 {
		t.Errorf("kept %d expired items", len(wire.visible))
	}
}
