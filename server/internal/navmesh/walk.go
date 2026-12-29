package navmesh

import (
	"math"
)

// Foot is a Footing as a position carries it. The zero value is unknown.
type Foot struct {
	Region uint16
	Object int16 // OnTerrain or the object's place in Region's list
	Cell   uint16
	Known  bool
}

// footSlack is how far a point's height may lie from the footing it names
// (OURS): more, and the footing is another point's.
const footSlack = 0.25

func (r Record) foot() Foot {
	if !r.Known || r.Region < 0 || r.Region > 0xFFFF {
		return Foot{}
	}
	return Foot{uint16(r.Region), int16(r.Object), uint16(r.Cell), true}
}

// stand is the record of a mover at local (x, y, z) of region with footing f:
// the footing itself when the point is on it, else what the point resolve
// finds there. ok is false without a mesh.
func (w *World) stand(f Foot, region int, x, y, z float64) (Record, bool) {
	g := w.Graph(region)
	if g == nil {
		return Record{}, false
	}
	x, z = rounded(x), rounded(z)
	if f.Known && int(f.Region) == region {
		r := Record{Footing{int32(region), int32(f.Object), int32(f.Cell), true}, x, rounded(y), z}
		if f.Object == OnTerrain {
			if c, in := g.groundCell(x, z); in && math.Abs(g.Region.TerrainHeight(x, z)-y) <= footSlack {
				r.Cell = c
				return r, true
			}
		} else if p := g.at(int(f.Object)); p != nil && int(f.Cell) < p.cellCount() {
			a, b, c := p.tri(int(f.Cell))
			if triangleMargin(a, b, c, x, z) >= -0.01 && math.Abs(planeHeight(a, b, c, x, z)-y) <= footSlack {
				return r, true
			}
		}
	}
	if math.IsNaN(y) {
		y = g.LandingHeightAt(x, z)
	}
	r, _ := g.Resolve(region, x, y, z)
	return r, r.Known
}

// Foot is what a mover named at world (x, y, z) stands on and its height there
// (READ c:0x403dd0): the ground, or the object nearest y. ok is false without
// a mesh there. y NaN: the highest surface.
func (w *World) Foot(ox, oy int, x, y, z float64) (f Foot, h float64, ok bool) {
	rid, lx, lz := toLocal(x, z, ox, oy)
	r, ok := w.stand(Foot{}, rid, lx, y, lz)
	return r.foot(), r.Y, ok
}

// spanShort is how far short of a cell's side or an object a longer step ends.
// Not a whole step: the next one would end on the side's own line, where the
// walk turns back without a word (READ c:0x447590), step after step along the
// wall.
const spanShort = 0.5

// span is how long a step a mover at r may take toward (dx, dz) (a unit
// vector) without meeting anything (OURS): up to a unit before the first
// object its ground cell lists, or the cell's own end. A step over bare ground
// ends the same however it is cut, so only near something does the walk go
// WalkStep by WalkStep.
func (g *Graph) span(r *Record, dx, dz, length float64) float64 {
	if r.Object != OnTerrain || length <= WalkStep || r.Cell < 0 || int(r.Cell) >= len(g.Region.Cells) {
		return WalkStep
	}
	c := &g.Region.Cells[r.Cell]
	_, out, in := slab(r.X, r.Z, dx, dz, float64(c.MinX), float64(c.MinZ), float64(c.MaxX), float64(c.MaxZ))
	if !in {
		return WalkStep
	}
	length = min(length, out-spanShort)
	for _, o := range c.Objects {
		p := g.at(int(o))
		if p == nil {
			continue
		}
		if from, to, hit := slab(r.X, r.Z, dx, dz, p.Min.X, p.Min.Y, p.Max.X, p.Max.Y); hit && to >= 0 && from < length+spanShort {
			if length = from - spanShort; length <= WalkStep {
				return WalkStep
			}
		}
	}
	return max(length, WalkStep)
}

// slab is where the line from (x, z) along (dx, dz) enters and leaves a
// rectangle.
func slab(x, z, dx, dz, x0, z0, x1, z1 float64) (from, to float64, hit bool) {
	from, to = math.Inf(-1), math.Inf(1)
	for _, s := range [2][4]float64{{x, dx, x0, x1}, {z, dz, z0, z1}} {
		if s[1] == 0 {
			if s[0] < s[2] || s[0] > s[3] {
				return 0, 0, false
			}
			continue
		}
		a, b := (s[2]-s[0])/s[1], (s[3]-s[0])/s[1]
		from, to = max(from, min(a, b)), min(to, max(a, b))
	}
	return from, to, from <= to
}

// again is the lengths a refused step is tried at after it (OURS: the
// original's next frame has the length its time gives). A step that ends right
// on an object's edge is refused, a little shorter it is not.
var again = [...]float64{0.71, 0.43, 0.19}

