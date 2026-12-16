extends SceneTree

## Round 943: logging in where the character was saved, far from the zone's
## centre region, must not drop it into the void. Run headless on the render
## box: `client/tools/remote_godot.sh tests`.
##
## MEASURED (round 943, the real client on a lane server with prod's flags):
## a character saved in 0x60ac (96/172) at local (40, 1630) logs in at
## (6760, 122.2, 1250) in Jangan's frame (97/168). The entry's grid is built
## around the zone's centre, 97/168, and 96/172 is four regions east of it,
## outside the first 5x5 cells; its cell is streamed in once the stream follows
## the player. Unheld, the player fell under gravity meanwhile: 122.2 at frame
## 13, -63.0 at frame 48 when 96/172 was built (lifted then onto the terrain at
## 119.7). Past WORLD_FLOOR_Y (-500) with no terrain under it the void
## recovery puts it back on its last ground -- the scene origin -- and the
## server's correction moves it back to its spot, round after round. A
## teleport made after the login was fine: its arrival is held until its cell
## is built (round 879). The restored entry is now held the same way
## (World3D.entry_hold_step).
##
## And the QA harness (OPENSRO_MAPM_PATH): its grid was built in --region's own
## frame while the server's coordinates are in the server's FrameRegion, so a
## QA login on a spot saved in 96/172 with --region 96\172.m drew the player
## (6760, 1250) from 96/172's middle, over 95/176 (no terrain in the data), void
## after void (round 940's OPEN). The QA grid is now built in the entry's
## frame (World3D.qa_grid_frame).
##
## World3D is reached through has_method/call, so a World3D without the
## round's functions FAILS here rather than failing to parse (the round's
## NEGATIVE). The world is World3D.tscn with a quiet subclass
## (void_line_test.gd's pattern). Synthetic positions only.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await process_frame
	var world := _make_world()
	if world != null:
		_test_frames(world)
		await _test_hold(world)
		root.remove_child(world)
		world.free()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

func _make_world() -> Node:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"func _ready() -> void:",
		"\tpass",
		"func _physics_process(_delta: float) -> void:",
		"\tpass",
		"func _input(_event: InputEvent) -> void:",
		"\tpass",
		"func _unhandled_input(_event: InputEvent) -> void:",
		"\tpass",
		"func _exit_tree() -> void:",
		"\tpass",
		""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a quiet subclass of World3D.gd compiles")
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	if not sub.can_instantiate() or scene == null:
		return null
	var world: Node = scene.instantiate()
	world.set_script(sub)
	root.add_child(world)
	return world

## Where the saved spot lies, and the frame a QA grid is built in.
func _test_frames(world: Node) -> void:
	# The spot: 96/172 local (40, 1630) in Jangan's frame (server worldmap.ToWorld).
	var spot := RegionGridState.frame_world(96, 172, 40.0, 1630.0, 97, 168)
	_check(spot.is_equal_approx(Vector2(6760.0, 1250.0)), "96/172 (40, 1630) is (6760, 1250) in 97/168's frame (got %s)" % str(spot))
	var held_in: Vector2i = world.call("region_at_world", spot.x, spot.y, 97, 168)
	_check(held_in == Vector2i(96, 172), "the entry's point lies in 96/172 (got %s)" % str(held_in))
	var radius: int = (world.get_script() as GDScript).get_base_script().get_script_constant_map()["REGION_LOAD_RADIUS"]
	_check(absi(held_in.y - 168) > radius,
		"and outside the zone centre's first %dx%d cells (97/168 +- %d): its cell comes with the stream" % [2 * radius + 1, 2 * radius + 1, radius])
	# The old QA frame: the grid's own centre, 96/172, read the same numbers
	# (6760, 1250) from its middle -- 95/176, which has no terrain.
	var old_qa: Vector2i = world.call("region_at_world", spot.x, spot.y, 96, 172)
	_check(old_qa == Vector2i(95, 176), "in --region 96/172's own frame the same point is 95/176 (got %s): the old QA void" % str(old_qa))

	if not world.has_method("qa_grid_frame"):
		_check(false, "World3D.qa_grid_frame exists (round 943)")
		return
	var f: Dictionary = world.call("qa_grid_frame", "jangan", "97/168")
	_check(f == {"x": 97, "y": 168}, "a QA grid behind a Jangan entry is built in the server's frame 97/168 (got %s)" % str(f))
	f = world.call("qa_grid_frame", "jangan", "")
	_check(f == {"x": 97, "y": 168}, "with no frame named, the zone's centre, the frame every older server's coordinates are in (got %s)" % str(f))
	f = world.call("qa_grid_frame", "102/153", "97/168")
	_check(f == {"x": 97, "y": 168}, "a named frame wins over the zone's centre (got %s)" % str(f))
	f = world.call("qa_grid_frame", "", "")
	_check(f.is_empty(), "offline (no entry): the grid's own centre, as before (got %s)" % str(f))

