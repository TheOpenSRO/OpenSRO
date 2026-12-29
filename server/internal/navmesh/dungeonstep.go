package navmesh

import "math"

// The original's walk in a dungeon (round 1282, READ CRTNavMeshDungeon::
// vslot_002 c:0x43f390): the field's cell walk (Placed.through) on the room
// the mover stands in, the round places its columns keep free, and the linked
// edge that hands it to the room beyond.

// RoomCircle is a place in a room nobody walks into: an object of the .dof
// with flag 2 (READ c:0x43d220), its point and its radius squared.
type RoomCircle struct{ X, Y, Z, R2 float32 }

// kept is the test of a step against a room's circles (READ c:0x43e100), from
// and to in the room's own space: 0, stepBlocked with the point it is moved
// back to, or stepRefused. The original looks along the whole line of the
// step, so a step exactly along z meets none.
func kept(circles []V3, from, to V2) (uint32, V2) {
	step := to.Sub(from)
	long2 := rounded(step.X*step.X + step.Y*step.Y)
	for _, c := range circles {
		at, r2 := V2{c.X, c.Y}, c.Z
		away := rounded(from.Dist2(at))
		if r2+long2 < max(away, rounded(to.Dist2(at))) || step.X == 0 {
			continue
		}
		m := rounded(step.Y / step.X)
		k := rounded(from.Y - from.X*m)
		a := rounded(m*m + 1)
		b := rounded(2 * (m*rounded(k-at.Y) - at.X))
		in := rounded(b*b - 4*a*rounded(at.X*at.X+rounded(k-at.Y)*rounded(k-at.Y)-r2))
		if in < 0 {
			continue
		}
		if r2 > away {
			if from.Sub(at).Dot(step) < 0 {
				return stepRefused, from
			}
			continue
		}
		root := rounded(math.Sqrt(in))
		x1, x2 := rounded((root-b)/(2*a)), rounded((-b-root)/(2*a))
		p1, p2 := V2{x1, rounded(m*x1 + k)}, V2{x2, rounded(m*x2 + k)}
		d1, d2 := rounded(from.Dist2(p1)), rounded(from.Dist2(p2))
		switch {
		case d1 >= long2 && d2 >= long2:
		case d1 < d2:
			return stepBlocked, p1
		default:
			return stepBlocked, p2
		}
	}
	return 0, to
}

// cross takes a step from f toward t in f's room.
func (d *DungeonGraph) cross(f, t Record, pass *way) (uint32, Record) {
	p := d.g.at(int(f.Object))
	if p == nil || f.Cell < 0 || int(f.Cell) >= p.cellCount() {
		return stepRefused, f
	}
	from := V2{f.X, f.Z}
	r, cell, at, edge := p.through(int(f.Cell), from, V2{t.X, t.Z}, pass)
	if r&stepRefused != 0 {
		return stepRefused, f
	}
	if c := d.circles[f.Object]; len(c) > 0 {
		k, to := kept(c, p.inside(from), p.inside(at))
		if k&stepRefused != 0 {
			return stepRefused, f
		}
		if k != 0 {
			r, cell, at, edge = p.through(int(f.Cell), from, p.outside(to), pass)
			r |= stepBlocked
		}
	}
	out := f
	if r&stepLinked != 0 {
		link, ok := d.links[edgeRef{int(f.Object), edge}]
		if !ok {
			return stepRefused, f
		}
		p = d.g.at(link.room)
		if cell = p.EdgeCellFrom[link.edge]; cell < 0 {
			cell = p.EdgeCellTo[link.edge]
		}
		if cell < 0 {
			return stepRefused, f
		}
		at, out.Object = p.settle(cell, at), int32(link.room)
	} else if r&stepMarked != 0 || cell < 0 {
		// Out to the field, or off the rooms: no dungeon has such an edge.
		return stepRefused, f
	}
	out.X, out.Z, out.Cell, out.Y = at.X, at.Y, int32(cell), p.heightOn(cell, at)
	return r, out
}

// Step is World.Step in a dungeon (READ c:0x412660).
func (d *DungeonGraph) Step(from Record, x, z float64) (to Record, blocked, refused bool) {
	return d.step(from, x, z, &way{})
}

