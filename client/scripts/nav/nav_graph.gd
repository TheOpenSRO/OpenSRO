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
##   * On the terrain, the move is tested against the terrain's own blocking
##     edges and against the **outline** edges of the objects listed for the
##     cells it passes through. An outline edge with bit 0 set stops the
##     move; one with bit 0 clear lets the character *onto* the object, and
##     the height then comes from that object's cell. Edges with bit 4
##     (0x10) are not tested at all from outside: they are how a character
##     walks *under* a city wall's archway while the wall's own walkway stays
##     fenced (real `cj_s.bsr`: 121 walls, 21 such edges over its gates).
##   * On an object, **only that object's edges** are tested, and only as the
##     walk reaches them **cell by cell** (round 644, `_object_walk`): from the
##     cell the mover is in, that cell's own edges; its internal edges
##     directionally (value 1 blocks a mover on the edge's `cell_to` side,
##     value 2 one on its `cell_from` side), its outline edges as exits
##     (value 2 or 0x10 blocks leaving; anything else steps back onto the
##     terrain). An edge of another part of the same mesh -- a pier on the
##     canyon floor under a bridge deck -- is never met from the deck. Neither the terrain's walls nor any other object's apply
##     while standing on an object, unless the object's own navigation mesh
##     names an event called "event"/"EVENT" (the client's loader sets a
##     byte for exactly those two spellings at 0x449395/0x4495d9, and the
##     terrain walk reads it at 0x404c71): those 59 real objects are all
##     fortress-war structures, dungeon doors and arena pads.
##   * The client pushes the character 0.01 past a crossed edge and 0.01
##     short of a blocking one (the double at 0x00e1b820), and slides along
##     a wall instead of sticking to it.
##
## Measured over every object the object index names (2,043 with a
## navigation mesh, 62,120 outline edges, 90,018 internal ones): 81.1% of
## outline edges carry flag 3 (a wall from both sides), 11.5% flag 0x83, 5.3%
## flag 0 (a doorway: real `cj_weapon.bsr` has 3 of them against 31 walls,
## `cj_pal_indoor.bsr` 10 against 56), 0.9% flag 0x10 (an archway
## underpass). Internal edges are 94.2% flag 4 (open), 3.8% flag 7 (a railing
## across a walkable deck), and 25 in 90,018 are genuinely one-way.
##
## ## What this replaced, and why
##
## The previous model inferred "on an object" from height: whatever surface
## lay within SURFACE_REACH_UP above the mover was the ground, and an
## object's walls only applied to someone already on it. That is exactly how
## a player got trapped inside a building: walking into the footprint of a
## shop whose floor sits a few units up was allowed (its walls were not
## tested for a terrain mover), the floor was then within reach so the
## player was lifted onto it, and from then on the same walls -- now
## applicable -- refused every way out except a doorway they had never used.
## Round 162 measured the Alexandria case at exactly that shape: terrain at
## 863, a floor at 868.5, and a player standing inside. Crossing edges
## instead of inferring height cannot produce that state.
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
## while the real client tracks which cell the character is already in and
## never has to guess. Movement no longer uses it to decide what the mover
## is on (see `step_tracked`); it settles what to stand on after a
## teleport, a region change or a landing, and (round 644 review) how far
## the in-object walk's inferred start cell may be from the height the step
## began at (`_start_cells`).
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

## How far past a crossed edge, and short of a blocking one, the character is
## placed: the client's own value, a double at 0x00e1b820 that both the entry
## test and the in-object walk multiply an edge normal by.
const CONTACT_PUSH := 0.01

## How many edge events one frame's motion may pass through (a doorway, then
## a wall to slide along, then a second wall...). A project choice; the real
## client recurses without a bound. Eight covers any real frame at walking
## speed, and a corner two walls meet in is stopped rather than looped in.
const MAX_SUBSTEPS := 8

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

## How many cells one in-object walk may pass through before it gives up and
## ends the move where it is. The client bounds its recursion with a budget
## the caller passes in (`param_7[1]`, decremented per edge crossed); its
## value was not read. OURS: far more than any real frame crosses.
const MAX_CELL_STEPS := 512

## How far, in height, a cell under a point may be from the best cell there
## and still be at "the mover's own level" when the in-object walk has to
## infer which cell the mover is in (`_start_cells`). OURS, not read: the
## client carries its cell and never asks. Cells that share an edge or a
## vertex have the same height there, so at a point a hair from that edge or
## vertex they agree to a few thousandths; the parts of one mesh that overlap
## in plan are far further apart (a bridge deck 464 above its own pier, a
## storey over a floor).
const LEVEL_REACH := 1.0

## How far a terrain-wall stop is moved toward the centre of the cell the
## mover is in, at most: the double 0xb45de8 = 0.2 in the server's
## RTNavMeshTerrain::FUN_009c1050 (asm 0x9c1092 / 0x9c10ac) and 0xe1b850 = 0.2
## in the client's twin FUN_004472d0 (READ). The cell centre is the cell's
## +0x20/+0x24, (min + max) * 0.5, set by CRTNavCellQuad::vslot_010 (client
## 0x4476c0, server 0x9c1210; 0.5 at 0xe1b7d0 / 0xb45c50, READ). Used only by
## the no-slide walk (`step_tracked(..., false)`).
const TERRAIN_BLOCK_NUDGE := 0.2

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
	## Per cell, the edges (indices into `edge_flags`) the in-object walk
	## tests from it: every edge naming the cell, outline list first, in file
	## order, at most CELL_EDGE_SLOTS of them -- the loader's own slots (see
	## CELL_EDGE_SLOTS and `_object_walk`).
	var cell_edges: Array[PackedInt32Array] = []
	## The "event"/"EVENT" marker (see the class comment): the terrain and the
	## other objects keep blocking a mover who stands on this object.
	var terrain_collides: bool = false
	## Per cell, 1 where a walker gets to from the ground (`_entered_cells`);
	## empty when no outline edge lets one in.
	var entered: PackedByteArray = PackedByteArray()
	## A walk above an underpass. Only a body already up there takes it.
	var over_passage := false
	var bounds_min: Vector2 = Vector2.INF
	var bounds_max: Vector2 = -Vector2.INF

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
	## A no-slide walk's terrain-wall stop was refused by the cell's objects
	## and the mover put back at the walk's source point (see step_tracked).
	var cancelled: bool = false

var region: NvmReader.ParsedRegion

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

