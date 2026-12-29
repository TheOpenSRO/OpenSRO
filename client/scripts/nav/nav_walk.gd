extends RefCounted
class_name NavWalk

## The original's walk, step by step (round 1282, READ from its navigation
## library: CRegionManagerBody::vslot_012 c:0x412660, CRTNavMeshTerrain::
## vslot_002 c:0x4047a0, the object's test c:0x404060 with its entry
## c:0x44a790 and its cell walk c:0x44add0, CRTNavMeshDungeon::vslot_002
## c:0x43f390). The server's internal/navmesh/record.go and dungeonstep.go are
## the same walk; a change goes into both.
##
## A mover is a record (Rec): the cell it stands on, the object that cell is of
## (or the ground), and the point. Each step starts from the record the last
## one left, so what a mover stands on is never worked out again from its
## height while it walks.
##
## `world` gives the graph of a region id, or null: OURS, a region that is not
## loaded yet ends the step as a refusal, and `unloaded` says so.

## A mover's place: x and z are local to its region (dungeon space in one).
class Rec:
	var region := -1
	var object := NavGraph.ON_TERRAIN
	var cell := -1
	var known := false
	var x := 0.0
	var y := 0.0
	var z := 0.0

	func copy() -> Rec:
		var r := Rec.new()
		r.region = region
		r.object = object
		r.cell = cell
		r.known = known
		r.x = x
		r.y = y
		r.z = z
		return r

## A step's answer (READ: the bits the original's walk returns).
const BLOCKED := 0x1
const LINKED := 0x2
const ENTERED := 0x4
const MARKED := 0x8
const LEFT := 0x10
const TOUCHED := 0x80
const NOWHERE := 0x20000000
const REFUSED := 0x10000000

const EDGE_NO_EXIT := 0x12
const EDGE_MARKED := 0x20
const EDGE_TOUCHED := 0x80

const SPAN := 1920.0
const TILE := 20.0
const CELL_NUDGE := 0.2 # READ c:0xe1b850
const WALL_PUSH := 0.01 # READ c:0xe1b820
const REGION_LAST := 1919.99
const REST_NEAR2 := 25.0 # READ c:0xe1b8a0
const STEP_ROUNDS := 7 # READ c:0x412660
const CROSS_ROUNDS := 512 # OURS: a walk that would not end

## How long a leg's steps are, and the lengths a refused one is tried at after
## it (OURS, the server's: the next frame's step has the length its time
## gives).
const LEG_STEP := 1.0
## How far short of a cell's side or an object a longer step ends. Not a whole
## step: the next one would end on the side's own line, where the walk turns back
## without a word (READ c:0x447590), step after step along the wall.
const SPAN_SHORT := 0.5
## How near a floor's corner, squared, a step's way may cross an edge before a
## shorter one could pass the corner on its other side.
const CORNER_NEAR2 := 1.0
const AGAIN: Array[float] = [0.71, 0.43, 0.19]

## The loaded regions' graphs, by region id (World3D sets it).
static var loaded := Callable()
## Whether an event zone lets nobody through, by its name in lower case and
## whether the way goes in: a gate or a door that is closed, or a structure that
## stands there (World3D._zone_shut).
static var gates := Callable()

## What sets an event off, in its byte (READ c:0x44a720): a way from a lower cell
## number to a higher, the outside counting as -1; the name's index below it.
const EVENT_ENTER := 0x40
const EVENT_LEAVE := 0x80
const EVENT_NAME := 0x3f

var world: Callable
var home: NavGraph
## The last step's answer.
var blocked := false
var refused := false
var unloaded := false
## The object entered and left by it, or -1.
var entered := -1
var exited := -1
## Shorter steps over the same way could end elsewhere: the step met more than
## one object, or one behind a side of the ground cell it stood on (an object is
## asked for before the ground's own walls), or passed a floor's corner closely.
var unsure := false

func _init(world_ := Callable(), home_: NavGraph = null) -> void:
	world = world_
	home = home_

func graph_of(region: int) -> NavGraph:
	if home != null and region == home.region_id:
		return home
	return world.call(region) if world.is_valid() else null

func _graph(region: int) -> NavGraph:
	var g := graph_of(region)
	if g == null:
		unloaded = true
	return g

## How far region `to` lies from region `from`, x and z.
static func between(from: int, to: int) -> Vector2:
	return Vector2((to & 0xFF) - (from & 0xFF), (to >> 8) - (from >> 8)) * SPAN

## How far a point's height may lie from the footing it names (OURS, the
## server's): more, and the footing is another point's.
const FOOT_SLACK := 0.25

