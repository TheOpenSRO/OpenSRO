extends SceneTree

## Round 898: the Free PvP cape on the client (FreePvpNet, JobPvpNet's cape
## branch, the spawn's rows 4 / 23 / 25, NetClient's storage, the window).
## The bytes are the ones server/internal/session/freepvp.go writes; every
## uid and name here is made up.
## `godot4 --headless --path client --script res://scripts/net/free_pvp_net_test.gd`

## user_spawn_test.gd's single spawn of Aria (no cape, state 0).
const SINGLE := "73070000220000006d023b0e000000300e00000705000001000000a86100807a440000604000007f44004000010000400100040100008041000048420000c8420004004172696100000000000000000000000000000000000000000000000000000000010000ff04"

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _rows() -> Dictionary:
	var rows := {}
	for e in [[3643, [3, 1, 1, 3]], [3632, [3, 1, 6, 2]]]:
		var it := ItemTableReader.Item.new()
		it.id = e[0]
		it.type_ids = PackedInt32Array(e[1])
		rows[e[0]] = it
	return rows

func _test_codec() -> void:
	_check(FreePvpNet.encode_request(3) == PackedByteArray([3]) and FreePvpNet.encode_request(0) == PackedByteArray([0]),
		"0x7516 is the one cape byte")
	var set := PackedByteArray([1, 0x44, 0x33, 0x22, 0x11, 5])
	var d := FreePvpNet.decode_result(set)
	_check(int(d["kind"]) == 1 and int(d["uid"]) == 0x11223344 and int(d["cape"]) == 5, "0xB516 {1, uid, cape} %s" % [d])
	d = FreePvpNet.decode_result(PackedByteArray([2, 0x08, 0x80]))
	_check(int(d["kind"]) == 2 and int(d["code"]) == 0x8008, "0xB516 {2, code} %s" % [d])
	_check(FreePvpNet.decode_result(PackedByteArray([1, 1, 2])).is_empty() and FreePvpNet.decode_result(PackedByteArray()).is_empty(),
		"a short 0xB516 is nothing")
	_check(String(FreePvpNet.REFUSAL_KEYS[0x8006]) == "UIIT_MGS_ERR_FRPVP_ON" and String(FreePvpNet.REFUSAL_KEYS[0x800b]) == "UIIT_MGS_ERR_FRPVP_CANCEL_CHANGE_TEAM",
		"c:0x891250's codes 0x8006..0x800b")
	var pen := PackedByteArray()
	pen.resize(4)
	pen.encode_s32(0, 1200)
	var tot := PackedByteArray()
	tot.resize(2)
	tot.encode_s16(0, 3)
	_check(int(FreePvpNet.decode_counter(FreePvpNet.OP_PK_PENALTY, pen)) == 1200 and int(FreePvpNet.decode_counter(FreePvpNet.OP_PK_DAILY, PackedByteArray([2]))) == 2
		and int(FreePvpNet.decode_counter(FreePvpNet.OP_PK_TOTAL, tot)) == 3, "0x30CD i32, 0x30CE u8, 0x30D3 i16")
	_check(FreePvpNet.decode_counter(FreePvpNet.OP_PK_PENALTY, PackedByteArray([1])) == null, "a short counter is null")
	# 0x3041 {uid, 2, 1, 10}: the cape's change (sub 1) keeps its seconds.
	var st := JobNet.decode_strip_start(PackedByteArray([7, 0, 0, 0, 2, 1, 10]))
	_check(int(st["uid"]) == 7 and int(st["sub"]) == JobNet.STRIP_SUB_CAPE and int(st["seconds"]) == 10, "0x3041 sub 1 reads its seconds %s" % [st])
	st = JobNet.decode_strip_start(PackedByteArray([7, 0, 0, 0, 2, 2, 10]))
	_check(int(st["sub"]) == JobNet.STRIP_SUB_SUIT and int(st["seconds"]) == 10, "0x3041 sub 2 as before")

