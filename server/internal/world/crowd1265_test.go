package world

import (
	"fmt"
	"math/rand"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

func idsOf(es []Entity) []int64 {
	out := make([]int64, 0, len(es))
	for _, e := range es {
		out = append(out, e.CharacterID)
	}
	slices.Sort(out)
	return out
}

// Round 1265: the lists of who is where take no lock, and are the lock's own.
func TestListsAreWhatTheLockHolds(t *testing.T) {
	h := NewHub()
	rng := rand.New(rand.NewSource(1265))
	zones := []string{"a", "b"}
	sess := map[int64]*gateway.Session{}
	for step := range 3000 {
		id := int64(rng.Intn(60) + 1)
		p := Position{X: float64(rng.Intn(9)) * 300, Z: float64(rng.Intn(9)) * 300}
		switch s := sess[id]; {
		case s == nil:
			sess[id] = gateway.NewTestSession(uint64(1000 + step))
			h.Enter(sess[id], id, fmt.Sprint("c", id), 1, zones[rng.Intn(2)], p)
		case rng.Intn(5) == 0:
			h.Leave(s)
			delete(sess, id)
		case rng.Intn(4) == 0:
			h.ChangeZone(s, zones[rng.Intn(2)], p)
		default:
			h.Relocate(s, p, MoveWalk, 0)
		}
		if step%10 != 0 {
			continue
		}
		h.mu.RLock()
		var all []int64
		for _, e := range h.bySession {
			all = append(all, e.CharacterID)
		}
		slices.Sort(all)
		zone := idsOf(h.entitiesInZoneLocked("a"))
		var view []int64
		c := CellOf("a", p)
		h.forWindowLocked(c, func(e *Entity) { view = append(view, e.CharacterID) })
		slices.Sort(view)
		h.mu.RUnlock()
		got, _ := h.SnapshotWithArrival()
		if !slices.Equal(idsOf(got), all) {
			t.Fatalf("step %d: the snapshot has %v, the hub %v", step, idsOf(got), all)
		}
		if g := idsOf(h.EntitiesInZone("a")); !slices.Equal(g, zone) {
			t.Fatalf("step %d: the zone has %v, the hub %v", step, g, zone)
		}
		if g := idsOf(h.ViewAt("a", p)); !slices.Equal(g, view) {
			t.Fatalf("step %d: the view has %v, the hub %v", step, g, view)
		}
		if h.pub.pending != nil || int(h.pub.size.Load()) != len(all) {
			t.Fatalf("step %d: an arrival was never published", step)
		}
	}
}

// Nobody who arrives falls between a snapshot and the arrivals after it,
// however many do and however old the snapshot is.
func TestNoArrivalIsMissedBesideASnapshot(t *testing.T) {
	h := NewHub()
	const people = 3 * latelyKept
	var in sync.WaitGroup
	in.Go(func() {
		for i := range people {
			h.Enter(gateway.NewTestSession(uint64(i+1)), int64(i+1), fmt.Sprint("p", i), 1, "z", Position{})
		}
	})
	var old []uint64
	var oldThrough uint64
	for round := 0; ; round++ {
		snap, through := h.SnapshotWithArrival()
		ids := make([]uint64, len(snap))
		for i, e := range snap {
			ids[i] = e.Session.ID()
		}
		if round%50 == 0 {
			old, oldThrough = ids, through
		}
		for _, k := range []struct {
			ids     []uint64
			through uint64
		}{{ids, through}, {old, oldThrough}} {
			before := h.Count()
			got := idsOf(h.ZoneCandidates("z", k.ids, k.through))
			if len(got) < before || len(slices.Compact(slices.Clone(got))) != len(got) {
				t.Fatalf("%d of at least %d found, or one twice", len(got), before)
			}
		}
		if len(snap) == people {
			break
		}
	}
	in.Wait()
}

// The lists are given while the lock is held for writing.
func TestListsTakeNoLock(t *testing.T) {
	h := NewHub()
	h.Enter(gateway.NewTestSession(1), 1, "a", 1, "z", Position{})
	_, through := h.SnapshotWithArrival()
	h.Enter(gateway.NewTestSession(2), 2, "b", 1, "z", Position{})
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.EntitiesInZone("z")); n != 2 {
		t.Errorf("%d in the zone", n)
	}
	if n := len(h.ViewOfCharacter(1)); n != 2 {
		t.Errorf("%d in view", n)
	}
	if n := len(h.ZoneCandidates("z", []uint64{1}, through)); n != 2 {
		t.Errorf("%d candidates beside a newcomer", n)
	}
}

