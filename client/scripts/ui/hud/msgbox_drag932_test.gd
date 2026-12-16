extends SceneTree

## Round 932: the other CIFMessageBoxes drag by their top band too.
##
## Round 909 put CIFMessageBox's drag strip (READ c:0x63e380 / c:0x63b420: a
## CIFDragableArea at (10, 0), the width less 21 by 0x22, re-laid out on
## resize) on the dead window, the resurrection offer and the rebirth
## question. The other boxes that are CMessageBoxManager / CIFMessageBox
## boxes in the original carry it now: GuildMsgBox (the guild's question
## boxes and the crest boxes), FriendMsgBox (the friend request, the friend
## made, the exchange request), MsgBoxInif (the return point, an item used on
## another, a cancellable buff, the Dimension hole, the timer reset),
## MallEnterBox (F10's warning), RepairBox (Repair All) and AcademyJoinAskBox
## (the guardian's matching question).
##
## For each: the strip at its rect for the box's own size, no button or edit
## under it; a press on it, three motions and a release -- pushed into the
## viewport, so Godot's own hit-testing picks the control -- move the box by
## the motion, unclamped; a drag from the box's body does not; a button then
## answers where the box was dragged and closes it; the next box of the kind
## opens at its point again (a new box each open, c:0x6ec5d0).
##
## Round 937 adds the rest (each made with CIFMessageBox's class, READ in
## HudCosBox's and PartyMatchConfirm's headers): HudCosBox's MsgBoxInsertMsg
## boxes -- the COS naming box and the two OURS boxes on its shell (rename,
## custom title), Add friend, Add block, the stall's title and greeting, the
## guild's grant name and founding name -- and the transport's terminate
## question (MsgBoxINIF); PartyMatchConfirm's MsgBoxSimple -- the generic
## question, a resized one, the guild's expel question (280 x 144) and its
## notice (style 0, OK only), the academy's question and the job guild's
## question built on it. The edit boxes also: the edit keeps the keyboard
## through the drags, typing still goes into it, and OK hands the typed text.
##
## Round 939: the store's boxes (StoreMessageBox: CItemMallConfirmBuy and
## CIFMessageBox modes 2, 3, 5 and 6 -- sell, buy back, deposit, withdraw, the
## gold boxes, the exchange's item and gold, the split, the stall's three)
## carry the same strip, with the same checks; a focused count or amount keeps
## the keyboard through the drags and OK hands what was typed. And the order
## (MsgBoxOrder): in World3D's layout -- a host added before the chat (as
## HudCos is), the chat, the system list, then the panels -- a box that opens
## in the host is picked over the chat and the list where it covers them
## (Godot's own picking: the hovered control after a motion), answers there,
## the chat and the list keep the points it does not cover and get them back
## when it closes, a strip press puts a chat that was moved up back under the
## box, store boxes in a panel window and in the host answer over the chat
## and the list, and the chat still types afterwards.
##
## Needs Media.pk2 for the box layouts (skips without it). Run headless on
## the render box: `client/tools/remote_godot.sh tests`.

const MEDIA := "/opt/sro-files/client/Media.pk2"

var _failures := 0
## The boxes' own 1280 x 1024 view (the headless root is 64 x 64).
var _vp: SubViewport
var _builder: UiBuilder

func _check(cond: bool, msg: String) -> bool:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1
	return cond

