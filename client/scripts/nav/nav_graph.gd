extends RefCounted
class_name NavGraph

## The real walkable surface of one region: its terrain `.nvm` plus every
## placed object's own navigation mesh, in one region-local coordinate space.
##
## This is the data the real client moves a character on. It answers two
## questions, and deliberately nothing else:
##
##   * `height_at` -- how high is the ground here, counting anything the
##     player can stand on (a bridge deck, a staircase, a raised floor);
##   * `step_tracked` -- where does a move from here end up, given what the
##     character is standing on, and what does it stand on afterwards.
##
## **No physics.** Nothing here builds a collision shape. That is the point:
## driving Godot collision from this data was tried and reverted (see
## docs/WORLD_ISSUES.md's sixty-second and sixty-third rounds) because a
## capsule against a two-sided single-thickness surface pins itself, and the
## world's mirrored transform forces that surface to be two-sided. The real
## client has no capsule and no surface -- it finds the cell underfoot, takes
## its height, and tests each edge it crosses as a 2D line. So does this.
##
## ## The movement rule, as the client itself runs it
##
## Recovered from `sro_client.exe`'s own navmesh walk (the decompiled
## `CRTNavMeshTerrain::vslot_002` at 0x4047a0, `RTNavMeshTerrain::FUN_00404060`,
## `CRTNavMeshObj::vslot_002` at 0x44b500, the object-entry test
## `RTNavMeshObj::FUN_0044a790` and the in-object cell walk
## `CRTNavMeshObj::FUN_0044add0`; written up in docs/protocol/NAVMESH_MOVEMENT.md):
##
##   * The character is always either on the terrain or **on one object**, and
##     the client remembers which. Being "on" an object is a state entered by
##     crossing one of its outline edges, never inferred from height.
##   * The step itself -- ground cells, objects, linked edges, regions' sides,
##     dungeon rooms -- is NavWalk's (round 1282), the original's own.
##
## Measured over every object the object index names (2,043 with a
## navigation mesh, 62,120 outline edges, 90,018 internal ones): 81.1% of
## outline edges carry flag 3 (a wall from both sides), 11.5% flag 0x83, 5.3%
## flag 0 (a doorway: real `cj_weapon.bsr` has 3 of them against 31 walls,
## `cj_pal_indoor.bsr` 10 against 56), 0.9% flag 0x10 (an archway
## underpass). Internal edges are 94.2% flag 4 (open), 3.8% flag 7 (a railing
## across a walkable deck), and 25 in 90,018 are genuinely one-way.
##
## ## How objects attach to the region
##
## Measured, not assumed (real Jangan region `nv_62a8`, 122 objects):
##
##   * Every object listed in a region's `.nvm` has a navigation mesh --
##     122/122 resolve to a real `.bsr` whose mesh carries a collision
##     section. A region's `.nvm` object list *is* the set of real placed
##     objects a character can stand on.
##   * `MapObject.linked_edges` is **not** the object-to-terrain link. Only 4
##     of the 122 objects carry any, 6 links in total, and every one points at
##     another *object*, in symmetric pairs -- real bridge spans stitched to
##     each other (`cj_pal_south_brid02` <-> `brid03` <-> `brid04`). It joins
##     the parts of a multi-part structure, nothing else.
##   * The real object-to-terrain link is **spatial**: 300 of the region's 334
##     real cells list the objects overlapping them (558 references). Standing
##     in a real terrain cell, that cell names the objects whose own
##     navigation meshes are candidates underfoot. This class uses exactly
##     that -- the real file's own index, not a bounding volume of our own.
##   * A region's `.nvm` carries the same real placements as its `.o`/`.o2`
##     files, in the same space and the same yaw convention: of 115 objects
##     matched by resource id, 103 agree on position to within 0.01 and 111
##     agree on yaw to within 0.001 rad. (The rest are artifacts of matching
##     by nearest instance where several placements share one type id, not a
##     real disagreement.) So an object is placed here the same way World3D
##     places its rendered counterpart.

## Real per-region span and height-grid spacing, matching
## NvmCollision.TILE_SIZE and World3D.REGION_SPAN.
const TILE_SIZE := 20.0

## How far above a reference height a surface may still be chosen as "the
## ground under me" by the height *queries* (`surface_at`, `height_at`). A
## project choice, not recovered data: those queries are asked about a point,
## while a mover carries its cell and never has to guess.
const SURFACE_REACH_UP := 12.0

## The object-edge flag bits, as the client's own walk reads them. Names are
## this project's; the values and their tests are the binary's.
## Stops a mover standing on the edge's `cell_to` side -- outside, for an
## outline edge. The entry test (`RTNavMeshObj::FUN_0044a790`) checks only
## this bit.
const EDGE_BLOCKS_FROM_OUTSIDE := 0x01
## Stops a mover standing on the edge's `cell_from` side -- inside, for an
## outline edge; the in-object walk tests it against the current cell.
const EDGE_BLOCKS_FROM_INSIDE := 0x02
## The edge joins two cells of the same object (the second list).
const EDGE_INTERNAL := 0x04
## The edge is stitched to another object's edge (`MapObject.linked_edges`).
const EDGE_LINKED := 0x08
## Not tested for a mover who is not on the object -- they pass beneath --
## and a wall for one who is (`(flags & 0x12) != 0` in the in-object walk).
const EDGE_IGNORED_FROM_OUTSIDE := 0x10

## `standing_on` value for the terrain.
const ON_TERRAIN := -1
const UNKNOWN_FLOOR := -2

## How many edges a cell of an object keeps, and how many of them the
## in-object walk tests. READ: the deserializer (`RTNavMeshObj::FUN_004489b0`)
## hands every edge to its `cell_from` cell and, when it has one, its
## `cell_to` cell through `RTNavMeshObj::FUN_0045dcf0`, which appends it to the
## cell's slot list at +0x28 while the count at +0x24 is below 4; the walk
## (`CRTNavMeshObj::FUN_0044add0`) reads slots 0..2 (`CRTNavCellTri::
## FUN_0045dec0`, `iVar11` 0..2). MEASURED (round 644, `tools/
## nav_phantom_census.gd`): of 2,043 object navigation meshes one has a single
## cell whose slot count is not three.
const CELL_EDGE_SLOTS_KEPT := 4
const CELL_EDGE_SLOTS := 3

