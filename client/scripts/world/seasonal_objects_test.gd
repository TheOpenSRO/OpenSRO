extends SceneTree

## Seasonal event decorations hidden by default (round 583): the
## classifier (SeasonalObjects) over the real path shapes of Map.pk2's
## object.ifo, the OPENSRO_SEASONAL list, and World3D's objects prepare
## leaving the hidden pieces out before the model loop -- against a
## synthetic archive (never real game data). Run headless:
##   godot4 --headless --path client --script res://scripts/world/seasonal_objects_test.gd
##
## Held to account:
## - each of the five folder rules matches its own paths, whatever the case,
##   and nothing else: `arabia_fouad` (id 3297, between two Halloween ids),
##   `alex_burner` (Alexandria, in none of the five folders), the Jangan gate
##   and wall, and the season door are ordinary objects;
## - OPENSRO_SEASONAL's comma list shows again exactly the sets it names;
## - World3D._objects_prepare drops a hidden piece after the de-duplication
##   and before the model loop (its model is never read), keeps
##   arabia_fouad, and logs `hid N seasonal placement(s) (...)`; with
##   OPENSRO_SEASONAL=christmas only the Christmas piece comes back.
## - an active server selection wins while a cell is prepared, after
##   commit, and when a neighbour loads and takes over a shared object.
##
## Everything is reached through load() and call(), so on a tree without
## round 583 the suite FAILS instead of failing to parse.

const CLASSIFIER := "res://scripts/world/seasonal_objects.gd"

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## World3D.gd needs the NetClient autoload registered before it compiles,
## which is the case in _initialize and not in _init.
func _initialize() -> void:
	var C: GDScript = load(CLASSIFIER) if ResourceLoader.exists(CLASSIFIER) else null
	_check(C != null, "the seasonal classifier exists (absent before round 583)")
	if C != null:
		_test_classifier(C)
		_test_enabled_list(C)
	_test_prepare_hides()
	_finish()

func _test_classifier(C: GDScript) -> void:
	var expect := {
		"res\\etc\\x_mas\\x_mas_tree01.bsr": "christmas",
		"res\\etc\\x_mas\\x_mas_wreath03.bsr": "christmas",
		"compound\\struct\\etc\\x_mas\\x_mas_boxset01.cpd": "christmas",
		"RES\\ETC\\X_MAS\\X_MAS_SNOWMAN.BSR": "christmas",
		"res\\etc\\halloween\\halloween_pu03.bsr": "halloween",
		"res\\etc\\halloween\\halloween_display02.bsr": "halloween",
		"res\\etc\\obt\\obt_event_pillar_one.bsr": "obt",
		"res\\etc\\obt\\obt_event_flag _01.bsr": "obt",
		"res\\etc\\summer_event\\sum_event_jang.bsr": "summer",
		"res\\etc\\summer_event\\sum_event_pillar_one.bsr": "summer",
		"res\\npc\\npc\\arabia_fouad.bsr": "",
		"res\\bldg\\north africa\\alexandria\\alex_burner.bsr": "",
		"res\\bldg\\north africa\\alexandria\\alex_burner02.bsr": "",
		"res\\bldg\\china\\jangan01\\cj_jang_gate.bsr": "",
		"res\\bldg\\china\\jangan_enter\\cj_s.bsr": "",
		"res\\etc\\newyearday\\newyearday_01.bsr": "newyear",
		"RES\\ETC\\NEWYEARDAY\\NEWYEARDAY_AREA_02.BSR": "newyear",
		"res\\etc\\seasonevent_door.bsr": "",
		"res\\dun\\tower\\defence\\event_area_rockevent.bsr": "",
	}
	for path in expect:
		var got: String = C.call("classify", path)
		_check(got == expect[path], "%s -> '%s' (got '%s')" % [path, expect[path], got])

	# The id -> set map over an object index: by path, never by id range.
	var table := ObjidxReader.Table.new()
	var entries: Array[ObjidxReader.Entry] = []
	var paths := ["res\\bldg\\china\\jangan_enter\\cj_s.bsr", "res\\etc\\x_mas\\x_mas_tree01.bsr",
		"res\\etc\\halloween\\halloween_display04.bsr", "res\\npc\\npc\\arabia_fouad.bsr",
		"res\\etc\\halloween\\halloween_display02.bsr", "res\\etc\\obt\\obt_event_jang.bsr",
		"res\\etc\\summer_event\\sum_event_jang.bsr", "res\\etc\\newyearday\\newyearday_02.bsr"]
	for id in range(paths.size()):
		var e := ObjidxReader.Entry.new()
		e.type_id = id
		e.path = paths[id]
		entries.append(e)
	table.entries = entries
	var hidden: Dictionary = C.call("hidden_ids", table, {})
	_check(hidden == {1: "christmas", 2: "halloween", 4: "halloween", 5: "obt", 6: "summer", 7: "newyear"},
		"all five sets hidden by default; the building and arabia_fouad (between two Halloween ids) are not (got %s)" % str(hidden))
	hidden = C.call("hidden_ids", table, {"halloween": true, "summer": true})
	_check(hidden == {1: "christmas", 5: "obt", 7: "newyear"}, "an enabled set is not hidden (got %s)" % str(hidden))

