extends HudWindow
class_name OpenMarketWindow

## Round 1046: the consignment market's window, `CNIFOpenMarket` (190), built
## from `res_ui\open_market_main.2dt` (docs/protocol/open_market.md §4; READ
## from sro_client.exe unless marked). It draws; OpenMarketController keeps
## the entries, sends and answers.
##
## - Three pages under the tabs 94 search, 95 registration, 96 settlement
##   (c:0x5cc6e0, 0x5cc770, 0x5cc800); the caption 10 names the page. A page
##   shown is drawn anew, and the registration page loses its waiting items
##   with every redraw (c:0x5dda80), so also when another tab is pressed.
## - A page lists ten rows: Number, Level, the icon, Name, Quantity, Price
##   and, on the last two, the state. The small button beside an icon is
##   drawn while the pointer is over the icon or the button (c:0x5f3cf0) and
##   asks for the entry's item, which the icon's help then shows.
## - A column button orders the page shown; pressed again it turns the order
##   once and is forgotten (c:0x5f0060).
## - Search (c:0x5f2ce0): a class and a type are needed, and a degree when the
##   type has degrees, else UIIT_STT_OPEN_MARKET_FIND_ERROR; the button is off
##   for 10 s. The name group 70 is hidden (c:0x5efcc0).

signal search_requested(mode: int, page: int, group: int, degree: int)
signal system_line(key: String)
signal buy_pressed(e: OpenMarketNet.Entry)
signal whisper_pressed(seller: String)
signal register_pressed
signal cancel_pressed
signal settle_pressed
signal detail_pressed(page: int, e: OpenMarketNet.Entry)
## A row's icon place given what it shows: `slot_shown(page, i, host, ref, item)`,
## ref -1 when it is emptied.
signal slot_shown(page: int, i: int, host: Control, ref: int, item: ItemInstance)

const FILE_2DT := "res_ui\\open_market_main.2dt"
enum Page { SEARCH, REGISTER, SETTLE }
const TABS := [94, 95, 96]
const TAB_TIPS := ["UIIT_STT_OPEN_MARKET_SEARCH", "UIIT_STT_OPEN_MARKET_ENTER", "UIIT_STT_OPEN_MARKET_CALCULATE"]
const CAPTIONS := ["UIIT_STT_OPEN_MARKET_ITEM_SEARCH", "UIIT_STT_OPEN_MARKET_ITEM_ENTER", "UIIT_STT_OPEN_MARKET_ITEM_CALCULATE"]
const CAPTION := [10]
const PAGES := [191, 192, 193]
## Each page's list, its first row and its page manager.
const LISTS := [[191, 120], [192, 121], [193, 140]]
const FIRST_ROWS := [100, 110, 120]
const PAGERS := [[191, 60], [192, 61], [193, 62]]
const SORT_BUTTONS := [40, 41, 43, 44, 45]
const SORT_NUMBER := 1
const SORT_LEVEL := 2
const SORT_NAME := 3
const SORT_COUNT := 4
const SORT_PRICE := 5

const ROW_BAR := 9
const ROW_NUMBER := 10
const ROW_LEVEL := 11
const ROW_NAME := 12
const ROW_COUNT := 13
const ROW_PRICE := 14
const ROW_STATE := 15
const ROW_ICON := 20
const ROW_DETAIL := 21

const CLASS_COMBO := [191, 5, 80]
const TYPE_COMBO := [191, 5, 81]
const DEGREE_COMBO := [191, 5, 82]
const NAME_GROUP := [191, 5, 70]
const SELLER_CAPTION := [191, 5, 23]
const SELLER_NAME := [191, 5, 24]
const SEARCH := [191, 5, 50]
const WHISPER := [191, 17]
const BUY := [191, 18]
const SEARCH_GOLD := [191, 22]
const REGISTER := [192, 53]
const CANCEL := [192, 54]
const DEPOSIT_TOTAL := [192, 6, 70, 25]
const REGISTER_GOLD := [192, 6, 71, 26]
const SETTLE := [193, 7, 55]
const SALES_TOTAL := [193, 7, 72, 20]
const FEE_TOTAL := [193, 7, 73, 20]
const DEPOSIT_BACK := [193, 7, 74, 20]
const NET_TOTAL := [193, 7, 75, 20]

