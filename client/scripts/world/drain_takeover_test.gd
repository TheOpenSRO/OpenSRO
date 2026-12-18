extends SceneTree

## Round 891: a zone change that lands while a load is still running under the
## loading screen (a /tp typed, or a return point sent, before the first
## loading screen lifts) starts a second _drain_initial_load over the same
## queue and screen. Until round 891 both ran to their end: the first to
## finish lifted the screen and set _loading_screen to null, and the other,
## resuming a frame or more later, called queue_free on that null -- a script
## error here, and in an exported build a native null read (0xC0000005 at
## the same address on all four Windows test machines, MEASURED in round
## 890). Now the newest drain owns the load and every older one stops at its
## next await. Checked for a takeover after 0..5 frames of the first drain,
## so every await it has (the centre's frame, each batch, the full gauge's
## frame) is hit at least once, and once for no takeover at all.

var _failed := 0

func _check(cond: bool, what: String) -> void:
	if cond:
		print("ok   ", what)
	else:
		_failed += 1
		print("FAIL ", what)

func _initialize() -> void:
	_run.call_deferred()

func _run() -> void:
	var sub := _quiet_world_script()
	_check(sub != null, "a quiet subclass of World3D.gd compiles")
	if sub != null:
		await _alone(sub)
		for k in range(6):
			await _takeover(sub, k)
	print("ALL PASS" if _failed == 0 else "%d FAILED" % _failed)
	quit(0 if _failed == 0 else 1)

## One drain with no zone change: it builds the whole queue, lifts the
## screen once and reports once (the behaviour before round 891, kept).
func _alone(sub: GDScript) -> void:
	var world := _make_world(sub)
	world.set("_load_queue", [1, 2, 3, 4, 5])
	world.call("_drain_initial_load", 0)
	_check_screen(world)
	for _i in range(12):
		await process_frame
	_check(world.get("_built") == 5 and world.get("_lifts") == 1 and world.get("_reports") == 1 and world.get("_stops") == 0,
		"one drain alone: 5 cells, 1 lift, 1 report, no stop (got %d, %d, %d, %d)" % [
			world.get("_built"), world.get("_lifts"), world.get("_reports"), world.get("_stops")])
	_check(world.get("_loading_screen") == null and world.get("_initial_load_done") == true, "one drain alone: the screen is down and the load done")
	world.queue_free()
	await process_frame

## The entry's drain runs `after` frames, then a zone change's drain starts
## over the same screen with a fresh queue (the region grid cleared and
## refilled, as _reload_zone_assets does).
func _takeover(sub: GDScript, after: int) -> void:
	var world := _make_world(sub)
	world.call("_show_loading_screen")
	_check_screen(world)
	var screen: Node = world.get("_loading_screen")
	world.set("_load_queue", [1, 2, 3, 4, 5])
	world.call("_drain_initial_load", 0)
	for _i in range(after):
		await process_frame
	# A teleport takes over the entry screen or opens a new one immediately.
	var first_done: bool = world.get("_lifts") == 1
	world.call("_show_loading_screen", 25000)
	_check_screen(world)
	if not first_done:
		_check(world.get("_loading_screen") == screen, "overlapping loads share one screen")
	world.set("_load_queue", [11, 12, 13])
	world.call("_drain_initial_load", 0)
	for _i in range(12):
		await process_frame
	var tag := "a zone change %d frame(s) into the first load" % after
	_check(world.get("_lifts") == (2 if first_done else 1) and world.get("_reports") == world.get("_lifts"),
		"%s: one lift and one report per load that finished (lifts %d, reports %d, first finished first: %s)" % [
			tag, world.get("_lifts"), world.get("_reports"), first_done])
	_check(world.get("_stops") == (0 if first_done else 1), "%s: the older drain stopped %d time(s)" % [tag, world.get("_stops")])
	_check(world.get("_loading_screen") == null and (world.get("_load_queue") as Array).is_empty() and world.get("_initial_load_done") == true,
		"%s: the screen is down, the queue empty, the load done" % tag)
	_check(not is_instance_valid(screen) or screen.is_queued_for_deletion(), "%s: the first screen goes" % tag)
	world.queue_free()
	await process_frame

func _check_screen(world: Node) -> void:
	var screen := world.get("_loading_screen") as LoadingScreen
	var canvas := screen.get_parent() as CanvasLayer if screen != null else null
	_check(canvas != null and canvas.layer > HelpTips.LAYER and screen.is_visible_in_tree(),
		"the first frame already covers the HUD and popup layers")

func _make_world(sub: GDScript) -> Node:
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	var world: Node = scene.instantiate()
	world.set_script(sub)
	root.add_child(world)
	return world

## World3D.gd with everything but the drain quiet: cells "build" by leaving
## the queue, the threaded pipeline is off, and the drain's end counts its
## lifts and reports.
func _quiet_world_script() -> GDScript:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"var _built := 0",
		"var _lifts := 0",
		"var _reports := 0",
		"var _stops := 0",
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
		"func _should_show_loading_screen() -> bool:",
		"\treturn true",
		"func _threaded_load() -> bool:",
		"\treturn false",
		"func _build_one_queued_cell() -> void:",
		"\t_load_queue.pop_front()",
		"\t_built += 1",
		"func _grid_loaded_line(_started: int, _frames: int) -> String:",
		"\treturn \"drain test: grid loaded\"",
		"func _prewarm_after_entry() -> void:",
		"\tpass",
		"func _qa_print_entry_probe() -> void:",
		"\tpass",
		"func _land_restored_return_point() -> void:",
		"\t_lifts += 1",
		"func _adopt_char_entry() -> void:",
		"\tpass",
		"func _report_loading_done() -> void:",
		"\t_reports += 1",
		"func _drain_stopped(gen: int) -> bool:",
		"\tvar stop := super(gen)",
		"\tif stop and is_inside_tree():",
		"\t\t_stops += 1",
		"\treturn stop",
		""]))
	if sub.reload() != OK or not sub.can_instantiate():
		return null
	return sub