func _test_rules() -> void:
	var no := JobPvpNet.STATE_NONE
	# c:0x9de780's cape branch.
	_check(JobPvpNet.is_enemy(no, no, false, false, false, 1, 3), "red against blue: an enemy without Alt")
	_check(not JobPvpNet.is_enemy(no, no, true, false, false, 3, 3), "the same team: no enemy, even with Alt (MEASURED)")
	_check(not JobPvpNet.is_enemy(no, no, false, false, true, 3, 3), "the same team: a hostile guild's member is no enemy either")
	_check(JobPvpNet.is_enemy(no, no, false, false, false, 5, 5), "yellow against yellow: an enemy")
	_check(not JobPvpNet.is_enemy(no, no, false, false, false, 3, 0) and JobPvpNet.is_enemy(no, no, true, false, false, 3, 0),
		"one side uncaped: only Alt makes an enemy")
	_check(not JobPvpNet.is_enemy(no, no, true, true, false, 3, 0), "one side uncaped and two suits: no enemy")
	_check(not JobPvpNet.is_enemy(no, no, false, false, false, 3, 0xff), "0xff is no cape")
	_check(JobPvpNet.is_enemy(JobPvpNet.STATE_THIEF, JobPvpNet.STATE_TRADER, false, true, false, 3, 3), "job opposition comes first")
	_check(FreePvpNet.cape_enemies(2, 4) and FreePvpNet.cape_enemies(4, 5) and not FreePvpNet.cape_enemies(5, 0)
		and not FreePvpNet.cape_enemies(1, 1), "cape_enemies")
	# c:0x792f00: a cape lifts the level rule.
	_check(JobPvpNet.player_click(true, false, true, false, 10) == "level", "below 20 uncaped: 0x3016")
	_check(JobPvpNet.player_click(true, false, true, false, 10, false, true) == "attack", "below 20 caped: the attack goes")
	_check(JobPvpNet.player_click(false, false, true, false, 50, false, true) == "select", "the first click on a cape enemy selects")
	# c:0x9cfd50's colours.
	_check(FreePvpNet.ASSAULTER_NAME_COLOUR.to_argb32() == 0xffff58fe and FreePvpNet.MURDERER_NAME_COLOUR.to_argb32() == 0xffff6262,
		"state 1 0xffff58fe, state 2 0xffff6262")
	_check(FreePvpNet.other_name_colour(1, 3, 0, false, false) == FreePvpNet.ENEMY_NAME_COLOUR, "a cape enemy outside the party: red")
	_check(FreePvpNet.other_name_colour(1, 3, 0, true, false) == null, "a cape enemy in the party: the plate's own")
	_check(FreePvpNet.other_name_colour(0, 0, 1, false, false) == FreePvpNet.ASSAULTER_NAME_COLOUR, "an assaulter: pink")
	_check(FreePvpNet.other_name_colour(2, 2, 2, false, false) == null, "a murderer of one's own team: not coloured")
	_check(FreePvpNet.own_name_colour(2) == FreePvpNet.MURDERER_NAME_COLOUR and FreePvpNet.own_name_colour(0) == null, "the own name by its state")
	# UI_PK c:0x7b60a0.
	_check(not FreePvpNet.pk_shown(0, 0, 0) and FreePvpNet.pk_shown(0, 0, 5), "the PK control hides while all three are 0")
	var tip := FreePvpNet.pk_tooltip("Daily PK %d / %d  ", "Murderer level %d (%d level)", 2, 4, 600)
	_check(tip == "Daily PK 2 / 15\nMurderer level 600 (4 level)", "the tooltip: (daily, 15), then (penalty, total): %s" % tip)
	# The effects: the archive's rows, else the stand-ins.
	_check(FreePvpNet.mark_effect(1) == "SYSTEM_FREEPVP_RED" and FreePvpNet.change_effect(5) == "SYSTEM_FREEPVP_CHANGE_YELLOW"
		and FreePvpNet.mark_effect(0) == "", "the effects' names")
	var rows := FreePvpNet.effect_rows("SYSTEM_FREEPVP_CHANGE_GRAY", [])
	_check(rows.size() == 2 and String(rows[0]["path"]) == "res\\etc\\freebattle_gray_keep.bsr" and String(rows[1]["path"]) == "res\\etc\\freebattle_gray.bsr"
		and String(rows[0]["bone"]) == "*" and rows[0]["offset"] == Vector3(0, 10, 0), "the change's stand-in rows %s" % [rows])
	var own := FreePvpNet.effect_rows("SYSTEM_FREEPVP_BLUE", [{"kind": SkillEffects.KIND_BSR, "path": "x.bsr", "bone": "*", "offset": Vector3.ONE}])
	_check(own.size() == 1 and String(own[0]["path"]) == "x.bsr", "an archive's own rows win")