## Places one real object's navigation mesh into region space. `position` and
## `yaw` are the real values a region's `.nvm` (or equivalently its `.o`, see
## this class's own doc comment) gives for that placement; the yaw is turned
## the game's way by `godot_yaw`.
static func place(
	collision: BmsReader.CollisionMesh, object_index: int, position: Vector3, yaw: float
) -> PlacedObject:
	var placed := PlacedObject.new()
	placed.object_index = object_index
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
			var raw_from := -1 if edge.cell_from == BmsReader.NO_CELL or edge.cell_from >= collision.cells.size() else edge.cell_from
			var raw_to := -1 if edge.cell_to == BmsReader.NO_CELL or edge.cell_to >= collision.cells.size() else edge.cell_to
			placed.edge_cell_from.append(raw_from)
			placed.edge_cell_to.append(raw_to)
			_slot_edge(placed, raw_from, index)
			if raw_to != raw_from:
				_slot_edge(placed, raw_to, index)
	for name in collision.events:
		# The loader's own comparison: a five-character match against
		# "event" or "EVENT", nothing looser.
		if name == "event" or name == "EVENT":
			placed.terrain_collides = true
	placed.entered = _entered_cells(placed)
	return placed

## The cells joined, over edges that stop nobody, to an outline edge a walker
## on the ground steps onto the object by (round 1191; the server's
## navmesh.enteredCells).
static func _entered_cells(placed: PlacedObject) -> PackedByteArray:
	var into := PackedByteArray()
	var next := PackedInt32Array()
	var flags := placed.edge_flags
	var outline := placed.edge_outline
	for e in range(flags.size()):
		if outline[e] == 1 and (flags[e] & (EDGE_BLOCKS_FROM_OUTSIDE | EDGE_IGNORED_FROM_OUTSIDE)) == 0:
			if into.is_empty():
				into.resize(placed.cell_edges.size())
			for c in [placed.edge_cell_from[e], placed.edge_cell_to[e]]:
				if c >= 0 and into[c] == 0:
					into[c] = 1
					next.append(c)
	while not next.is_empty():
		var at := next[next.size() - 1]
		next.resize(next.size() - 1)
		for e in placed.cell_edges[at]:
			if outline[e] == 1 or (flags[e] & (EDGE_BLOCKS_FROM_INSIDE | EDGE_BLOCKS_FROM_OUTSIDE)) != 0:
				continue
			for c in [placed.edge_cell_from[e], placed.edge_cell_to[e]]:
				if c >= 0 and into[c] == 0:
					into[c] = 1
					next.append(c)
	return into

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
	parsed: NvmReader.ParsedRegion, placed_objects: Array[PlacedObject]
) -> NavGraph:
	var graph := NavGraph.new()
	graph.region = parsed
	var covered: Array[PlacedObject] = []
	for placed in placed_objects:
		graph.objects[placed.object_index] = placed
		var passages := _index_passage(placed)
		if not passages.is_empty():
			graph._passages[placed.object_index] = passages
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
static func build_dungeon(placed_objects: Array[PlacedObject], neighbours: Dictionary = {}) -> NavGraph:
	var graph := NavGraph.new()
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
					var same := a0.distance_to(b0) < DUNGEON_STITCH_REACH and a1.distance_to(b1) < DUNGEON_STITCH_REACH
					var crossed := a0.distance_to(b1) < DUNGEON_STITCH_REACH and a1.distance_to(b0) < DUNGEON_STITCH_REACH
					if same or crossed:
						partner = Vector2i(nb, f)
						break
				if partner.x >= 0:
					break
			if partner.x >= 0:
				dungeon_links[Vector2i(oi, e)] = partner

## The hand-off over a stitched edge (round 778, READ: the dungeon walk
## 0x43f390 takes the partner edge's cell, `CRTNavMeshObj::FUN_0044b270`
## with its slot 0 `CRTNavCellTri::FUN_0045ded0(0)`, and where the point
## lies outside one of that cell's three edges (`FUN_00447b30` == 2) moves it
## toward the cell's centre by at most 0.2 (`RTNavMeshObj::FUN_0045dc60`, the
## double 0.2 at 0xe1b850) -- the same nudge as TERRAIN_BLOCK_NUDGE). Returns
## [point: Vector2, height: float] in the partner's cell.
func _dungeon_hand_off(partner: Vector2i, p: Vector2) -> Array:
	var other: PlacedObject = objects[partner.x]
	var cell := other.edge_cell_from[partner.y]
	if cell < 0:
		cell = other.edge_cell_to[partner.y]
	var at := p
	if cell >= 0 and not _in_cell(other, cell, at):
		var centre := _cell_centroid(other, cell)
		var to_centre := centre - at
		if to_centre.length() > TERRAIN_BLOCK_NUDGE:
			to_centre = to_centre.normalized() * TERRAIN_BLOCK_NUDGE
		at += to_centre
		# Still outside: a seam wider than the nudge (MEASURED: 60 of B4's
		# 23,484 seam crossings). The mover goes to the cell's nearest point,
		# a hair toward its centre, so it stands on the room it was handed
		# to -- OURS; what the client's walk does next there is not read.
		if not _in_cell(other, cell, at):
			var a := other.vertices[other.cells[cell * 3]]
			var b := other.vertices[other.cells[cell * 3 + 1]]
			var c := other.vertices[other.cells[cell * 3 + 2]]
			var near := _closest_in_triangle(Vector2(a.x, a.z), Vector2(b.x, b.z), Vector2(c.x, c.z), at)
			at = near + (centre - near).normalized() * minf(CONTACT_PUSH, near.distance_to(centre))
	var h := NAN
	if cell >= 0:
		h = _plane_height(other.vertices[other.cells[cell * 3]], other.vertices[other.cells[cell * 3 + 1]], other.vertices[other.cells[cell * 3 + 2]], at.x, at.y)
	return [at, h]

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
var _passages: Dictionary = {} # object index -> lower cells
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
				if _segment_hit(p.edges[2 * e], p.edges[2 * e + 1], p.edges[2 * j], p.edges[2 * j + 1]) != null:
					return true
	return false

## Recover a terrain footing only. Keep the nearest real floor, including
## the upper walk, when one is already known. Never lift to a high span.
func _passage_at(x: float, z: float, y: float, ground: float) -> Surface:
	if absf(y - ground) > SURFACE_REACH_UP:
		return null
	var best: Surface = null
	for oi in _passages:
		var p: PlacedObject = objects[oi]
		if x < p.bounds_min.x or x > p.bounds_max.x or z < p.bounds_min.y or z > p.bounds_max.y:
			continue
		for c in _passages[oi]:
			var i: int = int(c) * 3
			var a := p.vertices[p.cells[i]]
			var b := p.vertices[p.cells[i + 1]]
			var d := p.vertices[p.cells[i + 2]]
			# No barycentric slack across a side wall (round 857).
			if _triangle_margin(a, b, d, x, z) < 0.0:
				continue
			var h := _plane_height(a, b, d, x, z)
			if is_nan(h) or h < ground or h > ground + PASSAGE_REACH:
				continue
			if is_same(best, null) or h < best.height:
				best = Surface.new()
				best.height = h
				best.is_terrain = false
				best.object_index = oi
	return best

