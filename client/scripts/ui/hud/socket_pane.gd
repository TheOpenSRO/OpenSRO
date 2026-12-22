extends RefCounted
class_name SocketPane

## The alchemy window's socket pane at work (round 1036): the client's
## CNIFSocketWnd, control 72 of nifenchantwnd.2dt. AlchemyWindow builds the
## pane and passes it items, clicks and time; HudPanels sends what it asks.
## docs/protocol/alchemy.md "Sockets" has the exchange. READ, unless noted:
##
## - An item goes into slot 70 (vslot 28, 0x59f3e0) while no operation runs
##   and no mode is on: equipment of the 11th degree or more, a weapon or a
##   chest piece. Its name goes on the note.
## - "Make Socket" (0x592be0) turns on mode 1 with cursor 0xae, "Remove
##   Socket" (0x592c30) mode 2 with 0xaf; the click on a hole then acts
##   (0x5933d0). Making starts a 400 ms gauge; removing asks first
##   (UIIT_STT_SOCKET_OUT). The request goes out when the gauge is full
##   (0x591a50), and the gauge stays full until the reply.
## - A stone is put down ON a hole, and asks (UIIT_STT_SOCKET_IN). Yes sends
##   at once with a 2000 ms gauge, and the remove button cancels it.
## - A button is on while it can do something (0x5922e0): Make with an
##   unmade hole and a tool in the bag, Remove with a stone and its tool.
## - After a success the pane is reset and the item put in again (0x594020).
##
## OURS: the 10 s limit on a reply, and that an item the table gives no holes
## is refused by the server's answer: this client's item index does not carry
## the count (3 for nearly every weapon and chest piece, MEASURED).

const ErrorText = preload("res://scripts/net/error_text.gd")

## A request: AlchemyNet.SOCKET_* action, the item's bag index, the stone's
## (-1 for none) and the hole.
signal requested(action: int, bag_slot: int, stone_slot: int, hole: int)
signal cancel_requested
signal message(text: String)
## The skill of a stone just removed.
signal stone_removed(skill_id: int)

const ID_PANE := 72
const ID_ITEM := 70
const ID_HOLES := [83, 84, 85]
const ID_CLOSED := [73, 79, 80]
const ID_NOTE := 68
const ID_HELP := 354
const ID_MAKE := 56
const ID_REMOVE := 57
const ID_GAUGE := 211

const MODE_NONE := 0
const MODE_MAKE := 1
const MODE_REMOVE := 2
const MODE_INSERT := 3
## The help line of each mode (0x592a60). The keys' names do not match what
## they say: _ADD asks for a place for a hole, _MAKE for a stone to remove.
const HELP := ["UIIT_STT_SOCKET_HELP_SOCKET_DEFAULT", "UIIT_STT_SOCKET_HELP_SOCKET_ADD",
	"UIIT_STT_SOCKET_HELP_SOCKET_MAKE", "UIIT_STT_SOCKET_HELP_SOCKET_REMOVE"]
const NOTE_BLANK := " "
const CAPTION_REMOVE := "UIIT_CTL_SOCKET_BUTTON_REMOVE"
const CAPTION_CANCEL := "UIIT_CTL_ALCHEMYBOX_BUTTON_DISMANTLING_CANCEL"
const ASK_IN := "UIIT_STT_SOCKET_IN"
const ASK_OUT := "UIIT_STT_SOCKET_OUT"
const MSG_DEGREE := "UIIT_MSG_SOCKET_LEVEL_MISMATCH"
const MSG_IN := "UIIT_MSG_SOCKET_ALCHEMY_SUCCESS"
const MSG_OUT := "UIIT_MSG_SOCKET_DELETE_SUCCESS"
const MIN_DEGREE := 11
const GAUGE_TOOL_MS := 400.0
const GAUGE_STONE_MS := 2000.0
const REPLY_TIMEOUT_MS := 10000.0

## alcm_socket_fx01 (a stone going in) and _fx02 (one coming out): 24 cells
## of 128 (0x593760), drawn over the hole, 50 ms each (INFERRED, the other
## pane's step).
const EFFECT_IN := "interface\\alchemy\\alcm_socket_fx01.ddj"
const EFFECT_OUT := "interface\\alchemy\\alcm_socket_fx02.ddj"
const EFFECT_CELL := 128
const EFFECT_FRAMES := 24
const EFFECT_MS := 50.0