func _test_model() -> void:
	var m := FreePvpNet.Model.new()
	_check(m.toggle_window(false) and m.window_open and m.checked == 0, "the window opens, nothing ticked")
	_check(m.click(1, true, false)["key"] == FreePvpNet.KEY_DEAD, "dead: refused locally")
	_check(m.click(1, false, true)["key"] == FreePvpNet.KEY_JOB, "in a job suit: refused locally")
	var r := m.click(1, false, false)
	_check(int(r["send"]) == 1 and m.checked == 1 and m.pending == 1, "red: sent, ticked at once, pending")
	_check(m.strip_started() == 1 and not m.rows_enabled and m.changing, "0x3041: the rows lock, the change is red")
	_check(int(m.click(3, false, false)["send"]) == -1, "a locked row takes no click")
	m.cape_set(1)
	_check(m.cape == 1 and m.checked == 1 and m.rows_enabled and not m.changing, "0xB516 {1}: red worn, its row ticked")
	# A team change cancelled.
	m.click(3, false, false)
	m.strip_started()
	r = m.click(0, false, false)
	_check(int(r["send"]) == 0 and m.checked == 3, "Cancel during the change sends 0; the rows wait for the answer")
	_check(m.strip_cancelled() == FreePvpNet.KEY_CANCEL_CHANGE_TEAM and m.checked == 1 and m.cape == 1, "0x3042: Team change cancelled., red again")
	# Off by the ticked row.
	r = m.click(1, false, false)
	_check(int(r["send"]) == 0 and m.off_pending and m.checked == 0, "the ticked row sends 0 and clears the ticks")
	m.strip_started()
	_check(m.strip_cancelled() == FreePvpNet.KEY_OFF_CANCEL and m.checked == 1, "an off cancelled says so and ticks red again")
	# An entry cancelled.
	var n := FreePvpNet.Model.new()
	n.click(2, false, false)
	n.strip_started()
	_check(n.strip_cancelled() == FreePvpNet.KEY_ON_CANCEL and n.checked == 0, "an entry cancelled: Free PvP mode change aborted.")
	n.click(4, false, false)
	_check(n.refused(0x800a) == "UIIT_MGS_ERR_FRPVP_CHANGE_TEAM" and n.checked == 0 and n.pending == 0, "a refusal: its line, the ticks back")
	r = n.click(0, false, false)
	_check(int(r["send"]) == -1 and r["key"] == FreePvpNet.KEY_OFF and not n.off_pending,
		"Cancel with no cape asks nothing and says FRPVP_OFF (%s)" % [r])
	n.click(2, false, false)
	_check(int(n.click(0, false, false)["send"]) == 0, "Cancel with an entry asked (no cape yet) still sends 0")
	m.teleported()
	_check(m.cape == 0 and not m.window_open and m.checked == 0, "a teleport: no cape, the window closed")
	_check(m.toggle_window(true) and m.checked == 0, "the window opens in a job suit with nothing ticked")

