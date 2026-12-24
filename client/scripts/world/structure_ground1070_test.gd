extends SceneTree

## Round 1070: a tower's ground is walked round and struck from its edge.
var _failed := false

func _check(ok: bool, what: String) -> void:
	if not ok:
		_failed = true
		print("FAIL: ", what)

func _initialize() -> void:
	await process_frame
	var sw = load("res://scripts/world/structure_world.gd")
	var net = load("res://scripts/net/combat.gd")
	var ground: PackedVector2Array = sw.ground_at(Vector3(100, 0, 200), 49152, 2, "STRUCTURE_GUARD_TOWER_01") # yaw 0
	_check(ground.size() == 4 and ground[0].is_equal_approx(Vector2(33.4, 132.8)) and ground[2].is_equal_approx(Vector2(166.9, 267.2)), "the corners %s" % ground)
	_check(sw.nearest_on(ground, Vector2(0, 200)).is_equal_approx(Vector2(33.4, 200)), "the nearest point of a side")
	_check(sw.nearest_on(ground, Vector2(0, 0)).is_equal_approx(ground[0]), "the nearest corner")
	_check(sw.nearest_on(ground, Vector2(100, 200)) == Vector2(100, 200), "from inside")
	var group := Node3D.new()
	var holder := Node3D.new()
	group.add_child(holder)
	var outline: PackedVector2Array = sw.outline_against(ground, group, Vector3(0, 0, 200))
	_check(outline.size() == 8, "four sides against one outside")
	_check(sw.outline_against(ground, group, Vector3(100, 0, 200)).is_empty(), "none against one on it")
	holder.set_meta(DoorBlock.META_SEGMENTS, outline)
	var stop := DoorBlock.stop({1: holder}, Vector3(0, 0, 200), Vector3(300, 0, 200))
	_check(not stop.is_empty() and absf(stop["at"].x - 33.2) < 0.01, "the walk stops at the wall: %s" % stop)
	_check(DoorBlock.stop({1: holder}, Vector3(0, 0, 200), Vector3(0, 0, 500)).is_empty(), "and goes past it")
	var turned: PackedVector2Array = sw.ground_at(Vector3.ZERO, 0, 6, "STRUCTURE_BARRICADE_05")
	_check(absf(turned[0].x - turned[1].x) < 0.01 and absf(absf(turned[0].y) - 250.0) < 0.01, "a barricade a quarter turn on: %s" % turned)
	_check(sw.ground_at(Vector3.ZERO, 0, 7, "STRUCTURE_HEALING_FLAG").is_empty(), "a flag has none")
	_check(net.structure_band(6, 180.0) == Vector2(91, 130) and net.structure_band(15, 30.0) == Vector2(70, 100), "the bands of a bow and a staff")
	_check(net.structure_band(5, 8.0) == Vector2(6, 8), "a blade's own range, without the bodies")
	group.free()
	print("structure_ground1070_test: %s" % ("failed" if _failed else "ok"))
	quit(1 if _failed else 0)