## One real placed object's navigation mesh, already transformed into the
## region's own coordinate space so nothing downstream repeats the work.
class PlacedObject:
	## Real index into the region's own object list.
	var object_index: int = -1
	var vertices: PackedVector3Array = PackedVector3Array()
	## Flat triples of indices into `vertices`.
	var cells: PackedInt32Array = PackedInt32Array()
	## Flat pairs of 2D points: every real edge whose flags carry either
	## blocking bit, in region space. Kept for the QA reports that list an
	## object's walls; movement reads the per-edge arrays below.
	var blocking: PackedVector2Array = PackedVector2Array()
	## Every real edge, outline list first then internal, as flat 2D pairs
	## in region space, with its file flags, its two vertex indices, whether
	## it is an outline edge, and a point on its `cell_from` side (that cell's
	## centroid) so a mover's side of the line can be told.
	var edges: PackedVector2Array = PackedVector2Array()
	var edge_flags: PackedInt32Array = PackedInt32Array()
	var edge_v0: PackedInt32Array = PackedInt32Array()
	var edge_v1: PackedInt32Array = PackedInt32Array()
	var edge_outline: PackedByteArray = PackedByteArray()
	var edge_inside: PackedVector2Array = PackedVector2Array()
	## The edge's two cells as the file names them, -1 for none (an outline
	## edge's far side). Parallel to `edge_flags`.
	var edge_cell_from: PackedInt32Array = PackedInt32Array()
	var edge_cell_to: PackedInt32Array = PackedInt32Array()
	## The zones of the mesh's events (zone_of), and the event byte of each cell and
	## of each edge (NavWalk.stops); all empty for a mesh without any.
	var events := PackedStringArray()
	var cell_events := PackedByteArray()
	var edge_events := PackedByteArray()

	## Gives it the zones of its mesh's events, on an object of the zone `own`.
	func name_events(collision: BmsReader.CollisionMesh, own: String) -> void:
		events.clear()
		if not cell_events.is_empty() or not edge_events.is_empty():
			for event in collision.events:
				events.append(NavGraph.zone_of(event, own))

	## Per cell, the edges (indices into `edge_flags`) the in-object walk
	## tests from it: every edge naming the cell, outline list first, in file
	## order, at most CELL_EDGE_SLOTS of them -- the loader's own slots (see
	## CELL_EDGE_SLOTS and `_object_walk`).
	var cell_edges: Array[PackedInt32Array] = []
	## The "event"/"EVENT" marker (see the class comment): the terrain and the
	## other objects keep blocking a mover who stands on this object.
	var terrain_collides: bool = false
	## A walk above an underpass. Only a body already up there takes it.
	var over_passage := false
	var bounds_min: Vector2 = Vector2.INF
	var bounds_max: Vector2 = -Vector2.INF
	## Round 1282 (NavWalk): how many of the edges are outline edges, each
	## vertex's direction off the walls that meet there (READ c:0x428970: the
	## corner's byte b is the angle b x 2 pi / 256), the placement, and a
	## dungeon room's circles in its own space (x, z, radius squared).
	var outline_count := 0
	var normals := PackedVector2Array()
	var at := Vector3.ZERO
	var cs := 1.0
	var sn := 0.0
	var circles := PackedVector3Array()
	var _grid: Array[PackedInt32Array] = []
	var _grid_nx := 0
	var _grid_nz := 0

	## A point of the region in the object's own space, and the way back.
	func inside(p: Vector2) -> Vector2:
		var x := p.x - at.x
		var z := p.y - at.z
		return Vector2(x * cs + z * sn, z * cs - x * sn)

	func outside(p: Vector2) -> Vector2:
		return Vector2(p.x * cs - p.y * sn + at.x, p.x * sn + p.y * cs + at.z)

	const GRID := 40.0
	func file_cells() -> void:
		var n := int(cells.size() / 3.0)
		_grid_nx = maxi(int((bounds_max.x - bounds_min.x) / GRID) + 1, 1)
		_grid_nz = maxi(int((bounds_max.y - bounds_min.y) / GRID) + 1, 1)
		_grid.resize(_grid_nx * _grid_nz)
		for c in n:
			var a := vertices[cells[c * 3]]
			var b := vertices[cells[c * 3 + 1]]
			var d := vertices[cells[c * 3 + 2]]
			var x0 := _col(minf(a.x, minf(b.x, d.x)) - 0.01)
			var x1 := _col(maxf(a.x, maxf(b.x, d.x)) + 0.01)
			var z1 := _row(maxf(a.z, maxf(b.z, d.z)) + 0.01)
			for z in range(_row(minf(a.z, minf(b.z, d.z)) - 0.01), z1 + 1):
				for x in range(x0, x1 + 1):
					_grid[z * _grid_nx + x].append(c)

	func _col(x: float) -> int:
		return clampi(int((x - bounds_min.x) / GRID), 0, _grid_nx - 1)

	func _row(z: float) -> int:
		return clampi(int((z - bounds_min.y) / GRID), 0, _grid_nz - 1)

	## The cells that can lie under a point, in the file's order.
	func cells_near(x: float, z: float) -> PackedInt32Array:
		return _grid[_row(z) * _grid_nx + _col(x)] if not _grid.is_empty() else PackedInt32Array()

## What `surface_at` found underfoot.
class Surface:
	var height: float = 0.0
	## ON_TERRAIN for the region's own terrain, else a real index into the
	## region's object list.
	var object_index: int = -1
	var is_terrain: bool = true

## What one `step_tracked` did.
class StepResult:
	var position: Vector3
	## What the mover stands on afterwards: ON_TERRAIN or an object index.
	var standing_on: int = -1
	## The object stepped onto through one of its outline edges this step, or
	## -1; the object left the same way, or -1; whether a wall stopped or
	## deflected the move. For traces and tests.
	var entered: int = -1
	var exited: int = -1
	var blocked: bool = false
	## The record to give the next step, null off every mesh, and the graph of
	## the region it is in: `standing_on` is that graph's, while `position` stays
	## in the space of the graph that was asked.
	var rec: NavWalk.Rec = null
	var graph: NavGraph = null

var region: NvmReader.ParsedRegion
## The region's packed id (row << 8 | column; a dungeon's has bit 15), -1: not
## known (NavWalk).
var region_id := -1

## Each ground cell's edges in the original's order (round 1282, NavWalk): the
## side of the highest Z, the highest X, the lowest Z, the lowest X.
var _sides: Array = []
const _NO_SIDES: Array[NvmReader.Edge] = []
func sides_of(cell: int) -> Array[NvmReader.Edge]:
	return _sides[cell] if cell >= 0 and cell < _sides.size() else _NO_SIDES

func _file_sides() -> void:
	var n := region.cells.size()
	var lists: Array = []
	lists.resize(n * 4)
	for e in region.global_edges:
		_file_side(lists, n, e, e.assoc_cell_index_from, e.assoc_region_id_from)
		if e.assoc_cell_index_to != e.assoc_cell_index_from or e.assoc_region_id_to != e.assoc_region_id_from:
			_file_side(lists, n, e, e.assoc_cell_index_to, e.assoc_region_id_to)
	for e in region.internal_edges:
		_file_side(lists, n, e, e.assoc_cell_index_from, -1)
		if e.assoc_cell_index_to != e.assoc_cell_index_from:
			_file_side(lists, n, e, e.assoc_cell_index_to, -1)
	_sides.resize(n)
	for c in n:
		var all: Array[NvmReader.Edge] = []
		for k in 4:
			if lists[c * 4 + k] != null:
				all.append_array(lists[c * 4 + k])
		_sides[c] = all

func _file_side(lists: Array, n: int, e: NvmReader.Edge, cell: int, of: int) -> void:
	if cell < 0 or cell >= n or (of >= 0 and of != region_id):
		return
	var c := region.cells[cell]
	var a := e.line_min
	var b := e.line_max
	var at := 0
	if a.y == b.y and a.y == c.rect_max.y:
		at = 0
	elif a.x == b.x and a.x == c.rect_max.x:
		at = 1
	elif a.y == b.y and a.y == c.rect_min.y:
		at = 2
	elif a.x == b.x and a.x == c.rect_min.x:
		at = 3
	if lists[cell * 4 + at] == null:
		lists[cell * 4 + at] = [] as Array[NvmReader.Edge]
	(lists[cell * 4 + at] as Array[NvmReader.Edge]).append(e)

## The place in this region's list of the object another region lists too, -1
## for none (READ c:0x404060: looked for by its uid and home region).
func object_named(uid: int, home: int) -> int:
	for i in region.objects.size():
		var o := region.objects[i]
		if o.uid == uid and o.region_id == home:
			return i
	return -1

