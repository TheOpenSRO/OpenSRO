package session

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1271: however many ask at an entrance at once, a side gets no more
// than its half of the fortress.
func TestFortressRoomAtOnce(t *testing.T) {
	ctx := context.Background()
	guilds := guild.NewMemStore()
	old := guildPlateStore.Load()
	SetGuildPlateStore(guilds)
	t.Cleanup(func() {
		SetGuildPlateStore(nil) // and the plates kept of it
		guildPlateStore.Store(old)
		fortressStanding.Store(nil)
	})
	const room, asking = 4, 40
	worlds := reftable.New("ID", "WorldCodeName128", "Type", "WorldMaxCount", "WorldMaxUserCount")
	worlds.Append("2", siege.Defs[0].World, "0", "1", fmt.Sprint(2*room))
	regions := reftable.New("WorldID", "RegionID")
	regions.Append("2", "25000")
	tables := map[string]*reftable.Table{gameworld.TableWorld: worlds, gameworld.TableRegion: regions}
	ref, err := gameworld.Build(func(name string) *reftable.Table { return tables[name] })
	if err != nil {
		t.Fatal(err)
	}
	inner := teleport.Point{ID: 1, Code: "GATE_JA_FORT_GATE1", Region: 25000, X: 300, Z: 400, WorldID: 2}
	_, bucket, pos, _, ok := teleportArrival(inner)
	if !ok {
		t.Fatal("no place behind the entrance")
	}
	hub := world.NewHub()
	f := &fortressField{hub: hub, worlds: map[int64]*gameworld.WorldRef{}, battles: map[int64]*siege.Battle{
		1: {Fortress: 1, Owner: 900, Holder: 900, Allied: func(a, b int64) bool { return true }},
	}}
	for _, w := range ref.Worlds {
		f.worlds[1] = w
	}
	fortressStanding.Store(f)

	sessions, people := map[int64]*gateway.Session{}, []world.Entity{}
	for i := int64(1); i <= asking; i++ {
		id := 127100 + i
		if _, err := guilds.Create(ctx, fmt.Sprint("Guild", i), id, fmt.Sprint("p", i)); err != nil {
			t.Fatal(err)
		}
		sessions[id] = gateway.NewTestSession(uint64(id))
		hub.Enter(sessions[id], id, fmt.Sprint("p", i), 1, "elsewhere", world.Position{})
		e, _ := hub.EntityByCharacterID(id)
		people = append(people, e)
	}
	inside := func() (n int) {
		for _, e := range hub.AllEntities() {
			if f.fortressAt(e.Zone, e.Pos) == 1 {
				n++
			}
		}
		return n
	}

	// Let in, and not arrived yet: the place is taken all the same.
	var dones []func()
	for _, e := range people[:room] {
		code, done := enterFortress(ctx, inner, e)
		if code != 0 {
			t.Fatalf("refused with room left: %#x", code)
		}
		dones = append(dones, done)
	}
	if code, _ := enterFortress(ctx, inner, people[room]); code != siege.ErrEntryFull {
		t.Errorf("one more than the room: %#x, want full", code)
	}
	for _, done := range dones {
		done()
	}
	if len(f.coming) != 0 {
		t.Errorf("%d places still held", len(f.coming))
	}

	// A panic in the check leaves neither the lock nor a place taken.
	allied := f.battles[1].Allied
	f.battles[1].Allied = func(a, b int64) bool {
		if !f.mu.TryLock() {
			panic("asked under the lock")
		}
		f.mu.Unlock()
		return true
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the check did not panic")
			}
		}()
		enterFortress(ctx, inner, people[0])
	}()
	if !f.mu.TryLock() {
		t.Fatal("the lock is still held after a panic")
	}
	f.mu.Unlock()
	if len(f.coming) != 0 {
		t.Errorf("%d places held after a panic", len(f.coming))
	}
	f.battles[1].Allied = allied

	goIn := func(e world.Entity) {
		code, done := enterFortress(ctx, inner, e)
		defer done()
		if code == 0 {
			hub.ChangeZone(sessions[e.CharacterID], bucket, pos)
		}
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, e := range people {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			goIn(e)
		}()
	}
	close(start)
	wg.Wait()
	if n := inside(); n > room {
		t.Errorf("%d inside, room for %d", n, room)
	}
	for _, e := range people {
		if now, _ := hub.EntityByCharacterID(e.CharacterID); f.fortressAt(now.Zone, now.Pos) != 1 {
			goIn(now)
		}
	}
	if n := inside(); n != room || len(f.coming) != 0 {
		t.Errorf("%d inside and %d on the way, want %d and none", n, len(f.coming), room)
	}
}
