extends SceneTree

## Round 1145: the Job Temple's reputation -- the bytes (the server's
## temple_test.go has the same), the window on a synthetic layout, the talk
## line and the icon.
##
##   godot4 --headless --path client --script res://scripts/ui/hud/temple_reputation_test.gd

const ArenaTest := preload("res://scripts/net/arena_test.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _say(k: String) -> String:
	return "%02d/%02d %02d:%02d" if k == TempleReputationWindow.SCHEDULE_KEY else k

static func board() -> PackedByteArray:
	var out := PackedByteArray([0])
	for row in [[2, [5, 4, 13, 0], [5, 4, 19, 0], 100, 300], [0, [5, 4, 15, 0], [5, 4, 20, 0], 0, 0]]:
		out.append(row[0])
		out.append_array(PackedByteArray(row[1]))
		out.append_array(PackedByteArray(row[2]))
		out.resize(out.size() + 8)
		out.encode_u32(out.size() - 8, row[3])
		out.encode_u32(out.size() - 4, row[4])
	return out

func _test_bytes() -> void:
	_check(TempleNet.encode_npc(0x01020304).hex_encode() == "0004030201" and TempleNet.encode_icon().hex_encode() == "01", "the two asks")
	var t: Array = TempleNet.decode_board(board())["temples"]
	_check(t[0] == {"side": 2, "last": [5, 4, 13, 0], "next": [5, 4, 19, 0], "merchant_hunters": 100, "thieves": 300}, "the board: %s" % [t[0]])
	_check(TempleNet.decode_board(PackedByteArray([1, 1])) == {"refused": 1}, "a refusal")
	_check(TempleNet.decode_board(board().slice(0, 34)).is_empty() and TempleNet.decode_board(PackedByteArray([1])).is_empty(), "cut bytes")
	var p := PackedByteArray()
	p.resize(16)
	p.encode_u32(0, 7)
	p.encode_u32(12, 9)
	_check(TempleNet.decode_points(p) == [[7, 0], [0, 9]] and TempleNet.decode_points(p.slice(1)).is_empty(), "the points")

func _layout() -> TwoDtReader.TwoDtFile:
	var s := [[166, ArenaTest.WND, Rect2i(0, 0, 385, 509), -1]]
	for slot in TempleReputationWindow.SLOTS:
		var at := s.size()
		s.append([slot, ArenaTest.WND, Rect2i(22, 50, 342, 211), 0])
		for id in range(6, 20):
			s.append([id, ArenaTest.STATIC, Rect2i(42, 230, 302, 16), at])
	return ArenaTest.file_of(s)

func _test_window() -> void:
	var w := TempleReputationWindow.new()
	w.resolve = _say
	_check(w.build_from(UiBuilder.new(null), _layout()), "the window is built")
	var said := func(slot: int, id: int) -> String: return TwoDtBuilder.text_of(w.at([slot, id]))
	_check(said.call(4, 6) == "SN_ZONE_21837_2 / SN_ZONE_21836_2" and said.call(20, 7) == "[ UIIT_STT_EGYPT_SHRINE_ENTRANCE_UNION ]", "the rooms and a caption")
	w.set_board(TempleNet.decode_board(board())["temples"])
	_check(said.call(4, 8) == "UIIT_PAG_COMPANY_THIEF" and said.call(20, 8) == TempleReputationWindow.NOBODY_KEY, "the sides")
	_check(said.call(4, 10) == "05/04 19:00" and said.call(4, 12) == "05/04 13:00 ~ 05/04 19:00", "the next opening and the points' time")
	_check(said.call(4, 18) == "100pt" and said.call(4, 19) == "300pt", "the points")
	var g := w.at([4, TempleReputationWindow.ID_GAUGE])
	var green := g.get_node("Green") as Control
	var orange := g.get_node("Orange") as Control
	_check(green.size.x == 76.0 and orange.position.x == 76.0 and orange.size.x == 226.0, "the gauge: a quarter green (%s, %s)" % [green.size, orange.size])
	w.set_slot(1, 1, [5, 4, 20, 0], [5, 5, 15, 0])
	_check(said.call(20, 8) == "UIIT_PAG_COMPANY_MERCHANT / UIIT_PAG_COMPANY_HENTER" and said.call(20, 10) == "05/05 15:00", "an opening while it is up")
	w.set_points([[0, 5], [5, 5]])
	_check(green.size.x == 30.0 and said.call(4, 18) == "0pt", "a side without points keeps a tenth")
	_check(TempleReputationWindow.ratio(0, 0) == 0.5 and TempleReputationWindow.ratio(9, 0) == 0.9, "a tie, and the other end")
	_check(w.get_node_or_null("CloseButton") != null, "the close button")
	w.free()

class FakeWorld extends Node:
	var ui_control := Control.new()
	var _ui_builder: UiBuilder = null
	var _hud_panels: Control = null
	var log: Array = []
	func _resolve_any_text(key: String, _fallback: String) -> String: return key
	func _log_system(t: String, _type: int = 0) -> void: log.append(t)
	func _talk_npc_uid() -> int: return 5

func _test_controller() -> void:
	# Loaded here: TempleUi names the autoloads.
	var script := load("res://scripts/world/temple_ui.gd") as GDScript
	_check(script.services("NPC_SD_T_AREA_THIEF").size() == 1 and script.services("NPC_CH_SMITH").is_empty(), "the associates' line")
	var w := FakeWorld.new()
	w._ui_builder = UiBuilder.new(null)
	w._hud_panels = Control.new()
	w._hud_panels.size = Vector2(800, 600)
	root.add_child(w._hud_panels)
	root.add_child(w.ui_control)
	var ui = script.new()
	ui.world = w
	var sent := []
	ui.send = func(op: int, p: PackedByteArray) -> void: sent.append([op, p.hex_encode()])
	_check(ui.handle_service("temple_reputation") and not ui.handle_service("storage") and sent == [[0x74DF, "0005000000"]], "the line asks for the window")
	ui.on_board(PackedByteArray([1, 4]))
	ui.on_board(PackedByteArray([1, 1]))
	_check(w.log == ["UIIT_MSG_EGYPT_MENU_ERROR_UNIONMEMBER"], "only the other side's associate says so")
	ui.on_icon(PackedByteArray([1]))
	_check(ui.icon.visible and ui.icon.size == Vector2(40, 40), "the icon")
	sent.clear()
	ui.icon.clicked.emit()
	_check(sent == [[0x74DF, "01"]], "its click asks for the window")
	ui.on_icon(PackedByteArray([0]))
	_check(not ui.icon.visible and not ui.escape_close(), "gone outside the temple")
	ui.free()
	w._hud_panels.queue_free()
	w.ui_control.queue_free()
	w.free()

func _initialize() -> void:
	_go()

func _go() -> void:
	await process_frame
	_test_bytes()
	_test_window()
	_test_controller()
	print("temple reputation: %d failing" % _failures)
	quit(1 if _failures > 0 else 0)
