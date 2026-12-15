extends SceneTree

## Round 909: the dead window drags, and another player's life state is kept.
##
## - The dead window (ReviveBox, CIFMessageBox purpose 3), the resurrection
##   offer (kind 4) and the rebirth question (kind 8, AcademyMsgBox) each
##   carry CIFMessageBox's drag strip (READ c:0x63e380 / c:0x63b420: a
##   CIFDragableArea at (10, 0), the width less 21 by 0x22). A press on it,
##   a motion and a release -- pushed into the viewport, so Godot's own
##   hit-testing picks the control -- move the box by the motion; a button
##   still answers; the next box opens at CMessageBoxManager's point again
##   (each open makes a new box, c:0x6ec5d0).
## - NetClient keeps 0x30BF kind 0 (the life state, READ s:0x4a9caa /
##   c:0x8a80a0 case 0) per player in view, not this player's own, and
##   forgets it when the player leaves.
##
## Needs Media.pk2 for the box layouts (skips that half without it). Run
## headless on the render box: `client/tools/remote_godot.sh tests`.

const MEDIA := "/opt/sro-files/client/Media.pk2"
const PANELS_PATH := "res://scripts/ui/hud/hud_panels.gd"
## HudPanels.REVIVE_PROMPT (not named: the panels compile only once the
## NetClient autoload is up, after this script).
const REVIVE_PROMPT := "RevivePrompt"

var _failures := 0
## The boxes' own 1280 x 1024 view (the headless root is 64 x 64).
var _vp: SubViewport

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	_test_life_book()
	await _test_boxes()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

# --- NetClient's life book --------------------------------------------------

func _state(id: int, kind: int, value: int) -> Packet:
	var d := PackedByteArray()
	d.resize(6)
	d.encode_u32(0, id)
	d.encode_u8(4, kind)
	d.encode_u8(5, value)
	return Packet.new(WorldNet.OP_STATE_CHANGE, d)

func _left(id: int) -> Packet:
	var d := PackedByteArray()
	d.resize(8)
	d.encode_s64(0, id)
	return Packet.new(WorldNet.OP_ENTITY_LEFT, d)

func _test_life_book() -> void:
	_check(WorldNet.STATE_KIND_LIFE == 0 and WorldNet.LIFE_ALIVE == 1 and WorldNet.LIFE_DEAD == 2,
		"0x30BF kind 0 is the life state, 1 alive and 2 dead (READ s:0x4a9caa)")
	var net: Node = (load("res://scripts/net/net_client.gd") as GDScript).new()
	net.set("own_character_id", 5)
	var heard: Array = []
	net.state_changed.connect(func(c) -> void: heard.append(c))
	net.call("_dispatch", _state(7, WorldNet.STATE_KIND_LIFE, WorldNet.LIFE_DEAD))
	var lives: Dictionary = net.get("user_lives")
	_check(int(lives.get(7, 0)) == WorldNet.LIFE_DEAD, "another player's death is kept (%s)" % [lives])
	_check(heard.size() == 1 and (heard[0] as WorldNet.StateChange).kind == WorldNet.STATE_KIND_LIFE,
		"and reaches state_changed for World3D")
	net.call("_dispatch", _state(5, WorldNet.STATE_KIND_LIFE, WorldNet.LIFE_DEAD))
	lives = net.get("user_lives")
	_check(not lives.has(5), "this player's own is not kept among the others' (%s)" % [lives])
	net.call("_dispatch", _state(7, WorldNet.STATE_KIND_LIFE, WorldNet.LIFE_ALIVE))
	lives = net.get("user_lives")
	_check(int(lives.get(7, 0)) == WorldNet.LIFE_ALIVE, "the revive is kept (%s)" % [lives])
	net.call("_dispatch", _state(7, WorldNet.STATE_KIND_LIFE, WorldNet.LIFE_DEAD))
	net.call("_dispatch", _left(7))
	lives = net.get("user_lives")
	_check(not lives.has(7), "who leaves takes their life state along (%s)" % [lives])
	net.free()

# --- The boxes' drag strip --------------------------------------------------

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

## The strip on `box`: its rect (10, 0, width - 21, 0x22), no button under it.
func _check_strip(box: Control, what: String) -> bool:
	var strip := box.get_node_or_null("DragStrip") as Control
	_check(strip != null, "%s: a drag strip" % what)
	if strip == null:
		return false
	var want := Rect2(10, 0, box.size.x - 21, 0x22)
	_check(Rect2(strip.position, strip.size).is_equal_approx(want),
		"%s: at (10, 0), %d x 34 for a %d-wide box (%s)" % [what, int(box.size.x - 21), int(box.size.x), Rect2(strip.position, strip.size)])
	var clear := true
	for b in box.find_children("*", "BaseButton", true, false):
		if (b as Control).is_visible_in_tree() and (b as Control).get_global_rect().intersects(strip.get_global_rect()):
			clear = false
	_check(clear, "%s: no button under the strip" % what)
	return true

