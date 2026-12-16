package session

// Round 927: the region-local point the control API's reads and events
// report ("local", worldmap.LocalOf) is what PATCH /v1/characters/{name}
// takes back as its position: a character in the world, one that is not,
// a point on each side of a region's edge, and a unique's point from its
// unique_spawned event land where the point was, at the navigation mesh's
// height where the point carries none.

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// flatRegion927 is a region whose whole ground is one walkable cell at
// height h (synthetic).
func flatRegion927(h float32) *navmesh.Region {
	r := &navmesh.Region{
		Cells:        []navmesh.Cell{{MinX: 0, MinZ: 0, MaxX: navmesh.RegionSpan, MaxZ: navmesh.RegionSpan}},
		Tiles:        make([]navmesh.Tile, navmesh.TileCount),
		Heights:      make([]float32, navmesh.HeightCount),
		PlaneTypes:   make([]byte, navmesh.PlaneCount),
		PlaneHeights: make([]float32, navmesh.PlaneCount),
	}
	for i := range r.Heights {
		r.Heights[i] = h
	}
	return r
}

// asPosition is a Local as PATCH's position: what control's positionOf
// reads from the same JSON (y only when the point has one).
func asPosition(l worldmap.Local) *control.PositionChange {
	p := &control.PositionChange{Region: l.Region, X: l.X, Z: l.Z}
	if l.Y != nil {
		p.Y, p.HasY = *l.Y, true
	}
	return p
}

func sameLocal927(t *testing.T, what string, got *worldmap.Local, want worldmap.Local, wantY float64) {
	t.Helper()
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }
	if got == nil || got.Region != want.Region || !near(got.X, want.X) || !near(got.Z, want.Z) || got.Y == nil || !near(*got.Y, wantY) {
		t.Fatalf("%s: %+v, want region %d (%g, %g, %g)", what, got, want.Region, want.X, wantY, want.Z)
	}
}

