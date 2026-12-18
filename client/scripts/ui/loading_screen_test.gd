extends SceneTree

## The loading screen before the centre cell (round 562), run headless:
##   godot4 --headless --path client --script res://scripts/ui/loading_screen_test.gd
##
## Check the shared media handle, sizing and paint rules, immediate
## coverage of every HUD layer, and the order of World3D's load.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## A Media.pk2 stand-in: a Pk2Reader that owns no file and answers an empty
## root directory, counting how often it was asked. No archive is ever
## shipped (docs/LEGAL.md); the question here is only which reader the
## screen consults.
class StubMedia extends Pk2Reader:
	var dir_reads := 0
	func read_dir() -> Array[Pk2Reader.Entry]:
		dir_reads += 1
		var none: Array[Pk2Reader.Entry] = []
		return none

## Whether the script declares a method or a property of that name. Asked
## before anything below is called: on a pre-562 LoadingScreen the two-argument
## _init and the members below are runtime errors, and a runtime error in
## _initialize aborts it before _finish's quit() -- a headless Godot that
## never exits, holding the box lock. A missing member is a FAIL line instead.
func _declares(script: Script, name: String) -> bool:
	for m in script.get_script_method_list():
		if m.name == name:
			return true
	for p in script.get_script_property_list():
		if p.name == name:
			return true
	return false

## World3D.gd needs the NetClient autoload registered before it compiles,
## which is the case in _initialize and not in _init (hud_window_test.gd's
## pattern, world3d_reentry_test.gd's too).
func _initialize() -> void:
	# The root of a --script suite enters the tree only after _initialize
	# returns (hud_click_routing_test.gd measured it), and a node added under
	# it before then gets no _ready -- measured here too: the screen's
	# media_source stayed '' until this wait was added. A watchdog fails the
	# suite, rather than hanging it, if a script error stops it before it
	# reports.
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await process_frame
	_check(root.is_inside_tree(), "the probe: after one frame the root is in the tree")
	var complete := true
	for name in ["present", "media_source", "media_open_ms"]:
		var has := _declares(LoadingScreen, name)
		_check(has, "LoadingScreen declares %s" % name)
		complete = complete and has
	_test_layout_848()
	if complete:
		_test_reused_handle()
		_test_no_handle()
		_test_loading_layer()
	else:
		print("FAIL LoadingScreen lacks required members -- its runtime checks skipped rather than errored")
		_failures += 1
	_test_world3d_order()
	_finish()

func _test_reused_handle() -> void:
	var media := StubMedia.new()
	var screen := LoadingScreen.new(LoadingScreen.DEFAULT_BACKDROP, media)
	root.add_child(screen)
	_check(screen.media_source == "reused",
		"a screen given a handle reports media reused (got '%s')" % screen.media_source)
	_check(media.dir_reads >= 1,
		"the screen looked its backdrop up through the handle it was given (%d directory read(s))" % media.dir_reads)
	_check(screen.media_open_ms == 0, "a reused handle costs no open (%d ms)" % screen.media_open_ms)
	# The stub has no art, so the screen builds without a backdrop and still
	# works as a gauge.
	screen.set_progress(0.5)
	_check(screen.progress == 0.5 and absf(screen.fill_width() - 0.5 * screen._bar_width) < 0.01,
		"the gauge fills without a backdrop")
	screen.set_progress(1.7)
	_check(screen.progress == 1.0, "the gauge clamps at full (%.2f)" % screen.progress)
	# Round 848: the client's screen has no caption text; set_caption stays
	# callable and draws nothing.
	screen.set_caption("Loading")
	_check(screen.find_children("*", "Label", true, false).is_empty(),
		"round 848: no caption label (nowloading.ddj is the client's caption)")
	_check(screen.find_children("*", "Panel", true, false).is_empty() \
			and screen.find_children("*", "PanelContainer", true, false).is_empty(),
		"round 848: no Godot panel (the trough was OURS; the gauge is gauge_loading.ddj)")
	_test_paint(screen)
	root.remove_child(screen)
	screen.free()

