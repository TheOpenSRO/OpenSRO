package session

import (
	"math/rand"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// Round 1257: the watchers are kept view by view. After any run of moves,
// arrivals and departures they are what filing every view anew gives.
func TestAOIWatchersKeptViewByView(t *testing.T) {
	r := rand.New(rand.NewSource(1257))
	v := newMonsterAOI(nil, nil, nil)
	cellAt := func() combat.Cell {
		return combat.Cell{Zone: []string{"a", "b"}[r.Intn(2)], X: r.Intn(5), Z: r.Intn(5)}
	}
	check := func(step int) {
		t.Helper()
		want := map[combat.Cell]map[*aoiView]bool{}
		for _, view := range v.views {
			for x := -AOIRadius; x <= AOIRadius; x++ {
				for z := -AOIRadius; z <= AOIRadius; z++ {
					c := combat.Cell{Zone: view.cell.Zone, X: view.cell.X + x, Z: view.cell.Z + z}
					if want[c] == nil {
						want[c] = map[*aoiView]bool{}
					}
					want[c][view] = true
				}
			}
		}
		if len(want) != len(v.watchers) {
			t.Fatalf("step %d: %d cells watched, want %d", step, len(v.watchers), len(want))
		}
		for c, list := range v.watchers {
			if len(list) != len(want[c]) {
				t.Fatalf("step %d: cell %v has %d watchers, want %d", step, c, len(list), len(want[c]))
			}
			for i, view := range list {
				if !want[c][view] || view.slots[windowSlot(view.cell, c)] != i {
					t.Fatalf("step %d: cell %v, watcher %d is wrong", step, c, i)
				}
			}
		}
	}
	var sessions []*gateway.Session
	var next uint64
	for step := 0; step < 3000; step++ {
		switch n := r.Intn(10); {
		case n < 2 || len(sessions) == 0:
			next++
			sess := gateway.NewTestSession(next)
			sessions = append(sessions, sess)
			v.setView(sess, cellAt())
			if len(sessions) > 40 {
				gone := sessions[0]
				sessions = sessions[1:]
				view := v.views[gone.ID()]
				v.unfileLocked(view)
				delete(v.views, gone.ID())
			}
		default:
			v.setView(sessions[r.Intn(len(sessions))], cellAt())
		}
		if step%25 == 0 || step > 2900 {
			check(step)
		}
	}
}
