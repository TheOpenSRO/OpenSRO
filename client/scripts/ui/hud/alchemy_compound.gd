extends RefCounted
class_name AlchemyCompound

## The alchemy window's other three tabs at work (round 1154): materials split
## into elements, equipment broken into elements and stones, a stone made from
## a tablet and elements. AlchemyWindow builds the panes and passes this the
## items, the clicks and the time while one of the three shows; HudPanels sends
## what it asks. docs/protocol/alchemy.md "The other three tabs" has the
## exchange. READ (CAlchemyMgrDecompAccessory, ...DecompEquipment,
## ...Manufacturing: vtables c:0xd8b904, 0xd8bbc4, 0xd8bdc4), unless noted:
##
## - Splitting takes up to eight material stacks and the first Rondo, which
##   goes into its own slot by itself while the bag has one (0x579f70). The
##   action lights when the bag's Rondo covers every stack, (price / 1000 + 1)
##   for each piece. With more than one stack it turns into Cancel.
## - Breaking takes one piece of equipment and price / 20000 + 1 of the second
##   Rondo, and asks first (window 0xac).
## - Making a stone takes a tablet, which opens four slots, and the elements
##   the tablet names; the action lights when every amount is covered.
## - A reply plays the success or the failure effect on its slot; when it ends
##   the slot is empty (0x59c680).
##
## OURS: an Alt+click takes a loaded item out; the Rondo is counted in the bag
## and its slot, 70, which lies under the help's first letters, stays blank; a
## reply is waited for 10 s.

const ErrorText = preload("res://scripts/net/error_text.gd")

signal requested(op: int, bag_slots: Array)
signal cancel_requested
signal message(text: String)

const SPLIT := 0
const BREAK := 1
const MAKE := 2

const ID_ALCHEMY := 5
const ID_ACTION := 22
const ID_HELP := 18
const ID_GAUGE := 21
const ID_CONFIRM := 172
const PANES := [28, 28, 12]
## The slots in filling order (0x59cda0, 0x59cc80).
const SLOTS := [[66, 67, 68, 65, 62, 63, 64, 69], [66, 67, 68, 65, 62, 63, 64, 69], [17, 26, 27, 28, 29]]
const RONDO := ["ITEM_ETC_ARCHEMY_RONDO_01", "ITEM_ETC_ARCHEMY_RONDO_02", ""]

const OPS := [AlchemyNet.OP_SPLIT, AlchemyNet.OP_BREAK, AlchemyNet.OP_MAKE_STONE]

## 0x570430's lines for a refused item.
const MSG_RONDO_FIRST := ["UIIT_MSG_ENCHANT_LOAD_RONDO1_FIRST_2", "UIIT_MSG_ENCHANT_LOAD_RONDO2_FIRST_2"]
const MSG_NOT_MATERIAL := "UIIT_MSG_ENCHANT_NOT_LOAD_MATERIAL"
const MSG_NOT_EQUIP := "UIIT_MSG_ENCHANT_NOT_LOAD_EQUIP"
const MSG_TABLET_FIRST := "UIIT_MSG_ENCHANT_LOAD_TABLET_FIRST"
const MSG_ELEMENT_FIRST := "UIIT_MSG_ENCHANT_LOAD_ELEMENT_FIRST"
const MSG_CANCELLED := "UIIT_MSG_ALCHEMY_CANCELED_COMPOUND"
## A refusal with no line of its own.
const SILENT := "-"

const TIP_SPLIT := "UIIT_STT_ALCHEMYBOX_TIP_DISJOINTING_BYPRODUCT_SLOT"
const TIP_BREAK := "UIIT_STT_ALCHEMYBOX_TIP_DISMANTLING_EQUIPMENT_SLOT"
const TIP_TABLET := "UIIT_STT_ALCHEMYBOX_TIP_MANUFACTURING_MAIN_SLOT"
const TIP_ELEMENT := "UIIT_STT_ALCHEMYBOX_TIP_MANUFACTURING_ELEMENT_SLOT"

