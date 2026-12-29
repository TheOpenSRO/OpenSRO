package navmesh

import "math"

// The original's walk, step by step (round 1282, READ from the client's
// navigation library: CRegionManagerBody::vslot_012 c:0x412660,
// CRTNavMeshTerrain::vslot_002 c:0x4047a0, the object's test c:0x404060 with
// its entry c:0x44a790 and its cell walk c:0x44add0; the server links the same
// library). A mover is a record: the cell it stands on, the object that cell
// is of (or the ground), and the point. Each step starts from the record the
// last one left, so what a mover stands on is never worked out again from its
// height while it walks.

// Footing is what a mover stands on: a cell of an object, or of the ground.
// The zero value is unknown: the point resolve (Resolve) finds one.
type Footing struct {
	Region int32
	Object int32 // OnTerrain or the object's place in Region's list
	Cell   int32
	Known  bool
}

// Record is a mover's place in the original's own terms: X and Z are local to
// the footing's region.
type Record struct {
	Footing
	X, Y, Z float64
}

// A step's answer (READ: the bits the original's walk returns).
const (
	stepBlocked = 0x1        // stopped at a wall
	stepLinked  = 0x2        // handed to the object an edge is joined to
	stepEntered = 0x4        // onto an object
	stepMarked  = 0x8        // over an edge with flag 0x20
	stepLeft    = 0x10       // off an object
	stepTouched = 0x80       // over an edge with flag 0x80
	stepNowhere = 0x20000000 // over a region's side beside its object
	stepRefused = 0x10000000 // no step: the mover stays where it was
)

const (
	edgeInternal = 0x04
	edgeLinkedTo = 0x08
	edgeNoExit   = 0x12 // an outline edge that lets nobody off
	edgeMarked   = 0x20
	edgeTouched  = 0x80

	cellNudge   = 0.2  // READ c:0xe1b850: how far a crossing is pulled into its cell
	wallPush    = 0.01 // READ c:0xe1b820
	regionLast  = 1919.99
	restNear2   = 25.0 // READ c:0xe1b8a0: nearer the target than 5, the step's rest waits
	stepRounds  = 7    // READ c:0x412660
	crossRounds = 4096 // OURS: a walk that would not end
)

// Shut is asked about every event zone a walk comes into (in) or goes out of,
// and reports whether it lets nobody through that way: a gate or a door that is
// closed, or a structure that stands there. The names are in lower case.
type Shut func(event string, in bool) bool

// way is one walk's own: what is shut on it, and whether a step taken could end
// elsewhere than shorter ones (step).
type way struct {
	shut   Shut
	unsure bool
}

// stops reports whether the event ev of p ends a step from cell to next (-1:
// outside). READ s:0x9b4cd0: a way to the higher number is one in, to the lower
// one out, and the event has a mark for each.
func (o *way) stops(p *Placed, ev uint8, cell, next int) bool {
	mark := uint8(eventEnter)
	if next < cell {
		mark = eventLeave
	}
	return ev&mark != 0 && cell != next && o.shut != nil &&
		int(ev&eventName) < len(p.Events) && o.shut(p.Events[ev&eventName], cell < next)
}

// eventOf is cell's event byte, 0 without one.
func (p *Placed) eventOf(cell int) uint8 {
	if cell < 0 || cell >= len(p.CellEvents) {
		return 0
	}
	return p.CellEvents[cell]
}

// sameEvent: from one cell of an event to another of it sets nothing off (READ
// c:0x44add0).
func sameEvent(a, b uint8) bool {
	return a == 0 || b != 0 && a&eventName == b&eventName
}

// cornerNear2 is how near a floor's corner, squared, a step's way may cross an
// edge before a shorter one could pass the corner on its other side.
const cornerNear2 = 1.0

// rounded keeps a coordinate as the original does, in 32 bits.
func rounded(v float64) float64 { return float64(float32(v)) }

func nudged(at, centre V2) V2 {
	d := V2{rounded(centre.X - at.X), rounded(centre.Y - at.Y)}
	if l := d.Len(); l > cellNudge {
		d = d.Mul(cellNudge / l)
	}
	return V2{rounded(at.X + d.X), rounded(at.Y + d.Y)}
}

