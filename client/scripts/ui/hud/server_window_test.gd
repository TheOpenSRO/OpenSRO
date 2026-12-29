extends SceneTree

## Round 949 (OURS): the UI hook in the client -- UiHookNet's bytes (the
## server's uihook.go writes and reads the same), and with the box's archive
## the HUD's side (ServerUi, ServerWindow): no button with no menu, the menu,
## a window with every block kind, the mark, a replace in place, a press with
## inputs and picks, the player's close and the server's, HUD lines and their
## countdown, a 200-row table drawn ten rows at a time, and the HUD built
## again (a zone load) with everything back where the player left it.
##   godot --headless --path client --script res://scripts/ui/hud/server_window_test.gd

const MEDIA := "/opt/sro-files/client/Media.pk2"

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok   ", msg)
	else:
		_failures += 1
		print("FAIL ", msg)

func _initialize() -> void:
	await _run()
	print("ALL PASS" if _failures == 0 else "%d FAILURES" % _failures)
	quit(1 if _failures > 0 else 0)

func _run() -> void:
	await process_frame
	_test_bytes()
	_test_state()
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the HUD checks (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	root.size = Vector2i(1280, 720)
	_builder = UiBuilder.new(pk2, null)
	await _test_hud()

# --- the bytes -------------------------------------------------------------------------

static func s(text: String) -> PackedByteArray:
	var out := PackedByteArray()
	var b := text.to_utf8_buffer()
	out.resize(2)
	out.encode_u16(0, b.size())
	out.append_array(b)
	return out

static func menu_bytes(entries: Array) -> PackedByteArray:
	var out := PackedByteArray([entries.size()])
	for e in entries:
		out.append_array(s(e[0]))
		out.append_array(s(e[1]))
	return out

static func window_bytes(id: String, doc: Dictionary) -> PackedByteArray:
	return s(id) + s(JSON.stringify(doc))

static func hud_bytes(id: String, text: String, ms: int = -1) -> PackedByteArray:
	var out := PackedByteArray([1]) + s(id) + s(text)
	out.append(1 if ms >= 0 else 0)
	var n := out.size()
	out.resize(n + 4)
	out.encode_u32(n, maxi(ms, 0))
	return out

static func hud_off(id: String) -> PackedByteArray:
	return PackedByteArray([0]) + s(id) + s("") + PackedByteArray([0, 0, 0, 0, 0])

func _test_bytes() -> void:
	# Each layout as uihook_test.go has it.
	_check(UiHookNet.encode_menu_pick("events") == PackedByteArray([1]) + s("events"), "0x0145 kind 1")
	_check(UiHookNet.encode_closed("w") == PackedByteArray([3]) + s("w"), "0x0145 kind 3")
	var a := UiHookNet.encode_action("w", "ok", {"b": "", "a": "x"}, {"p": 3})
	var want := PackedByteArray([2]) + s("w") + s("ok") + PackedByteArray([2]) + s("a") + s("x") + s("b") + s("") + PackedByteArray([1]) + s("p") + PackedByteArray([3, 0])
	_check(a == want, "0x0145 kind 2, ids sorted (got %s)" % a.hex_encode())
	var m = UiHookNet.decode_menu(menu_bytes([["events", "Events"], ["rank", "Rankings"]]))
	_check(m is Array and m.size() == 2 and m[1]["label"] == "Rankings", "0x0141 (got %s)" % str(m))
	_check(UiHookNet.decode_menu(PackedByteArray([0])) == [], "0x0141 empty")
	_check(UiHookNet.decode_menu(PackedByteArray([2, 1, 0])) == null, "a short 0x0141")
	var w := UiHookNet.decode_window(window_bytes("w1", {"title": "T", "blocks": []}))
	_check(w.get("id") == "w1" and w["doc"]["title"] == "T", "0x0142")
	_check(UiHookNet.decode_window(s("w1") + s("[1,2]")).is_empty(), "0x0142 not a window")
	_check(UiHookNet.decode_window(s("w1") + s("{nope")).is_empty(), "0x0142 not JSON")
	var h := UiHookNet.decode_hud(hud_bytes("ev", "Ends in {time}", 65000))
	_check(h.get("set") == true and h["id"] == "ev" and h["countdown"] == true and int(h["ms"]) == 65000, "0x0144 (got %s)" % str(h))
	_check(UiHookNet.decode_hud(hud_off("ev"))["set"] == false, "0x0144 removed")
	_check(UiHookNet.countdown_words(65000) == "1:05" and UiHookNet.countdown_words(3_725_000) == "1:02:05" and UiHookNet.countdown_words(-5) == "0:00"
		and UiHookNet.countdown_words(1) == "0:01", "the countdown's words")

class Host extends Node:
	var handlers := {}
	func register_handler(op: int, h: Callable) -> void:
		handlers[op] = h

func _test_state() -> void:
	var n := UiHookNet.new()
	var sent: Array = []
	n.send = func(op: int, body: PackedByteArray) -> void: sent.append([op, body])
	var host := Host.new()
	n.register_with(host)
	_check(host.handlers.has(UiHookNet.OP_MENU) and host.handlers.has(UiHookNet.OP_HUD), "the handlers")
	n.hello()
	_check(sent.size() == 1 and sent[0][0] == 0x0140 and sent[0][1] == PackedByteArray([1]), "0x0140 {1}")
	for i in 9:
		n.handle_window(window_bytes("w%d" % i, {"title": "T", "blocks": []}))
	_check(n.windows.size() == 8 and not n.windows.has("w8"), "at most eight windows")
	for i in 5:
		n.handle_hud(hud_bytes("h%d" % i, "line"))
	_check(n.hud.size() == 4, "at most four HUD lines")
	n.handle_hud(hud_bytes("h0", "Event {time} left", 90000))
	var t := n.hud_text("h0", Time.get_ticks_msec())
	_check(t == "Event 1:30 left" or t == "Event 1:29 left", "{time} becomes the countdown (%s)" % t)
	n.handle_hud(hud_bytes("h1", "Ends in", 5000))
	_check(n.hud_text("h1", Time.get_ticks_msec()).begins_with("Ends in 0:0"), "no {time}: the countdown follows")
	n.player_closed("w1")
	_check(not n.windows.has("w1") and sent[-1][0] == 0x0145 and sent[-1][1] == UiHookNet.encode_closed("w1"), "the player's close is reported")
	var closed: Array = []
	n.window_closed.connect(func(id: String) -> void: closed.append(id))
	n.reset()
	_check(n.windows.is_empty() and n.hud.is_empty() and n.menu.is_empty() and closed.size() == 7 and not n.hello_sent, "reset forgets everything")
	host.free()

# --- the HUD -------------------------------------------------------------------------------

var _builder: UiBuilder

const EVERY := {"title": "Every kind", "blocks": [
	{"kind": "text", "text": "Line one\nLine two"},
	{"kind": "tabs", "tabs": [
		{"label": "First", "blocks": [
			{"kind": "table", "columns": ["Rank", "Name", "Points"], "rows": [["1", "Aria", "900"], ["2", "Bram", "850"]]},
			{"kind": "list", "id": "pick", "items": ["One", "Two", "Three"]}]},
		{"label": "Second", "blocks": [
			{"kind": "input", "id": "name", "label": "Name", "max": 12},
			{"kind": "table", "id": "row", "columns": ["A", "B"], "rows": [["a", "1"], ["b", "2"]], "pick": true}]}]},
	{"kind": "buttons", "buttons": [{"id": "ok", "label": "OK"}, {"id": "cancel", "label": "Cancel"}]}]}

func _panels() -> Control:
	var panels_script: GDScript = load("res://scripts/ui/hud/hud_panels.gd")
	var p: Control = panels_script.new(_builder)
	root.add_child(p)
	return p

func _frames(n: int = 3) -> void:
	for i in n:
		await process_frame

## Round 1181: the auto-equip entry is a button of its own; without its art
## it is an entry of the menu like any other.
func _test_auto(net: UiHookNet, ui: ServerUi, sent: Array) -> void:
	var auto := [ServerUi.AUTO_ENTRY, "Auto-equip"]
	# As Godot names the node: without the dot.
	var entry_node := ("ServerMenuEntry_" + ServerUi.AUTO_ENTRY).validate_node_name()
	sent.clear()
	ui.auto_art = [null, null, null]
	net.handle_menu(menu_bytes([auto, ["rank", "Rankings"]]))
	await _frames()
	_check(ui.auto_icon == null and ui.icon.visible and ui.open_menu().find_child(entry_node, true, false) != null,
		"no art: auto-equip is in the menu")
	ui.menu_window.hide()
	ui.auto_art = [1, 2, 3].map(func(_i: int) -> Texture2D: return ImageTexture.create_from_image(Image.create_empty(32, 32, false, Image.FORMAT_RGBA8)))
	net.handle_menu(menu_bytes([auto, ["rank", "Rankings"]]))
	await _frames()
	var b := ui.auto_icon
	_check(b != null and b.visible and [b.texture_normal, b.texture_hover, b.texture_pressed] == ui.auto_art, "auto-equip: its own button, three pictures")
	if b == null:
		return
	_check(b.get_global_rect() == Rect2(MinimapButtons.slot_position(Vector2(1280, 720), MinimapButtons.for_host(ui.host).shown().size()), ServerUi.ICON_SIZE) and not b.get_global_rect().intersects(ui.icon.get_global_rect()),
		"after the shown icons (%s)" % str(b.get_global_rect()))
	var mw := ui.open_menu()
	await _frames()
	_check(mw.find_child("ServerMenuEntry_rank", true, false) != null and mw.find_child(entry_node, true, false) == null, "the menu does not have it twice")
	mw.hide()
	b.pressed.emit()
	b.pressed.emit()
	_check(sent.size() == 1 and sent[0][1] == UiHookNet.encode_menu_pick(ServerUi.AUTO_ENTRY), "a press, and one right after it: reported once")
	net.handle_menu(menu_bytes([auto]))
	await _frames()
	_check(b.visible and not ui.icon.visible and ui.open_menu() == null, "alone: no menu button")
	net.handle_menu(PackedByteArray([0]))
	await _frames()
	_check(not b.visible and not ui.icon.visible, "an empty menu: both go")
	sent.clear()

func _test_hud() -> void:
	var net := UiHookNet.new()
	var sent: Array = []
	net.send = func(op: int, body: PackedByteArray) -> void: sent.append([op, body])
	var panels := _panels()
	var ui: ServerUi = panels.call("attach_server_ui", net)
	await _frames()
	# No tool, nothing: no icon, no window, no line, nothing sent.
	_check(ui.icon == null and ui.windows.is_empty() and ui.hud_shown().is_empty() and panels.find_child(ServerUi.ICON_NODE, true, false) == null,
		"no menu: no button, nothing on screen")
	_check(sent.is_empty(), "nothing sent")

	# The menu: the icon in the alarm column's slot 4; a pick is reported and closes the menu.
	net.handle_menu(menu_bytes([["events", "Events"], ["rank", "Rankings"], ["title", "Titles"]]))
	await _frames()
	_check(ui.icon != null and ui.icon.visible and ui.icon.texture_normal != null and ui.icon.get_meta("art", "") == ServerUi.ICON_ART[0], "a menu: the icon (art %s)" % str(ui.icon.get_meta("art", "")) if ui.icon != null else "no icon")
	_check(ui.icon.get_global_rect().position == MinimapButtons.slot_position(Vector2(1280, 720), MinimapButtons.for_host(ui.host).shown().find(ui.icon) + 1), "the icon's slot (%s)" % str(ui.icon.get_global_rect()))
	ui.icon.pressed.emit()
	await _frames()
	var mw := ui.menu_window
	_check(mw != null and mw.visible and mw.find_child("ServerMenuEntry_rank", true, false) != null and mw.find_child(ServerWindow.MARK_NODE, true, false) != null,
		"the menu window: its entries and the mark")
	# Each entry its own place, inside the view (the layout's model button has
	# no size: the art's).
	var view := mw.find_child("ServerView", true, false) as Control
	var rects: Array[Rect2] = []
	for id in ["events", "rank", "title"]:
		rects.append((mw.find_child("ServerMenuEntry_" + id, true, false) as Control).get_global_rect())
	var apart := not rects[0].intersects(rects[1]) and not rects[0].intersects(rects[2]) and not rects[1].intersects(rects[2])
	var inside := view != null and rects.all(func(r: Rect2) -> bool: return view.get_global_rect().grow(0.5).encloses(r))
	_check(apart and inside and rects[0].size.x >= 100.0, "the menu's entries apart, inside the view (%s)" % str(rects))
	(mw.find_child("ServerMenuEntry_rank", true, false) as BaseButton).pressed.emit()
	_check(sent.size() == 1 and sent[0][1] == UiHookNet.encode_menu_pick("rank") and not mw.visible, "a pick: reported, the menu closes")
	net.handle_menu(PackedByteArray([0]))
	await _frames()
	_check(not ui.icon.visible, "an empty menu: the button goes")
	await _test_auto(net, ui, sent)

	# A window with every kind.
	net.handle_window(window_bytes("every", EVERY))
	await _frames()
	var w := ui.window("every")
	_check(w != null and w.visible and w.name == "Window_server_every", "the window is up")
	if w == null:
		return
	var st := w.state()
	_check(st["title"] == "Every kind" and st["mark"] == Locale.t(ServerWindow.MARK_TEXT), "its title and the mark (%s)" % str(st["mark"]))
	_check(st["tabs"] == ["First", "Second"] and st["tab"] == 0, "the tabs")
	_check(st["grids"].has("pick") and st["grids"].has("row") and st["grids"].has("table0"), "the table, the list, the pickable table (%s)" % str(st["grids"].keys()))
	_check(st["grids"]["table0"]["shown"] == ["1", "2"], "the table's rows")
	_check(st["inputs"]["name"]["max"] == 12, "the input's max")
	_check(w.find_child("ServerButton_ok", true, false) != null and w.find_child("ServerButton_cancel", true, false) != null, "the buttons")
	_check((w.find_child("ServerPage1", true, false) as Control).visible == false, "the second tab hidden")
	var rect := w.get_global_rect()
	_check(rect.size.x == ServerWindow.WIDTH and rect.size.y <= ServerWindow.MAX_HEIGHT, "its size (%s)" % str(rect.size))

	# The player works: the second tab, a name, a row, a list pick; then OK.
	(w.find_child("ServerTab1", true, false) as BaseButton).pressed.emit()
	(w.find_child("ServerInput_name", true, false) as LineEdit).text = "Arion"
	w.pick("row", 1)
	w.pick("pick", 2)
	w.position = Vector2(100, 120)
	(w.find_child("ServerButton_ok", true, false) as BaseButton).pressed.emit()
	_check(sent[-1][0] == 0x0145 and sent[-1][1] == UiHookNet.encode_action("every", "ok", {"name": "Arion"}, {"row": 1, "pick": 2}),
		"OK: the inputs and the picks (%s)" % sent[-1][1].hex_encode())

	# The tool replaces it: same place, same tab, the typed text and the pick kept.
	var again: Dictionary = EVERY.duplicate(true)
	again["title"] = "Every kind, again"
	net.handle_window(window_bytes("every", again))
	await _frames()
	var w2 := ui.window("every")
	st = w2.state()
	_check(w2 == w and st["title"] == "Every kind, again" and w2.position == Vector2(100, 120) and st["tab"] == 1
		and st["inputs"]["name"]["text"] == "Arion" and st["picks"]["row"] == 1 and st["picks"]["pick"] == 2,
		"replaced in place, keeping place, tab, text, picks (%s)" % str(st))
	# A value given replaces the typed text; a tab gone falls back to the first.
	var third := {"title": "T", "blocks": [{"kind": "input", "id": "name", "value": "Set"}, {"kind": "tabs", "tabs": [{"label": "Other", "blocks": [{"kind": "text", "text": "x"}]}]}]}
	net.handle_window(window_bytes("every", third))
	await _frames()
	st = w.state()
	_check(st["inputs"]["name"]["text"] == "Set" and st["tab"] == 0, "a value wins over the typed text; the tab falls back")

	# 200 rows: ten on screen, the scroll moves them.
	var rows: Array = []
	for i in 200:
		rows.append(["%d" % (i + 1), "Name %d" % i, "x"])
	var t0 := Time.get_ticks_usec()
	net.handle_window(window_bytes("big", {"title": "Rankings", "blocks": [{"kind": "table", "id": "r", "pick": true, "columns": ["#", "Name", "Pts"], "rows": rows}]}))
	var built_us := Time.get_ticks_usec() - t0
	await _frames()
	var big := ui.window("big")
	st = big.state()
	_check(st["grids"]["r"]["rows"] == 200 and st["grids"]["r"]["labels"] == 30 and st["grids"]["r"]["shown"][0] == "1",
		"200 rows, 30 labels (%s)" % str(st["grids"]["r"]))
	big.scroll_grid("r", 190)
	_check(big.state()["grids"]["r"]["shown"][0] == "191" and big.state()["grids"]["r"]["shown"][9] == "200", "scrolled to the end")
	big.scroll_grid("r", 500)
	_check(big.state()["grids"]["r"]["first"] == 190, "the scroll stops at the end")
	print("perf: a 200-row window built in %.2f ms" % (built_us / 1000.0))
	_check(built_us < 200_000, "a 200-row window builds in under 200 ms (%d us)" % built_us)

	# The player's X: reported, gone. The server's close: gone.
	(w.find_child("CloseButton", true, false) as BaseButton).pressed.emit()
	await _frames()
	_check(ui.window("every") == null and sent[-1][1] == UiHookNet.encode_closed("every") and not net.windows.has("every"), "the X: reported and gone")
	net.handle_close(s("big"))
	await _frames()
	_check(ui.window("big") == null, "the server's close")

	# HUD lines: a countdown that counts by itself.
	net.handle_hud(hud_bytes("ev", "Event ends in {time}", 3000))
	net.handle_hud(hud_bytes("note", "Double drops tonight"))
	await _frames()
	var lines := ui.hud_shown()
	_check(lines.size() == 2 and String(lines[0]).begins_with("Event ends in 0:0") and lines[1] == "Double drops tonight", "the HUD lines (%s)" % str(lines))
	var first := String(lines[0])
	await create_timer(1.3).timeout
	_check(String(ui.hud_shown()[0]) != first, "the countdown moved (%s -> %s)" % [first, ui.hud_shown()[0]])
	net.handle_hud(hud_off("note"))
	await _frames()
	_check(ui.hud_shown().size() == 1, "a line removed")

	# A zone load: the HUD is built again; the windows and lines come back
	# where the player left them.
	net.handle_window(window_bytes("every", EVERY))
	await _frames()
	w = ui.window("every")
	(w.find_child("ServerTab1", true, false) as BaseButton).pressed.emit()
	(w.find_child("ServerInput_name", true, false) as LineEdit).text = "Kept"
	w.position = Vector2(300, 200)
	root.remove_child(panels)
	panels.queue_free()
	await _frames()
	var panels2 := _panels()
	var ui2: ServerUi = panels2.call("attach_server_ui", net)
	await _frames()
	var w3 := ui2.window("every")
	st = w3.state() if w3 != null else {}
	_check(w3 != null and w3.position == Vector2(300, 200) and st["tab"] == 1 and st["inputs"]["name"]["text"] == "Kept" and ui2.hud_shown().size() == 1,
		"after a zone load: the window, its place, tab and text, and the line (%s)" % str(st))
	# The logout drops everything.
	net.reset()
	await _frames()
	_check(ui2.windows.is_empty() and ui2.hud_shown().is_empty(), "the logout drops everything")
	root.remove_child(panels2)
	panels2.queue_free()
	await _frames()