## Round 848: the client's placement (FUN_0084b6e0 / FUN_00849c70, READ).
## NEGATIVE (fails before round 848): LoadingScreen had no scaled_rect or
## backdrop_rect and drew a 760-wide trough 80 above the bottom.
func _test_layout_848() -> void:
	var has := _declares(LoadingScreen, "scaled_rect") and _declares(LoadingScreen, "backdrop_rect")
	_check(has, "LoadingScreen declares scaled_rect and backdrop_rect")
	if not has:
		return
	var s: GDScript = LoadingScreen
	# At the design size itself every rect is as authored.
	var g: Rect2 = s.call("scaled_rect", Rect2i(268, 985, 1064, 20), Vector2(1600, 1200))
	_check(g == Rect2(268, 985, 1064, 20), "the gauge at 1600x1200 is its authored rect (%s)" % g)
	# 1280x720: x by 0.8, y by 0.6.
	g = s.call("scaled_rect", Rect2i(268, 985, 1064, 20), Vector2(1280, 720))
	_check(g == Rect2(214, 591, 851, 12), "the gauge at 1280x720 is (214, 591, 851 x 12) (%s)" % g)
	var f: Rect2 = s.call("scaled_rect", Rect2i(241, 973, 1121, 64), Vector2(1280, 720))
	_check(f == Rect2(193, 584, 897, 38), "the form at 1280x720 is (193, 584, 897 x 38) (%s)" % f)
	# The backdrop 4:3 from its height: 720 * 4 / 3 = 960, (1280 - 960) / 2 = 160.
	var b: Rect2 = s.call("backdrop_rect", Vector2(1280, 720))
	_check(b == Rect2(160, 0, 960, 720), "the backdrop at 1280x720 is 960 wide from x 160 (%s)" % b)
	b = s.call("backdrop_rect", Vector2(1024, 768))
	_check(b == Rect2(0, 0, 1024, 768), "the backdrop at 4:3 fills the screen (%s)" % b)

## Round 785: `paint` is the client's FUN_00ba3fc0 -- it sets the gauge every
## time and repaints only when more than PAINT_INTERVAL_MS have passed since
## the last repaint, or when forced. (The repaint itself is RenderingServer.
## force_draw, a no-op under --headless; what is checked is when it is asked
## for.)
func _test_paint(screen: LoadingScreen) -> void:
	_check(LoadingScreen.PAINT_INTERVAL_MS == 50, "the repaint interval is the client's 50 ms (0x32)")
	var before := screen.paints
	var first := screen.paint(0.25)
	_check(first and screen.paints == before + 1, "the first paint repaints (%s, %d)" % [str(first), screen.paints - before])
	_check(screen.progress == 0.25, "a paint sets the gauge (%.2f)" % screen.progress)
	var second := screen.paint(0.5)
	_check(not second and screen.paints == before + 1,
		"a paint within 50 ms of the last sets the gauge but does not repaint (%s)" % str(second))
	_check(screen.progress == 0.5, "the skipped paint still set the gauge (%.2f)" % screen.progress)
	var forced := screen.paint(1.0, true)
	_check(forced and screen.paints == before + 2, "a forced paint repaints at once (%s)" % str(forced))
	OS.delay_msec(LoadingScreen.PAINT_INTERVAL_MS + 5)
	_check(screen.paint(1.0), "a paint more than 50 ms after the last repaints")
	_check(not root.disable_3d, "the viewport's 3D is as it was after a paint")
	var loose := LoadingScreen.new()
	_check(not loose.paint(0.5, true) and loose.progress == 0.5,
		"a screen out of the tree sets its gauge and never repaints")
	loose.free()

func _test_no_handle() -> void:
	# The pre-562 path, kept for a caller without a handle: the screen opens
	# its own Media.pk2 or has none, and never claims a reuse.
	var bare := LoadingScreen.new()
	root.add_child(bare)
	_check(bare.media_source == "opened" or bare.media_source == "none",
		"a screen given no handle opens its own or has none (got '%s')" % bare.media_source)
	_check(bare.media_source != "reused", "a screen given no handle never reports a reuse")
	root.remove_child(bare)
	bare.free()

func _test_loading_layer() -> void:
	var world := Node.new()
	root.add_child(world)
	var ui := CanvasLayer.new()
	world.add_child(ui)
	var screen := LoadingScreen.new(LoadingScreen.DEFAULT_BACKDROP, StubMedia.new())
	screen.present(world)
	var layer := screen.get_parent() as CanvasLayer
	_check(layer != null and layer.layer > maxi(ui.layer, maxi(ComboList.LAYER, HelpTips.LAYER)),
		"the first loading frame covers even the popup layers")
	_check(layer != null and layer.layer < VideoOptions.BRIGHTNESS_LAYER_INDEX,
		"display brightness still covers the loading screen")
	var icon := Control.new()
	icon.z_index = 4096
	ui.add_child(icon)
	_check(icon.get_canvas() != screen.get_canvas(), "HUD z order cannot raise a held item above the loading art")
	ui.hide()
	_check(screen.is_visible_in_tree() and screen.get_global_rect() == root.get_visible_rect(),
		"the screen covers the viewport even when the HUD is hidden")
	screen.free()
	_check(not ui.visible, "lifting the screen preserves the player's hidden HUD")
	ui.show()
	var next := LoadingScreen.new(LoadingScreen.DEFAULT_BACKDROP, StubMedia.new())
	next.present(world)
	_check(next.get_parent() == layer and layer.get_child_count() == 1,
		"repeated teleports reuse one world layer")
	next.free()
	_check(icon.is_visible_in_tree(), "the HUD is still visible at arrival")
	world.free()