const BAR_BASE := "interface\\ifcommon\\com_bar01_"
const BAR_SELECTED_BASE := "interface\\ifcommon\\com_bar01select_"
const SEARCH_COOLDOWN_S := 10.0
const SETTLE_COOLDOWN_S := 1.0
const RED := Color8(0xff, 0x4a, 0x4a)

var _twodt: TwoDtBuilder
var _combos: Array[OptionButton] = []
var pagers: Array[NifPageManager] = []
var page: int = Page.SEARCH
## The rows shown on each page, by row index: Entry or Waiting.
var shown: Array = [[], [], []]
var selected: Array[int] = [-1, -1, -1]
var _sort: Array[int] = [0, 0, 0]

var classes: Array = []
var types: Array = []
## The search: its pages, the pages asked for, the page shown.
var found: Array = []
var asked: Array[int] = []
var found_page := 0
var awaiting := false
var last_group := 0
var last_degree := 0
var searched := false

## Set by the controller.
var item_icon := Callable()
var item_name := Callable()
var item_level := Callable()
var repairable := Callable()
var now := Callable()
var _over_row := Vector2i(-1, -1)

func _init(builder: UiBuilder = null) -> void:
	super._init()
	_builder = builder

func build_window() -> bool:
	if _builder == null:
		return false
	var file := _builder.load_2dt(FILE_2DT)
	if file == null or file.records.is_empty():
		return false
	_twodt = TwoDtBuilder.new(_builder)
	panel_root = _twodt.build(file, FILE_2DT)
	size = Vector2(file.root().rect.size)
	custom_minimum_size = size
	mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(panel_root)
	_add_title_bar("")
	for path in [CLASS_COMBO, TYPE_COMBO, DEGREE_COMBO]:
		_combos.append(OptionVideoPage.make_combo(_builder, control(path)))
	if _combos[0] != null:
		_combos[0].item_selected.connect(func(_i: int) -> void: _fill_types())
	if _combos[1] != null:
		_combos[1].item_selected.connect(func(_i: int) -> void: _fill_degrees())
	for p in PAGES.size():
		var host := control(PAGERS[p])
		var pager := NifPageManager.new(_builder)
		pager.name = "PageManager"
		if host != null:
			pager.size = host.size
			host.mouse_filter = Control.MOUSE_FILTER_PASS
			host.add_child(pager)
		pager.visible = false
		pagers.append(pager)
	pagers[Page.SEARCH].page_changed.connect(search_page_changed)
	_wire()
	_set_shown(NAME_GROUP, false)
	_settle()
	return true

func _wire() -> void:
	for i in TABS.size():
		var tab := control([int(TABS[i])]) as BaseButton
		if tab != null:
			tab.pressed.connect(show_page.bind(i))
			tab.tooltip_text = _text(TAB_TIPS[i])
	for pair in [[SEARCH, press_search], [WHISPER, _press_whisper], [BUY, _press_buy],
			[REGISTER, func() -> void: register_pressed.emit()], [CANCEL, func() -> void: cancel_pressed.emit()],
			[SETTLE, func() -> void: settle_pressed.emit()]]:
		var b := control(pair[0]) as BaseButton
		if b != null:
			b.pressed.connect(pair[1])
	for p in PAGES.size():
		for k in SORT_BUTTONS.size():
			var b := control(LISTS[p] + [int(SORT_BUTTONS[k])]) as BaseButton
			if b != null:
				b.pressed.connect(press_sort.bind(p, k + 1))
		for i in OpenMarketNet.ROWS:
			var r := row(p, i)
			if r == null:
				continue
			r.mouse_filter = Control.MOUSE_FILTER_STOP
			r.gui_input.connect(_row_input.bind(p, i))
			var detail := control(_row_path(p, i) + [ROW_DETAIL]) as BaseButton
			if detail != null:
				detail.visible = false
				detail.pressed.connect(_press_detail.bind(p, i))

