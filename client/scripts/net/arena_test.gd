extends SceneTree

## Round 1040: the battle arena's bytes (the same as the server's
## arena/wire_test.go), the manager's lines, the windows on synthetic layouts,
## and the controller's texts and windows through a match.
##
##   godot4 --headless --path client --script res://scripts/net/arena_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _n(hex: String) -> Dictionary:
	return ArenaNet.decode(hex.hex_decode())

func _test_codec() -> void:
	_check(ArenaNet.encode_join(ArenaNet.KIND_GUILD, ArenaNet.GOAL_FLAG, PackedInt64Array([0x01020304, 5])).hex_encode()
		== "0102020403020105000000", "a guild's sign-up")
	_check(ArenaNet.encode_join(ArenaNet.KIND_RANDOM, 1, PackedInt64Array([7])).hex_encode() == "010001", "only a guild names members")
	_check(ArenaNet.encode_join(ArenaNet.KIND_GUILD, 1, PackedInt64Array(range(30))).size() == 3 + 16 * 4, "sixteen at most")
	_check(ArenaNet.encode_cancel().hex_encode() == "02", "the cancel is one byte")
	var s := _n("02006000")
	_check(int(s["what"]) == ArenaNet.SIGN_UP and int(s["kind"]) == 0 and int(s["goals"]) == 0x60, "sign-up open")
	_check(int(_n("0800710200")["left"]) == 160000, "play begins")
	var r := _n("0900010539300000")
	_check([r["outcome"], r["coins"], r["skill_exp"]] == [1, 5, 12345], "the result")
	var b := _n("ff41060000000300000001010200416206000000")
	_check(b["scores"] == [6, 3] and b["rows"] == [{"team": 1, "name": "Ab", "points": 6}], "the board (%s)" % [b])
	_check(String(_n("ff840102004162")["name"]) == "Ab" and String(_n("ff8002004162")["name"]) == "Ab", "names")
	var c := _n("fff0204e0000102700000001")
	_check([c["total"], c["elapsed"], c["kind"], c["goal"]] == [20000, 10000, 0, 1], "the clock")
	for short in ["", "02", "0900", "ff", "ff41", "ff4106000000030000000201020041", "ff8009004162", "77"]:
		_check(_n(short).is_empty(), "'%s' is not read" % short)
	_check(ArenaNet.fill("[%s-%s] 100% in %d", ["a", "b", 5]) == "[a-b] 100% in 5", "texts filled in turn")

func _test_services() -> void:
	# Loaded here: ArenaUi names the autoloads.
	var script := load("res://scripts/world/arena_ui.gd") as GDScript
	var keys := func(w: int) -> Array: return script.services(w).map(func(s): return s.key)
	_check(keys.call(0x60) == ["arena_kind:0"] and keys.call(0x23) == ["arena_kind:3"], "the kind on offer")
	_check(keys.call(4) == [] and keys.call(0) == [], "no line when nothing is open")
	_check(keys.call(0x8000) == ["arena_cancel"], "on a list: the cancel alone")

static func file_of(specs: Array) -> TwoDtReader.TwoDtFile:
	var file := TwoDtReader.TwoDtFile.new()
	for i in specs.size():
		var r := TwoDtReader.Record.new()
		r.index = i
		r.id = specs[i][0]
		r.type = specs[i][1]
		r.rect = specs[i][2]
		r.parent_index = specs[i][3]
		file.records.append(r)
		if r.parent_index >= 0:
			file.records[r.parent_index].children.append(i)
	return file

const WND := TwoDtReader.TYPE_WND
const STATIC := TwoDtReader.TYPE_STATIC
const BUTTON := TwoDtReader.TYPE_BUTTON

static func rows(specs: Array, first: int, count: int, parts: Array) -> void:
	for i in count:
		var at := specs.size()
		specs.append([first + i, WND, Rect2i(0, 20 * i, 100, 20), 0])
		for p in parts:
			specs.append([p, STATIC, Rect2i(0, 20 * i, 40, 20), at])

