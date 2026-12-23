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
}

// DungeonSet is what DungeonsFile holds: the rooms by dungeon region id and
// their navigation meshes by model path (lower case).
type DungeonSet struct {
	Rooms  map[int][]DungeonRoom
	Meshes map[string]*CollisionMesh
}

const (
	dofMagic = "JMXVDOF 0101"
	// DungeonBit marks a dungeon's region id.
	DungeonBit = 0x8000
	// dungeonStitchReach: the ends of two rooms' linked edges that are one
	// passage lie within it (READ: the float 5.0 at c:0xe1b86c).
	dungeonStitchReach = 5.0
	// dungeonSeamReach: how far past a linked edge without a partner a floor
	// is still taken (OURS, as the client's).
	dungeonSeamReach = 1.5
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
			r.skip(36)
			flags := r.u32()
			r.skip(8)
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
		d = BuildDungeon(rooms, w.dungeonSet.Meshes)
	}
	w.dungeons[rid] = d
	return d
}

type edgeRef struct{ room, edge int }

// DungeonGraph is a dungeon's rooms and the links between them, in dungeon
// space. It is not changed after BuildDungeon.
type DungeonGraph struct {
	g     Graph
	order []int
	links map[edgeRef]edgeRef
}

// BuildDungeon places the rooms and pairs their linked edges (READ
// c:0x43ed30: the first edge of a neighbour whose two ends each lie within
// 5.0 of the edge's own, either way round).
func BuildDungeon(rooms []DungeonRoom, meshes map[string]*CollisionMesh) *DungeonGraph {
	d := &DungeonGraph{g: Graph{Objects: map[int]*Placed{}}, links: map[edgeRef]edgeRef{}}
	for i, r := range rooms {
		if c := meshes[strings.ToLower(r.Path)]; c != nil && len(c.Cells) > 0 {
			d.g.Objects[i] = Place(c, i, V3{float64(r.X), float64(r.Y), float64(r.Z)}, float64(r.Yaw))
			d.g.Objects[i].buildGrid()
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
					if (near(a0, b0) && near(a1, b1)) || (near(a0, b1) && near(a1, b0)) {
						d.links[edgeRef{i, e}] = edgeRef{int(nb), f}
						break search
					}
				}
			}
		}
	}
	return d
}

// room is the room whose floor at (x, z) is nearest height y, within a
// step's reach, and that floor's height; -1 with none.
func (d *DungeonGraph) room(x, z, y float64, except int) (int, float64) {
	best, bestY := -1, math.NaN()
	for _, i := range d.order {
		p := d.g.Objects[i]
		if i == except || x < p.Min.X || x > p.Max.X || z < p.Min.Y || z > p.Max.Y {
			continue
		}
		h := surfaceNear(p, x, z, y)
		if math.IsNaN(h) || math.Abs(h-y) > SurfaceReachUp {
			continue
		}
		if best < 0 || math.Abs(h-y) < math.Abs(bestY-y) {
			best, bestY = i, h
		}
	}
	return best, bestY
}

// Height is the floor an arrival at (x, z) stands on: the one nearest refY
// that is not out of a step's reach above it (SurfaceAt's rule), else the
// nearest of all -- a dungeon's floors stack. NaN where there is none.
func (d *DungeonGraph) Height(x, z, refY float64) float64 {
	best, bestIn := math.NaN(), false
	for _, i := range d.order {
		p := d.g.Objects[i]
		if x < p.Min.X || x > p.Max.X || z < p.Min.Y || z > p.Max.Y {
			continue
		}
		list, n := p.near(x, z)
		for i := 0; i < n; i++ {
			c := i
			if list != nil {
				c = int(list[i])
			}
			v0, v1, v2 := p.tri(c)
			h := triangleHeight(v0, v1, v2, x, z)
			if math.IsNaN(h) {
				continue
			}
			in := h <= refY+SurfaceReachUp
			if math.IsNaN(best) || (in && !bestIn) || (in == bestIn && math.Abs(h-refY) < math.Abs(best-refY)) {
				best, bestIn = h, in
			}
		}
	}
	return best
}

