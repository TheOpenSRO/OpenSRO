package world

import (
	"math"
	"testing"
)

// Round 1249: a leg's ground height is walked on from the last point asked
// about, not from the leg's beginning each time; a point that point does not
// lead to, and a walk that met a wall, are walked from the beginning.
func TestLegGroundGoesOnFromTheLastPoint(t *testing.T) {
	defer SetGroundFunc(nil)
	var froms []Position
	wallAt := math.Inf(1)
	SetGroundFunc(func(_ string, from Position, x, z float64) (Position, bool, bool) {
		froms = append(froms, from)
		return Position{X: x, Y: x / 10, Z: z}, x < wallAt, true
	})
	origin := Position{X: 100, Y: 10, Z: 50}
	e := Entity{Zone: "z", Move: &Mover{Src: origin, Origin: origin, ground: &legMark{}}}
	ask := func(x, z float64) Position {
		t.Helper()
		e.Pos = Position{X: x, Z: z}
		if at, ok := LegGround(e); !ok || at.Y != x/10 {
			t.Fatalf("at %v: height %v, %v", x, at, ok)
		}
		return froms[len(froms)-1]
	}
	if from := ask(140, 50); from != origin {
		t.Fatalf("the first walk began at %v", from)
	}
	if from := ask(190, 50); from != (Position{X: 140, Y: 14, Z: 50}) {
		t.Fatalf("the second walk began at %v, not where the first ended", from)
	}
	if from := ask(160, 50); from != origin {
		t.Fatalf("a point before the mark was walked to from %v", from)
	}
	if from := ask(260, 90); from != origin {
		t.Fatalf("a point off the mark's line was walked to from %v", from)
	}
	e.Move = &Mover{Src: origin, Origin: origin, ground: &legMark{}}
	wallAt = 150
	ask(140, 50)
	ask(200, 50) // meets the wall: no mark there
	if from := ask(220, 50); from != (Position{X: 140, Y: 14, Z: 50}) {
		t.Fatalf("after a wall the walk began at %v", from)
	}
	e.Move = &Mover{Src: origin, Origin: origin} // no mark kept
	ask(140, 50)
	if from := ask(190, 50); from != origin {
		t.Fatalf("a leg without a mark was walked from %v", from)
	}
}