## The record of a mover at `at` on g: `rec`, its last step's, while that is its
## place; else the cell of `on` under it, when its height is there; else what
## the point resolve finds.
static func stand(g: NavGraph, rec: Rec, on: int, at: Vector3) -> Rec:
	if rec != null and rec.known and rec.region == g.region_id and rec.object == on \
			and absf(rec.x - at.x) < 0.01 and absf(rec.z - at.z) < 0.01 and absf(rec.y - at.y) < FOOT_SLACK:
		return rec
	var r := Rec.new()
	r.region = g.region_id
	r.x = r32(at.x)
	r.y = r32(at.y)
	r.z = r32(at.z)
	r.known = true
	if on == NavGraph.ON_TERRAIN:
		if not g.dungeon:
			var h := NvmCollision.terrain_height(g.region, at.x, at.z)
			r.cell = g.cell_index_at(at.x, at.z)
			if r.cell >= 0 and absf(h - at.y) <= FOOT_SLACK:
				return r
	elif g.objects.has(on):
		var p: NavGraph.PlacedObject = g.objects[on]
		r.cell = under(p, Vector2(at.x, at.z), at.y)
		if r.cell >= 0 and absf(height_on(p, r.cell, Vector2(at.x, at.z)) - at.y) <= FOOT_SLACK:
			r.object = on
			return r
	return resolve(g, at.x, at.y, at.z)

## A coordinate as the original keeps it, in 32 bits.
static func r32(v: float) -> float:
	return Vector2(v, 0.0).x

static func nudged(at: Vector2, centre: Vector2) -> Vector2:
	var d := centre - at
	var l := sqrt(d.x * d.x + d.y * d.y)
	if l > CELL_NUDGE:
		return Vector2(at.x + d.x * (CELL_NUDGE / l), at.y + d.y * (CELL_NUDGE / l))
	return at + d

## The original's segment test (READ c:0x447b30, answer 2): both segments' ends
## count, parallel ones never cross. INF for none.
static func crosses(p: Vector2, q: Vector2, a: Vector2, b: Vector2) -> Vector2:
	var px := q.x - p.x
	var py := q.y - p.y
	var ex := b.x - a.x
	var ey := b.y - a.y
	var den := px * ey - py * ex
	if den == 0.0:
		return Vector2.INF
	var ax := p.x - a.x
	var ay := p.y - a.y
	var t := (ay * ex - ax * ey) / den
	if t < 0.0 or t > 1.0:
		return Vector2.INF
	var s := (px * ay - py * ax) / den
	if s < 0.0 or s > 1.0:
		return Vector2.INF
	return Vector2(p.x + t * px, p.y + t * py)

static func dist2(a: Vector2, b: Vector2) -> float:
	var x := a.x - b.x
	var y := a.y - b.y
	return x * x + y * y

## The point just past an outline edge: pushed along the direction its nearer
## corner carries.
static func _off(p: NavGraph.PlacedObject, e: int, at: Vector2) -> Vector2:
	var v := p.edge_v0[e]
	var w := p.edge_v1[e]
	var a := p.vertices[v]
	var b := p.vertices[w]
	if dist2(Vector2(b.x, b.z), at) <= dist2(Vector2(a.x, a.z), at):
		v = w
	var n := p.normals[v]
	return Vector2(at.x + n.x * WALL_PUSH, at.y + n.y * WALL_PUSH)

static func _centre(p: NavGraph.PlacedObject, cell: int) -> Vector2:
	return NavGraph._cell_centroid(p, cell)

static func height_on(p: NavGraph.PlacedObject, cell: int, at: Vector2) -> float:
	return r32(NavGraph._plane_height(p.vertices[p.cells[cell * 3]], p.vertices[p.cells[cell * 3 + 1]], p.vertices[p.cells[cell * 3 + 2]], at.x, at.y))

# What _enter and _through found, besides their answer.
var _cell := -1
var _at := Vector2.ZERO
var _edge := -1

## Whether the event ev of p ends a step from `cell` to `next` (-1: outside).
static func stops(p: NavGraph.PlacedObject, ev: int, cell: int, next: int) -> bool:
	return ev & (EVENT_ENTER if cell < next else EVENT_LEAVE) != 0 and cell != next and gates.is_valid() \
			and (ev & EVENT_NAME) < p.events.size() and bool(gates.call(p.events[ev & EVENT_NAME], cell < next))

static func _event_of(p: NavGraph.PlacedObject, cell: int) -> int:
	return p.cell_events[cell] if cell >= 0 and cell < p.cell_events.size() else 0

