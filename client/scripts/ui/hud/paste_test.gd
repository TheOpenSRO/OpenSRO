extends SceneTree
## Round 1314: every edit copies and pastes, those of several lines too; what is
## pasted is cleaned and cut to what the edit holds.
## Run: godot --headless --path . --script res://scripts/ui/hud/paste_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _initialize() -> void:
	_run.call_deferred()

func _key(code: Key, ctrl := false, shift := false, alt := false) -> InputEventKey:
	var k := InputEventKey.new()
	k.keycode = code
	k.ctrl_pressed = ctrl
	k.shift_pressed = shift
	k.alt_pressed = alt
	k.pressed = true
	return k

func _edit(takes := Callable()) -> TextEdit:
	var e := TextEdit.new()
	e.size = Vector2(300, 100)
	root.add_child(e)
	CifEdit.style_text_edit(e, Color.WHITE, takes)
	return e

func _run() -> void:
	_check(CifEdit.pastes(_key(KEY_V, true)) and CifEdit.pastes(_key(KEY_INSERT, false, true)) and not CifEdit.pastes(_key(KEY_V))
		and not CifEdit.pastes(_key(KEY_V, true, false, true)) and not CifEdit.pastes(null), "Ctrl+V and Shift+Insert paste, AltGr+V does not")
	var line := CifEdit.new()
	root.add_child(line)
	line.max_length = 10
	line.paste_text("one\r\ntwo" + char(0x202e) + char(7) + " three")
	_check(line.text == "one two th", "one line, cleaned, cut to the limit (got '%s')" % line.text)
	# A password is pasted, never copied. Where there is no clipboard (the
	# headless display) only the text is looked at.
	line.text = ""
	line.secret = true
	line.paste_text("hidden")
	DisplayServer.clipboard_set("other")
	line.call("_key", _key(KEY_A, true))
	line.call("_key", _key(KEY_C, true))
	line.call("_key", _key(KEY_X, true))
	_check(line.text == "hidden" and DisplayServer.clipboard_get() in ["", "other"], "a password is pasted but not copied or cut")

	var e := _edit()
	_check(e.selecting_enabled and e.shortcut_keys_enabled and not e.context_menu_enabled and not e.middle_mouse_paste_enabled,
		"several lines: marked and copied, no menu, no middle-button paste")
	CifEdit.paste_lines(e, "first\r\nsecond\rthird\tpart" + char(0x202e) + char(0x200b))
	_check(e.text == "first\nsecond\nthird part", "line breaks stay, a tab is a space, hidden signs go (got '%s')" % e.text.c_escape())
	e.select(0, 0, 0, 5)
	CifEdit.paste_lines(e, "1st")
	_check(e.text == "1st\nsecond\nthird part", "in place of the marked text (got '%s')" % e.text.c_escape())
	var words := "\ud55c\uad6d\uc5b4 \u0645\u0631\u062d\u0628\u0627 \U01F600 e\u0301"
	e.text = ""
	CifEdit.paste_lines(e, words)
	_check(e.text == words, "letters of any language stay")
	e.editable = false
	CifEdit.paste_lines(e, "x")
	_check(e.text == words, "a text that is only read takes nothing")

	var ten := _edit(func(s: String) -> bool: return s.length() <= 10)
	ten.text = "abc"
	ten.set_caret_column(0)
	CifEdit.paste_lines(ten, "0123456789")
	_check(ten.text == "0123456abc", "cut to the room there is, what was there stays (got '%s')" % ten.text)
	CifEdit.paste_lines(ten, "z")
	_check(ten.text == "0123456abc", "a full one takes nothing")
	var bytes := _edit(func(s: String) -> bool: return s.to_utf8_buffer().size() <= 10)
	CifEdit.paste_lines(bytes, "\ud55c".repeat(5))
	_check(bytes.text == "\ud55c".repeat(3), "a limit in bytes cuts between letters (got %d)" % bytes.text.length())
	var t0 := Time.get_ticks_msec()
	CifEdit.paste_lines(ten, "x".repeat(3000000))
	line.secret = false
	line.paste_text("y".repeat(3000000))
	_check(Time.get_ticks_msec() - t0 < 2000, "a huge clipboard takes no time (%d ms)" % (Time.get_ticks_msec() - t0))
	# A letter somebody clicked into leaves the game its keys, but for Ctrl+C.
	var hud: Control = load("res://scripts/ui/hud/hud_panels.gd").new() # its autoloads are there only now
	root.add_child(hud)
	e.grab_focus()
	_check(e.has_focus() and not hud.is_typing(), "a text that is only read does not take the game's keys")
	Input.parse_input_event(_key(KEY_CTRL, true))
	Input.flush_buffered_events()
	_check(hud.is_typing(), "but Ctrl+C")
	var up := _key(KEY_CTRL)
	up.pressed = false
	Input.parse_input_event(up)
	Input.flush_buffered_events()
	e.editable = true
	_check(hud.is_typing(), "one that is written in takes them")
	hud.free()
	# The keys themselves, where there is a clipboard.
	DisplayServer.clipboard_set("one\ntwo")
	if DisplayServer.clipboard_get() == "one\ntwo":
		var notice := _edit(func(s: String) -> bool: return s.length() <= 100)
		notice.grab_focus()
		for k: InputEventKey in [_key(KEY_V, true), _key(KEY_A, true), _key(KEY_C, true)]:
			root.push_input(k)
			await process_frame
		_check(notice.text == "one\ntwo" and notice.get_selected_text() == "one\ntwo", "Ctrl+V pastes once and Ctrl+A marks (got '%s')" % notice.text.c_escape())
		notice.editable = false
		DisplayServer.clipboard_set("before")
		root.push_input(_key(KEY_C, true))
		await process_frame
		_check(DisplayServer.clipboard_get() == "one\ntwo", "Ctrl+C copies a text that is only read (got '%s')" % DisplayServer.clipboard_get().c_escape())
		root.push_input(_key(KEY_V, true))
		root.push_input(_key(KEY_X, true))
		await process_frame
		_check(notice.text == "one\ntwo", "and Ctrl+V and Ctrl+X leave it")
		line.secret = true
		line.text = ""
		line.max_length = 0
		line.grab_focus()
		for k: InputEventKey in [_key(KEY_V, true), _key(KEY_A, true)]:
			root.push_input(k)
			await process_frame
		DisplayServer.clipboard_set("before")
		root.push_input(_key(KEY_C, true))
		await process_frame
		_check(line.text == "one two" and DisplayServer.clipboard_get() == "before", "a password: pasted, not copied (got '%s')" % DisplayServer.clipboard_get())
	else:
		print("SKIP the keys (no clipboard here)")
	print("paste_test: %s" % ("ALL PASS" if _failures == 0 else "%d wrong" % _failures))
	quit(1 if _failures > 0 else 0)
