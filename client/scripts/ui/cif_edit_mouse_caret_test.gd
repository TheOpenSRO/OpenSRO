extends SceneTree

## Round 1053's review: a left press in a CifEdit places the caret under the
## pointer (OURS, the user's request; the original only gave focus). The
## column is measured on the shaped line the edit draws, so a password edit
## -- drawn as its mask characters -- lands under the pointer too, not where
## the hidden text would put it.
##
## Run headless: godot --headless --path client --script res://scripts/ui/cif_edit_mouse_caret_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _click(at: Vector2) -> void:
	for pressed in [true, false]:
		var m := InputEventMouseButton.new()
		m.button_index = MOUSE_BUTTON_LEFT
		m.pressed = pressed
		m.position = at
		m.global_position = at
		root.push_input(m)

## The global x of the caret when it sits at `col` (the shaped line's own
## carets through placement; the edit's origin added).
func _caret_at(e: CifEdit, col: int) -> float:
	e.caret_column = col
	var p := e.placement()
	return e.position.x + float(p["left"]) + float(p["advance"])

func _click_column(e: CifEdit, col: int) -> void:
	_click(Vector2(_caret_at(e, col), e.position.y + e.size.y * 0.5))
	await process_frame

func _run() -> void:
	var e := CifEdit.new()
	e.position = Vector2(100, 100)
	e.size = Vector2(300, 20)
	root.add_child(e)
	e.set_colour(Color8(250, 240, 200))
	e.text = "Hunting party"
	await process_frame

	await _click_column(e, 7)
	_check(e.caret_column == 7, "an ordinary text: a click puts the caret under the pointer (got %d)" % e.caret_column)
	_check(not e.has_selection(), "no range is selected by the click")

	e.caret_column = 13
	var p := e.placement()
	_click(Vector2(e.position.x + float(p["left"]) + float(p["text_w"]) + 30.0, e.position.y + e.size.y * 0.5))
	await process_frame
	_check(e.caret_column == 13, "a click past the end puts the caret at the end (got %d)" % e.caret_column)

	e.caret_column = 4
	p = e.placement()
	_click(Vector2(e.position.x + float(p["left"]) + 1.0, e.position.y + e.size.y * 0.5))
	await process_frame
	_check(e.caret_column == 0, "a click before the text puts the caret at the start (got %d)" % e.caret_column)

	# Password: drawn as its mask characters, so the click must measure those.
	e.secret = true
	e.text = "WWWWMMMMWWWW"
	await process_frame
	for col in [6, 9, 3]:
		await _click_column(e, col)
		_check(e.caret_column == col, "a password edit: a click at the caret %d lands there (got %d)" % [col, e.caret_column])

	e.queue_free()
	await process_frame
	if _failures == 0:
		print("ALL PASS")
	quit(1 if _failures > 0 else 0)

func _initialize() -> void:
	_run()