## The real surface underfoot at a region-local point, choosing between them
## the way a character standing at `reference_y` would: in the field the
## surface nearest that height (round 857, below), never one more than
## SURFACE_REACH_UP above it, so a real bridge passing overhead is not
## mistaken for the ground. The one field exception is a low through
## passage beneath a wall (round 962, _passage_at).
##
## This is a point query for settling what a *placed* character stands on
## (after a teleport, a landing or a region change); a walking character's
## footing is tracked by `step_tracked` instead, which is what the real
## client does and what keeps a wall a wall.
##
## Round 857, the field (READ c:0x403dd0, CRTNavMeshTerrain::vslot_003, the
## point resolve CRegionManagerBody slot 11 runs for a placement): the terrain
## first, then an object cell under the point only when its height is
## STRICTLY nearer `reference_y` than the best so far (the fabs compare at
## c:0x403e8c..0x403eaf). A mover at the ground's height over a footprint
## buried under it (Tarim's rocks: cells 9 under the ground, every outline
## edge 0x03) stays on the ground; one at a deck's height is on the deck.
## Before, the first object cell found replaced the terrain however far below
## it lay, and a wall stop 0.01 outside such a footprint (inside a long cell's
## 0.0001 barycentric tolerance) settled the mover on it after a correction:
## every way out blocked (0x02). OURS kept: a surface more than
## SURFACE_REACH_UP above `reference_y` is not stood on. A dungeon keeps the
## highest room surface in reach (its own resolve is not read).
##
## OURS, round 1191: where the terrain is nearest but a cell a walker enters
## from the ground (`PlacedObject.entered`) lies within SURFACE_REACH_UP of it,
## that cell is stood on. A bridge's end runs a little way under or over its road:
## whoever walks there has crossed the deck's outline and is on the deck, but
## one settled there by height was on the terrain, met no outline any more and
## walked down the bank under the bridge (Hotan's east gate).
## A spawn or a drop has no step to climb. Keep any matched object or
## passage, but let bare terrain catch it even if its height was too low.
func surface_at(x: float, z: float, reference_y: float, placement := false) -> Surface:
	var best := Surface.new()
	# A dungeon has no terrain: off every room the height stays the mover's.
	best.height = reference_y if dungeon else NvmCollision.terrain_height(region, x, z)
	best.is_terrain = true
	best.object_index = ON_TERRAIN
	var found := false
	var gap := absf(best.height - reference_y)
	var ground := best.height
	var lip := 0.0
	var lip_step := SURFACE_REACH_UP
	var lip_object := ON_TERRAIN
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
			if is_nan(h):
				continue
			if h > reference_y + SURFACE_REACH_UP:
				continue
			if not dungeon and absf(h - ground) <= lip_step \
					and not placed.entered.is_empty() and placed.entered[int(i / 3.0) - 1] == 1:
				lip = h
				lip_step = absf(h - ground)
				lip_object = oi
			if dungeon:
				if found and h <= best.height:
					continue
			elif absf(h - reference_y) >= gap:
				continue
			found = true
			gap = absf(h - reference_y)
			best.height = h
			best.is_terrain = false
			best.object_index = oi
	if not found and not _passages.is_empty():
		var passage := _passage_at(x, z, reference_y, best.height)
		if passage:
			return passage
	if not found and lip_object != ON_TERRAIN:
		best.height = lip
		best.is_terrain = false
		best.object_index = lip_object
		return best
	if not placement and not found and not dungeon and best.height > reference_y + SURFACE_REACH_UP:
		# Terrain itself is out of reach above; nothing sensible to stand on.
		best.height = minf(best.height, reference_y)
	return best

## Round 822: how far, in plan, a point the server names for this player may
## lie from where the player's own walk has it and still be stood on at the
## walk's height rather than the server's (`correction_surface`). A project
## choice, OURS: wider than the server's free claim slack (9) and a second or
## so of a horse's run of latency, which is where a stop, a wall end or a
## refused claim lands; well short of a teleport or a return.
const CORRECTION_OWN_REACH := 50.0

## Round 822: the surface a point the server names for this player is stood on
## -- its 0xB023 (a correction, an arrow stop, a wall that ended its leg), at
## region-local (x, z) with the server's height `server_y`. Near the player's
## own position `own` (CORRECTION_OWN_REACH in plan) the reference is the
## player's own height: the server's is a guess where it has no walk to take
## it from (a heading run keeps its start's height), and the highest surface
## within SURFACE_REACH_UP of a guess more than that under a deck is the
## ground under the bridge (MEASURED round 822 on Jangan's west bridge, region
## 97/165: deck 82-107 over a river bed at 6-57). Farther, the server's
## height. A reference under the terrain (an arrival's 0) is measured from the
## terrain, as before. `own` NAN in x: no own position, the server's height.
func correction_surface(x: float, z: float, server_y: float, own: Vector3) -> Surface:
	var ref := server_y
	if not is_nan(own.x) and Vector2(x - own.x, z - own.z).length() <= CORRECTION_OWN_REACH:
		ref = own.y
	ref = maxf(ref, NvmCollision.terrain_height(region, x, z))
	return surface_at(x, z, ref)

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
				return surface_at(x, z, reference_y, true).height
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

## Advances a position on the graph by one horizontal motion without a
## tracked footing: what the mover stands on is settled first by height
## (`surface_at`), then `step_tracked` does the walk. For callers that have no
## state to carry -- tests, one-off probes. A character that keeps walking
## should carry `StepResult.standing_on` from frame to frame instead, because
## inferring footing from height is exactly what let a wall be walked
## through (see the class comment).
func step(from: Vector3, motion: Vector2) -> Vector3:
	var on := surface_at(from.x, from.z, from.y).object_index
	return step_tracked(from, motion, on).position

