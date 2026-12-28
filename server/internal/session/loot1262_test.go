package session

import (
	"slices"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
)

// Round 1262: a kill's stacks go out together, each to the players whose
// window holds it, in the order they fell; one that is gone by then is not
// told, and a pass of the sweep says both of its things.
func TestAKillsStacksGoOutTogether(t *testing.T) {
	r, ground, v := newGroundRig(t, true)
	near := r.join(t, 1, 0, 0)
	far := r.join(t, 2, cellX(5), 0)
	v.reconcile()

	m := combat.Monster{ID: 31, Zone: "jangan", X: 10, Z: 10}
	drops := []LootDrop{{ItemID: 7, Quantity: 1}, {ItemID: 8, Quantity: 2}, {ItemID: 9, Quantity: 3}}
	fell := dropKillLoot(ground, r.hub, m, 0, 50, drops)
	if len(fell) != 4 {
		t.Fatalf("%d stacks fell, want the gold and three", len(fell))
	}
	var want []int64
	for _, it := range fell {
		want = append(want, it.ID)
	}
	n := readGroundNews(t, near)
	if got := groundIDs(n.spawned); !slices.Equal(got, want) {
		t.Fatalf("the near player was told of %v, want %v", got, want)
	}
	for _, s := range n.spawned {
		if s.DropperID != 31 {
			t.Fatalf("stack %d fell from %d, want monster 31", s.ID, s.DropperID)
		}
	}
	if f := readGroundNews(t, far); !f.empty() {
		t.Fatalf("the far player was told: %+v", f)
	}

	// One step about items in two windows, one of them gone before it is sent.
	a, b, c := dropForTest(ground, 12, 12, 0), dropForTest(ground, cellX(5), 10, 0), dropForTest(ground, 14, 14, 0)
	step := newGroundStep(r.hub)
	for _, it := range []grounditem.Item{a, b, c} {
		step.spawn(it.Zone, GroundItemSnapshot{ID: it.ID, ItemID: it.ItemID, Quantity: 1, X: it.X, Z: it.Z})
	}
	ground.Remove(c.ID)
	step.send()
	step.send() // nothing twice
	if got := groundIDs(readGroundNews(t, near).spawned); !slices.Equal(got, []int64{a.ID}) {
		t.Fatalf("near: %v, want %d alone", got, a.ID)
	}
	if got := groundIDs(readGroundNews(t, far).spawned); !slices.Equal(got, []int64{b.ID}) {
		t.Fatalf("far: %v, want %d alone", got, b.ID)
	}
}
