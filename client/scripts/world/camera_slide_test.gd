extends SceneTree

## Round 1165: the camera's turn to a target (CameraSlide).

const CameraSlide := preload("res://scripts/world/camera_slide.gd")

var _failures := 0

func _check(ok: bool, what: String) -> void:
	if not ok:
		_failures += 1
		printerr("  not ok: ", what)

func _initialize() -> void:
	var s := CameraSlide.new()
	_check(not s.active() and s.step(0.1) == Vector2.ZERO, "at rest")
	s.start(deg_to_rad(350.0), 0.4)
	_check(is_equal_approx(s.left.x, deg_to_rad(-10.0)), "the shorter way round")
	s.start(1.5, -0.3)
	var sum := Vector2.ZERO
	var half := Vector2.ZERO
	for i in 60:
		sum += s.step(CameraSlide.SECONDS / 50.0)
		if i == 24:
			half = sum
	_check(half.is_equal_approx(Vector2(0.75, -0.15)), "half way at half time: %s" % half)
	_check(sum.is_equal_approx(Vector2(1.5, -0.3)) and not s.active(), "it ends on the target: %s" % sum)
	s.start(1.0, 0.0)
	s.stop()
	_check(s.step(1.0) == Vector2.ZERO, "a drag ends it")
	# Turned by the yaw it answers, a camera looking along -Z looks along `to`.
	for to in [Vector3(3, 0, 4), Vector3(-5, 2, 1), Vector3(0, 0, 6), Vector3(0, 0, -2)]:
		var yaw := CameraSlide.yaw_between(Vector3(0, -0.4, -1), to)
		var looks := Basis(Vector3.UP, yaw) * Vector3(0, 0, -1)
		_check(looks.is_equal_approx(Vector3(to.x, 0, to.z).normalized()), "to %s: %s" % [to, looks])
	print("ALL PASS" if _failures == 0 else "%d FAILURES" % _failures)
	quit(1 if _failures > 0 else 0)