func _test_boxes() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the boxes (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	var entry := ObjectLoader.find_file(pk2, "server_dep\\silkroad\\textdata\\textuisystem.txt") if pk2 != null else null
	var table := UiTextTable.parse(pk2.read_file(entry)) if entry != null else null
	_check(table != null, "textuisystem.txt reads")
	if table == null:
		return
	_vp = SubViewport.new()
	_vp.size = Vector2i(1280, 1024)
	root.add_child(_vp)
	await process_frame
	var builder := UiBuilder.new(pk2, table)
	var panels: Control = (load(PANELS_PATH) as GDScript).new(builder)
	_vp.add_child(panels)
	await process_frame
	var asked: Array = []
	panels.connect("revive_requested", func(option: int) -> void: asked.append(option))
	# The dead window, above max level 10 (the help button).
	panels.call("show_revive_prompt", "You were killed.", 50)
	await process_frame
	var box := panels.get_node_or_null(REVIVE_PROMPT) as Control
	_check(box is ReviveBox, "the dead window opens")
	if not box is ReviveBox:
		return
	# CMessageBoxManager's point in whatever view the headless root has.
	var view := box.get_viewport_rect().size
	var home := Vector2(floorf(view.x / 2.0) - 0x9a, floorf(view.y / 2.0) - 0x4a)
	_check(box.position == home, "at CMessageBoxManager's point (%s, want %s)" % [box.position, home])
	_check(box.size == Vector2(400, 210), "400 x 210 (%s)" % box.size)
	if _check_strip(box, "the dead window"):
		var strip := box.get_node("DragStrip") as Control
		var grab := strip.get_global_rect().get_center()
		await _drag(grab, Vector2(-300, 250))
		_check(box.position == home + Vector2(-300, 250),
			"dragged by its top band: moved by the pointer's motion (%s, want %s)" % [box.position, home + Vector2(-300, 250)])
		_check(asked.is_empty() and panels.get_node_or_null(REVIVE_PROMPT) == box,
			"the drag pressed nothing; the box stays open")
		# A press below the band is not a drag (the body of the box).
		var body_at := box.get_global_rect().position + Vector2(200, 60)
		var before := box.position
		await _drag(body_at, Vector2(80, 40))
		_check(box.position == before, "a drag from the box's body does not move it (%s)" % box.position)
		# Its point button still answers where the box now is.
		var point := (box as ReviveBox).button_centre("RevivePoint")
		var box_at := box.position
		_push_button(point, true)
		await process_frame
		_push_button(point, false)
		await process_frame
		_check(asked == [1], "the dragged box's return-point button asks for option 1 (%s; clicked %s, box at %s, view %s)" % [asked, point, box_at, view])
		_check(panels.get_node_or_null(REVIVE_PROMPT) == null or not is_instance_valid(box) or box.is_queued_for_deletion(),
			"and the box closes")
	# The next death's box: back at the point (a new box each open).
	panels.call("show_revive_prompt", "You were killed.", 50)
	await process_frame
	var again := panels.get_node_or_null(REVIVE_PROMPT) as Control
	_check(again != null and again.position == home, "the next box opens at the point again (%s)" % [again.position if again != null else null])
	panels.call("hide_revive_prompt")
	# The resurrection offer (kind 4) and the rebirth question (kind 8).
	panels.call("show_resurrect_offer", 4)
	await process_frame
	var offer := panels.get_node_or_null("ResurrectOffer") as Control
	_check(offer is ReviveBox, "the kind-4 offer opens")
	if offer != null and _check_strip(offer, "the kind-4 offer"):
		var at := offer.position
		await _drag((offer.get_node("DragStrip") as Control).get_global_rect().get_center(), Vector2(120, -90))
		_check(offer.position == at + Vector2(120, -90), "the kind-4 offer drags (%s)" % offer.position)
		(offer as ReviveBox).chosen.emit(0)
		await process_frame
	panels.call("show_resurrect_offer", 8)
	await process_frame
	var rmut := panels.get_node_or_null("ResurrectOffer") as Control
	_check(rmut is AcademyMsgBox, "the kind-8 rebirth question opens (AcademyMsgBox)")
	if rmut != null and _check_strip(rmut, "the kind-8 question"):
		var at := rmut.position
		await _drag((rmut.get_node("DragStrip") as Control).get_global_rect().get_center(), Vector2(-60, 70))
		_check(rmut.position == at + Vector2(-60, 70), "the kind-8 question drags (%s)" % rmut.position)
	panels.queue_free()
	await process_frame
