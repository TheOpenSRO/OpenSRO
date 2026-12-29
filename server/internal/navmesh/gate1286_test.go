package navmesh

import (
	"math"
	"testing"
)

// gateRoad is a 300 x 100 road over flat ground whose middle third (cells 2 and
// 3) is the event "Gate_1", in region 1/1.
func gateRoad(edge uint8) *World {
	c := &CollisionMesh{Events: []string{"other", "Gate_1"}}
	for i := 0; i <= 3; i++ {
		x := float32(i * 100)
		c.Vertices = append(c.Vertices, CVertex{X: x, Y: 5, Z: 0}, CVertex{X: x, Y: 5, Z: 100})
	}
	no := uint16(NoCell)
	for i := uint16(0); i < 3; i++ {
		a := i * 2
		c.Cells = append(c.Cells, CCell{A: a, B: a + 2, C: a + 3}, CCell{A: a, B: a + 3, C: a + 1})
		c.Outline = append(c.Outline, CEdge{V0: a, V1: a + 2, CellFrom: a, CellTo: no, Flags: 0}, CEdge{V0: a + 1, V1: a + 3, CellFrom: a + 1, CellTo: no, Flags: 0})
		c.Internal = append(c.Internal, CEdge{V0: a, V1: a + 3, CellFrom: a, CellTo: a + 1, Flags: 4})
		if i > 0 {
			c.Internal = append(c.Internal, CEdge{V0: a, V1: a + 1, CellFrom: a - 2, CellTo: a + 1, Flags: 4})
		}
	}
	c.Outline = append(c.Outline, CEdge{V0: 0, V1: 1, CellFrom: 1, CellTo: no, Flags: 0}, CEdge{V0: 6, V1: 7, CellFrom: 4, CellTo: no, Flags: 0})
	if edge == 0 {
		c.CellEvents = []uint8{0, 0, 0xc1, 0xc1}
	} else { // the seam at x 100, from cell 0 to cell 3
		c.EdgeEvents = make([]uint8, len(c.Outline)+len(c.Internal))
		c.EdgeEvents[len(c.Outline)+2] = edge
	}
	r := &Region{Cells: []Cell{{MaxX: RegionSpan, MaxZ: RegionSpan, Objects: []uint16{0}}},
		Tiles: make([]Tile, TileCount), Heights: make([]float32, HeightCount), PlaneTypes: make([]byte, PlaneCount),
		PlaneHeights: make([]float32, PlaneCount), Objects: []MapObject{{ResourceID: 1, X: 800, Z: 800}}}
	return NewWorld(map[uint32]*CollisionMesh{1: c}, map[int]*Region{0x0101: r})
}

// at walks from local (x, z) to (tx, tz) with the names in shut closed.
func (w *World) at(shut Shut, x, y, z, tx, tz float64) (float64, float64, bool) {
	_, bx, bz := toLocal(0, 0, 1, 1)
	r := w.WalkGated(shut, 1, 1, Foot{}, true, x-bx, y, bz-z, tx-bx, bz-tz)
	return r.X + bx, bz - r.Z, r.Blocked
}

// A shut gate lets nobody in, from the road or over its side; who is in it walks
// about and out. An open one is a road.
func TestAGatesCellsLetNobodyInWhileShut(t *testing.T) {
	w := gateRoad(0)
	asked := ""
	shut := func(n string, in bool) bool { asked = n; return in && n == "gate_1" }
	door := func(n string, _ bool) bool { return n == "gate_1" }
	for _, c := range []struct {
		name          string
		x, y, z       float64
		tx, tz, stopX float64
		shut          Shut
		blocked       bool
	}{
		{"along the road", 850, 5, 850, 950, 850, 900, shut, true},
		{"back along it", 1050, 5, 860, 950, 860, 1000, shut, true},
		{"open", 850, 5, 850, 950, 850, 950, func(string, bool) bool { return false }, false},
		{"no gates known", 850, 5, 850, 950, 850, 950, nil, false},
		{"from inside, out", 950, 5, 850, 1050, 850, 1050, shut, false},
		{"inside, over its two cells", 910, 5, 890, 990, 810, 990, shut, false},
		{"from inside a door, out", 950, 5, 850, 1050, 850, 1000, door, true},
		{"from inside a door, back", 950, 5, 850, 850, 850, 900, door, true},
		{"inside a door", 910, 5, 890, 990, 810, 990, door, false},
		{"beside it", 810, 5, 850, 890, 850, 890, shut, false},
	} {
		x, _, blocked := w.at(c.shut, c.x, c.y, c.z, c.tx, c.tz)
		if blocked != c.blocked || math.Abs(x-c.stopX) > 1.3 {
			t.Errorf("%s: ends at %.2f blocked %v, want %.0f %v", c.name, x, blocked, c.stopX, c.blocked)
		}
	}
	if asked != "gate_1" {
		t.Errorf("asked for %q", asked)
	}
	if _, z, blocked := w.at(shut, 950, 0, 780, 950, 850); !blocked || z > 800 || z < 798 {
		t.Errorf("from the field over the side: ends at %.2f blocked %v, want before 800", z, blocked)
	}
}

// An edge's event stops the way from the lower cell to the higher, not the way
// back.
func TestAnEdgesEventStopsOneWay(t *testing.T) {
	shut := func(_ string, in bool) bool { return in }
	for _, c := range []struct {
		ev      uint8
		x, tx   float64
		blocked bool
	}{{0xc1, 850, 950, true}, {0xc1, 950, 850, false}, {0x81, 850, 950, false}} {
		if x, _, blocked := gateRoad(c.ev).at(shut, c.x, 5, 850, c.tx, 850); blocked != c.blocked {
			t.Errorf("event %#x from %.0f to %.0f: ends at %.2f blocked %v", c.ev, c.x, c.tx, x, blocked)
		}
	}
}

func TestTheZoneOfAMeshsEvent(t *testing.T) {
	table, err := ParseObjectString([]byte("JMXVOBJI1000\r\n2\r\n0x4447ac01 0x00000000 71 68 0x0 0x0 0x0 0x0 \"POS_A\"\r\n0xffff0001 0x0 1 128 0x0 0x0 0x0 0x0 \"POS_B\"\r\n"))
	if err != nil || len(table) != 1 || table[0x4447ac01] != "pos_a" {
		t.Fatalf("the placed objects' zones: %v %v", table, err)
	}
	for _, c := range [][3]string{{"Pos_Gate_01_r90", "", "pos_gate_01"}, {"pos_gate_01_r270", "pos_a", "pos_gate_01"}, {"EVENT", "pos_a", "pos_a"},
		{"GATE_JINSI_OUT", "", "gate_jinsi_out"}, {"start_pos_1", "", "start_pos_1"}, {"_r1", "", "_r1"}} {
		if got := zoneOf(c[0], c[1]); got != c[2] {
			t.Errorf("%s on an object of %q: %s, want %s", c[0], c[1], got, c[2])
		}
	}
}
