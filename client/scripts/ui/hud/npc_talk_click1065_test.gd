extends SceneTree
## Round 1065: a click on a talk line counts in the frame its text was drawn
## anew, and the same line hovered again draws nothing.

var _failed := 0
var _clicked := ""

func _check(ok: bool, what: String) -> void:
	print(("ok   " if ok else "FAIL ") + what)
	if not ok:
		_failed += 1

func _click(at: Vector2) -> String:
	_clicked = ""
	for pressed in [true, false]:
		var ev := InputEventMouseButton.new()
		ev.button_index = MOUSE_BUTTON_LEFT
		ev.pressed = pressed
		ev.position = at
		ev.global_position = at
		root.push_input(ev, true)
	return _clicked

func _initialize() -> void:
	await process_frame
	root.size = Vector2i(1024, 768)
	var view: GDScript = load("res://scripts/ui/hud/npc_talk_view.gd")
	var window: Control = (load("res://scripts/ui/hud/hud_window.gd") as GDScript).new()
	root.add_child(window)
	var body: RichTextLabel = view.compose(window, null)
	body.meta_clicked.connect(func(meta: Variant) -> void: _clicked = str(meta))
	view.show_lines(window, PackedStringArray(["Hello.", "", "[url=one]1. One[/url]", "[url=two]2. Two[/url]"]))
	for i in 3:
		await process_frame
	var line := func(n: int) -> Vector2:
		return body.global_position + Vector2(12, body.get_line_offset(n) + 8.0)
	var one: Vector2 = line.call(2)
	var two: Vector2 = line.call(3)
	_check(_click(one) == "one", "a click on the first line, the text at rest")
	body.meta_hover_started.emit("one")
	_check(_click(one) == "one", "a click in the frame the line lit up")
	body.meta_hover_started.emit("two")
	_check(_click(two) == "two", "a click in the frame the mouse came to the next line")
	_check(body.text.contains(view.COLOUR_MENU_ACTIVE.to_html(false)), "the hovered line is lit")
	body.text = "untouched"
	body.meta_hover_started.emit("two")
	_check(body.text == "untouched", "the same line hovered again draws nothing")
	body.mouse_exited.emit()
	_check(not body.text.contains(view.COLOUR_MENU_ACTIVE.to_html(false)) and body.text != "untouched",
		"the mouse gone, no line is lit")
	print("npc_talk_click1065_test: %s" % ("ALL PASS" if _failed == 0 else "%d failed" % _failed))
	quit(1 if _failed > 0 else 0)