func TestControl927LocalRoundTrip(t *testing.T) {
	w := newWriteWorld924(t)
	ctx := context.Background()
	jangan, east := worldmap.RegionID(97, 168), worldmap.RegionID(97, 169)
	SetNavmesh(navmesh.NewWorld(nil, map[int]*navmesh.Region{jangan: flatRegion927(12.5), east: flatRegion927(40)}))
	t.Cleanup(func() { SetNavmesh(nil) })
	saved := persistPosition.Load()
	t.Cleanup(func() { persistPosition.Store(saved) })
	persistPosition.Store(true)
	live := ControlLive(w.hub)
	patch := func(id int64, name string, p *control.PositionChange) {
		t.Helper()
		if _, err := w.w.Character(ctx, control.CharacterPatch{CharacterID: id, Name: name, Position: p}); err != nil {
			t.Fatalf("PATCH %s %+v: %v", name, *p, err)
		}
	}
	liveLocal := func() *worldmap.Local {
		t.Helper()
		lv, ok := live(w.aria)
		if !ok {
			t.Fatal("Aria is not live")
		}
		return lv.Local
	}
	storedLocal := func(id int64) *worldmap.Local {
		t.Helper()
		c, err := w.chars.GetByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		l, ok := worldmap.LocalOf(c.Zone, c.Frame, c.PosX, c.PosY, c.PosZ)
		if !ok {
			t.Fatalf("no stored local: %+v", c)
		}
		return &l
	}

	// Aria in the world, a quarter unit inside Jangan's east edge, no
	// height given: the mesh's.
	edgeWest := worldmap.Local{Region: jangan, X: 1919.75, Z: 3.25}
	patch(w.aria, "Aria", asPosition(edgeWest))
	sameLocal927(t, "Aria at the edge", liveLocal(), edgeWest, 12.5)
	// GET /v1/players lists the same point.
	listed := false
	for _, p := range ControlPlayers(w.hub, w.online) {
		if p.CharacterID == w.aria {
			sameLocal927(t, "Aria in the players", p.Local, edgeWest, 12.5)
			listed = true
		}
	}
	if !listed {
		t.Fatal("Aria is not in the players")
	}

	// Her read local sent back unchanged for Cyra, who is not in the world.
	patch(w.cyra, "Cyra", asPosition(*liveLocal()))
	sameLocal927(t, "Cyra from Aria's local", storedLocal(w.cyra), edgeWest, 12.5)
	if p := storedPlace(mustChar(t, w, w.cyra)); p.Region != jangan || math.Abs(p.X-edgeWest.X) > 0.01 {
		t.Fatalf("the PATCH answer's form disagrees: %+v", p)
	}

	// A quarter unit across the edge, in the next region at its height.
	edgeEast := worldmap.Local{Region: east, X: 0.25, Z: 1919.5}
	patch(w.aria, "Aria", asPosition(edgeEast))
	sameLocal927(t, "Aria across the edge", liveLocal(), edgeEast, 40)

	// Cyra's stored local sent back for Aria: she is where Cyra is.
	patch(w.aria, "Aria", asPosition(*storedLocal(w.cyra)))
	sameLocal927(t, "Aria from Cyra's local", liveLocal(), edgeWest, 12.5)

	// A unique's unique_spawned: its local (no y: a field monster's height
	// is the client's terrain) sent back for Aria and for Cyra.
	ux, uz := worldmap.ToWorld(97, 168, 1500.5, 700.25, 97, 168)
	m := combat.Monster{ID: 927001, RefObjID: 1954, CodeName: "MOB_TEST_UNIQUE", Rarity: RarityUnique, Zone: "jangan", X: ux, Y: 0, Z: uz}
	place := feedPlace908()
	AnnounceUniqueSpawn(w.hub, m, false)
	sp := events921(place, events.KindUniqueSpawned)
	if len(sp) != 1 || sp[0].Local == nil || sp[0].Local.Y != nil {
		t.Fatalf("unique_spawned %+v", sp)
	}
	b, _ := json.Marshal(sp[0])
	if !strings.Contains(string(b), `"local":{"region":25000,"x":1500.5,"z":700.25}`) {
		t.Fatalf("the event's JSON: %s", b)
	}
	unique := worldmap.Local{Region: jangan, X: 1500.5, Z: 700.25}
	patch(w.aria, "Aria", asPosition(*sp[0].Local))
	sameLocal927(t, "Aria at the unique", liveLocal(), unique, 12.5)
	patch(w.cyra, "Cyra", asPosition(*sp[0].Local))
	sameLocal927(t, "Cyra at the unique", storedLocal(w.cyra), unique, 12.5)
}

func mustChar(t *testing.T, w *writeWorld924, id int64) *character.Character {
	t.Helper()
	c, err := w.chars.GetByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// pvp_kill's local is the victim's; the killer's when the victim's place
// has none.
func TestPvPKillLocal927(t *testing.T) {
	vx, vz := worldmap.ToWorld(97, 169, 10, 20, 97, 168)
	kx, kz := worldmap.ToWorld(97, 168, 30, 40, 97, 168)
	victim := world.Entity{Name: "Vic", Zone: "jangan", Pos: world.Position{X: vx, Y: 3, Z: vz}}
	killer := world.Entity{Name: "Kim", Zone: "jangan", Pos: world.Position{X: kx, Y: 4, Z: kz}}
	place := feedPlace908()
	publishPvPKill(killer, victim, PvPKillMurder, false)
	victim.Zone = "no-frame-927"
	publishPvPKill(killer, victim, PvPKillMurder, false)
	ev := events921(place, events.KindPvPKill)
	if len(ev) != 2 {
		t.Fatalf("pvp_kill %+v", ev)
	}
	sameLocal927(t, "the victim's", ev[0].Local, worldmap.Local{Region: worldmap.RegionID(97, 169), X: 10, Z: 20}, 3)
	sameLocal927(t, "the killer's", ev[1].Local, worldmap.Local{Region: worldmap.RegionID(97, 168), X: 30, Z: 40}, 4)
}
