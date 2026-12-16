extends SceneTree

## Round 933 (OURS): BlackViewCheck's rule on synthetic frames (black, black
## under the HUD, night, a cave, a dim frame, day, a nearly black one), the
## verdict over samples, the previous session's log (the device lost), the
## advice, the Yes recording Compatibility and the Option window's way back,
## the advice box, and the run itself on fed frames. Synthetic data only.
##   godot4 --headless --path client --script res://scripts/world/black_view_check_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_frames()
	_verdict()
	_logs()
	_advice()
	_record()
	_box()
	await _run_fed()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

## Synthetic frames at 640x360 (the boxes are fractions of the size).
const W := 640
const H := 360

var _rng := RandomNumberGenerator.new()

## A frame whose pixel (x, y) is `colour_at.call(x, y)`, RGBA8 as the viewport gives it.
func _frame(colour_at: Callable, w: int = W, h: int = H) -> Image:
	var img := Image.create_empty(w, h, false, Image.FORMAT_RGBA8)
	for y in range(h):
		for x in range(w):
			img.set_pixel(x, y, colour_at.call(x, y))
	return img

func _fill(c: Color, w: int = W, h: int = H) -> Image:
	var img := Image.create_empty(w, h, false, Image.FORMAT_RGBA8)
	img.fill(c)
	return img

## The HUD over a picture: the underbar, the chat at the left, the minimap and
## the portrait, and a name plate over the player (inside MIDDLE_BOX).
func _hud(img: Image) -> void:
	var gold := Color8(200, 170, 90)
	img.fill_rect(Rect2i(0, int(H * 0.88), W, H - int(H * 0.88)), gold)
	img.fill_rect(Rect2i(0, int(H * 0.55), int(W * 0.3), int(H * 0.3)), Color8(30, 25, 20))
	img.fill_rect(Rect2i(W - 90, 0, 90, 90), gold)
	img.fill_rect(Rect2i(0, 0, 130, 45), gold)
	img.fill_rect(Rect2i(int(W * 0.47), int(H * 0.42), 40, 6), Color8(255, 255, 255))

## Night: a dark blue sky above 40% of the height, lit ground at 12-40 below.
func _night_px(_x: int, y: int) -> Color:
	if y < H * 0.4:
		return Color8(3, 6, 22)
	var v := _rng.randi_range(12, 40)
	return Color8(v, v + 4, v)

## A cave: 40% of the pixels pitch black (shadow), the rest dim brown.
func _cave_px(_x: int, _y: int) -> Color:
	if _rng.randf() < 0.4:
		return Color8(0, 0, 0)
	return Color8(_rng.randi_range(14, 34), _rng.randi_range(10, 24), _rng.randi_range(6, 16))

## The darkest night measured: max channel 3 to 11, a few pixels at 0-2.
func _darkest_night_px(_x: int, _y: int) -> Color:
	var r := _rng.randf()
	if r < 0.03:
		return Color8(0, 1, 2)
	var v := _rng.randi_range(3, 11)
	return Color8(maxi(v - 2, 0), maxi(v - 1, 0), v)

func _day_px(x: int, y: int) -> Color:
	return Color8(90 + x % 40, 120, 60 + y % 30)

## One sampled pixel in 25 lit: 96% black.
func _mostly_px(x: int, y: int) -> Color:
	return Color8(80, 80, 80) if (x / 8 + y / 8) % 25 == 0 else Color8(0, 0, 0)

## A black ground under a lit sky.
func _half_px(_x: int, y: int) -> Color:
	return Color8(0, 0, 0) if y > H * 0.58 else Color8(120, 150, 200)

