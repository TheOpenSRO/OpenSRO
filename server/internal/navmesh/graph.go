package navmesh

import (
	"math"
	"slices"
)

// The walk's constants, as nav_graph.gd has them (its comments carry the
// READ addresses; OURS where it says so).
const (
	SurfaceReachUp        = 12.0 // OURS: a point query's reach above the reference height
	EdgeBlocksFromOutside = 0x01
	EdgeBlocksFromInside  = 0x02
	EdgeLinked            = 0x08
	EdgeIgnoredFromOut    = 0x10
	ContactPush           = 0.01 // READ: the double at 0x00e1b820
	OnTerrain             = -1
	cellEdgeSlotsKept     = 4 // READ: FUN_0045dcf0
	cellEdgeSlots         = 3 // READ: FUN_0044add0 reads slots 0..2
)

// Placed is one object's navigation mesh in region space
// (NavGraph.PlacedObject).
type Placed struct {
	Index          int
	Vertices       []V3
	Cells          []int32 // flat triples
	Edges          []V2    // flat pairs
	EdgeFlags      []int
	EdgeV0, EdgeV1 []int
	EdgeOutline    []bool
	EdgeInside     []V2
	EdgeCellFrom   []int
	EdgeCellTo     []int
	CellEdges      [][]int
	Normals        []V2 // a vertex's push off the wall (round 1282)
	TerrainCollide bool
	Min, Max       V2
	// Events are the zones of the mesh's events (zoneOf), CellEvents and
	// EdgeEvents CollisionMesh's bytes; nil without any.
	Events                 []string
	CellEvents, EdgeEvents []uint8
	pos                    V3
	cs, sn                 float64
	grid                   *cellGrid // a dungeon's room only (cellgrid.go)
}

// Place is NavGraph.place: the mesh turned by the placement's yaw the game's
// way (a row-vector Y rotation, READ FUN_0043cda0: local +X to (cos, 0, sin))
// and moved to its position.
func Place(c *CollisionMesh, index int, pos V3, yaw float64) *Placed {
	p := &Placed{Index: index, Min: V2{math.Inf(1), math.Inf(1)}, Max: V2{math.Inf(-1), math.Inf(-1)}}
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	p.pos, p.cs, p.sn = pos, cs, sn
	p.Vertices = make([]V3, len(c.Vertices))
	for i, v := range c.Vertices {
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		w := V3{x*cs - z*sn + pos.X, y + pos.Y, x*sn + z*cs + pos.Z}
		p.Vertices[i] = w
		p.Min = V2{math.Min(p.Min.X, w.X), math.Min(p.Min.Y, w.Z)}
		p.Max = V2{math.Max(p.Max.X, w.X), math.Max(p.Max.Y, w.Z)}
	}
	p.Cells = make([]int32, 0, len(c.Cells)*3)
	for _, cell := range c.Cells {
		p.Cells = append(p.Cells, int32(cell.A), int32(cell.B), int32(cell.C))
	}
	nCells := len(c.Cells)
	p.CellEdges = make([][]int, nCells)
	nv := len(p.Vertices)
	p.nameEvents(c, "")
	p.CellEvents = c.CellEvents
	file := -1
	for li, list := range [][]CEdge{c.Outline, c.Internal} {
		for _, e := range list {
			file++
			if int(e.V0) >= nv || int(e.V1) >= nv {
				continue
			}
			from := int(e.CellFrom)
			if from == NoCell || from >= nCells {
				from = int(e.CellTo)
			}
			if from == NoCell || from >= nCells {
				continue
			}
			a, b := p.Vertices[e.V0], p.Vertices[e.V1]
			ca, cb, cc := p.Vertices[p.Cells[from*3]], p.Vertices[p.Cells[from*3+1]], p.Vertices[p.Cells[from*3+2]]
			p.Edges = append(p.Edges, a.Plan(), b.Plan())
			p.EdgeFlags = append(p.EdgeFlags, int(e.Flags))
			p.EdgeV0 = append(p.EdgeV0, int(e.V0))
			p.EdgeV1 = append(p.EdgeV1, int(e.V1))
			p.EdgeOutline = append(p.EdgeOutline, li == 0)
			p.EdgeInside = append(p.EdgeInside, V2{(ca.X + cb.X + cc.X) / 3, (ca.Z + cb.Z + cc.Z) / 3})
			idx := len(p.EdgeFlags) - 1
			if file < len(c.EdgeEvents) {
				event(&p.EdgeEvents, idx, c.EdgeEvents[file])
			}
			rawFrom, rawTo := -1, -1
			if int(e.CellFrom) != NoCell && int(e.CellFrom) < nCells {
				rawFrom = int(e.CellFrom)
			}
			if int(e.CellTo) != NoCell && int(e.CellTo) < nCells {
				rawTo = int(e.CellTo)
			}
			p.EdgeCellFrom = append(p.EdgeCellFrom, rawFrom)
			p.EdgeCellTo = append(p.EdgeCellTo, rawTo)
			p.slot(rawFrom, idx)
			if rawTo != rawFrom {
				p.slot(rawTo, idx)
			}
		}
	}
	for _, name := range c.Events {
		if name == "event" || name == "EVENT" {
			p.TerrainCollide = true
		}
	}
	p.Normals = pushes(p, c, cs, sn)
	return p
}