// crosses is the original's segment test (READ c:0x447b30, answer 2): both
// segments' ends count, parallel ones never cross.
func crosses(p, q, a, b V2) (V2, bool) {
	px, py, ex, ey := q.X-p.X, q.Y-p.Y, b.X-a.X, b.Y-a.Y
	den := px*ey - py*ex
	if den == 0 {
		return V2{}, false
	}
	t := ((p.Y-a.Y)*ex - (p.X-a.X)*ey) / den
	s := (px*(p.Y-a.Y) - py*(p.X-a.X)) / den
	if t < 0 || t > 1 || s < 0 || s > 1 {
		return V2{}, false
	}
	return V2{rounded(p.X + t*px), rounded(p.Y + t*py)}, true
}

// off is the point just past an outline edge: pushed along the direction its
// nearer corner carries.
func (p *Placed) off(e int, at V2) V2 {
	v := p.EdgeV0[e]
	if w := p.EdgeV1[e]; p.Vertices[w].Plan().Dist2(at) <= p.Vertices[v].Plan().Dist2(at) {
		v = w
	}
	n := p.Normals[v]
	return V2{rounded(at.X + n.X*wallPush), rounded(at.Y + n.Y*wallPush)}
}

// enter is the test of a mover that is not on p (READ c:0x44a790): the
// nearest outline edge its step crosses, seen from either side, stops it or
// takes it onto the object. Edges marked 0x10 are not seen.
func (p *Placed) enter(from, to V2, pass *way) (r uint32, cell int, at V2) {
	if max(from.X, to.X) < p.Min.X || min(from.X, to.X) > p.Max.X || max(from.Y, to.Y) < p.Min.Y || min(from.Y, to.Y) > p.Max.Y {
		return 0, -1, to
	}
	best, bestD := -1, 0.0
	var hit V2
	for e, flags := range p.EdgeFlags {
		if !p.EdgeOutline[e] {
			break
		}
		if flags&EdgeIgnoredFromOut != 0 {
			continue
		}
		if h, ok := crosses(from, to, p.Edges[e*2], p.Edges[e*2+1]); ok {
			if d := from.Dist2(h); best < 0 || d < bestD {
				best, bestD, hit = e, d, h
			}
		}
	}
	if best < 0 {
		return 0, -1, to
	}
	cell = p.EdgeCellFrom[best]
	if cell < 0 || cell >= p.cellCount() {
		cell = p.EdgeCellTo[best]
	}
	if best < len(p.EdgeEvents) && pass.stops(p, p.EdgeEvents[best], -1, cell) {
		return stepBlocked, -1, from
	}
	flags := p.EdgeFlags[best]
	if flags&edgeTouched != 0 {
		r |= stepTouched
	}
	if flags&edgeMarked != 0 {
		r |= stepMarked
	}
	if flags&EdgeBlocksFromOutside != 0 {
		return r | stepBlocked, -1, p.off(best, hit)
	}
	if cell < len(p.CellEvents) && pass.stops(p, p.CellEvents[cell], -1, cell) {
		return r | stepBlocked, -1, from
	}
	return r | stepEntered, cell, nudged(hit, cellCentroid(p, cell))
}

// settle pulls a point on the cell's edge, or beyond it, a little into the
// cell (READ c:0x44b500's start, the side test c:0x44b350).
func (p *Placed) settle(cell int, at V2) V2 {
	a, b, c := p.tri(cell)
	centre, out := cellCentroid(p, cell), false
	for _, s := range [3][2]V3{{a, b}, {b, c}, {c, a}} {
		d := (at.X-s[0].X)*(s[1].Z-s[0].Z) - (at.Y-s[0].Z)*(s[1].X-s[0].X)
		if d == 0 {
			return nudged(at, centre)
		}
		out = out || d < 0
	}
	if !out {
		return at
	}
	for k, e := range p.CellEdges[cell] {
		if k == cellEdgeSlots {
			break
		}
		if _, ok := crosses(centre, at, p.Edges[e*2], p.Edges[e*2+1]); ok {
			return nudged(at, centre)
		}
	}
	return at
}