## Each tab's help: the Rondo (or tablet) missing, nothing loaded yet, and
## loaded (0x576cc0, 0x577370, 0x577b90).
const HELP_MISSING := ["UIIT_STT_ALCHEMYBOX_HELP_DISJOINTING_3", "UIIT_STT_ALCHEMYBOX_HELP_DISMANTLING_3",
	"UIIT_STT_ALCHEMYBOX_HELP_MANUFACTURING_1"]
const HELP_EMPTY := ["UIIT_STT_ALCHEMYBOX_HELP_DISJOINTING_2", "UIIT_STT_ALCHEMYBOX_HELP_DISMANTLING_2", ""]
const HELP_LOADED := ["UIIT_STT_ALCHEMYBOX_HELP_DISJOINTING_1", "UIIT_STT_ALCHEMYBOX_HELP_DISMANTLING_1",
	"UIIT_STT_ALCHEMYBOX_HELP_MANUFACTURING_2"]

const HELP_STRENGTHENING := "UIIT_STT_ALCHEMYBOX_HELP_STRENGTHENING4"

const ASK_TITLE := "UIIT_PAG_ALCHEMYBOX_TITLE_DISMANTLING"
const ASK_TEXT := "UIIT_STT_ALCHEMYBOX_NOTICE_DISMANTLING"
const ASK_OK := "UIIT_CTL_ALCHEMYBOX_BUTTON_DISMANTLING_OK"
const ASK_CANCEL := "UIIT_CTL_ALCHEMYBOX_BUTTON_DISMANTLING_CANCEL"
const CAPTION_CANCEL := "UIO_COMMON_CTL_CANCEL"

## The gauge fills in half a second (0xe1b7e0); the effect is the
## strengthening tab's.
const GAUGE_MS := 500.0
const REPLY_TIMEOUT_MS := 10000.0

## (code name) -> how many the bag holds of an item (HudPanels binds it).
var stock_of: Callable
## (code name) -> an item's name.
var name_of: Callable

var _window: AlchemyWindow
var _builder: UiBuilder
var _mode := -1
## The loaded items, HudPanels.alchemy_item's dictionaries or null.
var _items: Array = []
## Bag slots asked for and not answered yet.
var _pending: Array = []
var _await_ms := 0.0
var _gauge_ms := -1.0
var _cancellable := false
var _effect: TextureRect
var _atlas := AtlasTexture.new()
var _sheet := ""
var _frame := 0
var _effect_ms := 0.0
var _effect_slot := -1
var _showing := false

func _init(window: AlchemyWindow, builder: UiBuilder) -> void:
	_window = window
	_builder = builder

# --- the rules ---------------------------------------------------------------

static func is_material(it: Dictionary) -> bool: return AlchemyReinforce._is(it, 3, 3, 11, 4)
static func is_tablet(it: Dictionary) -> bool: return AlchemyReinforce._is(it, 3, 3, 11, 3)
static func is_element(it: Dictionary) -> bool: return AlchemyReinforce._is(it, 3, 3, 11, 5)

static func breakable(it: Dictionary) -> bool:
	return AlchemyReinforce.is_equipment(it) and not AlchemyReinforce._is(it, 3, 1, 13) \
		and not AlchemyReinforce._is(it, 3, 1, 14)

## A tablet's elements: code name -> amount.
static func parts_of(it: Dictionary) -> Dictionary:
	var out := {}
	for k in 4:
		var code := String(it.get("desc%d" % (k + 1), "")).strip_edges()
		var n := int(it.get("param%d" % (k + 1), 0))
		if code != "" and code.to_lower() != "xxx" and n > 0:
			out[code] = n
	return out

## The Rondo the loaded items cost.
static func rondo_needed(mode: int, items: Array) -> int:
	var n := 0
	for it in items:
		if it == null:
			continue
		var price := int(it.get("price", 0))
		if mode == SPLIT:
			n += (price / 1000 + 1) * int(it.get("quantity", 1))
		elif mode == BREAK:
			n += price / 20000 + 1
	return n