## A dungeon's own list of the rooms in each 200-unit cube (DofReader.Dof;
## round 1282, READ c:0x446290); every room without it.
var cubes := {}
var cubes_min := Vector3.ZERO
func rooms_at(x: float, y: float, z: float) -> PackedInt32Array:
	if cubes.is_empty():
		return PackedInt32Array(objects.keys())
	var p := Vector3(x, y, z) - cubes_min
	if p.x < 0.0 or p.y < 0.0 or p.z < 0.0:
		return PackedInt32Array()
	return cubes.get(int(p.y / 200.0) << 20 | int(p.z / 200.0) << 10 | int(p.x / 200.0), PackedInt32Array())

## Keyed by real object index, so a caller can place only the objects it has
## actually resolved without disturbing the region's own indexing.
var objects: Dictionary = {}
## Tile index (row * TILE_MAP_SIDE + col) -> real object indices whose
## footprint overlaps that tile.
##
## This exists because the region's own per-cell object lists, which are the
## real file's own index and the mechanism this class prefers, do **not**
## cover every object: measured on real Jangan region `nv_62a8`, of 122 real
## placed objects only 98 have their whole footprint covered by the cells
## listing them, 13 are covered only partly, and 11 are listed by no cell at
## all. Whatever the real client uses that for, it is not a complete
## object-to-ground map, so relying on it alone would silently drop the
## surface out from under a player standing on one of those 24 objects. The
## real list is still consulted first; this only ever adds.
##
## With it, coverage inside a region is complete: of the same 122 real
## objects, all 109 that actually lie within the region's own 1920x1920 extent
## are found somewhere over their own footprint, and the 13 that are not lie
## *wholly* outside it -- real objects a region's `.nvm` lists because they
## overlap it but which are placed in a neighbouring region, whose own graph
## carries them.
var _object_tiles: Dictionary = {}
## Flat pairs of 2D points: every real blocking edge the terrain itself
## carries, in region space.
var terrain_blocking: PackedVector2Array = PackedVector2Array()
## A dungeon's graph (round 773, `build_dungeon`): no terrain at all -- the
## rooms' own navigation meshes are the whole walkable surface, in dungeon
## space, which runs far outside one region's [0, 1920) (Qin-Shi's floors are
## ~44,000 wide). The footprint index is then unbounded and coarser
## (DUNGEON_TILE), and a mover is never put on the (absent) terrain: an exit
## through a room's outline with no room beyond it is a wall.
var dungeon := false
## The footprint index's tile in a dungeon (OURS: the rooms are 200-7,000
## units across; 20-unit tiles over a 7,000 x 12,000 room would be 210,000
## entries for one room).
const DUNGEON_TILE := 200.0
## How close, in 3D, both ends of two blocks' linked edges must be for the
## dungeon's stitching to pair them (round 778, READ: the float 5.0 at
## 0xe1b86c, compared in `FUN_0045ec80`; `_stitch_dungeon`).
const DUNGEON_STITCH_REACH := 5.0
## The stitched pairs (round 778, `_stitch_dungeon`): Vector2i(block, edge)
## -> Vector2i(neighbour block, its edge). Empty outside a dungeon.
var dungeon_links: Dictionary = {}
## How far past an unstitched linked edge the seam hand-off looks for the
## next room's floor (round 778, OURS: the widest seam gap MEASURED on the
## tomb's floors behind a linked edge is about 1 unit).
const DUNGEON_SEAM_REACH := 1.5

## The Godot Y rotation that turns an object the way the game turns it for a
## stored placement yaw (`.o`, `.o2` or `.nvm`), in the region's own un-mirrored
## coordinates -- the space World3D's terrain group and this class work in.
## It is the NEGATED yaw. Read from the client binary, not inferred:
##
##   * `MapLoader::FUN_0042b8b0` (JMX_Library\navmesh\MapLoader.cpp, "Load
##     Fail(NavMesh Obj)") builds every navmesh object from its placement
##     record: position from the record's words 1..3, and the float at record
##     +0x12 -- the yaw -- handed to `FUN_0043cda0`.
##   * `FUN_0043cda0` zeroes a 4x4 float matrix and writes m[0] = m[10] =
##     cos(yaw), m[2] = sin(yaw), m[8] = -sin(yaw), m[5] = m[15] = 1
##     (`0x43cded`..`0x43cdfb`; its two trig calls are the CRT's cos
##     `0xb44a10` and sin `0xb44b40`, told apart by their x87 fallbacks'
##     own `fcos` at `0xb44a7d` and `fsin` at `0xb44bad`).
##   * That matrix is a Direct3D row-vector matrix: the render-side callers
##     write the position into m[12..14] (`CImitationObj::vslot_027` at
##     `0x9c3d90`, `FUN_009cf600` at +0x30/+0x34/+0x38), so a vertex is placed
##     as `v * M + position`, and local +X goes to (cos, 0, sin), local +Z to
##     (-sin, 0, cos).
##
## Godot's `Basis(UP, a)` sends +X to (cos a, 0, -sin a) and +Z to
## (sin a, 0, cos a), so matching the game needs `a = -yaw`. The positive yaw
## this project used until round 506 turned every object that is not at 0 or
## 180 degrees the wrong way -- a 90-degree building faced 270. Measured
## against the navmesh's own data as well (`client/tools/check_object_yaw.gd`):
## the only object-to-object edge links in Jangan (bridge spans) close to a
## 1.48-unit mean gap under the negated yaw against 58.4 under the positive
## one, and footprint agreement with the cells that list each object is
## highest under it (99.3% against 97.2% over 57 regions).
static func godot_yaw(engine_yaw: float) -> float:
	return -engine_yaw

## Whether ZONE_TABLE was read: the walk itself stops at what is shut (NavWalk.stops).
static var knows_zones := false
const ZONE_TABLE := "navmesh\\objectstring.ifo"

## The zones of placed objects by region id << 16 | the object's number in it,
## from ZONE_TABLE (READ c:0x413ca0): `object 0 rx rz x y z yaw "NAME"`; an
## object of region 0xffff is none.
static func zones_of_table(bytes: PackedByteArray) -> Dictionary:
	var out := {}
	for line in bytes.get_string_from_ascii().split("\n"):
		var parts := line.split("\"")
		if parts.size() < 2:
			continue
		var id := parts[0].get_slice(" ", 0).hex_to_int()
		if id >> 16 != 0xffff:
			out[id] = parts[1].to_lower()
	return out

## The event zone of a mesh's event on an object of the zone `own` ("": none).
## READ: a name that ends in "_r" and a number is the zone's without that, the
## number its turn (c:0x412120, c:0x4121e0); any other event of a named object is
## that zone -- the fortresses' own gates only say "EVENT" -- and the rest go by
## their names (c:0x411f60). In lower case; internal/navmesh/zones.go is its twin.
static func zone_of(event: String, own: String) -> String:
	event = event.to_lower()
	var n := event.rstrip("0123456789")
	if n != event and n.length() > 2 and n.ends_with("_r"):
		return n.left(-2)
	return own if own != "" else event