// through walks a mover on p from cell to cell (READ c:0x44b500, c:0x44add0).
// cell is -1 when it left the object; edge is the outline edge it met last.
func (p *Placed) through(cell int, from, to V2, pass *way) (r uint32, end int, at V2, edge int) {
	from = p.settle(cell, from)
	came := -1
	for n := 0; n < crossRounds; n++ {
		e := -1
		var hit V2
		for k, s := range p.CellEdges[cell] {
			if k == cellEdgeSlots {
				break
			}
			if s == came {
				continue
			}
			if h, ok := crosses(from, to, p.Edges[s*2], p.Edges[s*2+1]); ok {
				e, hit = s, h
				break
			}
		}
		if e < 0 {
			return r, cell, to, -1
		}
		if hit.Dist2(p.Edges[e*2]) < cornerNear2 || hit.Dist2(p.Edges[e*2+1]) < cornerNear2 {
			pass.unsure = true
		}
		other := p.EdgeCellFrom[e]
		if other == cell {
			other = p.EdgeCellTo[e]
		}
		if other >= p.cellCount() {
			other = -1
		}
		if e < len(p.EdgeEvents) && pass.stops(p, p.EdgeEvents[e], cell, other) {
			return r | stepBlocked, cell, nudged(hit, cellCentroid(p, cell)), e
		}
		mine, next := p.eventOf(cell), p.eventOf(other)
		if !sameEvent(mine, next) && pass.stops(p, mine, cell, -1) {
			return r | stepBlocked, cell, nudged(hit, cellCentroid(p, cell)), e
		}
		flags := p.EdgeFlags[e]
		if flags&edgeTouched != 0 {
			r |= stepTouched
		}
		if flags&edgeMarked != 0 {
			r |= stepMarked
		}
		if flags&edgeInternal != 0 {
			if !sameEvent(next, mine) && pass.stops(p, next, -1, other) {
				return r | stepBlocked, cell, nudged(hit, cellCentroid(p, cell)), e
			}
			cf, ct := p.EdgeCellFrom[e], p.EdgeCellTo[e]
			if flags&EdgeBlocksFromInside != 0 && cf == cell || flags&EdgeBlocksFromOutside != 0 && ct == cell {
				return r | stepBlocked, cell, nudged(hit, cellCentroid(p, cell)), e
			}
			next := cf
			if cf == cell {
				next = ct
			}
			if next < 0 || next >= p.cellCount() {
				return r | stepBlocked, cell, nudged(hit, cellCentroid(p, cell)), e
			}
			from, cell, came = nudged(hit, cellCentroid(p, next)), next, e
			continue
		}
		if flags&edgeLinkedTo != 0 {
			r |= stepLinked
		}
		if flags&edgeNoExit != 0 {
			return r | stepBlocked, cell, nudged(hit, cellCentroid(p, cell)), e
		}
		return r | stepLeft, -1, p.off(e, hit), e
	}
	return r | stepRefused, cell, from, -1
}

// under is the cell of p a point stands on at height y: the nearest (READ
// c:0x44a540), -1 where p has none there.
func (p *Placed) under(at V2, y float64) (cell int, h float64) {
	cell = -1
	list, n := p.near(at.X, at.Y)
	for i := 0; i < n; i++ {
		c := i
		if list != nil {
			c = int(list[i])
		}
		a, b, d := p.tri(c)
		if triangleMargin(a, b, d, at.X, at.Y) < 0 {
			continue
		}
		f := planeHeight(a, b, d, at.X, at.Y)
		if cell < 0 || math.Abs(f-y) < math.Abs(h-y) {
			cell, h = c, f
		}
	}
	return cell, h
}

// own is a record's point in p's own space.
func (p *Placed) own(r Record) V3 {
	x, z := r.X-p.pos.X, r.Z-p.pos.Z
	return V3{x*p.cs + z*p.sn, r.Y - p.pos.Y, z*p.cs - x*p.sn}
}

// inside is a point of the region in p's own space, outside the way back.
func (p *Placed) inside(at V2) V2 {
	x, z := at.X-p.pos.X, at.Y-p.pos.Z
	return V2{rounded(x*p.cs + z*p.sn), rounded(z*p.cs - x*p.sn)}
}

func (p *Placed) outside(at V2) V2 {
	return V2{rounded(at.X*p.cs - at.Y*p.sn + p.pos.X), rounded(at.X*p.sn + at.Y*p.cs + p.pos.Z)}
}

func (p *Placed) heightOn(cell int, at V2) float64 { return rounded(cellHeightAt(p, cell, at)) }

// groundCell is the ground's cell at a point; ok is false outside the region.
func (g *Graph) groundCell(x, z float64) (int32, bool) {
	if !(x >= 0 && x < RegionSpan && z >= 0 && z < RegionSpan) {
		return -1, false
	}
	return g.Region.Tiles[int(z/TileSize)*TileMapSide+int(x/TileSize)].Cell, true
}