## Why `it` may not go in, a text key (SILENT for none to show), or "".
static func refusal(mode: int, it: Dictionary, items: Array, rondo: int) -> String:
	if mode != MAKE and rondo <= 0:
		return MSG_RONDO_FIRST[mode]
	for other in items:
		if other != null and int(other["bag"]) == int(it["bag"]):
			return SILENT
	match mode:
		SPLIT:
			return "" if is_material(it) else MSG_NOT_MATERIAL
		BREAK:
			return "" if breakable(it) else MSG_NOT_EQUIP
	if is_tablet(it):
		return ""
	if items[0] == null:
		return MSG_TABLET_FIRST
	if not is_element(it) or not parts_of(items[0]).has(String(it.get("code", ""))):
		return MSG_ELEMENT_FIRST
	return ""

## Whether the action lights.
static func ready(mode: int, items: Array, rondo: int) -> bool:
	if mode == MAKE:
		if items[0] == null:
			return false
		var parts := parts_of(items[0])
		for i in range(1, items.size()):
			var it: Variant = items[i]
			if it != null and int(it.get("quantity", 1)) >= int(parts.get(String(it["code"]), 1 << 30)):
				parts.erase(String(it["code"]))
		return parts.is_empty()
	for it in items:
		if it != null:
			return rondo >= rondo_needed(mode, items)
	return false

# --- the pane ----------------------------------------------------------------

func _node(id: int) -> Control:
	return _window.control([ID_ALCHEMY, PANES[_mode], id])

func _action() -> BaseButton:
	return _window.control([ID_ALCHEMY, ID_ACTION]) as BaseButton

func _text(key: String) -> String:
	return _builder.resolve_text(key) if _builder != null and key != "" else key

func _stock() -> int:
	if _mode < 0 or _mode == MAKE or not stock_of.is_valid():
		return 0
	return int(stock_of.call(RONDO[_mode]))

func wire() -> void:
	for mode in [SPLIT, MAKE]:
		for i in SLOTS[mode].size():
			var c := _window.control([ID_ALCHEMY, PANES[mode], SLOTS[mode][i]])
			if c == null:
				continue
			c.mouse_filter = Control.MOUSE_FILTER_STOP
			var k: int = i
			c.gui_input.connect(func(e: InputEvent) -> void:
				var mb := e as InputEventMouseButton
				if mb != null and mb.button_index == MOUSE_BUTTON_LEFT and not mb.pressed and mb.alt_pressed:
					take_out(k))
	_effect = TextureRect.new()
	_effect.name = "CompoundEffect"
	_effect.size = Vector2(AlchemyWindow.EFFECT_SIZE, AlchemyWindow.EFFECT_SIZE)
	_effect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	_effect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_effect.visible = false
	var pane := _window.control([ID_ALCHEMY])
	if pane != null:
		pane.add_child(_effect)
	var ask := _ask()
	if ask != null:
		var ok := _window.control([ID_ALCHEMY, ID_CONFIRM, 3]) as BaseButton
		var no := _window.control([ID_ALCHEMY, ID_CONFIRM, 4]) as BaseButton
		if ok != null:
			ok.pressed.connect(func() -> void:
				if asking():
					ask.visible = false
					_start())
		if no != null:
			no.pressed.connect(func() -> void: ask.visible = false)

func _ask() -> Control:
	return _window.control([ID_ALCHEMY, ID_CONFIRM])

func asking() -> bool:
	var ask := _ask()
	return ask != null and ask.visible

func busy() -> bool:
	return not _pending.is_empty() or _showing

func loaded(i: int) -> Variant:
	return _items[i] if i < _items.size() else null

## A tab is shown (vslot 0xa8): its slots emptied. Any mode but the three ends
## this one's work.
func activate(mode: int) -> void:
	_stop()
	_items.fill(null)
	refresh()
	_mode = mode if mode >= SPLIT and mode <= MAKE else -1
	_items = []
	if _mode < 0:
		return
	_items.resize(1 if _mode == BREAK else SLOTS[_mode].size())
	refresh()

func _open(i: int) -> bool:
	return i < _items.size() and (_mode != MAKE or i == 0 or _items[0] != null)