# --- the pages --------------------------------------------------------------------------

## The controller redraws the page (`page_opened`).
signal page_opened(page: int)

func show_page(p: int) -> void:
	page = p
	for i in PAGES.size():
		_set_shown([int(PAGES[i])], i == p)
	_set_text(CAPTION, _text(CAPTIONS[p]))
	page_opened.emit(p)

func on_create(tree: Array) -> void:
	classes = tree
	if _combos[0] != null:
		_combos[0].clear()
		_combos[0].add_item(_text("UIIT_CTL_WARENETWORK_SCAN_SELECT"))
		for c in classes:
			_combos[0].add_item(_text((c as StallNetworkNet.Category).text_key))
		_combos[0].select(0)
	_fill_types()
	for p in PAGES.size():
		draw_rows(p, [])
	show_page(Page.SEARCH)

func _fill_types() -> void:
	types = []
	var i := _combos[0].selected - 1 if _combos[0] != null else -1
	if _combos[1] != null:
		_combos[1].clear()
		if i < 0 or i >= classes.size():
			_combos[1].add_item(_text("UIIT_CTL_WARENETWORK_SCAN_END"))
		else:
			types = (classes[i] as StallNetworkNet.Category).types
			_combos[1].add_item(_text("UIIT_CTL_WARENETWORK_SCAN_SELECT"))
			for t in types:
				_combos[1].add_item(_text((t as StallNetworkNet.Category).text_key))
		_combos[1].select(0)
	_fill_degrees()

func _fill_degrees() -> void:
	if _combos[2] == null:
		return
	var t := selected_type()
	_combos[2].clear()
	if t != null and t.degrees > 0:
		_combos[2].add_item(_text("UIIT_CTL_WARENETWORK_SCAN_SELECT"))
		for n in range(1, t.degrees + 1):
			_combos[2].add_item("%d %s" % [n, _text("UIIT_STT_CLASS")])
	else:
		_combos[2].add_item(_text("UIIT_CTL_WARENETWORK_SCAN_END"))
	_combos[2].select(0)

func selected_type() -> StallNetworkNet.Category:
	var i := _combos[1].selected - 1 if _combos[1] != null else -1
	return types[i] if i >= 0 and i < types.size() else null

func combo(i: int) -> OptionButton:
	return _combos[i]

## Tests: a combo's line chosen as a click does.
func choose(i: int, index: int) -> void:
	_combos[i].select(index)
	_combos[i].item_selected.emit(index)

# --- the search page ----------------------------------------------------------------------

func press_search() -> void:
	var t := selected_type()
	var degree := _combos[2].selected if t != null and t.degrees > 0 and _combos[2] != null else 0
	if t == null or (t.degrees > 0 and degree < 1):
		system_line.emit("UIIT_STT_OPEN_MARKET_FIND_ERROR")
		return
	_off_for(SEARCH, SEARCH_COOLDOWN_S)
	found = []
	asked = []
	found_page = 0
	draw_rows(Page.SEARCH, [])
	last_group = t.group
	last_degree = degree
	var mode := OpenMarketNet.MODE_SEARCH if searched else OpenMarketNet.MODE_FIRST
	searched = true
	_ask(mode)

func _ask(mode: int) -> void:
	awaiting = true
	asked.append(found_page)
	search_requested.emit(mode, found_page, last_group, last_degree)

## 0xB50C (c:0x89a820); an answer of no pages changes nothing.
func on_found(d: Dictionary) -> void:
	awaiting = false
	var pages := int(d.get("pages", 0))
	if pages <= 0:
		return
	while found.size() < pages:
		found.append([])
	found.resize(pages)
	found_page = mini(found_page, pages - 1)
	if (found[found_page] as Array).is_empty():
		var list: Array = d["entries"]
		for i in list.size():
			list[i].number = found_page * OpenMarketNet.ROWS + i + 1
		found[found_page] = list
	pagers[Page.SEARCH].set_page(found_page, pages)
	pagers[Page.SEARCH].visible = true
	draw_found()