## Places one real object's navigation mesh into region space. `position` and
## `yaw` are the real values a region's `.nvm` (or equivalently its `.o`, see
## this class's own doc comment) gives for that placement; the yaw is turned
## the game's way by `godot_yaw`.
static func place(
	collision: BmsReader.CollisionMesh, object_index: int, position: Vector3, yaw: float
) -> PlacedObject:
	var placed := PlacedObject.new()
	placed.object_index = object_index
	placed.at = position
	placed.cs = cos(yaw)
	placed.sn = sin(yaw)
	placed.normals.resize(collision.vertices.size())
	for i in collision.vertices.size():
		var turn := collision.vertices[i].flags * TAU / 256.0
		var nx := cos(turn)
		var nz := -sin(turn)
		placed.normals[i] = Vector2(nx * placed.cs - nz * placed.sn, nx * placed.sn + nz * placed.cs)
	var xform := Transform3D(Basis(Vector3.UP, godot_yaw(yaw)), position)
	placed.vertices.resize(collision.vertices.size())
	for i in range(collision.vertices.size()):
		var p: Vector3 = xform * collision.vertices[i].position
		placed.vertices[i] = p
		placed.bounds_min = Vector2(minf(placed.bounds_min.x, p.x), minf(placed.bounds_min.y, p.z))
		placed.bounds_max = Vector2(maxf(placed.bounds_max.x, p.x), maxf(placed.bounds_max.y, p.z))
	placed.cells.resize(collision.cells.size() * 3)
	for i in range(collision.cells.size()):
		var cell: BmsReader.CollisionCell = collision.cells[i]
		placed.cells[i * 3] = cell.a
		placed.cells[i * 3 + 1] = cell.b
		placed.cells[i * 3 + 2] = cell.c
		if cell.event != 0:
			placed.cell_events.resize(collision.cells.size())
			placed.cell_events[i] = cell.event
	for edge in BmsCollision.blocking_edges(collision):
		if edge.v0 >= placed.vertices.size() or edge.v1 >= placed.vertices.size():
			continue
		var a: Vector3 = placed.vertices[edge.v0]
		var b: Vector3 = placed.vertices[edge.v1]
		placed.blocking.append(Vector2(a.x, a.z))
		placed.blocking.append(Vector2(b.x, b.z))
	placed.cell_edges.resize(collision.cells.size())
	for c in range(collision.cells.size()):
		placed.cell_edges[c] = PackedInt32Array()
	for list_index in range(2):
		var list: Array[BmsReader.CollisionEdge] = collision.outline_edges if list_index == 0 else collision.internal_edges
		for edge in list:
			if edge.v0 >= placed.vertices.size() or edge.v1 >= placed.vertices.size():
				continue
			# Which cell is "from" decides what the directional bits mean, so
			# an edge that names no valid from-cell cannot be tested and is
			# left out rather than guessed at. Real data never does this: all
			# 62,120 outline edges name a real cell on their from side.
			var from_cell := edge.cell_from
			if from_cell == BmsReader.NO_CELL or from_cell * 3 + 2 >= placed.cells.size():
				from_cell = edge.cell_to
			if from_cell == BmsReader.NO_CELL or from_cell * 3 + 2 >= placed.cells.size():
				continue
			var a: Vector3 = placed.vertices[edge.v0]
			var b: Vector3 = placed.vertices[edge.v1]
			var ca: Vector3 = placed.vertices[placed.cells[from_cell * 3]]
			var cb: Vector3 = placed.vertices[placed.cells[from_cell * 3 + 1]]
			var cc: Vector3 = placed.vertices[placed.cells[from_cell * 3 + 2]]
			placed.edges.append(Vector2(a.x, a.z))
			placed.edges.append(Vector2(b.x, b.z))
			placed.edge_flags.append(edge.flags)
			placed.edge_v0.append(edge.v0)
			placed.edge_v1.append(edge.v1)
			placed.edge_outline.append(1 if list_index == 0 else 0)
			placed.edge_inside.append(Vector2((ca.x + cb.x + cc.x) / 3.0, (ca.z + cb.z + cc.z) / 3.0))
			var index := placed.edge_flags.size() - 1
			if edge.event != 0:
				placed.edge_events.resize(index + 1)
				placed.edge_events[index] = edge.event
			var raw_from := -1 if edge.cell_from == BmsReader.NO_CELL or edge.cell_from >= collision.cells.size() else edge.cell_from
			var raw_to := -1 if edge.cell_to == BmsReader.NO_CELL or edge.cell_to >= collision.cells.size() else edge.cell_to
			placed.edge_cell_from.append(raw_from)
			placed.edge_cell_to.append(raw_to)
			_slot_edge(placed, raw_from, index)
			if raw_to != raw_from:
				_slot_edge(placed, raw_to, index)
	placed.name_events(collision, "")
	for i in placed.edge_outline.size():
		placed.outline_count += placed.edge_outline[i]
	if placed.bounds_min.x <= placed.bounds_max.x:
		placed.file_cells()
	for name in collision.events:
		# The loader's own comparison: a five-character match against
		# "event" or "EVENT", nothing looser.
		if name == "event" or name == "EVENT":
			placed.terrain_collides = true
	return placed

## Appends an edge to a cell's slot list the way the loader does
## (`RTNavMeshObj::FUN_0045dcf0`: nothing for no cell, nothing past the
## fourth).
static func _slot_edge(placed: PlacedObject, cell: int, edge: int) -> void:
	if cell < 0:
		return
	var slots: PackedInt32Array = placed.cell_edges[cell]
	if slots.size() < CELL_EDGE_SLOTS_KEPT:
		slots.append(edge)
		placed.cell_edges[cell] = slots

## Builds a graph for one real region. `placed_objects` may be empty (terrain
## only) or hold any subset of the region's own objects.
static func build(
	parsed: NvmReader.ParsedRegion, placed_objects: Array[PlacedObject], id := -1
) -> NavGraph:
	var graph := NavGraph.new()
	graph.region = parsed
	graph.region_id = id
	graph._file_sides()
	var covered: Array[PlacedObject] = []
	for placed in placed_objects:
		graph.objects[placed.object_index] = placed
		if not _index_passage(placed).is_empty():
			placed.over_passage = true
		if placed.over_passage:
			covered.append(placed)
		if placed.bounds_min.x > placed.bounds_max.x:
			continue # placed from an empty mesh; nothing to index
		var col0 := clampi(int(floorf(placed.bounds_min.x / TILE_SIZE)), 0, NvmReader.TILE_MAP_SIDE - 1)
		var col1 := clampi(int(floorf(placed.bounds_max.x / TILE_SIZE)), 0, NvmReader.TILE_MAP_SIDE - 1)
		var row0 := clampi(int(floorf(placed.bounds_min.y / TILE_SIZE)), 0, NvmReader.TILE_MAP_SIDE - 1)
		var row1 := clampi(int(floorf(placed.bounds_max.y / TILE_SIZE)), 0, NvmReader.TILE_MAP_SIDE - 1)
		for row in range(row0, row1 + 1):
			for col in range(col0, col1 + 1):
				var key := row * NvmReader.TILE_MAP_SIDE + col
				if not graph._object_tiles.has(key):
					graph._object_tiles[key] = PackedInt32Array()
				var bucket: PackedInt32Array = graph._object_tiles[key]
				bucket.append(placed.object_index)
				graph._object_tiles[key] = bucket
	# Linked spans may live in separate meshes. An arrival on any part
	# needs the same height-aware placement as the covered span itself.
	while not covered.is_empty():
		var part: PlacedObject = covered.pop_back()
		if part.object_index < 0 or part.object_index >= parsed.objects.size():
			continue
		for edge in parsed.objects[part.object_index].linked_edges:
			var other: PlacedObject = graph.objects.get(edge.other_object_index)
			if other != null and not other.over_passage:
				other.over_passage = true
				covered.append(other)
	# The real client tests every edge it crosses; which list an edge lives in
	# does not decide whether it blocks (see NvmCollision), so both are walked.
	for edge in parsed.internal_edges:
		if NvmCollision.is_blocking(edge):
			graph.terrain_blocking.append(edge.line_min)
			graph.terrain_blocking.append(edge.line_max)
	for edge in parsed.global_edges:
		if NvmCollision.is_blocking(edge):
			graph.terrain_blocking.append(edge.line_min)
			graph.terrain_blocking.append(edge.line_max)
	return graph

