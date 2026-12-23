package navmesh

import (
	"bytes"
	"encoding/binary"
	"math"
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
	return BuildDungeon([]DungeonRoom{
		{Path: `res\A.bsr`, Neighbours: []int32{1}},
		{Path: `res\b.bsr`, X: 40.04, Neighbours: []int32{0}},
		{Path: `res\a.bsr`, X: 81},
	}, map[string]*CollisionMesh{`res\a.bsr`: floorRoom(8, 3), `res\b.bsr`: floorRoom(3, 8)})
}

func TestDungeonWalk(t *testing.T) {
	d := threeRooms()
	near := func(r WalkResult, x, z float64, blocked bool) bool {
		return r.Checked && r.Blocked == blocked && math.Abs(r.X-x) < 0.1 && math.Abs(r.Z-z) < 0.1
	}
	if r := d.Walk(0, 0, 0, 50, 5); !near(r, 50, 5, false) {
		t.Errorf("over the seam: %+v", r)
	}
	if r := d.Walk(50, 0, 5, 0, 0); !near(r, 0, 0, false) {
		t.Errorf("back over the seam: %+v", r)
	}
	if r := d.Walk(0, 0, 0, 90, 0); !near(r, 60.04, 0, true) {
		t.Errorf("a wall with a room behind it: %+v", r)
	}
	if r := d.Walk(0, 0, 0, 0, 300); !near(r, 0, 20, true) {
		t.Errorf("a wall with nothing behind it: %+v", r)
	}
	// A linked edge that leads nowhere is the dungeon's edge.
	if r := d.Walk(90, 0, 0, 300, 0); !near(r, 101, 0, true) {
		t.Errorf("a linked edge with no room: %+v", r)
	}
	if r := d.Walk(0, 0, 35, 0, 0); r.Checked || r.X != 0 || r.Z != 35 {
		t.Errorf("from off every floor: %+v", r)
	}
	if d.onFloor(0, 0, 21) || !d.onFloor(0, 0, 19) || d.onFloor(0, 40, 0) {
		t.Error("onFloor")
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
			uint32(1), uint32(0), "o", `res\o.bsr`, make([]float32, 9), uint32(4), uint32(0), float32(0), uint32(7),
			uint32(1), "l", make([]float32, 15))
	}
	rooms, err := ParseDOF(b.Bytes())
	if err != nil || len(rooms) != 2 || rooms[1].X != 10 || rooms[1].Yaw != 1.5 || len(rooms[1].Neighbours) != 1 || rooms[1].Neighbours[0] != 0 {
		t.Fatalf("%+v %v", rooms, err)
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

// onFloor reports whether a floor lies at (x, z) within a step of height y.
func (d *DungeonGraph) onFloor(x, y, z float64) bool {
	i, _ := d.room(x, z, y, -1)
	return i >= 0
}