func _initialize() -> void:
	var watchdog := create_timer(300.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await _test_boxes()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

# --- Input, as 909's suite pushes it ------------------------------------------

func _push_button(at: Vector2, pressed: bool) -> void:
	var e := InputEventMouseButton.new()
	e.button_index = MOUSE_BUTTON_LEFT
	e.pressed = pressed
	e.button_mask = MOUSE_BUTTON_MASK_LEFT if pressed else 0
	e.position = at
	e.global_position = at
	_vp.push_input(e)

func _push_motion(at: Vector2, rel: Vector2) -> void:
	var e := InputEventMouseMotion.new()
	e.button_mask = MOUSE_BUTTON_MASK_LEFT
	e.position = at
	e.global_position = at
	e.relative = rel
	_vp.push_input(e)

## Drags from `from` by `by` in three motions, as a hand does.
func _drag(from: Vector2, by: Vector2) -> void:
	_push_button(from, true)
	await process_frame
	for i in range(1, 4):
		_push_motion(from + by * (float(i) / 3.0), by / 3.0)
		await process_frame
	_push_button(from + by, false)
	await process_frame

func _click(at: Vector2) -> void:
	_push_button(at, true)
	await process_frame
	_push_button(at, false)
	await process_frame

## Types `s` a key per character, as the OS delivers letters and digits
## (keycode and unicode), into whatever holds the view's keyboard focus.
func _type(s: String) -> void:
	for ch in s:
		for pressed in [true, false]:
			var e := InputEventKey.new()
			e.pressed = pressed
			e.keycode = OS.find_keycode_from_string(ch.to_upper())
			e.physical_keycode = e.keycode
			e.unicode = ch.unicode_at(0)
			_vp.push_input(e)
		await process_frame

## The strip on `box`: its rect (10, 0, width - 21, 0x22), nothing a player
## clicks or types into under it.
func _check_strip(box: Control, what: String) -> bool:
	var strip := box.get_node_or_null("DragStrip") as Control
	if not _check(strip != null, "%s: a drag strip" % what):
		return false
	var want := Rect2(10, 0, box.size.x - 21, 0x22)
	_check(Rect2(strip.position, strip.size).is_equal_approx(want),
		"%s: at (10, 0), %d x 34 for a %d-wide box (%s)" % [what, int(box.size.x - 21), int(box.size.x), Rect2(strip.position, strip.size)])
	_check(strip.get_index() == box.get_child_count() - 1, "%s: the strip is the box's top child" % what)
	var under: Array = []
	for c in box.find_children("*", "Control", true, false):
		var n := c as Control
		if n == strip or not n.is_visible_in_tree():
			continue
		if not (n is BaseButton or n is LineEdit or n is TextEdit):
			continue
		if n.get_global_rect().intersects(strip.get_global_rect()):
			under.append("%s %s" % [n.name, n.get_global_rect()])
	_check(under.is_empty(), "%s: no button or edit under the strip %s" % [what, under])
	return true

## A point of the box below the band and on no button or edit: its body.
func _body_point(box: Control) -> Vector2:
	var r := box.get_global_rect()
	var busy: Array = box.find_children("*", "BaseButton", true, false) + box.find_children("*", "LineEdit", true, false)
	for y in [0x22 + 8, 0x22 + 20, 0x22 + 40]:
		for fx in [0.5, 0.25, 0.75]:
			var p := r.position + Vector2(floorf(r.size.x * fx), y)
			var free := true
			for b in busy:
				if (b as Control).is_visible_in_tree() and (b as Control).get_global_rect().grow(2).has_point(p):
					free = false
			if free:
				return p
	return r.position + Vector2(r.size.x / 2.0, r.size.y - 4)

# --- The boxes ------------------------------------------------------------

## [what, maker (returns the built box, not yet in the tree), the button to
## press after the drag, the answer that press gives].
func _cases() -> Array:
	var b := _builder
	var req := FriendNet.Request.new()
	req.job = 1
	req.asker_jid = 2
	req.asker_name = "Qatester01"
	return [
		["guild invitation (0x0F)", func() -> HudCosBox:
			var x := GuildMsgBox.new()
			return x if x.build_guild_box(b, GuildMsgBox.Kind.INVITE, "Qatester01", "Qaguild") else null,
			"GDR_MBIN_BTN_CANCEL", "cancel"],
		["guild founding question (0x12, 440 wide, centred)", func() -> HudCosBox:
			var x := GuildMsgBox.new()
			return x if x.build_guild_box(b, GuildMsgBox.Kind.CREATE, "", "Qaguild") else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["guild leave (0x14)", func() -> HudCosBox:
			var x := GuildMsgBox.new()
			return x if x.build_guild_box(b, GuildMsgBox.Kind.LEAVE) else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["union request (0x1d, 470 wide)", func() -> HudCosBox:
			var x := GuildMsgBox.new()
			return x if x.build_guild_box(b, GuildMsgBox.Kind.UNION_REQUEST, "", "Qaguild") else null,
			"GDR_MBIN_BTN_CANCEL", "cancel"],
		["guild crest (0x15, 460 x 210)", func() -> HudCosBox:
			var x := GuildMsgBox.new()
			return x if x.build_crest_box(b, GuildMsgBox.Kind.CREST) else null,
			"GDR_MBIN_BTN_CANCEL", "cancel"],
		["guild crest registered (0x1a)", func() -> HudCosBox:
			var x := GuildMsgBox.new()
			return x if x.build_crest_box(b, GuildMsgBox.Kind.CREST_DONE) else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["friend request (0x23)", func() -> HudCosBox:
			var x := FriendMsgBox.new()
			return x if x.build_request(b, req) else null,
			"GDR_MBIN_BTN_CANCEL", "cancel"],
		["friend made (0x22)", func() -> HudCosBox:
			var x := FriendMsgBox.new()
			return x if x.build_added(b, "Qatester01", "Qatester02") else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["exchange request (7)", func() -> HudCosBox:
			var x := FriendMsgBox.new()
			return x if x.build_exchange_request(b, "Qatester01") else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["return point (5)", func() -> HudCosBox:
			var x := MsgBoxInif.new()
			return x if x.build_kind(b, MsgBoxInif.Kind.RETURN_POINT, "RecallDesignatePrompt", "Qazone") else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["item used on another (0x1f)", func() -> HudCosBox:
			var x := MsgBoxInif.new()
			return x if x.build_kind(b, MsgBoxInif.Kind.ITEM_USE, "UseOnConfirm") else null,
			"GDR_MBIN_BTN_CANCEL", "cancel"],
		["cancellable buff (0x20)", func() -> HudCosBox:
			var x := MsgBoxInif.new()
			return x if x.build_kind(b, MsgBoxInif.Kind.BUFF_CANCEL, "BuffCancelConfirm") else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["Dimension hole (0x2e, 500 wide)", func() -> HudCosBox:
			var x := MsgBoxInif.new()
			return x if x.build_kind(b, MsgBoxInif.Kind.MAGIC_HOLE, "MagicHoleConfirm") else null,
			"GDR_MBIN_BTN_CANCEL", "cancel"],
		["timer reset (OURS box on 0x2e's shell)", func() -> HudCosBox:
			var x := MsgBoxInif.new()
			return x if x.build_kind(b, MsgBoxInif.Kind.DUNGEON_TICKET, "FgwResetConfirm") else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["Repair All (0x0C, 400 x 210)", func() -> HudCosBox:
			var x := RepairBox.new()
			return x if x.build_repair_all(b, 522) else null,
			"GDR_MBIN_BTN_OK", "ok"],
		["the guardian's question (0xe, 360 x 215)", func() -> HudCosBox:
			var x := AcademyJoinAskBox.new()
			return x if x.build_join_ask(b, {"name": "Qatester01", "level": 30, "max_level": 30}, 0) else null,
			"GDR_MBIN_BTN_OK", "yes"],
		# Round 937: HudCosBox's MsgBoxInsertMsg boxes (the fifth field: what
		# is typed into the edit after the drags) and the terminate question.
		["COS naming box (306 x 151)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_name_input(b) else null,
			"GDR_MB_INSERT_MSG_BTN_OK", "ok", "Qapet7"],
		["rename box (OURS, on the naming box)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_rename_input(b) else null,
			"GDR_MB_INSERT_MSG_BTN_OK", "ok", "Qaname1"],
		["custom title box (OURS, on the naming box)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_custom_title_input(b) else null,
			"GDR_MB_INSERT_MSG_BTN_CANC", "cancel", "Qatitle"],
		["Add friend (purpose 4, the name filled in)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_friend_add_input(b, "Qatester02") else null,
			"GDR_MB_INSERT_MSG_BTN_OK", "ok", "x9"],
		["Add block (purpose 7)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_block_add_input(b) else null,
			"GDR_MB_INSERT_MSG_BTN_OK", "ok", "Qablock3"],
		["stall title (purpose 0, 280 x 144)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_stall_input(b, false, "") else null,
			"GDR_MB_INSERT_MSG_BTN_OK", "ok", "Qa stall"],
		["stall greeting (purpose 1, 420 x 144)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_stall_input(b, true, "Hi") else null,
			"GDR_MB_INSERT_MSG_BTN_OK", "ok", "Qa1"],
		["grant name (purpose 3, 360 x 170)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_grant_name_input(b, "Qatester01") else null,
			"GDR_MB_INSERT_MSG_BTN_OK", "ok", "Qagrant"],
		["guild name (purpose 2, 280 x 144)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_guild_name_input(b) else null,
			"GDR_MB_INSERT_MSG_BTN_CANC", "cancel", "Qaguild2"],
		["transport's terminate question (0xd, 388 x 144)", func() -> PartyMatchBox:
			var x := HudCosBox.new()
			return x if x.build_clean_confirm(b) else null,
			"GDR_MBIN_BTN_OK", "ok"],
		# PartyMatchConfirm: 0x788270's MsgBoxSimple.
		["generic question (MsgBoxSimple, 360 x 151)", func() -> PartyMatchBox:
			var x := PartyMatchConfirm.new()
			return x if x.build(b, "Qa question?") else null,
			"@yes", "yes"],
		["a resized question (360 x 160)", func() -> PartyMatchBox:
			var x := PartyMatchConfirm.new()
			return x if x.build(b, "Qa question?", Vector2(360, 160)) else null,
			"@no", "no"],
		["guild expel question (280 x 144)", func() -> PartyMatchBox:
			return GuildMsgBox.expel_question(b, "Qatester01"),
			"@no", "no"],
		["guild notice (style 0, OK only)", func() -> PartyMatchBox:
			return GuildMsgBox.notice_box(b, "UIIT_MSG_GUILD_CREST_DELETE_COMPLETE"),
			"@yes", "yes"],
		["academy question (text-sized, two lines)", func() -> PartyMatchBox:
			var x := AcademyMsgBox.new()
			return x if x.build_academy(b, "<sml2>Qa line one<br>Qa line two, a longer one than the first</sml2>") else null,
			"@yes", "yes"],
		["job guild question (on the generic box)", func() -> PartyMatchBox:
			var x := JobConfirmBox.new()
			return x if x.build_sml(b, "<sml2>Qa job question</sml2>") else null,
			"@no", "no"],
	]

## Builds `make`'s box into the view at its own point; null on failure.
## A CMessageBoxManager box at the manager's point (place_on); the others
## centred, as their callers place them (centre_on: 0x798b70).
func _open(make: Callable) -> PartyMatchBox:
	var box: PartyMatchBox = make.call()
	if box == null:
		return null
	_vp.add_child(box)
	if box.has_method("place_on"):
		box.call("place_on", Vector2(_vp.size))
	else:
		box.centre_on(Vector2(_vp.size))
	await process_frame
	return box

## `typed` gets OK's text (an edit box's).
func _listen(box: PartyMatchBox, heard: Array, typed: Array = []) -> void:
	if box is HudCosBox:
		(box as HudCosBox).accepted.connect(func(t: String) -> void:
			heard.append("ok")
			typed.append(t))
		(box as HudCosBox).cancelled.connect(func() -> void: heard.append("cancel"))
	if box is AcademyJoinAskBox:
		(box as AcademyJoinAskBox).answered.connect(func(yes: bool) -> void: heard.append("yes" if yes else "no"))
	if box is PartyMatchConfirm:
		(box as PartyMatchConfirm).confirmed.connect(func() -> void: heard.append("yes"))
		(box as PartyMatchConfirm).declined.connect(func() -> void: heard.append("no"))

## Untyped: a freed box is no longer a Control.
func _gone(box) -> bool:
	return not is_instance_valid(box) or (box as Node).is_queued_for_deletion() or not (box as Node).is_inside_tree()

func _one(what: String, make: Callable, button_name: String, want: String, i: int, to_type: String = "") -> void:
	var box := await _open(make)
	if not _check(box != null, "%s: builds from the layout" % what):
		return
	var home := box.position
	if not _check_strip(box, what):
		box.queue_free()
		return
	# Each box its own way across the view, unclamped (one ends partly off it).
	var by := Vector2(-220 + 40 * (i % 7), 160 - 50 * (i % 5))
	var strip := box.get_node("DragStrip") as Control
	await _drag(strip.get_global_rect().get_center(), by)
	_check(box.position == home + by, "%s: dragged by its top band, moved by the pointer's motion (%s, want %s)" % [what, box.position, home + by])
	var heard: Array = []
	var typed: Array = []
	_listen(box, heard, typed)
	_check(heard.is_empty() and not _gone(box), "%s: the drag answered nothing; the box stays open" % what)
	# By the strip's left end until the box hangs 30 past the view's right
	# edge (unclamped; the pointer stays in the view), then back.
	var at := box.position
	var far := Vector2(1280 - (box.position.x + box.size.x) + 30, 0)
	await _drag(strip.get_global_rect().position + Vector2(3, 3), far)
	_check(box.position == at + far and box.position.x + box.size.x > 1280.0,
		"%s: dragged partly off the view's right edge, not clamped (%s)" % [what, box.position])
	await _drag(strip.get_global_rect().position + Vector2(3, 3), -far)
	_check(box.position == at, "%s: and back (%s)" % [what, box.position])
	var before := box.position
	await _drag(_body_point(box), Vector2(80, 40))
	_check(box.position == before, "%s: a drag from the box's body does not move it (%s)" % [what, box.position])
	# An edit box: the edit kept the keyboard through the drags, and keys go
	# into it where the box now stands.
	var want_text := ""
	if to_type != "":
		var edit := (box as HudCosBox).edit if box is HudCosBox else null
		if _check(edit != null and edit.is_visible_in_tree(), "%s: its edit is shown" % what):
			_check(edit.has_focus(), "%s: the edit still has the keyboard after the drags (focus %s)" % [what, _vp.gui_get_focus_owner()])
			var c := edit.caret_column
			want_text = edit.text.substr(0, c) + to_type + edit.text.substr(c)
			await _type(to_type)
			_check(edit.text == want_text, "%s: typing after the drag goes into the edit (%s, want %s)" % [what, edit.text, want_text])
	# "@yes" / "@no": MsgBoxSimple's two buttons as PartyMatchConfirm finds
	# them (by their order).
	var btn: BaseButton = (box as PartyMatchConfirm)._find_button(button_name == "@yes") if button_name.begins_with("@") \
		else box.button(button_name)
	if _check(btn != null and btn.is_visible_in_tree(), "%s: its %s is shown" % [what, button_name]):
		await _click(btn.get_global_rect().get_center())
		_check(heard == [want], "%s: %s still answers where the box was dragged (%s, want [%s])" % [what, button_name, heard, want])
		if to_type != "" and want == "ok":
			_check(typed == [want_text], "%s: OK hands the typed text (%s, want %s)" % [what, typed, want_text])
		_check(_gone(box), "%s: and the box closes" % what)
	if not _gone(box):
		box.queue_free()
	await process_frame
	# The next one: back at the point (a new box each open).
	var again := await _open(make)
	if again != null:
		_check(again.position == home, "%s: the next box opens at its point again (%s, want %s)" % [what, again.position, home])
		again.queue_free()
		await process_frame

func _test_mall_open() -> void:
	# F10's path: MallEnterBox.open on the HUD (its own refusal while one is up).
	var hud := Control.new()
	hud.name = "Hud"
	hud.size = Vector2(_vp.size)
	_vp.add_child(hud)
	await process_frame
	var opened: Array = []
	var box := MallEnterBox.open(_builder, hud, func() -> void: opened.append(true))
	if not _check(box != null, "F10's box (0x1e) opens"):
		hud.queue_free()
		return
	await process_frame
	var home := box.position
	_check(home == Vector2(640 - 0x9a, 512 - 0x4a), "F10's box at CMessageBoxManager's point (%s)" % home)
	_check(box.size == Vector2(400, 210), "F10's box 400 x 210 (%s)" % box.size)
	if _check_strip(box, "F10's box"):
		var strip := box.get_node("DragStrip") as Control
		await _drag(strip.get_global_rect().get_center(), Vector2(250, -300))
		_check(box.position == home + Vector2(250, -300), "F10's box drags (%s)" % box.position)
		_check(MallEnterBox.open(_builder, hud, func() -> void: pass) == null, "a second F10 while it is up opens nothing")
		await _click(box.button("GDR_MBIN_BTN_OK").get_global_rect().get_center())
		_check(opened == [true], "its OK still opens the mall where it was dragged (%s)" % [opened])
	await process_frame
	var again := MallEnterBox.open(_builder, hud, func() -> void: pass)
	_check(again != null and again.position == home, "the next F10 box opens at the point again")
	hud.queue_free()
	await process_frame

func _test_boxes() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the boxes (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	var entry := ObjectLoader.find_file(pk2, "server_dep\\silkroad\\textdata\\textuisystem.txt") if pk2 != null else null
	var table := UiTextTable.parse(pk2.read_file(entry)) if entry != null else null
	if not _check(table != null, "textuisystem.txt reads"):
		return
	_vp = SubViewport.new()
	_vp.size = Vector2i(1280, 1024)
	root.add_child(_vp)
	await process_frame
	_builder = UiBuilder.new(pk2, table)
	var cases := _cases()
	for i in cases.size():
		var c: Array = cases[i]
		await _one(String(c[0]), c[1] as Callable, String(c[2]), String(c[3]), i, String(c[4]) if c.size() > 4 else "")
	await _test_mall_open()
	await _test_store_boxes()
	await _test_order()

# --- Round 939: the store's boxes ----------------------------------------------

## [what, kind, opts, the button pressed after the drags ("ok" / "cancel"),
## what is typed into the focused edit after the drags ("" for none)].
func _store_cases() -> Array:
	var K := StoreMessageBox.Kind
	return [
		["store buy (CItemMallConfirmBuy, 327 x 177)", K.BUY, {"name": "Qaitem", "count": 1, "max": 50, "unit_price": 100}, "cancel", ""],
		["store buy, a GP row too (327 x 199)", K.BUY, {"name": "Qaitem", "count": 1, "max": 50, "unit_price": 100, "gp_unit_price": 3}, "ok", ""],
		["store sell (mode 6, 327 x 175)", K.SELL, {"name": "Qaitem", "count": 1, "max": 50, "unit_price": 10}, "ok", "3"],
		["store buy back (mode 6)", K.BUY_BACK, {"name": "Qaitem", "count": 1, "max": 1, "unit_price": 10}, "cancel", ""],
		["storage deposit (mode 6)", K.DEPOSIT, {"name": "Qaitem", "count": 1, "max": 5, "fixed_price": 10}, "ok", ""],
		["storage withdraw (mode 6)", K.WITHDRAW, {"name": "Qaitem", "count": 1, "max": 50, "fixed_price": 0}, "ok", "2"],
		["storage gold deposit (mode 3, 308 x 148)", K.GOLD_DEPOSIT, {"count": 0, "min": 0, "max": 5000}, "ok", "7"],
		["storage gold withdraw (mode 3)", K.GOLD_WITHDRAW, {"count": 0, "min": 0, "max": 5000}, "cancel", "9"],
		["exchange gold (mode 3)", K.EXCHANGE_GOLD, {"count": 1, "min": 0, "max": 5000}, "ok", ""],
		["drop gold (mode 3, purpose 9)", K.DROP_GOLD, {"count": 0, "min": 0, "max": 5000}, "cancel", ""],
		["exchange item (mode 2, 308 x 148)", K.EXCHANGE_ITEM, {"name": "Qaitem", "stack": 20}, "ok", ""],
		["split a stack (mode 5, 300 x 183)", K.DIVIDE, {"name": "Qaitem", "count": 1, "max": 19, "stack": 20}, "ok", "2"],
		["stall register (mode 3, purpose 10)", K.STALL_REGISTER, {"name": "Qaitem", "stack": 3, "price": 1}, "ok", ""],
		["stall price (mode 3, purpose 10)", K.STALL_PRICE, {"name": "Qaitem", "stack": 3, "price": 25}, "cancel", ""],
		["stall buy (mode 3, purpose 11)", K.STALL_BUY, {"name": "Qaitem", "stack": 3, "price": 25}, "ok", ""],
	]

## The box's OK or Cancel, by the layout's control names.
func _store_button(box: StoreMessageBox, ok: bool) -> BaseButton:
	var names := ["GDR_ITEMMALL_CONFIRM_BTN_BUY", "GDR_MBS_CONFIRM_BTN_SELL", "GDR_MBS_BTN_OK", "GDR_MBDC_BTN_OK"] if ok \
		else ["GDR_ITEMMALL_CONFIRM_BTN_CANCEL", "GDR_MBS_CONFIRM_BTN_CANCEL", "GDR_MBS_BTN_CANCEL", "GDR_MBDC_BTN_CANCEL"]
	for n in names:
		var b := box.find_child(n, true, false) as BaseButton
		if b != null and b.is_visible_in_tree():
			return b
	return null

func _open_store(kind: int, opts: Dictionary, host: Node = null) -> StoreMessageBox:
	var box := StoreMessageBox.new()
	box.name = "StoreBox"
	if not box.build(_builder, kind, opts):
		box.free()
		return null
	(host if host != null else _vp).add_child(box)
	box.global_position = box.screen_position(Vector2(_vp.size))
	await process_frame
	return box

func _one_store(what: String, kind: int, opts: Dictionary, press: String, to_type: String, i: int) -> void:
	var box := await _open_store(kind, opts)
	if not _check(box != null, "%s: builds from the layout" % what):
		return
	var home := box.position
	if not _check_strip(box, what):
		box.queue_free()
		return
	var heard: Array = []
	box.confirmed.connect(func(n: int) -> void: heard.append("ok %d" % n))
	box.cancelled.connect(func() -> void: heard.append("cancel"))
	var focus_before := _vp.gui_get_focus_owner()
	var strip := box.get_node("DragStrip") as Control
	var by := Vector2(-200 + 45 * (i % 7), 150 - 55 * (i % 5))
	await _drag(strip.get_global_rect().get_center(), by)
	_check(box.position == home + by, "%s: dragged by its top band (%s, want %s)" % [what, box.position, home + by])
	_check(heard.is_empty() and not _gone(box), "%s: the drag answered nothing; the box stays open" % what)
	var at := box.position
	var far := Vector2(1280 - (box.position.x + box.size.x) + 30, 0)
	await _drag(strip.get_global_rect().position + Vector2(3, 3), far)
	_check(box.position == at + far and box.position.x + box.size.x > 1280.0,
		"%s: dragged partly off the view's right edge, not clamped (%s)" % [what, box.position])
	await _drag(strip.get_global_rect().position + Vector2(3, 3), -far)
	_check(box.position == at, "%s: and back (%s)" % [what, box.position])
	var before := box.position
	await _drag(_body_point(box), Vector2(80, 40))
	_check(box.position == before, "%s: a drag from the box's body does not move it (%s)" % [what, box.position])
	_check(_vp.gui_get_focus_owner() == focus_before, "%s: the drags leave the keyboard where it was (%s)" % [what, _vp.gui_get_focus_owner()])
	var typed := false
	if to_type != "":
		var edit := _vp.gui_get_focus_owner() as LineEdit
		if _check(edit != null and box.is_ancestor_of(edit), "%s: its edit holds the keyboard" % what):
			var c := edit.caret_column
			var want_text := edit.text.substr(0, c) + to_type + edit.text.substr(c)
			await _type(to_type)
			_check(edit.text == want_text or edit.text == str(int(want_text)),
				"%s: typing after the drags goes into the edit (%s, want %s)" % [what, edit.text, want_text])
			typed = true
	var want := ("ok %d" % box.count) if press == "ok" else "cancel"
	var btn := _store_button(box, press == "ok")
	if _check(btn != null, "%s: its %s is shown" % [what, press]):
		await _click(btn.get_global_rect().get_center())
		_check(heard == [want], "%s: %s answers where the box was dragged (%s, want [%s])" % [what, press, heard, want])
		if typed and press == "ok":
			_check(heard == [want], "%s: OK hands the typed count (%s)" % [what, heard])
		_check(_gone(box) or not box.visible, "%s: and the box closes" % what)
	if is_instance_valid(box) and not box.is_queued_for_deletion():
		box.queue_free()
	await process_frame
	var again := await _open_store(kind, opts)
	if again != null:
		_check(again.position == home, "%s: the next box opens at its point again (%s, want %s)" % [what, again.position, home])
		again.queue_free()
		await process_frame

func _test_store_boxes() -> void:
	var cases := _store_cases()
	for i in cases.size():
		var c: Array = cases[i]
		await _one_store(String(c[0]), int(c[1]), c[2] as Dictionary, String(c[3]), String(c[4]), i)

# --- Round 939: a box above the chat and the system message list -------------

## The control Godot's own picking gives a point (a motion pushed there).
func _picked(at: Vector2) -> Control:
	_push_motion(at, Vector2.ZERO)
	return _vp.gui_get_hovered_control()

func _within(n: Node, c: Control) -> bool:
	return c != null and (c == n or n.is_ancestor_of(c))

func _path_of(c: Control) -> String:
	return String(_ui.get_path_to(c)) if c != null and _ui != null and _ui.is_ancestor_of(c) else str(c)

var _ui: Control

## World3D's order: a box host added before the chat (HudCos), the chat, the
## system list, then the panels (HudPanels.stack_over put the chat and the
## list under them); the chat and the list in MsgBoxOrder.UNDER_BOXES.
func _hud() -> Dictionary:
	_ui = Control.new()
	_ui.name = "Ui"
	_ui.size = Vector2(_vp.size)
	_ui.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_vp.add_child(_ui)
	var host := Control.new()
	host.name = "HostBeforeChat"
	host.size = _ui.size
	host.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_ui.add_child(host)
	var chat := HudChat.new(_builder)
	chat.name = "HudChat"
	_ui.add_child(chat)
	chat.setup()
	chat.position = Vector2(2, 1024 - 56 - chat.size.y)
	var syslog := HudSystemMessage.new(_builder)
	syslog.name = "HudSystemMessage"
	_ui.add_child(syslog)
	syslog.setup()
	syslog.anchor_bottom_right()
	for k in 8:
		syslog.add_message(HudSystemMessage.TYPE_ALWAYS, "Qa system line %d" % k)
	var panels := Control.new()
	panels.name = "Panels"
	panels.size = _ui.size
	panels.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_ui.add_child(panels)
	chat.add_to_group(MsgBoxOrder.UNDER_BOXES)
	syslog.add_to_group(MsgBoxOrder.UNDER_BOXES)
	await process_frame
	await process_frame
	return {"host": host, "chat": chat, "syslog": syslog, "panels": panels}

func _order(h: Dictionary) -> String:
	return str(_ui.get_children().map(func(c) -> String: return String((c as Node).name)))

## A point of `r` at least 6 px outside `cover`, or (-1, -1).
func _uncovered(r: Rect2, cover: Rect2) -> Vector2:
	var grown := cover.grow(6)
	for fy in [0.5, 0.25, 0.75, 0.1, 0.9]:
		for fx in [0.9, 0.75, 0.5, 0.25, 0.1]:
			var p := r.position + Vector2(floorf(r.size.x * fx), floorf(r.size.y * fy))
			if not grown.has_point(p):
				return p
	return Vector2(-1, -1)

## Drags `box` by its strip so `button`'s centre lands on `target`.
func _drag_button_to(box: Control, button: Control, target: Vector2) -> void:
	var strip := box.get_node("DragStrip") as Control
	await _drag(strip.get_global_rect().get_center(), target - button.get_global_rect().get_center())

func _test_order() -> void:
	var h := await _hud()
	var chat: HudChat = h["chat"]
	var syslog: HudSystemMessage = h["syslog"]
	var host: Control = h["host"]
	var panels: Control = h["panels"]
	print("order before any box: %s" % _order(h))
	var chat_pt := chat.get_global_rect().position + Vector2(170, chat.size.y * 0.5)
	var sys_pt := syslog.get_global_rect().get_center()
	var p0 := _picked(chat_pt)
	_check(_within(chat, p0), "before any box: a point of the chat (%s) is picked by the chat (%s)" % [chat_pt, _path_of(p0)])
	var s0 := _picked(sys_pt)
	_check(_within(syslog, s0), "before any box: a point of the system list (%s) is picked by it (%s)" % [sys_pt, _path_of(s0)])

	# 1. A question box in the host below the chat, opened and dragged over it.
	var box := PartyMatchConfirm.new()
	box.name = "QaQuestion"
	if not _check(box.build(_builder, "Qa question?"), "the question box builds"):
		return
	host.add_child(box)
	box.centre_on(Vector2(_vp.size))
	await process_frame
	await process_frame
	_check(host.get_index() > chat.get_index() and host.get_index() > syslog.get_index(),
		"a box opening under the chat's host: the chat and the system list move under the host (%s)" % _order(h))
	_check(panels.get_index() > host.get_index(), "the panels stay above (%s)" % _order(h))
	var heard: Array = []
	_listen(box, heard)
	var no := box._find_button(false)
	await _drag_button_to(box, no, chat_pt)
	_check(box.get_global_rect().intersects(chat.get_global_rect()), "the box now lies over the chat (%s over %s)" % [box.get_global_rect(), chat.get_global_rect()])
	var p1 := _picked(chat_pt)
	_check(p1 == no, "over the chat, the box's No is picked first (%s)" % _path_of(p1))
	var chat_free := _uncovered(chat.get_global_rect(), box.get_global_rect())
	var p_free := _picked(chat_free)
	_check(chat_free.x >= 0.0 and _within(chat, p_free),
		"a point of the chat the box does not cover (%s) is still the chat's (%s)" % [chat_free, _path_of(p_free)])
	await _click(no.get_global_rect().get_center())
	_check(heard == ["no"], "a click on No over the chat answers the box (%s)" % [heard])
	_check(_gone(box), "and the box closes")
	await process_frame
	var p2 := _picked(chat_pt)
	_check(_within(chat, p2), "with the box gone, the point is the chat's again (%s)" % _path_of(p2))

	# 2. Over the system list.
	var box2 := PartyMatchConfirm.new()
	box2.name = "QaQuestion2"
	box2.build(_builder, "Qa question two?")
	host.add_child(box2)
	box2.centre_on(Vector2(_vp.size))
	await process_frame
	await process_frame
	var heard2: Array = []
	_listen(box2, heard2)
	var yes := box2._find_button(true)
	await _drag_button_to(box2, yes, sys_pt)
	var s1 := _picked(sys_pt)
	_check(s1 == yes, "over the system list, the box's Yes is picked first (%s)" % _path_of(s1))
	var lines_before := syslog.lines().size()
	await _click(yes.get_global_rect().get_center())
	_check(heard2 == ["yes"], "a click on Yes over the system list answers the box (%s)" % [heard2])
	_check(syslog.lines().size() == lines_before, "and the list behind it is untouched")
	await process_frame
	var s2 := _picked(sys_pt)
	_check(_within(syslog, s2), "with the box gone, the list's point is its own again (%s)" % _path_of(s2))

	# 3. A press on the strip raises a box that something was put over since
	# (the chat moved back up by hand, as an older build left it).
	var box3 := PartyMatchConfirm.new()
	box3.name = "QaQuestion3"
	box3.build(_builder, "Qa question three?")
	host.add_child(box3)
	box3.centre_on(Vector2(_vp.size))
	await process_frame
	await process_frame
	_ui.move_child(chat, _ui.get_child_count() - 1)
	var heard3: Array = []
	_listen(box3, heard3)
	var no3 := box3._find_button(false)
	await _drag_button_to(box3, no3, chat_pt)
	_check(chat.get_index() < host.get_index(), "a press on the strip puts the chat back under the box's host (%s)" % _order(h))
	_check(_picked(chat_pt) == no3, "and the box's No is picked over the chat")
	await _click(no3.get_global_rect().get_center())
	_check(heard3 == ["no"], "and answers there (%s)" % [heard3])
	await process_frame

	# 4. A store box in a panel window, and one in the host: dragged over the
	# chat and answered there.
	var win := Control.new()
	win.name = "Window_store"
	win.size = Vector2(300, 400)
	win.position = Vector2(700, 100)
	panels.add_child(win)
	var sbox := await _open_store(StoreMessageBox.Kind.SELL, {"name": "Qaitem", "count": 1, "max": 50, "unit_price": 10}, win)
	if _check(sbox != null, "the sell box builds in a panel window"):
		var sh: Array = []
		sbox.cancelled.connect(func() -> void: sh.append("cancel"))
		var cancel := _store_button(sbox, false)
		await _drag_button_to(sbox, cancel, chat_pt)
		_check(_picked(chat_pt) == cancel, "the sell box dragged over the chat: its Cancel is picked first (%s)" % _path_of(_picked(chat_pt)))
		await _click(cancel.get_global_rect().get_center())
		_check(sh == ["cancel"], "and Cancel answers there (%s)" % [sh])
	var gbox := await _open_store(StoreMessageBox.Kind.GOLD_DEPOSIT, {"count": 0, "min": 0, "max": 5000}, host)
	if _check(gbox != null, "the gold box builds in the host below the chat"):
		var gh: Array = []
		gbox.confirmed.connect(func(n: int) -> void: gh.append(n))
		var ok := _store_button(gbox, true)
		await _drag_button_to(gbox, ok, sys_pt)
		_check(_picked(sys_pt) == ok, "the gold box over the system list: its OK is picked first (%s)" % _path_of(_picked(sys_pt)))
		await _type("42")
		await _click(ok.get_global_rect().get_center())
		_check(gh == [42], "OK there hands the typed amount (%s)" % [gh])
	await process_frame

	# 5. The chat still types after the boxes.
	print("order after the boxes: %s" % _order(h))
	var input := chat.find_child("Input", true, false) as Control
	if input != null:
		_picked(input.get_global_rect().get_center())
		await process_frame
	if _check(input != null and input.is_visible_in_tree(), "the chat's input line is shown with the pointer on it"):
		await _click(input.get_global_rect().get_center())
		_check(chat.is_typing(), "a click on the chat's line gives it the keyboard (focus %s)" % _vp.gui_get_focus_owner())
		await _type("qa939")
		_check(chat.input_text() == "qa939", "typing in the chat after the boxes (%s)" % chat.input_text())
	_ui.queue_free()
	_ui = null
	await process_frame
