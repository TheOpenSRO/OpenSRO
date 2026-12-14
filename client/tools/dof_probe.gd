extends SceneTree

## Dev tool (round 773): every dungeon dungeoninfo.txt names, parsed by
## DofReader from the player's own Data.pk2, with each file's counts -- the
## measurement that the reader walks the real files. Prints only counts and
## names (no game data is written):
##   godot --headless --path client --script res://tools/dof_probe.gd -- --pk2=/opt/sro-files/client/Data.pk2

func _arg(flag: String, fallback: String = "") -> String:
	for a in OS.get_cmdline_user_args():
		if a.begins_with(flag + "="):
			return a.substr(flag.length() + 1)
	return fallback

func _initialize() -> void:
	var data := Pk2Reader.open(_arg("--pk2", "/opt/sro-files/client/Data.pk2"))
	if data == null:
		printerr("no Data.pk2")
		quit(1)
		return
	var e := ObjectLoader.find_file(data, "Dungeon\\dungeoninfo.txt")
	if e == null:
		printerr("no dungeoninfo.txt")
		quit(1)
		return
	var info := DofReader.parse_info(data.read_file(e))
	print("DOF dungeoninfo: %d dungeons" % info.size())
	var ok := 0
	var ids := info.keys()
	ids.sort()
	for rid in ids:
		var path: String = info[rid]
		var fe := ObjectLoader.find_file(data, path)
		if fe == null:
			print("DOF 0x%x %s: MISSING" % [rid, path])
			continue
		var d := DofReader.parse(data.read_file(fe))
		if d == null:
			print("DOF 0x%x %s: DID NOT PARSE" % [rid, path])
			continue
		ok += 1
		var objs := 0
		var lights := 0
		var entrances := 0
		var missing_bsr := 0
		for b in d.blocks:
			objs += (b as DofReader.Block).objects.size()
			lights += (b as DofReader.Block).lights.size()
			if (b as DofReader.Block).flags & 1:
				entrances += 1
			if ObjectLoader.find_file(data, (b as DofReader.Block).path) == null:
				missing_bsr += 1
		print("DOF 0x%x %s: %d blocks, %d objects, %d lights, %d entrances, %d floors, aabb %s, room bsr missing %d" % [
			rid, path, d.blocks.size(), objs, lights, entrances, d.floor_names.size(), d.aabb, missing_bsr])
	print("DOF parsed %d of %d" % [ok, info.size()])
	# --stitch=<rid,...>: the room transform's measurement (DungeonWorld's
	# class comment): linked outline edges meeting a neighbour's, under the
	# block yaw as read and under the opposite sign.
	var stitch := _arg("--stitch", "")
	for tok in stitch.split(",", false):
		var rid := int(tok)
		var built := DungeonWorld.build(data, rid)
		if built == null:
			print("STITCH 0x%x: no dungeon" % rid)
			continue
		var as_read := DungeonWorld.stitch_census(built.graph)
		var flipped: Array[NavGraph.PlacedObject] = []
		for i in built.dof.blocks.size():
			var b: DofReader.Block = built.dof.blocks[i]
			var coll := NavObjectSource.load_collision(data, b.path)
			if coll != null:
				flipped.append(NavGraph.place(coll, i, b.position, -b.yaw))
		var other := DungeonWorld.stitch_census(NavGraph.build_dungeon(flipped))
		print("STITCH 0x%x: %d rooms (%d without a navmesh); linked edges met: as read %d/%d, yaw negated %d/%d" % [
			rid, built.dof.blocks.size(), built.rooms_without_nav, as_read["met"], as_read["linked"], other["met"], other["linked"]])
	# --blocks=<rid>: each block's colours and fog (the light and fog
	# World3D._apply_dungeon_block applies), distinct values counted.
	var bl := _arg("--blocks", "")
	for tok in bl.split(",", false):
		var rid := int(tok)
		var path: String = info.get(rid, "")
		var fe := ObjectLoader.find_file(data, path) if path != "" else null
		if fe == null:
			continue
		var d := DofReader.parse(data.read_file(fe))
		var seen := {}
		for b in d.blocks:
			var k := "a=%08x b=%08x fog=%s" % [(b as DofReader.Block).color_a, (b as DofReader.Block).color_b, (b as DofReader.Block).fog]
			seen[k] = int(seen.get(k, 0)) + 1
		for k in seen:
			print("BLOCKS 0x%x: %d x %s" % [rid, seen[k], k])
	# --visible=<rid,...> (round 887): each block's two block lists (+0x108,
	# the linked neighbours; +0x118, the blocks the dungeon draw walks besides
	# the current one, READ Map::FUN_00a255c0 through CRTNavMeshDungeon
	# vslot_004 0x43f850): sizes, empty lists, self-naming, symmetry, and the
	# objects the draw would reach from each block. --verbose: one line a block.
	# Round 892: --visible=all walks every dungeon; each line adds the rooms
	# drawn from a block (itself + its list: mean, max) and the objects flagged
	# 4 (the quads the draw does not queue as objects, CRTDunBlock::vslot_008).
	var vis := _arg("--visible", "")
	var vis_ids: Array = []
	if vis == "all":
		vis_ids = ids
	else:
		for tok in vis.split(",", false):
			vis_ids.append(int(tok))
	for rid_v in vis_ids:
		var rid := int(rid_v)
		var path: String = info.get(rid, "")
		var fe := ObjectLoader.find_file(data, path) if path != "" else null
		if fe == null:
			continue
		var d := DofReader.parse(data.read_file(fe))
		var n := d.blocks.size()
		var sum_n := 0
		var sum_v := 0
		var max_v := 0
		var empty_v := 0
		var self_v := 0
		var sym := 0
		var pairs := 0
		var nb_missing := 0
		var objs_sum := 0
		var vis_objs_sum := 0
		var vis_objs_max := 0
		var rooms_sum := 0
		var rooms_max := 0
		var flag4 := 0
		var flag4_files := {}
		for i in n:
			var b: DofReader.Block = d.blocks[i]
			var rooms := {i: true}
			for j in b.visible:
				if j >= 0 and j < n:
					rooms[j] = true
			rooms_sum += rooms.size()
			rooms_max = maxi(rooms_max, rooms.size())
			for o in b.objects:
				if (o as DofReader.Obj).flags & 4:
					flag4 += 1
					var f := (o as DofReader.Obj).path.get_file().to_lower()
					flag4_files[f] = int(flag4_files.get(f, 0)) + 1
			sum_n += b.neighbours.size()
			sum_v += b.visible.size()
			max_v = maxi(max_v, b.visible.size())
			if b.visible.is_empty():
				empty_v += 1
			if b.visible.has(i):
				self_v += 1
			var vo := b.objects.size()
			for j in b.visible:
				if j >= 0 and j < n:
					pairs += 1
					if (d.blocks[j] as DofReader.Block).visible.has(i):
						sym += 1
					if j != i:
						vo += (d.blocks[j] as DofReader.Block).objects.size()
			for j in b.neighbours:
				if not b.visible.has(j):
					nb_missing += 1
			objs_sum += b.objects.size()
			vis_objs_sum += vo
			vis_objs_max = maxi(vis_objs_max, vo)
			if _arg("--verbose", "") != "":
				print("VISIBLE 0x%x block %d %s at (%.0f, %.0f, %.0f): %d objects, neighbours %s, visible %s, drawn objects %d" % [
					rid, i, b.path.get_file(), b.position.x, b.position.y, b.position.z, b.objects.size(), str(b.neighbours), str(b.visible), vo])
		print("VISIBLE 0x%x: %d blocks, %d objects; neighbours mean %.2f (%d not in the visible list); visible mean %.2f max %d, empty %d, naming itself %d, symmetric %d of %d; objects drawn from a block (its own + its visible blocks') mean %.1f max %d" % [
			rid, n, objs_sum, float(sum_n) / maxf(1, n), nb_missing, float(sum_v) / maxf(1, n), max_v, empty_v, self_v, sym, pairs,
			float(vis_objs_sum) / maxf(1, n), vis_objs_max])
		print("VISIBLE 0x%x: rooms drawn from a block mean %.2f max %d of %d; objects flagged 4: %d %s" % [
			rid, float(rooms_sum) / maxf(1, n), rooms_max, n, flag4, str(flag4_files)])
	# --doors=<rid,...> (round 892): the doorways between blocks -- each block
	# pair's stitched linked edges (NavGraph.dungeon_links) as one doorway: its
	# middle in dungeon space and the floor direction into the first block, for
	# planning a walk across a block edge (a QA walk's start and heading).
	for tok in _arg("--doors", "").split(",", false):
		var rid := int(tok)
		var built := DungeonWorld.build(data, rid)
		if built == null:
			continue
		var g := built.graph
		var pairs := {}
		for k in g.dungeon_links:
			var a: Vector2i = k
			var b: Vector2i = g.dungeon_links[k]
			var po: NavGraph.PlacedObject = g.objects[a.x]
			var v0: Vector3 = po.vertices[po.edge_v0[a.y]]
			var v1: Vector3 = po.vertices[po.edge_v1[a.y]]
			var cell := po.edge_cell_from[a.y]
			if cell < 0:
				cell = po.edge_cell_to[a.y]
			var mid := (v0 + v1) * 0.5
			var inward := Vector2.ZERO
			if cell >= 0:
				inward = (NavGraph._cell_centroid(po, cell) - Vector2(mid.x, mid.z)).normalized()
			var key := Vector2i(a.x, b.x)
			if not pairs.has(key):
				pairs[key] = [Vector3.ZERO, Vector2.ZERO, 0]
			var acc: Array = pairs[key]
			acc[0] = (acc[0] as Vector3) + mid
			acc[1] = (acc[1] as Vector2) + inward
			acc[2] = int(acc[2]) + 1
		var keys := pairs.keys()
		keys.sort()
		for key in keys:
			var acc: Array = pairs[key]
			var m: Vector3 = (acc[0] as Vector3) / float(acc[2])
			var dirv := (acc[1] as Vector2).normalized()
			print("DOOR 0x%x %d -> %d: %d edge(s), middle (%.0f, %.0f, %.0f), into %d (%.2f, %.2f)" % [
				rid, key.x, key.y, acc[2], m.x, m.y, m.z, key.x, dirv.x, dirv.y])
	quit(0)
