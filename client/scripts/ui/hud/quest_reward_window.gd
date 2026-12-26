extends HudWindow
class_name QuestRewardWindow

## Round 1156: the quest reward window (0x3514), CNIFQuestReward, from the
## client's own `res_ui\quest_re.2dt`, and its question before a picked item is
## taken, CNIFQuestReward_ConfirmWnd, `res_ui\corfim.2dt`. Addresses are
## sro_client.exe's.
##
## READ:
## - Opening (0x6011f0): the window takes the NPC talk window's place. 96 shows
##   the page's text. A quest whose reward is not shown (IsView 0) has its text
##   pane 147 longer and nothing else. Otherwise 121 lists what the reward pays
##   (0x605250: EXP, gold, skill EXP, SP, AP, those not zero, two cells a row,
##   scroll 40 by a row of two) and 120 the items, 61 higher when 121 is off.
## - The items (0x6071d0, 0x606a50): twenty slots, scroll 40 by a row of ten.
##   A filtered list leaves out the other race's (columns 6 and 7).
## - A click (0x607350) picks an item, up to the quest's number, or lets it go;
##   past the number it says MSG03. A picked slot has the turning edge
##   (0x666680).
## - The button (0x602050, 0x605d30): too few picked says MSG01 (none) or MSG04;
##   enough opens the question with the picked items (five slots, 0x601ad0),
##   and nothing to pick takes the reward at once. While the question is open
##   the items do not answer (0x606ff0).
##
## OURS: the window goes when the server has paid, not when the button is
## pressed; a gender filter (columns 8 and 9, 0 in every row) is not built.

const TwoDtBuilder = preload("res://scripts/ui/twodt_builder.gd")

const FILE := "res_ui\\quest_re.2dt"
const ASK_FILE := "res_ui\\corfim.2dt"
const CAPTION := "UIIT_STT_QUEST"
const ASK_CAPTION := "UIIT_STT_CONFIRM_BOX"
const ID_TEXT_FRAME := [16, 17, 96]
const ID_TEXT := 96
const ID_ACTION := 38
const ID_ITEMS := 120
const ID_VALUES := 121
const ID_SCROLL := 40
const VALUE_CELLS := [99, 100, 101, 102]
const VALUE_NAME := 44
const VALUE_NUMBER := 50
const ITEM_SLOTS := [301, 302, 303, 304, 305, 306, 307, 308, 309, 310, 311, 312, 313, 314, 315, 316, 317, 318, 319, 320]
const ITEMS_PER_ROW := 10
const VALUES_PER_ROW := 2
const TALLER := 0x93
const HIGHER := 0x3d
const ASK_SLOTS := [26, 27, 28, 29, 30]
const ASK_OK := 7
const ASK_CANCEL := 8

const VALUE_KEYS := ["UIIT_STT_QUESTREWARD_EXP", "UIIT_STT_QUESTREWARD_GOLD", "UIIT_STT_QUESTREWARD_SPEXP",
	"UIIT_STT_QUESTREWARD_SP", "UIIT_STT_QUESTREWARD_AP"]
const MSG_NONE := "UIIT_STT_QUESTREWARD_MSG01"
const MSG_FULL := "UIIT_STT_QUESTREWARD_MSG03"
const MSG_FEW := "UIIT_STT_QUESTREWARD_MSG04"
const COUNTRY_ANY := 3

## The reward is taken, with the picked items' ids.
signal taken(chosen: Array)
signal message(key: String)

## (code name) -> ItemTableReader.Item, null for none.
var item_of: Callable
## (item id) -> its Texture2D; (icon, item id or -1): its hover help; (item
## id) -> whether it is a sealed one (HudPanels binds them).
var icon_of: Callable
var set_tip: Callable
var sealed: Callable

var root: Control
var ask: HudWindow
var pick := 0
## Of [ItemTableReader.Item, count], what the list shows.
var offers: Array = []
var picked: Array = []
var _values: Array = []
var _twodt: TwoDtBuilder
var _ask_root: Control
var _item_row := 0
var _value_row := 0
var _items_at := Vector2.ZERO
var _tall := false

