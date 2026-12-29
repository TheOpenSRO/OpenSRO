package world

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// asRead is e without what no reader sees: the banked allowance.
func asRead(e Entity) Entity {
	e.slot, e.allow, e.allowLeg, e.allowSpeed, e.allowAt = nil, 0, 0, 0, time.Time{}
	return e
}

func checkPublished(t *testing.T, h *Hub, after string) {
	t.Helper()
	h.mu.RLock()
	defer h.mu.RUnlock()
	now := h.clock()
	seen := 0
	h.pub.sessions.Range(func(k, _ any) bool {
		if h.bySession[k.(uint64)] == nil {
			t.Fatalf("after %s: session %d is published and gone", after, k)
		}
		seen++
		return true
	})
	if seen != len(h.bySession) {
		t.Fatalf("after %s: %d sessions published of %d", after, seen, len(h.bySession))
	}
	for id, e := range h.bySession {
		if got, ok := h.EntityBySession(id); !ok || !reflect.DeepEqual(asRead(got), asRead(outLocked(e, now))) {
			t.Fatalf("after %s: session %d reads\n%+v\nwant\n%+v", after, id, asRead(got), asRead(outLocked(e, now)))
		}
	}
	cells := 0
	h.pub.cells.Range(func(_, _ any) bool { cells++; return true })
	if cells != len(h.byCell) {
		t.Fatalf("after %s: %d blocks published of %d", after, cells, len(h.byCell))
	}
	for c := range h.byCell {
		want := map[uint64]int64{}
		h.forWindowLocked(c, func(e *Entity) { want[e.Session.ID()] = e.CharacterID })
		got := map[uint64]int64{}
		for _, w := range h.pub.watchers(c, 0) {
			got[w.Session.ID()] = w.CharacterID
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("after %s: block %v is watched by %v, want %v", after, c, got, want)
		}
	}
	chars := 0
	h.pub.chars.Range(func(_, _ any) bool { chars++; return true })
	if chars != len(h.byChar) {
		t.Fatalf("after %s: %d characters published of %d", after, chars, len(h.byChar))
	}
	for id, e := range h.byChar {
		if got, ok := h.EntityByCharacterID(id); !ok || got.Session != e.Session || got.Arrival != e.Arrival {
			t.Fatalf("after %s: character %d reads another's entity", after, id)
		}
	}
}

// Whatever a method changes, a reader without the lock sees it when the
// method returns.
func TestPublishedIsWhatTheLockHolds(t *testing.T) {
	old := wallFunc.Load()
	defer wallFunc.Store(old)
	SetWallFunc(func(_ *Hub, _ string, from Position, dx, dz, l float64) (Position, bool, bool) {
		return Position{X: from.X + dx*l, Y: from.Y + 1, Z: from.Z + dz*l}, l > 50, true
	})
	r := rand.New(rand.NewSource(1262))
	h, other := NewHub(), NewHub()
	at := time.Unix(1000, 0)
	for _, x := range []*Hub{h, other} {
		x.SetClock(func() time.Time { return at })
	}
	var ss []*gateway.Session
	for i := range 14 {
		ss = append(ss, gateway.NewTestSession(uint64(i+1)))
	}
	pos := func() Position { return Position{X: r.Float64() * 900, Y: r.Float64() * 10, Z: r.Float64() * 900} }
	for step := range 6000 {
		at = at.Add(time.Duration(r.Intn(400)) * time.Millisecond)
		s := ss[r.Intn(len(ss))]
		ch := int64(s.ID()%10 + 1) // four characters are on two sessions at times
		var op string
		switch k := r.Intn(16); k {
		case 0, 1:
			op = "Enter"
			h.enter(s, ch, fmt.Sprint("c", ch), 5, "a", pos(), k == 1)
		case 2:
			op = "Release"
			h.Release(s)
		case 3:
			if r.Intn(3) == 0 {
				op = "Leave"
				h.Leave(s)
			}
		case 4:
			op = "ChangeZone"
			h.ChangeZone(s, []string{"a", "b"}[r.Intn(2)], pos())
		case 5:
			op = "Transfer"
			from := h.For(s)
			from.Transfer(s, []*Hub{h, other}[r.Intn(2)], "a", pos(), r.Intn(2) == 0)
		case 6:
			op = "SetLifeState"
			h.SetLifeState(ch, LifeAlive, LifeDead, at)
			h.SetLifeState(ch+1, LifeDead, LifeAlive, at)
		case 7:
			op = "SetLevel"
			h.SetLevel(ch, r.Intn(100))
		case 8:
			op = "SetHeading"
			h.SetHeading(s, r.Float64())
		case 9, 10:
			op = "StartMove"
			h.StartMove(s, MoveOrder{Dest: pos(), Speed: 50})
		case 11:
			op = "StartMove (heading)"
			h.StartMove(s, MoveOrder{Heading: true, HeadingRadians: r.Float64() * 6, Speed: 50})
			h.WalkHeadingRun(s)
		case 12:
			op = "Halt, Turn"
			h.Turn(s, r.Float64()*6, 3)
			if r.Intn(2) == 0 {
				h.Halt(s)
			}
		case 13:
			op = "Claim, Correct"
			h.Claim(s, pos(), MoveWalk, 0, Bound{Trust: r.Intn(2) == 0, Speed: 50, Slack: 20, Height: 1e3, Sanity: 1e4})
			if r.Intn(4) == 0 {
				h.Correct(s)
			}
		case 14:
			op = "Relocate"
			h.Relocate(s, pos(), MoveHeading, 1)
		case 15:
			op = "AdvanceMovers"
			h.AdvanceMovers(func(id int64) float64 { return 40 + float64(id) })
			h.WalkHeadingRuns()
		}
		for _, x := range []*Hub{h, other} {
			checkPublished(t, x, fmt.Sprintf("step %d, %s", step, op))
		}
	}
}

