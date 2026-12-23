extends SceneTree

## Dev tool (round 1042): where ground-cast moves (Ghost Walk) end in a dungeon.
## From points inside every room, a cast in 16 directions: the point sent, cut
## to whole units as the server does (skillmove.go truncatedLanding), must be
## on a room's floor, and lie the way the cast was aimed. Prints counts only:
##   godot --headless --path client --script res://tools/dungeon_landing_census.gd -- \
##     --pk2=/opt/sro-files/client/Data.pk2 --rid=32777 [--reach=200]

func _arg(flag: String, fallback: String) -> String:
	for a in OS.get_cmdline_user_args():
		if a.begins_with(flag + "="):
			return a.substr(flag.length() + 1)
	return fallback

func _initialize() -> void:
	await process_frame
	var data := Pk2Reader.open(_arg("--pk2", "/opt/sro-files/client/Data.pk2"))
	var reach := float(_arg("--reach", "200"))
	for tok in _arg("--rid", "32777").split(",", false):
		_census(data, int(tok), reach)
	quit(0)

func _census(data: Pk2Reader, rid: int, reach: float) -> void:
	var built := DungeonWorld.build(data, rid)
	var g := built.graph
	var group := Node3D.new()
	root.add_child(group)
	var lookup := func(_p: Vector3) -> Array: return [g, group]
	var casts := 0
	var off := 0
	var free := 0
	var wrong := 0
	var first := ""
	for oi in g.objects:
		var po: NavGraph.PlacedObject = g.objects[oi]
		var count := po.cells.size() / 3
		for c in range(0, count, maxi(1, count / 60)):
			var a: Vector3 = po.vertices[po.cells[c * 3]]
			var b: Vector3 = po.vertices[po.cells[c * 3 + 1]]
			var d: Vector3 = po.vertices[po.cells[c * 3 + 2]]
			var from := (a + b + d) / 3.0
			for k in 16:
				var way := Vector2.from_angle(TAU * k / 16.0)
				var aim := from + Vector3(way.x, 0.0, way.y) * reach
				var l := GhostWalk.resolve(from, aim, reach, oi, g, lookup)
				var at := Vector3(float(int(l.sent.x)), float(int(l.sent.y)), float(int(l.sent.z)))
				casts += 1
				var went := Vector2(at.x - from.x, at.z - from.z)
				if went.length() > 3.0 and went.normalized().dot(way) < 0.5:
					wrong += 1
				var on := g.surface_at(at.x, at.z, at.y).object_index
				if on == NavGraph.ON_TERRAIN:
					off += 1
					var st := g.step_tracked(at, way * 30.0, NavGraph.ON_TERRAIN)
					if st.standing_on == NavGraph.ON_TERRAIN and not st.blocked:
						free += 1
						if first == "":
							first = "from %s to %s" % [from, at]
	print("LANDING 0x%x %s: %d casts, %d the wrong way, %d off every floor, %d then free to walk outside; %s" % [
		rid, built.path, casts, wrong, off, free, first])
	group.queue_free()