## The test of a mover that is not on p (READ c:0x44a790): the nearest outline
## edge its step crosses, from either side, stops it or takes it onto the
## object. Edges marked 0x10 are not seen.
func _enter(p: NavGraph.PlacedObject, from: Vector2, to: Vector2) -> int:
	_cell = -1
	_at = to
	if maxf(from.x, to.x) < p.bounds_min.x or minf(from.x, to.x) > p.bounds_max.x \
			or maxf(from.y, to.y) < p.bounds_min.y or minf(from.y, to.y) > p.bounds_max.y:
		return 0
	var best := -1
	var best_d := 0.0
	var hit := Vector2.ZERO
	var edges := p.edges
	var flags := p.edge_flags
	for e in p.outline_count:
		if flags[e] & NavGraph.EDGE_IGNORED_FROM_OUTSIDE:
			continue
		var h := crosses(from, to, edges[e * 2], edges[e * 2 + 1])
		if h.x != INF:
			var d := dist2(from, h)
			if best < 0 or d < best_d:
				best = e
				best_d = d
				hit = h
	if best < 0:
		return 0
	_cell = p.edge_cell_from[best]
	if _cell < 0:
		_cell = p.edge_cell_to[best]
	if best < p.edge_events.size() and stops(p, p.edge_events[best], -1, _cell):
		_cell = -1
		_at = from
		return BLOCKED
	var f := flags[best]
	var r := 0
	if f & EDGE_TOUCHED:
		r |= TOUCHED
	if f & EDGE_MARKED:
		r |= MARKED
	if f & NavGraph.EDGE_BLOCKS_FROM_OUTSIDE:
		_cell = -1
		_at = _off(p, best, hit)
		return r | BLOCKED
	if stops(p, _event_of(p, _cell), -1, _cell):
		_cell = -1
		_at = from
		return r | BLOCKED
	_at = nudged(hit, _centre(p, _cell))
	return r | ENTERED

## A point on the cell's edge, or beyond it, pulled a little into the cell
## (READ c:0x44b500's start, the side test c:0x44b350).
static func settle(p: NavGraph.PlacedObject, cell: int, at: Vector2) -> Vector2:
	var out := false
	for k in 3:
		var a := p.vertices[p.cells[cell * 3 + k]]
		var b := p.vertices[p.cells[cell * 3 + (k + 1) % 3]]
		var d := (at.x - a.x) * (b.z - a.z) - (at.y - a.z) * (b.x - a.x)
		if d == 0.0:
			return nudged(at, _centre(p, cell))
		out = out or d < 0.0
	if not out:
		return at
	var centre := _centre(p, cell)
	var slots := p.cell_edges[cell]
	for k in mini(slots.size(), NavGraph.CELL_EDGE_SLOTS):
		if crosses(centre, at, p.edges[slots[k] * 2], p.edges[slots[k] * 2 + 1]).x != INF:
			return nudged(at, centre)
	return at

## Walks a mover on p from cell to cell (READ c:0x44b500, c:0x44add0). _cell is
## -1 when it left the object; _edge is the outline edge it met last.
func _through(p: NavGraph.PlacedObject, cell: int, from: Vector2, to: Vector2) -> int:
	from = settle(p, cell, from)
	var r := 0
	var came := -1
	var edges := p.edges
	for n in CROSS_ROUNDS:
		var e := -1
		var hit := Vector2.ZERO
		var slots := p.cell_edges[cell]
		for k in mini(slots.size(), NavGraph.CELL_EDGE_SLOTS):
			var s := slots[k]
			if s == came:
				continue
			hit = crosses(from, to, edges[s * 2], edges[s * 2 + 1])
			if hit.x != INF:
				e = s
				break
		_edge = e
		_cell = cell
		if e < 0:
			_at = to
			return r
		if dist2(hit, edges[e * 2]) < CORNER_NEAR2 or dist2(hit, edges[e * 2 + 1]) < CORNER_NEAR2:
			unsure = true
		var f := p.edge_flags[e]
		if f & EDGE_TOUCHED:
			r |= TOUCHED
		if f & EDGE_MARKED:
			r |= MARKED
		var other := p.edge_cell_to[e] if p.edge_cell_from[e] == cell else p.edge_cell_from[e]
		if e < p.edge_events.size() and stops(p, p.edge_events[e], cell, other):
			_at = nudged(hit, _centre(p, cell))
			return r | BLOCKED
		# From one cell of an event to another of it sets nothing off (READ
		# c:0x44add0).
		var here := _event_of(p, cell)
		var ev := _event_of(p, other)
		var same := here != 0 and ev != 0 and here & EVENT_NAME == ev & EVENT_NAME
		if here != 0 and not same and stops(p, here, cell, -1):
			_at = nudged(hit, _centre(p, cell))
			return r | BLOCKED
		if f & NavGraph.EDGE_INTERNAL:
			var cf := p.edge_cell_from[e]
			var ct := p.edge_cell_to[e]
			var next := ct if cf == cell else cf
			if (f & NavGraph.EDGE_BLOCKS_FROM_INSIDE and cf == cell) or (f & NavGraph.EDGE_BLOCKS_FROM_OUTSIDE and ct == cell) or next < 0:
				_at = nudged(hit, _centre(p, cell))
				return r | BLOCKED
			if ev != 0 and not same and stops(p, ev, -1, next):
				_at = nudged(hit, _centre(p, cell))
				return r | BLOCKED
			from = nudged(hit, _centre(p, next))
			cell = next
			came = e
			continue
		if f & NavGraph.EDGE_LINKED:
			r |= LINKED
		if f & EDGE_NO_EXIT:
			_at = nudged(hit, _centre(p, cell))
			return r | BLOCKED
		_cell = -1
		_at = _off(p, e, hit)
		return r | LEFT
	_edge = -1
	_cell = cell
	_at = from
	return r | REFUSED