func _test_enabled_list(C: GDScript) -> void:
	_check((C.call("parse_enabled", "") as Dictionary).is_empty(), "an empty list shows nothing again")
	_check(C.call("parse_enabled", "christmas") == {"christmas": true}, "christmas alone")
	_check(C.call("parse_enabled", " Halloween , obt,,summer ") == {"halloween": true, "obt": true, "summer": true},
		"case and spaces ignored, empty items skipped")
	_check(C.call("parse_enabled", "christmas,easter,xmas") == {"christmas": true}, "an unknown name is ignored")
	_check((C.call("parse_enabled", "christmas,halloween,obt,summer,newyear") as Dictionary).size() == 5, "all five")

## World3D's prepare over a synthetic `97\168.o2` (round 643; a `.o` until then): a wall, a Christmas tree,
## a Halloween display, arabia_fouad and a repeat of the Christmas tree (the
## de-duplication runs first, so it is hidden once).
func _test_prepare_hides() -> void:
	var S := load("res://scripts/World3D.gd") as GDScript
	_check(S != null and S.can_instantiate(), "World3D.gd loads and can instantiate headless")
	if S == null or not S.can_instantiate():
		return
	var map_path := "user://opensro_r583_seasonal_map.pk2"
	var data_path := "user://opensro_r583_seasonal_data.pk2"
	_write_pk2(map_path, {"97\\168.o2": _build_mapo2(), "98\\168.o2": _build_mapo2(true)})
	_write_pk2(data_path, {"prim\\none.txt": "x".to_ascii_buffer()})

	var saved := OS.get_environment("OPENSRO_SEASONAL")
	OS.set_environment("OPENSRO_SEASONAL", "")
	var job := _prepare(S, map_path, data_path)
	var placements: Array = job.get("placements", [])
	var ids: Array = []
	for p in placements:
		ids.append(p["type_id"])
	_check(ids == [1, 4], "by default the wall and arabia_fouad are placed, the Christmas and Halloween pieces are not (got %s)" % str(ids))
	var models: Dictionary = job.get("models", {})
	_check(models.has("prim\\wall.bsr") and models.has("res\\npc\\npc\\arabia_fouad.bsr")
			and not models.has("res\\etc\\x_mas\\x_mas_tree01.bsr") and not models.has("res\\etc\\halloween\\halloween_display04.bsr"),
		"a hidden piece's model is never read (got %s)" % str(models.keys()))
	_check(job.get("seasonal_hid", {}) == {"christmas": 1, "halloween": 1},
		"the job counts what it hid, per set (got %s)" % str(job.get("seasonal_hid")))
	var text := _log_text(job)
	_check(text.contains("World3D: 97\\168.o2 -- hid 2 seasonal placement(s) (christmas 1, halloween 1, obt 0, summer 0, newyear 0)"),
		"the job logs the hidden count per set (got %s)" % text)
	_check(text.contains("4 object(s) from 5 record(s) of lists 1 and 2 (1 listed again by another sector"),
		"the second listing of one key was merged before the filter (got %s)" % text)

	OS.set_environment("OPENSRO_SEASONAL", "christmas")
	job = _prepare(S, map_path, data_path)
	ids = []
	for p in job.get("placements", []):
		ids.append(p["type_id"])
	_check(ids == [1, 2, 4], "OPENSRO_SEASONAL=christmas brings back only the Christmas piece (got %s)" % str(ids))
	_check(job.get("seasonal_hid", {}) == {"halloween": 1}, "and still hides the Halloween one (got %s)" % str(job.get("seasonal_hid")))

	_test_server_selection(S, map_path, data_path)

	OS.set_environment("OPENSRO_SEASONAL", "christmas,halloween,obt,summer,newyear")
	job = _prepare(S, map_path, data_path)
	ids = []
	for p in job.get("placements", []):
		ids.append(p["type_id"])
	_check(ids == [1, 2, 3, 4] and not _log_text(job).contains("seasonal"),
		"all five enabled: everything is placed and nothing is logged (got %s)" % str(ids))
	_test_supplement(S, map_path, data_path)
	OS.set_environment("OPENSRO_SEASONAL", saved)
	DirAccess.remove_absolute(ProjectSettings.globalize_path(map_path))
	DirAccess.remove_absolute(ProjectSettings.globalize_path(data_path))

