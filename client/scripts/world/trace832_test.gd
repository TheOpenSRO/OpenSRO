extends SceneTree

## Round 832: the trace's wire (ActionNet), the selection a trace names, the
## Ping / FPS box's arithmetic, and -- against the real Media.pk2 when the
## box has it -- the Option window's Extra tab and the target menu built from
## their .2dt files.
##   godot4 --headless --path client --script res://scripts/world/trace832_test.gd

const MEDIA := "/opt/sro-files/client/Media.pk2"

var _failures := 0

class FakeNet extends Node:
	signal ping_echo(token: int)
	var sent: Array[int] = []
	func is_connected_to_server() -> bool:
		return true
	func send_ping(token: int) -> void:
		sent.append(token)

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_wire()
	_targets()
	_queue_order()
	_counter()
	await _ping()
	await _archive()
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

func _wire() -> void:
	_check(ActionNet.encode_trace(0x01020304) == PackedByteArray([1, 3, 1, 4, 3, 2, 1]),
		"the trace is 0x7074 [01 03 01 <u32>] (0x793b00 case 1003)")
	_check(ActionNet.encode_cancel() == PackedByteArray([2]), "the cancel is [02] (0x78f8d0)")
	var started := ActionNet.decode_result(PackedByteArray([1, 1]))
	var err := ActionNet.decode_result(PackedByteArray([3, 0, 0x04, 0x40]))
	_check(started == {"result": 1, "depth": 1, "code": 0} and err == {"result": 3, "depth": 0, "code": 0x4004},
		"0xB074 is {result, depth} and a u16 code after a 3 (0x880b60)")
	_check(ActionNet.decode_result(PackedByteArray([3, 0])).is_empty() and ActionNet.decode_result(PackedByteArray([1])).is_empty(),
		"a short answer decodes to nothing")
	_check(not ActionNet.ERROR_LINES.has(0x4004) and not ActionNet.ERROR_LINES.has(0x4003)
		and ActionNet.ERROR_LINES[0x4005] == "UIIT_MSG_COS_BAN_FOLLOW_COS", "0x4003 / 0x4004 show nothing (0x7baf0d)")
	_check(ActionNet.decode_ping_echo(ActionNet.encode_ping(77)) == 77 and ActionNet.decode_ping_echo(PackedByteArray([1])) == -1,
		"the ping's token comes back as it went")

func _targets() -> void:
	var W = load("res://scripts/World3D.gd")
	_check(W.trace_target_of(42, 7, true) == 42, "another player selected: their id")
	_check(W.trace_target_of(7, 7, false) == 7, "this player selected: its own id, as retail sends whatever is selected")
	_check(W.trace_target_of(42, 7, false) == 0 and W.trace_target_of(-1, 7, false) == 0,
		"a monster or nothing: 0, which names no one (OpenSRO's ids overlap)")

## The trace queued behind an attack (depth 2): it waits for the attack's
## {2, 1}, starts then, and a click at depth 1 ends it.
func _queue_order() -> void:
	var w = load("res://scripts/World3D.gd").new()
	w._trace_sent = 42
	w._on_action_result(ActionNet.RESULT_STARTED, 2, 0)
	_check(w._trace.is_empty() and w._trace_pending == 42,
		"a depth-2 trace waits behind the attack")
	w._player_attack_clip = true
	w._player_one_shot = BanReader.ParsedAnimation.new()
	_check(not w._cancel_attack_for_click() and w._trace_pending == 42,
		"a ground click sends no cancel while the trace waits")
	w._trace_pending = -1
	_check(w._cancel_attack_for_click(), "the same click cancels an attack with nothing behind it")
	w._trace_pending = 42
	w._player_one_shot = null
	w._player_attack_clip = false
	w._on_action_result(ActionNet.RESULT_ENDED, 0, 0)
	_check(w._trace.is_empty() and w._trace_pending == -1,
		"the queue emptied {2, 0} clears the waiting trace")
	w._trace_sent = 42
	w._on_action_result(ActionNet.RESULT_STARTED, 2, 0)
	w._reset_walk_for_entry()
	_check(w._trace.is_empty() and w._trace_pending == -1,
		"a world entry clears the waiting trace")
	w._trace_sent = 42
	w._on_action_result(ActionNet.RESULT_STARTED, 2, 0)
	w._on_action_result(ActionNet.RESULT_ENDED, 1, 0)
	_check(not w._trace.is_empty() and int(w._trace.get("target", -1)) == 42 and w._trace_pending == -1,
		"the attack's {2, 1} starts the queued trace")
	w._action_depth = 1
	w._cancel_action_for_click()
	_check(w._trace.is_empty(), "a click at depth 1 ends the running trace")
	w.free()