## The cell of p a point stands on at height y: the nearest (READ c:0x44a540),
## or -1. Its height is under_y.
static func under(p: NavGraph.PlacedObject, at: Vector2, y: float) -> int:
	if at.x < p.bounds_min.x or at.x > p.bounds_max.x or at.y < p.bounds_min.y or at.y > p.bounds_max.y:
		return -1
	var best := -1
	var best_d := INF
	for c in p.cells_near(at.x, at.y):
		var a := p.vertices[p.cells[c * 3]]
		var b := p.vertices[p.cells[c * 3 + 1]]
		var d := p.vertices[p.cells[c * 3 + 2]]
		if NavGraph._triangle_margin(a, b, d, at.x, at.y) < 0.0:
			continue
		var gap := absf(NavGraph._plane_height(a, b, d, at.x, at.y) - y)
		if best < 0 or gap < best_d:
			best = c
			best_d = gap
	return best

## The footing of a point named at height y (READ c:0x403dd0): the ground, or
## the object cell under it whose height is strictly nearer y. `known` is false
## outside the region (and off a dungeon's floors).
static func resolve(g: NavGraph, x: float, y: float, z: float) -> Rec:
	if g.dungeon:
		return _dungeon_resolve(g, x, y, z)
	var r := Rec.new()
	r.region = g.region_id
	r.x = r32(x)
	r.y = r32(y)
	r.z = r32(z)
	var c := g.cell_index_at(r.x, r.z)
	if c < 0:
		return r
	r.cell = c
	r.known = true
	var best := NvmCollision.terrain_height(g.region, r.x, r.z)
	if c < g.region.cells.size():
		for o in g.region.cells[c].object_indices:
			var p: NavGraph.PlacedObject = g.objects.get(o)
			if p == null:
				continue
			var k := under(p, Vector2(r.x, r.z), y)
			if k < 0:
				continue
			var h := height_on(p, k, Vector2(r.x, r.z))
			if absf(h - y) < absf(best - y):
				best = h
				r.object = o
				r.cell = k
	r.y = r32(best)
	return r

## The original's order of a floor beside the point (READ c:0x412530).
const DUNGEON_BESIDE: Array[Vector2] = [Vector2.ZERO, Vector2(1, 1), Vector2(-1, 1), Vector2(-1, -1), Vector2(-3, -1)]

static func _dungeon_resolve(g: NavGraph, x: float, y: float, z: float) -> Rec:
	var r := Rec.new()
	r.region = g.region_id
	r.y = r32(y)
	for by in DUNGEON_BESIDE:
		var at := Vector2(x + by.x, z + by.y)
		var best := INF
		for o in g.rooms_at(at.x, y, at.y):
			var p: NavGraph.PlacedObject = g.objects.get(o)
			var k := under(p, at, y) if p != null else -1
			if k < 0:
				continue
			var h := height_on(p, k, at)
			if absf(h - y) < best:
				best = absf(h - y)
				r.object = o
				r.cell = k
				r.y = h
		if best != INF:
			r.x = at.x
			r.z = at.y
			r.known = true
			return r
	r.x = r32(x)
	r.z = r32(z)
	return r

## The ground's own "nobody stands here" mark (READ c:0x403940).
static func shut(g: NavGraph, x: float, z: float) -> bool:
	if not (x >= 0.0 and x < SPAN and z >= 0.0 and z < SPAN):
		return true
	return (g.region.tiles[int(z / TILE) * NvmReader.TILE_MAP_SIDE + int(x / TILE)].flags & 1) != 0

static func _ground(g: NavGraph, r: Rec) -> void:
	r.y = r32(NvmCollision.terrain_height(g.region, r.x, r.z))

# Where _test ended.
var _end: Rec