## Advances a position on the graph by one horizontal motion, the way the real
## client moves a character: the move is walked edge by edge, an outline edge
## crossed lets the character onto or off an object, a blocking edge stops
## the move and the remainder slides along it, and the height then comes
## from whatever real cell is underfoot.
##
## `from` and the result are region-local; `motion` is a region-local X/Z
## displacement, already scaled by the frame's own delta; `standing_on` is
## what the character stands on now, ON_TERRAIN or an object index, as the
## previous step reported it (or `surface_at` settled it after a teleport).
##
## `slide` false stops the move at the first blocking edge instead of sliding
## along it: the server's navmesh walk for a skill's move (Ghost Walk's
## FUN_005862e0 -> CRegionManagerBody::vslot_012 0x98b300, whose loop breaks
## on the walk's blocked bit; round 616-618 integration and its review). What
## the stop is depends on the wall, READ in the terrain walk's block branch
## (server 0x9a0c7e..0x9a0cf8, client 0x4047a0 with FUN_004472d0 and
## FUN_004045f0):
## - a TERRAIN wall: the crossing point, moved toward the centre of the cell
##   the mover is in by at most TERRAIN_BLOCK_NUDGE (FUN_009c1050). Then
##   FUN_009a05a0 tests the move from where the walk entered that cell (the
##   walk's source point: its start, the last cell boundary it crossed, or
##   the last object it stepped on or off -- vslot_012 starts a new walk
##   there) to that stop against every object the cell lists (FUN_009a0030,
##   the object entry test); if any is met, the destination is the source
##   point -- no move in that cell. That "met" means crossing an outline edge
##   not marked 0x10, as the terrain mover's entry test here reads it, is
##   INFERRED.
## - an OBJECT wall: CONTACT_PUSH short along the move, as before (the object
##   walks were not re-read for this).
## `StepResult.cancelled` says the terrain check sent the mover back.
func step_tracked(from: Vector3, motion: Vector2, standing_on: int, slide: bool = true) -> StepResult:
	var result := StepResult.new()
	var pos := from
	var on := standing_on
	# A footing that no longer exists under the mover -- a stale index after a
	# region change, or a surface walked off through a gap in its outline --
	# is the terrain.
	var floor_y := NAN
	if on != ON_TERRAIN:
		if objects.has(on):
			floor_y = _surface_near(objects[on], pos.x, pos.z, pos.y)
		if is_nan(floor_y):
			on = ON_TERRAIN
	# A correction may leave a terrain footing, or a recovered index
	# with the old terrain height. The cell walk needs both together.
	if not _passages.is_empty() and (on == ON_TERRAIN or (_passages.has(on) and absf(floor_y - pos.y) > SURFACE_REACH_UP)):
		var passage := _passage_at(pos.x, pos.z, pos.y, NvmCollision.terrain_height(region, pos.x, pos.z))
		if passage != null and (on == ON_TERRAIN or on == passage.object_index):
			on = passage.object_index
			pos.y = passage.height
	# In a dungeon there is no terrain to be on: the room under the mover at
	# its height (round 773).
	if dungeon and on == ON_TERRAIN:
		on = surface_at(pos.x, pos.z, pos.y).object_index
		if on == ON_TERRAIN:
			# Off every floor there is no wall either, and the mover walked
			# where it liked outside the map (round 1042). A floor close by
			# takes it back (OURS).
			var floor_near := _nearest_floor(pos)
			if not floor_near.is_empty():
				result.position = floor_near[1]
				result.standing_on = floor_near[0]
				result.entered = floor_near[0]
				return result
	var remaining := motion
	# Where the current walk began, for the no-slide terrain-wall rule: the
	# start, then each object entered or left.
	var source := Vector2(pos.x, pos.z)
	for _sub in range(MAX_SUBSTEPS):
		if remaining.length_squared() <= 1.0e-10:
			break
		var from2 := Vector2(pos.x, pos.z)
		var to2 := from2 + remaining
		var hit := _first_event(from2, to2, on, pos.y)
		if hit.is_empty():
			pos.x = to2.x
			pos.z = to2.y
			remaining = Vector2.ZERO
			break
		var length := remaining.length()
		var dir := remaining / length
		var contact: Vector2 = hit["point"]
		match String(hit["kind"]):
			"enter":
				var oi: int = hit["object"]
				var placed: PlacedObject = objects[oi]
				var landed := contact + dir * CONTACT_PUSH
				pos.x = landed.x
				pos.z = landed.y
				# The height of the cell just entered, chosen nearest the
				# mover's own height so a stacked floor is entered at the
				# level walked in from; the crossed edge's own height at the
				# crossing when the push lands a hair outside every cell of
				# that level -- outside every cell, or over only a part of
				# the mesh at another height (a deck's end over its pier),
				# which would otherwise drop the mover onto that part.
				var edge_h := _edge_height_at(placed, hit["edge"], contact)
				var h := _surface_near(placed, pos.x, pos.z, pos.y)
				if is_nan(h) or absf(h - edge_h) > LEVEL_REACH:
					h = edge_h
				pos.y = h
				on = oi
				result.entered = oi
				source = landed
				remaining = _onward(to2 - landed, dir)
			"exit":
				var left: int = on
				var landed := contact + dir * CONTACT_PUSH
				pos.x = landed.x
				pos.z = landed.y
				on = ON_TERRAIN
				result.exited = left
				# Stepping off one object straight onto another whose edge
				# lies along the same line -- a stair's head against a deck,
				# one bridge span against the next -- crosses both edges at
				# once, and the push lands past the second one unseen. Hand
				# the footing over when a surface at the mover's own height
				# is right there.
				# A dungeon's stitched edge hands the mover to its partner's
				# cell (round 778, `_dungeon_hand_off`), however the two
				# rooms' outlines are split or how far apart they lie
				# (MEASURED, tools/dungeon_wall_census.gd: B3's seams leave
				# gaps of 0.02-0.06, some up to 1 unit, that the 0.01 push
				# never crossed -- the invisible walls of round 778).
				var partner: Vector2i = dungeon_links.get(Vector2i(left, int(hit["edge"])), Vector2i(-1, -1))
				if dungeon and partner.x >= 0 and objects.has(partner.x):
					var handed: Array = _dungeon_hand_off(partner, landed)
					var at: Vector2 = handed[0]
					pos.x = at.x
					pos.z = at.y
					if not is_nan(float(handed[1])):
						pos.y = float(handed[1])
					on = partner.x
					result.entered = partner.x
					source = at
					remaining = _onward(to2 - landed, dir)
					continue
				var reach := _seam_object_at(pos.x, pos.z, pos.y, left)
				if dungeon and reach == ON_TERRAIN and ((objects[left] as PlacedObject).edge_flags[int(hit["edge"])] & EDGE_LINKED) != 0:
					# A linked edge the stitching found no partner for -- the
					# neighbour's outline split differently, no pair of ends
					# within DUNGEON_STITCH_REACH (MEASURED: 8 of B3's 1,106
					# linked edges, 26 of B4's 1,154). The floor beyond, a
					# little further on along the move, takes the mover --
					# OURS: the client's walk with no partner is not read.
					var probe := 0.05
					while probe <= DUNGEON_SEAM_REACH and reach == ON_TERRAIN:
						var ahead := contact + dir * probe
						reach = _seam_object_at(ahead.x, ahead.y, pos.y, left)
						if reach != ON_TERRAIN:
							landed = ahead
							pos.x = ahead.x
							pos.z = ahead.y
						probe += 0.05
				if dungeon and reach == ON_TERRAIN:
					# No room beyond this outline: in a dungeon that is the
					# edge of the world, so a wall (OURS, round 773 -- the
					# dungeon walk's own exit rule, 0x43f390, is not read).
					on = left
					result.exited = -1
					result.blocked = true
					var stop_at := from2 + dir * maxf(from2.distance_to(contact) - CONTACT_PUSH, 0.0)
					pos.x = stop_at.x
					pos.z = stop_at.y
					if not slide:
						remaining = Vector2.ZERO
						break
					var wa: Vector2 = hit["a"]
					var wb: Vector2 = hit["b"]
					var walong := (wb - wa).normalized()
					remaining = walong * (to2 - stop_at).dot(walong)
					if remaining.length() < 1.0e-4:
						remaining = Vector2.ZERO
						break
				else:
					if reach != ON_TERRAIN:
						on = reach
						result.entered = reach
						pos.y = _surface_near(objects[reach], pos.x, pos.z, pos.y)
					else:
						pos.y = NvmCollision.terrain_height(region, pos.x, pos.z)
					source = landed
					remaining = _onward(to2 - landed, dir)
			"block":
				result.blocked = true
				var short := maxf(from2.distance_to(contact) - CONTACT_PUSH, 0.0)
				var stopped := from2 + dir * short
				pos.x = stopped.x
				pos.z = stopped.y
				if not slide:
					if int(hit["object"]) == ON_TERRAIN and on == ON_TERRAIN:
						var stop: Array = _terrain_block_stop(source, contact, dir)
						pos.x = (stop[0] as Vector2).x
						pos.z = (stop[0] as Vector2).y
						result.cancelled = bool(stop[1])
					remaining = Vector2.ZERO
					break
				# Slide: what is left of the move, projected along the wall,
				# so a wall is followed rather than becoming flypaper.
				var a: Vector2 = hit["a"]
				var b: Vector2 = hit["b"]
				var along := (b - a).normalized()
				var rest := to2 - stopped
				remaining = along * rest.dot(along)
				if remaining.length() < 1.0e-4:
					remaining = Vector2.ZERO
					break
	# The height comes from whatever real cell is underfoot.
	if on != ON_TERRAIN:
		var h := _surface_near(objects[on], pos.x, pos.z, pos.y)
		if is_nan(h):
			on = ON_TERRAIN
		else:
			pos.y = h
	if on == ON_TERRAIN and not dungeon:
		pos.y = NvmCollision.terrain_height(region, pos.x, pos.z)
	result.position = pos
	result.standing_on = on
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