# --- the rules ---------------------------------------------------------------

## The items `q` shows to a character of `race`: [Item, count] pairs.
static func offered(q: QuestTables.Quest, race: int, lookup: Callable) -> Array:
	var out: Array = []
	for it in q.items:
		var item: ItemTableReader.Item = lookup.call(String(it[0]))
		if item == null or (q.pick_race and item.country != race and item.country != COUNTRY_ANY):
			continue
		out.append([item, int(it[1])])
	return out

## What the reward pays, as [text key, number], the zeros left out.
static func values_of(q: QuestTables.Quest) -> Array:
	var out: Array = []
	var numbers := [q.exp, q.gold, q.sp_exp, q.sp, q.ap]
	for i in numbers.size():
		if int(numbers[i]) != 0:
			out.append([VALUE_KEYS[i], int(numbers[i])])
	return out

## What the button says to `have` picked of `need`, "" when it goes on.
static func refusal(have: int, need: int) -> String:
	if have >= need:
		return ""
	return MSG_NONE if have == 0 else MSG_FEW

# --- the window --------------------------------------------------------------

func build_window(builder: UiBuilder) -> bool:
	_builder = builder
	if builder == null:
		return false
	_twodt = TwoDtBuilder.new(builder)
	visible = false
	return _build(false)

## The records drawn, the text pane taller when `tall`.
func _build(tall: bool) -> bool:
	var file := _builder.load_2dt(FILE)
	if file == null or file.records.is_empty():
		return false
	if root != null:
		remove_child(root)
		root.queue_free()
	var bar := get_node_or_null("TitleBar")
	if bar != null:
		remove_child(bar)
		bar.queue_free()
	_tall = tall
	var frame := file.records.filter(func(r: TwoDtReader.Record) -> bool: return tall and ID_TEXT_FRAME.has(r.id))
	for r in frame:
		r.rect.size.y += TALLER
	root = _load(self, FILE, CAPTION)
	for r in frame:
		r.rect.size.y -= TALLER
	if root == null:
		return false
	for i in ITEM_SLOTS.size():
		var slot := _slot(ITEM_SLOTS[i])
		if slot != null:
			slot.mouse_filter = Control.MOUSE_FILTER_STOP
			slot.gui_input.connect(_on_slot_input.bind(i))
	for id in [ID_ITEMS, ID_VALUES]:
		var pane := TwoDtBuilder.child(root, id)
		if pane != null:
			pane.gui_input.connect(_on_wheel.bind(int(id)))
	var items := TwoDtBuilder.child(root, ID_ITEMS)
	_items_at = items.position if items != null else Vector2.ZERO
	var action := TwoDtBuilder.child(root, ID_ACTION) as BaseButton
	if action != null:
		action.pressed.connect(press_reward)
	_settle()
	return true

func _load(into: HudWindow, path: String, caption: String) -> Control:
	var file := _builder.load_2dt(path)
	if file == null or file.records.is_empty():
		return null
	var r := _twodt.build(file, path)
	into.panel_root = r
	into.size = Vector2(file.root().rect.size)
	into.custom_minimum_size = into.size
	into.position = Vector2(file.root().rect.position)
	into.mouse_filter = Control.MOUSE_FILTER_STOP
	into.add_child(r)
	var text := r.get_node_or_null(TwoDtBuilder.TEXT_NODE)
	if text != null:
		r.remove_child(text)
		text.free()
	into._add_title_bar(_builder.resolve_text(caption))
	return r