## Builds a dungeon's graph (round 773): `placed` are the rooms (blocks),
## each placed from its `.bsr`'s navigation mesh at the block's position and
## yaw (DofReader.Block; the block transform READ in FUN_0043d220 is the same
## row-vector Y rotation `place` applies). Rooms join where a room's outline
## edge is crossed onto another room's surface at the mover's height (the
## seam hand-off below) -- the dungeon walk stitches flag-8 edges of
## neighbouring blocks (READ, FUN_0043ed30); the seam finds the same rooms
## without the stitching table.
##
## `neighbours` (round 778), by object index, is each block's list of the
## blocks its linked edges meet (DofReader.Block.neighbours, the navmesh's
## +0x108): with it every linked outline edge is stitched to its neighbour's
## edge as the client does (`_stitch_dungeon`), and crossing it hands the
## mover over to that edge's cell (`step_tracked`).
static func build_dungeon(placed_objects: Array[PlacedObject], neighbours: Dictionary = {}, id := -1, dof: DofReader.Dof = null) -> NavGraph:
	var graph := NavGraph.new()
	graph.region_id = id
	if dof != null:
		graph.cubes = dof.cubes
		graph.cubes_min = dof.aabb.position
	graph.region = NvmReader.ParsedRegion.new()
	graph.dungeon = true
	for placed in placed_objects:
		graph.objects[placed.object_index] = placed
		if placed.bounds_min.x > placed.bounds_max.x:
			continue
		var col0 := int(floorf(placed.bounds_min.x / DUNGEON_TILE))
		var col1 := int(floorf(placed.bounds_max.x / DUNGEON_TILE))
		var row0 := int(floorf(placed.bounds_min.y / DUNGEON_TILE))
		var row1 := int(floorf(placed.bounds_max.y / DUNGEON_TILE))
		for row in range(row0, row1 + 1):
			for col in range(col0, col1 + 1):
				var key := Vector2i(col, row)
				if not graph._object_tiles.has(key):
					graph._object_tiles[key] = PackedInt32Array()
				var bucket: PackedInt32Array = graph._object_tiles[key]
				bucket.append(placed.object_index)
				graph._object_tiles[key] = bucket
	if not neighbours.is_empty():
		graph._stitch_dungeon(neighbours)
	return graph

## The dungeon's edge stitching (round 778, READ `FUN_0043ed30`, called from
## the dungeon walk `CRTNavMeshDungeon::vslot_002` 0x43f390 the first time a
## block's linked edge is crossed): for each of a block's outline edges with
## flag 0x08, in edge order, the neighbour blocks (+0x108) in list order and
## each one's 0x08 edges in edge order; the first edge whose two ends, in
## dungeon space and in 3D, each lie within DUNGEON_STITCH_REACH of the
## first's ends (either way round, `FUN_0043e410` -> `FUN_0045ec80`: a
## distance, sqrt'd by `FUN_00b42de0`, against the float 5.0 at 0xe1b86c) is
## its partner, recorded as (neighbour block, neighbour edge). An edge with
## no partner is left out.
func _stitch_dungeon(neighbours: Dictionary) -> void:
	for oi in objects:
		var po: PlacedObject = objects[oi]
		var list: PackedInt32Array = neighbours.get(oi, PackedInt32Array())
		for e in po.edge_flags.size():
			if po.edge_outline[e] == 0 or (po.edge_flags[e] & EDGE_LINKED) == 0:
				continue
			var a0: Vector3 = po.vertices[po.edge_v0[e]]
			var a1: Vector3 = po.vertices[po.edge_v1[e]]
			var partner := Vector2i(-1, -1)
			for nb in list:
				if not objects.has(nb):
					continue
				var other: PlacedObject = objects[nb]
				for f in other.edge_flags.size():
					if other.edge_outline[f] == 0 or (other.edge_flags[f] & EDGE_LINKED) == 0:
						continue
					var b0: Vector3 = other.vertices[other.edge_v0[f]]
					var b1: Vector3 = other.vertices[other.edge_v1[f]]
					var same := a0.distance_to(b0) < DUNGEON_STITCH_REACH
					if not same and a0.distance_to(b1) >= DUNGEON_STITCH_REACH:
						continue
					if a1.distance_to(b1 if same else b0) < DUNGEON_STITCH_REACH:
						partner = Vector2i(nb, f)
						break
				if partner.x >= 0:
					break
			if partner.x >= 0:
				dungeon_links[Vector2i(oi, e)] = partner

## The real terrain cell covering a region-local point, or -1 outside the
## region. Uses the region's own 96x96 tile index -- the real file's own
## lookup structure.
func cell_index_at(x: float, z: float) -> int:
	if is_same(region, null) or region.tiles.is_empty():
		return -1
	var col := int(floorf(x / TILE_SIZE))
	var row := int(floorf(z / TILE_SIZE))
	if col < 0 or row < 0 or col >= NvmReader.TILE_MAP_SIDE or row >= NvmReader.TILE_MAP_SIDE:
		return -1
	var tile: NvmReader.Tile = region.tiles[row * NvmReader.TILE_MAP_SIDE + col]
	return tile.cell_index

## The real objects whose navigation meshes are candidates underfoot at a
## region-local point.
##
## The region's own cell object list comes first, because that is the real
## file's own answer. The footprint index then fills in what that list leaves
## out -- see `_object_tiles` for why it has to.
func objects_at(x: float, z: float) -> Array[int]:
	var out: Array[int] = []
	var seen := {}
	if dungeon:
		var dkey := Vector2i(int(floorf(x / DUNGEON_TILE)), int(floorf(z / DUNGEON_TILE)))
		if _object_tiles.has(dkey):
			for oi in (_object_tiles[dkey] as PackedInt32Array):
				out.append(oi)
		return out
	var ci := cell_index_at(x, z)
	if ci >= 0 and ci < region.cells.size():
		for oi in region.cells[ci].object_indices:
			if objects.has(oi) and not seen.has(oi):
				seen[oi] = true
				out.append(oi)
	var col := int(floorf(x / TILE_SIZE))
	var row := int(floorf(z / TILE_SIZE))
	if col < 0 or row < 0 or col >= NvmReader.TILE_MAP_SIDE or row >= NvmReader.TILE_MAP_SIDE:
		return out
	var key := row * NvmReader.TILE_MAP_SIDE + col
	if _object_tiles.has(key):
		for oi in (_object_tiles[key] as PackedInt32Array):
			if not seen.has(oi):
				seen[oi] = true
				out.append(oi)
	return out