func refresh() -> void:
	if _mode < 0:
		return
	var nothing: Texture2D = _builder.load_texture(AlchemyWindow.NOTHING_ART) if _builder != null else null
	for i in SLOTS[_mode].size():
		var c := _node(SLOTS[_mode][i])
		if c == null:
			continue
		var it: Variant = loaded(i)
		var open := _open(i)
		_draw_slot(c, it, it["_icon"] if it != null else (null if open else nothing),
			int(it.get("quantity", 1)) if it != null else 0)
		var tip := ""
		if open:
			tip = [TIP_SPLIT, TIP_BREAK, TIP_TABLET if i == 0 else TIP_ELEMENT][_mode]
		c.tooltip_text = _text(tip)
	var owned := _stock()
	var action := _action()
	if action != null and not busy():
		action.disabled = not ready(_mode, _items, owned)
	_refresh_help(owned)

static func _child(c: Control, node_name: String, made: Callable) -> Control:
	var n := c.get_node_or_null(node_name) as Control
	if n == null:
		n = made.call()
		n.name = node_name
		n.set_anchors_preset(Control.PRESET_FULL_RECT)
		n.mouse_filter = Control.MOUSE_FILTER_IGNORE
		c.add_child(n)
	return n

func _draw_slot(c: Control, it: Variant, art: Variant, count: int) -> void:
	var icon := _child(c, "ItemIcon", func() -> Control:
		var t := TextureRect.new()
		t.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		return t) as TextureRect
	icon.texture = art
	var number := _child(c, "Count", func() -> Control:
		var l := Label.new()
		l.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		l.vertical_alignment = VERTICAL_ALIGNMENT_BOTTOM
		l.add_theme_font_size_override("font_size", 11)
		l.add_theme_constant_override("outline_size", 2)
		l.add_theme_color_override("font_outline_color", Color.BLACK)
		return l) as Label
	number.text = str(count) if count > 1 else ""
	if _builder == null:
		return
	var id := int(it["item_id"]) if it != null else -1
	ItemSealEdge.show_on(icon, _builder, it != null and bool(it.get("seal", false)), id)
	ItemStateEdge.show_on(icon, _builder, it.get("_row") if it != null else null, it.get("_inst") if it != null else null, id)

func help_text(owned: int) -> String:
	var any := false
	for it in _items:
		any = any or it != null
	if _mode == MAKE:
		if _items[0] == null:
			return _text(HELP_MISSING[MAKE])
		var args := []
		var parts := parts_of(_items[0])
		for code in parts:
			args.append(name_of.call(code) if name_of.is_valid() else code)
			args.append(parts[code])
		return fill(_text(HELP_LOADED[MAKE]), args)
	if owned <= 0:
		return _text(HELP_MISSING[_mode])
	if not any:
		return _text(HELP_EMPTY[_mode])
	return fill(_text(HELP_LOADED[_mode]), [owned, rondo_needed(_mode, _items)])

func _refresh_help(owned: int) -> void:
	PmlText.put_on(_node(ID_HELP), _builder, help_text(owned))

## The strengthening tab shares the make tab's help control: its own help while
## it holds nothing (0x5786e0). What it shows for a loaded item was not read.
func strengthening_help(empty: bool) -> void:
	PmlText.put_on(_window.control([ID_ALCHEMY, PANES[MAKE], ID_HELP]), _builder, _text(HELP_STRENGTHENING) if empty else "")

## A text with its %s and %d places filled in order.
static func fill(format: String, args: Array) -> String:
	var out := ""
	var at := 0
	for a in args:
		var s := format.find("%s", at)
		var d := format.find("%d", at)
		var hit := s if d < 0 or (s >= 0 and s < d) else d
		if hit < 0:
			break
		out += format.substr(at, hit - at) + str(a)
		at = hit + 2
	return out + format.substr(at)

# --- loading -----------------------------------------------------------------

