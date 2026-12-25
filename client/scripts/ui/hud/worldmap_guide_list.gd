extends Control
class_name WorldmapGuideList

## Round 1097: the world map's guide (CNIFWorldMapGuide, c:0x6293c0; panel 11
## of worldmapguide.2dt): two tabs, AREA and MONSTER, over a list of headings
## that fold open to their rows. A row picked is the map's to show (picked).
##
## READ. The tabs: 56 x 24 at (20 + 60 i, 8), their words the hover help
## (0x6279a0, 0x653dc0). The list: 280 x 258
## at (10, 32), a row 248 x 28 every 30 px from (7, 8), eight in view
## (0x6290d0). A heading (0x629a10): gd_long_index_open, its words in
## 210 x 16 at (34, 6), 0xffefdaa4, and a 24 x 24 button at (3, 3) with
## "open" on the open one (0x629c10). A row (0x629c70):
## gd_long_contents_event, the words in the same place, and a lamp 8 x 16 at
## (34, 7) on the picked one. One heading is open at a time and opening
## another drops the pick (0x628850, 0x627670). The rows stand in the order
## column of the character's race (0x627ec0), the first of an equal number.
## A monster's row is "%s%d %s": UIIT_STT_LEVEL_LV, its level, its name, red
## from 7 levels above the character's, pink from 4, white from 0 and blue
## below (0x628360).
## INFERRED: the words are centred (the art has the lamp's hole where they
## would start).

const TAB_SIZE := Vector2(56, 24)
const LIST := Rect2(10, 32, 280, 258)
const ROW := Vector2(248, 28)
const ROW_STEP := 30.0
const MARGIN := Vector2(7, 8)
const ROWS_SHOWN := 8
const WORDS := Rect2(34, 6, 210, 16)
const BUTTON := Rect2(3, 3, 24, 24)
const LAMP := Rect2(34, 7, 8, 16)
const HEAD_ART := "interface\\guide\\gd_long_index_open.ddj"
const ROW_ART := "interface\\guide\\gd_long_contents_event.ddj"
const LAMP_ART := "interface\\guide\\gd_contents_lamp.ddj"
const OPEN_ART := "interface\\guide\\gd_index_button_open"
const CLOSE_ART := "interface\\guide\\gd_index_button_close"
const TABS := [["interface\\guide\\gd_area_tab", "UIIT_STT_FORT_MANAGER_TAXLIST_REGION"],
	["interface\\guide\\gd_monster_tab", "UIIT_STT_MONSTER"]]
const HEAD_COLOR := Color8(0xef, 0xda, 0xa4)
const RED := Color8(0xff, 0, 0)
const PINK := Color8(0xef, 0x82, 0x82)
const BLUE := Color8(0x80, 0xc0, 0xe5)

signal picked(row: WorldmapGuideReader.GuidePoint, monster: bool)

var guide: WorldmapGuideReader.ParsedGuide
var european := false
var level := 1
## (monster code) -> its level.
var level_of: Callable
## (text key) -> the words.
var words_of: Callable
var tab := 0
## The open heading's and the picked row's place in the shown list, -1 none.
var open_head := -1
var picked_row := -1
var rows: Array = []

var _builder: UiBuilder
var _tabs: Array[Control] = []
var _scroll: ScrollContainer
var _box: Control

static func level_color(monster: int, own: int) -> Color:
	if monster > own + 6:
		return RED
	if monster > own + 3:
		return PINK
	return Color.WHITE if monster >= own else BLUE

## The rows in service in the race's order; an equal number keeps the first.
static func ordered(from: Array, eu: bool) -> Array:
	var by := {}
	for r: WorldmapGuideReader.GuidePoint in from:
		var n := r.order_eu if eu else r.order_ch
		if r.service != 0 and not by.has(n):
			by[n] = r
	var keys := by.keys()
	keys.sort()
	return keys.map(func(k): return by[k])

