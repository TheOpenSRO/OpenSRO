package navmesh

import "testing"

// A leg's longer steps end where the next one crosses a side or an object's
// bounds, never on the line itself: there the walk turns back without saying it
// is blocked and creeps along the wall.
func TestASpanNeverLeavesAWholeStepToTheSide(t *testing.T) {
	g := &Graph{Region: &Region{Cells: []Cell{{MinX: 100, MinZ: 100, MaxX: 200, MaxZ: 200}}}}
	for _, x := range []float64{110, 150.25, 197, 198.4, 199.2} {
		r := &Record{Footing: Footing{Region: 1, Object: OnTerrain}, X: x, Z: 150}
		n := g.span(r, 1, 0, 500)
		if left := 200 - x - n; left == WalkStep || left > WalkStep {
			t.Errorf("from %v a step of %v leaves %v to the side", x, n, left)
		}
	}
}

// A step that crosses an edge next to a corner is not taken for the walk's
// short steps, which could pass the corner on its other side.
func TestAStepPastACornerIsUnsure(t *testing.T) {
	p := Place(&CollisionMesh{
		Vertices: []CVertex{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 100, Z: 100}, {X: 0, Z: 100}},
		Cells:    []CCell{{A: 0, B: 1, C: 2}, {A: 0, B: 2, C: 3}},
		Outline: []CEdge{{V0: 0, V1: 1, CellFrom: 0, CellTo: NoCell, Flags: 3}, {V0: 1, V1: 2, CellFrom: 0, CellTo: NoCell, Flags: 3},
			{V0: 2, V1: 3, CellFrom: 1, CellTo: NoCell, Flags: 3}, {V0: 3, V1: 0, CellFrom: 1, CellTo: NoCell, Flags: 3}},
		Internal: []CEdge{{V0: 0, V1: 2, CellFrom: 0, CellTo: 1, Flags: 4}},
	}, 0, V3{}, 0)
	for _, c := range []struct {
		from, to V2
		want     bool
	}{{V2{60, 40}, V2{40, 60}, false}, {V2{1, 0.3}, V2{0.1, 1}, true}} {
		pass := &way{}
		if r, cell, _, _ := p.through(0, c.from, c.to, pass); r != 0 || cell != 1 {
			t.Fatalf("%v to %v: answer %#x cell %d, want the other cell", c.from, c.to, r, cell)
		}
		if pass.unsure != c.want {
			t.Errorf("%v to %v: unsure %v, want %v", c.from, c.to, pass.unsure, c.want)
		}
	}
}