## Every real surface a character could be standing on at a region-local
## point: the terrain, plus any real object cell covering it. Heights only.
func heights_at(x: float, z: float) -> PackedFloat32Array:
	var out := PackedFloat32Array()
	if not dungeon:
		out.append(NvmCollision.terrain_height(region, x, z))
	for oi in objects_at(x, z):
		var placed: PlacedObject = objects[oi]
		if x < placed.bounds_min.x or x > placed.bounds_max.x:
			continue
		if z < placed.bounds_min.y or z > placed.bounds_max.y:
			continue
		var i := 0
		while i + 2 <= placed.cells.size() - 1:
			var a: Vector3 = placed.vertices[placed.cells[i]]
			var b: Vector3 = placed.vertices[placed.cells[i + 1]]
			var c: Vector3 = placed.vertices[placed.cells[i + 2]]
			i += 3
			var h := _triangle_height(a, b, c, x, z)
			if not is_nan(h):
				out.append(h)
	return out

## Round 962, OURS. At Karakoram the road under the arch has open ends,
## a deck up to 25 above terrain and a second, walled walk 623 higher.
## A correction on the ramp can resolve to terrain and then the upper
## wall blocks the road in plan. Index just the lower through passages
## at field build time. A closed footprint or an isolated upper bridge
## is not a replacement for terrain.
const PASSAGE_REACH := 30.0
static func _index_passage(p: PlacedObject) -> PackedInt32Array:
	var result := PackedInt32Array()
	var doors := PackedInt32Array()
	var walls := PackedInt32Array()
	var pass_under := false
	for e in range(p.edge_flags.size()):
		if not p.edge_outline[e]:
			break
		var flags := p.edge_flags[e]
		if flags & EDGE_IGNORED_FROM_OUTSIDE:
			pass_under = true
			continue
		if flags & EDGE_BLOCKS_FROM_OUTSIDE:
			walls.append(e)
		elif not (flags & EDGE_BLOCKS_FROM_INSIDE):
			doors.append(e)
	# A bridge or fortress can have both a path underneath and open
	# approaches to its upper walk. Carry the actual footing on both.
	p.over_passage = pass_under
	if doors.size() < 2 or walls.is_empty():
		return result
	var seen := PackedByteArray()
	seen.resize(p.cell_edges.size())
	for door in doors:
		var first := maxi(p.edge_cell_from[door], p.edge_cell_to[door])
		if seen[first]:
			continue
		seen[first] = 1
		var cells := PackedInt32Array([first])
		var openings := 0
		var i := 0
		while i < cells.size():
			var cell := cells[i]
			i += 1
			for e in p.cell_edges[cell]:
				if p.edge_flags[e] & (EDGE_BLOCKS_FROM_INSIDE | EDGE_BLOCKS_FROM_OUTSIDE):
					continue
				if p.edge_outline[e]:
					if not (p.edge_flags[e] & EDGE_IGNORED_FROM_OUTSIDE):
						openings += 1
					continue
				var other := p.edge_cell_to[e] if p.edge_cell_from[e] == cell else p.edge_cell_from[e]
				if other >= 0 and not seen[other]:
					seen[other] = 1
					cells.append(other)
		if openings >= 2 and _under_wall(p, cells, walls):
			result.append_array(cells)
	return result

## Require a wall above the entire component so that a road winding
## up to its own parapet cannot qualify. A wall can span a narrow road
## off-centre: check both its midpoint and crossings of interior edges.
static func _under_wall(p: PlacedObject, cells: PackedInt32Array, walls: PackedInt32Array) -> bool:
	var vertices := p.vertices
	var indices := p.cells
	var high := -INF
	for c in cells:
		for k in range(3):
			high = maxf(high, vertices[indices[c * 3 + k]].y)
	for e in walls:
		var v := vertices[p.edge_v0[e]]
		var w := vertices[p.edge_v1[e]]
		if minf(v.y, w.y) <= high + PASSAGE_REACH:
			continue
		var mid := (v + w) * 0.5
		for c in cells:
			var i := c * 3
			if not is_nan(_triangle_height(vertices[indices[i]], vertices[indices[i + 1]], vertices[indices[i + 2]], mid.x, mid.z)):
				return true
			for j in p.cell_edges[c]:
				if p.edge_outline[j] or p.edge_cell_from[j] != c or p.edge_flags[j] & (EDGE_BLOCKS_FROM_INSIDE | EDGE_BLOCKS_FROM_OUTSIDE):
					continue
				if NavWalk.crosses(p.edges[2 * e], p.edges[2 * e + 1], p.edges[2 * j], p.edges[2 * j + 1]).x != INF:
					return true
	return false

## What a mover named at region-local (x, z) and height `reference_y` stands on
## (READ c:0x403dd0, the original's point resolve; round 1282, NavWalk.resolve):
## the terrain, or the object's cell under the point when its height is strictly
## nearer; in a dungeon the nearest floor, else no surface at `reference_y`.
func surface_at(x: float, z: float, reference_y: float) -> Surface:
	var out := Surface.new()
	var r := NavWalk.resolve(self, x, reference_y, z)
	out.height = r.y if r.known else (reference_y if dungeon else NvmCollision.terrain_height(region, x, z))
	out.object_index = r.object if r.known else ON_TERRAIN
	out.is_terrain = out.object_index == ON_TERRAIN
	return out

## The surface a point the server names is stood on when no walk leads there
## (World3D._ground_on_walk_surface): the one nearest its height (READ
## c:0x9e130e, the point resolve). OURS: its 0 is an arrival's that names none,
## and is taken for the ground's.
func correction_surface(x: float, z: float, server_y: float) -> Surface:
	if server_y == 0.0 and not dungeon:
		server_y = maxf(0.0, NvmCollision.terrain_height(region, x, z))
	return surface_at(x, z, server_y)

## Round 1191: how near a surface the server's height must be to be one the
## server's own walk stands on, not a guess (OURS).
const LEVEL_DISPUTE_FIT := 1.0

## Whether the server has the player on an object's surface at (x, z) while the
## player's own walk is on a level more than a step under it, which no walk of
## its own can put right.
func level_disputed(x: float, z: float, server_y: float, own: Vector3) -> bool:
	if dungeon or is_nan(own.x) or server_y - own.y <= SURFACE_REACH_UP:
		return false
	var there := surface_at(x, z, server_y)
	return not there.is_terrain and absf(there.height - server_y) <= LEVEL_DISPUTE_FIT

## Round 813: the normal of the ground a character stands on at region-local
## (x, y, z), the target of the original's slope tilt (world/slope_tilt.gd).
## READ: the character update (`GlobalDataManager::FUN_009d1d60`, 0x9d1d76..
## 0x9d1daa) asks the cell it is in (`+0x74`) through slot 4: a terrain cell
## (`CRTNavCellQuad::vslot_004`) answers NvmCollision.terrain_normal; an
## object's cell (`CRTNavCellTri::vslot_004` 0x45dee0) its triangle's face
## normal, (v1 - v0) x (v2 - v0) over the cell's three vertices in file order,
## normalised and never flipped (`FUN_0045c420`), turned by the object's
## placement (here already in its vertices, `place`); in a dungeon (the region
## id's 0x8000 bit, 0x9d1d89) straight up. OURS: the client tracks the cell; a
## body here is told by height -- of the terrain and every object cell over the
## point, the surface nearest `y` (the terrain on a tie).
func ground_normal_at(x: float, z: float, y: float) -> Vector3:
	if dungeon:
		return Vector3.UP
	var best_gap := absf(NvmCollision.terrain_height(region, x, z) - y)
	var tri := PackedVector3Array()
	for oi in objects_at(x, z):
		var placed: PlacedObject = objects[oi]
		if x < placed.bounds_min.x or x > placed.bounds_max.x:
			continue
		if z < placed.bounds_min.y or z > placed.bounds_max.y:
			continue
		var verts := placed.vertices
		var cells := placed.cells
		var last := cells.size() - 1
		var i := 0
		while i + 2 <= last:
			var a: Vector3 = verts[cells[i]]
			var b: Vector3 = verts[cells[i + 1]]
			var c: Vector3 = verts[cells[i + 2]]
			i += 3
			var h := _triangle_height(a, b, c, x, z)
			if not is_nan(h) and absf(h - y) < best_gap:
				best_gap = absf(h - y)
				tri = PackedVector3Array([a, b, c])
	if tri.is_empty():
		return NvmCollision.terrain_normal(region, x, z, y)
	var n := (tri[1] - tri[0]).cross(tri[2] - tri[0])
	return n.normalized() if n.length_squared() > 0.0 else Vector3.UP

