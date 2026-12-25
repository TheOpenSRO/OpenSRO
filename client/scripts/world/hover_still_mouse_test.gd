extends SceneTree

## Round 1089: the hover re-tests what is under a still mouse, so a window
## opened there turns the cursor without waiting for a motion. The probe is a
## zero-relative motion pushed through the viewport, so a STOP window consumes
## it and the world gets it only when nothing covers the point (docs/TODO.md).
##
## Run headless: godot --headless --path client --script res://scripts/world/hover_still_mouse_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

class Probe extends Node:
	var reached := false
	var positions: Array = []
	func _input(event: InputEvent) -> void:
		if event is InputEventMouseMotion:
			positions.append((event as InputEventMouseMotion).position)
	func _unhandled_input(event: InputEvent) -> void:
		if event is InputEventMouseMotion:
			reached = true

func _probe(at: Vector2) -> bool:
	var probe := Probe.new()
	root.add_child(probe)
	root.push_input((load("res://scripts/World3D.gd") as GDScript).hover_probe_event(at, 0))
	var got := probe.reached
	probe.queue_free()
	return got

func _initialize() -> void:
	var world_script := load("res://scripts/World3D.gd") as GDScript
	_check(world_script != null and world_script.has_method("hover_probe_event"),
		"World3D.hover_probe_event exists")
	_check(world_script.has_method("push_hover_probe"), "World3D.push_hover_probe exists")
	var ev: InputEventMouseMotion = world_script.hover_probe_event(Vector2(12, 34), 3)
	_check(ev.position == Vector2(12, 34) and ev.global_position == Vector2(12, 34),
		"the probe carries the mouse point")
	_check(ev.relative == Vector2.ZERO and ev.button_mask == 3,
		"an unchanged position and the held buttons")

	# The headless root is 64 x 64: the window sits inside it and the second
	# point is off both the window and the root's edge.
	var window := Panel.new()
	window.mouse_filter = Control.MOUSE_FILTER_STOP
	window.position = Vector2(10, 10)
	window.size = Vector2(30, 30)
	root.add_child(window)
	await process_frame

	_check(not _probe(Vector2(20, 20)),
		"a still mouse over a window does not reach the world")
	_check(_probe(Vector2(55, 55)),
		"a still mouse off every window reaches the world")
	window.visible = false
	_check(_probe(Vector2(20, 20)),
		"a window closed under a still mouse gives the world the point back")

	# Round 1089 review: at a UI scale the pushed probe must stay on the point
	# it was given; push_input's default would divide it by the scale again.
	root.content_scale_factor = 2.0
	var p := Probe.new()
	root.add_child(p)
	for i in 3:
		world_script.push_hover_probe(root, Vector2(900, 600), 0)
	_check(p.positions.size() == 3 and p.positions[0] == Vector2(900, 600) \
			and p.positions[1] == Vector2(900, 600) and p.positions[2] == Vector2(900, 600),
		"at UI scale 2.0 the probe keeps its position (got %s)" % str(p.positions))
	root.content_scale_factor = 1.0
	p.queue_free()

	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILED %d" % _failures)
	quit(1 if _failures > 0 else 0)
