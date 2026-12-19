package session

import (
	"fmt"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Keep the same eight observers while growing the zone outside the window.
func BenchmarkMonsterWatchers(b *testing.B) {
	for _, size := range []int{128, 2048} {
		b.Run(fmt.Sprintf("%d", size), func(b *testing.B) {
			hub, monsters := world.NewHub(), combat.NewHub()
			v := newMonsterAOI(hub, monsters, nil)
			old := monsterAOIRuntime.Swap(v)
			defer monsterAOIRuntime.Store(old)
			for i := 1; i <= size; i++ {
				sess := gateway.NewTestSession(uint64(i))
				pos := world.Position{X: cellX(i)}
				if i <= 8 {
					pos.X = 0
				}
				hub.Enter(sess, int64(i), "", 1, "field", pos)
				defer hub.Leave(sess)
			}
			v.reconcile()
			m := combat.Monster{Zone: "field"}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if got := len(monsterWatchers(hub, monsters, m)); got != 8 {
					b.Fatalf("got %d watchers", got)
				}
			}
			b.StopTimer()
		})
	}
}

func TestMonsterWatcherTransitions(t *testing.T) {
	hub, monsters := world.NewHub(), combat.NewHub()
	now := time.Unix(1, 0)
	hub.SetClock(func() time.Time { return now })
	v := installAOIForTest(t, hub, monsters)
	m := combat.Monster{Zone: "field"}
	near, far := world.Position{X: cellX(1)}, world.Position{X: cellX(4)}
	enter := func(id uint64, pos world.Position) *gateway.Session {
		s := gateway.NewTestSession(id)
		hub.Enter(s, int64(id), "", 1, m.Zone, pos)
		t.Cleanup(func() { hub.Leave(s) })
		return s
	}
	check := func(want ...int64) {
		t.Helper()
		var got []int64
		for _, e := range monsterWatchers(hub, monsters, m) {
			if e.Zone != m.Zone {
				t.Fatalf("wrong zone %s", e.Zone)
			}
			got = append(got, e.CharacterID)
		}
		if !sameIDs(got, want) {
			t.Fatalf("got watchers %v, want %v", got, want)
		}
	}
	a := enter(1, near)
	b := enter(2, far)
	check(1)
	v.reconcile()
	hub.Relocate(a, far, world.MoveWalk, 0)
	hub.Relocate(b, near, world.MoveWalk, 0)
	check(1) // Physical cells changed, views did not.
	v.setView(b, world.CellOf(m.Zone, near))
	check(1, 2)
	hub.ChangeZone(a, "elsewhere", near)
	check(2)
	other := world.NewHub()
	hub.Transfer(b, other, m.Zone, near, false)
	check()
	c := enter(3, far)
	hub.StartMove(c, world.MoveOrder{Dest: near, Speed: 500})
	now = now.Add(3 * time.Second)
	check(3) // No view, no mover tick yet. Use the interpolated position.
	held := gateway.NewTestSession(4)
	hub.EnterHeld(held, 4, "", 1, m.Zone, near)
	t.Cleanup(func() { hub.Leave(held) })
	check(3, 4)
	v.setView(held, world.CellOf(m.Zone, far))
	check(3)
	hub.Leave(c)
	check()
	// Repeated arrivals for one session between sweeps never duplicate it.
	d := enter(5, near)
	v.setView(d, world.CellOf(m.Zone, near))
	check(5)
	for i := 0; i < 130; i++ {
		hub.ChangeZone(d, m.Zone, near)
		check(5)
	}
	v.reconcile()
	check(4, 5)
	hub.ChangeZone(d, m.Zone, far)
	check(4, 5) // Still in the old view until the next reconciliation.
	v.reconcile()
	check(4)
}