func search_page_changed(p: int) -> void:
	if awaiting or p == found_page or p >= found.size():
		return
	found_page = p
	if (found[p] as Array).is_empty() and not asked.has(p):
		draw_rows(Page.SEARCH, [])
		_ask(OpenMarketNet.MODE_PAGE)
		return
	draw_found()

func draw_found() -> void:
	draw_rows(Page.SEARCH, found[found_page] if found_page < found.size() else [])

## A bought entry leaves its page.
func remove_found(e: OpenMarketNet.Entry) -> void:
	for list in found:
		(list as Array).erase(e)
	draw_found()

func find_found(seller: String, pid: int) -> OpenMarketNet.Entry:
	for list in found:
		for e in list:
			if e.pid == pid and e.seller == seller:
				return e
	return null

func _press_buy() -> void:
	var e := selected_entry(Page.SEARCH)
	if e != null:
		buy_pressed.emit(e)

func _press_whisper() -> void:
	var e := selected_entry(Page.SEARCH)
	if e != null:
		whisper_pressed.emit(e.seller)

# --- rows --------------------------------------------------------------------------------

## The rows of page `p`: Entry and Waiting objects, ten at most.
func draw_rows(p: int, list: Array) -> void:
	_sort[p] = 0
	_draw_list(p, list)

func _draw_list(p: int, list: Array) -> void:
	select_row(p, -1)
	shown[p] = list.slice(0, OpenMarketNet.ROWS)
	for i in OpenMarketNet.ROWS:
		_draw_row(p, i, shown[p][i] if i < shown[p].size() else null)
	_hover()

func _draw_row(p: int, i: int, what) -> void:
	var at := _row_path(p, i)
	if row(p, i) == null:
		return
	var e := what as OpenMarketNet.Entry
	var ref: int = what.ref if what != null else -1
	var item: ItemInstance = what.item if what != null else null
	_set_text(at + [ROW_NUMBER], str(e.number) if e != null else "")
	_set_text(at + [ROW_LEVEL], str(item_level.call(ref)) if what != null and item_level.is_valid() else "")
	_set_text(at + [ROW_NAME], name_of(ref) if what != null else "")
	_set_text(at + [ROW_COUNT], str(what.count) if what != null else "")
	_set_text(at + [ROW_PRICE], StallNet.group_digits(what.price) if what != null else "")
	if what != null:
		_colour(at + [ROW_PRICE], StallNet.price_colour(what.price))
		var usable: bool = repairable.call(item) if item != null and repairable.is_valid() else true
		_colour(at + [ROW_NAME], Color.WHITE if usable else RED)
	if p != Page.SEARCH:
		_set_text(at + [ROW_STATE], _state_text(what))
	var host := control(at + [ROW_ICON])
	if host != null:
		var icon := _icon_rect(host)
		icon.texture = item_icon.call(ref) if what != null and item_icon.is_valid() else null
		slot_shown.emit(p, i, host, ref, item)

func _state_text(what) -> String:
	if what == null:
		return ""
	if what is OpenMarketNet.Waiting:
		return _text("UIIT_STT_OPEN_MARKET_WAITING")
	match (what as OpenMarketNet.Entry).status:
		OpenMarketNet.SOLD:
			return _text("UIIT_STT_FORT_SMITH_COMPLETE")
		OpenMarketNet.EXPIRED:
			return _text("UIIT_STT_OPEN_MARKET_TIME_OVER")
	return "%d %s" % [what.minutes_left(int(now.call()) if now.is_valid() else 0), _text("UIIT_STT_QUEST_MINUTE")]

func _icon_rect(host: Control) -> TextureRect:
	var icon := host.get_node_or_null("Icon") as TextureRect
	if icon == null:
		icon = TextureRect.new()
		icon.name = "Icon"
		icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon.stretch_mode = TextureRect.STRETCH_SCALE
		icon.mouse_filter = Control.MOUSE_FILTER_IGNORE
		icon.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		host.add_child(icon)
	return icon

