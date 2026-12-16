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
	var watchdog := create_timer(120.0)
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

## A point of the box below the band and on no button: its body.
func _body_point(box: Control) -> Vector2:
	var r := box.get_global_rect()
	for y in [0x22 + 8, 0x22 + 20, 0x22 + 40]:
		for fx in [0.5, 0.25, 0.75]:
			var p := r.position + Vector2(floorf(r.size.x * fx), y)
			var free := true
			for b in box.find_children("*", "BaseButton", true, false):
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
	]

## Builds `make`'s box into the view at its own point; null on failure.
func _open(make: Callable) -> HudCosBox:
	var box: HudCosBox = make.call()
	if box == null:
		return null
	_vp.add_child(box)
	box.call("place_on", Vector2(_vp.size))
	await process_frame
	return box

func _listen(box: HudCosBox, heard: Array) -> void:
	box.accepted.connect(func(_t: String) -> void: heard.append("ok"))
	box.cancelled.connect(func() -> void: heard.append("cancel"))
	if box is AcademyJoinAskBox:
		(box as AcademyJoinAskBox).answered.connect(func(yes: bool) -> void: heard.append("yes" if yes else "no"))

## Untyped: a freed box is no longer a Control.
func _gone(box) -> bool:
	return not is_instance_valid(box) or (box as Node).is_queued_for_deletion() or not (box as Node).is_inside_tree()

func _one(what: String, make: Callable, button_name: String, want: String, i: int) -> void:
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
	_listen(box, heard)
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
	var btn := box.button(button_name)
	if _check(btn != null and btn.is_visible_in_tree(), "%s: its %s is shown" % [what, button_name]):
		await _click(btn.get_global_rect().get_center())
		_check(heard == [want], "%s: %s still answers where the box was dragged (%s, want [%s])" % [what, button_name, heard, want])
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
		await _one(String(c[0]), c[1] as Callable, String(c[2]), String(c[3]), i)
	await _test_mall_open()