// tileShut is the ground's own "nobody stands here" mark (READ c:0x403940).
func (g *Graph) tileShut(x, z float64) bool {
	if !(x >= 0 && x < RegionSpan && z >= 0 && z < RegionSpan) {
		return true
	}
	return g.Region.Tiles[int(z/TileSize)*TileMapSide+int(x/TileSize)].Flags&1 != 0
}

// Resolve is the footing of a point named at height y (READ c:0x403dd0): the
// ground, or the object cell under it whose height is strictly nearer y.
// ok is false where nobody can stand.
func (g *Graph) Resolve(region int, x, y, z float64) (Record, bool) {
	r := Record{Footing: Footing{Region: int32(region), Object: OnTerrain}, X: x, Y: y, Z: z}
	c, ok := g.groundCell(x, z)
	if !ok {
		return r, false
	}
	r.Cell, r.Known = c, true
	best := g.Region.TerrainHeight(x, z)
	if int(c) < len(g.Region.Cells) {
		for _, o := range g.Region.Cells[c].Objects {
			p := g.at(int(o))
			if p == nil {
				continue
			}
			if k, h := p.under(V2{x, z}, y); k >= 0 && math.Abs(h-y) < math.Abs(best-y) {
				best, r.Object, r.Cell = h, int32(o), int32(k)
			}
		}
	}
	r.Y = rounded(rounded(best-y) + y)
	return r, r.Object != OnTerrain || !g.tileShut(x, z)
}

// Record is Resolve in region (its packed id).
func (w *World) Record(region int, x, y, z float64) (Record, bool) {
	g := w.Graph(region)
	if g == nil {
		return Record{}, false
	}
	return g.Resolve(region, x, y, z)
}

func (g *Graph) at(object int) *Placed {
	if object < 0 || object >= len(g.list) {
		return nil
	}
	return g.list[object]
}

// test takes a step from f to t against one object (READ c:0x404060). own:
// the mover stands on it. The zero answer leaves the step to the others.
func (w *World) test(g *Graph, object int, own bool, f Record, t Record, pass *way) (uint32, Record) {
	p := g.at(object)
	if p == nil {
		return 0, t
	}
	from, to := V2{f.X, f.Z}, V2{t.X, t.Z}
	var r uint32
	cell, edge := -1, -1
	var at V2
	if own {
		r, cell, at, edge = p.through(int(f.Cell), from, to, pass)
		if r&stepRefused != 0 {
			return stepRefused, f
		}
	} else if r, cell, at = p.enter(from, to, pass); r == 0 {
		return 0, t
	}
	out := t
	out.X, out.Z, out.Object, out.Cell = at.X, at.Y, OnTerrain, -1
	if cell >= 0 {
		out.Object, out.Cell, out.Y = int32(object), int32(cell), p.heightOn(cell, at)
	}
	// Stopped outside, it still stands on f's ground cell.
	beside := cell < 0 && r&stepBlocked != 0
	if beside {
		out.Y = f.Y
	}
	if r&stepLinked != 0 {
		link := -1
		var other int
		for _, l := range g.Region.Objects[object].Links {
			if int(uint16(l.Edge)) == edge {
				link, other = int(uint16(l.OtherEdge)), int(uint16(l.OtherObject))
				break
			}
		}
		q := (*Placed)(nil)
		if link >= 0 && other != NoCell {
			q = g.at(other)
		}
		if q == nil || link >= len(q.EdgeFlags) {
			return stepRefused, f
		}
		c := q.EdgeCellFrom[link]
		if c < 0 || c >= q.cellCount() {
			c = q.EdgeCellTo[link]
		}
		at = q.settle(c, at)
		out.X, out.Z, out.Y = at.X, at.Y, q.heightOn(c, at)
		out.Object, out.Cell, object, p = int32(other), int32(c), other, q
	}
	if region, ok := wrap(&out); ok {
		next := w.Graph(region)
		if next == nil {
			return stepRefused, f
		}
		if out.Object != OnTerrain || beside {
			// The object is looked for again in the next region's list.
			me := g.Region.Objects[object]
			found := -1
			for i, o := range next.Region.Objects {
				if o.UID == me.UID && o.RegionID == me.RegionID {
					found = i
					break
				}
			}
			q := next.at(found)
			if q == nil {
				return stepRefused, f
			}
			c, h := q.under(V2{out.X, out.Z}, out.Y)
			if c < 0 {
				return stepNowhere, f
			}
			if math.Abs(h-out.Y) > 1 {
				return stepRefused, f
			}
			out.Object, out.Cell, out.Y = int32(found), int32(c), rounded(h)
		}
		g = next
	}
	if out.Object != OnTerrain {
		return r, out
	}
	if g.tileShut(out.X, out.Z) {
		return stepRefused, f
	}
	out.Cell, _ = g.groundCell(out.X, out.Z)
	out.Y = rounded(g.Region.TerrainHeight(out.X, out.Z))
	return r, out
}