func _test_world3d_order() -> void:
	var S := load("res://scripts/World3D.gd") as GDScript
	_check(S != null, "World3D.gd loads")
	if S == null:
		return
	var src := S.source_code
	var ready_header := "\nfunc _ready() -> void:"
	var ready_at := src.find(ready_header)
	_check(ready_at >= 0, "World3D.gd has _ready")
	if ready_at < 0:
		return
	# The body ends at the next function header. The search starts past
	# _ready's own header: in multiline mode `^` also matches right at an
	# offset that follows a newline, which is _ready itself.
	var next_func := RegEx.new()
	next_func.compile("(?m)^(?:static )?func ")
	var after := next_func.search(src, ready_at + ready_header.length())
	var ready_end := after.get_start() if after != null else src.length()
	var body := src.substr(ready_at, ready_end - ready_at)
	var show := body.find("await _show_loading_screen()")
	var centre := body.find("_load_initial_region_neighborhood()")
	var hud := body.find("_try_initialize_pk2_ui()")
	var drain := body.find("_drain_initial_load(")
	_check(centre >= 0 and drain >= 0 and hud >= 0, "_ready builds the centre cell, the HUD and drains")
	_check(show >= 0 and show < centre,
		"_ready puts the loading screen up before the centre cell (screen at %d, centre at %d)" % [show, centre])
	_check(show < hud and hud < drain, "the HUD is built under the screen before draining")
	# Every screen World3D builds is given the archive it already holds.
	var builds := 0
	var with_handle := 0
	var at := src.find("LoadingScreen.new(")
	while at >= 0:
		builds += 1
		var eol := src.find("\n", at)
		var construction := src.substr(at, (eol if eol >= 0 else src.length()) - at)
		if construction.find("_open_media_pk2_if_set()") >= 0:
			with_handle += 1
		at = src.find("LoadingScreen.new(", at + 1)
	_check(builds == 1 and with_handle == builds,
		"every LoadingScreen World3D builds is given _open_media_pk2_if_set() (%d of %d)" % [with_handle, builds])
	_test_world3d_round785(src)

## Round 785, read from World3D.gd's source (the scene cannot run here): the
## caption never changes (until then the drain's last frame turned it to
## "Entering the world..." for one frame), a dungeon's build reports its
## progress to the screen and ends with a forced repaint, and the drain's end
## keeps the gauge full for one frame before the lift.
## NEGATIVE (fails before round 785): World3D called set_caption("Entering the
## world...") in _drain_initial_load, DungeonWorld.build took no progress
## callable and _load_dungeon never painted.
func _test_world3d_round785(src: String) -> void:
	_check(src.find("set_caption(") < 0, "World3D never changes the loading screen's caption")
	var load_at := src.find("\nfunc _load_dungeon(")
	_check(load_at >= 0, "World3D.gd has _load_dungeon")
	if load_at < 0:
		return
	var body := src.substr(load_at, src.find("\nfunc ", load_at + 1) - load_at)
	_check(body.find("_loading_paint(f * DUNGEON_BUILD_SHARE)") >= 0,
		"_load_dungeon hands DungeonWorld.build a progress callable that paints the gauge")
	_check(body.find("_loading_paint(1.0, true)") >= 0, "_load_dungeon ends with a forced repaint at 100 %")
	# The effects' attach repaints nothing (a repaint there cost the tomb's
	# lv.2 ~1 s on the box, MEASURED); the build's end paints 100 %.
	var attach_at := src.find("\nfunc _attach_dungeon_effects(")
	var attach := src.substr(attach_at, src.find("\nfunc ", attach_at + 1) - attach_at)
	_check(attach_at >= 0 and attach.find("_loading_paint(") < 0 and attach.find(".paint(") < 0,
		"the effects' attach makes no repaint")
	var drain_at := src.find("\nfunc _drain_initial_load(")
	var drain := src.substr(drain_at, src.find("\nfunc ", drain_at + 1) - drain_at)
	var full := drain.rfind("_loading_screen.set_progress(1.0)")
	var lift := drain.find("_loading_screen.queue_free()")
	_check(full >= 0 and lift > full and drain.substr(full, lift - full).count("await get_tree().process_frame") == 1,
		"the drain's end: the gauge full, one frame, then the lift")
	var takes_progress := false
	for m in (load("res://scripts/dungeon/dungeon_world.gd") as GDScript).get_script_method_list():
		if m.name == "build":
			for a in m.args:
				if a.name == "progress":
					takes_progress = true
	_check(takes_progress, "DungeonWorld.build takes a progress callable")

func _finish() -> void:
	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)