## A step from f to t against one object (READ c:0x404060). own: the mover
## stands on it. 0 leaves the step to the others.
func _test(g: NavGraph, object: int, own: bool, f: Rec, t: Rec) -> int:
	_end = t
	var p: NavGraph.PlacedObject = g.objects.get(object)
	if p == null:
		return 0
	var from := Vector2(f.x, f.z)
	var to := Vector2(t.x, t.z)
	var r := 0
	if own:
		r = _through(p, f.cell, from, to)
		if r & REFUSED:
			_end = f
			return REFUSED
	else:
		_edge = -1
		r = _enter(p, from, to)
		if r == 0:
			return 0
	var cell := _cell
	var at := _at
	var out := t.copy()
	out.known = true
	out.x = at.x
	out.z = at.y
	out.object = NavGraph.ON_TERRAIN
	out.cell = -1
	if cell >= 0:
		out.object = object
		out.cell = cell
		out.y = height_on(p, cell, at)
	# Stopped outside, it still stands on f's ground cell.
	var beside := cell < 0 and (r & BLOCKED) != 0
	if beside:
		out.y = f.y
	if r & LINKED:
		var link := -1
		var other := -1
		for l in g.region.objects[object].linked_edges:
			if l.edge_index == _edge:
				link = l.other_edge_index
				other = l.other_object_index
				break
		var q: NavGraph.PlacedObject = g.objects.get(other) if link >= 0 else null
		if q == null or link >= q.edge_flags.size():
			_end = f
			return REFUSED
		var c := q.edge_cell_from[link]
		if c < 0:
			c = q.edge_cell_to[link]
		at = settle(q, c, at)
		out.x = at.x
		out.z = at.y
		out.y = height_on(q, c, at)
		out.object = other
		out.cell = c
		object = other
	if carry(out):
		var next := _graph(out.region)
		if next == null:
			_end = f
			return REFUSED
		if out.object != NavGraph.ON_TERRAIN or beside:
			# The object is looked for again in the next region's list.
			var me := g.region.objects[object]
			var found := next.object_named(me.uid, me.region_id)
			var q: NavGraph.PlacedObject = next.objects.get(found)
			_end = f
			if q == null:
				return REFUSED
			var here := Vector2(out.x, out.z)
			var c := under(q, here, out.y)
			if c < 0:
				return NOWHERE
			var h := height_on(q, c, here)
			if absf(h - out.y) > 1.0:
				return REFUSED
			out.object = found
			out.cell = c
			out.y = h
		g = next
	_end = out
	if out.object != NavGraph.ON_TERRAIN:
		return r
	if shut(g, out.x, out.z):
		_end = f
		return REFUSED
	out.cell = g.cell_index_at(out.x, out.z)
	_ground(g, out)
	return r

## Carries a record that left its region's square into the next region.
static func carry(r: Rec) -> bool:
	if r.x >= 0.0 and r.x < SPAN and r.z >= 0.0 and r.z < SPAN:
		return false
	var row := r.region >> 8
	var col := r.region & 0xFF
	if r.x < 0.0:
		col -= 1
		r.x = r32(r.x + SPAN)
	elif r.x >= SPAN:
		col += 1
		r.x = r32(r.x - SPAN)
	if r.z < 0.0:
		row -= 1
		r.z = r32(r.z + SPAN)
	elif r.z >= SPAN:
		row += 1
		r.z = r32(r.z - SPAN)
	var to := (row & 0xFF) << 8 | (col & 0xFF)
	var moved := to != r.region
	r.region = to
	return moved

## The original's second look (READ c:0x4045f0): does from-to meet any object of
## from's ground cell? skip is the object the mover stands on.
func _touches(g: NavGraph, cell: int, from: Rec, to: Rec, skip: int) -> bool:
	if cell < 0 or cell >= g.region.cells.size():
		return false
	for o in g.region.cells[cell].object_indices:
		if o != skip and _test(g, o, false, from, to) != 0:
			return true
	return false

static func _own(p: NavGraph.PlacedObject, r: Rec) -> Vector3:
	var at := p.inside(Vector2(r.x, r.z))
	return Vector3(at.x, r.y - p.at.y, at.y)

# Where _ground_step left its start: moved from cell to cell, or -- a test that
# met an object writes it in that object's own space and does not write it back.
var _left := Vector3.ZERO
var _to: Rec