## Convenience wrapper around surface_at.
func height_at(x: float, z: float, reference_y: float) -> float:
	return surface_at(x, z, reference_y).height

## The height something arriving from above comes to rest at: the highest
## walkable surface over this point, whatever it is.
##
## This is a different question from height_at, and conflating them is a
## real bug rather than a nicety. height_at answers "what is under me now",
## so it refuses a surface more than SURFACE_REACH_UP above the mover --
## correct for walking, since you cannot step up an arbitrary ledge. But
## someone being *placed* into the world has no current height to step from;
## they land on top.
##
## Measured in Jangan town: the octagonal plaza's deck sits **13.8** units
## above the terrain at local 985,1000, and SURFACE_REACH_UP is 12.0, so
## height_at rejected the deck by 1.8 units and every zone change into the
## town square put the player -- and later every NPC on it -- inside the
## plaza rather than on it.
##
## Deliberately not fixed by raising SURFACE_REACH_UP: that constant is a
## considered choice ("generous enough to step onto a stair tread, small
## enough not to teleport the player onto a bridge passing overhead"), and
## widening it to clear one measured plaza would be fitting a threshold to a
## single observation while making every overhead bridge a hazard.
##
## In a dungeon (round 773) there is no terrain, and floors stack: with a
## `reference_y` (the height the server or the record gives) the room cell
## nearest it, else the highest; where no room has a cell, `reference_y`, or
## 0 without one. Never NAN. In the field `reference_y` is not used.
func landing_height_at(x: float, z: float, reference_y: float = NAN) -> float:
	if dungeon:
		return _dungeon_height_at(x, z, reference_y)
	return _field_height_at(x, z, NAN)

## A planned leg that stays on one surface reads only that surface.
## A new arrival or missing plan resolves from the feet at a crossing.
func body_height_at(x: float, z: float, reference_y: float, on := UNKNOWN_FLOOR) -> float:
	if on == ON_TERRAIN and not dungeon:
		return NvmCollision.terrain_height(region, x, z)
	if on >= 0 and objects.has(on):
		var y := _surface_near(objects[on], x, z, reference_y)
		if not is_nan(y):
			return y
	if dungeon or is_nan(reference_y):
		return landing_height_at(x, z, reference_y)
	return _field_height_at(x, z, reference_y)

func _field_height_at(x: float, z: float, reference_y: float) -> float:
	var best := NvmCollision.terrain_height(region, x, z)
	for oi in objects_at(x, z):
		var placed: PlacedObject = objects[oi]
		if x < placed.bounds_min.x or x > placed.bounds_max.x:
			continue
		if z < placed.bounds_min.y or z > placed.bounds_max.y:
			continue
		# Round 757: the object's arrays read once, not three times a triangle
		# (each member read takes a reference on the shared array: slower alone,
		# and contended when HeightBatch runs this on several threads at once).
		var verts := placed.vertices
		var cells := placed.cells
		var last := cells.size() - 1
		var i := 0
		while i + 2 <= last:
			var a: Vector3 = verts[cells[i]]
			var b: Vector3 = verts[cells[i + 1]]
			var c: Vector3 = verts[cells[i + 2]]
			i += 3
			var h := _triangle_height(a, b, c, x, z)
			if is_nan(h):
				continue
			# Only an actual triangle overhead changes the point lookup.
			# Ordinary plazas and unreferenced landings keep the top deck.
			if placed.over_passage and not is_nan(reference_y):
				return surface_at(x, z, reference_y).height
			if h > best:
				best = h
	return best

## landing_height_at in a dungeon (see there).
func _dungeon_height_at(x: float, z: float, reference_y: float) -> float:
	var best := NAN
	for oi in objects_at(x, z):
		var placed: PlacedObject = objects[oi]
		if x < placed.bounds_min.x or x > placed.bounds_max.x:
			continue
		if z < placed.bounds_min.y or z > placed.bounds_max.y:
			continue
		var h := surface_height_of(placed, x, z) if is_nan(reference_y) else _surface_near(placed, x, z, reference_y)
		if is_nan(h):
			continue
		if is_nan(best) or (h > best if is_nan(reference_y) else absf(h - reference_y) < absf(best - reference_y)):
			best = h
	if is_nan(best):
		return 0.0 if is_nan(reference_y) else reference_y
	return best

## One step of the original's walk from `from` by `motion`, both region-local
## (round 1282, NavWalk: READ c:0x412660, the query every mover's tick asks
## with its frame's step). `standing_on` is what the mover stands on, or `rec`
## the record its last step left (StepResult.rec), which wins where it is still
## the mover's place. A step a wall stops ends at the stop; one the mesh refuses
## leaves the mover where it was; both are `blocked`, for both end a mover's
## movement in the client (READ c:0x9e0fe2, c:0x9e0fff). `careful` is the query's
## first flag: the own player and their own animals (READ c:0x9e0f45).
func step_tracked(from: Vector3, motion: Vector2, standing_on: int, rec: NavWalk.Rec = null, careful := true) -> StepResult:
	return _walked(from, motion, standing_on, rec, careful, false)

## A whole straight walk, in the steps the server takes it by (NavWalk.leg): to
## its end or the first wall.
func walk_to(from: Vector3, motion: Vector2, standing_on: int, rec: NavWalk.Rec = null, careful := true) -> StepResult:
	return _walked(from, motion, standing_on, rec, careful, true)

func _walked(from: Vector3, motion: Vector2, standing_on: int, rec: NavWalk.Rec, careful: bool, whole: bool) -> StepResult:
	var result := StepResult.new()
	result.graph = self
	var walk := NavWalk.new(NavWalk.loaded, self)
	var at := NavWalk.stand(self, rec, standing_on, from)
	if not at.known:
		if dungeon:
			# Off every floor there is no wall either (round 1042). A floor
			# close by takes the mover back (OURS).
			var near := _nearest_floor(from)
			if not near.is_empty():
				result.position = near[1]
				result.standing_on = near[0]
				result.entered = near[0]
				return result
		result.position = from + Vector3(motion.x, 0.0, motion.y)
		result.standing_on = ON_TERRAIN
		return result
	var to: NavWalk.Rec
	if whole:
		to = walk.leg(careful, at, at.x + motion.x, at.z + motion.y)
	else:
		to = walk.step(careful, at, at.x + motion.x, at.z + motion.y)
		if to.region != at.region:
			walk.gone = NavWalk.between(at.region, to.region)
	if walk.unloaded and walk.refused:
		# OURS: the region beyond is not loaded, and no wall of it is known.
		result.position = Vector3(at.x + motion.x, at.y, at.z + motion.y)
		result.standing_on = ON_TERRAIN
		return result
	result.position = Vector3(to.x + walk.gone.x, to.y, to.z + walk.gone.y)
	result.standing_on = to.object
	result.blocked = walk.blocked or walk.refused
	result.rec = to
	if to.region != at.region:
		result.graph = walk.graph_of(to.region)
	result.entered = walk.entered
	result.exited = walk.exited
	return result