func offer(it: Dictionary, icon: Texture2D) -> bool:
	if _mode < 0 or busy() or asking():
		return false
	var why := refusal(_mode, it, _items, _stock())
	if why != "":
		if why != SILENT:
			message.emit(_text(why))
		return false
	var at := -1
	if _mode == BREAK:
		at = 0
	elif _mode == MAKE and is_tablet(it):
		_items.fill(null)
		at = 0
	else:
		if _mode == MAKE:
			# An element of a kind already in takes its place.
			for i in range(1, _items.size()):
				if _items[i] != null and _items[i]["code"] == it["code"]:
					at = i
		if at < 0:
			at = _items.find(null)
	if at < 0:
		return false
	var copy := it.duplicate()
	copy["_icon"] = icon
	_items[at] = copy
	refresh()
	return true

func take_out(i: int) -> void:
	if _mode < 0 or busy() or asking() or loaded(i) == null:
		return
	if _mode == MAKE and i == 0:
		_items.fill(null)
	else:
		_items[i] = null
	refresh()

## The bag changed: the loaded copies follow it, except the ones being worked
## on, which leave with their effect.
func bag_changed(lookup: Callable) -> void:
	if _mode < 0:
		return
	for i in _items.size():
		var it: Variant = _items[i]
		if it == null or (_showing and i == _effect_slot):
			continue
		var now: Dictionary = lookup.call(int(it["bag"]))
		if now.is_empty() or int(now["item_id"]) != int(it["item_id"]):
			_items[i] = null
			if _mode == MAKE and i == 0:
				_items.fill(null)
				break
			if _mode == BREAK and asking():
				_ask().visible = false
			continue
		now["_icon"] = it["_icon"]
		_items[i] = now
	refresh()

# --- the action ----------------------------------------------------------------

func press_action() -> void:
	if _mode < 0 or asking():
		return
	if _cancellable:
		_cancellable = false
		_action().disabled = true
		cancel_requested.emit()
		return
	if busy() or not ready(_mode, _items, _stock()):
		return
	if _mode == BREAK and _ask() != null:
		_show_ask()
		return
	_start()

func _show_ask() -> void:
	var ask := _ask()
	var title := _child(ask, "Title", func() -> Control: return Label.new()) as Label
	title.set_anchors_preset(Control.PRESET_TOP_WIDE)
	title.offset_top = 10
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.text = _text(ASK_TITLE)
	_window.set_control_text([ID_ALCHEMY, ID_CONFIRM, 8], _text(ASK_TEXT))
	_window.set_control_text([ID_ALCHEMY, ID_CONFIRM, 3], _text(ASK_OK))
	_window.set_control_text([ID_ALCHEMY, ID_CONFIRM, 4], _text(ASK_CANCEL))
	var slot := _window.control([ID_ALCHEMY, ID_CONFIRM, 9])
	if slot != null:
		_draw_slot(slot, _items[0], _items[0]["_icon"], 1)
	# OURS: over every window, in the middle of the screen.
	ask.set_as_top_level(true)
	ask.position = ((_window.get_viewport_rect().size - ask.size) / 2.0).floor()
	ask.visible = true
	ask.move_to_front()

func _start() -> void:
	_pending = []
	for it in _items:
		if it != null:
			_pending.append(int(it["bag"]))
	if _pending.is_empty():
		return
	requested.emit(OPS[_mode], _pending.duplicate())
	_cancellable = _mode == SPLIT and _pending.size() > 1
	var action := _action()
	if action != null:
		action.disabled = not _cancellable
	if _cancellable:
		_window.set_control_text([ID_ALCHEMY, ID_ACTION], _text(CAPTION_CANCEL))
	_work_on_next()

## The slot whose reply comes next: the prepare effect and the gauge.
func _work_on_next() -> void:
	_await_ms = 0.0
	_gauge_ms = 0.0
	_set_gauge(0.0)
	_show_effect(AlchemyWindow.EFFECT_PREPARE, _slot_of(_pending[0]), true)
	UiSounds.play(AlchemyWindow.SND_USE, "alchemy: the operation starts")

func _slot_of(bag: int) -> int:
	for i in _items.size():
		if _items[i] != null and int(_items[i]["bag"]) == bag:
			return i
	return 0