func _frames() -> void:
	_rng.seed = 933
	var black := _fill(Color8(0, 0, 0))
	_check(BlackViewCheck.is_black(BlackViewCheck.measure(black)), "an all-black frame is black")
	var hud := _fill(Color8(0, 0, 0))
	_hud(hud)
	var mh := BlackViewCheck.measure(hud)
	_check(mh["black"], "black under the HUD and a name plate is black (ground %.3f middle %.3f)" % [mh["ground"]["dark"], mh["middle"]["dark"]])
	var near := _fill(Color8(1, 2, 2))
	_check(BlackViewCheck.measure(near)["black"], "max channel 2 (a dithered black) is still dark (DARK_MAX)")
	# The darkest night measured on the box (round 933): max channel p5/p50/p95 3/5/9.
	var darkest := _frame(_darkest_night_px)
	var md := BlackViewCheck.measure(darkest)
	_check(not md["black"], "the darkest night a player can set (max channel 3-11) is not black (ground %.3f middle %.3f)" % [md["ground"]["dark"], md["middle"]["dark"]])
	var night := _frame(_night_px)
	_hud(night)
	_check(not BlackViewCheck.measure(night)["black"], "a night scene (ground 12-40, sky blue 22) is not black")
	var mc := BlackViewCheck.measure(_frame(_cave_px))
	_check(not mc["black"], "a cave with 40%% black shadow is not black (ground %.3f)" % mc["ground"]["dark"])
	var dim := _fill(Color8(3, 3, 3))
	_check(not BlackViewCheck.measure(dim)["black"], "a flat 3 is not dark (DARK_MAX 2)")
	var day := _frame(_day_px)
	_hud(day)
	_check(not BlackViewCheck.measure(day)["black"], "a day scene is not black")
	var mm := BlackViewCheck.measure(_frame(_mostly_px))
	_check(not mm["black"] and float(mm["ground"]["dark"]) < BlackViewCheck.BLACK_SHARE,
		"a frame 96%% black is not black (ground %.3f)" % mm["ground"]["dark"])
	_check(not BlackViewCheck.measure(_frame(_half_px))["black"], "a black ground under a lit sky is not black: both boxes must be")
	var rgb := black.duplicate() as Image
	rgb.convert(Image.FORMAT_RGB8)
	_check(BlackViewCheck.measure(rgb)["black"], "an RGB8 frame is measured too")
	_check(not BlackViewCheck.measure(null)["ok"] and not BlackViewCheck.measure(Image.new())["ok"], "no image: not ok, not black")
	var m := BlackViewCheck.measure(_fill(Color8(0, 0, 0), 1280, 720))
	_check(int(m["ground"]["samples"]) > 1000 and int(m["middle"]["samples"]) > 1000 and int(m["ground"]["p50"]) == 0,
		"the boxes sample >1000 pixels each at 1280x720 (%d / %d)" % [m["ground"]["samples"], m["middle"]["samples"]])
	_check(BlackViewCheck.sample_text(m).contains("ground dark=1.000") and BlackViewCheck.sample_text(m).contains("black=true"),
		"the sample's log text (%s)" % BlackViewCheck.sample_text(m))

func _verdict() -> void:
	var b := {"ok": true, "black": true, "ground": {"dark": 1.0}, "middle": {"dark": 1.0}}
	var n := {"ok": true, "black": false, "ground": {"dark": 0.2}, "middle": {"dark": 1.0}}
	_check(BlackViewCheck.verdict([b, b, b]), "three black samples: black")
	_check(not BlackViewCheck.verdict([b, b, n]), "a lit sample among them: not black")
	_check(not BlackViewCheck.verdict([b, b]), "fewer than SAMPLES: not black")
	_check(not BlackViewCheck.verdict([b, b, {"ok": false}]), "an unavailable sample: not black")

func _logs() -> void:
	var removed := "Godot Engine v4.8.stable\nERROR: Reset failed with error 0x887a0005.\n   at: command_buffer_begin (drivers/d3d12/x.cpp:2796)\n"
	var r := BlackViewCheck.find_device_loss(removed)
	_check(r.size() == 2 and r[0] == "d3d12_device_removed" and String(r[1]).begins_with("ERROR: Reset failed"), "0x887a0005 is the device removed (%s)" % str(r))
	_check(BlackViewCheck.find_device_loss("ERROR: Present failed with error 0x887A0006.")[0] == "d3d12_device_hung", "0x887A0006, any case, is hung")
	_check(BlackViewCheck.find_device_loss("FATAL: Vulkan device was lost. This could be due to a driver issue")[0] == "vulkan_device_lost", "Vulkan's device lost")
	_check(BlackViewCheck.find_device_loss("BLACKVIEW: ... prev_log=x device_loss=d3d12_device_removed (ERROR 0x887a0005)").is_empty(),
		"our own lines never count")
	_check(BlackViewCheck.find_device_loss("World3D: entry 1\nRENDERER: running=forward_plus driver=d3d12\n").is_empty(), "a clean log has none")
	# The previous session's log: the newest rotated copy.
	var dir := "user://black_view_test_logs"
	DirAccess.make_dir_recursive_absolute(dir)
	for f in ["opensro.log", "opensro2026-12-15T10.00.00.log", "opensro2026-12-16T09.00.00.log", "other2026-12-17T00.00.00.log", "opensro2026-12-16T08.59.59.txt"]:
		var fa := FileAccess.open(dir.path_join(f), FileAccess.WRITE)
		fa.store_string("x " + f + "\n" + removed)
		fa.close()
	var prev := BlackViewCheck.previous_log_path(dir)
	_check(prev.get_file() == "opensro2026-12-16T09.00.00.log", "the newest opensro<date>.log, never the current one (got %s)" % prev)
	_check(BlackViewCheck.read_tail(prev).contains("887a0005"), "its tail is read")
	_check(BlackViewCheck.read_tail(prev, 10).length() == 10, "only the tail asked for")
	_check(BlackViewCheck.previous_log_path("user://no_such_dir_933") == "", "no folder: none")
	for f in DirAccess.get_files_at(dir):
		DirAccess.remove_absolute(dir.path_join(f))
	DirAccess.remove_absolute(dir)