## How far off a dungeon's floors a mover is still taken back (OURS).
const FLOOR_RESCUE := 12.0

## [room index, point] of the dungeon floor nearest `pos` within FLOOR_RESCUE
## in plan and a step in height, a hair inside its cell; [] with none.
func _nearest_floor(pos: Vector3) -> Array:
	var out: Array = []
	var best := FLOOR_RESCUE
	var p := Vector2(pos.x, pos.z)
	for oi in objects:
		var po: PlacedObject = objects[oi]
		if p.x < po.bounds_min.x - best or p.x > po.bounds_max.x + best or p.y < po.bounds_min.y - best or p.y > po.bounds_max.y + best:
			continue
		for i in range(0, po.cells.size() - 2, 3):
			var a: Vector3 = po.vertices[po.cells[i]]
			var b: Vector3 = po.vertices[po.cells[i + 1]]
			var c: Vector3 = po.vertices[po.cells[i + 2]]
			var q := _closest_in_triangle(Vector2(a.x, a.z), Vector2(b.x, b.z), Vector2(c.x, c.z), p)
			var d := q.distance_to(p)
			if d >= best:
				continue
			q += (Vector2(a.x + b.x + c.x, a.z + b.z + c.z) / 3.0 - q).limit_length(0.05)
			var h := _plane_height(a, b, c, q.x, q.y)
			if is_nan(h) or absf(h - pos.y) > SURFACE_REACH_UP:
				continue
			best = d
			out = [oi, Vector3(q.x, h, q.y)]
	return out

## Does moving from `from` to `to` (both region-local X/Z) run into a wall?
## `standing_on` is what the mover stands on, as `step_tracked` reports it.
## A move that merely steps onto or off an object is not blocked.
## `y`, the mover's height, picks the cell of an object it is on where parts
## of the object overlap in plan; without it the highest is taken.
func blocked(from: Vector2, to: Vector2, standing_on: int = ON_TERRAIN, y: float = NAN) -> bool:
	if is_nan(y):
		y = landing_height_at(from.x, from.y)
	return walk_to(Vector3(from.x, y, from.y), to - from, standing_on).blocked

## The point of triangle (a, b, c) nearest `p`, all in plan.
static func _closest_in_triangle(a: Vector2, b: Vector2, c: Vector2, p: Vector2) -> Vector2:
	if Geometry2D.point_is_inside_triangle(p, a, b, c):
		return p
	var best := Geometry2D.get_closest_point_to_segment(p, a, b)
	for q in [Geometry2D.get_closest_point_to_segment(p, b, c), Geometry2D.get_closest_point_to_segment(p, c, a)]:
		if (q as Vector2).distance_squared_to(p) < best.distance_squared_to(p):
			best = q
	return best

## The smallest barycentric coordinate of (x, z) in triangle (a, b, c) in
## plan view: positive inside, zero on an edge, negative outside.
static func _triangle_margin(a: Vector3, b: Vector3, c: Vector3, x: float, z: float) -> float:
	var v0x := c.x - a.x
	var v0z := c.z - a.z
	var v1x := b.x - a.x
	var v1z := b.z - a.z
	var den := v0x * v1z - v1x * v0z
	if absf(den) < 0.000001:
		return -INF
	var u := ((x - a.x) * v1z - v1x * (z - a.z)) / den
	var v := (v0x * (z - a.z) - (x - a.x) * v0z) / den
	return minf(minf(u, v), 1.0 - u - v)

static func _cell_centroid(placed: PlacedObject, cell: int) -> Vector2:
	var a: Vector3 = placed.vertices[placed.cells[cell * 3]]
	var b: Vector3 = placed.vertices[placed.cells[cell * 3 + 1]]
	var c: Vector3 = placed.vertices[placed.cells[cell * 3 + 2]]
	return Vector2((a.x + b.x + c.x) / 3.0, (a.z + b.z + c.z) / 3.0)

## The highest point of one placed object's own walkable surface at (x, z),
## or NAN where that object has no surface there.
static func surface_height_of(placed: PlacedObject, x: float, z: float) -> float:
	var best := NAN
	var i := 0
	while i + 2 <= placed.cells.size() - 1:
		var a: Vector3 = placed.vertices[placed.cells[i]]
		var b: Vector3 = placed.vertices[placed.cells[i + 1]]
		var c: Vector3 = placed.vertices[placed.cells[i + 2]]
		i += 3
		var h := _triangle_height(a, b, c, x, z)
		if is_nan(h):
			continue
		if is_nan(best) or h > best:
			best = h
	return best

## The height of the object's cell at (x, z) nearest to `reference_y` -- the
## floor a mover at that height is on, where an object stacks several -- or
## NAN where the object has no cell there.
static func _surface_near(placed: PlacedObject, x: float, z: float, reference_y: float) -> float:
	var best := NAN
	var cells := placed.cells
	var verts := placed.vertices
	var i := 0
	while i + 2 <= cells.size() - 1:
		var a: Vector3 = verts[cells[i]]
		var b: Vector3 = verts[cells[i + 1]]
		var c: Vector3 = verts[cells[i + 2]]
		i += 3
		var h := _triangle_height(a, b, c, x, z)
		if is_nan(h):
			continue
		if is_nan(best) or absf(h - reference_y) < absf(best - reference_y):
			best = h
	return best

## Height of the plane of triangle (a, b, c) at (x, z), wherever (x, z) is;
## NAN for a triangle that is a line in plan.
static func _plane_height(a: Vector3, b: Vector3, c: Vector3, x: float, z: float) -> float:
	var v0x := c.x - a.x
	var v0z := c.z - a.z
	var v1x := b.x - a.x
	var v1z := b.z - a.z
	var den := v0x * v1z - v1x * v0z
	if absf(den) < 0.000001:
		return NAN
	var u := ((x - a.x) * v1z - v1x * (z - a.z)) / den
	var v := (v0x * (z - a.z) - (x - a.x) * v0z) / den
	return a.y + u * (c.y - a.y) + v * (b.y - a.y)

## Height of the plane of triangle (a, b, c) at (x, z), or NAN when (x, z)
## lies outside the triangle in plan view.
static func _triangle_height(a: Vector3, b: Vector3, c: Vector3, x: float, z: float) -> float:
	var v0x := c.x - a.x
	var v0z := c.z - a.z
	var v1x := b.x - a.x
	var v1z := b.z - a.z
	var v2x := x - a.x
	var v2z := z - a.z
	var den := v0x * v1z - v1x * v0z
	if absf(den) < 0.000001:
		return NAN
	var u := (v2x * v1z - v1x * v2z) / den
	var v := (v0x * v2z - v2x * v0z) / den
	# A small tolerance so a point exactly on a shared edge belongs to a
	# triangle rather than falling between two of them.
	const EPS := 0.0001
	if u < -EPS or v < -EPS or u + v > 1.0 + EPS:
		return NAN
	return a.y + u * (c.y - a.y) + v * (b.y - a.y)