const SND_MAKE := "UI:snd_socket_punch:-:-:-:-"
const SND_IN := "UI:snd_socket_setin:-:-:-:-"
const SND_OUT := "UI:snd_socket_remove:-:-:-:-"

var mode := MODE_NONE
var busy := false
## The item in the pane (HudPanels.alchemy_item's dictionary), or null.
var item = null

## Bound by HudPanels: item id -> name, item id -> icon, and
## [TypeID3, TypeID4] -> whether the bag holds such a 3/3 item.
var name_of: Callable
var icon_of: Callable
var bag_has: Callable
## (a hole's slot, its ItemInstance.sockets entry or {}): its help.
var tip: Callable

var _window: AlchemyWindow
var _builder: UiBuilder
var _hole := -1
var _gauge_ms := 0.0
var _gauge_for := 0.0
var _sent := false
var _await_ms := 0.0
var _box: PartyMatchConfirm
var _removing := 0
var _effect: TextureRect
var _atlas := AtlasTexture.new()
var _sheet := ""
var _frame := 0
var _effect_ms := 0.0

func _init(window: AlchemyWindow, builder: UiBuilder) -> void:
	_window = window
	_builder = builder

func _node(id: int) -> Control:
	return _window.control([ID_PANE, id]) if _window != null else null

func _text(key: String) -> String:
	return _builder.resolve_text(key) if _builder != null else key

func wire() -> void:
	var pane := _window.control([ID_PANE])
	if pane == null:
		return
	for id in [ID_ITEM] + ID_HOLES:
		var c := _node(id)
		if c == null:
			continue
		c.mouse_filter = Control.MOUSE_FILTER_STOP
		var icon := TextureRect.new()
		icon.name = "ItemIcon"
		icon.set_anchors_preset(Control.PRESET_FULL_RECT)
		icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon.mouse_filter = Control.MOUSE_FILTER_IGNORE
		c.add_child(icon)
		var hole: int = ID_HOLES.find(id)
		c.gui_input.connect(func(e: InputEvent) -> void: _on_slot(hole, e))
	for pair in [[ID_MAKE, press_make], [ID_REMOVE, press_remove]]:
		var b := _node(pair[0]) as BaseButton
		if b != null:
			b.pressed.connect(pair[1])
	_effect = TextureRect.new()
	_effect.name = "SocketEffect"
	_effect.size = Vector2(EFFECT_CELL, EFFECT_CELL)
	_effect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	_effect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_effect.visible = false
	var m := CanvasItemMaterial.new()
	m.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
	_effect.material = m
	pane.add_child(_effect)
	reset()

## 0x593630 and the default help: nothing loaded, no mode.
func reset() -> void:
	end_mode()
	_close_box()
	busy = false
	_sent = false
	item = null
	_hole = -1
	_gauge(0.0)
	_stop_effect()
	_caption(CAPTION_REMOVE)
	_help(MODE_NONE)
	refresh()

func is_busy() -> bool:
	return busy or asking()

func asking() -> bool:
	return is_instance_valid(_box) and not _box.is_queued_for_deletion()

## The pane's holes: ItemInstance.sockets, one entry per made hole.
func holes() -> Dictionary:
	var inst = (item as Dictionary).get("_inst") if item != null else null
	return (inst as ItemInstance).sockets if inst is ItemInstance else {}

func _stone(hole: int) -> int:
	var h: Dictionary = holes().get(hole, {})
	return int(h.get("stone", 0))

func refresh() -> void:
	var at := holes()
	for i in 3:
		var made := at.has(i)
		var closed := _node(ID_CLOSED[i])
		if closed != null:
			closed.visible = not made
		_icon(ID_HOLES[i], _stone(i))
		var c := _node(ID_HOLES[i])
		if c != null and tip.is_valid():
			tip.call(c, at[i] if made and _stone(i) > 0 else {})
	_icon(ID_ITEM, int(item["item_id"]) if item != null else 0)
	var note := NOTE_BLANK
	if item != null:
		note = _name(int(item["item_id"]))
		if int(item.get("plus", 0)) > 0:
			note = "%s + %d" % [note, int(item["plus"])]
	_label(ID_NOTE, note)
	_buttons()