## The no-slide stop at a terrain wall met at `contact` by a walk from
## `source` along `dir` (see step_tracked): the contact moved toward the cell
## centre by at most TERRAIN_BLOCK_NUDGE, or the point the walk entered the
## cell when the move there meets one of the cell's objects. Returns
## [stop: Vector2, cancelled: bool].
func _terrain_block_stop(source: Vector2, contact: Vector2, dir: Vector2) -> Array:
	var k := cell_index_at(contact.x - dir.x * 0.001, contact.y - dir.y * 0.001)
	if k < 0 or k >= region.cells.size():
		return [contact - dir * CONTACT_PUSH, false]
	var cell: NvmReader.Cell = region.cells[k]
	var toward := (cell.rect_min + cell.rect_max) * 0.5 - contact
	var stop := contact + (toward if toward.length() <= TERRAIN_BLOCK_NUDGE else toward.normalized() * TERRAIN_BLOCK_NUDGE)
	var entry := _terrain_block_source(source, contact, dir)
	for oi in cell.object_indices:
		if _meets_outline(oi, entry, stop):
			return [entry, true]
	return [stop, false]

## Where a walk from `source` to `contact` entered the terrain cell holding
## the point just before `contact`: `source` itself when it is in that cell,
## else the crossing of the cell's rectangle on the way.
func _terrain_block_source(source: Vector2, contact: Vector2, dir: Vector2) -> Vector2:
	var k := cell_index_at(contact.x - dir.x * 0.001, contact.y - dir.y * 0.001)
	if k < 0 or k >= region.cells.size():
		return source
	var cell: NvmReader.Cell = region.cells[k]
	var lo := cell.rect_min
	var hi := cell.rect_max
	if source.x >= lo.x and source.x <= hi.x and source.y >= lo.y and source.y <= hi.y:
		return source
	# The largest entering parameter over the two slabs.
	var d := contact - source
	var t_in := 0.0
	for axis in 2:
		var s0: float = source[axis]
		var dd: float = d[axis]
		if absf(dd) < 1.0e-9:
			continue
		var t1: float = (lo[axis] - s0) / dd
		var t2: float = (hi[axis] - s0) / dd
		t_in = maxf(t_in, minf(t1, t2))
	return source + d * clampf(t_in, 0.0, 1.0)

## Does the segment a -> b cross an outline edge of object `oi` that the
## terrain mover's entry test would meet (not marked to be passed beneath)?
func _meets_outline(oi: int, a: Vector2, b: Vector2) -> bool:
	if not objects.has(oi):
		return false
	var placed: PlacedObject = objects[oi]
	var e := 0
	while e < placed.edge_flags.size():
		if placed.edge_outline[e] != 0 and (placed.edge_flags[e] & EDGE_IGNORED_FROM_OUTSIDE) == 0:
			if _segment_hit(a, b, placed.edges[e * 2], placed.edges[e * 2 + 1]) != null:
				return true
		e += 1
	return false

## Does moving from `from` to `to` (both region-local X/Z) run into a wall?
## `standing_on` is what the mover stands on, as `step_tracked` reports it.
## A move that merely steps onto or off an object is not blocked.
## `y`, the mover's height, picks the cell of an object it is on where parts
## of the object overlap in plan; without it the highest is taken.
func blocked(from: Vector2, to: Vector2, standing_on: int = ON_TERRAIN, y: float = NAN) -> bool:
	var hit := _first_event(from, to, standing_on, y)
	return not hit.is_empty() and String(hit["kind"]) == "block"

