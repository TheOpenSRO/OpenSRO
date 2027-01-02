extends SceneTree

## A COS body's characterdata Scale (column 48) is applied in the world.
## The mall preview already reads the same column through MallModels.ref_scale;
## the world's `_cos_build_body` built every pet, mount and transport at 1.0.
## MEASURED on the retail archive: 634 of 3,532 COS rows carry a scale other
## than 100 (COS_P_WOLF_WHITE_010 is 110, COS_P_WOLF_WHITE_020 is 120).
##
## Run headless: `client/tools/remote_godot.sh tests`.

const Fixture = preload("res://scripts/world/map_animation_fixture.gd")
const Ride = preload("res://scripts/world/ride_body860_test.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await process_frame
	_test_parse()
	var archive := _archive()
	var world := _make_world()
	if world != null:
		await process_frame
		_test_world(world, archive)
		root.remove_child(world)
		world.free()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

func _test_parse() -> void:
	var cols := PackedStringArray()
	cols.resize(105)
	for i in cols.size():
		cols[i] = "0"
	cols[1] = "2191"
	cols[2] = "COS_P_SYNTH_WOLF"
	cols[4] = "COS_P_SYNTH_WOLF"
	cols[9] = "1"
	cols[10] = "2"
	cols[11] = "3"
	cols[12] = "3"
	cols[46] = "50"
	cols[47] = "75"
	cols[48] = "150"
	cols[52] = "cos\\p_synth_wolf.bsr"
	cols[57] = "1"
	cols[59] = "360"
	var bytes := PackedByteArray([0xFF, 0xFE])
	bytes.append_array(("\t".join(cols) + "\n").to_utf16_buffer())
	var t := CosTable.new()
	t.parse(bytes)
	var row := t.row(2191)
	_check(row != null and row.scale == 150, "CosTable reads a COS row's characterdata Scale (150)")

func _archive() -> Pk2Reader:
	var a := Fixture.StubArchive.new()
	a.add("res\\cos\\synth_horse.bsr", Ride._body_bsr(6, "prim\\sway.bsk"))
	a.add("prim\\leaf.bms", Fixture.build_bms())
	a.add("prim\\sway.bsk", Fixture.build_bsk())
	a.add("prim\\sway.ban", Fixture.build_ban(2000, true))
	return a

func _make_world() -> Node:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"func _ready() -> void:",
		"\tpass",
		"func _physics_process(_delta: float) -> void:",
		"\tpass",
		"func _process(_delta: float) -> void:",
		"\tpass",
		"func _input(_event: InputEvent) -> void:",
		"\tpass",
		"func _unhandled_input(_event: InputEvent) -> void:",
		"\tpass",
		"func _exit_tree() -> void:",
		"\tpass",
		""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a subclass of World3D.gd compiles")
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	if not sub.can_instantiate() or scene == null:
		return null
	var world: Node = scene.instantiate()
	world.set_script(sub)
	root.add_child(world)
	return world

func _world_body(world: Node, table: CosTable, id: int, uid: int) -> Node3D:
	var rec := CosSpawnNet.Record.new()
	rec.uid = uid
	rec.ref_id = id
	rec.kind = 0
	rec.life = 1
	(world.get("_cos_recs") as Dictionary)[rec.uid] = rec
	world.call("_cos_build_body", rec, Vector3(10, 0, 10))
	return (world.get("_cos_bodies") as Dictionary).get(rec.uid) as Node3D

func _test_world(world: Node, archive: Pk2Reader) -> void:
	world.set("_data_pk2", archive)
	world.set("_monster_async_templates", false)
	world.set("_monster_models_loaded", true)
	var table := CosTable.new()
	for pair in [[2191, 100], [2192, 150]]:
		var row := CosTable.Row.new()
		row.id = pair[0]
		row.code = "COS_C_SYNTH_HORSE_%d" % pair[1]
		row.type4 = 1
		row.model = "cos\\synth_horse.bsr"
		row.bc = 20
		row.scale = pair[1]
		table.by_id[row.id] = row
		table.by_code[row.code] = row
	world.set("_cos_table", table)
	var svc := AudioService.instance()
	_check(svc != null, "the audio service with the characterInfo sizes is there")
	if svc == null:
		return
	svc.set("_character_info_loaded", true)
	svc.set("_character_sizes", {"": "FIRST", "FIRST": 2.0})
	var base := _world_body(world, table, 2191, 0x7e000011)
	var big := _world_body(world, table, 2192, 0x7e000012)
	_check(base != null and big != null, "the COS bodies are built")
	if base == null or big == null:
		return
	var bs: Skeleton3D = _first_skeleton(base)
	var ss: Skeleton3D = _first_skeleton(big)
	_check(bs != null and ss != null, "both COS bodies have a skeleton")
	if bs == null or ss == null:
		return
	_check(is_equal_approx(absf(bs.scale.y), 1.0) and is_equal_approx(absf(ss.scale.y), 1.5),
		"the row's Scale is applied to the drawn COS body (100 -> 1.0, 150 -> 1.5)")
	_check(is_equal_approx(float(big.get_meta("cos_height")) / float(base.get_meta("cos_height")), 1.5),
		"the body's bounds still scale with it")
	_check(is_equal_approx(float((ss.get_meta(MonsterDraw.META_RADIUS) as float)) / float((bs.get_meta(MonsterDraw.META_RADIUS) as float)), 1.5),
		"its cull radius scales with it")
	for line in ["Label", "OwnerLabel"]:
		_check(is_equal_approx((base.get_node(line) as Label3D).position.y, 22.0)
			and is_equal_approx((big.get_node(line) as Label3D).position.y, 32.0),
			"both COS lines use the default Size, row scale and a fixed raise: " + line)
	_check(is_equal_approx(float(world.call("_cos_plate_height", base)), 20.0)
		and is_equal_approx(float(world.call("_cos_plate_height", big)), 30.0),
		"the height a rider's plate goes by is Size x 10 x the Scale (20 -> 30)")

func _first_skeleton(body: Node3D) -> Skeleton3D:
	for n in body.find_children("*", "", true, false):
		if n is Skeleton3D:
			return n as Skeleton3D
	return null