func _fixture(S: GDScript, map_path: String, data_path: String) -> Node:
	var w: Node = S.new()
	w._map_pk2 = Pk2Reader.open(map_path)
	w._data_pk2 = Pk2Reader.open(data_path)
	w._object_index_cache = _object_index()
	w._object_index_load_attempted = true
	return w

## Run the two halves separately so an update falls between prepare and
## commit. Synthetic models carry a body like the live decorations do.
func _test_server_selection(S: GDScript, map_path: String, data_path: String) -> void:
	var w := _fixture(S, map_path, data_path)
	w._object_templates = ObjectTemplateCache.new(func(_path: String) -> Node3D:
		var node := Node3D.new()
		node.add_child(StaticBody3D.new())
		return node)
	var first: Dictionary = w.call("_objects_job", "97\\168.o", Vector3.ZERO, "_97_168")
	w.call("_objects_prepare", first)
	var records: Array = first["seasonal_records"]
	_check(records.size() == 2, "one record per seasonal key, including the hidden piece")
	var tree: int = records[0]["key"]
	var display: int = records[1]["key"]
	w.call("_apply_seasonal_sets", ["halloween"])
	_check(first["seasonal_hidden"] == {3: "halloween"}, "an in-flight job keeps its snapshot")
	w.call("_objects_commit", first)
	var held: Dictionary = w._placed_objects
	_check(held.size() == 3 and not held.has(tree) and held.has(display),
		"commit places the new selection even when prepare saw a different one")
	var original: Node3D = held[display]["node"]
	_check(original.position == records[1]["position"] and original.get_child(0) is StaticBody3D,
		"the added decoration uses its authored transform and collision")
	w.call("_apply_seasonal_sets", ["christmas", "halloween"])
	w.call("_apply_seasonal_sets", ["halloween", "christmas"])
	_check(held.size() == 4 and held[display]["node"] == original, "unchanged set keeps the same instance")
	w.call("_apply_seasonal_sets", [])
	_check(held.size() == 2 and original.get_parent() == null and original.is_queued_for_deletion(),
		"an empty server selection overrides local Christmas and removes the entire model")
	var second: Dictionary = w.call("_objects_job", "98\\168.o", Vector3(0, 0, 1920), "_neighbour")
	w.call("_objects_prepare", second)
	_check(second["placements"].is_empty(), "future regions can have all their objects hidden")
	w.call("_objects_commit", second)
	w.call("_apply_seasonal_sets", ["christmas"])
	_check(held.size() == 3 and held[tree]["listers"].size() == 2, "two regions share a single live addition")
	w.call("_release_region_objects", "_97_168")
	_check(held[tree]["holder"] == "_neighbour", "a shared decoration survives its first region unloading")
	w.call("_release_region_objects", "_neighbour")
	w.call("_apply_seasonal_sets", ["halloween"])
	_check(w._seasonal_cells.is_empty() and held.is_empty(), "updates cannot resurrect unloaded objects")
	w._object_templates.free_all()
	w.free()