## The first thing along the move that changes it: the nearest wall, doorway
## or exit edge, as {kind, point, a, b, object, edge}, or {} when the move is
## clear. `kind` is "block", "enter" or "exit".
##
## A mover on the terrain (or on an object that keeps terrain collision)
## meets the terrain's blocking edges and the outline edges of every object
## the move passes; a mover on an object meets the edges of the cells its
## walk crosses (`_object_walk`), starting from the cell nearest `from_y`.
func _first_event(from: Vector2, to: Vector2, standing_on: int, from_y: float = NAN) -> Dictionary:
	var best := {}
	var best_d := INF
	var on_object := standing_on != ON_TERRAIN and objects.has(standing_on)
	var test_world := not on_object or (objects[standing_on] as PlacedObject).terrain_collides
	if test_world:
		var t := _first_crossing(terrain_blocking, from, to)
		if t >= 0:
			var p: Vector2 = terrain_blocking[t]
			var q: Vector2 = terrain_blocking[t + 1]
			var hit: Variant = Geometry2D.segment_intersects_segment(from, to, p, q)
			if hit != null:
				var d: float = from.distance_squared_to(hit)
				if d < best_d:
					best_d = d
					best = {"kind": "block", "point": hit, "a": p, "b": q, "object": ON_TERRAIN, "edge": t / 2}
		for oi in _candidate_objects(from, to):
			if oi == standing_on or not objects.has(oi):
				continue
			var placed: PlacedObject = objects[oi]
			if maxf(from.x, to.x) < placed.bounds_min.x or minf(from.x, to.x) > placed.bounds_max.x:
				continue
			if maxf(from.y, to.y) < placed.bounds_min.y or minf(from.y, to.y) > placed.bounds_max.y:
				continue
			var e := 0
			while e < placed.edge_flags.size():
				var flags := placed.edge_flags[e]
				# The entry test walks only outline edges, and skips those
				# marked to be passed beneath.
				if placed.edge_outline[e] == 0 or (flags & EDGE_IGNORED_FROM_OUTSIDE) != 0:
					e += 1
					continue
				var a: Vector2 = placed.edges[e * 2]
				var b: Vector2 = placed.edges[e * 2 + 1]
				var hit: Variant = _segment_hit(from, to, a, b)
				if hit != null:
					var d: float = from.distance_squared_to(hit)
					if d < best_d:
						if _on_from_side(a, b, from, placed.edge_inside[e]):
							# Already inside the outline, on the terrain, and
							# walking out. The client's entry test does not
							# distinguish sides and would refuse a wall from
							# within too; letting the mover out is this
							# project's choice, because the only ways into
							# that state -- a teleport, a gap in an outline --
							# are not the player's doing, and refusing turns
							# each into a trap.
							pass
						elif (flags & EDGE_BLOCKS_FROM_OUTSIDE) != 0:
							best_d = d
							best = {"kind": "block", "point": hit, "a": a, "b": b, "object": oi, "edge": e}
						else:
							best_d = d
							best = {"kind": "enter", "point": hit, "a": a, "b": b, "object": oi, "edge": e}
				e += 1
	if on_object:
		var hit := _object_walk(standing_on, from, to, from_y)
		if not hit.is_empty():
			var d: float = from.distance_squared_to(hit["point"])
			if d < best_d:
				best_d = d
				best = hit
	return best

## The client's in-object walk (`CRTNavMeshObj::FUN_0044add0`, READ round
## 644) for a mover on object `oi` moving from `from` to `to` at height
## `from_y`: the first wall or exit met, as `_first_event` reports it, or {}
## when the move ends on the object.
##
## The walk goes **cell to cell**. From the cell the mover is in it tests
## only that cell's own edge slots (CELL_EDGE_SLOTS), less the edge it came
## in by; an internal edge crossed hands the move to the cell on its other
## side unless the edge's direction bits stop it (value 2 against a mover in
## its `cell_from`, value 1 against one in its `cell_to`); an outline edge
## crossed is a wall when it carries 0x02 or 0x10 and an exit otherwise.
## Nothing else of the object is tested. (The client's walk tests 0x02/0x10
## only when its `param_6` is non-zero, `if (param_6 != 0 && (flags & 0x12))`;
## READ, round 644 review: every walk the client makes passes 1 there --
## the nine `CRegionManagerBody::vslot_012` calls through the region manager
## at 0x111a02c all push 1 as its second argument, which reaches
## `CRTNavMeshObj::vslot_002` as `param_3` through the terrain walk 0x4047a0,
## the per-instance test 0x404060 and the dungeon walk 0x43f390, and the
## no-slide stop FUN_004045f0 pushes 1 itself. So a cell with no open
## outline edge within its reach is a cell a player cannot walk out of.)
## Until round 644 this tested every edge of the object in plan view, whatever cell it bounded: a bridge deck
## met the outline of its own piers on the canyon floor 460 units below and
## stopped the player half-way across (Black Robber Den; 73 objects and 86
## map placements carry such edges, `tools/nav_phantom_census.gd`).
##
## Which cell the mover is in is not carried from step to step here, unlike
## the client, which keeps a cell pointer in the position (`vslot_002`
## 0x44b500 reads `*param_4`): it is the cell under the point whose height is
## nearest the mover's, among the cells at the mover's own level
## (`_start_cells`) -- OURS, and the same choice `_surface_near` makes for the
## height. A candidate edge must also be one the
## move leaves the current cell through (the cell's centroid on the far
## side), so a move through a vertex shared by several cells cannot bounce
## between them -- OURS; the client's segment test (`FUN_00447b30`) has no such
## guard and relies on its recursion budget.
func _object_walk(oi: int, from: Vector2, to: Vector2, from_y: float) -> Dictionary:
	var placed: PlacedObject = objects[oi]
	if (to - from).length_squared() <= 0.0:
		return {}
	var starts := _start_cells(placed, from, from_y)
	if starts.is_empty():
		return {} # an object with no cells at all; nothing to walk
	# The cell the mover is in is inferred, and a point a hair from an edge or
	# vertex counts as under a cell within _triangle_height's tolerance -- on
	# either side of it. A walk from a point a hair OUTSIDE its cell's sealed
	# outline edge crosses nothing and walks straight on out. MEASURED (round
	# 644 review, `walk_probe --sweep=400` with this guard removed): on real
	# 97/168 `cj_etc[42]` and `cj_luxury[7]`, and at the 105/80 landing inside
	# the sealed tent `ruin_takla_tent05_01[45]`, a slide along an 0x03
	# outline edge left the mover at barycentric margin -0.000006, -0.000001
	# and -0.000002 of its cell, and the next step walked out through the wall.
	# So a walk that meets nothing must end inside the cell it reached; if it
	# does not, the next candidate cell AT THE MOVER'S OWN LEVEL is tried, and
	# if none explains the move it is stopped where it is. (Another level is
	# never tried: a pier under a deck "explains" any move that stays over it.)
	for cell in starts:
		var walked := _walk_cells(placed, oi, cell, from, to)
		var hit: Dictionary = walked[0]
		if not hit.is_empty():
			return hit
		if _in_cell(placed, int(walked[1]), to):
			return {}
	return _stop_in_cell(placed, oi, starts[0], from, to)

