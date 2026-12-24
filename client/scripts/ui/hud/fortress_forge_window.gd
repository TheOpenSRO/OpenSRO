extends PartyMatchBox
class_name FortressForgeWindow

## Round 1063: CIFFortressMakeItemWnd, what the fortress's blacksmith makes, and
## its trainer (ginterface id 304: 428 x 570 on mframe_wnd_; resinfo\\
## iffortressmakeitemwnd.txt, a row's iffortressmakeitemwndslot.txt). READ
## (Create c:0x75a010, rows c:0x7593d0, c:0x75ba30, the order c:0x759680, idle
## c:0x759590, the clock c:0x7599e0):
## - a row of 340 x 32 for each thing the fortress makes, on
##   gil_bar02_deselect.ddj, and empty ones up to seven;
## - its button works while nothing is made; below, what is made with its count,
##   the time left and a gauge, and a button: cancel, or complete when ready;
## - only the guild master and the maker's administrator may press them.
## INFERRED: the rows' place, at the scroll manager's rect.

const LAYOUT := "resinfo\\iffortressmakeitemwnd.txt"
const ROW_LAYOUT := "resinfo\\iffortressmakeitemwndslot.txt"
const SIZE := Vector2(428, 570)
const ROW := Vector2(340, 32)
const ROWS := 7
const ROW_ART := "interface\\guild\\gil_bar02_deselect.ddj"
const P := "GDR_FORTRESS_MAKEITEM_"
## The heads' bars and their words: the builder draws a CIFBarWnd's art only.
const HEADS := {"SLOTLIST_ITEM_NAME_1": ["UIIT_STT_FORT_SMITH_ITEMPRODUCT_CAN", "Items to produce"],
	"SLOTLIST_BUTTON_1": ["UIIT_STT_EU_MAKE", "Make"],
	"SLOTLIST_ITEM_NAME_2": ["UIIT_STT_FORT_SMITH_ITEMPRODUCT_PROCEED", "Item in production"],
	"SLOTLIST_BUTTON_2": ["UIIT_STT_FORT_SMITH_ITEMPRODUCT_PROCEED_SITU", "Progress"]}

signal make_asked(item: int)
signal cancel_asked(item: int)
signal collect_asked(item: int, count: int)
## The time is up: the server is asked what it says.
signal time_up

## Item id -> its row's button.
var make_buttons := {}
var order := {}
var may := false
## Callable(icon: Control, item: int) puts the item's help on an icon.
var item_help := Callable()
var _items := {}
var _list: VBoxContainer
var _seen_at := 0
var _last_left := -1

## The list's one tab, always on (READ c:0x75b330): 72 x 24 at (25, 55).
const TAB := Rect2(25, 55, 72, 24)
const TAB_ART := "interface\\ifcommon\\com_tab_on.ddj"

func build_forge(builder: UiBuilder, title: String, tab: String) -> bool:
	name = "FortressForge"
	frame_ddj = "interface\\frame\\mframe_wnd_"
	if not build_shell(builder, SIZE, "", title, LAYOUT):
		return false
	var host := node(P + "SLOTLIST_SCROLLMGR")
	if host == null:
		return false
	var pic := TextureRect.new()
	pic.name = "Tab"
	pic.texture = builder.load_texture(TAB_ART)
	pic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	pic.position = TAB.position
	pic.size = TAB.size
	root.add_child(pic)
	var word := Label.new()
	word.name = "Caption"
	word.text = tab
	word.set_anchors_preset(Control.PRESET_FULL_RECT)
	word.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	word.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	pic.add_child(word)
	var area := host.get_rect()
	var scroll := ScrollContainer.new()
	scroll.name = "List"
	scroll.position = area.position
	scroll.size = Vector2(ROW.x, area.size.y)
	root.add_child(scroll)
	_list = VBoxContainer.new()
	_list.add_theme_constant_override("separation", 0)
	scroll.add_child(_list)
	var bar := Control.new()
	bar.name = "Bar"
	bar.position = Vector2(area.end.x - 16, area.position.y + 16)
	bar.size = Vector2(16, area.size.y - 32)
	root.add_child(bar)
	OriginalScroll.attach_cif(scroll, builder, bar, bar.size.y)
	for h in HEADS:
		var head := Label.new()
		head.name = "Caption"
		head.text = text(HEADS[h][0], HEADS[h][1])
		head.set_anchors_preset(Control.PRESET_FULL_RECT)
		head.grow_horizontal = Control.GROW_DIRECTION_BOTH
		head.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		head.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		head.mouse_filter = Control.MOUSE_FILTER_IGNORE
		node(P + h).add_child(head)
	for i in 5:
		set_static("%sGUAGE_STA_%d" % [P, i * 25], "%d%%" % (i * 25))
	button(P + "SLOT_BTN_CANCEL").pressed.connect(func() -> void:
		if not order.is_empty():
			cancel_asked.emit(int(order["item"])))
	button(P + "SLOT_BTN_COMPLETE").pressed.connect(press_complete)
	show_order({})
	return true