func _counter() -> void:
	_check(PingFpsCounter.fps_of(30, 0.5) == 60 and PingFpsCounter.fps_of(0, 0.0) == 0, "frames over the half second")
	_check(PingFpsCounter.clamp_into(Vector2(-5, 900), Vector2(800, 600)) == Vector2(0, 600 - PingFpsCounter.BOX_SIZE.y)
		and PingFpsCounter.clamp_into(Vector2(790, 10), Vector2(800, 600)) == Vector2(800 - PingFpsCounter.BOX_SIZE.x, 10),
		"the box stays inside the view")
	_check(PingFpsCounter.BOX_SIZE == Vector2(87, 54) and PingFpsCounter.BORDER_LIGHT == Color8(185, 168, 115),
		"the reference's 87 x 54 box and its beige line (MEASURED, 2x video)")

## A ping goes out every PING_PERIOD_S; its echo sets the shown time; an
## echo of a token never sent is ignored.
func _ping() -> void:
	var net := FakeNet.new()
	root.add_child(net)
	var box := PingFpsCounter.new()
	box.net = net
	root.add_child(box)
	await process_frame
	await process_frame
	_check(net.sent.size() == 1, "the first ping goes out at once (got %d)" % net.sent.size())
	_check(box.ping_ms() == -1, "no time before the echo")
	net.ping_echo.emit(999)
	_check(box.ping_ms() == -1, "a stray echo is ignored")
	if not net.sent.is_empty():
		net.ping_echo.emit(net.sent[0])
	_check(box.ping_ms() >= 0, "the echo sets the time (%d ms)" % box.ping_ms())
	box.queue_free()
	net.queue_free()

