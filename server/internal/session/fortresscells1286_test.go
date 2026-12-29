package session

import (
	"math"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// gateYard is region 97/168, flat, with a floor of two cells 100 x 40 at local
// (960, 1000) that is the event zone POS_GATE_1.
func gateYard() *navmesh.World {
	return yardOf("POS_Gate_1_r90", worldmap.RegionID(97, 168), navmesh.MapObject{X: 960, Z: 1000})
}

// yardOf is a flat region at o's height with that floor at o.
func yardOf(event string, region int, o navmesh.MapObject) *navmesh.World {
	no := uint16(navmesh.NoCell)
	floor := &navmesh.CollisionMesh{
		Vertices: []navmesh.CVertex{{X: 0, Y: 2, Z: 0}, {X: 100, Y: 2, Z: 0}, {X: 100, Y: 2, Z: 40}, {X: 0, Y: 2, Z: 40}},
		Push:     []uint8{96, 32, 224, 160},
		Cells:    []navmesh.CCell{{A: 0, B: 1, C: 2}, {A: 0, B: 2, C: 3}},
		Outline: []navmesh.CEdge{{V0: 0, V1: 1, CellFrom: 0, CellTo: no}, {V0: 1, V1: 2, CellFrom: 0, CellTo: no},
			{V0: 2, V1: 3, CellFrom: 1, CellTo: no}, {V0: 3, V1: 0, CellFrom: 1, CellTo: no}},
		Internal:   []navmesh.CEdge{{V0: 0, V1: 2, CellFrom: 0, CellTo: 1, Flags: 4}},
		Events:     []string{event},
		CellEvents: []uint8{0xc0, 0xc0},
	}
	r := flatRegion927(float32(o.Y))
	o.ResourceID = 1286
	r.Objects = []navmesh.MapObject{o}
	r.Cells[0].Objects = []uint16{0}
	return navmesh.NewWorld(map[uint32]*navmesh.CollisionMesh{1286: floor}, map[int]*navmesh.Region{region: r})
}

// Round 1286: a structure stops a walk at its zone's own cells, everybody who
// comes in and nobody who is in them.
func TestRound1286AGateStopsAtItsCells(t *testing.T) {
	SetNavmesh(gateYard())
	oldDeps := cosWorld.deps.Load()
	t.Cleanup(func() {
		SetNavmesh(nil)
		fortressStanding.Store(nil)
		cosWorld.deps.Store(oldDeps)
	})
	const zone = "jangan"
	region := uint16(worldmap.RegionID(97, 168))
	hub := world.NewHub()
	x0, z0 := worldOfRegionLocal(zone, region, 1010, 950)
	xi, zi := worldOfRegionLocal(zone, region, 1010, 1020)
	x1, z1 := worldOfRegionLocal(zone, region, 1010, 1080)
	gate := &fortressStruct{fortress: 1, zone: zone, event: "pos_gate_1", pos: world.Position{X: xi, Z: zi},
		// A line of the old kind elsewhere: it must not be asked.
		line:   [4]float64{x0 - 50, z0 + (zi-z0)/7, x0 + 50, z0 + (zi-z0)/7},
		Struct: siege.Struct{Kind: siege.Gate, HP: 5, MaxHP: 5}}
	fortressStanding.Store(&fortressField{hub: hub, structs: []*fortressStruct{gate}, byEvent: map[string][]*fortressStruct{"pos_gate_1": {gate}},
		battles: map[int64]*siege.Battle{}})
	d := cosWorld.depsNow()
	d.hub = hub
	cosWorld.deps.Store(&d)
	me := world.Entity{CharacterID: 12860001, Zone: zone, Pos: world.Position{X: x0, Z: z0}}
	in := world.Entity{CharacterID: 12860001, Zone: zone, Pos: world.Position{X: xi, Y: 2, Z: zi}}

	want := func(what string, sx, sz float64, blocked, stopped bool) {
		t.Helper()
		if way := math.Hypot(sx-x0, sz-z0); blocked != stopped || stopped && (way < 48.5 || way > 50.01) {
			t.Errorf("%s: stopped %v after %.2f, want %v at 50", what, blocked, way, stopped)
		}
	}
	x, z, b := doorStop(hub, me, x0, z0, x1, z1)
	want("a player", x, z, b, true)
	x, z, b = doorStop(hub, me, x0, z0, xi, zi)
	want("a player into it", x, z, b, true)
	x, z, b = doorStop(world.NewHub(), me, x0, z0, x1, z1)
	want("in another world", x, z, b, false)
	x, z, b = doorStop(hub, in, xi, zi, x1, z1)
	want("one who stands in it", x, z, b, false)
	x, z, b = doorStop(hub, me, x0, z0, x0+40, z0)
	want("past it", x, z, b, false)
	if !claimThroughDoor(hub, me, world.Position{X: x1, Z: z1}) || claimThroughDoor(hub, me, world.Position{X: x0 + 40, Z: z0}) {
		t.Error("a claim beyond the gate stands, or one beside it does not")
	}
	run := func(h *world.Hub) (world.Position, bool) {
		at, wall, ok := navRunWall(h, zone, me.Pos, (x1-x0)/130, (z1-z0)/130, 130)
		if !ok {
			t.Fatal("no mesh under the run")
		}
		return at, wall
	}
	at, wall := run(hub)
	want("a heading run", at.X, at.Z, wall, true)
	at, wall = run(nil)
	want("a run in no world", at.X, at.Z, wall, false)
	const owner = 12860002
	if _, ok := world.Locate(owner); ok {
		t.Fatal("the COS's owner is in a hub")
	}
	at, wall = cosLeg(&cosObj{owner: owner, zone: zone}, me.Pos, world.Position{X: x1, Z: z1})
	want("a COS", at.X, at.Z, wall, true)
	monsters := combat.NewHub()
	m := monsters.Spawn(zone, "Mangyang", x0, 0, z0, 1000, 0, 0, 0)
	statusFX.forgetMonster(m.ID)
	(&monsterAI{monsters: monsters, world: hub}).startLeg(&brain{id: m.ID, m: *m}, x1, z1, 0, "leg")
	after, _ := monsters.Get(m.ID)
	want("a monster", after.DestX, after.DestZ, true, true)

	gate.State = siege.StateOpen
	x, z, b = doorStop(hub, me, x0, z0, x1, z1)
	want("open", x, z, b, false)
	gate.State = 1
	x, z, b = doorStop(hub, me, x0, z0, x1, z1)
	want("broken", x, z, b, false)
	// A tower or a heart lets nobody in, whole or not.
	gate.Kind, gate.foot = siege.GuardTower, &combat.Footprint{}
	x, z, b = doorStop(hub, me, x0, z0, x1, z1)
	want("a broken tower", x, z, b, true)
}