## Each {id, title, icon, seconds (one piece's), stack}.
func show_items(items: Array) -> void:
	for c in _list.get_children():
		_list.remove_child(c)
		c.queue_free()
	make_buttons = {}
	_items = {}
	for i in maxi(ROWS, items.size()):
		var row := TextureRect.new()
		row.name = "Row%d" % i
		row.texture = _builder.load_texture(ROW_ART)
		row.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		row.mouse_filter = Control.MOUSE_FILTER_PASS
		row.custom_minimum_size = ROW
		_list.add_child(row)
		if i >= items.size():
			continue
		var it: Dictionary = items[i]
		var s := _builder.build_section(_builder.load_layout(ROW_LAYOUT), "Create")
		if s == null:
			continue
		row.add_child(s)
		UiBuilder.settle_authored_rects(s)
		_builder.set_static_text(s.get_node(P + "SLOT_ITEM_NAME"), String(it["title"]))
		_put_icon(s.get_node(P + "SLOT_ITEM") as Control, it)
		s.get_node(P + "SLOT_BTN_CANCEL").visible = false
		s.get_node(P + "SLOT_BTN_COMPLETE").visible = false
		var b := s.get_node(P + "SLOT_BTN_MAKE") as BaseButton
		b.visible = true
		b.pressed.connect(func() -> void: make_asked.emit(int(it["id"])))
		make_buttons[int(it["id"])] = b
		_items[int(it["id"])] = it
	_refresh()

func set_may(on: bool) -> void:
	may = on
	_refresh()

## The server's {item, count, ready, left}, {} for nothing.
func show_order(o: Dictionary) -> void:
	order = o
	_seen_at = Time.get_ticks_msec()
	_last_left = -1
	_refresh()

## Seconds until the order is ready.
func left() -> int:
	if order.is_empty() or order["ready"]:
		return 0
	return maxi(int(order["left"]) - (Time.get_ticks_msec() - _seen_at) / 1000, 0)

## How many pieces one press takes: a stack at most.
func collectable() -> int:
	var it: Dictionary = _items.get(int(order.get("item", 0)), {})
	return mini(int(order.get("count", 0)), int(it.get("stack", 1)))

func press_complete() -> void:
	if not order.is_empty() and order["ready"]:
		collect_asked.emit(int(order["item"]), collectable())

func shown(part_name: String) -> String:
	var n := node(P + part_name)
	var l := n as Label if n is Label else n.get_node_or_null("Text") as Label if n != null else null
	return l.text if l != null else ""

func gauge() -> Range:
	return node(P + "GUAGE") as Range

func _put_icon(slot: Control, it: Dictionary) -> void:
	for c in slot.get_children():
		slot.remove_child(c)
		c.queue_free()
	if it.is_empty():
		return
	var art := TextureRect.new()
	art.name = "Icon"
	art.texture = _builder.load_texture(String(it["icon"]))
	art.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	art.size = slot.size
	slot.add_child(art)
	if item_help.is_valid():
		item_help.call(art, int(it["id"]))

func _refresh() -> void:
	var idle := order.is_empty()
	for b: BaseButton in make_buttons.values():
		b.disabled = not (idle and may)
	var it: Dictionary = {} if idle else _items.get(int(order["item"]), {})
	_put_icon(node(P + "SLOT_ITEM"), it)
	set_static(P + "SLOT_ITEM_NAME", String(it.get("title", "")))
	set_static(P + "STA_NUM", "" if idle else str(order["count"]))
	button(P + "SLOT_BTN_CANCEL").visible = not idle and may and not order["ready"]
	button(P + "SLOT_BTN_COMPLETE").visible = not idle and may and order["ready"]
	_show_time()

func _show_time() -> void:
	var secs := left()
	_last_left = secs
	var g := gauge()
	if order.is_empty():
		set_static(P + "STA_2", "")
		if g != null:
			g.value = g.min_value
		return
	set_static(P + "STA_2", text("UIIT_STT_FORT_SMITH_COMPLETE", "Completed") if order["ready"] else time_words(secs))
	var it: Dictionary = _items.get(int(order["item"]), {})
	var whole := maxi(int(it.get("seconds", 0)) * int(order["count"]), 1)
	if g != null:
		g.value = lerpf(g.min_value, g.max_value, clampf(1.0 - float(secs) / whole, 0.0, 1.0))

## READ c:0x7599e0: the largest units only; minutes alone are rounded up.
func time_words(secs: int) -> String:
	var minutes := secs / 60
	var hours := minutes / 60
	var head := text("UIIT_STT_REMAIN_TIME", "Remaining time")
	var m := text("UIIT_STT_MINUTE", "Minute")
	var h := text("UIIT_STT_HOUR", "Hour")
	if hours >= 24:
		return "%s : %d%s %d%s %d%s" % [head, hours / 24, text("PARAM_DAY", "Day"), hours % 24, h, minutes % 60, m]
	if hours > 0:
		return "%s : %d%s %d%s" % [head, hours, h, minutes % 60, m]
	if minutes > 0:
		return "%s : %d %s" % [head, minutes + 1, m]
	return "%s : %d %s" % [head, secs, text("PARAM_SECOND", "Second")]

func _process(_delta: float) -> void:
	if order.is_empty() or order["ready"] or not is_visible_in_tree():
		return
	var secs := left()
	if secs == _last_left:
		return
	_show_time()
	if secs == 0:
		time_up.emit()