func _test_spawn_and_client() -> void:
	var types := UserSpawnNet.Types.new(_rows())
	var plain := UserSpawnNet.decode_single_spawn(SINGLE.hex_decode(), types)
	_check(plain != null and plain.pvp_cape == 0 and plain.pvp_state == 0 and plain.battle_state == 0, "a plain record: no cape, state 0")
	# Row 4 (the byte after the hwan level) 3; after the name: job kind,
	# job level, PvP state 2, ride 0, battle state 1.
	var hex := SINGLE.substr(0, 12) + "03" + SINGLE.substr(14)
	var at := hex.find("0400" + "41726961") + 12
	hex = hex.substr(0, at + 4) + "02" + hex.substr(at + 6, 2) + "01" + hex.substr(at + 10)
	var caped := UserSpawnNet.decode_single_spawn(hex.hex_decode(), types)
	_check(caped != null and caped.pvp_cape == 3 and caped.pvp_state == 2 and caped.battle_state == 1 and caped.name == "Aria",
		"rows 4 / 23 / 25 kept: cape 3, state 2, battle 1")
	var nc = load("res://scripts/net/net_client.gd").new()
	var res := WorldNet.EnterWorldResult.new()
	res.ok = true
	res.frame = "97/168"
	nc.last_enter_world_result = res
	nc._start_user_view(res.frame)
	nc.set_spawn_item_rows(_rows())
	nc.own_character_id = 0x500000009
	nc._user_spawned(caped)
	_check(nc.cape_of(caped.uid) == 3 and nc.pvp_state_of(caped.uid) == 2 and int(nc.user_battle_states[caped.uid]) == 1, "NetClient keeps the spawn's rows")
	var capes := []
	nc.cape_changed.connect(func(uid: int, c: int) -> void: capes.append([uid, c]))
	nc._on_free_pvp_packet(FreePvpNet.OP_RESULT, PackedByteArray([1, 9, 0, 0, 0, 4]))
	_check(nc.own_cape == 4 and nc.cape_of(9) == 4 and capes == [[9, 4]], "0xB516 {1} on the own uid (the low 32 bits) %s" % [capes])
	var refused := []
	nc.cape_refused.connect(func(code: int) -> void: refused.append(code))
	nc._on_free_pvp_packet(FreePvpNet.OP_RESULT, PackedByteArray([2, 0x0a, 0x80]))
	_check(refused == [0x800a], "0xB516 {2} is a refusal")
	var change := WorldNet.StateChange.new()
	change.object_id = caped.uid
	change.kind = FreePvpNet.STATE_KIND_PVP
	change.value = 1
	var states := []
	nc.pvp_state_changed.connect(func(uid: int, s: int) -> void: states.append([uid, s]))
	nc._note_pvp_state(change)
	change.kind = FreePvpNet.STATE_KIND_BATTLE
	change.value = 0
	nc._note_pvp_state(change)
	_check(nc.pvp_state_of(caped.uid) == 1 and int(nc.user_battle_states[caped.uid]) == 0 and states == [[caped.uid, 1]],
		"0x30BF kind 7 stored and told, kind 8 stored only")
	var told := [0]
	nc.pk_counters_changed.connect(func() -> void: told[0] += 1)
	nc._on_free_pvp_packet(FreePvpNet.OP_PK_DAILY, PackedByteArray([3]))
	_check(nc.pk_daily == 3 and told[0] == 1, "0x30CE stored")
	nc._forget_own_cape()
	_check(nc.own_cape == 0 and capes.back() == [9, 0], "a warp drops the own cape and says so")
	nc._user_left(caped.uid)
	_check(not nc.user_capes.has(caped.uid) and not nc.user_pvp_states.has(caped.uid), "a despawn forgets its rows")
	nc.free()