## The hold: no fall while the cell is not built; let go once it is, or when
## the wait after the load runs out.
func _test_hold(world: Node) -> void:
	for m in ["_arm_entry_hold", "entry_hold_step", "_entry_hold_load_over", "_drop_entry_hold"]:
		if not world.has_method(m):
			_check(false, "World3D.%s exists (round 943)" % m)
			return
	var player := world.get("player") as CharacterBody3D
	_check(player != null, "the scene's player")
	if player == null:
		return
	var spot := Vector3(6760.0, 122.2, 1250.0)
	# The entry's grid is not in yet: no origin.
	world.set("_grid_has_origin", false)
	world.call("_arm_entry_hold", spot, "jangan")
	_check(player.position.is_equal_approx(spot), "armed: the player stands at the server's spot (got %s)" % str(player.position))
	# Gravity's pull between steps, as _physics_step's off-graph branch gives it.
	for i in 30:
		player.velocity = Vector3(0.0, -400.0, 0.0)
		player.position.y -= 10.0
		var held := bool(world.call("entry_hold_step"))
		if not held:
			_check(false, "held on step %d with no grid" % i)
			return
	_check(player.position.is_equal_approx(spot) and player.velocity == Vector3.ZERO,
		"30 steps with no grid: still at the spot, no velocity (got %s, %s); unheld it fell" % [str(player.position), str(player.velocity)])

	# The grid is in, built around Jangan (97/168), the frame: the centre's cell
	# alone is loaded. The spot's cell (96/172: dx -1, dy 4) is not.
	var grid: RegionGridState = world.get("_grid")
	grid.loaded_cells.clear()
	grid.mark_loaded(0, 0, 97, 168)
	world.set("_grid_origin_world", Vector3(-960.0, 0.0, 960.0))
	world.set("_grid_has_origin", true)
	_check(not grid.cell_loaded_at(spot - Vector3(-960.0, 0.0, 960.0)), "the zone centre's cell does not hold the spot")
	_check(bool(world.call("entry_hold_step")) and player.position.is_equal_approx(spot), "the centre built, the spot's cell not: still held")
	# The stream builds 96/172.
	grid.mark_loaded(-1, 4, 96, 172)
	_check(grid.cell_loaded_at(spot - Vector3(-960.0, 0.0, 960.0)), "cell (-1, 4) is 96/172, the spot's")
	_check(not bool(world.call("entry_hold_step")), "its cell built: released")
	_check(world.get("_entry_hold") == null, "and the hold is gone")
	_check(not bool(world.call("entry_hold_step")), "a released hold holds nothing")

	# A cell that never comes (a hole in the map): the load ends, the wait runs out.
	grid.loaded_cells.clear()
	grid.mark_loaded(0, 0, 97, 168)
	world.call("_arm_entry_hold", spot, "jangan")
	world.call("_entry_hold_load_over")
	_check(int(world.get("_entry_hold_until_ms")) > Time.get_ticks_msec(), "the load over: a deadline is set")
	_check(bool(world.call("entry_hold_step")), "held until it")
	world.set("_entry_hold_until_ms", Time.get_ticks_msec() - 1)
	_check(not bool(world.call("entry_hold_step")) and world.get("_entry_hold") == null, "past it: released")

	# A placement supersedes the hold.
	world.call("_arm_entry_hold", spot, "jangan")
	world.call("_drop_entry_hold")
	_check(not bool(world.call("entry_hold_step")), "dropped by a placement: nothing held")
	world.set("_grid_has_origin", false)
	grid.loaded_cells.clear()
	await physics_frame