// wrap carries a record that left its region's square into the next region.
func wrap(r *Record) (int, bool) {
	row, col := int(r.Region)>>8, int(r.Region)&0xFF
	moved := false
	if r.X < 0 {
		col, r.X, moved = col-1, rounded(r.X+RegionSpan), true
	} else if r.X >= RegionSpan {
		col, r.X, moved = col+1, rounded(r.X-RegionSpan), true
	}
	if r.Z < 0 {
		row, r.Z, moved = row-1, rounded(r.Z+RegionSpan), true
	} else if r.Z >= RegionSpan {
		row, r.Z, moved = row+1, rounded(r.Z-RegionSpan), true
	}
	if moved {
		r.Region = int32((row&0xFF)<<8 | col&0xFF)
	}
	return int(r.Region), moved
}

// touches is the original's second look (READ c:0x4045f0): does from-to meet
// any object of from's ground cell? skip is the object the mover stands on.
func (w *World) touches(g *Graph, cell int32, from, to Record, skip int, pass *way) bool {
	if cell < 0 || int(cell) >= len(g.Region.Cells) {
		return false
	}
	for _, o := range g.Region.Cells[cell].Objects {
		if int(o) == skip {
			continue
		}
		if r, _ := w.test(g, int(o), false, from, to, pass); r != 0 {
			return true
		}
	}
	return false
}