// pushes is each vertex's direction off the walls that meet there: the one the
// mesh carries (READ c:0x428970: byte b is the angle b x 2 pi / 256), or, from
// an export without them, away from the inside of its outline edges.
func pushes(p *Placed, c *CollisionMesh, cs, sn float64) []V2 {
	out := make([]V2, len(p.Vertices))
	if len(c.Push) == len(out) {
		for i, v := range c.Push {
			a := float64(v) * (2 * math.Pi / 256)
			x, z := math.Cos(a), -math.Sin(a)
			out[i] = V2{x*cs - z*sn, x*sn + z*cs}
		}
		return out
	}
	for e := range p.EdgeFlags {
		if !p.EdgeOutline[e] {
			break
		}
		a, b := p.Edges[e*2], p.Edges[e*2+1]
		n := V2{b.Y - a.Y, a.X - b.X}.Norm()
		if n.Dot(p.EdgeInside[e].Sub(a)) > 0 {
			n = n.Mul(-1)
		}
		out[p.EdgeV0[e]], out[p.EdgeV1[e]] = out[p.EdgeV0[e]].Add(n), out[p.EdgeV1[e]].Add(n)
	}
	for i := range out {
		out[i] = out[i].Norm()
	}
	return out
}

func (p *Placed) slot(cell, edge int) {
	if cell < 0 || len(p.CellEdges[cell]) >= cellEdgeSlotsKept {
		return
	}
	p.CellEdges[cell] = append(p.CellEdges[cell], edge)
}

func (p *Placed) tri(cell int) (V3, V3, V3) {
	return p.Vertices[p.Cells[cell*3]], p.Vertices[p.Cells[cell*3+1]], p.Vertices[p.Cells[cell*3+2]]
}

func (p *Placed) cellCount() int { return len(p.Cells) / 3 }

// Graph is one region's walkable surface (NavGraph, the field case).
type Graph struct {
	Region          *Region
	Objects         map[int]*Placed
	objectTiles     map[int][]int
	TerrainBlocking []V2
	// The original's walk (round 1282, record.go): the region's own id (-1:
	// not known), its objects by their place in its list, and each ground
	// cell's edges, cellSides[cellSide[c]:cellSide[c+1]].
	self      int32
	list      []*Placed
	cellSide  []int32
	cellSides []int32
}

// Build is NavGraph.build.
func Build(r *Region, placed []*Placed) *Graph { return buildRegion(-1, r, placed) }

func buildRegion(id int, r *Region, placed []*Placed) *Graph {
	g := &Graph{Region: r, self: int32(id), list: make([]*Placed, len(r.Objects)), Objects: map[int]*Placed{}, objectTiles: map[int][]int{}}
	for _, p := range placed {
		g.Objects[p.Index] = p
		if p.Index < len(g.list) {
			g.list[p.Index] = p
		}
		if p.Min.X > p.Max.X {
			continue
		}
		c0 := clampi(int(math.Floor(p.Min.X/TileSize)), 0, TileMapSide-1)
		c1 := clampi(int(math.Floor(p.Max.X/TileSize)), 0, TileMapSide-1)
		r0 := clampi(int(math.Floor(p.Min.Y/TileSize)), 0, TileMapSide-1)
		r1 := clampi(int(math.Floor(p.Max.Y/TileSize)), 0, TileMapSide-1)
		for row := r0; row <= r1; row++ {
			for col := c0; col <= c1; col++ {
				k := row*TileMapSide + col
				g.objectTiles[k] = append(g.objectTiles[k], p.Index)
			}
		}
	}
	for _, list := range [][]Edge{r.InternalEdges, r.GlobalEdges} {
		for _, e := range list {
			if e.Blocking() {
				g.TerrainBlocking = append(g.TerrainBlocking, V2{float64(e.AX), float64(e.AZ)}, V2{float64(e.BX), float64(e.BZ)})
			}
		}
	}
	g.fileSides()
	return g
}

