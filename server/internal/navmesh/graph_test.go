package navmesh

import (
	"math"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// flatRegion is a synthetic region: flat ground at height h, the tiles left
// of column `split` in cell 0 and the rest in cell 1, and `walls` as blocking
// internal edges (flag 3).
func flatRegion(h float32, split int, walls ...[4]float32) *Region {
	r := &Region{
		Cells: []Cell{
			{MinX: 0, MinZ: 0, MaxX: float32(split) * TileSize, MaxZ: RegionSpan},
			{MinX: float32(split) * TileSize, MinZ: 0, MaxX: RegionSpan, MaxZ: RegionSpan},
		},
		Tiles:        make([]Tile, TileCount),
		Heights:      make([]float32, HeightCount),
		PlaneTypes:   make([]byte, PlaneCount),
		PlaneHeights: make([]float32, PlaneCount),
	}
	for i := range r.Tiles {
		if i%TileMapSide >= split {
			r.Tiles[i].Cell = 1
		}
	}
	for i := range r.Heights {
		r.Heights[i] = h
	}
	for _, w := range walls {
		r.InternalEdges = append(r.InternalEdges, Edge{AX: w[0], AZ: w[1], BX: w[2], BZ: w[3], Flags: 3, CellFrom: 0, CellTo: 1, RegionFrom: -1, RegionTo: -1})
	}
	return r
}

// oneRegion is a world of one region, and its id.
func oneRegion(r *Region, placed ...*Placed) (*World, int) {
	id := worldmap.RegionID(97, 168)
	return &World{graphs: map[int]*Graph{id: buildRegion(id, r, placed)}}, id
}

// stepFrom steps a player named at (x, y, z) by (dx, dz).
func stepFrom(t *testing.T, w *World, id int, at V3, dx, dz float64) (Record, bool, bool) {
	t.Helper()
	r, ok := w.Record(id, at.X, at.Y, at.Z)
	if !ok {
		t.Fatalf("nothing to stand on at %+v", at)
	}
	return w.Step(true, r, at.X+dx, at.Z+dz)
}

func TestTerrainWallStopsTheNoSlideWalk(t *testing.T) {
	// A wall along x = 100 between cell 0 (x < 100) and cell 1.
	w, id := oneRegion(flatRegion(5, 5, [4]float32{100, 0, 100, 1920}))
	r, blocked, refused := stepFrom(t, w, id, V3{50, 5, 500}, 100, 0)
	if !blocked || refused {
		t.Fatalf("the walk through a terrain wall was not blocked: %+v", r)
	}
	// READ (c:0x4047a0, its nudge c:0xe1b850): the crossing moved at most 0.2
	// toward the centre of the cell the mover is in, cell 0's (50, 960).
	want := V2{100, 500}.Add(V2{50 - 100, 960 - 500}.Norm().Mul(0.2))
	if (V2{r.X, r.Z}).Dist(want) > 1e-3 || r.Y != 5 || r.Object != OnTerrain || r.Cell != 0 {
		t.Errorf("stopped at %+v, want %+v at height 5", r, want)
	}
	// A walk that stays on its side is not.
	if r, blocked, refused := stepFrom(t, w, id, V3{50, 5, 500}, -20, 30); blocked || refused || r.X != 30 || r.Z != 530 {
		t.Errorf("a clear walk: %+v", r)
	}
}

// A 20 x 20 box object at (500, 500): three walls (0x03) and a doorway (0)
// on its south side (z = 490), two cells.
func boxObject() *CollisionMesh {
	return &CollisionMesh{
		Vertices: []CVertex{{-10, 3, -10}, {10, 3, -10}, {10, 3, 10}, {-10, 3, 10}},
		Cells:    []CCell{{0, 1, 2}, {0, 2, 3}},
		Outline: []CEdge{
			{V0: 0, V1: 1, CellFrom: 0, CellTo: NoCell, Flags: 0}, // z = -10: the doorway
			{V0: 1, V1: 2, CellFrom: 0, CellTo: NoCell, Flags: 3},
			{V0: 2, V1: 3, CellFrom: 1, CellTo: NoCell, Flags: 3},
			{V0: 3, V1: 0, CellFrom: 1, CellTo: NoCell, Flags: 3},
		},
		Internal: []CEdge{{V0: 0, V1: 2, CellFrom: 0, CellTo: 1, Flags: 4}},
	}
}

func TestObjectWallsAndDoorway(t *testing.T) {
	g := flatRegion(0, 48)
	// The object listed by the cell under it, as a real .nvm lists it.
	g.Objects = []MapObject{{ResourceID: 7, X: 500, Z: 500}}
	g.Cells[0].Objects = []uint16{0}
	w, id := oneRegion(g, Place(boxObject(), 0, V3{500, 0, 500}, 0))
	// From the west, into a wall (0x03): blocked, on the terrain.
	r, blocked, _ := stepFrom(t, w, id, V3{480, 0, 500.5}, 20, 0)
	if !blocked || r.Object != OnTerrain || r.X >= 490 {
		t.Fatalf("into the west wall: %+v %v", r, blocked)
	}
	// From the south through the doorway (flag 0): onto the box, at its 3.
	r, blocked, refused := stepFrom(t, w, id, V3{500.5, 0, 480}, 0, 15)
	if blocked || refused || r.Object != 0 || math.Abs(r.Y-3) > 1e-9 {
		t.Fatalf("through the doorway: %+v", r)
	}
	// On it, walking north into its own wall: blocked inside (0x02).
	r, blocked, _ = w.Step(true, r, r.X, r.Z+20)
	if !blocked || r.Object != 0 || r.Z >= 510 {
		t.Fatalf("into the north wall from inside: %+v", r)
	}
	// And back out of the doorway: off the box.
	r, blocked, refused = stepFrom(t, w, id, V3{500.5, 3, 500}, 0, -20)
	if blocked || refused || r.Object != OnTerrain || r.Y != 0 || r.Z != 480 {
		t.Fatalf("out of the doorway: %+v %v %v", r, blocked, refused)
	}
	// The yaw turns the mesh the game's way: local +X to (cos, 0, sin).
	p := Place(boxObject(), 0, V3{0, 0, 0}, math.Pi/2)
	if v := p.Vertices[1]; math.Abs(v.X-10) > 1e-9 || math.Abs(v.Z-10) > 1e-9 {
		t.Errorf("(10, -10) turned a quarter: %+v, want (10, 10)", v)
	}
}

func TestWorldWalkAcrossRegionsAndTheMirror(t *testing.T) {
	ox, oy := 97, 168
	// Two regions side by side in world X (region y drives world X): 97/168
	// and 97/169. A wall in 97/169 at local x = 300.
	a := worldmap.RegionID(97, 168)
	b := worldmap.RegionID(97, 169)
	w := NewWorld(nil, map[int]*Region{a: flatRegion(1, 48), b: flatRegion(2, 15, [4]float32{300, 0, 300, 1920})})
	// From local (1800, 960) of 97/168 east 600: into 97/169 and its wall.
	x0, z0 := worldmap.ToWorld(97, 168, 1800, 960, ox, oy)
	r := w.Walk(ox, oy, x0, math.NaN(), z0, x0+600, z0)
	if !r.Blocked || !r.Checked {
		t.Fatalf("the walk into 97/169's wall: %+v", r)
	}
	rx, ry, lx, lz := worldmap.FromWorld(r.X, r.Z, ox, oy)
	if rx != 97 || ry != 169 || math.Abs(lx-300) > 0.25 || math.Abs(lz-960) > 0.25 || r.Y != 2 {
		t.Errorf("stopped in %d/%d at local (%.2f, %.2f) height %.1f, want 97/169 at (300, 960) height 2", rx, ry, lx, lz, r.Y)
	}
	// The mirror: a world step +Z is a local step -Z.
	x1, z1 := worldmap.ToWorld(97, 168, 500, 500, ox, oy)
	r = w.Walk(ox, oy, x1, 1, z1, x1, z1+100)
	_, _, _, lz1 := worldmap.FromWorld(r.X, r.Z, ox, oy)
	if math.Abs(lz1-400) > 1e-6 || r.Blocked {
		t.Errorf("world +100 Z is local %.2f, want 400", lz1)
	}
	// Where no region has a mesh the walk is not checked.
	if r := w.Walk(ox, oy, 0, 0, 1e6, 10, 1e6); r.Checked || r.Blocked {
		t.Errorf("a walk with no mesh: %+v", r)
	}
}

func TestParseNVMRoundTripsAndRejectsTruncation(t *testing.T) {
	if _, err := ParseNVM([]byte("JMXVNVM 1000\x00")); err == nil {
		t.Error("a truncated .nvm parsed")
	}
	if _, err := ParseNVM([]byte("not a navmesh at all")); err == nil {
		t.Error("a bad magic parsed")
	}
	if c, err := ParseCollision([]byte("JMXVBMS 0110")); c != nil || err != nil {
		t.Errorf("a .bms with no section: %v %v", c, err)
	}
}

// strips is two open-ended strips of one object: an upper walk along z at
// height 640 and a road along x under it (round 962's shape, Karakoram).
func strips() *Region {
	r := flatRegion(0, 48)
	r.Objects = []MapObject{{ResourceID: 1}}
	r.Cells[0].Objects = []uint16{0}
	return r
}

func stripsMesh(road float32) *Placed {
	return Place(&CollisionMesh{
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
	}, 0, V3{}, 0)
}

// Whoever walks on a road under a walk stays on it from step to step, whatever
// lies over it: the record names the cell (round 1282; round 962's and round
// 1191's places, which settled every leg by its height).
func TestARoadUnderAWalkIsWalkedByItsCell(t *testing.T) {
	for _, road := range []float32{17, 2, -3} {
		w, id := oneRegion(strips(), stripsMesh(road))
		r, ok := w.Record(id, 92, float64(road), 250.5)
		if !ok || r.Object != 0 {
			t.Fatalf("on the road at %v: %+v", road, r)
		}
		for i := 0; i < 40; i++ {
			next, blocked, refused := w.Step(true, r, r.X+1, r.Z)
			if blocked || refused || next.Object != 0 || next.Y != float64(road) {
				t.Fatalf("road at %v, step %d from %+v: %+v %v %v", road, i, r, next, blocked, refused)
			}
			r = next
		}
		// Its side wall stops them.
		if r, blocked, _ := w.Step(true, r, r.X, r.Z+15); !blocked || r.Y != float64(road) {
			t.Errorf("the side wall: %+v %v", r, blocked)
		}
	}
}

// The end of a bridge that lies a little under or over its road: whoever came
// onto it goes on over it, in legs as in one go (round 1191).
func TestABridgeEndUnderItsRoadIsTheBridge(t *testing.T) {
	for _, road := range []float32{2, -0.5, -8} {
		r := flatRegion(road, 48)
		r.Objects = []MapObject{{ResourceID: 1}}
		r.Cells[0].Objects = []uint16{0}
		side := int(math.Sqrt(float64(len(r.Heights))))
		for i := range r.Heights {
			if i%side > 16 {
				r.Heights[i] = -200
			}
		}
		w, _ := oneRegion(r, Place(&CollisionMesh{
			Vertices: []CVertex{{273, 0, 200}, {500, 0, 200}, {500, 0, 300}, {273, 0, 300}},
			Cells:    []CCell{{0, 1, 2}, {0, 2, 3}},
			Outline:  []CEdge{{0, 1, 0, NoCell, 3}, {1, 2, 0, NoCell, 0}, {2, 3, 1, NoCell, 3}, {3, 0, 1, NoCell, 0}},
			Internal: []CEdge{{0, 2, 0, 1, 4}},
		}, 0, V3{}, 0))
		world := func(x, z float64) (float64, float64) { return worldmap.ToWorld(97, 168, x, z, 97, 168) }
		x, z := world(255, 250.5)
		f, y := Foot{}, float64(road)
		for _, to := range []float64{274, 275, 290, 319, 450} {
			tx, tz := world(to, 250.5)
			got := w.WalkFrom(97, 168, f, true, x, y, z, tx, tz)
			if got.Blocked || got.On != 0 || got.Y != 0 {
				t.Fatalf("road at %v, to %v: %+v", road, to, got)
			}
			x, y, z, f = got.X, got.Y, got.Z, got.Foot
		}
	}
}