// ground takes a step over the ground, or the rest of one that starts on an
// object (READ c:0x4047a0). careful is the original's flag for a player and
// their animals: a step that touches a second object is refused. left is the
// start as the original leaves it: moved from cell to cell, or -- a test that
// met an object writes it in that object's own space and does not write it
// back.
func (w *World) ground(careful bool, f, t Record, skip int, pass *way) (answer uint32, end Record, left V3) {
	left = V3{f.X, f.Y, f.Z}
	g := w.Graph(int(f.Region))
	if g == nil {
		return stepRefused, f, left
	}
	if f.Object != OnTerrain {
		p := g.at(int(f.Object))
		if p == nil {
			return stepRefused, f, left
		}
		if p.TerrainCollide {
			b := f
			b.Object = OnTerrain
			c, ok := g.groundCell(b.X, b.Z)
			if !ok {
				return stepRefused, f, left
			}
			b.Cell = c
			if r, _, _ := w.ground(careful, b, t, int(f.Object), pass); r&(stepRefused|stepBlocked) != 0 {
				return stepRefused, f, left
			}
		}
		r, at := w.test(g, int(f.Object), true, f, t, pass)
		return r, at, p.own(f)
	}
	for n := 0; n < crossRounds; n++ {
		if f.Cell < 0 || int(f.Cell) >= len(g.Region.Cells) {
			return stepRefused, f, left
		}
		cell := &g.Region.Cells[f.Cell]
		var r uint32
		near := 0.0
		var met Record
		on, mets := OnTerrain, 0
		for _, o := range cell.Objects {
			if int(o) == skip {
				continue
			}
			k, at := w.test(g, int(o), false, f, t, pass)
			if k == 0 || k == stepNowhere {
				continue
			}
			mets++
			// (A point in the next region is measured as if it were in this one.)
			dx, dy, dz := f.X-at.X, f.Y-at.Y, f.Z-at.Z
			if d := dx*dx + dy*dy + dz*dz; r == 0 || d < near {
				r, near, met, on = k, d, at, int(o)
			}
		}
		if r != 0 {
			// The first of several, or one behind a side of this cell: short steps
			// may meet something else before it.
			if mets > 1 || !(met.Region == f.Region && met.X >= float64(cell.MinX) && met.X < float64(cell.MaxX) && met.Z >= float64(cell.MinZ) && met.Z < float64(cell.MaxZ)) {
				pass.unsure = true
			}
			if r&stepRefused != 0 || r&stepBlocked == 0 || !careful {
				return r, met, g.at(on).own(f)
			}
			if w.touches(g, f.Cell, f, met, -1, pass) {
				return stepRefused, f, left
			}
			t = met
		}
		t.Object = OnTerrain
		if t.X >= float64(cell.MinX) && t.X < float64(cell.MaxX) && t.Z >= float64(cell.MinZ) && t.Z < float64(cell.MaxZ) {
			t.Cell, t.Known, t.Y = f.Cell, true, rounded(g.Region.TerrainHeight(t.X, t.Z))
			return r, t, left
		}
		centre := V2{float64(cell.MinX+cell.MaxX) * 0.5, float64(cell.MinZ+cell.MaxZ) * 0.5}
		e, hit, inside := g.exit(int(f.Cell), V2{f.X, f.Z}, V2{t.X, t.Z})
		if e == nil {
			t.Cell, t.Known = f.Cell, true
			if !inside {
				at := nudged(V2{f.X, f.Z}, centre)
				t.X, t.Z = at.X, at.Y
			}
			t.Y = rounded(g.Region.TerrainHeight(t.X, t.Z))
			return r, t, left
		}
		if e.Blocking() {
			at := nudged(hit, centre)
			t.X, t.Z, t.Cell, t.Known = at.X, at.Y, f.Cell, true
			if w.touches(g, f.Cell, f, t, -1, pass) {
				t.X, t.Y, t.Z = f.X, f.Y, f.Z
				return stepBlocked, t, left
			}
			t.Y = rounded(g.Region.TerrainHeight(t.X, t.Z))
			return stepBlocked, t, left
		}
		next, region := int32(uint16(e.CellTo)), e.RegionTo
		if next == f.Cell && (region < 0 || region == f.Region) {
			next, region = int32(uint16(e.CellFrom)), e.RegionFrom
		}
		if region < 0 || region == f.Region {
			if int(next) >= len(g.Region.Cells) {
				return stepRefused, f, left
			}
			c := &g.Region.Cells[next]
			at := nudged(hit, V2{float64(c.MinX+c.MaxX) * 0.5, float64(c.MinZ+c.MaxZ) * 0.5})
			b := f
			b.X, b.Z = at.X, at.Y
			if careful && w.touches(g, f.Cell, f, b, skip, pass) {
				return stepRefused, f, left
			}
			b.Cell = next
			f = b
			left = V3{f.X, f.Y, f.Z}
			continue
		}
		// Over a region's side: the point is carried across, and the rest is
		// the next region's walk.
		h := w.Graph(int(region))
		if h == nil || int(next) >= len(h.Region.Cells) {
			return stepRefused, f, left
		}
		dx := float64(int(f.Region)&0xFF-int(region)&0xFF) * RegionSpan
		dz := float64(int(f.Region)>>8-int(region)>>8) * RegionSpan
		over := V2{hit.X, hit.Y}
		if dx != 0 {
			if over.X >= regionLast {
				over.X = 0
			} else if over.X <= wallPush {
				over.X = regionLast
			}
		}
		if dz != 0 {
			if over.Y >= regionLast {
				over.Y = 0
			} else if over.Y <= wallPush {
				over.Y = regionLast
			}
		}
		c := &h.Region.Cells[next]
		at := nudged(over, V2{float64(c.MinX+c.MaxX) * 0.5, float64(c.MinZ+c.MaxZ) * 0.5})
		b := Record{Footing{region, OnTerrain, next, true}, at.X, t.Y, at.Y}
		if careful {
			a := b
			a.X, a.Y, a.Z = rounded(hit.X+dx), f.Y, rounded(hit.Y+dz)
			if w.touches(h, next, a, b, -1, pass) {
				return stepRefused, f, left
			}
		}
		t.Region, t.X, t.Z = region, rounded(t.X+dx), rounded(t.Z+dz)
		answer, end, _ = w.ground(careful, b, t, skip, pass)
		return answer, end, V3{hit.X, f.Y, hit.Y}
	}
	return stepRefused, f, left
}

