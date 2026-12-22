package gameworld

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
)

type fakeActorHost struct {
	next  int64
	alive map[int64]string
	waves []string
	gates []ActorStep
	bad   string
	shut  bool
}

func (h *fakeActorHost) SpawnWave(st ActorStep) ([]int64, bool) {
	if st.Monster == h.bad {
		return nil, false
	}
	h.waves = append(h.waves, fmt.Sprintf("%s x%d", st.Monster, st.Count))
	var ids []int64
	for i := 0; i < st.Count; i++ {
		h.next++
		h.alive[h.next] = st.Monster
		ids = append(ids, h.next)
	}
	return ids, true
}
func (h *fakeActorHost) SpawnPortal(st ActorStep) bool {
	if h.shut {
		return false
	}
	h.gates = append(h.gates, st)
	return true
}
func (h *fakeActorHost) Alive(id int64) bool { _, ok := h.alive[id]; return ok }
func (h *fakeActorHost) kill(code string, n int) {
	for id, c := range h.alive {
		if c == code && n > 0 {
			delete(h.alive, id)
			n--
		}
	}
}

func runScript(defs []ActorDef, start []string) (*Actors, *fakeActorHost) {
	h := &fakeActorHost{alive: map[int64]string{}}
	a := NewActors(defs, h)
	for _, s := range start {
		a.Trigger(ActorInit, s)
	}
	return a, h
}

func passes(a *Actors, n int) {
	for i := 0; i < n; i++ {
		a.Process()
	}
}

func TestQinShiFloor5(t *testing.T) {
	b6 := &World{}
	seen := map[string]bool{}
	for order := 0; order < 6; order++ {
		a, h := runScript(QinShiScript5(b6, func(n int) int {
			if n != 6 {
				t.Fatalf("%d orders", n)
			}
			return order
		}))
		passes(a, 3)
		if fmt.Sprint(h.waves) != "[MOB_TQ_EASTGUARDIAN x1 MOB_TQ_SOUTHGUARDIAN x1 MOB_TQ_WESTGUARDIAN x1 MOB_TQ_NORTHGUARDIAN x1]" {
			t.Fatalf("first waves %v", h.waves)
		}
		for i, g := range []string{"NORTH", "EAST", "WEST"} {
			h.kill("MOB_TQ_"+g+"GUARDIAN", 1)
			passes(a, 3)
			if len(h.waves) != 4 {
				t.Fatalf("the Flame Master came after %d guardians", i+1)
			}
		}
		h.kill("MOB_TQ_SOUTHGUARDIAN", 1)
		passes(a, 3)
		if len(h.waves) != 5 || h.waves[4] != "MOB_TQ_FLAMEMASTER x1" || len(h.gates) != 0 {
			t.Fatalf("after the guardians: %v, %d gates", h.waves, len(h.gates))
		}
		h.kill("MOB_TQ_FLAMEMASTER", 1)
		passes(a, 3)
		if len(h.gates) != 3 {
			t.Fatalf("%d gates", len(h.gates))
		}
		places := map[float64]bool{}
		for i, g := range h.gates {
			places[g.X] = true
			if g.To != qinShiArrivals6[i] || g.ToWorld != b6 || g.Region != QinShiRegion5 {
				t.Errorf("gate %d leads to %+v", i, g.To)
			}
		}
		if len(places) != 3 {
			t.Errorf("order %d uses a place twice", order)
		}
		seen[fmt.Sprint(h.gates[0].X, h.gates[1].X)] = true
	}
	if len(seen) != 6 {
		t.Errorf("%d different orders, want 6", len(seen))
	}
}

