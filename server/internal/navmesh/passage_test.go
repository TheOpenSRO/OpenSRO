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
		archGraph(40, false).SurfaceAt(115, 250, 0),
	} {
		if s.Object != OnTerrain || s.Height != 0 {
			t.Errorf("unexpected pickup: %+v", s)
		}
	}
}

// Round 1191: a road a little under the ground, open at its ends, is what a
// walker coming in by an end is on, so it is what a point there settles on.
func TestALowRoadIsStoodOnAsWalkedOnto(t *testing.T) {
	g := archGraph(-3, false)
	in := g.StepTracked(V3{80, 0, 250}, V2{35, 0}, OnTerrain, false)
	if in.On != 0 || in.Blocked {
		t.Fatalf("a walk in by the open end: %+v", in)
	}
	if s := g.SurfaceAt(115, 250, 0); s.Object != 0 || s.Height != -3 {
		t.Errorf("settled there: %+v", s)
	}
}

// bankBridge is a deck at height 0 from x 273 to 500 whose end lies under or
// over its road; the ground falls away beneath it past x 320.
func bankBridge(end uint8, road float32) *Graph {
	m := &CollisionMesh{
		Vertices: []CVertex{{273, 0, 200}, {500, 0, 200}, {500, 0, 300}, {273, 0, 300}},
		Cells:    []CCell{{0, 1, 2}, {0, 2, 3}},
		Outline:  []CEdge{{0, 1, 0, NoCell, 3}, {1, 2, 0, NoCell, 0}, {2, 3, 1, NoCell, 3}, {3, 0, 1, NoCell, end}},
		Internal: []CEdge{{0, 2, 0, 1, 4}},
	}
	if end != 0 {
		m.Outline[1].Flags = end
	}
	r := flatRegion(road, 48)
	r.Cells[0].Objects = []uint16{0}
	side := int(math.Sqrt(float64(len(r.Heights))))
	for i := range r.Heights {
		if i%side > 16 {
			r.Heights[i] = -200
		}
	}
	return Build(r, []*Placed{Place(m, 0, V3{}, 0)})
}

func TestABridgeEndUnderItsRoadIsTheBridge(t *testing.T) {
	for _, road := range []float32{2, -0.5, -8} {
		bridgeEnd(t, float64(road), bankBridge(0, road))
	}
	// A sealed footprint under the ground is still ground (round 857).
	if s := bankBridge(3, 2).SurfaceAt(300, 250, 2); s.Object != OnTerrain || s.Height != 2 {
		t.Errorf("sealed: %+v", s)
	}
}

func bridgeEnd(t *testing.T, road float64, g *Graph) {
	if h := g.Region.TerrainHeight(300, 250); h != road {
		t.Fatalf("road %v", h)
	}
	if h := g.Region.TerrainHeight(400, 250); h != -200 {
		t.Fatalf("bank %v", h)
	}
	// Whoever stopped on the bridge's end walks on over it, not under it.
	for _, x := range []float64{275, 290, 310, 319} {
		for _, y := range []float64{0, road} {
			s := g.SurfaceAt(x, 250, y)
			if s.Object != 0 || s.Height != 0 {
				t.Errorf("at %v, %v: %+v", x, y, s)
			}
			end := g.StepTracked(V3{x, s.Height, 250}, V2{450 - x, 0}, s.Object, false)
			if end.On != 0 || end.Pos.Y != 0 || end.Blocked {
				t.Errorf("walked on from %v: %+v", x, end)
			}
		}
	}
	// Under the deck, out of a step's reach, stays under it; beside it is ground.
	if s := g.SurfaceAt(400, 250, -200); s.Object != OnTerrain || s.Height != -200 {
		t.Errorf("under the bridge: %+v", s)
	}
	if s := g.SurfaceAt(260, 250, road); s.Object != OnTerrain {
		t.Errorf("before the bridge: %+v", s)
	}
}
