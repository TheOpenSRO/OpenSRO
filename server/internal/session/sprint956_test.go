package session

import (
	"math"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 956: a sprint at a field monster, whose Y is its nest's 0, from high
// ground. The figures are the report's shape, not its values: a caster 1,500
// up, a monster 25 away on the level, a limit of 240.
func TestSprintFromHighGroundStaysLevel(t *testing.T) {
	from := world.Position{X: 100, Y: 1500, Z: 200}
	monster := &combat.Monster{X: 125, Y: 0, Z: 200}

	// What was done before: the nest's 0 as a height sends the caster down.
	old := sprintDestination(from, world.Position{X: monster.X, Y: monster.Y, Z: monster.Z}, 10, 240)
	if from.Y-old.Y < 200 {
		t.Fatalf("the old target no longer shows the fault: landed at %+v", old)
	}

	got := sprintDestination(from, sprintTarget(from, monster), 10, 240)
	if got.Y != from.Y {
		t.Fatalf("landing height %v, want the caster's %v", got.Y, from.Y)
	}
	if math.Abs(got.X-115) > 1e-9 || got.Z != 200 {
		t.Fatalf("landed at %+v, want 10 short of the monster on the line to it", got)
	}

	// Beyond the limit: the limit's length toward it, on the level.
	far := &combat.Monster{X: 600, Y: 0, Z: 200}
	got = sprintDestination(from, sprintTarget(from, far), 10, 240)
	if got.Y != from.Y || math.Abs(got.X-340) > 1e-9 {
		t.Fatalf("beyond the limit landed at %+v, want 240 toward it on the level", got)
	}

	// A monster that carries its surface's height keeps it.
	deck := &combat.Monster{X: 125, Y: 1420, Z: 200, HasHeight: true}
	if p := sprintTarget(from, deck); p.Y != 1420 {
		t.Fatalf("a monster with a height of its own was taken at %v", p.Y)
	}
}
