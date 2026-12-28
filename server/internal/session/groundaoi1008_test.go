package session

import (
	"bytes"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1008: the ground items' area of interest (groundaoi.go). The cells
// are the monsters' (aoi656_test.go's cellX): a player at the origin holds
// cells -1..1 on each axis.

// groundNews is one client's ground-item frames, sorted.
type groundNews struct {
	spawned []GroundItemSnapshot
	removed []GroundItemRemoved
	motions []PickUpMotion
	lists   [][]GroundItemSnapshot
}

func readGroundNews(t *testing.T, c *listClient) groundNews {
	t.Helper()
	var n groundNews
	for _, p := range c.quiet(t, 150*time.Millisecond) {
		switch p.Opcode {
		case OpGroundItemSpawned:
			s, err := DecodeGroundItemSpawned(p.Data)
			if err != nil {
				t.Fatal(err)
			}
			n.spawned = append(n.spawned, *s)
		case OpGroundItemRemoved:
			r, err := DecodeGroundItemRemoved(p.Data)
			if err != nil {
				t.Fatal(err)
			}
			n.removed = append(n.removed, *r)
		case OpPickUpMotion:
			m, err := DecodePickUpMotion(p.Data)
			if err != nil {
				t.Fatal(err)
			}
			n.motions = append(n.motions, *m)
		case OpGroundItemListResult:
			l, err := DecodeGroundItemListResult(p.Data)
			if err != nil {
				t.Fatal(err)
			}
			n.lists = append(n.lists, l.Items)
		default:
			t.Errorf("unexpected opcode %#04x", p.Opcode)
		}
	}
	return n
}

func (n groundNews) empty() bool {
	return len(n.spawned)+len(n.removed)+len(n.motions)+len(n.lists) == 0
}

func groundIDs(snaps []GroundItemSnapshot) []int64 {
	out := make([]int64, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, s.ID)
	}
	return out
}

// groundRig is a list rig with a ground hub bound to its world and the area
// of interest installed.
func newGroundRig(t *testing.T, aoi bool) (*listRig, *grounditem.Hub, *monsterAOI) {
	t.Helper()
	monsters := combat.NewHub()
	r := newListRig(t, monsters)
	ground := grounditem.NewHub()
	bindGround(r.hub, ground)
	t.Cleanup(func() { groundHubs.Delete(r.hub) })
	var v *monsterAOI
	if aoi {
		v = installAOIForTest(t, r.hub, monsters)
	}
	return r, ground, v
}

func dropForTest(ground *grounditem.Hub, x, z float64, owner int64) grounditem.Item {
	return ground.Drop("jangan", 7, 1, false, float32(x), 0, float32(z), owner)
}

// An item's news -- it appeared, somebody bent for it, it is gone -- reaches
// the player whose window holds it and not the one five cells away, who was
// told all of it before this round.
func TestGroundItemNewsGoesToTheWindowOnly(t *testing.T) {
	r, ground, v := newGroundRig(t, true)
	near := r.join(t, 1, 0, 0)
	far := r.join(t, 2, cellX(5), 0)
	v.reconcile() // each has its view
	if n := readGroundNews(t, near); !n.empty() {
		t.Fatalf("frames before anything dropped: %+v", n)
	}

	it := dropForTest(ground, 10, 10, 0)
	snap := snapshotOf(it, time.Now())
	snap.DropperID = 31
	broadcastGroundSpawn(r.hub, it.Zone, snap)
	n := readGroundNews(t, near)
	if len(n.spawned) != 1 || n.spawned[0].ID != it.ID || n.spawned[0].Lying || n.spawned[0].DropperID != 31 {
		t.Fatalf("the near player's spawn: %+v, want item %d as a fresh drop of monster 31", n.spawned, it.ID)
	}
	if f := readGroundNews(t, far); !f.empty() {
		t.Fatalf("the far player was told of the drop: %+v", f)
	}

	// The pick: the motion, then the removal, to the same window.
	gone, ok := ground.Remove(it.ID)
	if !ok {
		t.Fatal("precondition: the item is on the ground")
	}
	broadcastPickUpMotion(r.hub, "jangan", 1, 0, 0, gone)
	broadcastGroundRemoval(r.hub, gone, 1)
	n = readGroundNews(t, near)
	if len(n.motions) != 1 || n.motions[0].ObjectID != 1 {
		t.Fatalf("the near player's pick-up motion: %+v", n.motions)
	}
	if len(n.removed) != 1 || n.removed[0].ID != it.ID || n.removed[0].Reason != GroundItemRemovedPicked || n.removed[0].PickerID != 1 {
		t.Fatalf("the near player's removal: %+v", n.removed)
	}
	if f := readGroundNews(t, far); !f.empty() {
		t.Fatalf("the far player was told of the pick: %+v", f)
	}
}