// Walk walks from (x, y, z) toward (tx, tz), dungeon space, with no slide:
// to the destination or the first wall. Checked is false, and the point is
// where it started, when no floor lies there.
func (d *DungeonGraph) Walk(x, y, z, tx, tz float64) WalkResult {
	at := V2{x, z}
	on, h := d.room(x, z, y, -1)
	if on < 0 {
		return WalkResult{X: x, Y: y, Z: z, Blocked: true}
	}
	y = h
	to := V2{tx, tz}
	end := func(blocked bool) WalkResult {
		return WalkResult{X: at.X, Y: y, Z: at.Y, Blocked: blocked, Checked: true}
	}
	for guard := int(at.Dist(to)/WalkStep)*2 + 64; guard > 0; guard-- {
		rest := to.Sub(at)
		if rest.Len() <= 1e-5 {
			return end(false)
		}
		dir := rest.Norm()
		next := to
		if rest.Len() > WalkStep {
			next = at.Add(dir.Mul(WalkStep))
		}
		p := d.g.Objects[on]
		ev, hit := d.g.objectWalk(on, at, next, y)
		if !hit {
			h := surfaceNear(p, next.X, next.Y, y)
			if math.IsNaN(h) {
				return end(true)
			}
			at, y = next, h
			continue
		}
		stop := at.Add(dir.Mul(math.Max(at.Dist(ev.point)-ContactPush, 0)))
		if ev.kind == 'b' {
			if h := surfaceNear(p, stop.X, stop.Y, y); !math.IsNaN(h) {
				at, y = stop, h
			}
			return end(true)
		}
		landed := ev.point.Add(dir.Mul(ContactPush))
		if partner, ok := d.links[edgeRef{on, ev.edge}]; ok {
			on = partner.room
			at, y = handOff(d.g.Objects[on], partner.edge, landed, y)
			continue
		}
		reach, h := d.room(landed.X, landed.Y, y, on)
		if reach < 0 && ev.edge >= 0 && p.EdgeFlags[ev.edge]&EdgeLinked != 0 {
			for s := 0.05; s <= dungeonSeamReach && reach < 0; s += 0.05 {
				landed = ev.point.Add(dir.Mul(s))
				reach, h = d.room(landed.X, landed.Y, y, on)
			}
		}
		if reach < 0 { // no room beyond: the dungeon's edge
			if h := surfaceNear(p, stop.X, stop.Y, y); !math.IsNaN(h) {
				at, y = stop, h
			}
			return end(true)
		}
		at, y, on = landed, h, reach
	}
	return end(true)
}

// handOff is the point and height a mover crossing a linked edge has in the
// partner edge's cell (READ c:0x43f390, c:0x45dc60: moved at most 0.2 toward
// the cell's centre when outside it; a wider seam goes to the cell's nearest
// point, OURS, as the client's).
func handOff(p *Placed, edge int, at V2, y float64) (V2, float64) {
	cell := p.EdgeCellFrom[edge]
	if cell < 0 {
		cell = p.EdgeCellTo[edge]
	}
	if cell < 0 {
		return at, y
	}
	if !inCell(p, cell, at) {
		centre := cellCentroid(p, cell)
		way := centre.Sub(at)
		if way.Len() > TerrainBlockNudge {
			way = way.Norm().Mul(TerrainBlockNudge)
		}
		at = at.Add(way)
		if !inCell(p, cell, at) {
			a, b, c := p.tri(cell)
			q := closestInTriangle(a.Plan(), b.Plan(), c.Plan(), at)
			at = q.Add(centre.Sub(q).Norm().Mul(math.Min(ContactPush, q.Dist(centre))))
		}
	}
	return at, cellHeightAt(p, cell, at)
}