## A step over the ground, or the rest of one that starts on an object (READ
## c:0x4047a0). careful is the original's flag for the own player and their
## animals: a step that touches a second object is refused.
func _ground_step(careful: bool, f: Rec, t: Rec, skip: int) -> int:
	_left = Vector3(f.x, f.y, f.z)
	_to = f
	var start := f
	var g := _graph(f.region)
	if g == null:
		return REFUSED
	if f.object != NavGraph.ON_TERRAIN:
		var p: NavGraph.PlacedObject = g.objects.get(f.object)
		if p == null:
			return REFUSED
		if p.terrain_collides:
			var b := f.copy()
			b.object = NavGraph.ON_TERRAIN
			b.cell = g.cell_index_at(b.x, b.z)
			if b.cell < 0 or _ground_step(careful, b, t.copy(), f.object) & (REFUSED | BLOCKED):
				_left = Vector3(f.x, f.y, f.z)
				_to = f
				return REFUSED
		var a := _test(g, f.object, true, f, t)
		_to = _end
		_left = _own(p, f)
		return a
	for n in CROSS_ROUNDS:
		if f.cell < 0 or f.cell >= g.region.cells.size():
			_to = start
			return REFUSED
		var cell := g.region.cells[f.cell]
		var r := 0
		var near := 0.0
		var met: Rec = null
		var on := -1
		var mets := 0
		for o in cell.object_indices:
			if o == skip:
				continue
			var k := _test(g, o, false, f, t)
			if k == 0 or k == NOWHERE:
				continue
			mets += 1
			# (A point in the next region is measured as if it were in this one.)
			var dx := f.x - _end.x
			var dy := f.y - _end.y
			var dz := f.z - _end.z
			var d := dx * dx + dy * dy + dz * dz
			if r == 0 or d < near:
				r = k
				near = d
				met = _end
				on = o
		if r != 0:
			if mets > 1 or met.region != f.region or met.x < cell.rect_min.x or met.x >= cell.rect_max.x \
					or met.z < cell.rect_min.y or met.z >= cell.rect_max.y:
				unsure = true
			if r & REFUSED or not (r & BLOCKED) or not careful:
				_left = _own(g.objects[on], f)
				_to = met
				return r
			if _touches(g, f.cell, f, met, -1):
				_to = start
				return REFUSED
			t = met
		t.object = NavGraph.ON_TERRAIN
		var lo := cell.rect_min
		var hi := cell.rect_max
		t.known = true
		if t.x >= lo.x and t.x < hi.x and t.z >= lo.y and t.z < hi.y:
			t.cell = f.cell
			_ground(g, t)
			_to = t
			return r
		var centre := Vector2((lo.x + hi.x) * 0.5, (lo.y + hi.y) * 0.5)
		var a2 := Vector2(f.x, f.z)
		var b2 := Vector2(t.x, t.z)
		# The side the step leaves by (READ CRTNavCellQuad::vslot_009
		# c:0x447590): the first whose line the two ends lie on different sides
		# of, a point on the line counting with the lower X or the higher Z.
		var e: NvmReader.Edge = null
		var hit := Vector2.ZERO
		for s in g.sides_of(f.cell):
			var a := s.line_min
			var b := s.line_max
			var nx := b.y - a.y
			var ny := a.x - b.x
			if ((a2.x - a.x) * nx + (a2.y - a.y) * ny > 0.0) == ((b2.x - a.x) * nx + (b2.y - a.y) * ny > 0.0):
				continue
			hit = crosses(a2, b2, a, b)
			if hit.x != INF:
				e = s
				break
		if e == null:
			t.cell = f.cell
			# (t is outside the cell here.)
			var at := nudged(a2, centre)
			t.x = at.x
			t.z = at.y
			_ground(g, t)
			_to = t
			return r
		if e.flags & 3:
			var at := nudged(hit, centre)
			t.x = at.x
			t.z = at.y
			t.cell = f.cell
			if _touches(g, f.cell, f, t, -1):
				t.x = f.x
				t.y = f.y
				t.z = f.z
			else:
				_ground(g, t)
			_to = t
			return BLOCKED
		var next := e.assoc_cell_index_to
		var region := e.assoc_region_id_to
		if next == f.cell and (region < 0 or region == f.region):
			next = e.assoc_cell_index_from
			region = e.assoc_region_id_from
		if region < 0 or region == f.region:
			if next < 0 or next >= g.region.cells.size():
				_to = start
				return REFUSED
			var c := g.region.cells[next]
			var at := nudged(hit, Vector2((c.rect_min.x + c.rect_max.x) * 0.5, (c.rect_min.y + c.rect_max.y) * 0.5))
			var b := f.copy()
			b.x = at.x
			b.z = at.y
			if careful and _touches(g, f.cell, f, b, skip):
				_to = start
				return REFUSED
			b.cell = next
			f = b
			_left = Vector3(f.x, f.y, f.z)
			continue
		# Over a region's side: the point is carried across, and the rest is
		# the next region's walk.
		var h := _graph(region)
		if h == null or next < 0 or next >= h.region.cells.size():
			_to = start
			return REFUSED
		var dx := float((f.region & 0xFF) - (region & 0xFF)) * SPAN
		var dz := float((f.region >> 8) - (region >> 8)) * SPAN
		var over := hit
		if dx != 0.0:
			if over.x >= REGION_LAST:
				over.x = 0.0
			elif over.x <= WALL_PUSH:
				over.x = REGION_LAST
		if dz != 0.0:
			if over.y >= REGION_LAST:
				over.y = 0.0
			elif over.y <= WALL_PUSH:
				over.y = REGION_LAST
		var hc := h.region.cells[next]
		var into := nudged(over, Vector2((hc.rect_min.x + hc.rect_max.x) * 0.5, (hc.rect_min.y + hc.rect_max.y) * 0.5))
		var q := Rec.new()
		q.region = region
		q.cell = next
		q.known = true
		q.x = into.x
		q.y = t.y
		q.z = into.y
		if careful:
			var a := q.copy()
			a.x = r32(hit.x + dx)
			a.y = f.y
			a.z = r32(hit.y + dz)
			if _touches(h, next, a, q, -1):
				_to = start
				return REFUSED
		t.region = region
		t.x = r32(t.x + dx)
		t.z = r32(t.z + dz)
		var answer := _ground_step(careful, q, t, skip)
		_left = Vector3(hit.x, f.y, hit.y)
		return answer
	_to = start
	return REFUSED