static func layout(which: String) -> TwoDtReader.TwoDtFile:
	var s := []
	match which:
		"rule":
			s = [[162, WND, Rect2i(0, 0, 492, 298), -1], [8, BUTTON, Rect2i(0, 0, 9, 9), 0], [9, BUTTON, Rect2i(0, 0, 9, 9), 0],
				[30, STATIC, Rect2i(231, 64, 209, 161), 0]]
			rows(s, 10, 7, [27, 29])
		"guild":
			s = [[160, WND, Rect2i(0, 0, 616, 345), -1], [20, STATIC, Rect2i(0, 0, 245, 15), 0], [21, STATIC, Rect2i(0, 0, 245, 15), 0]]
			for id in [10, 11, 12, 13]:
				s.append([id, BUTTON, Rect2i(0, 0, 9, 9), 0])
			rows(s, 100, 8, [10, 11, 12])
			rows(s, 200, 8, [10, 11, 12])
		"score":
			s = [[200, WND, Rect2i(0, 0, 252, 23), -1], [9, WND, Rect2i(0, 0, 252, 21), 0]]
			for id in [10, 11, 12, 13, 14]:
				s.append([id, STATIC, Rect2i(20 * id, 0, 19, 19), 1])
		"rank":
			s = [[163, WND, Rect2i(0, 0, 252, 136), -1]]
			rows(s, 30, 5, [100, 101, 102, 103])
		"result":
			s = [[181, WND, Rect2i(0, 0, 520, 267), -1]]
			for id in [10, 15, 20, 21, 22, 40, 50, 60]:
				s.append([id, STATIC, Rect2i(0, 0, 21, 31), 0])
	return file_of(s)

func _test_windows() -> void:
	var ui := UiBuilder.new()
	var rule := ArenaRuleWindow.new()
	_check(rule.build_from(ui, layout("rule")), "the rule window builds")
	var got := []
	rule.registered.connect(func(g: int) -> void: got.append(g))
	rule.cancelled.connect(func() -> void: got.append("x"))
	(rule.at([8]) as BaseButton).pressed.emit()
	_check(got == [], "nothing picked, nothing registered")
	rule.set_goals(0x60)
	_check(rule.goals == [1, 2] and rule.picked == 1 and ArenaWindow.is_lit(rule.at([10, 27])), "both goals, the first picked")
	rule.pick(1)
	rule.pick(5)
	(rule.at([8]) as BaseButton).pressed.emit()
	(rule.at([9]) as BaseButton).pressed.emit()
	_check(got == [2, "x"] and not ArenaWindow.is_lit(rule.at([10, 27])), "the flag registered, then left (%s)" % [got])
	rule.free()

	var g := ArenaGuildWindow.new()
	_check(g.build_from(ui, layout("guild")), "the guild window builds")
	var all := []
	for i in 20:
		all.append([100 + i, 50 + i, "M%d" % i])
	g.set_members(all)
	_check(TwoDtBuilder.text_of(g.at([100, 12])) == "M0" and TwoDtBuilder.text_of(g.at([107, 11])) == "57", "eight of them shown")
	for i in 18:
		g.select(0, 0)
		(g.at([10]) as BaseButton).pressed.emit()
	_check(g.right.size() == 16 and g.left.size() == 4, "sixteen at most come along (%d)" % g.right.size())
	g.select(1, 0)
	(g.at([11]) as BaseButton).pressed.emit()
	var ids := []
	g.chosen.connect(func(p: PackedInt64Array) -> void: ids.append_array(Array(p)))
	(g.at([12]) as BaseButton).pressed.emit()
	_check(ids.size() == 15 and ids[0] == 101 and int(g.left[-1][0]) == 100, "one sent back, the others chosen (%s)" % [ids])
	g.free()

	var sc := ArenaScoreWindow.new()
	_check(sc.build_from(ui, layout("score")), "the score window builds")
	sc.place_on(Vector2(1280, 1024))
	sc.set_scores(12, 345)
	_check(sc.position == Vector2(1018, 258) and ArenaWindow.number_of(sc.at([9, 14])) == 12
		and ArenaWindow.number_of(sc.at([9, 10])) == 345, "at (width - 262, 258), the first total by the tiger")
	var left := sc.at([9, 10]).get_node("Number")
	var digit := left.get_child(left.get_child_count() - 1) as Control
	_check(digit.position.x + digit.size.x == 0.0, "the left total ends where its record starts, clear of the team's mark")
	sc.free()

	var rk := ArenaRankWindow.new()
	_check(rk.build_from(ui, layout("rank")), "the ranking builds")
	rk.set_rows([{"team": 1, "name": "A", "points": 9}, {"team": 0, "name": "B", "points": 0}, {"team": 0, "name": "C", "points": 3}])
	_check(TwoDtBuilder.text_of(rk.at([30, 102])) == "A" and TwoDtBuilder.text_of(rk.at([31, 102])) == ""
		and TwoDtBuilder.text_of(rk.at([32, 102])) == "" and ArenaWindow.picture_of(rk.at([30, 101])).ends_with("gil_red_dregon.ddj"),
		"the rows end at the first with no points")
	rk.free()

	var rs := ArenaResultWindow.new()
	_check(rs.build_from(ui, layout("result")), "the result window builds")
	rs.set_result(2, [6, 3], 5, 100)
	_check(ArenaWindow.picture_of(rs.at([20])).ends_with("gil_lose.ddj") and ArenaWindow.number_of(rs.at([40])) == 3
		and ArenaWindow.number_of(rs.at([50])) == 6, "lost, with both totals")
	rs.free()

	var ck := ArenaClock.new()
	ck.build(ui)
	var rang := []
	ck.sounded.connect(func() -> void: rang.append(ck.shown()))
	ck.start(75000, 1000)
	(load("res://scripts/world/arena_ui.gd") as GDScript).call("place_clock", ck, null)
	_check(ck.anchor_left == 1.0 and ck.anchor_right == 1.0 and ck.offset_left == -249.0 and ck.offset_right == -129.0 and ck.offset_top == 68.0,
		"the clock hangs from the right edge, against the minimap's left (%s)" % ck.offset_left)
	_check(ck.shown() == "01:15" and ck.visible, "the clock starts (%s)" % ck.shown())
	for t in range(1000, 80000, 500):
		ck.tick(t)
	_check(ck.shown() == "00:00" and rang == ["00:50", "00:40", "00:30", "00:20", "00:10"], "and sounds each ten seconds of the last minute (%s)" % [rang])
	ck.free()