func press_sort(p: int, key: int) -> void:
	var back := _sort[p] == key
	var list: Array = shown[p].filter(func(w) -> bool: return w is OpenMarketNet.Entry)
	var waiting: Array = shown[p].filter(func(w) -> bool: return w is OpenMarketNet.Waiting)
	var keys := {}
	for e in list:
		keys[e] = _sort_key(key, e)
	list.sort_custom(func(a, b) -> bool:
		if keys[a] == keys[b]:
			return a.number > b.number if back else a.number < b.number
		return keys[b] < keys[a] if back else keys[a] < keys[b])
	_draw_list(p, list + waiting)
	_sort[p] = 0 if back else key

func _sort_key(key: int, e: OpenMarketNet.Entry) -> Variant:
	match key:
		SORT_LEVEL:
			return int(item_level.call(e.ref)) if item_level.is_valid() else 0
		SORT_NAME:
			return name_of(e.ref)
		SORT_COUNT:
			return e.count
		SORT_PRICE:
			return e.price
	return e.number

func name_of(ref: int) -> String:
	return String(item_name.call(ref)) if item_name.is_valid() else ""

func _row_input(event: InputEvent, p: int, i: int) -> void:
	var mb := event as InputEventMouseButton
	if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
		# The settlement page's rows are not selected; a second click lets a
		# registration row go (c:0x5dca70).
		if p != Page.SETTLE:
			select_row(p, -1 if p == Page.REGISTER and selected[p] == i else i)
		accept_event()

func select_row(p: int, i: int) -> void:
	if selected[p] >= 0:
		_set_bar(p, selected[p], false)
	selected[p] = i if i >= 0 and i < shown[p].size() else -1
	if selected[p] >= 0:
		_set_bar(p, i, true)
	if p == Page.SEARCH:
		var e := selected_entry(p)
		_enable(WHISPER, e != null)
		_set_shown(SELLER_CAPTION, e != null)
		_set_text(SELLER_NAME, e.seller if e != null else "")

func selected_entry(p: int) -> OpenMarketNet.Entry:
	return selected_what(p) as OpenMarketNet.Entry

func selected_what(p: int) -> Variant:
	return shown[p][selected[p]] if selected[p] >= 0 and selected[p] < shown[p].size() else null

func _set_bar(p: int, i: int, on: bool) -> void:
	var bar := control(_row_path(p, i) + [ROW_BAR])
	if bar == null:
		return
	var old := bar.get_node_or_null("RowBar")
	if old != null:
		bar.remove_child(old)
		old.queue_free()
	_builder._add_row_bar_from(bar, BAR_SELECTED_BASE if on else BAR_BASE, bar.size)
	var fresh := bar.get_node_or_null("RowBar")
	if fresh != null:
		bar.move_child(fresh, 0)

## The row of the shown page under a global point, -1 none.
func row_at(at: Vector2) -> int:
	for i in OpenMarketNet.ROWS:
		var r := row(page, i)
		if r != null and r.is_visible_in_tree() and r.get_global_rect().has_point(at):
			return i
	return -1

# --- the detail button -----------------------------------------------------------------

func _process(_delta: float) -> void:
	if is_visible_in_tree():
		_hover()

func _hover() -> void:
	var over := Vector2i(-1, -1)
	if is_inside_tree() and page != Page.SETTLE:
		var at := get_global_mouse_position()
		var i := row_at(at)
		if i >= 0 and i < shown[page].size() and shown[page][i] is OpenMarketNet.Entry:
			for id in [ROW_ICON, ROW_DETAIL]:
				var c := control(_row_path(page, i) + [id])
				if c != null and c.get_global_rect().has_point(at):
					over = Vector2i(page, i)
	if over == _over_row:
		return
	if _over_row.x >= 0:
		_set_shown(_row_path(_over_row.x, _over_row.y) + [ROW_DETAIL], false)
	if over.x >= 0:
		_set_shown(_row_path(over.x, over.y) + [ROW_DETAIL], true)
	_over_row = over