func _advice() -> void:
	var fp := RendererChoice.FORWARD_PLUS
	_check(BlackViewCheck.advice_for(true, "", fp) == BlackViewCheck.ADVICE_BLACK, "black under Forward+: the black-view advice")
	_check(BlackViewCheck.advice_for(true, "d3d12_device_removed", fp) == BlackViewCheck.ADVICE_BLACK, "black wins over a device loss: one box")
	_check(BlackViewCheck.advice_for(false, "d3d12_device_removed", fp) == BlackViewCheck.ADVICE_DEVICE, "a device loss last time: the same advice")
	_check(BlackViewCheck.advice_for(false, "", fp) == "", "neither: nothing")
	_check(BlackViewCheck.advice_for(true, "x", RendererChoice.COMPATIBILITY) == "", "under Compatibility: nothing to offer")
	_check(BlackViewCheck.advice_for(true, "x", "none (headless)") == "", "headless: nothing")
	for k in [BlackViewCheck.ADVICE_BLACK, BlackViewCheck.ADVICE_DEVICE]:
		var lines: Array = BlackViewCheck.BOX_LINES[k]
		var longest := 0
		for l in lines:
			longest = maxi(longest, String(l).length())
		_check(lines.size() == 3 and longest <= 66, "%s: three box lines of at most 66 characters (%d)" % [k, longest])
		_check(String(BlackViewCheck.NOTICE_LINES[k]).contains("Option > Video > Renderer (on restart) > Compatibility"),
			"%s: the system line names the way in the Option window" % k)
		# The box's own words never match the device patterns (they reach the log).
		_check(BlackViewCheck.find_device_loss("\n".join(PackedStringArray(lines)) + "\n" + String(BlackViewCheck.NOTICE_LINES[k])).is_empty(),
			"%s: the advice's own text is not a device loss" % k)
	_check(BlackViewCheck.YES_LINE.contains("Forward+") and BlackViewCheck.NO_LINE.contains("Compatibility"), "Yes names the way back, No the way there")

func _record() -> void:
	var p := OS.get_user_data_dir().path_join("black_view_test_override.cfg")
	DirAccess.remove_absolute(p)
	var line := BlackViewCheck.record_compatibility(p)
	_check(line == BlackViewCheck.YES_LINE, "Yes records it (%s)" % line)
	_check(RendererChoice.chosen(p) == RendererChoice.COMPATIBILITY, "override.cfg now starts Compatibility")
	var cfg := ConfigFile.new()
	cfg.load(p)
	_check(int(cfg.get_value("rendering", "driver/threads/thread_model", 0)) == 1, "with the default render thread (round 760)")
	# The way back: the Option window's Renderer row writes Forward+ the same way.
	_check(RendererChoice.choose(RendererChoice.FORWARD_PLUS, p) == OK and RendererChoice.chosen(p) == "" and not FileAccess.file_exists(p),
		"Forward+ chosen back: the key and the file are gone")
	var bad := BlackViewCheck.record_compatibility("/proc/no/such/dir/override.cfg")
	_check(bad.contains("could not record") and bad.contains("opensro-compatibility"), "a folder it cannot write: says so and names the launcher")