## A stand-in for World3D.
class FakeWorld extends Node:
	var ui_control := Control.new()
	var _ui_builder: UiBuilder = null
	var _hud_panels = null
	var _strip_bars = null
	var _player_level := 60
	var player = null
	var log: Array = []
	var talk: Array = []
	func _resolve_any_text(key: String, _fallback: String) -> String:
		return key + (" %s %s" if key.ends_with("DISPLAY") else "")
	func _log_system(t: String, _type: int = 0) -> void: log.append(t)
	func _show_banner(_k: String, t: String) -> void: log.append("banner " + t)
	func _replace_talk(body: String, services: Array) -> void: talk = [body, services[0].key]
	func hide_npc_talk_silently() -> void: talk = []
	func end_npc_talk() -> void: log.append("end")
	func arena_points_text(n: int) -> void: log.append("float %d" % n)

func _test_controller() -> void:
	var script := load("res://scripts/world/arena_ui.gd") as GDScript
	var w := FakeWorld.new()
	var ui = script.new()
	ui.world = w
	var sent := []
	ui.send = func(op: int, p: PackedByteArray) -> void: sent.append([op, p.hex_encode()])
	_check(ui.handle_service("arena_kind:0") and w.talk == ["SN_NPC_BATTLE_ARENA_MANAGER_RANDOMMATCH_BS", "arena_join:0"], "the kind's words and Register")
	w._player_level = 19
	w.talk = []
	_check(ui.handle_service("arena_kind:0") and w.talk == [] and w.log == ["UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR"], "not below level 20")
	w.log.clear()
	_check(ui.handle_service("arena_cancel") and sent == [[0x74D3, "02"]] and w.log == ["end"], "the cancel")
	_check(not ui.handle_service("storage"), "other lines are not the arena's")
	w.log.clear()
	ui.on_news("02016000".hex_decode())
	_check(w.log == ["UIIT_MGS_ARENA_JOIN_GUIDANCE_DISPLAY UIIT_STT_ARENA_PARTY UIIT_STT_ARENA_SCORE",
		"UIIT_MGS_ARENA_JOIN_GUIDANCE_DISPLAY UIIT_STT_ARENA_PARTY UIIT_STT_ARENA_FLAG",
		"banner UIIT_MGS_ARENA_JOIN_GUIDANCE_DISPLAY_NOTIFY", "UIIT_MGS_ARENA_JOIN_GUIDANCE"], "the sign-up's news (%s)" % [w.log])
	w.log.clear()
	for m in ["ff05", "ff000201", "ff4006000000", "ff840102004162", "ff81", "0502", "77"]:
		ui.on_news(m.hex_decode())
	_check(w.log == ["UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR", "UIIT_MGS_ARENA_CANCEL_DISPLAY UIIT_STT_ARENA_PARTY %s",
		"UIIT_MGS_ARENA_SCORE_ACQUISITION", "float 6", "UIIT_MGS_ARENA_FLAGWAR_INSTALLED_DISPLAY UIIT_MGS_ARENA_FLAGWAR_BLUE Ab",
		"UIIT_MSG_FLAGWAR_PICKUP_FLAG_OTHERTEAM", "UIIT_MGS_ARENA_END"], "a match's lines (%s)" % [w.log])
	ui.on_news("040001".hex_decode())
	_check(ui.match_kind == 0 and ui.match_goal == 1, "a match starts")
	ui.on_news("0500".hex_decode())
	_check(ui.match_kind == -1 and not ui.escape_close(), "and ends, leaving nothing open")
	ui.world = null
	ui.free()
	w.ui_control.free()
	w.free()

func _initialize() -> void:
	_test_codec()
	_test_services()
	_test_windows()
	_test_controller()
	if _failures > 0:
		printerr("%d arena check(s) FAILED" % _failures)
		quit(1)
		return
	print("all arena checks passed")
	quit(0)
