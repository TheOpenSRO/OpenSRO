package navmesh

import (
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// The dungeons' walkable rooms (round 1042). A dungeon has no .nvm: its .dof
// places rooms, each a model with a navigation mesh of its own, and a walk
// goes from room to room over their linked edges (docs/protocol/dungeon.md,
// "Walking between rooms"; the client's NavGraph.build_dungeon).

// DungeonsFile (optional) is the export's rooms of every dungeon.
const DungeonsFile = "dungeons.gob"

// DungeonRoom is a .dof block: its model, where it stands (dungeon space)
// and the blocks its linked edges meet.
type DungeonRoom struct {
	Path       string
	X, Y, Z    float32
	Yaw        float32
	Neighbours []int32
	Circles    []RoomCircle
}

// DungeonSet is what DungeonsFile holds: the rooms by dungeon region id and
// their navigation meshes by model path (lower case).
type DungeonSet struct {
	Rooms  map[int][]DungeonRoom
	Grids  map[int]DungeonGrid // nil in an export from before round 1282
	Meshes map[string]*CollisionMesh
}

// DungeonGrid is a .dof's own list of the rooms in each 200-unit cube
// (section P2; round 1282, READ c:0x446290).
type DungeonGrid struct {
	Min   [3]float32
	Rooms map[uint32][]uint16
}

// dungeonCube is that cube's side (READ the double at c:0xe1b8b8).
const dungeonCube = 200.0

// at is the rooms listed for a point.
func (g DungeonGrid) at(x, y, z float64) []uint16 {
	x, y, z = x-float64(g.Min[0]), y-float64(g.Min[1]), z-float64(g.Min[2])
	if x < 0 || y < 0 || z < 0 {
		return nil
	}
	return g.Rooms[(uint32(y/dungeonCube)<<10|uint32(z/dungeonCube))<<10|uint32(x/dungeonCube)]
}

const (
	dofMagic = "JMXVDOF 0101"
	// DungeonBit marks a dungeon's region id.
	DungeonBit = 0x8000
	// dungeonStitchReach: the ends of two rooms' linked edges that are one
	// passage lie within it (READ: the float 5.0 at c:0xe1b86c).
	dungeonStitchReach = 5.0
)

type dofReader struct {
	b   []byte
	o   int
	bad bool
}

func (r *dofReader) skip(n int) {
	if n < 0 || r.bad || r.o+n > len(r.b) {
		r.bad = true
		return
	}
	r.o += n
}

func (r *dofReader) u32() uint32 {
	r.skip(4)
	if r.bad {
		return 0
	}
	return binary.LittleEndian.Uint32(r.b[r.o-4:])
}

func (r *dofReader) f() float32 { return math.Float32frombits(r.u32()) }

func (r *dofReader) str() string {
	n := int(r.u32())
	at := r.o
	r.skip(n)
	if r.bad {
		return ""
	}
	return string(r.b[at : at+n])
}

func (r *dofReader) flag() bool {
	r.skip(1)
	return !r.bad && r.b[r.o-1] != 0
}

// ParseDOF reads the rooms of a .dof (docs/protocol/dungeon.md, section P0).
func ParseDOF(data []byte) ([]DungeonRoom, error) {
	if len(data) < 0x5c || string(data[:12]) != dofMagic {
		return nil, fmt.Errorf("dof: not a %s", dofMagic)
	}
	r := &dofReader{b: data, o: int(binary.LittleEndian.Uint32(data[12:]))}
	n := int(r.u32())
	if n > 10000 {
		return nil, fmt.Errorf("dof: %d rooms", n)
	}
	var rooms []DungeonRoom
	for i := 0; i < n && !r.bad; i++ {
		room := DungeonRoom{Path: r.str()}
		r.str()
		r.u32()
		room.X, room.Y, room.Z = r.f(), r.f(), r.f()
		room.Yaw = r.f()
		r.skip(4 + 24 + 4 + 4 + 12) // flags, bounds, light, fog colour, fog
		if r.flag() {
			r.skip(16)
		}
		if r.flag() {
			r.skip(28)
		}
		r.str()
		r.skip(8) // room and floor names
		for k := r.u32(); k > 0 && !r.bad; k-- {
			room.Neighbours = append(room.Neighbours, int32(r.u32()))
		}
		r.skip(4 * int(r.u32())) // the blocks drawn with it
		objects := r.u32()
		r.skip(4)
		for ; objects > 0 && !r.bad; objects-- {
			r.str()
			r.str()
			c := RoomCircle{X: r.f(), Y: r.f(), Z: r.f()}
			r.skip(24)
			flags := r.u32()
			r.skip(4)
			c.R2 = r.f()
			if flags&2 != 0 {
				room.Circles = append(room.Circles, c)
			}
			if flags&4 != 0 {
				r.skip(4)
			}
		}
		for lights := r.u32(); lights > 0 && !r.bad; lights-- {
			r.str()
			r.skip(60)
		}
		rooms = append(rooms, room)
	}
	if r.bad {
		return nil, fmt.Errorf("dof: ends inside its rooms")
	}
	return rooms, nil
}

// ParseDOFGrid reads a .dof's grid.
func ParseDOFGrid(data []byte) (DungeonGrid, error) {
	g := DungeonGrid{Rooms: map[uint32][]uint16{}}
	if len(data) < 0x2c || string(data[:12]) != dofMagic {
		return g, fmt.Errorf("dof: not a %s", dofMagic)
	}
	r := &dofReader{b: data, o: int(binary.LittleEndian.Uint32(data[12+7*4:]))}
	g.Min = [3]float32{r.f(), r.f(), r.f()}
	if r.o = int(binary.LittleEndian.Uint32(data[12+2*4:])); r.o > len(data) {
		r.bad = true
	}
	r.skip(12) // the cubes along x, y, z
	for n := r.u32(); n > 0 && !r.bad; n-- {
		k := r.u32()
		for m := r.u32(); m > 0 && !r.bad; m-- {
			g.Rooms[k] = append(g.Rooms[k], uint16(r.u32()))
		}
	}
	if r.bad {
		return g, fmt.Errorf("dof: ends inside its grid")
	}
	return g, nil
}

// ParseDungeonInfo is dungeoninfo.txt's enabled rows: the .dof by region id
// (READ MapLoader::FUN_00426fe0).
func ParseDungeonInfo(text string) map[int]string {
	out := map[int]string{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		c := strings.Split(line, "\t")
		if len(c) < 3 {
			continue
		}
		on, err1 := strconv.Atoi(strings.TrimSpace(c[0]))
		rid, err2 := strconv.Atoi(strings.TrimSpace(c[1]))
		if err1 != nil || err2 != nil || on == 0 || rid < 0 || rid >= DungeonBit {
			continue
		}
		out[rid|DungeonBit] = strings.Trim(strings.TrimSpace(c[2]), `"`)
	}
	return out
}

func readDungeons(path string) (*DungeonSet, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := &DungeonSet{}
	if err := gob.NewDecoder(f).Decode(s); err != nil {
		return nil, fmt.Errorf("%s: %w", DungeonsFile, err)
	}
	return s, nil
}

// SetDungeons gives the world its dungeons (Open does from the export).
func (w *World) SetDungeons(s *DungeonSet) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.dungeonSet, w.dungeons = s, map[int]*DungeonGraph{}
}