func _icon(id: int, item_id: int) -> void:
	var c := _node(id)
	var icon := c.get_node_or_null("ItemIcon") as TextureRect if c != null else null
	if icon != null:
		icon.texture = icon_of.call(item_id) if item_id > 0 and icon_of.is_valid() else null

func _name(item_id: int) -> String:
	return String(name_of.call(item_id)) if name_of.is_valid() else str(item_id)

## 0x5922e0.
func _buttons() -> void:
	var make := false
	var remove := false
	if item != null and not busy:
		for i in 3:
			make = make or not holes().has(i)
			remove = remove or _stone(i) > 0
		make = make and _bag_has(10)
		remove = remove and _bag_has(9)
	_enable(ID_MAKE, make)
	_enable(ID_REMOVE, remove or (busy and mode == MODE_INSERT))

func _bag_has(type_id4: int) -> bool:
	return bag_has.is_valid() and bool(bag_has.call(11, type_id4))

func _enable(id: int, on: bool) -> void:
	var b := _node(id) as BaseButton
	if b != null:
		b.disabled = not on

func _label(id: int, text: String) -> void:
	_window.set_control_text([ID_PANE, id], text)

func _caption(key: String) -> void:
	_label(ID_REMOVE, _text(key))

func _help(which: int) -> void:
	_label(ID_HELP, _text(HELP[which]))

func _gauge(ratio: float) -> void:
	var g := _node(ID_GAUGE) as Range
	if g != null:
		g.value = clampf(ratio, 0.0, 1.0) * g.max_value

# --- what goes in ---------------------------------------------------------------

static func is_stone(it: Dictionary) -> bool:
	return Array(it.get("tids", [])) == [3, 3, 11, 8]

## A weapon or a chest piece (0x56fa30 / 0x56fa80).
static func takes_holes(it: Dictionary) -> bool:
	var t := Array(it.get("tids", []))
	if t.size() < 4 or t[0] != 3 or t[1] != 1:
		return false
	return stone_suits(1, t) or stone_suits(2, t)

## The stone's Param2: 1 goes into a weapon, 2 into a chest piece.
static func stone_suits(param2: int, tids: Array) -> bool:
	if param2 == 1:
		return tids[2] == 6 and tids[3] >= 2 and tids[3] <= 15
	return param2 == 2 and tids[2] in [1, 2, 3, 9, 10, 11] and tids[3] == 3

static func degree(it: Dictionary) -> int:
	return (int(it.get("item_class", 0)) - 1) / 3 + 1

## vslot 28 (0x59f3e0): a bag item put down at global `at`, or offered with
## Alt+click (`at` INF: a stone then has no hole to go to). True when taken.
func offer(it: Dictionary, at: Vector2 = Vector2.INF) -> bool:
	if is_busy() or mode != MODE_NONE:
		return false
	if is_stone(it):
		var hole := hole_at(at)
		return hole >= 0 and item != null and _offer_stone(it, hole)
	if not takes_holes(it):
		_refuse(0x6c0a)
		return false
	if degree(it) < MIN_DEGREE:
		message.emit(_text(MSG_DEGREE))
		return false
	reset()
	item = it.duplicate()
	refresh()
	return true

func hole_at(at: Vector2) -> int:
	if at == Vector2.INF:
		return -1
	for i in 3:
		var c := _node(ID_HOLES[i])
		if c != null and c.get_global_rect().has_point(at):
			return i
	return -1

func _offer_stone(it: Dictionary, hole: int) -> bool:
	if not stone_suits(int(it.get("param2", 0)), Array(item["tids"])):
		_refuse(0x6c0e)
		return false
	for i in 3:
		if _stone(i) == int(it["item_id"]):
			_refuse(0x6c0c)
			return false
	if not holes().has(hole):
		_refuse(0x6c0d)
		return false
	if _stone(hole) > 0:
		_refuse(0x6c0f)
		return false
	var stone_slot := int(it["bag"])
	_ask(ASK_IN, _name(int(it["item_id"])), func() -> void:
		mode = MODE_INSERT
		_begin(hole, GAUGE_STONE_MS)
		_caption(CAPTION_CANCEL)
		_send(AlchemyNet.SOCKET_INSERT, stone_slot)
		_start_effect(EFFECT_IN))
	return true