// A player with no view yet (it arrived after the last reconcile) is judged
// by where it stands, as monsterWatchers judges it.
func TestGroundItemNewsReachesANewArrivalByItsPosition(t *testing.T) {
	r, ground, v := newGroundRig(t, true)
	v.reconcile()
	near := r.join(t, 1, 0, 0)
	far := r.join(t, 2, cellX(5), 0)
	it := dropForTest(ground, 10, 10, 0)
	broadcastGroundSpawn(r.hub, it.Zone, snapshotOf(it, time.Now()))
	if n := readGroundNews(t, near); len(n.spawned) != 1 {
		t.Fatalf("the arrival standing by the drop got %+v", n)
	}
	if f := readGroundNews(t, far); !f.empty() {
		t.Fatalf("the arrival five cells away was told: %+v", f)
	}
}

// The list is the window's, and a view that moves is sent what its window
// gained -- each item marked as lying there already, with the owner the
// viewer may see and no dropper -- and the removal of what it lost, with the
// reason that says the item is still on the ground.
func TestGroundItemsEnterAndLeaveWithTheView(t *testing.T) {
	r, ground, v := newGroundRig(t, true)
	west := dropForTest(ground, cellX(-1), 0, 0) // in the window at 0, out at 1
	east := dropForTest(ground, cellX(2), 50, 9) // out at 0, in at 1; reserved
	both := dropForTest(ground, cellX(1), 0, 0)  // in both
	c := r.join(t, 1, 0, 0)
	v.reconcile()
	sess := r.session(1)
	ask := func() []int64 {
		t.Helper()
		e, ok := r.hub.EntityBySession(sess.ID())
		if !ok {
			t.Fatal("the player is not in the world")
		}
		if err := sendGroundItemList(sess, r.hub, ground, e); err != nil {
			t.Fatal(err)
		}
		n := readGroundNews(t, c)
		if len(n.lists) != 1 || len(n.spawned)+len(n.removed) != 0 {
			t.Fatalf("asking the list got %+v", n)
		}
		return groundIDs(n.lists[0])
	}
	if got := ask(); !sameIDs(got, []int64{west.ID, both.ID}) {
		t.Fatalf("the list at the origin: %v, want %v", got, []int64{west.ID, both.ID})
	}

	r.hub.Relocate(sess, world.Position{X: cellX(1) - 150, Z: 0}, world.MoveRelocate, 0) // over the line at x = 320
	v.reconcile()
	n := readGroundNews(t, c)
	if len(n.removed) != 1 || n.removed[0].ID != west.ID || n.removed[0].Reason != GroundItemRemovedLeft || n.removed[0].PickerID != 0 {
		t.Fatalf("crossing east, removed: %+v, want item %d as out of view", n.removed, west.ID)
	}
	if len(n.spawned) != 1 || n.spawned[0].ID != east.ID || !n.spawned[0].Lying || n.spawned[0].DropperID != 0 || n.spawned[0].OwnerID != 9 {
		t.Fatalf("crossing east, entered: %+v, want item %d lying, owner 9", n.spawned, east.ID)
	}
	if got := ask(); !sameIDs(got, []int64{east.ID, both.ID}) {
		t.Fatalf("the list one cell east: %v, want %v", got, []int64{east.ID, both.ID})
	}

	// Picked while the player is away: nothing brings it back.
	if _, ok := ground.Remove(west.ID); !ok {
		t.Fatal("precondition: the west item is on the ground")
	}
	r.hub.Relocate(sess, world.Position{X: 0, Z: 0}, world.MoveRelocate, 0)
	v.reconcile()
	n = readGroundNews(t, c)
	if len(n.removed) != 1 || n.removed[0].ID != east.ID || n.removed[0].Reason != GroundItemRemovedLeft {
		t.Fatalf("crossing back, removed: %+v, want item %d", n.removed, east.ID)
	}
	if len(n.spawned) != 0 {
		t.Fatalf("crossing back, entered: %+v, want nothing (the west item was picked)", n.spawned)
	}

	// A drop in a cell the view has left is not shown, even to a sender that
	// read the watchers before the view moved.
	late := dropForTest(ground, cellX(2), 60, 0)
	pkt := &proto.Packet{Opcode: OpGroundItemSpawned, Data: (&GroundItemSnapshot{ID: late.ID}).EncodeSpawned()}
	sendGroundNews(r.hub, v, grounditem.CellOf(&late), sess, pkt, late.ID)
	if n := readGroundNews(t, c); !n.empty() {
		t.Fatalf("a drop outside the window was sent: %+v", n)
	}
}

