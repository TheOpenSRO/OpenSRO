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

## A picture as the archives have them: the 20-byte JMXVDDJ head, then a DDS of
## 32-bit pixels.
func _picture(w: int, h: int) -> PackedByteArray:
	var dds := PackedInt32Array([0x20534444, 124, 0x100F, h, w, w * 4, 0, 1])
	dds.resize(19)
	dds.append_array(PackedInt32Array([32, 0x41, 0, 32, 0xFF0000, 0xFF00, 0xFF, -16777216, 0x1000, 0, 0, 0, 0]))
	var out := "JMXVDDJ 1000".to_ascii_buffer()
	out.append_array(PackedInt32Array([128 + w * h * 4 + 8, 3]).to_byte_array())
	out.append_array(dds.to_byte_array())
	var pixels := PackedByteArray()
	pixels.resize(w * h * 4)
	pixels.fill(200)
	out.append_array(pixels)
	return out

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
	# Missing, damaged and cut pictures: what is good is shown, else our own.
	var good := _picture(16, 8)
	_check(StartWindow.picture_of(good) != null, "a good picture is read")
	for bad in [PackedByteArray(), "not a picture at all".to_ascii_buffer(), good.slice(0, 60), good.slice(0, 200)]:
		_check(StartWindow.picture_of(bad) == null, "%d bytes of a damaged one are not" % bad.size())
	var own := StartWindow.pictures(func(_p: String) -> PackedByteArray: return PackedByteArray())
	_check(own.size() == 1 and own[0] != null and own[0].get_width() == 3 * StartWindow.SIZE.x and own[0].get_height() == 3 * StartWindow.SIZE.y, "without any it is our own picture, sharp up to three times the size")
	_check(StartWindow.pictures(func(_p: String) -> PackedByteArray: return good.slice(0, 200)).size() == 1, "also when all are damaged")
	_check(StartWindow.pictures(func(p: String) -> PackedByteArray: return good if p.ends_with("_03.ddj") or p.ends_with("_10.ddj") else PackedByteArray()).size() == 2, "the good ones of a set are shown")
	# A server's own pictures: by name, the unreadable left out.
	var dir := OS.get_cache_dir().path_join("start_window_test_%d" % OS.get_process_id())
	_check(StartWindow.server_pictures(dir).is_empty(), "without the folder there are none")
	DirAccess.make_dir_recursive_absolute(dir)
	for it in [["10.png", 30], ["2.PNG", 20], ["1.jpg", 10]]:
		var image := Image.create(it[1], 8, false, Image.FORMAT_RGB8)
		if it[0].ends_with("jpg"):
			image.save_jpg(dir.path_join(it[0]))
		else:
			image.save_png(dir.path_join(it[0]))
	for it in ["3.png", "readme.txt"]:
		var f := FileAccess.open(dir.path_join(it), FileAccess.WRITE)
		f.store_string("no picture")
		f.close()
	_check(StartWindow.server_pictures(dir).map(func(t: Texture2D) -> int: return t.get_width()) == [10, 20, 30], "a server's pictures come in the order of their names, a broken one is left out")
	for it in DirAccess.get_files_at(dir):
		DirAccess.remove_absolute(dir.path_join(it))
	DirAccess.remove_absolute(dir)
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