func _refuse(code: int) -> void:
	var line := ErrorText.alchemy_line(code, _builder.text_table() if _builder != null else null)
	if line != "":
		message.emit(line)

# --- the two modes ----------------------------------------------------------------

func press_make() -> void:
	_begin_mode(MODE_MAKE, CursorSet.ID_SOCKET_MAKE)

func press_remove() -> void:
	if busy:
		if mode == MODE_INSERT:
			_enable(ID_REMOVE, false)
			cancel_requested.emit()
		return
	_begin_mode(MODE_REMOVE, CursorSet.ID_SOCKET_REMOVE)

func _begin_mode(which: int, cursor: int) -> void:
	if is_busy() or mode != MODE_NONE or item == null or GameCursor.forced_id >= 0:
		return
	mode = which
	GameCursor.force(cursor, _window.get_window() if _window.is_inside_tree() else null)
	_help(which)

## Leaves mode 1 or 2 with nothing done (0x592b70).
func end_mode() -> void:
	if mode != MODE_MAKE and mode != MODE_REMOVE or busy:
		return
	mode = MODE_NONE
	_clear_cursor()
	_help(MODE_NONE)

func _clear_cursor() -> void:
	if GameCursor.forced_id in [CursorSet.ID_SOCKET_MAKE, CursorSet.ID_SOCKET_REMOVE]:
		GameCursor.force(-1, _window.get_window() if _window.is_inside_tree() else null)

func _on_slot(hole: int, e: InputEvent) -> void:
	var mb := e as InputEventMouseButton
	if mb == null or mb.button_index != MOUSE_BUTTON_LEFT or mb.pressed:
		return
	if hole >= 0:
		click_hole(hole)
	elif mb.alt_pressed and not is_busy() and mode == MODE_NONE:
		reset()

## 0x5933d0.
func click_hole(hole: int) -> void:
	if busy or asking():
		return
	if mode == MODE_MAKE:
		if holes().has(hole):
			_refuse(0x6c0b)
			end_mode()
			return
		_clear_cursor()
		_begin(hole, GAUGE_TOOL_MS)
	elif mode == MODE_REMOVE:
		if _stone(hole) <= 0:
			_refuse(0x6c11)
			end_mode()
			return
		_ask(ASK_OUT, _name(_stone(hole)), func() -> void:
			_clear_cursor()
			_removing = int((holes().get(hole, {}) as Dictionary).get("option", 0))
			_begin(hole, GAUGE_TOOL_MS)
			_start_effect(EFFECT_OUT))

func _begin(hole: int, gauge_ms: float) -> void:
	busy = true
	_hole = hole
	_gauge_for = gauge_ms
	_gauge_ms = 0.0
	_await_ms = 0.0
	_sent = false
	_gauge(0.0)
	_buttons()

func _send(action: int, stone_slot: int = -1) -> void:
	_sent = true
	requested.emit(action, int(item["bag"]), stone_slot, _hole)

func _ask(key: String, what: String, yes: Callable) -> void:
	var box := PartyMatchConfirm.new()
	if not box.build_formatted(_builder, fill(_text(key), [what])):
		box.queue_free()
		end_mode()
		return
	_box = box
	_window.add_child(box)
	box.set_as_top_level(true)
	if _window.is_inside_tree():
		box.centre_on(_window.get_viewport_rect().size)
	box.confirmed.connect(func() -> void:
		if box == _box and item != null:
			_box = null
			yes.call(), CONNECT_ONE_SHOT)
	box.declined.connect(func() -> void:
		if box == _box:
			_box = null
			end_mode(), CONNECT_ONE_SHOT)

func _close_box() -> void:
	if asking():
		_box.close()
	_box = null

## The question up, for tests and QA.
func box() -> PartyMatchConfirm:
	return _box if asking() else null