func (d *DungeonGraph) step(from Record, x, z float64, pass *way) (to Record, blocked, refused bool) {
	x, z = rounded(x), rounded(z)
	if x == from.X && z == from.Z {
		return from, false, false
	}
	at := from
	for n := 0; n < stepRounds; n++ {
		t := at
		t.X, t.Z = x, z
		r, out := d.cross(at, t, pass)
		if r&stepRefused != 0 {
			return from, false, true
		}
		dx, dy, dz := x-at.X, from.Y-at.Y, z-at.Z
		if r&stepBlocked != 0 || r&(stepEntered|stepLeft) == 0 || dx*dx+dy*dy+dz*dz < restNear2 {
			return out, r&stepBlocked != 0, false
		}
		at = out
	}
	return from, false, true
}

// Resolve is the footing of a point named at height y (READ c:0x412530): the
// floor there, or a few units to a side of it.
func (d *DungeonGraph) Resolve(x, y, z float64) (r Record, ok bool) {
	for _, by := range [...]V2{{0, 0}, {1, 1}, {-1, 1}, {-1, -1}, {-3, -1}} {
		if r, ok = d.floor(rounded(x+by.X), rounded(y), rounded(z+by.Y)); ok {
			return r, true
		}
	}
	return r, false
}

// floor is the room cell under a point whose height is nearest (READ
// c:0x43f130), of the rooms the dungeon's grid lists there.
func (d *DungeonGraph) floor(x, y, z float64) (Record, bool) {
	r := Record{Footing: Footing{Region: d.region, Object: OnTerrain, Cell: -1}, X: x, Y: y, Z: z}
	best := 0.0
	rooms := d.order
	if d.grid != nil {
		rooms = nil
		for _, i := range d.grid.at(x, y, z) {
			rooms = append(rooms, int(i))
		}
	}
	for _, i := range rooms {
		p := d.g.at(i)
		if p == nil || x < p.Min.X || x > p.Max.X || z < p.Min.Y || z > p.Max.Y {
			continue
		}
		if c, h := p.under(V2{x, z}, y); c >= 0 && (!r.Known || math.Abs(h-y) < math.Abs(best-y)) {
			best, r.Object, r.Cell, r.Known = h, int32(i), int32(c), true
		}
	}
	if r.Known {
		r.Y = rounded(best)
	}
	return r, r.Known
}

// Height is the floor nearest height y under (x, z), NaN without one.
func (d *DungeonGraph) Height(x, z, y float64) float64 {
	if r, ok := d.Resolve(x, y, z); ok {
		return r.Y
	}
	return math.NaN()
}

// stand is World.stand in a dungeon.
func (d *DungeonGraph) stand(f Foot, x, y, z float64) (Record, bool) {
	if p := d.g.at(int(f.Object)); f.Known && int32(f.Region) == d.region && p != nil && int(f.Cell) < p.cellCount() {
		a, b, c := p.tri(int(f.Cell))
		x, z := rounded(x), rounded(z)
		if triangleMargin(a, b, c, x, z) >= -0.01 && math.Abs(planeHeight(a, b, c, x, z)-y) <= footSlack {
			return Record{Footing{d.region, int32(f.Object), int32(f.Cell), true}, x, rounded(y), z}, true
		}
	}
	return d.Resolve(x, y, z)
}

// Walk is World.WalkFrom in a dungeon, dungeon space. Checked is false, and
// the point is where it started, over none of its floors.
func (d *DungeonGraph) Walk(f Foot, x, y, z, tx, tz float64) WalkResult {
	return d.WalkGated(nil, f, x, y, z, tx, tz)
}

// WalkGated is Walk with what is shut on the way.
func (d *DungeonGraph) WalkGated(shut Shut, f Foot, x, y, z, tx, tz float64) WalkResult {
	pass := &way{shut: shut}
	at, ok := d.stand(f, x, y, z)
	if !ok {
		return WalkResult{X: x, Y: y, Z: z, Blocked: true}
	}
	res := WalkResult{X: tx, Z: tz, Checked: true}
	for guard := int(math.Hypot(tx-x, tz-z)/WalkStep)*2 + 64; ; guard-- {
		dx, dz := tx-at.X, tz-at.Z
		n := math.Hypot(dx, dz)
		if n <= 1e-3 {
			break
		}
		if n > WalkStep {
			dx, dz = dx*WalkStep/n, dz*WalkStep/n
		}
		next, blocked, refused := d.step(at, at.X+dx, at.Z+dz, pass)
		for i := 0; refused && i < len(again); i++ {
			next, blocked, refused = d.step(at, at.X+dx*again[i], at.Z+dz*again[i], pass)
		}
		at = next
		if blocked || refused || guard <= 0 {
			res.X, res.Z, res.Blocked = at.X, at.Z, true
			break
		}
	}
	res.Y, res.On, res.Foot = at.Y, int(at.Object), at.foot()
	return res
}