## The window for quest `q`, with the page's text.
func open_for(q: QuestTables.Quest, text: String, race: int) -> void:
	_close_ask()
	picked = []
	_item_row = 0
	_value_row = 0
	pick = q.pick if q.shows_reward and q.gives_items else 0
	offers = offered(q, race, item_of) if q.shows_reward and q.gives_items and item_of.is_valid() else []
	_values = values_of(q) if q.shows_reward and q.pays else []
	if _tall == q.shows_reward:
		var at := position
		_build(not q.shows_reward)
		position = at
	var body := PmlText.put_on(TwoDtBuilder.child(root, ID_TEXT), _builder, text)
	if body != null:
		body.mouse_filter = Control.MOUSE_FILTER_STOP
	var items := TwoDtBuilder.child(root, ID_ITEMS)
	var values := TwoDtBuilder.child(root, ID_VALUES)
	if values != null:
		values.visible = q.shows_reward and q.pays
	if items != null:
		items.visible = q.shows_reward and q.gives_items
		items.position = _items_at - Vector2(0, 0 if q.pays else HIGHER)
	refresh()
	show()
	move_to_front()

func _slot(id: int) -> Control:
	return TwoDtBuilder.find_path(root, [ID_ITEMS, id])

func refresh() -> void:
	for i in ITEM_SLOTS.size():
		var k := _item_row * ITEMS_PER_ROW + i
		_fill_slot(_slot(ITEM_SLOTS[i]), offers[k] if k < offers.size() else null,
			k < offers.size() and picked.has((offers[k][0] as ItemTableReader.Item).id))
	for i in VALUE_CELLS.size():
		var k := _value_row * VALUES_PER_ROW + i
		var v: Array = _values[k] if k < _values.size() else ["", ""]
		_twodt.set_text(TwoDtBuilder.find_path(root, [ID_VALUES, VALUE_CELLS[i], VALUE_NAME]), _text(String(v[0])))
		_twodt.set_text(TwoDtBuilder.find_path(root, [ID_VALUES, VALUE_CELLS[i], VALUE_NUMBER]), str(v[1]))

func _text(key: String) -> String:
	return _builder.resolve_text(key) if key != "" else ""

func _fill_slot(slot: Control, offer: Variant, chosen: bool) -> void:
	if slot == null:
		return
	var icon := slot.get_node_or_null("ItemIcon") as TextureRect
	if icon == null:
		icon = TextureRect.new()
		icon.name = "ItemIcon"
		icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon.set_anchors_preset(Control.PRESET_FULL_RECT)
		icon.mouse_filter = Control.MOUSE_FILTER_PASS
		slot.add_child(icon)
		var number := Label.new()
		number.name = "Count"
		number.set_anchors_preset(Control.PRESET_FULL_RECT)
		number.mouse_filter = Control.MOUSE_FILTER_IGNORE
		number.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		number.vertical_alignment = VERTICAL_ALIGNMENT_BOTTOM
		number.add_theme_font_size_override("font_size", 11)
		number.add_theme_constant_override("outline_size", 2)
		number.add_theme_color_override("font_outline_color", Color.BLACK)
		slot.add_child(number)
	var item: ItemTableReader.Item = offer[0] if offer != null else null
	icon.texture = icon_of.call(item.id) if item != null and icon_of.is_valid() else null
	(slot.get_node("Count") as Label).text = str(offer[1]) if offer != null and int(offer[1]) > 1 else ""
	var id := item.id if item != null else -1
	ItemSealEdge.show_on(icon, _builder, item != null and sealed.is_valid() and bool(sealed.call(id)), id)
	if set_tip.is_valid():
		set_tip.call(icon, id)
	var edge := icon.get_node_or_null("ChosenEdge") as ItemStateEdge
	if chosen and edge == null:
		ItemStateEdge.ensure_texture(_builder, ItemStateEdge.Mode.PET)
		edge = ItemStateEdge.new()
		edge.mode = ItemStateEdge.Mode.PET
		edge.name = "ChosenEdge"
		icon.add_child(edge)
	if edge != null:
		if chosen:
			edge.set_item(id)
		else:
			edge.clear()