func clampi(v, lo, hi int) int { return max(lo, min(hi, v)) }

// CellIndexAt is NavGraph.cell_index_at: the terrain cell over a point, -1
// outside the region.
func (g *Graph) CellIndexAt(x, z float64) int {
	if g.Region == nil || len(g.Region.Tiles) == 0 {
		return -1
	}
	col, row := int(math.Floor(x/TileSize)), int(math.Floor(z/TileSize))
	if col < 0 || row < 0 || col >= TileMapSide || row >= TileMapSide {
		return -1
	}
	return int(g.Region.Tiles[row*TileMapSide+col].Cell)
}

// ObjectsAt is NavGraph.objects_at: the cell's own object list, then the
// footprint index.
func (g *Graph) ObjectsAt(x, z float64) []int { return g.appendObjectsAt(nil, x, z) }

// appendObjectsAt appends ObjectsAt's objects to out, leaving out what it
// already holds: a handful, so looking through it costs less than a set.
func (g *Graph) appendObjectsAt(out []int, x, z float64) []int {
	if ci := g.CellIndexAt(x, z); ci >= 0 && ci < len(g.Region.Cells) {
		for _, o := range g.Region.Cells[ci].Objects {
			oi := int(o)
			if _, ok := g.Objects[oi]; ok && !slices.Contains(out, oi) {
				out = append(out, oi)
			}
		}
	}
	col, row := int(math.Floor(x/TileSize)), int(math.Floor(z/TileSize))
	if col < 0 || row < 0 || col >= TileMapSide || row >= TileMapSide {
		return out
	}
	for _, oi := range g.objectTiles[row*TileMapSide+col] {
		if !slices.Contains(out, oi) {
			out = append(out, oi)
		}
	}
	return out
}

// Surface is what SurfaceAt found.
type Surface struct {
	Height float64
	Object int // OnTerrain or an object index
}

// SurfaceAt is what a mover named at (x, z) at height refY stands on (READ
// c:0x403dd0, CRTNavMeshTerrain::vslot_003, the point resolve of a placement):
// Resolve's answer without its record.
func (g *Graph) SurfaceAt(x, z, refY float64) Surface {
	r, ok := g.Resolve(int(g.self), x, refY, z)
	if !ok {
		return Surface{g.Region.TerrainHeight(x, z), OnTerrain}
	}
	return Surface{r.Y, int(r.Object)}
}

// LandingHeightAt is NavGraph.landing_height_at (the field): the highest
// walkable surface over the point.
func (g *Graph) LandingHeightAt(x, z float64) float64 {
	best := g.Region.TerrainHeight(x, z)
	for _, oi := range g.ObjectsAt(x, z) {
		p := g.Objects[oi]
		if x < p.Min.X || x > p.Max.X || z < p.Min.Y || z > p.Max.Y {
			continue
		}
		for c := 0; c < p.cellCount(); c++ {
			a, b, cc := p.tri(c)
			if h := triangleHeight(a, b, cc, x, z); !math.IsNaN(h) && h > best {
				best = h
			}
		}
	}
	return best
}

func cellHeightAt(p *Placed, cell int, pt V2) float64 {
	a, b, c := p.tri(cell)
	return planeHeight(a, b, c, pt.X, pt.Y)
}

func cellCentroid(p *Placed, cell int) V2 {
	a, b, c := p.tri(cell)
	return V2{(a.X + b.X + c.X) / 3, (a.Z + b.Z + c.Z) / 3}
}

// SurfaceHeightOf is NavGraph.surface_height_of: the highest point of the
// object's own surface at (x, z), NaN where it has none.
func SurfaceHeightOf(p *Placed, x, z float64) float64 {
	best := math.NaN()
	for c := 0; c < p.cellCount(); c++ {
		a, b, cc := p.tri(c)
		if h := triangleHeight(a, b, cc, x, z); !math.IsNaN(h) && (math.IsNaN(best) || h > best) {
			best = h
		}
	}
	return best
}
