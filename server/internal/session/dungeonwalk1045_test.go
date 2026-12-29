package session

import (
	"math"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1045: every mover is walked over a dungeon's rooms. One room, 40 x 40
// about (100, 100) in world space, its floor at height 0 and walls all round.
func TestEveryMoverStopsAtADungeonWall(t *testing.T) {
	oneRoomDungeon(t, 20)
	const zone = "dungeon/32777"
	in, out := world.Position{X: 100, Z: 100}, world.Position{X: 200, Z: 100}
	atWall := func(what string, x, z float64) {
		t.Helper()
		if x > 120 || x < 119 || math.Abs(z-100) > 0.5 {
			t.Errorf("%s ends at (%.2f, %.2f), want the wall at x 120", what, x, z)
		}
	}
	r, ok := navWalk(MoverPlayer, zone, in, out.X, out.Z)
	if !ok || !r.Checked || !r.Blocked {
		t.Fatalf("a player's leg: %+v, %v", r, ok)
	}
	atWall("a player's leg", r.X, r.Z)
	leg := moverLeg(MoverCOS, zone, in, out)
	if !leg.Wall || !leg.Walked || leg.Stuck {
		t.Errorf("a pet's leg: %+v", leg)
	}
	atWall("a pet's leg", leg.End.X, leg.End.Z)
	end, clipped := navLegEnd(zone, in, out.X, out.Z)
	x, y, z := end.X, end.Y, end.Z
	if !clipped || y != 0 {
		t.Errorf("a monster's leg: clipped %v, height %v", clipped, y)
	}
	atWall("a monster's leg", x, z)
	if !navBlocked(zone, world.Position{X: 110, Z: 100}, 140, 100) || navBlocked(zone, world.Position{X: 110, Z: 100}, 90, 100) {
		t.Error("the wander's probe: toward the wall blocked, away from it clear")
	}
	end, blocked, ok := navRunWall(nil, zone, in, 1, 0, 100)
	if !ok || !blocked {
		t.Errorf("a heading run: blocked %v, %v", blocked, ok)
	}
	atWall("a heading run", end.X, end.Z)

	// A claim is taken inside the room and not beyond its wall.
	e := world.Entity{Zone: zone, Pos: in}
	if p, ok := resolveClaim(e, world.Position{X: 90, Y: 5, Z: 110}); !ok || p.Y != 0 {
		t.Errorf("a claim across the room: %+v, %v", p, ok)
	}
	if _, ok := resolveClaim(e, out); ok {
		t.Error("a claim through the wall was taken")
	}
	// Off every floor nothing is known, and nobody is held there.
	e.Pos = world.Position{X: 300, Z: 300}
	if p, ok := resolveClaim(e, out); !ok || p != out {
		t.Errorf("a claim from off the floor: %+v, %v", p, ok)
	}
	if _, ok := navWalk(MoverPlayer, zone, world.Position{X: 300, Z: 300}, 200, 100); ok {
		t.Error("a walk from off the floor counts as walked")
	}
}

// A hatch stands on the floor its walk from the nest ends on, and not on the
// far side of a wall; an arrival above the floor stands on it.
func TestADungeonHatchStandsOnItsFloor(t *testing.T) {
	oneRoomDungeon(t, 20)
	const zone = "dungeon/32777"
	if y, blocked := HatchFooting(zone, 100, 0, 100, 110, 95); blocked || y != 0 {
		t.Errorf("inside the room: height %v, blocked %v", y, blocked)
	}
	if _, blocked := HatchFooting(zone, 100, 0, 100, 130, 100); !blocked {
		t.Error("a hatch behind the wall")
	}
	if y, ok := FieldNestHeight(zone, 100, 29, 100); !ok || y != 0 {
		t.Errorf("a nest above the floor: %v, %v", y, ok)
	}
	if _, ok := FieldNestHeight(zone, 300, 0, 300); ok {
		t.Error("a floor where there is none")
	}
}