// Somebody the pass stops at a wall who sets off again while the pass lets
// the lock go is not told to stop, and keeps the speed the new leg began at.
func TestSettingOffAgainDuringAPass(t *testing.T) {
	h := NewHub()
	now := time.Unix(1000, 0)
	h.SetClock(func() time.Time { return now })
	const people = 3 * passStride
	sess := make([]*gateway.Session, people)
	for i := range sess {
		sess[i] = gateway.NewTestSession(uint64(i + 1))
		h.Enter(sess[i], int64(i+1), fmt.Sprint("p", i), 1, "z", Position{})
		wall := Position{X: 100}
		if _, st := h.StartMove(sess[i], MoveOrder{Dest: wall, Wall: true, Asked: Position{X: 900}, Speed: 50}); st != MoveAccepted {
			t.Fatal(st)
		}
	}
	now = now.Add(time.Minute)
	again := map[int64]bool{}
	h.paused = func() {
		for i, s := range sess {
			h.mu.RLock()
			stopped := h.bySession[s.ID()].Move == nil // by the pass, not yet by the clock
			h.mu.RUnlock()
			if stopped && !again[int64(i+1)] {
				again[int64(i+1)] = true
				if _, st := h.StartMove(s, MoveOrder{Dest: Position{X: -5000}, Speed: 99}); st != MoveAccepted {
					t.Errorf("set off again: %v", st)
				}
			}
		}
	}
	out := h.AdvanceMovers(func(int64) float64 { return 50 })
	if len(again) < passStride-1 {
		t.Fatalf("precondition: %d set off again", len(again))
	}
	stopped := 0
	for _, r := range out.Ended {
		stopped++
		if again[r.Entity.CharacterID] {
			t.Fatalf("character %d is told to stop after setting off again", r.Entity.CharacterID)
		}
	}
	for id := range again {
		if e, _ := h.EntityByCharacterID(id); e.Move == nil || e.Move.Speed != 99 {
			t.Fatalf("character %d: the new leg is %+v", id, e.Move)
		}
	}
	if stopped == 0 {
		t.Error("nobody was told to stop at the wall")
	}
}

// The pass asks everybody's speed first. A leg begun after that has the speed
// it was begun with, not the one asked before.
func TestALegBegunDuringAPassKeepsItsSpeed(t *testing.T) {
	h := NewHub()
	now := time.Unix(1000, 0)
	h.SetClock(func() time.Time { return now })
	sess := make([]*gateway.Session, 2*passStride)
	for i := range sess {
		sess[i] = gateway.NewTestSession(uint64(i + 1))
		h.Enter(sess[i], int64(i+1), fmt.Sprint("p", i), 1, "z", Position{})
		h.StartMove(sess[i], MoveOrder{Dest: Position{X: 9000}, Speed: 50})
	}
	now = now.Add(time.Second)
	h.paused = func() {
		h.paused = nil
		for _, s := range sess {
			if _, st := h.StartMove(s, MoveOrder{Dest: Position{X: -9000}, Speed: 99}); st != MoveAccepted {
				t.Errorf("a new leg: %v", st)
			}
		}
	}
	h.AdvanceMovers(func(int64) float64 { return 50 })
	for i := range sess {
		if e, _ := h.EntityByCharacterID(int64(i + 1)); e.Move == nil || e.Move.Speed != 99 {
			t.Fatalf("character %d walks %+v", i+1, e.Move)
		}
	}
	// The next pass sees a speed that did change.
	now = now.Add(time.Second)
	h.AdvanceMovers(func(int64) float64 { return 70 })
	if e, _ := h.EntityByCharacterID(1); e.Move == nil || e.Move.Speed != 70 {
		t.Errorf("a changed speed: %+v", e.Move)
	}
}

// Somebody the index has who arrives anew is listed once, where they are now.
func TestAnIndexedArrivalIsListedOnce(t *testing.T) {
	h := NewHub()
	s := []*gateway.Session{gateway.NewTestSession(1), gateway.NewTestSession(2)}
	for i := range s {
		h.Enter(s[i], int64(i+1), fmt.Sprint("p", i), 1, "z", Position{})
	}
	_, through := h.SnapshotWithArrival()
	h.ChangeZone(s[0], "y", Position{})
	h.ChangeZone(s[0], "z", Position{X: 700})
	got := h.ZoneCandidates("z", []uint64{1, 2}, through)
	if ids := idsOf(got); !slices.Equal(ids, []int64{1, 2}) {
		t.Fatalf("listed %v", ids)
	}
	for _, e := range got {
		if e.CharacterID == 1 && e.Pos.X != 700 {
			t.Errorf("listed where they were: %+v", e.Pos)
		}
	}
}
