package navmesh

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"
)

// floorRoom is a 40 x 40 floor of two cells, walls (3) but for its east side
// (x = +20) and west side, whose flags are given.
func floorRoom(east, west uint8) *CollisionMesh {
	return &CollisionMesh{
		Vertices: []CVertex{{-20, 0, -20}, {20, 0, -20}, {20, 0, 20}, {-20, 0, 20}},
		Cells:    []CCell{{0, 1, 2}, {0, 2, 3}},
		Outline: []CEdge{
			{V0: 0, V1: 1, CellFrom: 0, CellTo: NoCell, Flags: 3},
			{V0: 1, V1: 2, CellFrom: 0, CellTo: NoCell, Flags: east},
			{V0: 2, V1: 3, CellFrom: 1, CellTo: NoCell, Flags: 3},
			{V0: 3, V1: 0, CellFrom: 1, CellTo: NoCell, Flags: west},
		},
		Internal: []CEdge{{V0: 0, V1: 2, CellFrom: 0, CellTo: 1, Flags: 4}},
	}
}

// Rooms a and b joined over a 0.04 seam at x = 20, c behind b's east wall.
func threeRooms() *DungeonGraph {
	return BuildDungeon(0x8009, []DungeonRoom{
		{Path: `res\A.bsr`, Neighbours: []int32{1}},
		{Path: `res\b.bsr`, X: 40.04, Neighbours: []int32{0}},
		{Path: `res\a.bsr`, X: 81},
	}, map[string]*CollisionMesh{`res\a.bsr`: floorRoom(8, 3), `res\b.bsr`: floorRoom(3, 8)})
}

func TestDungeonWalk(t *testing.T) {
	d := threeRooms()
	near := func(r WalkResult, x, z float64, blocked bool) bool {
		return r.Checked && r.Blocked == blocked && math.Abs(r.X-x) < 0.21 && math.Abs(r.Z-z) < 0.21
	}
	if r := d.Walk(Foot{}, 0, 0, 0, 50, 5); !near(r, 50, 5, false) {
		t.Errorf("over the seam: %+v", r)
	}
	if r := d.Walk(Foot{}, 50, 0, 5, 0, 0); !near(r, 0, 0, false) {
		t.Errorf("back over the seam: %+v", r)
	}
	if r := d.Walk(Foot{}, 0, 0, 0, 90, 0); !near(r, 60.04, 0, true) {
		t.Errorf("a wall with a room behind it: %+v", r)
	}
	if r := d.Walk(Foot{}, 0, 0, 0, 0, 300); !near(r, 0, 20, true) {
		t.Errorf("a wall with nothing behind it: %+v", r)
	}
	// A linked edge that leads nowhere is the dungeon's edge.
	if r := d.Walk(Foot{}, 90, 0, 0, 300, 0); !near(r, 101, 0, true) {
		t.Errorf("a linked edge with no room: %+v", r)
	}
	if r := d.Walk(Foot{}, 0, 0, 35, 0, 0); r.Checked || r.X != 0 || r.Z != 35 {
		t.Errorf("from off every floor: %+v", r)
	}
}

// Two floors, one over the other: a point stands on the one nearer its height,
// and a walk carries the floor it began on (round 1282, READ c:0x43f390).
func TestDungeonFloorsStack(t *testing.T) {
	d := BuildDungeon(0x8009, []DungeonRoom{{Path: "a"}, {Path: "a", Y: 30}}, map[string]*CollisionMesh{"a": floorRoom(3, 3)})
	for _, c := range []struct{ y, want float64 }{{-50, 0}, {14, 0}, {16, 30}, {90, 30}} {
		if h := d.Height(5, 3, c.y); h != c.want {
			t.Errorf("height %v stands on %v, want %v", c.y, h, c.want)
		}
	}
	r := d.Walk(Foot{}, 0, 29, 3, 15, 5)
	if r.Y != 30 || r.On != 1 || !r.Foot.Known || r.Foot.Region != 0x8009 {
		t.Fatalf("over the upper floor: %+v", r)
	}
	if r = d.Walk(r.Foot, r.X, r.Y, r.Z, 0, 3); r.On != 1 || r.Y != 30 || r.Blocked {
		t.Errorf("back again: %+v", r)
	}
	if !math.IsNaN(d.Height(25, 0, 0)) {
		t.Error("a floor beside the rooms")
	}
}