## The test of a step against a room's circles, x, z and the radius squared in
## the room's own space (READ c:0x43e100): 0, BLOCKED with _at moved back to the
## rim, or REFUSED. The original looks along the whole line of the step, so a
## step exactly along z meets none.
func _kept(circles: PackedVector3Array, from: Vector2, to: Vector2) -> int:
	var step := to - from
	var long2 := r32(step.x * step.x + step.y * step.y)
	for c in circles:
		var at := Vector2(c.x, c.y)
		var away := r32(dist2(from, at))
		if c.z + long2 < maxf(away, r32(dist2(to, at))) or step.x == 0.0:
			continue
		var m := r32(step.y / step.x)
		var k := r32(from.y - from.x * m)
		var a := r32(m * m + 1.0)
		var kz := r32(k - at.y)
		var b := r32(2.0 * (m * kz - at.x))
		var inner := r32(b * b - 4.0 * a * r32(at.x * at.x + kz * kz - c.z))
		if inner < 0.0:
			continue
		if c.z > away:
			if (from.x - at.x) * step.x + (from.y - at.y) * step.y < 0.0:
				return REFUSED
			continue
		var root := r32(sqrt(inner))
		var x1 := r32((root - b) / (2.0 * a))
		var x2 := r32((-b - root) / (2.0 * a))
		var p1 := Vector2(x1, m * x1 + k)
		var p2 := Vector2(x2, m * x2 + k)
		var d1 := r32(dist2(from, p1))
		var d2 := r32(dist2(from, p2))
		if d1 >= long2 and d2 >= long2:
			continue
		_at = p1 if d1 < d2 else p2
		return BLOCKED
	return 0

## A step in a dungeon's room (READ c:0x43f390).
func _room_step(g: NavGraph, f: Rec, t: Rec) -> int:
	_to = f
	_left = Vector3(f.x, f.y, f.z)
	var p: NavGraph.PlacedObject = g.objects.get(f.object)
	if p == null or f.cell < 0 or f.cell * 3 >= p.cells.size():
		return REFUSED
	var from := Vector2(f.x, f.z)
	var r := _through(p, f.cell, from, Vector2(t.x, t.z))
	if r & REFUSED:
		return REFUSED
	if not p.circles.is_empty():
		var cell_was := _cell
		var at_was := _at
		var k := _kept(p.circles, p.inside(from), p.inside(_at))
		if k & REFUSED:
			return REFUSED
		if k:
			r = _through(p, f.cell, from, p.outside(_at)) | BLOCKED
		else:
			_cell = cell_was
			_at = at_was
	var out := f.copy()
	if r & LINKED:
		var link: Vector2i = g.dungeon_links.get(Vector2i(f.object, _edge), Vector2i(-1, -1))
		if link.x < 0:
			return REFUSED
		p = g.objects[link.x]
		_cell = p.edge_cell_from[link.y]
		if _cell < 0:
			_cell = p.edge_cell_to[link.y]
		if _cell < 0:
			return REFUSED
		_at = settle(p, _cell, _at)
		out.object = link.x
	elif r & MARKED or _cell < 0:
		# Out to the field, or off the rooms: no dungeon has such an edge.
		return REFUSED
	out.x = _at.x
	out.z = _at.y
	out.cell = _cell
	out.y = height_on(p, _cell, _at)
	_to = out
	return r

## One step of a mover from its record toward (x, z), local to the record's
## region (READ c:0x412660). The answer is where it stands then; blocked,
## refused (it is where it was) and unloaded say how it went.
func step(careful: bool, from: Rec, x: float, z: float) -> Rec:
	x = r32(x)
	z = r32(z)
	blocked = false
	refused = false
	unloaded = false
	unsure = false
	entered = -1
	exited = -1
	if x == from.x and z == from.z:
		return from
	var g := _graph(from.region)
	var rooms := g != null and g.dungeon
	var at := from
	for n in STEP_ROUNDS:
		var t := at.copy()
		t.x = x
		t.z = z
		t.y = from.y
		var r := _room_step(g, at, t) if rooms else _ground_step(careful, at, t, -1)
		var out := _to
		if out.object != at.object:
			if at.object != NavGraph.ON_TERRAIN:
				exited = at.object
			if out.object != NavGraph.ON_TERRAIN:
				entered = out.object
		var dx := x - _left.x
		var dy := from.y - _left.y
		var dz := z - _left.z
		if r & (REFUSED | BLOCKED) or not (r & (ENTERED | LEFT)) or dx * dx + dy * dy + dz * dz < REST_NEAR2:
			if r & (REFUSED | NOWHERE) or out.cell < 0 or (not rooms and not (out.x >= 0.0 and out.x < SPAN and out.z >= 0.0 and out.z < SPAN)):
				break
			blocked = (r & BLOCKED) != 0
			return out
		if out.region != at.region:
			x += float((at.region & 0xFF) - (out.region & 0xFF)) * SPAN
			z += float((at.region >> 8) - (out.region >> 8)) * SPAN
		at = out
	refused = true
	entered = -1
	exited = -1
	return from