## A fresh world for each local selection.
func _prepare(S: GDScript, map_path: String, data_path: String) -> Dictionary:
	var w := _fixture(S, map_path, data_path)
	var job: Dictionary = w.call("_objects_job", "97\\168.o", Vector3.ZERO, "_97_168")
	w.call("_objects_prepare", job)
	w.free()
	return job

func _log_text(job: Dictionary) -> String:
	var lines := PackedStringArray()
	for line in job.get("log", []):
		lines.append(str(line[1]))
	return "\n".join(lines)

func _object_index() -> ObjidxReader.Table:
	var table := ObjidxReader.Table.new()
	var entries: Array[ObjidxReader.Entry] = []
	var paths := ["", "prim\\wall.bsr", "res\\etc\\x_mas\\x_mas_tree01.bsr",
		"res\\etc\\halloween\\halloween_display04.bsr", "res\\npc\\npc\\arabia_fouad.bsr"]
	for id in range(paths.size()):
		var e := ObjidxReader.Entry.new()
		e.type_id = id
		e.path = paths[id]
		entries.append(e)
	table.entries = entries
	return table

## A real-shaped `.o2` (MapO2Reader) for 97/168: sector 0's list 1 holds
## the five records, each owned by 97/168 (0x61a8) with its own uid, the
## last a second listing of the Christmas tree's key (the same object, as a
## second sector lists it).
func _build_mapo2(only_seasonal := false) -> PackedByteArray:
	var buf := PackedByteArray()
	buf.append_array((MapO2Reader.MAGIC + "1001").to_ascii_buffer())
	var records := [[1, Vector3(100, 0, 100), 1], [2, Vector3(200, 0, 100), 2], [3, Vector3(300, 0, 300), 3],
			[4, Vector3(400, 0, 400), 4], [2, Vector3(200, 0, 100), 2]]
	if only_seasonal:
		# A neighbour listing just the two shared decorations in their owner's frame.
		records = [records[1], records[2]]
	for sector in range(MapO2Reader.SECTORS_PER_SIDE * MapO2Reader.SECTORS_PER_SIDE):
		for field in range(MapO2Reader.FIELDS_PER_SECTOR):
			var count := records.size() if sector == 0 and field == 2 else 0
			var c := PackedByteArray()
			c.resize(2)
			c.encode_u16(0, count)
			buf.append_array(c)
			for i in range(count):
				var r := PackedByteArray()
				r.resize(MapO2Reader.ENTRY_LEN)
				r.encode_u32(0, records[i][0])
				r.encode_float(4, records[i][1].x)
				r.encode_float(8, records[i][1].y)
				r.encode_float(12, records[i][1].z)
				r.encode_u16(22, records[i][2])
				r.encode_u16(28, (97 << 8) | 168)
				buf.append_array(r)
	return buf