func _press_detail(p: int, i: int) -> void:
	if i < shown[p].size() and shown[p][i] is OpenMarketNet.Entry:
		detail_pressed.emit(p, shown[p][i])

## The item of entry `e` came: its row again.
func refresh_entry(p: int, e: OpenMarketNet.Entry) -> void:
	var i: int = shown[p].find(e)
	if i >= 0:
		_draw_row(p, i, e)

# --- the figures --------------------------------------------------------------------------

func set_gold(gold: int) -> void:
	_set_text(SEARCH_GOLD, _gold_text(gold))
	_set_text(REGISTER_GOLD, _gold_text(gold))
	_colour(REGISTER_GOLD, StallNet.price_colour(gold))

func set_deposit_total(v: int) -> void:
	_set_text(DEPOSIT_TOTAL, _gold_text(v))

## c:0x5d9570: the net is the sales and the deposits less the fees.
func set_totals(sales: int, fees: int, deposits: int) -> void:
	_set_text(SALES_TOTAL, _gold_text(sales))
	_set_text(FEE_TOTAL, _gold_text(fees))
	_set_text(DEPOSIT_BACK, _gold_text(deposits))
	var net := sales + deposits - fees
	_set_text(NET_TOTAL, _gold_text(net))
	_colour(NET_TOTAL, StallNet.price_colour(net))

func settle_sent() -> void:
	_off_for(SETTLE, SETTLE_COOLDOWN_S)

func _gold_text(v: int) -> String:
	return "%s %s" % [StallNet.group_digits(v), _text("UIIT_STT_GOLD")]

# --- helpers -------------------------------------------------------------------------------

func _off_for(path: Array, seconds: float) -> void:
	_enable(path, false)
	if is_inside_tree():
		var t := Timer.new()
		t.one_shot = true
		add_child(t)
		t.timeout.connect(func() -> void:
			_enable(path, true)
			t.queue_free())
		t.start(seconds)

func _text(key: String) -> String:
	return _builder.resolve_text(key) if _builder != null else key

func _row_path(p: int, i: int) -> Array:
	return LISTS[p] + [int(FIRST_ROWS[p]) + i]

func row(p: int, i: int) -> Control:
	return control(_row_path(p, i))

func row_text(p: int, i: int, id: int) -> String:
	return text_at(_row_path(p, i) + [id])

func _enable(path: Array, on: bool) -> void:
	var b := control(path) as BaseButton
	if b != null:
		b.disabled = not on

func is_enabled(path: Array) -> bool:
	var b := control(path) as BaseButton
	return b != null and not b.disabled

func _set_shown(path: Array, on: bool) -> void:
	var c := control(path)
	if c != null:
		c.visible = on

func _set_text(path: Array, text: String) -> void:
	var c := control(path)
	if c != null and _twodt != null:
		_twodt.set_text(c, text)

func _colour(path: Array, colour: Color) -> void:
	var c := control(path)
	if c == null:
		return
	var l := c if c is Label else c.get_node_or_null(TwoDtBuilder.TEXT_NODE)
	if l is Label:
		(l as Label).add_theme_color_override("font_color", colour)

func text_at(path: Array) -> String:
	return TwoDtBuilder.text_of(control(path))

func control(path: Array) -> Control:
	return TwoDtBuilder.find_path(panel_root, path) if panel_root != null else null

# --- the chrome (CNIFMainFrame, as StallNetworkWindow) ---------------------------------------

func place_centred() -> void:
	var view := get_viewport_rect().size
	position = Vector2(maxi(0, (int(view.x) >> 1) - (int(size.x) >> 1)),
		maxi(0, (int(view.y) >> 1) - (int(size.y) >> 1)))

func _close_position() -> Vector2:
	return Vector2(size.x - MAINFRAME_CLOSE_INSET, MAINFRAME_CLOSE_Y)

func in_drag_strip(local: Vector2) -> bool:
	return Rect2(MAINFRAME_CAPTION_X, 0.0, size.x - MAINFRAME_STRIP_WIDTH_LESS,
		MAINFRAME_DRAG_HEIGHT).has_point(local)