// nearWall is how far before a wall a leg is cut into steps (OURS).
const nearWall = 2.0

// arrived reports whether r is at (x, z), but for what 32 bits leave of it.
func arrived(r Record, x, z float64) bool {
	return math.Abs(r.X-x) < 1e-3 && math.Abs(r.Z-z) < 1e-3
}

// Walk is WalkFrom for a player at world (x, y, z) whose footing is not known.
func (w *World) Walk(ox, oy int, x, y, z, tx, tz float64) WalkResult {
	return w.WalkFrom(ox, oy, Foot{}, true, x, y, z, tx, tz)
}

// WalkFrom walks a mover standing on f at world (x, y, z) toward (tx, tz) in
// the frame centred on (ox, oy), with no slide (READ round 653): the end is
// the destination, or where a wall stopped it. careful is a player's or a
// COS's walk, else a monster's (World.ground). Near a wall it goes WalkStep by
// WalkStep, as the client walks frame by frame, carrying the record of each step to the next
// (World.Step). A step the mesh refuses leaves the mover where it is, and its
// next frame's step is of another length (again); refused at each, the walk
// ends there. y NaN: the highest surface.
func (w *World) WalkFrom(ox, oy int, f Foot, careful bool, x, y, z, tx, tz float64) WalkResult {
	return w.WalkGated(nil, ox, oy, f, careful, x, y, z, tx, tz)
}

// WalkGated is WalkFrom with what is shut on the way.
func (w *World) WalkGated(shut Shut, ox, oy int, f Foot, careful bool, x, y, z, tx, tz float64) WalkResult {
	pass := &way{shut: shut}
	rid, lx, lz := toLocal(x, z, ox, oy)
	at, ok := w.stand(f, rid, lx, y, lz)
	if !ok {
		return WalkResult{X: tx, Y: y, Z: tz, On: OnTerrain}
	}
	// The walk in the start region's own frame; at's region lies (ax, az) off.
	gx, gz, ax, az := lx+(tx-x), lz-(tz-z), 0.0, 0.0
	res := WalkResult{X: tx, Z: tz, Checked: true}
	g := w.Graph(rid)
	// Most legs are clear, and one step finds that out. (A long step can end at
	// a wall and not say so, or meet an object behind one: only a sure one that
	// arrives counts.) One that ends at a
	// wall leaves only its last units to be cut into steps.
	if all, _, refused := w.step(careful, at, gx, gz, pass); !refused {
		bx := float64(int(all.Region)&0xFF-int(at.Region)&0xFF) * RegionSpan
		bz := float64(int(all.Region)>>8-int(at.Region)>>8) * RegionSpan
		if !pass.unsure && arrived(all, gx-bx, gz-bz) {
			res.Y, res.On, res.Foot = all.Y, int(all.Object), all.foot()
			return res
		}
		length := math.Hypot(gx-at.X, gz-at.Z)
		if clear := math.Hypot(all.X-at.X, all.Z-at.Z) - nearWall; all.Region == at.Region && clear > nearWall {
			nx, nz := at.X+(gx-at.X)*clear/length, at.Z+(gz-at.Z)*clear/length
			pass.unsure = false
			near, blocked, refused := w.step(careful, at, nx, nz, pass)
			if !pass.unsure && !blocked && !refused && near.Region == at.Region && near.Object == at.Object && arrived(near, nx, nz) {
				at = near
			}
		}
	}
	for guard := int(math.Hypot(tx-x, tz-z)/WalkStep)*2 + 64; ; guard-- {
		dx, dz := gx-ax-at.X, gz-az-at.Z
		d := math.Hypot(dx, dz)
		if d <= 1e-3 {
			break
		}
		if n := g.span(&at, dx/d, dz/d, d); n < d {
			dx, dz = dx*n/d, dz*n/d
		}
		next, blocked, refused := w.step(careful, at, at.X+dx, at.Z+dz, pass)
		for i := 0; refused && i < len(again); i++ {
			if k := again[i] * WalkStep / math.Hypot(dx, dz); k < 1 {
				next, blocked, refused = w.step(careful, at, at.X+dx*k, at.Z+dz*k, pass)
			}
		}
		if next.Region != at.Region {
			ax += float64(int(next.Region)&0xFF-int(at.Region)&0xFF) * RegionSpan
			az += float64(int(next.Region)>>8-int(at.Region)>>8) * RegionSpan
			g = w.Graph(int(next.Region))
		}
		at = next
		if blocked || refused || guard <= 0 {
			res.Blocked = true
			res.X, res.Z = x+(at.X+ax-lx), z-(at.Z+az-lz)
			break
		}
	}
	res.Y, res.On, res.Foot = at.Y, int(at.Object), at.foot()
	return res
}
