package navmesh

import (
	"math"
	"testing"
)

// Two perpendicular, open-ended strips on a single object. The upper
// walk's wall spans the lower road, which is above a terrain correction.
func archGraph(road float32, sealed bool) *Graph {
	m := &CollisionMesh{
		Vertices: []CVertex{
			{100, 640, 200}, {130, 640, 200}, {130, 640, 300}, {100, 640, 300},
			{90, road, 240}, {140, road, 240}, {140, road, 260}, {90, road, 260},
		},
		Cells: []CCell{{0, 1, 2}, {0, 2, 3}, {4, 5, 6}, {4, 6, 7}},
		Outline: []CEdge{
			{0, 1, 0, NoCell, 0}, {1, 2, 0, NoCell, 3}, {2, 3, 1, NoCell, 0}, {3, 0, 1, NoCell, 3},
			{4, 5, 2, NoCell, 3}, {5, 6, 2, NoCell, 0}, {6, 7, 3, NoCell, 3}, {7, 4, 3, NoCell, 0},
		},
		Internal: []CEdge{{0, 2, 0, 1, 4}, {4, 6, 2, 3, 4}},
	}
	if sealed {
		m.Internal[1].Flags = 7
	}
	r := flatRegion(0, 48)
	r.Cells[0].Objects = []uint16{0}
	return Build(r, []*Placed{Place(m, 0, V3{}, 0)})
}

func TestPassageAfterTerrainCorrection(t *testing.T) {
	g := archGraph(17, false)
	for _, x := range []float64{96, 134} {
		s := g.SurfaceAt(x, 250, 0)
		if s.Object != 0 || s.Height != 17 {
			t.Fatalf("from %v: %+v", x, s)
		}
		for _, on := range []int{OnTerrain, s.Object} {
			step := g.StepTracked(V3{x, 0, 250}, V2{230 - 2*x, 0}, on, false)
			if step.Blocked || step.On != 0 || step.Pos != (V3{230 - x, 17, 250}) {
				t.Errorf("from %v on %v: %+v", x, on, step)
			}
		}
	}
	for _, h := range []float64{17, 640} {
		s := g.SurfaceAt(115, 250, h)
		if s.Height != h || s.Object != 0 {
			t.Errorf("lost level: %+v", s)
		}
	}
	for _, tc := range []struct {
		h float64
		d V2
	}{{640, V2{30, 0}}, {17, V2{0, 20}}} {
		step := g.StepTracked(V3{115, tc.h, 250}, tc.d, 0, false)
		if !step.Blocked || math.Abs(step.Pos.Y-tc.h) > 1e-6 {
			t.Errorf("side wall: %+v", step)
		}
	}
}

func TestPassageDoesNotLiftOntoWallsOrHighBridges(t *testing.T) {
	for _, s := range []Surface{
		archGraph(17, false).SurfaceAt(115, 239.999, 0),
		archGraph(17, false).SurfaceAt(115, 220, 0),
		archGraph(17, true).SurfaceAt(115, 250, 0),
		archGraph(-3, false).SurfaceAt(115, 250, 0),
		archGraph(40, false).SurfaceAt(115, 250, 0),
	} {
		if s.Object != OnTerrain || s.Height != 0 {
			t.Errorf("unexpected pickup: %+v", s)
		}
	}
}