## A client format string's %s and %d, in order.
static func fill(format: String, args: Array) -> String:
	var out := format
	for a in args:
		var s := out.find("%s")
		var d := out.find("%d")
		var at := s if d < 0 or (s >= 0 and s < d) else d
		if at < 0:
			break
		out = out.substr(0, at) + str(a) + out.substr(at + 2)
	return out

# --- time and the reply -------------------------------------------------------------

func tick(ms: float) -> void:
	if busy:
		_gauge_ms += ms
		_gauge(_gauge_ms / _gauge_for)
		if not _sent and _gauge_ms >= _gauge_for:
			_send(AlchemyNet.SOCKET_MAKE if mode == MODE_MAKE else AlchemyNet.SOCKET_REMOVE)
		if _sent:
			_await_ms += ms
			if _await_ms >= REPLY_TIMEOUT_MS:
				print("SocketPane: no reply in %d ms -- ended (OURS)" % int(REPLY_TIMEOUT_MS))
				_ended()
	if _sheet == "":
		return
	_effect_ms += ms
	while _effect_ms >= EFFECT_MS and _sheet != "":
		_effect_ms -= EFFECT_MS
		_frame += 1
		if _frame >= EFFECT_FRAMES:
			# It loops while the operation runs (0x591a50, timer 2).
			_frame = 0
			if not busy:
				_stop_effect()
				return
		_draw()

func _start_effect(sheet: String) -> void:
	var c := _node(ID_HOLES[_hole])
	if _effect == null or c == null:
		return
	_sheet = sheet
	_frame = 0
	_effect_ms = 0.0
	_effect.position = c.position + (c.size - _effect.size) / 2.0
	_effect.visible = true
	_draw()

func _draw() -> void:
	var tex := _builder.load_texture(_sheet) if _builder != null else null
	if tex == null:
		_effect.texture = null
		return
	_atlas.atlas = tex
	var row := maxi(1, int(tex.get_width()) / EFFECT_CELL)
	_atlas.region = Rect2(_frame % row * EFFECT_CELL, _frame / row * EFFECT_CELL, EFFECT_CELL, EFFECT_CELL)
	_effect.texture = _atlas

func _stop_effect() -> void:
	_sheet = ""
	if _effect != null:
		_effect.visible = false

## Nothing came of it: the item stays (0x593cb0 with 0xff).
func _ended() -> void:
	busy = false
	_sent = false
	mode = MODE_NONE
	_clear_cursor()
	_gauge(0.0)
	_stop_effect()
	_caption(CAPTION_REMOVE)
	_help(MODE_NONE)
	refresh()

## The reply (0x872fa0 -> 0x593cb0).
func apply_result(r: AlchemyNet.SocketResult) -> void:
	if not busy:
		return
	if not r.ok or r.cancelled or item == null or r.record == null:
		_ended()
		if not r.ok:
			_refuse(r.code)
		return
	var hole := _hole
	var was := _stone(hole)
	(item as Dictionary)["_inst"] = r.record
	match r.action:
		AlchemyNet.SOCKET_MAKE:
			UiSounds.play(SND_MAKE, "socket: a hole made (0x593cb0)")
		AlchemyNet.SOCKET_INSERT:
			UiSounds.play(SND_IN, "socket: a stone set in (0x593cb0)")
			var h: Dictionary = holes().get(hole, {})
			message.emit(fill(_text(MSG_IN), [_name(int(h.get("stone", 0))), int(h.get("level", 0))]))
		AlchemyNet.SOCKET_REMOVE:
			UiSounds.play(SND_OUT, "socket: a stone removed (0x593cb0)")
			message.emit(fill(_text(MSG_OUT), [_name(was)]))
			stone_removed.emit(_removing)
	_ended()
	if r.action == AlchemyNet.SOCKET_INSERT:
		_help(MODE_INSERT)

## The bag changed: the item follows its slot, or leaves the pane.
func bag_changed(lookup: Callable) -> void:
	if item == null:
		return
	var now: Dictionary = lookup.call(int(item["bag"]))
	if now.is_empty() or int(now["item_id"]) != int(item["item_id"]):
		if not busy:
			reset()
		return
	item = now
	refresh()