## The cells an in-object walk from (from, from_y) may start in, best first
## (see `_object_walk`). OURS: the client carries its cell and never infers it.
##
## - The cells under the point, the one nearest `from_y` first, keeping only
##   those at that best cell's level (within LEVEL_REACH of its height there:
##   all cells round a shared edge or vertex are, a part of the mesh above or
##   below is not).
## - Unless there is no cell under the point, or the best is further than
##   SURFACE_REACH_UP from `from_y` -- a push past an outline edge landed a
##   hair outside every cell of the mover's level (an "enter" at a grazing
##   angle near a corner; or a deck's end over only its pier). Then the cells
##   of that level NEAREST the point in plan, so the rest of the step is still
##   walked rather than taken unchecked.
##
## `from_y` is compared with SURFACE_REACH_UP, not LEVEL_REACH, because it is
## the height at the START of the step: a slide within the step moves the
## mover along a ramp without updating it (measured: on 105/80
## `euro_esteuro_port01[3]` a slide substep began 1.0066 from it).
static func _start_cells(placed: PlacedObject, from: Vector2, from_y: float) -> Array[int]:
	var under := _cells_under(placed, from.x, from.y, from_y)
	if not under.is_empty():
		var best_y := _cell_height_at(placed, under[0], from)
		if is_nan(from_y) or absf(best_y - from_y) <= SURFACE_REACH_UP:
			var level: Array[int] = []
			for c in under:
				if absf(_cell_height_at(placed, c, from) - best_y) <= LEVEL_REACH:
					level.append(c)
			return level
	return _nearest_cells(placed, from, from_y)

## The cells of `placed` nearest (x, z) in plan, nearest first, keeping only
## those whose height at their own nearest point is within SURFACE_REACH_UP
## of `reference_y` when any is (every cell when `reference_y` is NAN). At
## most three: the cells round the edge or vertex the point is a hair past.
## OURS.
static func _nearest_cells(placed: PlacedObject, p: Vector2, reference_y: float) -> Array[int]:
	var found: Array = []
	var any_level := false
	var cell_count := int(placed.cells.size() / 3.0)
	for c in range(cell_count):
		var a: Vector3 = placed.vertices[placed.cells[c * 3]]
		var b: Vector3 = placed.vertices[placed.cells[c * 3 + 1]]
		var d: Vector3 = placed.vertices[placed.cells[c * 3 + 2]]
		var q := _closest_in_triangle(Vector2(a.x, a.z), Vector2(b.x, b.z), Vector2(d.x, d.z), p)
		var h := _plane_height(a, b, d, q.x, q.y)
		var at_level := is_nan(reference_y) or absf(h - reference_y) <= SURFACE_REACH_UP
		any_level = any_level or at_level
		found.append([snappedf(q.distance_to(p), 0.001), at_level, c])
	found.sort_custom(func(u: Array, v: Array) -> bool:
		if u[0] != v[0]:
			return u[0] < v[0]
		return u[2] < v[2])
	var out: Array[int] = []
	for f in found:
		if any_level and not bool(f[1]):
			continue
		out.append(int(f[2]))
		if out.size() >= CELL_EDGE_SLOTS:
			break
	return out

## The height of cell `cell`'s plane at `p` (p need not be inside it).
static func _cell_height_at(placed: PlacedObject, cell: int, p: Vector2) -> float:
	return _plane_height(placed.vertices[placed.cells[cell * 3]], placed.vertices[placed.cells[cell * 3 + 1]], placed.vertices[placed.cells[cell * 3 + 2]], p.x, p.y)

## The point of triangle (a, b, c) nearest `p`, all in plan.
static func _closest_in_triangle(a: Vector2, b: Vector2, c: Vector2, p: Vector2) -> Vector2:
	if Geometry2D.point_is_inside_triangle(p, a, b, c):
		return p
	var best := Geometry2D.get_closest_point_to_segment(p, a, b)
	for q in [Geometry2D.get_closest_point_to_segment(p, b, c), Geometry2D.get_closest_point_to_segment(p, c, a)]:
		if (q as Vector2).distance_squared_to(p) < best.distance_squared_to(p):
			best = q
	return best

## One cell-to-cell walk from `cell` (see `_object_walk`): [event or {}, the
## cell it ended in].
func _walk_cells(placed: PlacedObject, oi: int, cell: int, from: Vector2, to: Vector2) -> Array:
	var d := to - from
	var len2 := d.length_squared()
	var came_by := -1
	var t_at := 0.0
	for _step in range(MAX_CELL_STEPS):
		var centre := _cell_centroid(placed, cell)
		var slots: PackedInt32Array = placed.cell_edges[cell]
		var best_e := -1
		var best_t := INF
		var best_p := Vector2.ZERO
		for k in range(mini(CELL_EDGE_SLOTS, slots.size())):
			var e := slots[k]
			if e == came_by:
				continue
			var a: Vector2 = placed.edges[e * 2]
			var b: Vector2 = placed.edges[e * 2 + 1]
			# Only an edge the move goes out through: the cell's centre on one
			# side of it, the direction of travel toward the other.
			var along := b - a
			if signf(along.cross(d)) == signf(along.cross(centre - a)):
				continue
			var hit: Variant = _segment_hit(from, to, a, b)
			if hit == null:
				continue
			var t: float = ((hit as Vector2) - from).dot(d) / len2
			if t < t_at - 1.0e-6 or t >= best_t:
				continue
			best_e = e
			best_t = t
			best_p = hit
		if best_e < 0:
			return [{}, cell]
		var flags := placed.edge_flags[best_e]
		var a2: Vector2 = placed.edges[best_e * 2]
		var b2: Vector2 = placed.edges[best_e * 2 + 1]
		if placed.edge_outline[best_e] != 0:
			var kind := "block" if (flags & (EDGE_BLOCKS_FROM_INSIDE | EDGE_IGNORED_FROM_OUTSIDE)) != 0 else "exit"
			return [{"kind": kind, "point": best_p, "a": a2, "b": b2, "object": oi, "edge": best_e}, cell]
		var cf := placed.edge_cell_from[best_e]
		var ct := placed.edge_cell_to[best_e]
		if ((flags & EDGE_BLOCKS_FROM_INSIDE) != 0 and cf == cell) or ((flags & EDGE_BLOCKS_FROM_OUTSIDE) != 0 and ct == cell):
			return [{"kind": "block", "point": best_p, "a": a2, "b": b2, "object": oi, "edge": best_e}, cell]
		var next := ct if cf == cell else cf
		if next < 0 or next >= placed.cell_edges.size():
			return [{}, cell]
		cell = next
		came_by = best_e
		t_at = best_t
	return [{}, cell]

