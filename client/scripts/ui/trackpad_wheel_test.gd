extends SceneTree

## TrackpadWheel's step arithmetic, run headless:
## `godot4 --headless --path client --script res://scripts/ui/trackpad_wheel_test.gd`

const TW := preload("res://scripts/ui/trackpad_wheel.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _init() -> void:
	var r := TW.take(0.0, 0.4, 1.0)
	_check(int(r[0]) == 0 and is_equal_approx(float(r[1]), 0.4), "less than a step is carried")
	r = TW.take(0.4, 0.7, 1.0)
	_check(int(r[0]) == 1 and is_equal_approx(float(r[1]), 0.1), "carried and new make a step, the rest stays")
	r = TW.take(0.0, 3.5, 1.0)
	_check(int(r[0]) == 3 and is_equal_approx(float(r[1]), 0.5), "a long scroll is several steps")
	r = TW.take(0.0, -2.25, 1.0)
	_check(int(r[0]) == -2 and is_equal_approx(float(r[1]), -0.25), "the other way is negative steps")
	r = TW.take(0.3, -0.5, 1.0)
	_check(int(r[0]) == 0 and is_equal_approx(float(r[1]), -0.2), "a turn back eats what was carried")
	r = TW.take(0.0, -log(1.1), TW.MAGNIFY_STEP)
	_check(int(r[0]) < 0, "fingers apart is the wheel up")
	r = TW.take(0.0, -log(0.9), TW.MAGNIFY_STEP)
	_check(int(r[0]) > 0, "fingers together is the wheel down")
	_check(GameCursor.cursor_factor(2.0, "macOS", 2.0) == 1.0, "macOS 2x screen, UI 200%: the image is not scaled again")
	_check(GameCursor.cursor_factor(1.5, "macOS", 2.0) == 0.75, "macOS 2x screen, UI 150%")
	_check(GameCursor.cursor_factor(2.0, "macOS", 1.0) == 2.0, "macOS 1x screen: the UI scale")
	_check(GameCursor.cursor_factor(2.0, "Windows", 2.0) == 2.0, "Windows: the UI scale, whatever the screen")
	_check(GameCursor.cursor_factor(2.0, "Linux", 2.0) == 2.0, "Linux: the UI scale, whatever the screen")
	if _failures == 0:
		print("ALL PASS")
	else:
		print("%d FAILURES" % _failures)
	quit(1 if _failures > 0 else 0)
