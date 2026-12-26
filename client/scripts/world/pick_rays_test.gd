extends SceneTree

## Round 1147: which of the mouse pick's nine rays decides.
##
##   godot4 --headless --path client --script res://scripts/world/pick_rays_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var view := Vector2(1600, 1200)
	var at := Vector2(800, 600)
	var around := PickRays.outer(at, view)
	_check(around.size() == 8 and around[0] == Vector2(774, 580) and around[7] == Vector2(825, 619), "eight around, 25.6 x 19.2 apart, whole pixels (%s)" % [around])
	var asked := []
	var pick := func(hits: Dictionary) -> Vector2:
		asked.clear()
		return PickRays.point(at, view, func(p: Vector2) -> float:
			asked.append(p)
			return float(hits.get(p, INF)))
	_check(pick.call({}) == at and asked.size() == 9, "nothing met: the pointer")
	_check(pick.call({at: 900.0, around[2]: 5.0}) == at and asked.size() == 1, "the middle ray beats a nearer outer one")
	_check(pick.call({around[1]: 40.0, around[6]: 30.0}) == around[6], "the nearest of the outer ones")
	print("pick rays: %d failing" % _failures)
	quit(1 if _failures > 0 else 0)