// With no area of interest serving the world, everything is as it was: the
// zone is told, and the list is the zone's.
func TestGroundItemNewsIsTheZonesWithoutTheAreaOfInterest(t *testing.T) {
	r, ground, _ := newGroundRig(t, false)
	far := r.join(t, 2, cellX(5), 0)
	it := dropForTest(ground, 10, 10, 0)
	broadcastGroundSpawn(r.hub, it.Zone, snapshotOf(it, time.Now()))
	if n := readGroundNews(t, far); len(n.spawned) != 1 || n.spawned[0].ID != it.ID {
		t.Fatalf("the zone's far player got %+v, want the drop", n)
	}
	sess := r.session(2)
	e, _ := r.hub.EntityBySession(sess.ID())
	if err := sendGroundItemList(sess, r.hub, ground, e); err != nil {
		t.Fatal(err)
	}
	if n := readGroundNews(t, far); len(n.lists) != 1 || len(n.lists[0]) != 1 {
		t.Fatalf("the zone's list: %+v, want the one item", n.lists)
	}
}

// The Lying byte rides after the dropper's id and changes nothing for a
// payload without it.
func TestGroundItemSpawnedLyingOnTheWire(t *testing.T) {
	plain := GroundItemSnapshot{ID: 5, ItemID: 7, Quantity: 2, X: 1, Y: 2, Z: 3, OwnerID: 4, Creator: "Merchy"}
	fresh := plain
	fresh.DropperID = 31
	lying := plain
	lying.Lying = true
	if !bytes.HasPrefix(lying.EncodeSpawned(), plain.EncodeSpawned()) || len(lying.EncodeSpawned()) != len(plain.EncodeSpawned())+9 {
		t.Fatalf("a lying item is %d bytes, a plain one %d: want the plain payload, a zero dropper and one byte",
			len(lying.EncodeSpawned()), len(plain.EncodeSpawned()))
	}
	for _, want := range []GroundItemSnapshot{plain, fresh, lying} {
		got, err := DecodeGroundItemSpawned(want.EncodeSpawned())
		if err != nil {
			t.Fatal(err)
		}
		if *got != want {
			t.Fatalf("round trip: %+v, want %+v", *got, want)
		}
	}
}
