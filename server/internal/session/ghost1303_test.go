package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// A killing blow is told to who saw the monster before it and to who sees it
// after it. Round 1303: a view that came onto the monster after the first
// lookup and was off it again before the second was in neither, and its client
// kept the dead monster standing. So no view may move while a blow falls.
func TestNoViewMovesDuringABlow(t *testing.T) {
	monsters := combat.NewHub()
	id := spawnAt(t, monsters, "jangan", 10, 10)
	r := newListRig(t, monsters)
	v := installAOIForTest(t, r.hub, monsters)
	r.join(t, 1, 0, 0)
	v.reconcile()
	moved := false
	_, died, ok, watchers, _ := damageRollWatched(r.hub, monsters, id, 0, func(hp int) int {
		if v.mu.TryLock() { // what a view move takes
			moved = true
			v.mu.Unlock()
		}
		return hp
	})
	if !ok || !died || len(watchers) != 1 {
		t.Fatalf("died %v ok %v, %d told", died, ok, len(watchers))
	}
	if moved {
		t.Error("a view could move between the lookups of a blow's watchers")
	}
	if !v.mu.TryLock() {
		t.Fatal("the views are still held after the blow")
	}
	v.mu.Unlock()
}
