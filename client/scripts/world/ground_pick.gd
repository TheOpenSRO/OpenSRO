class_name GroundPick
extends RefCounted

## The walk's click on the world (round 781): what a click can land on, as
## retail's pick SWorld::vslot_034 (0xa01310, READ) tests it -- the terrain
## and the walkable navigation surfaces, never the drawn meshes.
##
## READ (0xa01310): for each loaded region (the ten slots at +0x2783) it
## tests the ray against the region's terrain height grid, two triangles a
## tile (FUN_0045c420 builds each, FUN_0045c750 is the segment test), and
## against its water plane where the region has one (+0x7ed == 1, +0x7ee set,
## the plane at +0x7ef); then it asks the region manager (DAT_0111a02c, slot
## 0x3c) for the navigation mesh's hit -- the placed objects' own walkable
## cells; the nearest wins (the distance through FUN_00b42de0). A drawn mesh
## with no navigation cells -- grass, flowers, a bush, a lamp -- is never
## tested, so a click through it lands on the ground behind.
##
## TrueSRO: the terrain by its physics body (TERRAIN_ONLY mask, the terrain
## alone), the placed objects by their walkable cells in each loaded
## NavGraph (a dungeon's rooms included), and the regions' drawn still water
## surfaces (still_water_hit). READ: only PlaneType 1 with a non-zero WaveID
## is picked (0xa013a2, 0xa013dd); animated water (PlaneType 0), and a still
## block with WaveID 0, are not, so a click on them goes through to the bed.

## The nearest hit of the segment `from`..`from + dir * length` (world space)
## on any loaded graph's object cells: {"position": Vector3, "distance":
## float, "object": int} or {}. `pairs` is [[NavGraph, Node3D group], ...].
static func object_cells_hit(pairs: Array, from: Vector3, dir: Vector3, length: float) -> Dictionary:
	var best := {}
	var best_d := INF
	var to := from + dir.normalized() * length
	for pair in pairs:
		var graph: NavGraph = pair[0]
		var group: Node3D = pair[1]
		if graph == null or group == null or not is_instance_valid(group):
			continue
		var lf := group.to_local(from)
		var lt := group.to_local(to)
		var hit := segment_hit_in_graph(graph, lf, lt)
		if hit.is_empty():
			continue
		var world: Vector3 = group.to_global(hit["position"])
		var d := from.distance_to(world)
		if d < best_d:
			best_d = d
			best = {"position": world, "distance": d, "object": hit["object"]}
	return best

## The nearest hit, in the graph's own space, of the segment lf..lt on its
## objects' cells: {"position", "object"} or {}.
static func segment_hit_in_graph(graph: NavGraph, lf: Vector3, lt: Vector3) -> Dictionary:
	var best := {}
	var best_d := INF
	var f2 := Vector2(lf.x, lf.z)
	var t2 := Vector2(lt.x, lt.z)
	var lo := Vector2(minf(f2.x, t2.x), minf(f2.y, t2.y))
	var hi := Vector2(maxf(f2.x, t2.x), maxf(f2.y, t2.y))
	var candidates: Array[int] = _objects_along(graph, f2, t2)
	for oi in candidates:
		if not graph.objects.has(oi):
			continue
		var placed: NavGraph.PlacedObject = graph.objects[oi]
		if placed.bounds_max.x < lo.x or placed.bounds_min.x > hi.x or placed.bounds_max.y < lo.y or placed.bounds_min.y > hi.y:
			continue
		var i := 0
		while i + 2 < placed.cells.size():
			var a: Vector3 = placed.vertices[placed.cells[i]]
			var b: Vector3 = placed.vertices[placed.cells[i + 1]]
			var c: Vector3 = placed.vertices[placed.cells[i + 2]]
			i += 3
			var p: Variant = Geometry3D.segment_intersects_triangle(lf, lt, a, b, c)
			if p == null:
				p = Geometry3D.segment_intersects_triangle(lf, lt, a, c, b)
			if p == null:
				continue
			var d := lf.distance_to(p)
			if d < best_d:
				best_d = d
				best = {"position": p, "object": oi}
	return best

## The nearest hit on the regions' still water planes. `groups` is [[Node3D,
## PackedFloat32Array], ...], each array the [x0, z0, height] triples of its
## still blocks in the group's local frame (MapmWater.Built.still_pick).
## Returns {"position", "distance", "still_water": true} or {}.
static func still_water_hit(groups: Array, from: Vector3, dir: Vector3, length: float) -> Dictionary:
	var best := {}
	var best_d := INF
	var to := from + dir.normalized() * length
	for pair in groups:
		if not (pair is Array) or (pair as Array).size() < 2:
			continue
		var group := pair[0] as Node3D
		var planes := pair[1] as PackedFloat32Array
		if group == null or not is_instance_valid(group) or not group.is_inside_tree() or planes.size() < 3:
			continue
		var o := group.to_local(from)
		var t := group.to_local(to)
		var d := t - o
		if absf(d.y) < 1e-6:
			continue
		for i in range(0, planes.size(), 3):
			var x0 := planes[i]
			var z0 := planes[i + 1]
			var h := planes[i + 2]
			var u := (h - o.y) / d.y
			if u < 0.0 or u > 1.0:
				continue
			var px := o.x + d.x * u
			var pz := o.z + d.z * u
			if px < x0 or px > x0 + MapmWater.BLOCK_SPAN or pz < z0 or pz > z0 + MapmWater.BLOCK_SPAN:
				continue
			var world := group.to_global(Vector3(px, h, pz))
			var dist := from.distance_to(world)
			if dist < best_d:
				best_d = dist
				best = {"position": world, "distance": dist, "still_water": true}
	return best

## The pick: the nearer of `terrain` (a physics hit, {} for none), the
## object cells' hit and the still water surface's hit. Returns the physics-
## hit-shaped {"position": ...} or {}.
static func nearest(from: Vector3, terrain: Dictionary, cells: Dictionary, still: Dictionary = {}) -> Dictionary:
	var best: Dictionary = {}
	var best_d := INF
	if not terrain.is_empty():
		best = terrain
		best_d = from.distance_to(terrain["position"])
	if not cells.is_empty():
		var dc := float(cells.get("distance", from.distance_to(cells["position"])))
		if dc < best_d:
			best = {"position": cells["position"], "object": cells["object"]}
			best_d = dc
	if not still.is_empty():
		var dw := float(still.get("distance", from.distance_to(still["position"])))
		if dw < best_d:
			best = still
	return best

## The objects of `graph` whose ground the line from `from` to `to` passes.
static func _objects_along(graph: NavGraph, from: Vector2, to: Vector2) -> Array[int]:
	var seen := {}
	var out: Array[int] = []
	var steps := maxi(1, ceili(from.distance_to(to) / (NavGraph.DUNGEON_TILE if graph.dungeon else NavGraph.TILE_SIZE)) + 1)
	for s in steps + 1:
		var p := from.lerp(to, float(s) / steps)
		for oi in graph.objects_at(p.x, p.y):
			if not seen.has(oi):
				seen[oi] = true
				out.append(oi)
	return out
