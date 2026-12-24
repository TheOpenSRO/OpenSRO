extends SceneTree

## Round 1058: a fortress's structures as targets (StructureWorld).

var _fails := 0
var _done := false

func _check(ok: bool, what: String) -> void:
	if not ok:
		_fails += 1
		print("FAIL ", what)

func _row(id: int, code: String, level: int, hp: int) -> String:
	var cols := PackedStringArray()
	cols.resize(70)
	cols.fill("0")
	cols[1] = str(id)
	cols[2] = code
	cols[5] = "SN_" + code
	cols[57] = str(level)
	cols[59] = str(hp)
	return "\t".join(cols)

func _run() -> void:
	var sw: GDScript = load("res://scripts/world/structure_world.gd")
	var rows: Dictionary = sw.siege_rows_of("\r\n".join([_row(7, "MOB_X", 3, 9), _row(8, "STRUCTURE_GUARD_TOWER_02", 2, 500), _row(9, "STRUCTURE_GATE_PULLEY_01", 1, 5)]))
	_check(rows == {8: [2, 500, "SN_STRUCTURE_GUARD_TOWER_02"]}, "only the structures' rows: %s" % str(rows))
	_check(sw.broken_model("Bldg\\guild\\Jangan\\big_gate_ja.bsr", null) == "Bldg\\guild\\Jangan\\big_gate_ja.bsr", "without its file the whole one stays")
	var root := Node3D.new()
	var arm := Node3D.new()
	arm.position = Vector3(10, 0, 0)
	root.add_child(arm)
	for parent in [root, arm]:
		var mi := MeshInstance3D.new()
		var mesh := BoxMesh.new()
		mesh.size = Vector3(2, 4, 2)
		mi.mesh = mesh
		parent.add_child(mi)
	_check(sw.model_box(root) == AABB(Vector3(-1, -2, -1), Vector3(12, 4, 2)), "the box round all its meshes: %s" % str(sw.model_box(root)))
	root.free()
	var gate := AABB(Vector3(-50, 0, -5), Vector3(100, 90, 10))
	_check(sw.click_boxes(gate, false) == [gate], "a shut gate is clicked anywhere")
	_check(sw.click_boxes(gate, true) == [AABB(Vector3(-50, 0, -5), Vector3(20, 90, 10)), AABB(Vector3(30, 0, -5), Vector3(20, 90, 10))], "an open one by its leaves: %s" % str(sw.click_boxes(gate, true)))
	var line: PackedVector2Array = sw.gate_line(Vector3(100, 0, 200), 49152) # a quarter turn on: yaw 0
	_check(line[0].is_equal_approx(Vector2(20, 200)) and line[1].is_equal_approx(Vector2(180, 200)), "the gate's line: %s" % str(line))
	_check(sw.fortress_of_code("STRUCTURE_BIG_GATE_HT_01") == 3 and sw.fortress_of_code("X") == 0, "the gate's fortress")
	for c in [[false, 0, false], [true, 0, true], [true, 1, false], [true, 2, false]]:
		_check(sw.gate_shut(c[0], c[1]) == c[2], "shut or not: %s" % str(c))
	for m in sw.MODEL_FILES:
		_check(m == m.to_lower() and String(sw.MODEL_FILES[m]).ends_with(".bsr"), "a row's model by its small letters: %s" % m)
	_done = true

func _initialize() -> void:
	await process_frame # the autoloads the class names
	_run()
	_check(_done, "the test ran to its end")
	print("ALL PASS" if _fails == 0 else "%d FAILURES" % _fails)
	quit(1 if _fails else 0)
