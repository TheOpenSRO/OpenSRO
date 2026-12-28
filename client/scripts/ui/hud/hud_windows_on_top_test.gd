extends SceneTree

## Round 1255: the game windows are drawn over, and take the clicks of, the
## pets' status pictures and command icons, the target window, the area banner
## and the Ping / FPS box, and the COS window is one of them. Before, opening
## the COS window raised HudCos as a whole over HudPanels, and its pictures and
## icons stayed over every window. World3D's own order is rebuilt here, and real
## mouse events are pushed through the viewport. No archive is needed:
##   godot4 --headless --path client --script res://scripts/ui/hud/hud_windows_on_top_test.gd

const PANELS_PATH := "res://scripts/ui/hud/hud_panels.gd"
const WORLD_PATH := "res://scripts/World3D.gd"

var _failures := 0
var _hit := ""

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	await _run()
	print("ALL PASS" if _failures == 0 else "FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)

func _press(at: Vector2) -> String:
	_hit = ""
	for pressed in [true, false]:
		var motion := InputEventMouseMotion.new()
		motion.position = at
		motion.global_position = at
		get_root().push_input(motion)
		var ev := InputEventMouseButton.new()
		ev.button_index = MOUSE_BUTTON_LEFT
		ev.pressed = pressed
		ev.position = at
		ev.global_position = at
		get_root().push_input(ev)
	return _hit

func _name_hits(c: Control, called: String) -> void:
	c.gui_input.connect(func(e: InputEvent) -> void:
		if e is InputEventMouseButton and (e as InputEventMouseButton).pressed:
			_hit = called)

func _hud_part(ui: Control, called: String, rect: Rect2) -> Control:
	var c := Control.new()
	c.name = called
	c.position = rect.position
	c.size = rect.size
	c.mouse_filter = Control.MOUSE_FILTER_STOP
	_name_hits(c, called)
	ui.add_child(c)
	return c

func _window(panels: Control, called: String, at: Vector2) -> HudWindow:
	var w := HudWindow.new()
	w.name = called
	w.visible = false
	panels.add_child(w)
	(panels.get("_windows") as Dictionary)[called] = w
	w.position = at
	w.size = Vector2(300, 300)
	w.mouse_filter = Control.MOUSE_FILTER_STOP
	_name_hits(w, called)
	return w

func _show(w: Control) -> void:
	w.show()
	w.move_to_front()

func _run() -> void:
	await process_frame
	get_root().size = Vector2i(1280, 720)
	await process_frame
	var ui := Control.new()
	ui.set_anchors_preset(Control.PRESET_FULL_RECT)
	ui.mouse_filter = Control.MOUSE_FILTER_IGNORE
	get_root().add_child(ui)
	# World3D's order: the map, HudCos, HudPanels, then the banner, the target
	# window and a Ping / FPS box switched on later.
	var map := _hud_part(ui, "Map", Rect2(200, 100, 700, 500))
	map.hide()
	var cos := HudCos.new(null)
	ui.add_child(cos)
	cos.setup({"screen_width": func() -> int: return 1280})
	var panels: Control = (load(PANELS_PATH) as GDScript).new(null)
	ui.add_child(panels)
	panels.set("hud_cos", cos)
	cos.host_window_in(panels)
	var region := _hud_part(ui, "Region", Rect2(500, 60, 200, 80))
	var target := _hud_part(ui, "Target", Rect2(500, 0, 200, 60))
	var box := _hud_part(ui, "PingFps", Rect2(1000, 20, 87, 54))
	panels.set("world_map", map)
	for part in [region, target, box]:
		panels.call("put_under", part)
	await process_frame
	var d := CosNet.Data.new()
	d.uid = 7
	d.ref_id = 6002
	d.kind = CosNet.KIND_ABILITY
	d.inv_size = 28
	cos.add_cos(d)
	var status := cos.status_of(7)
	status.position = Vector2(1000, 20)
	status.size = Vector2(44, 44)
	status.mouse_filter = Control.MOUSE_FILTER_STOP
	_name_hits(status, "Status")

	var order: Array = ui.get_children().map(func(n: Node) -> String: return String(n.name))
	_check(ui.get_child(ui.get_child_count() - 1) == panels, "the windows stand over every fixed part (%s)" % str(order))
	_check(box.get_index() > cos.get_index(), "the Ping / FPS box stands over the pets' pictures and icons")
	_check(cos.window.get_parent() == panels, "the COS window is one of the windows")
	_check(_press(Vector2(1010, 30)) == "PingFps", "a press where the box covers a pet's picture goes to the box (got %s)" % _hit)

	var bag := _window(panels, "Bag", Vector2(960, 10))
	var skills := _window(panels, "Skills", Vector2(480, 10))
	_show(bag)
	_check(_press(Vector2(1010, 30)) == "Bag", "the bag covers both (got %s)" % _hit)

	# The COS window opened: before, this put the picture over the bag.
	cos.window.open_for(d, 0, Vector2(700, 200))
	cos.window.position = Vector2(700, 200)
	cos.window.size = Vector2(300, 300)
	cos.window.mouse_filter = Control.MOUSE_FILTER_STOP
	_name_hits(cos.window, "CosWindow")
	_check(cos.window.is_visible_in_tree(), "the COS window is open")
	_check(cos.get_index() < panels.get_index(), "opening it leaves the pets' pictures and icons below the windows")
	_check(_press(Vector2(1010, 30)) == "Bag", "the bag still covers the pet's picture (got %s)" % _hit)
	_show(cos.window)
	var shared := Vector2(980, 250)
	_check(panels.call("_topmost_window_at", shared) == null and not bool(panels.call("_over_window", "Bag", shared)),
		"where the COS window is in front, a drop is not the bag's")
	_check(cos.window.covers(shared) and _press(shared) == "CosWindow", "... and a press is the COS window's (got %s)" % _hit)
	_check(_press(Vector2(1100, 250)) == "Bag" and _press(shared) == "Bag", "a press on the bag brings it over the COS window (got %s)" % _hit)
	_check(bool(panels.call("_over_window", "Bag", shared)), "... and a drop there is the bag's")
	_show(skills)
	_check(_press(Vector2(600, 30)) == "Skills" and _press(Vector2(600, 100)) == "Skills",
		"the skills window covers the target window and the area banner (got %s)" % _hit)

	# The world map raises itself as it opens; a window opened later covers it.
	skills.hide()
	map.show()
	map.move_to_front()
	_check(_press(Vector2(890, 400)) == "Map", "the map just opened is over the windows (got %s)" % _hit)
	skills.show()
	skills.move_to_front()
	_check(_press(Vector2(600, 200)) == "Skills", "a window opened after it is over the map (got %s)" % _hit)
	_check(map.get_index() > cos.get_index() and map.get_index() > box.get_index(), "... which stays over the fixed parts")

	cos.remove_cos(7)
	_check(not cos.window.visible, "the COS window closes with its COS")
	cos.add_cos(d)
	_check(cos.get_index() < panels.get_index() and cos.window.get_parent() == panels, "a COS summoned again changes none of it")
	_world_calls()
	ui.queue_free()
	await process_frame

## World3D makes the same calls (it cannot run here).
func _world_calls() -> void:
	var src := (load(WORLD_PATH) as GDScript).source_code
	_check(src.contains("_hud_cos.host_window_in(_hud_panels)"), "World3D puts the COS window among the windows")
	var at := src.find("func _order_hud_under_windows(")
	var body := src.substr(at, src.find("\n\n", at) - at) if at >= 0 else ""
	_check(body.contains("[_hud_region, _hud_target, _ping_fps]") and src.contains("_hud_panels.world_map = _hud_worldmap"), "... and the fixed parts under them")
	_check(src.count("_order_hud_under_windows()") >= 3, "... at the end of the set-up and when the box is switched on")
