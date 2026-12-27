extends SceneTree

## Round 1156: the quest reward window's rules (QuestRewardWindow) and the
## reward table's columns, on made-up rows.
## Run: godot --headless --path client --script res://scripts/ui/hud/quest_reward_window_test.gd

const ErrorText = preload("res://scripts/net/error_text.gd")

var _failures := 0
var _said: Array = []
var _taken: Array = []

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("  ok: " + msg)
	else:
		_failures += 1
		printerr("  FAIL: " + msg)

func _utf16(lines: Array) -> PackedByteArray:
	var b := PackedByteArray([0xff, 0xfe])
	b.append_array("\r\n".join(PackedStringArray(lines)).to_utf16_buffer())
	return b

func _item(id: int, code: String, country: int) -> ItemTableReader.Item:
	var it := ItemTableReader.Item.new()
	it.id = id
	it.code_name = code
	it.country = country
	return it

func _initialize() -> void:
	var T := QuestTables.TEXTDATA
	var files := {
		T + "questdata.txt": _utf16(["1\t3\tQX_PICK\t0\tk\tSN_QX_PICK\txxx\txxx\txxx\txxx\txxx",
			"1\t4\tQX_ALL\t0\tk\tSN_QX_ALL\txxx\txxx\txxx\txxx\txxx", "1\t5\tQX_HID\t0\tk\tSN_QX_HID\txxx\txxx\txxx\txxx\txxx"]),
		T + "refqusetreward.txt": _utf16(["3\tQX_PICK\t1\t0\t1\t1\t1\t1\t0\t0\t0\t0\t0\t0\t0\txxx",
			"4\tQX_ALL\t1\t1\t1\t0\t0\t1\t0\t0\t20\t10\t0\t3\t7\txxx", "5\tQX_HID\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\txxx"]),
		T + "refquestrewarditems.txt": _utf16(["3\tQX_PICK\t0\tIT_CH\txxx\txxx\t0\t1\t0\txxx", "3\tQX_PICK\t0\tIT_EU\txxx\txxx\t0\t1\t0\txxx",
			"3\tQX_PICK\t0\tIT_ANY\txxx\txxx\t0\t1\t0\txxx", "4\tQX_ALL\t0\tIT_EU\txxx\txxx\t0\t2\t0\txxx"]),
	}
	var t := QuestTables.new()
	t.load_from(func(p: String) -> PackedByteArray: return files.get(p, PackedByteArray()))
	var pick := t.quest(3)
	var all := t.quest(4)
	_check(pick.pick == 1 and pick.pick_race and pick.shows_reward and not pick.pays and pick.gives_items, "a picked reward's columns")
	_check(all.pick == 0 and not all.pick_race and all.pays and all.ap == 7, "a reward of everything")
	_check(not t.quest(5).shows_reward, "a reward that is not shown")
	var items := {"IT_CH": _item(1, "IT_CH", 0), "IT_EU": _item(2, "IT_EU", 1), "IT_ANY": _item(3, "IT_ANY", 3)}
	var lookup := func(code: String) -> ItemTableReader.Item: return items.get(code)
	var ids := func(l: Array) -> Array: return l.map(func(o: Array) -> int: return o[0].id)
	_check(ids.call(QuestRewardWindow.offered(pick, 0, lookup)) == [1, 3], "a Chinese character's choice")
	_check(ids.call(QuestRewardWindow.offered(pick, 1, lookup)) == [2, 3], "a European character's choice")
	_check(ids.call(QuestRewardWindow.offered(all, 0, lookup)) == [2], "an unfiltered list keeps the other race's")
	_check(QuestRewardWindow.values_of(all) == [["UIIT_STT_QUESTREWARD_EXP", 10], ["UIIT_STT_QUESTREWARD_GOLD", 20],
		["UIIT_STT_QUESTREWARD_SP", 3], ["UIIT_STT_QUESTREWARD_AP", 7]], "the values that are not zero, in order")
	_check(QuestRewardWindow.refusal(0, 1) == QuestRewardWindow.MSG_NONE and QuestRewardWindow.refusal(1, 2) == QuestRewardWindow.MSG_FEW
		and QuestRewardWindow.refusal(1, 1) == "" and QuestRewardWindow.refusal(0, 0) == "", "what the button says")
	# Round 1228: a reward left untaken ends the talk, a paid one does not.
	var hud := QuestHud.new()
	var left: Array = []
	hud.reward_left.connect(func() -> void: left.append(1))
	hud.reward = QuestRewardWindow.new()
	hud.reward.visible = false
	root.add_child(hud.reward)
	hud._wire_reward()
	hud.reward_quest = 3
	hud.reward.show()
	_check(left.is_empty(), "opening the reward window ends nothing")
	hud.reward.hide()
	_check(left.size() == 1 and hud.reward_quest == 0, "closing it with the reward not taken ends the talk")
	hud.reward_quest = 3
	hud.reward.show()
	hud.on_reward_result(true, 0)
	_check(left.size() == 1 and not hud.reward.visible, "a paid reward closes it and sends nothing")
	hud.reward.free()
	hud.free()
	_check(ErrorText.SCROLL_UIIT_BY_CODE.get(0x1835, "") == "UIIT_MSG_STRGERR_CANT_USEITEM_WHILE_INTERACT", "0x1835 names the game's line")
	_npc_windows()
	var w := QuestRewardWindow.new()
	w.message.connect(func(k: String) -> void: _said.append(k))
	w.taken.connect(func(c: Array) -> void: _taken.append(c))
	w.press_reward()
	_check(_taken == [[]], "nothing to pick: taken at once")
	w.pick = 1
	w.press_reward()
	_check(_taken.size() == 1 and _said == [QuestRewardWindow.MSG_NONE], "nothing picked: not taken")
	w.free()
	print("quest_reward_window_test: %s" % ("ok" if _failures == 0 else "%d failed" % _failures))
	quit(1 if _failures > 0 else 0)

## Round 1229: which windows say that an NPC is open.
func _npc_windows() -> void:
	var p = load("res://scripts/ui/hud/hud_panels.gd").new()
	_check(not p.npc_window_shown(), "no window: no NPC is open")
	for id in ["npctalk", "store", "storage", "grant", "guild_storage", "inventory"]:
		var win := HudWindow.new()
		p._windows[id] = win
		_check(p.npc_window_shown() == (id != "inventory"), "%s shown" % id)
		win.visible = false
		_check(not p.npc_window_shown(), "%s hidden" % id)
		p._windows.erase(id)
		win.free()
	p.quest_hud = QuestHud.new()
	p.quest_hud.reward_quest = 3
	_check(p.npc_window_shown(), "the reward window counts")
	p.quest_hud.reward_quest = 0
	_check(not p.npc_window_shown(), "and once it is gone it does not")
	p.quest_hud.free()
	p.quest_hud = null
	p.free()
