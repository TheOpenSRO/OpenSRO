package session

import (
	"context"
	"math"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestFortressGates1058(t *testing.T) {
	guilds := guild.NewMemStore()
	old := guildPlateStore.Load()
	SetGuildPlateStore(guilds)
	t.Cleanup(func() {
		SetGuildPlateStore(nil)
		guildPlateStore.Store(old)
		fortressStanding.Store(nil)
	})
	ours, err := guilds.Create(context.Background(), "Holders", 7, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	hub := world.NewHub()
	_, bucket, _, _, ok := placeRegion(25000, 960, 0, 960, false)
	if !ok {
		t.Fatal("region 25000 has no place")
	}
	at := func(x, z float64) (float64, float64) { return worldOfRegionLocal(bucket, 25000, x, z) }
	// The gate stands across the region's X, near its edge: the line runs on
	// into the next region.
	gate := &fortressStruct{fortress: 1, zone: bucket, line: gateLine(bucket, gameworld.ZonePlace{Region: 25000, X: 1900, Z: 900}),
		Struct: siege.Struct{Kind: siege.Gate, HP: 5, MaxHP: 5}}
	f := &fortressField{hub: hub, structs: []*fortressStruct{gate}, battles: map[int64]*siege.Battle{}}
	fortressStanding.Store(f)
	cross := func(character int64, x float64) (float64, bool) {
		x0, z0 := at(x, 850)
		x1, z1 := at(x, 950)
		sx, sz, blocked := doorStop(hub, world.Entity{CharacterID: character, Zone: bucket}, x0, z0, x1, z1)
		if !blocked && (sx != x1 || sz != z1) {
			t.Errorf("an open way ends at %.1f %.1f, want %.1f %.1f", sx, sz, x1, z1)
		}
		return math.Hypot(sx-x0, sz-z0), blocked
	}
	want := func(what string, character int64, x float64, stopped bool) {
		t.Helper()
		if way, blocked := cross(character, x); blocked != stopped || stopped && math.Abs(way-49.8) > 0.01 {
			t.Errorf("%s: stopped %v after %.2f, want %v", what, blocked, way, stopped)
		}
	}
	want("without a war", 8, 1900, true)
	f.battles[1] = &siege.Battle{Fortress: 1, Holder: ours.ID}
	want("a stranger", 8, 1900, true)
	want("a stranger at the line's end over the edge", 8, 1975, true)
	want("a stranger beside the gate", 8, 1815, false)
	want("one of the holder's", 7, 1900, true)
	x0, z0 := at(1900, 850)
	x1, z1 := at(1900, 950)
	if _, _, blocked := doorStop(hub, world.Entity{CharacterID: 8, Zone: bucket, Pos: world.Position{Y: 123}}, x0, z0, x1, z1); blocked {
		t.Error("stopped on the roof above the gate")
	}
	f.battles[1].Holder = 0
	want("nobody's fortress", 7, 1900, true)
	// A COS's leg meets the same closed gate (cosLeg), in its owner's world.
	oldDeps := cosWorld.deps.Load()
	t.Cleanup(func() { cosWorld.deps.Store(oldDeps) })
	inWorld := func(h *world.Hub) {
		d := cosWorld.depsNow()
		d.hub = h
		cosWorld.deps.Store(&d)
	}
	// An owner no other test has left in a world (world.Locate).
	const cosOwner = 11110001
	if h, ok := world.Locate(cosOwner); ok {
		t.Fatalf("the COS's owner is already in hub %p", h)
	}
	o := &cosObj{owner: cosOwner, zone: bucket}
	inWorld(world.NewHub())
	if _, wall := cosLeg(o, world.Position{X: x0, Z: z0}, world.Position{X: x1, Z: z1}); wall {
		t.Error("a COS of another world was stopped by this one's gate")
	}
	inWorld(hub)
	end, wall := cosLeg(o, world.Position{X: x0, Y: 0, Z: z0}, world.Position{X: x1, Y: 0, Z: z1})
	if !wall || math.Abs(math.Hypot(end.X-x0, end.Z-z0)-49.8) > 0.01 {
		t.Errorf("a COS crossed the closed gate: wall=%v way=%.2f", wall, math.Hypot(end.X-x0, end.Z-z0))
	}
	if _, wall := cosLeg(o, world.Position{X: x0, Y: 123, Z: z0}, world.Position{X: x1, Y: 123, Z: z1}); wall {
		t.Error("a COS above the gate was stopped")
	}
	// A monster's leg meets the same closed gate at the same point, and high
	// ground over the gate stays free.
	monsters := combat.NewHub()
	ai := &monsterAI{monsters: monsters, world: hub}
	for id := int64(1); id <= 4; id++ {
		statusFX.forgetMonster(id) // an earlier test's states, by the same id
	}
	m := monsters.Spawn(bucket, "Mangyang", x0, 0, z0, 1000, 0, 0, 0)
	ai.startLeg(&brain{id: m.ID, m: *m}, x1, z1, 0, "leg")
	after, _ := monsters.Get(m.ID)
	if way := math.Hypot(after.DestX-x0, after.DestZ-z0); math.Abs(way-49.8) > 0.01 {
		t.Errorf("a monster crossed the closed gate: way=%.2f", way)
	}
	high := monsters.Spawn(bucket, "Mangyang", x0, 123, z0, 1000, 0, 0, 0)
	ai.startLeg(&brain{id: high.ID, m: *high}, x1, z1, 0, "leg")
	afterHigh, _ := monsters.Get(high.ID)
	if afterHigh.DestX != x1 || afterHigh.DestZ != z1 {
		t.Errorf("a monster above the gate was stopped: dest (%.2f, %.2f)", afterHigh.DestX, afterHigh.DestZ)
	}
	gate.State = siege.StateOpen
	want("an open gate", 8, 1900, false)
	// Blows read the mesh's static flag, not the gate's state: an open gate
	// still stands between the two sides (siege.md "Blows through a gate").
	if !gateBetween(bucket, world.Position{X: x0, Z: z0}, world.Position{X: x1, Z: z1}, 0) {
		t.Error("blows crossed an open gate")
	}
	openMonster := monsters.Spawn(bucket, "Mangyang", x0, 0, z0, 1000, 0, 0, 0)
	ai.startLeg(&brain{id: openMonster.ID, m: *openMonster}, x1, z1, 0, "leg")
	if afterOpen, _ := monsters.Get(openMonster.ID); afterOpen.DestX != x1 || afterOpen.DestZ != z1 {
		t.Errorf("a monster was stopped by an open gate: dest (%.2f, %.2f)", afterOpen.DestX, afterOpen.DestZ)
	}
	gate.State = siege.StateBroken
	want("a broken gate", 8, 1900, false)
}