// Dungeons is how many dungeons the export holds.
func (w *World) Dungeons() int {
	if w.dungeonSet == nil {
		return 0
	}
	return len(w.dungeonSet.Rooms)
}

// Dungeon is the walkable graph of the dungeon rid, nil without one.
func (w *World) Dungeon(rid int) *DungeonGraph {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dungeonSet == nil {
		return nil
	}
	if d, ok := w.dungeons[rid]; ok {
		return d
	}
	var d *DungeonGraph
	if rooms := w.dungeonSet.Rooms[rid]; len(rooms) > 0 {
		d = BuildDungeon(rid, rooms, w.dungeonSet.Meshes)
		if g, ok := w.dungeonSet.Grids[rid]; ok {
			d.grid = &g
		}
	}
	w.dungeons[rid] = d
	return d
}

type edgeRef struct{ room, edge int }

// DungeonGraph is a dungeon's rooms and the links between them, in dungeon
// space. It is not changed after BuildDungeon.
type DungeonGraph struct {
	g      Graph
	region int32
	order  []int
	links  map[edgeRef]edgeRef
	// circles are each room's, in its own space: x, z and the radius squared.
	circles map[int32][]V3
	grid    *DungeonGrid
}

// BuildDungeon places the rooms and pairs their linked edges (READ
// c:0x43ed30: the first edge of a neighbour whose two ends each lie within
// 5.0 of the edge's own, either way round, c:0x45ec80).
func BuildDungeon(rid int, rooms []DungeonRoom, meshes map[string]*CollisionMesh) *DungeonGraph {
	d := &DungeonGraph{g: Graph{Objects: map[int]*Placed{}}, region: int32(rid), links: map[edgeRef]edgeRef{}, circles: map[int32][]V3{}}
	d.g.list = make([]*Placed, len(rooms))
	for i, r := range rooms {
		if c := meshes[strings.ToLower(r.Path)]; c != nil && len(c.Cells) > 0 {
			d.g.Objects[i] = Place(c, i, V3{float64(r.X), float64(r.Y), float64(r.Z)}, float64(r.Yaw))
			d.g.Objects[i].buildGrid()
			d.g.list[i] = d.g.Objects[i]
			for _, k := range r.Circles {
				at := d.g.list[i].inside(V2{float64(k.X), float64(k.Z)})
				d.circles[int32(i)] = append(d.circles[int32(i)], V3{at.X, at.Y, float64(k.R2)})
			}
			d.order = append(d.order, i)
		}
	}
	linked := func(p *Placed, e int) bool { return p.EdgeOutline[e] && p.EdgeFlags[e]&EdgeLinked != 0 }
	near := func(a, b V3) bool { return a.Dist(b) < dungeonStitchReach }
	for _, i := range d.order {
		p := d.g.Objects[i]
		for e := range p.EdgeFlags {
			if !linked(p, e) {
				continue
			}
			a0, a1 := p.Vertices[p.EdgeV0[e]], p.Vertices[p.EdgeV1[e]]
		search:
			for _, nb := range rooms[i].Neighbours {
				o := d.g.Objects[int(nb)]
				if o == nil {
					continue
				}
				for f := range o.EdgeFlags {
					if !linked(o, f) {
						continue
					}
					b0, b1 := o.Vertices[o.EdgeV0[f]], o.Vertices[o.EdgeV1[f]]
					if near(a0, b0) {
						b0, b1 = b1, b0
					} else if !near(a0, b1) {
						continue
					}
					if near(a1, b0) {
						d.links[edgeRef{i, e}] = edgeRef{int(nb), f}
						break search
					}
				}
			}
		}
	}
	return d
}