func _archive() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the archive checks (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	root.size = Vector2i(1280, 720)
	var builder := UiBuilder.new(pk2, null)
	# The Extra tab.
	var saved_ping = ClientSettings.get_value(ClientSettings.SECTION_EXTRA, ClientSettings.KEY_PING_FPS, null)
	var saved_xp = ClientSettings.get_value(ClientSettings.SECTION_EXTRA, ClientSettings.KEY_EXCHANGE_PORTRAITS, null)
	var win := OptionWindow.new(builder)
	root.add_child(win)
	_check(win.build_option(), "the Option window builds from optionwnd.2dt")
	await process_frame
	await process_frame
	var game := win.control([OptionWindow.ID_TAB_GAME])
	var extra := win.control([OptionWindow.ID_TAB_EXTRA])
	_check(extra != null and game != null and is_equal_approx(extra.position.x - game.position.x, 125.0)
		and extra.position.y == game.position.y and extra.size == game.size,
		"the Extra tab: the Game tab's button one step (125) to the right")
	var label := extra.get_node_or_null(TwoDtBuilder.TEXT_NODE) as Label if extra != null else null
	_check(label != null and label.text == "Extra Settings", "labelled Extra Settings (the user's reference)")
	var pane := win.control([OptionWindow.ID_PANE_EXTRA])
	_check(pane != null and not pane.visible, "its pane starts hidden")
	if extra != null and pane != null:
		(extra as BaseButton).pressed.emit()
		_check(pane.visible and win.current_tab() == OptionWindow.ID_TAB_EXTRA
			and not win.control([OptionWindow.ID_PANE_GAME]).visible, "a click shows it and hides the others")
		(game as BaseButton).pressed.emit()
		_check(not pane.visible, "another tab hides it again")
	var box := win.extra_box("ping_fps")
	_check(box != null and win.extra_box("action_short_cut") == null, "the ping row; no action short cut (round 834: always on)")
	var xbox := win.extra_box("exchange_portraits")
	_check(xbox != null, "round 836: the exchange's portraits and log row")
	if box != null:
		box.button_pressed = true
		_check(win.extra_value("ping_fps"), "ticking the box edits the value")
		var got := {}
		win.extra_applied.connect(func(v: Dictionary) -> void: got.merge(v))
		win.press_apply()
		_check(bool(got.get("ping_fps", false)) and ClientSettings.ping_fps_shown(), "Apply stores it and hands it on")
		(extra as BaseButton).pressed.emit()
		win.press_default()
		_check(not win.extra_value("ping_fps") and not box.button_pressed,
			"Default on the Extra tab clears the ping row")
		_check(win.extra_value("exchange_portraits") and xbox != null and xbox.button_pressed,
			"and sets the exchange's portraits row on, its default")
	win.queue_free()
	ClientSettings.set_value(ClientSettings.SECTION_EXTRA, ClientSettings.KEY_PING_FPS, saved_ping if saved_ping != null else false)
	ClientSettings.set_value(ClientSettings.SECTION_EXTRA, ClientSettings.KEY_EXCHANGE_PORTRAITS, saved_xp if saved_xp != null else true)
	# The target menu.
	var menu := TargetMenu.new()
	root.add_child(menu)
	_check(menu.build(builder), "the target menu builds from targetmenu.2dt")
	_check(menu.size == Vector2(102, 142), "102 x 142 (got %s)" % str(menu.size))
	var all := true
	for id in TargetMenu.BUTTONS:
		all = all and menu.button(id) != null
	_check(all, "its five buttons")
	menu.open_at(Vector2(300, 200), "Bram")
	_check(menu.visible and menu.position == Vector2(300, 200), "opened with its top-left at the cursor")
	var chosen: Array[int] = []
	menu.chosen.connect(func(id: int) -> void: chosen.append(id))
	menu.button(TargetMenu.ID_TRACE).pressed.emit()
	_check(chosen == [TargetMenu.ID_TRACE] and not menu.visible, "a button hides it and reports itself")
	_reopen_menu(menu)
	menu.queue_free()
	# Round 834: entries of OpenSRO's own after Trace.
	var more := TargetMenu.new()
	root.add_child(more)
	_check(more.build(builder, [["view_items", "View items"], ["second", "Second"]]), "a menu with two extra entries builds")
	var v := more.extra_button("view_items")
	var s2 := more.extra_button("second")
	var tr := more.button(TargetMenu.ID_TRACE)
	_check(more.size == Vector2(102, 142 + 39), "the frame grows by the two rows, 20 and 19 (got %s)" % str(more.size))
	_check(v != null and s2 != null and tr != null and v.position.y - tr.position.y == 20 and s2.position.y - v.position.y == 19
		and v.position.x == tr.position.x and v.size == tr.size, "each a Trace button one row lower")
	_check(TwoDtBuilder.text_of(v) == "View items", "labelled from its entry")
	var keys: Array[String] = []
	more.chosen_extra.connect(func(k: String) -> void: keys.append(k))
	more.open_at(Vector2(10, 10), "Bram")
	v.pressed.emit()
	_check(keys == ["view_items"] and not more.visible, "an extra entry hides the menu and reports its key")
	var again := TargetMenu.new()
	root.add_child(again)
	_check(again.build(builder) and again.size == Vector2(102, 142), "the cached file is left as it was: the plain menu is 102 x 142 again")
	more.queue_free()
	again.queue_free()

## The menu can reopen without a selection reply. Stub only the pick and
## selection side effects, keeping the real press, release and name box.
func _reopen_menu(menu: TargetMenu) -> void:
	var script := GDScript.new()
	script.source_code = """
extends "res://scripts/World3D.gd"
var picked := {"id": 42, "name": "Bram"}
var selections := 0
func _object_point(at: Vector2) -> Vector2:
	return at
func _player_under_cursor(_at: Vector2) -> Dictionary:
	return picked
func _select_character(id: int, _name: String) -> void:
	_selected_character = id
	_hud_target.show()
	selections += 1
"""
	_check(script.reload() == OK and script.can_instantiate(), "target menu test world loads")
	if not script.can_instantiate():
		return
	var w = script.new()
	w._target_menu = menu
	w._hud_target = HudTarget.new()
	var box := TwoDtBuilder.find_path(menu._root, [TargetMenu.ID_NAME])
	for who in ["Bram", "Bram", "Lina", "Lina"]:
		w.picked = {"id": 42 if who == "Bram" else 43, "name": who}
		var at := Vector2(300, 200) if who == "Bram" else Vector2(1160, 550)
		w._target_menu_right_button(true, at)
		w._target_menu_right_button(false, at)
		_check(menu.visible and TwoDtBuilder.text_of(box) == who, "right click shows %s even on a repeated selection" % who)
	_check(w.selections == 2, "only a changed player needs another selection")
	w._hud_target.free()
	w.free()