## How long a leg's step may be from r toward the unit vector (dx, dz) without
## meeting anything (OURS, the server's Graph.span): over bare ground the walk
## ends the same however it is cut.
static func span(g: NavGraph, r: Rec, dx: float, dz: float, length: float) -> float:
	if r.object != NavGraph.ON_TERRAIN or length <= LEG_STEP or r.cell < 0 or r.cell >= g.region.cells.size():
		return LEG_STEP
	var c := g.region.cells[r.cell]
	var out := _slab(r.x, r.z, dx, dz, c.rect_min, c.rect_max)
	if out.x > out.y:
		return LEG_STEP
	length = minf(length, out.y - SPAN_SHORT)
	for o in c.object_indices:
		var p: NavGraph.PlacedObject = g.objects.get(o)
		if p == null:
			continue
		var s := _slab(r.x, r.z, dx, dz, p.bounds_min, p.bounds_max)
		if s.x <= s.y and s.y >= 0.0 and s.x < length + SPAN_SHORT:
			length = s.x - SPAN_SHORT
			if length <= LEG_STEP:
				return LEG_STEP
	return maxf(length, LEG_STEP)

## Where the line from (x, z) along (dx, dz) enters and leaves a rectangle; x
## past y for never.
static func _slab(x: float, z: float, dx: float, dz: float, lo: Vector2, hi: Vector2) -> Vector2:
	var from := -INF
	var to := INF
	if dx == 0.0:
		if x < lo.x or x > hi.x:
			return Vector2(1, 0)
	else:
		var a := (lo.x - x) / dx
		var b := (hi.x - x) / dx
		from = maxf(from, minf(a, b))
		to = minf(to, maxf(a, b))
	if dz == 0.0:
		if z < lo.y or z > hi.y:
			return Vector2(1, 0)
	else:
		var a := (lo.y - z) / dz
		var b := (hi.y - z) / dz
		from = maxf(from, minf(a, b))
		to = minf(to, maxf(a, b))
	return Vector2(from, to)

## How far before a wall a leg is cut into steps (OURS).
const NEAR_WALL := 2.0

## Walks a leg from a record toward (tx, tz), local to its region, with no
## slide, as the server does (WalkFrom): to the end or the first wall. `gone` is
## how far the last record's region lies from the first's.
var gone := Vector2.ZERO
func leg(careful: bool, from: Rec, tx: float, tz: float) -> Rec:
	var at := from
	gone = Vector2.ZERO
	blocked = false
	refused = false
	unloaded = false
	var g := _graph(from.region)
	if g == null:
		refused = true
		return from
	# Most legs are clear, and one step finds that out. (A long step can end at a
	# wall and not say so, or meet an object behind one: only a sure one that
	# arrives counts.)
	var all := step(careful, from, tx, tz)
	if all.region != from.region:
		gone = between(from.region, all.region)
	if not refused and not unsure and absf(all.x + gone.x - tx) < 0.001 and absf(all.z + gone.y - tz) < 0.001:
		return all
	# One that ends at a wall leaves only the last units to be cut into steps.
	if not refused and all.region == from.region:
		var way := Vector2(tx - from.x, tz - from.z)
		var clear := Vector2(all.x - from.x, all.z - from.z).length() - NEAR_WALL
		if clear > NEAR_WALL:
			var x := from.x + way.x * (clear / way.length())
			var z := from.z + way.y * (clear / way.length())
			var near := step(careful, from, x, z)
			if not unsure and not blocked and not refused and near.region == from.region and near.object == from.object \
					and absf(near.x - x) < 0.001 and absf(near.z - z) < 0.001:
				at = near
	gone = Vector2.ZERO
	blocked = false
	refused = false
	unloaded = false
	var stopped := false
	var missing := false
	var came := -1
	var left := -1
	var guard := int(Vector2(tx - from.x, tz - from.z).length() / LEG_STEP) * 2 + 64
	while guard > 0:
		guard -= 1
		var dx := tx - gone.x - at.x
		var dz := tz - gone.y - at.z
		var d := sqrt(dx * dx + dz * dz)
		if d <= 1e-3:
			break
		var n := LEG_STEP if g.dungeon else span(g, at, dx / d, dz / d, d)
		if n < d:
			dx *= n / d
			dz *= n / d
		var next := step(careful, at, at.x + dx, at.z + dz)
		if refused and not unloaded:
			for k in AGAIN:
				var s := k * LEG_STEP / sqrt(dx * dx + dz * dz)
				if s < 1.0:
					next = step(careful, at, at.x + dx * s, at.z + dz * s)
					if not refused:
						break
		missing = unloaded
		came = entered if entered >= 0 else came
		left = exited if exited >= 0 else left
		if next.region != at.region:
			gone += between(at.region, next.region)
			g = _graph(next.region)
		at = next
		if blocked or refused:
			stopped = true
			break
	blocked = stopped or guard <= 0
	unloaded = missing
	entered = came
	exited = left
	return at