func TestQinShiFloor6(t *testing.T) {
	a, h := runScript(QinShiScript6())
	passes(a, 3)
	if len(h.waves) != 4 {
		t.Fatalf("first waves %v", h.waves)
	}
	// West: fifteen waves of five, each only when the last is dead.
	var west []string
	for _, d := range a.order {
		if d.def.Name == "Chins_Floor6_West" {
			for _, s := range d.def.Steps {
				west = append(west, s.Monster)
			}
		}
	}
	if len(west) != 15 {
		t.Fatalf("%d west waves", len(west))
	}
	for i, c := range west {
		h.kill(c, 4)
		passes(a, 2)
		if n := len(h.waves); n != 4+i {
			t.Fatalf("wave %d: %d waves with one still alive", i, n)
		}
		h.kill(c, 1)
		passes(a, 3)
	}
	if len(h.gates) != 2 || h.gates[0].X != -4587 || h.gates[0].To.Y != 1785 || h.gates[1].To.Z != 7089 {
		t.Fatalf("after the west area: %+v", h.gates)
	}
	for _, c := range []string{"SNAKEGENERAL", "SNAKEGENERAL_CLON", "SNAKEGENERAL_CLON2", "SNAKEGENERAL_CLON3"} {
		if len(h.gates) != 2 {
			t.Fatal("a gate before the last general")
		}
		h.kill("MOB_TQ_"+c, 1)
		passes(a, 3)
	}
	h.kill("MOB_TQ_BLACKSNAKE", 1)
	h.kill("MOB_TQ_WHITESNAKE", 1)
	passes(a, 3)
	// Four gates to the middle; Medusa's opens once.
	if len(h.gates) != 5 || len(h.alive) != 0 {
		t.Errorf("%d gates, want 5; alive %v", len(h.gates), h.alive)
	}
}

func TestActorRules(t *testing.T) {
	// A failed wave is dropped and tells nobody; a gate that cannot stand is
	// tried again; a finished actor ignores a trigger.
	defs := []ActorDef{
		{Name: "a", Steps: []ActorStep{{Monster: "bad", Count: 1, Trigger: "g"}, {Monster: "good", Count: 1}}},
		{Name: "b", Steps: []ActorStep{{Trigger: "a"}}},
		{Name: "g", Steps: []ActorStep{{}}},
	}
	a, h := runScript(defs, []string{"a", "b"})
	h.bad, h.shut = "bad", true
	passes(a, 3)
	if fmt.Sprint(h.waves) != "[good x1]" || len(h.gates) != 0 {
		t.Fatalf("waves %v gates %d", h.waves, len(h.gates))
	}
	h.shut = false
	h.kill("good", 1)
	passes(a, 3)
	if !a.Done("a") || !a.Done("b") || a.Done("g") || len(h.waves) != 1 || len(h.gates) != 1 {
		t.Errorf("a %v b %v g %v, waves %v, gates %d", a.Done("a"), a.Done("b"), a.Done("g"), h.waves, len(h.gates))
	}
}

func TestOpenEvent(t *testing.T) {
	w := reftable.New("ID", "WorldCodeName128", "Type", "WorldMaxCount", "WorldMaxUserCount", "WorldEntryType",
		"WorldEntranceType", "WorldLeaveType", "WorldDurationTime", "WorldEmptyRemainTime", "ConfigGroupCodeName128")
	w.Append("14", QinShiFloor5, "1", "5", "500", "0", "0", "0", "0", "0", "xxx")
	w.Append("15", QinShiFloor6, "1", "5", "500", "0", "0", "0", "0", "0", "xxx")
	r := reftable.New("WorldID", "RegionID")
	r.Append("14", "-32765")
	r.Append("15", "-32766")
	tabs := map[string]*reftable.Table{TableWorld: w, TableRegion: r}
	ref, err := Build(func(n string) *reftable.Table { return tabs[n] })
	if err != nil {
		t.Fatal(err)
	}
	if s := ref.World(14).Starts; len(s) != 1 || s[0] != QinShiArrival5 {
		t.Errorf("B5 starts %+v", s)
	}
	clock := NewFakeClock(time.Now())
	m := NewManager(ManagerConfig{Ref: ref, Clock: clock})
	open := func() *World {
		t.Helper()
		x, err := m.OpenEvent(context.Background(), 14, 5*time.Hour, 6*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	x := open()
	clock.Advance(5*time.Hour - time.Minute)
	x.Sync()
	if x.Closed() {
		t.Fatal("closed before its five hours")
	}
	clock.Advance(time.Minute)
	select {
	case <-x.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("still open after five hours")
	}
}