// exit is the side of a ground cell a step leaves by (READ
// CRTNavCellQuad::vslot_009 c:0x447590): the first whose line the two ends lie
// on different sides of, a point on the line counting with the lower X or the
// higher Z. inside: it leaves by none.
func (g *Graph) exit(cell int, from, to V2) (e *Edge, hit V2, inside bool) {
	c := &g.Region.Cells[cell]
	for _, k := range g.cellSides[g.cellSide[cell]:g.cellSide[cell+1]] {
		s := g.side(k)
		a, b := V2{float64(s.AX), float64(s.AZ)}, V2{float64(s.BX), float64(s.BZ)}
		n := V2{b.Y - a.Y, a.X - b.X}
		if (from.Sub(a).Dot(n) > 0) == (to.Sub(a).Dot(n) > 0) {
			continue
		}
		if h, ok := crosses(from, to, a, b); ok {
			return s, h, false
		}
	}
	in := func(p V2) bool {
		return p.X >= float64(c.MinX) && p.X < float64(c.MaxX) && p.Y >= float64(c.MinZ) && p.Y < float64(c.MaxZ)
	}
	return nil, V2{}, in(from) && in(to)
}

// side is edge k of the region: the global ones first, then the internal.
func (g *Graph) side(k int32) *Edge {
	if n := int32(len(g.Region.GlobalEdges)); k >= n {
		return &g.Region.InternalEdges[k-n]
	}
	return &g.Region.GlobalEdges[k]
}

// fileSides lists each ground cell's edges in the original's order: the side
// of the highest Z, the highest X, the lowest Z, the lowest X.
func (g *Graph) fileSides() {
	n := len(g.Region.Cells)
	lists := make([][4][]int32, n)
	total := len(g.Region.GlobalEdges) + len(g.Region.InternalEdges)
	for k := range int32(total) {
		e := g.side(k)
		add := func(cell int16, region int32) {
			if int(uint16(cell)) >= n || region >= 0 && region != g.self {
				return
			}
			c := &g.Region.Cells[uint16(cell)]
			at := -1
			switch {
			case e.AZ == e.BZ && e.AZ == c.MaxZ:
				at = 0
			case e.AX == e.BX && e.AX == c.MaxX:
				at = 1
			case e.AZ == e.BZ && e.AZ == c.MinZ:
				at = 2
			case e.AX == e.BX && e.AX == c.MinX:
				at = 3
			}
			// (An edge on none of its cell's sides: no real file has one.)
			l := &lists[uint16(cell)][max(at, 0)]
			*l = append(*l, k)
		}
		add(e.CellFrom, e.RegionFrom)
		if e.CellTo != e.CellFrom || e.RegionTo != e.RegionFrom {
			add(e.CellTo, e.RegionTo)
		}
	}
	g.cellSide, g.cellSides = make([]int32, n+1), make([]int32, 0, 2*total)
	for c := range lists {
		for _, l := range lists[c] {
			g.cellSides = append(g.cellSides, l...)
		}
		g.cellSide[c+1] = int32(len(g.cellSides))
	}
}

// Step is one step of a mover from its record toward (x, z), local to the
// record's region (READ c:0x412660). The answer is where it stands then:
// blocked at a wall, or -- refused -- where it was.
func (w *World) Step(careful bool, from Record, x, z float64) (to Record, blocked, refused bool) {
	return w.step(careful, from, x, z, &way{})
}

// step is Step on a walk whose unsure is set when shorter steps over the same way could end
// elsewhere: an object is asked for before the ground's own walls, and a corner
// is passed on the one side or the other.
func (w *World) step(careful bool, from Record, x, z float64, pass *way) (to Record, blocked, refused bool) {
	x, z = rounded(x), rounded(z)
	if x == from.X && z == from.Z {
		return from, false, false
	}
	at := from
	for n := 0; n < stepRounds; n++ {
		t := at
		t.X, t.Z, t.Y = x, z, from.Y
		r, out, left := w.ground(careful, at, t, -1, pass)
		dx, dy, dz := x-left.X, t.Y-left.Y, z-left.Z
		if r&(stepRefused|stepBlocked) != 0 || r&(stepEntered|stepLeft) == 0 || dx*dx+dy*dy+dz*dz < restNear2 {
			if r&stepRefused != 0 || r&stepNowhere != 0 || out.Cell < 0 ||
				!(out.X >= 0 && out.X < RegionSpan && out.Z >= 0 && out.Z < RegionSpan) {
				return from, false, true
			}
			return out, r&stepBlocked != 0, false
		}
		if out.Region != at.Region {
			x += float64(int(at.Region)&0xFF-int(out.Region)&0xFF) * RegionSpan
			z += float64(int(at.Region)>>8-int(out.Region)>>8) * RegionSpan
		}
		at = out
	}
	return from, false, true
}