func apply_result(r: AlchemyNet.Result) -> void:
	if _mode < 0 or _pending.is_empty():
		return
	if r.ok and r.cancelled:
		_stop()
		refresh()
		message.emit(_text(MSG_CANCELLED))
		return
	_showing = true
	if r.ok:
		var at := _slot_of(r.bag_slot)
		_pending.erase(r.bag_slot)
		if _mode != SPLIT:
			_pending.clear()
		_show_effect(AlchemyWindow.EFFECT_SUCCESS, at, true)
		UiSounds.play(AlchemyWindow.SND_SUCCESS, "alchemy: success")
		return
	_pending.clear()
	_cancellable = false
	_show_effect(AlchemyWindow.EFFECT_FAIL, _effect_slot, false)
	UiSounds.play(AlchemyWindow.SND_FAIL, "alchemy: failure")
	var line := ErrorText.alchemy_line(0x5806 if r.code >= 2 and r.code <= 5 else r.code, _builder.text_table() if _builder != null else null)
	if line != "":
		message.emit(line)

## The outcome's effect has ended: its slot is empty, and the next stack's turn
## comes or the tab is as it was opened.
func _outcome_shown() -> void:
	_showing = false
	if _pending.is_empty():
		_stop()
		_items.fill(null)
	else:
		_items[_effect_slot] = null
		_work_on_next()
	refresh()

func _stop() -> void:
	_pending = []
	_showing = false
	_cancellable = false
	_sheet = ""
	_gauge_ms = -1.0
	if _effect != null:
		_effect.visible = false
	if asking():
		_ask().visible = false
	if _mode < 0:
		return
	_set_gauge(0.0)
	_window.set_control_text([ID_ALCHEMY, ID_ACTION], _text(AlchemyWindow.MODE_ACTION_TEXT[_mode]))

func _set_gauge(ratio: float) -> void:
	var gauge := _node(ID_GAUGE) as Range
	if gauge != null:
		gauge.value = clampf(ratio, 0.0, 1.0) * gauge.max_value

func _show_effect(sheet: String, slot: int, additive: bool) -> void:
	_sheet = sheet
	_effect_slot = slot
	_frame = 0
	_effect_ms = 0.0
	if _effect == null:
		return
	var m := CanvasItemMaterial.new()
	m.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD if additive else CanvasItemMaterial.BLEND_MODE_MIX
	_effect.material = m
	var c := _node(SLOTS[_mode][slot])
	var pane := _node_pane()
	if c != null and pane != null:
		_effect.position = pane.position + c.position - Vector2(AlchemyWindow.EFFECT_OFFSET, AlchemyWindow.EFFECT_OFFSET)
	_effect.move_to_front()
	_effect.visible = true
	_draw_frame()

func _node_pane() -> Control:
	return _window.control([ID_ALCHEMY, PANES[_mode]])

func _draw_frame() -> void:
	var tex: Texture2D = _builder.load_texture(_sheet) if _builder != null else null
	_effect.texture = _atlas if tex != null else null
	if tex == null:
		return
	const CELL := AlchemyWindow.EFFECT_CELL
	var per_row := maxi(1, tex.get_width() / CELL)
	_atlas.atlas = tex
	_atlas.region = Rect2((_frame % per_row) * CELL, (_frame / per_row) * CELL, CELL, CELL)

func tick(ms: float) -> void:
	if _mode < 0 or _sheet == "":
		return
	if not _showing:
		_await_ms += ms
		if _await_ms >= REPLY_TIMEOUT_MS:
			print("AlchemyCompound: no reply in %d ms" % int(REPLY_TIMEOUT_MS))
			_stop()
			refresh()
			return
	if _gauge_ms >= 0.0:
		_gauge_ms += ms
		_set_gauge(_gauge_ms / GAUGE_MS)
		if _gauge_ms >= GAUGE_MS:
			_gauge_ms = -1.0
	_effect_ms += ms
	while _effect_ms >= AlchemyWindow.TICK_MS and _sheet != "":
		_effect_ms -= AlchemyWindow.TICK_MS
		_frame += 1
		if _frame >= AlchemyWindow.EFFECT_FRAMES:
			_frame = 0
			if _showing:
				_outcome_shown()
				return
		_draw_frame()