## A synthetic pk2 holding `files` ({"folder\\name": bytes}), one directory
## block per folder, unencrypted (objects_prepare_test.gd's writer).
func _write_pk2(path: String, files: Dictionary) -> void:
	var children := {"": []}
	var order: Array[String] = [""]
	for fp in files:
		var parts := (fp as String).split("\\")
		var parent := ""
		for i in range(parts.size() - 1):
			var here: String = parts[i] if parent == "" else parent + "\\" + parts[i]
			if not children.has(here):
				children[here] = []
				order.append(here)
				(children[parent] as Array).append([parts[i], true, here])
			parent = here
		(children[parent] as Array).append([parts[-1], false, fp])
	var block_at := {}
	for n in range(order.size()):
		block_at[order[n]] = Pk2Reader.HEADER_SIZE + n * Pk2Reader.BLOCK_SIZE
	var data_start := Pk2Reader.HEADER_SIZE + order.size() * Pk2Reader.BLOCK_SIZE
	var data := PackedByteArray()
	var file_at := {}
	for fp in files:
		file_at[fp] = data_start + data.size()
		data.append_array(files[fp])
	var out := PackedByteArray()
	out.resize(Pk2Reader.HEADER_SIZE)
	var magic := "JoyMax File Manager!".to_ascii_buffer()
	for i in range(magic.size()):
		out[i] = magic[i]
	for folder in order:
		var block := PackedByteArray()
		block.resize(Pk2Reader.BLOCK_SIZE)
		_write_entry(block, 0, Pk2Reader.ENTRY_TYPE_FOLDER, ".", block_at[folder], 0)
		var slot := 1
		for child in children[folder]:
			if child[1]:
				_write_entry(block, slot, Pk2Reader.ENTRY_TYPE_FOLDER, child[0], block_at[child[2]], 0)
			else:
				_write_entry(block, slot, Pk2Reader.ENTRY_TYPE_FILE, child[0], file_at[child[2]], (files[child[2]] as PackedByteArray).size())
			slot += 1
		out.append_array(block)
	out.append_array(data)
	var f := FileAccess.open(path, FileAccess.WRITE)
	f.store_buffer(out)
	f.close()

func _write_entry(block: PackedByteArray, i: int, entry_type: int, name: String, offset: int, size: int) -> void:
	var base := i * Pk2Reader.ENTRY_SIZE
	block[base] = entry_type
	var name_bytes := name.to_ascii_buffer()
	for j in range(name_bytes.size()):
		block[base + Pk2Reader.ENTRY_OFF_NAME + j] = name_bytes[j]
	block.encode_u32(base + Pk2Reader.ENTRY_OFF_POSITION, offset)
	block.encode_u32(base + Pk2Reader.ENTRY_OFF_SIZE, size)

func _finish() -> void:
	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)


## A matching .o has an ordinary wall, a duplicate of the .o2 tree,
## a new tree and a skipped tree. Only the new tree can join the scene.
func _test_supplement(S: GDScript, map_path: String, data_path: String) -> void:
	var bytes := "JMXVMAPO1001".to_ascii_buffer()
	for field in 144:
		var count := 4 if field == 2 else 0
		var start := bytes.size()
		bytes.resize(start + 2 + count * 28)
		bytes.encode_u16(start, count)
		for i in count:
			var at := start + 2 + i * 28
			bytes.encode_u32(at, 1 if i == 0 else 2)
			bytes.encode_float(at + 4, 27.5)
			bytes.encode_float(at + 18, 1.5)
			bytes.encode_u16(at + 22, [10, 2, 15, 16][i])
			if i == 3:
				bytes[at + 27] = 1
	var out := []
	_check(SeasonalObjects.supplement(bytes.slice(0, bytes.size() - 1), {"x": 97, "y": 168}, {2:"christmas"}, out) == 0 and out.is_empty(),
		"truncated legacy map cannot leak a partial set")
	_write_pk2(map_path, {"97\\168.o2": _build_mapo2(), "97\\168.o": bytes})
	var w := _fixture(S, map_path, data_path)
	w.call("_apply_seasonal_sets", [])
	w._object_templates = ObjectTemplateCache.new(func(_path: String) -> Node3D: return Node3D.new())
	var job: Dictionary = w.call("_objects_job", "97\\168.o", Vector3.ZERO, "_97_168")
	w.call("_objects_prepare", job)
	var rows: Array = job["seasonal_records"]
	_check(rows.size() == 3 and job["placements"].size() == 2, "only missing seasonal keys supplement .o2")
	w.call("_objects_commit", job)
	var held: Dictionary = w._placed_objects
	var key := (97 << 24) | (168 << 16) | 15
	_check(not held.has(key), "supplement stays hidden by default")
	w.call("_apply_seasonal_sets", ["christmas"])
	_check(held.has(key) and held.size() == 4 and held[key]["node"].position.x == 27.5 and rows.back()["rotation"] == 1.5,
		"the original local transform reaches a live addition")
	w.call("_apply_seasonal_sets", [])
	_check(not held.has(key) and held.size() == 2, "off removes both trees")
	w._object_templates.free_all()
	w.free()