// A reader never waits for the hub's lock, and ZoneCandidates only does when
// somebody has arrived since the index.
func TestLookupsTakeNoLock(t *testing.T) {
	h := NewHub()
	s := gateway.NewTestSession(1)
	h.Enter(s, 7, "seven", 1, "a", Position{X: 1})
	_, through := h.SnapshotWithArrival()
	h.mu.Lock()
	defer h.mu.Unlock()
	done := make(chan bool)
	go func() {
		a, ok := h.EntityByCharacterID(7)
		b, ok2 := h.EntityBySession(1)
		c := h.ZoneCandidates("a", []uint64{1, 2}, through)
		done <- ok && ok2 && a.Name == "seven" && b.Name == "seven" && len(c) == 1 && len(h.ZoneCandidates("b", []uint64{1}, through)) == 0
	}()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("a lookup answered wrongly")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a lookup waited for the hub's lock")
	}
}

// A character changing zones is found throughout, by readers beside movers.
func TestNobodyIsMissingWhileChangingZones(t *testing.T) {
	h := NewHub()
	s := gateway.NewTestSession(1)
	h.Enter(s, 7, "seven", 1, "a", Position{})
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if _, ok := h.EntityByCharacterID(7); !ok {
					t.Error("character 7 was missing")
					return
				}
				if _, ok := h.EntityBySession(1); !ok {
					t.Error("session 1 was missing")
					return
				}
			}
		}()
	}
	for i := range 3000 {
		h.ChangeZone(s, []string{"a", "b"}[i%2], Position{X: float64(i)})
		h.StartMove(s, MoveOrder{Dest: Position{X: float64(i + 90)}, Speed: 50})
		h.AdvanceMovers(nil)
	}
	close(stop)
	wg.Wait()
}

// Every function that takes the hub's lock for writing publishes, but those
// that change no entity.
func TestEveryWriterPublishes(t *testing.T) {
	quiet := map[string]string{"SetClock": "sets the clock alone"}
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?ms)^func (?:\([^)]*\) )?(\w+)\(.*?^}`).FindAllStringSubmatch(string(src), -1) {
			if !strings.Contains(m[0], "mu.Lock()") || !strings.Contains(m[0], "h.mu.Lock()") {
				continue
			}
			n++
			if quiet[m[1]] == "" && !strings.Contains(m[0], "publishLocked(") && !strings.Contains(m[0], "syncLocked(") {
				t.Errorf("%s: %s writes under the hub's lock and publishes nothing (publish.go)", f, m[1])
			}
		}
	}
	if n < 12 {
		t.Fatalf("only %d writers found", n)
	}
}

// Somebody crossing to and fro between two blocks of a window is among its
// watchers at every moment.
func TestACrosserIsNeverMissed(t *testing.T) {
	h := NewHub()
	a, b := gateway.NewTestSession(1), gateway.NewTestSession(2)
	h.Enter(a, 1, "a", 1, "z", Position{X: 500, Z: 500})
	h.Enter(b, 2, "b", 1, "z", Position{X: 500, Z: 500})
	ea, _ := h.EntityBySession(1)
	step := 0.0 // to a point of the next block, still in a's window
	for d := 10.0; step == 0; d += 10 {
		if c := CellOf("z", Position{X: 500 + d, Z: 500}); c != ea.Cell {
			if !InView(ea.Cell, c) {
				t.Fatal("the next block is out of view")
			}
			step = d
		}
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			p := Position{X: 500 + step*float64(i%2), Z: 500}
			if i%7 == 0 {
				h.ChangeZone(b, "z", p)
			} else {
				h.Relocate(b, p, MoveWalk, 0)
			}
		}
	}()
	for i := range 60000 {
		if len(h.watchers(ea.Cell, 1)) != 1 {
			t.Errorf("look %d: b was in no block", i)
			break
		}
	}
	close(stop)
	<-done
}