func _on_slot_input(event: InputEvent, i: int) -> void:
	var mb := event as InputEventMouseButton
	if mb == null:
		return
	if mb.button_index == MOUSE_BUTTON_LEFT and mb.pressed:
		click_offer(_item_row * ITEMS_PER_ROW + i)
		accept_event()
	else:
		_on_wheel(event, ID_ITEMS)

func _on_wheel(event: InputEvent, pane: int) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed or asking():
		return
	var step := -1 if mb.button_index == MOUSE_BUTTON_WHEEL_UP else (1 if mb.button_index == MOUSE_BUTTON_WHEEL_DOWN else 0)
	if step == 0:
		return
	if pane == ID_ITEMS:
		_item_row = clampi(_item_row + step, 0, maxi(0, ceili((offers.size() - ITEM_SLOTS.size()) / float(ITEMS_PER_ROW))))
	else:
		_value_row = clampi(_value_row + step, 0, maxi(0, ceili((_values.size() - VALUE_CELLS.size()) / float(VALUES_PER_ROW))))
	refresh()

## A click on the item at `k` of the list.
func click_offer(k: int) -> void:
	if k < 0 or k >= offers.size() or asking():
		return
	var id := (offers[k][0] as ItemTableReader.Item).id
	if picked.has(id):
		picked.erase(id)
	elif picked.size() < pick:
		picked.append(id)
	else:
		message.emit(MSG_FULL)
		return
	refresh()

func press_reward() -> void:
	if asking():
		return
	var key := refusal(picked.size(), pick)
	if key != "":
		message.emit(key)
	elif pick > 0:
		_open_ask()
	else:
		taken.emit([])

# --- the question ------------------------------------------------------------

func asking() -> bool:
	return ask != null and is_instance_valid(ask) and ask.visible

func _open_ask() -> void:
	if ask == null:
		ask = HudWindow.new()
		ask._builder = _builder
		ask.name = "QuestRewardAsk"
		_ask_root = _load(ask, ASK_FILE, ASK_CAPTION)
		if _ask_root == null:
			ask.free()
			ask = null
			taken.emit(picked.duplicate())
			return
		get_parent().add_child(ask)
		(TwoDtBuilder.child(_ask_root, ASK_OK) as BaseButton).pressed.connect(func() -> void:
			_close_ask()
			taken.emit(picked.duplicate()))
		(TwoDtBuilder.child(_ask_root, ASK_CANCEL) as BaseButton).pressed.connect(_close_ask)
	var chosen := offers.filter(func(o: Array) -> bool: return picked.has((o[0] as ItemTableReader.Item).id))
	for i in ASK_SLOTS.size():
		_fill_slot(TwoDtBuilder.child(_ask_root, ASK_SLOTS[i]), chosen[i] if i < chosen.size() else null, false)
	ask.show()
	ask.move_to_front()
	# OURS: in the middle of the reward window (the record's place is another's).
	ask.position = (position + (size - ask.size) / 2.0).floor()

func _close_ask() -> void:
	if ask != null and is_instance_valid(ask):
		ask.hide()

func _notification(what: int) -> void:
	if what == NOTIFICATION_VISIBILITY_CHANGED and not visible:
		_close_ask()

func _place_title_bar(bar: Control) -> void:
	var rect := Rect2(Vector2(MAINFRAME_CAPTION_X, MAINFRAME_CAPTION_Y),
		Vector2(size.x - MAINFRAME_STRIP_WIDTH_LESS, MAINFRAME_CAPTION_HEIGHT))
	bar.set_meta(UiBuilder.AUTHORED_RECT_META, rect)
	bar.position = rect.position
	bar.size = rect.size

func _close_position() -> Vector2:
	return Vector2(size.x - MAINFRAME_CLOSE_INSET, MAINFRAME_CLOSE_Y)

func in_drag_strip(local: Vector2) -> bool:
	return Rect2(MAINFRAME_CAPTION_X, 0.0, size.x - MAINFRAME_STRIP_WIDTH_LESS,
		MAINFRAME_DRAG_HEIGHT).has_point(local)