## The window on a file shaped like res_ui\frpvp.2dt (its record ids, types
## and rects; no textures).
func _test_window() -> void:
	var file := TwoDtReader.TwoDtFile.new()
	var specs := [[187, 18, Rect2i(817, 76, 77, 29), -1], [5, 5, Rect2i(817, 76, 80, 32), 0], [8, 4, Rect2i(819, 90, 76, 16), 0],
		[2, 18, Rect2i(810, 107, 84, 186), 0], [6, 5, Rect2i(817, 105, 80, 192), 3], [7, 4, Rect2i(828, 267, 56, 24), 0]]
	var y := [115, 145, 176, 205, 235]
	for i in 5:
		specs.append([9 + i, 11, Rect2i(830, y[i], 16, 16), 0])
	for e in [[14, 111], [16, 141], [15, 172], [17, 202], [18, 232]]:
		specs.append([e[0], 18, Rect2i(855, e[1], 24, 24), 0])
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
	var w := FreePvpWindow.new()
	_check(w.build_from(UiBuilder.new(), file), "the window builds")
	_check(w.anchor_left == 1.0 and w.offset_left == -207 and w.offset_top == 77, "placed at (width - 207, 77) (c:0x799a20)")
	_check(w.boxes.size() == 5 and w.cancel != null and w.collapse != null, "five rows, Cancel, the bar")
	_check((w.boxes[1] as Control).tooltip_text.begins_with("The character joins Team Red Hawk") and w.cancel.tooltip_text == "Cancels the Free PvP mode.",
		"the rows' and Cancel's tooltips")
	var clicked := []
	w.row_clicked.connect(func(t: int) -> void: clicked.append(t))
	w.cancel_clicked.connect(func() -> void: clicked.append(0))
	(w.boxes[3] as TextureButton).pressed.emit()
	w.cancel.pressed.emit()
	_check(clicked == [3, 0], "a row says its team, Cancel 0 (%s)" % [clicked])
	w.set_checked(2)
	_check(w.checked() == 2 and (w.boxes[2] as Control).get_node(TwoDtBuilder.MARK_NODE).visible
		and not (w.boxes[1] as Control).get_node(TwoDtBuilder.MARK_NODE).visible, "one row ticked")
	w.toggle_collapsed()
	_check(not (w.boxes[1] as Control).visible and not w.cancel.visible and w.collapse.visible and w.find(5).visible, "collapsed: the bar alone")
	w.toggle_collapsed()
	_check((w.boxes[1] as Control).visible and w.cancel.visible, "expanded again")
	# Round 899: the frames drag it (c:0x5a4de0's CNIFDragableArea); the
	# buttons keep their clicks; an opening puts it home (c:0x799a20).
	var top := w.find(5)
	_check(top.mouse_filter == Control.MOUSE_FILTER_STOP and w.find(6).mouse_filter == Control.MOUSE_FILTER_STOP
		and (w.boxes[1] as Control).mouse_filter == Control.MOUSE_FILTER_STOP, "the frames are drag handles")
	var host := Control.new()
	host.size = Vector2(1280, 1024)
	host.add_child(w)
	var home := w.position
	var press := InputEventMouseButton.new()
	press.button_index = MOUSE_BUTTON_LEFT
	press.pressed = true
	press.global_position = home + Vector2(10, 5)
	w._on_drag_input(press)
	var motion := InputEventMouseMotion.new()
	motion.global_position = home + Vector2(-290, 105)
	w._on_drag_input(motion)
	var release := InputEventMouseButton.new()
	release.button_index = MOUSE_BUTTON_LEFT
	release.global_position = motion.global_position
	w._on_drag_input(release)
	_check(w.position == home + Vector2(-300, 100) and not w.dragging, "a drag moves it by the pointer (%s -> %s)" % [home, w.position])
	w.place_home()
	_check(w.position == home, "placed home again (%s)" % [w.position])
	host.remove_child(w)
	_escape_window = w
	host.free()

func _init() -> void:
	_check(int(HudActionPane.MOTION_SWAPS[HudActionPane.FREE_PVP_OFF][0]) == 1017
		and String(HudActionPane.MOTION_SWAPS[HudActionPane.FREE_PVP_OFF][1]).ends_with("icon_cha_frpvp_off.ddj")
		and String(HudActionPane.MOTION_SWAPS[HudActionPane.FREE_PVP_ON][2]) == "UIIT_STT_FRPVP_ON", "action 1017's icons 0x54 / 0x55 (c:0x9d7100)")
	_test_codec()
	_test_rules()
	_test_model()
	_test_spawn_and_client()
	_test_window()

## The built window, for _initialize's Escape check.
var _escape_window: FreePvpWindow

## Round 899: Escape closes the window (vslot_043 c:0x5a4dc0: hide, then
## c:0x799cc0(0)) through HudPanels' Escape; closed, Escape passes on. Here,
## not in _init: FreePvpUi and HudPanels name the autoloads.
func _initialize() -> void:
	var ui_script := load("res://scripts/world/free_pvp_ui.gd") as GDScript
	var panels_script := load("res://scripts/ui/hud/hud_panels.gd") as GDScript
	_check(ui_script != null and ui_script.can_instantiate() and panels_script != null and panels_script.can_instantiate(),
		"FreePvpUi and HudPanels compile")
	if ui_script != null and panels_script != null and _escape_window != null:
		var w := _escape_window
		var ui: Node = ui_script.new()
		ui.set("window", w)
		ui.get("model").toggle_window(false)
		w.visible = true
		var panels: Node = panels_script.new(UiBuilder.new())
		panels.set("free_pvp_ui", ui)
		_check(bool(panels.call("_escape_close")) and not w.visible and not ui.get("model").window_open, "Escape closes the open window")
		_check(not bool(ui.call("escape_close")), "closed: Escape is not taken")
		_check(ui.get("model").toggle_window(false) and ui.get("model").window_open, "the action opens it again")
		panels.free()
		ui.free()
		w.free()
	if _failures > 0:
		print("%d failure(s)" % _failures)
		quit(1)
	else:
		print("all free pvp checks passed")
		quit(0)