func build(builder: UiBuilder) -> void:
	_builder = builder
	name = "GuideList"
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	for i in TABS.size():
		var b := TextureRect.new()
		b.name = "Tab%d" % i
		b.position = Vector2(20 + 60 * i, 8)
		b.size = TAB_SIZE
		b.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		b.mouse_filter = Control.MOUSE_FILTER_STOP
		b.gui_input.connect(func(e: InputEvent) -> void:
			if _pressed(e) and tab != i:
				show_tab(i))
		add_child(b)
		_tabs.append(b)
	_scroll = ScrollContainer.new()
	_scroll.name = "List"
	_scroll.position = LIST.position + MARGIN
	_scroll.size = Vector2(ROW.x, ROW_STEP * ROWS_SHOWN)
	_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	add_child(_scroll)
	_box = Control.new()
	_box.mouse_filter = Control.MOUSE_FILTER_PASS
	_scroll.add_child(_box)
	# 0x812420: the bar 16 wide at the right margin, 16 under the top one,
	# as long as the list less both margins and 48.
	var bar := Control.new()
	bar.name = "Bar"
	bar.size = Vector2(16, LIST.size.y - MARGIN.y * 2 - 48)
	bar.position = Vector2(LIST.end.x - MARGIN.x - 16, LIST.position.y + 3 + 16 + MARGIN.y)
	add_child(bar)
	OriginalScroll.attach_cif(_scroll, builder, bar, bar.size.y)

func show_tab(i: int) -> void:
	tab = i
	open_head = -1
	picked_row = -1
	rows = ordered(guide.monsters if i == 1 else guide.areas, european) if guide != null else []
	for t in _tabs.size():
		(_tabs[t] as TextureRect).texture = _builder.load_texture(TABS[t][0] + ("_on.ddj" if t == i else "_off.ddj"))
		_tabs[t].tooltip_text = _words(TABS[t][1])
	_lay_out()
	_scroll.scroll_vertical = 0

func press(at: int) -> void:
	var r: WorldmapGuideReader.GuidePoint = rows[at]
	if r.main:
		open_head = -1 if open_head == at else at
		picked_row = -1
		_lay_out()
	elif picked_row != at:
		picked_row = at
		_lay_out()
		picked.emit(r, tab == 1)

## The places in `rows` that show: every heading, and the open one's rows.
func shown() -> PackedInt32Array:
	var out := PackedInt32Array()
	var head := -1
	for i in rows.size():
		if rows[i].main:
			head = i
			out.append(i)
		elif head >= 0 and head == open_head:
			out.append(i)
	return out

func row_text(r: WorldmapGuideReader.GuidePoint) -> String:
	if tab == 0:
		return _words(r.text_key)
	if r.main:
		return _words("UIIT_STT_" + r.code)
	return "%s%d %s" % [_words("UIIT_STT_LEVEL_LV"), _level(r), _words("SN_" + r.code)]

func _level(r: WorldmapGuideReader.GuidePoint) -> int:
	return int(level_of.call(r.code)) if level_of.is_valid() else 0

func _words(key: String) -> String:
	return String(words_of.call(key)) if words_of.is_valid() else key

func _lay_out() -> void:
	for c in _box.get_children():
		_box.remove_child(c)
		c.queue_free()
	var y := 0.0
	for i in shown():
		var r: WorldmapGuideReader.GuidePoint = rows[i]
		var row := _picture(HEAD_ART if r.main else ROW_ART, Rect2(Vector2(0, y), ROW))
		row.name = "Row%d" % i
		row.mouse_filter = Control.MOUSE_FILTER_PASS
		var color := HEAD_COLOR if r.main else Color.WHITE
		if not r.main and tab == 1:
			color = level_color(_level(r), level)
		var words := _label(WORDS, color)
		words.text = row_text(r)
		row.add_child(words)
		if r.main:
			row.add_child(_picture((OPEN_ART if i == open_head else CLOSE_ART) + ".ddj", BUTTON))
		elif i == picked_row:
			row.add_child(_picture(LAMP_ART, LAMP))
		row.gui_input.connect(func(e: InputEvent) -> void:
			if _pressed(e):
				press.call_deferred(i))
		_box.add_child(row)
		y += ROW_STEP
	_box.custom_minimum_size = Vector2(ROW.x, y)

static func _pressed(e: InputEvent) -> bool:
	var b := e as InputEventMouseButton
	return b != null and b.button_index == MOUSE_BUTTON_LEFT and not b.pressed

func _picture(art: String, r: Rect2) -> TextureRect:
	var t := TextureRect.new()
	t.texture = _builder.load_texture(art)
	t.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	t.position = r.position
	t.size = r.size
	t.mouse_filter = Control.MOUSE_FILTER_IGNORE
	return t

func _label(r: Rect2, color: Color) -> Label:
	var l := Label.new()
	l.position = r.position
	l.size = r.size
	l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	l.clip_text = true
	l.mouse_filter = Control.MOUSE_FILTER_IGNORE
	l.add_theme_font_override("font", _builder.font_at(0))
	l.add_theme_font_size_override("font_size", 12)
	l.add_theme_color_override("font_color", color)
	return l
