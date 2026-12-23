extends HudWindow
class_name OpenMarketAlarm

## Round 1046: the consignment market's notice window, `CNIFOpenMarketAlramWnd`
## (197), `res_ui\open_market_2.2dt`, 339 x 331; READ from sro_client.exe unless
## marked (docs/protocol/open_market.md §6). Its icon opens it while a ticket
## runs.
##
## Ten lines: three headers -- on sale, sold, expired, each "name (count /
## places)" with a + / - button -- and under the one that is open its items,
## "- name" and the minutes left; the expired ones red. Seven items at a time,
## the scroll moves them (c:0x5d19c0, 0x5d39f0). One section is open at most
## (c:0x5f6070).

const FILE_2DT := "res_ui\\open_market_2.2dt"
const FIRST_LINE := 30
const LINES := 10
const ITEMS := 7
const SCROLL := 80
const LIST := 257
const CAPTION := 21
const MINUTES := 41
const TOGGLE := 58
const HEADERS := ["UIIT_STT_OPEN_MARKET_ANNOUNCING_UI_TRADE_ENTER", "UIIT_STT_OPEN_MARKET_ANNOUNCING_UI_TRADE_FINISH",
	"UIIT_STT_OPEN_MARKET_ANNOUNCING_UI_DELETE_WAIT"]
const OPEN_BASE := "interface\\guild\\gil_friend_grop_open"
const CLOSE_BASE := "interface\\guild\\gil_friend_grop_close"
const RED := Color8(0xff, 0x4a, 0x4a)

var _twodt: TwoDtBuilder
var scroll: VScroll2dt
## The open section, -1 none.
var section := -1
## Entries by section, and the places the headers show.
var lists: Array = [[], [], []]
var places := OpenMarketNet.ROWS
var item_name := Callable()
var now := Callable()
var _heads: Array[int] = []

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
	var root_text := panel_root.get_node_or_null(TwoDtBuilder.TEXT_NODE)
	if root_text != null:
		root_text.queue_free()
	_add_title_bar(_builder.resolve_text(file.root().text_id))
	scroll = VScroll2dt.build_on(control([SCROLL]), _builder, control([LIST]))
	if scroll != null:
		scroll.changed.connect(func(_l: int) -> void: draw())
	for i in LINES:
		var b := control([FIRST_LINE + i, TOGGLE]) as BaseButton
		if b != null:
			b.pressed.connect(press_toggle.bind(i))
	_settle()
	return true

func set_entries(mine: Array, page_places: int) -> void:
	places = page_places
	lists = [[], [], []]
	for e in mine:
		var s := (e as OpenMarketNet.Entry).status
		if s >= 0 and s < lists.size():
			lists[s].append(e)
	_set_range()
	draw()

func _set_range() -> void:
	if scroll != null:
		scroll.set_max_line(lists[section].size() - ITEMS if section >= 0 else 0)

func press_toggle(line: int) -> void:
	var s: int = _heads[line] if line < _heads.size() else -1
	if s < 0:
		return
	section = -1 if s == section else s
	if scroll != null:
		scroll.scroll_to(0)
	_set_range()
	draw()

func draw() -> void:
	_heads = []
	var first := scroll.line if scroll != null else 0
	for s in lists.size():
		_line_head(s)
		if s == section:
			for e in lists[s].slice(first, first + ITEMS):
				_line_item(s, e)
	while _heads.size() < LINES:
		_line("", "", -1)

func _line_head(s: int) -> void:
	_line("%s (%d/%d)" % [_builder.resolve_text(HEADERS[s]), lists[s].size(), places], "", s)

func _line_item(s: int, e: OpenMarketNet.Entry) -> void:
	_line("- %s" % (item_name.call(e.ref) if item_name.is_valid() else str(e.ref)),
		"%d %s" % [e.minutes_left(int(now.call()) if now.is_valid() else 0), _builder.resolve_text("UIIT_STT_QUEST_MINUTE")],
		-1, RED if s == OpenMarketNet.EXPIRED else Color.WHITE)

func _line(caption: String, minutes: String, head: int, colour: Color = Color.WHITE) -> void:
	var id := FIRST_LINE + _heads.size()
	if _heads.size() >= LINES:
		return
	_heads.append(head)
	for pair in [[CAPTION, caption], [MINUTES, minutes]]:
		var c := control([id, int(pair[0])])
		if c == null:
			continue
		var l := _twodt.set_text(c, pair[1])
		if l != null:
			l.add_theme_color_override("font_color", colour)
	var b := control([id, TOGGLE]) as TextureButton
	if b == null:
		return
	b.visible = head >= 0
	if head >= 0:
		var base := CLOSE_BASE if head == section else OPEN_BASE
		b.texture_normal = _builder.load_texture(base + ".ddj")
		b.texture_hover = _builder.load_texture(base + "_focus.ddj")
		b.texture_pressed = _builder.load_texture(base + "_press.ddj")

func line_text(i: int, id: int = CAPTION) -> String:
	return TwoDtBuilder.text_of(control([FIRST_LINE + i, id]))

func control(path: Array) -> Control:
	return TwoDtBuilder.find_path(panel_root, path) if panel_root != null else null

func place_centred() -> void:
	position = ((get_viewport_rect().size - size) / 2.0).round()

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
