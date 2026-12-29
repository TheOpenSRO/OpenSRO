extends SceneTree

## Round 1282: walks a file of recorded walks with NavWalk and counts the ones
## that end elsewhere. The lines are cmd/navstuck -replay's: "region x y z object
## tx tz | flags ex ey ez object region steps" for the field, region-local; "P"
## and "W" lines for a dungeon. Usage: --pk2= --map-pk2= --file=
## [--step=N: the record walk, N units a step; 0: one piece] [--careful=0]
## [--part=i/n] [--show=N].

var _probe
var _graphs := {}

func _arg(flag: String, fallback: String = "") -> String:
	for a in OS.get_cmdline_user_args():
		if a.begins_with(flag + "="):
			return a.substr(flag.length() + 1)
	return fallback

var _data: Pk2Reader
var _table: ObjidxReader.Table
var _cache := {}
var _info := {}

func _collision(path: String) -> BmsReader.CollisionMesh:
	if not _cache.has(path):
		_cache[path] = NavObjectSource.load_collision(_data, path)
	return _cache[path]

func _graph(id: int) -> NavGraph:
	if not _graphs.has(id):
		_graphs[id] = _dungeon(id) if id & 0x8000 else _field(id)
	return _graphs[id]

func _field(id: int) -> NavGraph:
	var bytes := AssetSource.read_bytes("navmesh\\nv_%04x.nvm" % id, _data)
	var region := NvmReader.parse(bytes) if not bytes.is_empty() else null
	if region == null:
		return null
	var placed: Array[NavGraph.PlacedObject] = []
	for oi in region.objects.size():
		var obj := region.objects[oi]
		var entry = _table.lookup(obj.resource_id)
		var c := _collision(entry.path) if entry != null and entry.path != "" else null
		if c != null:
			placed.append(NavGraph.place(c, oi, obj.local_position, obj.yaw))
	return NavGraph.build(region, placed, id)

func _dungeon(id: int) -> NavGraph:
	if not _info.has(id):
		return null
	var entry := ObjectLoader.find_file(_data, _info[id])
	var dof := DofReader.parse(_data.read_file(entry)) if entry != null else null
	if dof == null:
		return null
	var placed: Array[NavGraph.PlacedObject] = []
	var neighbours := {}
	for i in dof.blocks.size():
		var b: DofReader.Block = dof.blocks[i]
		neighbours[i] = b.neighbours
		var c := _collision(b.path)
		if c != null:
			placed.append(DungeonWorld.place_room(b, c, i))
	return NavGraph.build_dungeon(placed, neighbours, id, dof)

func _init() -> void:
	_data = Pk2Reader.open(_arg("--pk2"))
	_table = ObjidxReader.parse(AssetSource.read_bytes("object.ifo", Pk2Reader.open(_arg("--map-pk2"))))
	var info := ObjectLoader.find_file(_data, "dungeon\\dungeoninfo.txt")
	if info != null:
		_info = DofReader.parse_info(_data.read_file(info))
	var walk := NavWalk.new(_graph)
	var step := float(_arg("--step", "-1"))
	var careful := _arg("--careful", "1") == "1"
	var part := _arg("--part", "0/1").split("/")
	var show := int(_arg("--show", "4"))
	var total := 0
	var same := 0
	var kinds := {}
	var spent := 0
	var units := 0.0
	var seen := -1
	for line in FileAccess.get_file_as_string(_arg("--file")).split("\n"):
		if line.is_empty() or line[0] == "#":
			continue
		seen += 1
		if seen % int(part[1]) != int(part[0]):
			continue
		var kind := line[0] if line[0] == "P" or line[0] == "W" else ""
		var v := line.trim_prefix("P ").trim_prefix("W ").replace("| ", "").split(" ", false)
		var id := v[0].hex_to_int()
		var g := _graph(id)
		total += 1
		var why := ""
		if g == null:
			why = "no graph %04x" % id
		elif kind == "P":
			var r := NavWalk.resolve(g, float(v[1]), float(v[2]), float(v[3]))
			if r.known != (v[4] != "0"):
				why = "floor found %s" % r.known
			elif r.known and (r.object != int(v[8]) or Vector3(r.x, r.y, r.z).distance_to(Vector3(float(v[5]), float(v[6]), float(v[7]))) > 0.01):
				why = "another floor"
		else:
			var on := int(v[4]) if kind == "W" else int(v[4]) - 1
			var from := NavWalk.resolve(g, float(v[1]), float(v[2]), float(v[3]))
			if from.object != on:
				why = "start"
			var tx := float(v[5])
			var tz := float(v[6])
			var flags := v[7].hex_to_int()
			var end_on := int(v[11]) if kind == "W" else int(v[11]) - 1
			# Once for the regions on its way, once for the time.
			var at := _by_steps(walk, careful, from, tx, tz, step) if step >= 0.0 else walk.leg(careful, from, tx, tz)
			var t := Time.get_ticks_usec()
			at = _by_steps(walk, careful, from, tx, tz, step) if step >= 0.0 else walk.leg(careful, from, tx, tz)
			spent += Time.get_ticks_usec() - t
			units += Vector2(tx - from.x, tz - from.z).length()
			var ex := at.x + walk.gone.x
			var ez := at.z + walk.gone.y
			var stopped := (flags & 0x10000001) != 0
			var off := Vector2(ex - float(v[8]), ez - float(v[10])).length()
			if why.is_empty():
				if off > (0.01 if step >= 0.0 else 0.5):
					why = "elsewhere (flags %s)" % v[7]
				elif stopped != (walk.blocked or walk.refused):
					why = "blocked %s, want %s" % [walk.blocked, stopped]
				elif absf(at.y - float(v[9])) > (0.02 if step >= 0.0 else 0.5) or at.object != end_on:
					why = "footing"
			if not why.is_empty() and kinds.get(why, 0) < show:
				print("  %s: %s || %.4f %.4f %.4f on %d" % [why, line, ex, at.y, ez, at.object])
		if why.is_empty():
			same += 1
		else:
			kinds[why] = kinds.get(why, 0) + 1
	print("walks %d same %d %s; %.0f us a walk, %.2f us a unit" % [total, same, kinds, float(spent) / maxi(total, 1), spent / maxf(units, 1.0)])
	quit()

func _by_steps(walk: NavWalk, careful: bool, from: NavWalk.Rec, tx: float, tz: float, step: float) -> NavWalk.Rec:
	var at := from
	walk.gone = Vector2.ZERO
	for n in 4001:
		var dx := tx - walk.gone.x - at.x
		var dz := tz - walk.gone.y - at.z
		var d := sqrt(dx * dx + dz * dz)
		if d < 1e-4 or (step == 0.0 and n > 8):
			break
		var q := 1.0 if step == 0.0 or d <= step else step / d
		var next := walk.step(careful, at, at.x + dx * q, at.z + dz * q)
		if walk.refused:
			break
		if next.region != at.region:
			walk.gone += Vector2((next.region & 0xFF) - (at.region & 0xFF), (next.region >> 8) - (at.region >> 8)) * 1920.0
		at = next
		if walk.blocked:
			break
	return at