## A move no candidate cell explains (see `_object_walk`): stopped where it
## starts, against the edge of `cell` nearest where it was going, so the
## step's slide can still follow that edge. OURS.
func _stop_in_cell(placed: PlacedObject, oi: int, cell: int, from: Vector2, to: Vector2) -> Dictionary:
	var slots: PackedInt32Array = placed.cell_edges[cell]
	var best_e := -1
	var best_d := INF
	for k in range(mini(CELL_EDGE_SLOTS, slots.size())):
		var e := slots[k]
		var q := Geometry2D.get_closest_point_to_segment(to, placed.edges[e * 2], placed.edges[e * 2 + 1])
		var dist := q.distance_squared_to(to)
		if dist < best_d:
			best_d = dist
			best_e = e
	if best_e < 0:
		return {"kind": "block", "point": from, "a": from, "b": from + Vector2(1.0, 0.0), "object": oi, "edge": -1}
	return {"kind": "block", "point": from, "a": placed.edges[best_e * 2], "b": placed.edges[best_e * 2 + 1], "object": oi, "edge": best_e}

## The cells of `placed` under (x, z), nearest `reference_y` first (with no
## reference height, highest first), and among cells at the same height the
## one the point lies most clearly inside first. OURS: the client carries
## its cell instead of inferring it (see `_object_walk`).
static func _cells_under(placed: PlacedObject, x: float, z: float, reference_y: float) -> Array[int]:
	var found: Array = []
	var i := 0
	while i + 2 <= placed.cells.size() - 1:
		var a: Vector3 = placed.vertices[placed.cells[i]]
		var b: Vector3 = placed.vertices[placed.cells[i + 1]]
		var c: Vector3 = placed.vertices[placed.cells[i + 2]]
		var h := _triangle_height(a, b, c, x, z)
		if not is_nan(h):
			var gap := -h if is_nan(reference_y) else absf(h - reference_y)
			found.append([snappedf(gap, 0.01), -_triangle_margin(a, b, c, x, z), int(i / 3.0)])
		i += 3
	found.sort_custom(func(p: Array, q: Array) -> bool:
		if p[0] != q[0]:
			return p[0] < q[0]
		if p[1] != q[1]:
			return p[1] < q[1]
		return p[2] < q[2])
	var out: Array[int] = []
	for f in found:
		out.append(int(f[2]))
	return out

## Is `p` under cell `cell` of `placed` (within _triangle_height's tolerance)?
static func _in_cell(placed: PlacedObject, cell: int, p: Vector2) -> bool:
	if cell < 0 or cell * 3 + 2 >= placed.cells.size():
		return false
	return not is_nan(_triangle_height(placed.vertices[placed.cells[cell * 3]], placed.vertices[placed.cells[cell * 3 + 1]], placed.vertices[placed.cells[cell * 3 + 2]], p.x, p.y))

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

## What is left of a move after the push past an edge: nothing, when the
## edge was met at the very end of the move and the push overshot it. Without
## this a crossing that lands exactly on an edge steps back and forth over it
## until the sub-step budget runs out.
static func _onward(rest: Vector2, dir: Vector2) -> Vector2:
	return rest if rest.dot(dir) > 0.0 else Vector2.ZERO

## An object other than `except` with a walkable cell at (x, z) within
## SURFACE_REACH_UP of `y`, or ON_TERRAIN. The seam hand-off of `step_tracked`.
##
## Round 857: in the field an object is handed the mover only when its surface
## is strictly nearer `y` than the terrain's (the point resolve's rule, READ
## c:0x403dd0, `surface_at`): stepping off a floor at the ground's height
## beside a footprint buried under it is stepping onto the ground.
func _seam_object_at(x: float, z: float, y: float, except: int) -> int:
	var best := ON_TERRAIN
	var best_gap := INF if dungeon else absf(NvmCollision.terrain_height(region, x, z) - y)
	for oi in objects_at(x, z):
		if oi == except:
			continue
		var placed: PlacedObject = objects[oi]
		var h := _surface_near(placed, x, z, y)
		if is_nan(h):
			continue
		var gap := absf(h - y)
		if gap <= SURFACE_REACH_UP and gap < best_gap:
			best_gap = gap
			best = oi
	return best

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

## The height along one of the object's edges at the 2D point `at` on it.
static func _edge_height_at(placed: PlacedObject, edge: int, at: Vector2) -> float:
	var a: Vector3 = placed.vertices[placed.edge_v0[edge]]
	var b: Vector3 = placed.vertices[placed.edge_v1[edge]]
	var a2 := Vector2(a.x, a.z)
	var b2 := Vector2(b.x, b.z)
	var span := a2.distance_to(b2)
	if span < 1.0e-6:
		return a.y
	var s := clampf(a2.distance_to(at) / span, 0.0, 1.0)
	return a.y + s * (b.y - a.y)

## Real objects worth testing for a move: those listed by the real cells the
## move passes through, sampled along its length so a move spanning several
## cells does not miss one.
func _candidate_objects(from: Vector2, to: Vector2) -> Array[int]:
	var seen := {}
	var out: Array[int] = []
	var steps := maxi(1, int(ceilf(from.distance_to(to) / (DUNGEON_TILE if dungeon else TILE_SIZE))) + 1)
	for s in range(steps + 1):
		var p := from.lerp(to, float(s) / float(steps))
		for oi in objects_at(p.x, p.y):
			if not seen.has(oi):
				seen[oi] = true
				out.append(oi)
	return out

## Is `p` on the same side of the line through a and b as `inside`? A point
## on the line itself counts as inside, so a mover standing exactly on an
## edge is judged by the rule for the cell the edge belongs to.
static func _on_from_side(a: Vector2, b: Vector2, p: Vector2, inside: Vector2) -> bool:
	var dir := b - a
	var side_p := dir.cross(p - a)
	var side_in := dir.cross(inside - a)
	if side_p == 0.0:
		return true
	return (side_p > 0.0) == (side_in > 0.0)

## The crossing of the move with one edge, or null. A bounding check first,
## because an object's edge list is long and most of it is nowhere near.
static func _segment_hit(from: Vector2, to: Vector2, a: Vector2, b: Vector2) -> Variant:
	if maxf(a.x, b.x) < minf(from.x, to.x) or minf(a.x, b.x) > maxf(from.x, to.x):
		return null
	if maxf(a.y, b.y) < minf(from.y, to.y) or minf(a.y, b.y) > maxf(from.y, to.y):
		return null
	return Geometry2D.segment_intersects_segment(from, to, a, b)

## Index (into the flat pair array) of the segment the move crosses first, or
## -1 when it crosses none.
static func _first_crossing(segments: PackedVector2Array, from: Vector2, to: Vector2) -> int:
	var best := -1
	var best_d := INF
	var i := 0
	while i + 1 <= segments.size() - 1:
		var a: Vector2 = segments[i]
		var b: Vector2 = segments[i + 1]
		var hit: Variant = _segment_hit(from, to, a, b)
		if hit != null:
			var d: float = from.distance_squared_to(hit)
			if d < best_d:
				best_d = d
				best = i
		i += 2
	return best

static func _crosses_any(segments: PackedVector2Array, from: Vector2, to: Vector2) -> bool:
	return _first_crossing(segments, from, to) >= 0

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