// A room's circles (round 1282, READ c:0x43e100): a walk ends on the rim, one
// that began inside gets out but no deeper in, and a walk exactly along z is
// not looked at.
func TestDungeonCircles(t *testing.T) {
	d := BuildDungeon(0x8009, []DungeonRoom{{Path: "a", X: 100, Yaw: math.Pi, Circles: []RoomCircle{{X: 100, R2: 25}}}},
		map[string]*CollisionMesh{"a": floorRoom(3, 3)})
	at := func(r WalkResult, x, z float64, blocked bool) {
		t.Helper()
		if !r.Checked || r.Blocked != blocked || math.Hypot(r.X-x, r.Z-z) > 0.05 {
			t.Errorf("%+v, want (%v, %v) blocked %v", r, x, z, blocked)
		}
	}
	at(d.Walk(Foot{}, 85, 0, 0, 115, 0), 95, 0, true)
	at(d.Walk(Foot{}, 102, 0, 0, 115, 0), 115, 0, false)
	at(d.Walk(Foot{}, 102, 0, 0, 90, 0), 102, 0, true)
	at(d.Walk(Foot{}, 85, 0, 8, 115, 8), 115, 8, false)
	if r, _ := kept([]V3{{0, 0, 25}}, V2{0, -8}, V2{0, 0}); r != 0 {
		t.Error("a step exactly along z was stopped")
	}
}

func TestParseDOF(t *testing.T) {
	var b bytes.Buffer
	put := func(vs ...any) {
		for _, v := range vs {
			if s, ok := v.(string); ok {
				binary.Write(&b, binary.LittleEndian, uint32(len(s)))
				b.WriteString(s)
				continue
			}
			binary.Write(&b, binary.LittleEndian, v)
		}
	}
	b.WriteString("JMXVDOF 0101")
	put(uint32(0x5c), make([]byte, 0x5c-16))
	put(uint32(2))
	for i := range 2 {
		put(`res\r.bsr`, "r", uint32(0), float32(10*i), float32(1), float32(-3), float32(1.5), uint32(0), make([]float32, 6),
			uint32(1), uint32(2), make([]float32, 3), uint8(1), make([]float32, 4), uint8(1), make([]float32, 7),
			"", uint32(0), uint32(0), uint32(1), uint32(1-i), uint32(2), uint32(0), uint32(1),
			uint32(1), uint32(0), "o", `res\o.bsr`, make([]float32, 9), uint32(6), uint32(0), float32(81), uint32(7),
			uint32(1), "l", make([]float32, 15))
	}
	rooms, err := ParseDOF(b.Bytes())
	if err != nil || len(rooms) != 2 || rooms[1].X != 10 || rooms[1].Yaw != 1.5 || len(rooms[1].Neighbours) != 1 || rooms[1].Neighbours[0] != 0 {
		t.Fatalf("%+v %v", rooms, err)
	}
	if c := rooms[1].Circles; len(c) != 1 || c[0].R2 != 81 {
		t.Errorf("the object nobody walks into: %+v", c)
	}
	if _, err := ParseDOF(b.Bytes()[:b.Len()-9]); err == nil {
		t.Error("a cut file parsed")
	}
	if _, err := ParseDOF([]byte("nothing")); err == nil {
		t.Error("not a .dof parsed")
	}
	info := ParseDungeonInfo("1\t9\t\"Dungeon\\e.dof\"\r\n0\t3\t\"off\"\r\n// a line\r\n")
	if len(info) != 1 || info[0x8009] != `Dungeon\e.dof` {
		t.Errorf("%v", info)
	}
}

func TestDOFGrid(t *testing.T) {
	b := make([]byte, 0x2c)
	copy(b, dofMagic)
	u32 := func(vs ...uint32) {
		for _, v := range vs {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
	}
	binary.LittleEndian.PutUint32(b[12+2*4:], uint32(len(b))) // the cubes
	u32(4, 5, 6, 2, 7, 2, 0, 3, 9, 1, 1)
	binary.LittleEndian.PutUint32(b[12+7*4:], uint32(len(b))) // the lowest corner
	u32(math.Float32bits(-200), math.Float32bits(1.5), math.Float32bits(400))
	g, err := ParseDOFGrid(b)
	if err != nil {
		t.Fatal(err)
	}
	if g.Min != [3]float32{-200, 1.5, 400} || len(g.Rooms) != 2 ||
		!slices.Equal(g.Rooms[7], []uint16{0, 3}) || !slices.Equal(g.Rooms[9], []uint16{1}) {
		t.Fatalf("grid %+v", g)
	}
	if _, err := ParseDOFGrid(b[:0x2c+20]); err == nil {
		t.Fatal("a file that ends inside the grid was read")
	}
}