func _box() -> void:
	var builder := MsgBoxFixture.builder()
	var box := MsgBoxInif.new()
	var lines: Array = BlackViewCheck.BOX_LINES[BlackViewCheck.ADVICE_BLACK]
	_check(box.build_kind(builder, MsgBoxInif.Kind.RENDERER_ADVICE, "RendererAdvice", "", "\n".join(PackedStringArray(lines))), "the advice box builds")
	_check(box.size == Vector2(500, 144) and box.caption.text == "<UIIT_STT_CONFIRM_BOX>", "box 0x2e's shell and title (%s %s)" % [str(box.size), box.caption.text])
	_check(box.line(0) == lines[0] and box.line(1) == lines[1] and box.line(2) == lines[2] and box.line(3) == "", "its three lines")
	var r2 := box.node("GDR_MBIN_STATIC_MESSAGE3")
	var ok := box.button("GDR_MBIN_BTN_OK")
	_check(r2 != null and ok != null and r2.position.y + r2.size.y < ok.position.y, "the third line ends above the buttons")
	var said: Array = []
	box.accepted.connect(func(_t: String) -> void: said.append("yes"))
	box.cancelled.connect(func() -> void: said.append("no"))
	ok.pressed.emit()
	_check(said == ["yes"], "Yes accepts")
	box.free()
	var box2 := MsgBoxInif.new()
	box2.build_kind(builder, MsgBoxInif.Kind.RENDERER_ADVICE, "RendererAdvice", "", "a\nb\nc")
	var said2: Array = []
	box2.cancelled.connect(func() -> void: said2.append("no"))
	box2.button("GDR_MBIN_BTN_CANCEL").pressed.emit()
	_check(said2 == ["no"], "No cancels")
	box2.free()

## The run on fed frames: black three times -> verdict black and the advice;
## a lit frame first -> one read-back and nothing.
func _run_fed() -> void:
	# The tree is still setting up during _initialize: one frame first.
	await process_frame
	# Read as text: loading GroundProbe here would pull in the autoloads.
	var gp := FileAccess.get_file_as_string("res://scripts/world/ground_probe.gd")
	var b := BlackViewCheck.GROUND_BOX
	_check(gp.contains("const FRAME_BOX := Rect2(%.2f, %.2f, %.2f, %.2f)" % [b.position.x, b.position.y, b.size.x, b.size.y]),
		"the ground box is /groundprobe's FRAME_BOX")
	var black := _fill(Color8(0, 0, 0))
	var lit := _fill(Color8(90, 120, 60))
	for cs in [["black", black, 3, "black"], ["lit", lit, 1, "not_black"]]:
		var c := BlackViewCheck.new()
		c.qa = ""
		c.first_delay = 0.05
		c.sample_gap = 0.05
		c.prev_log = "user://none_933.log"
		var grabs := [0]
		var img: Image = cs[1]
		c.image_source = func() -> Image:
			grabs[0] += 1
			return img
		var got: Array = []
		c.finished.connect(func(r: Dictionary) -> void: got.append(r))
		root.add_child(c)
		BlackViewCheck.ran_in_process = false
		c.run()
		_check(BlackViewCheck.ran_in_process, "%s: the run marks the process" % cs[0])
		for i in 60:
			if not got.is_empty():
				break
			await process_frame
			await create_timer(0.02).timeout
		_check(got.size() == 1, "%s: finished once" % cs[0])
		if got.size() == 1:
			var r: Dictionary = got[0]
			_check(r["verdict"] == cs[3] and grabs[0] == cs[2] and (r["samples"] as Array).size() == cs[2],
				"%s: verdict %s after %d read-back(s) (got %s, %d)" % [cs[0], cs[3], cs[2], r["verdict"], grabs[0]])
			_check(String(r["line"]).begins_with("BLACKVIEW: verdict=") and String(r["line"]).contains("renderer="), "%s: one log line" % cs[0])
			# Headless: no renderer, so no advice even for black.
			_check(r["advice"] == "", "%s: headless offers nothing" % cs[0])
		c.queue_free()
	# A view that cannot be sampled is waited for, never counted.
	var c2 := BlackViewCheck.new()
	c2.qa = "force"
	c2.first_delay = 0.01
	c2.sample_gap = 0.01
	c2.prev_log = "user://none_933.log"
	var allow := [false]
	c2.can_sample = func() -> bool: return allow[0]
	c2.image_source = func() -> Image: return black
	var got2: Array = []
	c2.finished.connect(func(r: Dictionary) -> void: got2.append(r))
	root.add_child(c2)
	c2.run()
	for i in 10:
		await create_timer(0.05).timeout
	_check(got2.is_empty(), "while it cannot sample (a loading screen), it waits")
	allow[0] = true
	for i in 120:
		if not got2.is_empty():
			break
		await create_timer(0.05).timeout
	_check(got2.size() == 1 and got2[0]["verdict"] == "black" and String(got2[0]["line"]).contains("forced"), "force: the black verdict, said to be forced")
	c2.queue_free()
	BlackViewCheck.ran_in_process = false
