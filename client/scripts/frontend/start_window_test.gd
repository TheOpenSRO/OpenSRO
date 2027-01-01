extends SceneTree

## The start window and the release's name (round 1324), run headless:
## `godot4 --headless --path client --script res://scripts/frontend/start_window_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _init() -> void:
	_check(StartWindow.wanted(Vector2i(400, 148), "windows", ""), "a start in the small window shows it")
	_check(not StartWindow.wanted(Vector2i(1280, 720), "windows", ""), "a start with its own size does not")
	_check(StartWindow.wanted(Vector2i(1280, 720), "x11", "1"), "unless a test asks for it")
	_check(not StartWindow.wanted(Vector2i(400, 148), "headless", "1"), "nor does a headless one")
	var shown := 1
	var order := [shown]
	for i in range(10):
		shown = StartWindow.next_picture(shown, StartWindow.PICTURES)
		order.append(shown)
	_check(order == [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 1], "picture after picture, then the first again (got %s)" % str(order))
	_check(StartWindow.next_picture(1, 1) == 1, "one picture stays")
	_check(StartWindow.system_scale(1.0, 96) == 1.0 and StartWindow.system_scale(1.0, 192) == 2.0 and StartWindow.system_scale(1.0, 120) == 1.25, "Windows' scaling comes from the dots per inch")
	_check(StartWindow.system_scale(2.0, 110) == 2.0 and StartWindow.system_scale(1.0, 72) == 1.0 and StartWindow.system_scale(1.0, 0) == 1.0, "what the system says counts first; never below 1")
	_check(ProjectSettings.get_setting("display/window/size/window_width_override.template") == StartWindow.SIZE.x
		and ProjectSettings.get_setting("display/window/size/window_height_override.template") == StartWindow.SIZE.y, "an exported game starts in exactly that size")
	var ran := [0]
	StartWindow.after(func() -> void: ran[0] += 1)
	_check(ran[0] == 1, "without the window nothing waits for it")
	StartWindow.finish("test")
	_check(not StartWindow.active() and not StartWindow.was_small(), "and closing none does nothing")

	_check(ReleaseInfo.parse('{"name": " My Server ", "version": "1.4.2"}') == {"name": "My Server", "version": "1.4.2"}, "a release's name and version are read")
	for bad in ["", "[]", "{}", '{"name": "A"}', '{"name": "", "version": "1.0.0"}', '{"name": "A", "version": "1.0"}', '{"name": "A", "version": "1.0.x"}',
			'{"name": "A", "version": "1.-1.0"}', '{"name": "A\\nB", "version": "1.0.0"}', '{"name": 5, "version": "1.0.0"}', '{"name": "%s", "version": "1.0.0"}' % "x".repeat(41)]:
		_check(ReleaseInfo.parse(bad).is_empty(), "%s is not" % bad.left(44).c_escape())
	_check(ReleaseInfo.line().begins_with("TrueSRO Ver "), "without a release the line names the game (got %s)" % ReleaseInfo.line())
	quit(1 if _failures > 0 else 0)
