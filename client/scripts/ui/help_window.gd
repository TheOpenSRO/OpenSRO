extends Control
class_name HelpWindow

## The in-client Help window. The original client showed help and notices
## through an embedded Internet Explorer control (an ifhelp/web-board panel);
## Godot has no webview, so this renders our own bundled Markdown docs
## natively instead. It is grounded in the authored slot: the ESC System
## window's Help button (round 138) and the authored ifgameguide frame, which
## this reuses for the window chrome via UiBuilder.
##
## Inside (round 848, lane H: the native-GUI census; before, a Godot ItemList
## and RichTextLabel over dark ColorRects of this project's own): the
## document list in the layout's own menu (GDR_GUIDE_MENU, the CIFGGMenu hung
## left of the frame), one row a document drawn as the client's list rows
## draw themselves (com_bar01_ / com_bar01select_, UI_TODO rule 17; INFERRED
## for CIFGGMenu, whose own rows were not read); the document as the client's
## PML (PmlText, the CIFPML record GDR_GUIDE_DATA_PML on the guide's paper,
## in the record's FontColor and HAlign) from MdToPml; the record's
## CIFVerticalScroll GDR_GUIDE_DATA_SCL drawn as the quest detail draws its
## guide-art scroll (HudChat.ChatScroll with gd_scroll_up / _down / _button;
## the layout's own GDR_GUIDE_DATA_SCL_BG draws the line, INFERRED); and the
## authored frame's own Close. The start page's decoration (GDR_GUIDE_
## STARTPGDECO and its two text boxes) is hidden while a document is shown
## (OURS). The GM document's GM section is shown only to a GM (the doc marks
## it with sentinels).
##
## Everything not from the authored layout -- the doc list contents, the
## rendered text, the row captions' place -- is our own and disclosed.

const AUTHORED_LAYOUT := "resinfo\\ifgameguide.txt"

## The window's registry entry: GDR_GAMEGUIDE, a CIFGameGuide (a CIFMainFrame)
## in ginterface.txt's "GameGuide" section, 420x452 on `mframe_wnd_`, which
## CIFGameGuide::Create (0x765920) fills with ifgameguide.txt. Its caption is
## not used: the entry's Text is UIIT_STT_GAMEEVENTGUIDE under
## `#ifdef RENEWAL_NEWBIE_SUPPORT` and UIIT_STT_HELP otherwise, both keys are
## in the client, and which one this build defines is not read. The window
## shows this project's own documents, titled "Help".
const REGISTRY := {"name": "GDR_GAMEGUIDE", "caption": false}

## Sentinels that fence the GM-only part of a bundled doc; stripped for a
## non-GM before the Markdown is converted.
const GM_SECTION_OPEN := "<!-- gm-only -->"
const GM_SECTION_CLOSE := "<!-- /gm-only -->"

var _builder: UiBuilder
var _frame: HudWindow
## The document list (a Control of rows) and the selected row (-1: none).
var _list: Control
var _selected := -1
var _content: PmlText
var _scroll: HudChat.ChatScroll
var _docs: Array = []          # [{title, path}]
var _is_gm := false

## docs is an array of {"title": String, "path": String} (res:// paths).
func setup(builder: UiBuilder, docs: Array, is_gm: bool) -> bool:
	_builder = builder
	_docs = docs
	_is_gm = is_gm
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	set_anchors_preset(Control.PRESET_FULL_RECT)

	_frame = HudWindow.new()
	_frame.name = "HelpFrame"
	add_child(_frame)
	var framed := _frame.build(builder, AUTHORED_LAYOUT, Locale.t("help.title"), PackedStringArray(),
		PackedStringArray(), false, REGISTRY)
	_authored = framed
	if not framed:
		# The authored layout did not build (an operator's archive may lack
		# it); a plain sized frame still gives a working, legible Help window.
		_frame.queue_free()
		_frame = null
		_build_fallback_frame()
	else:
		_frame.centre()
	# The authored frame's X (CIFMainFrame's close button -> vslot_043,
	# CIFGameGuide 0x765680 -> 0x79b140(0)) closes the whole window: the frame
	# has already hidden itself, and the Help root must follow, or the next
	# open() would show an empty root over a hidden frame (round 858: "the
	# help menu will pop up once and then you can't bring it up again").
	_frame.closed.connect(close)

	_build_body()
	_populate_list()
	if not _docs.is_empty():
		_show_doc(0)
	hide()
	return true

## The window's own root Control (the authored frame, or the fallback panel).
func _root() -> Control:
	return _frame if _frame != null else self

func _build_fallback_frame() -> void:
	_frame = HudWindow.new()
	_frame.name = "HelpFrame"
	_frame.custom_minimum_size = Vector2(560, 460)
	_frame.size = Vector2(560, 460)
	var bg := ColorRect.new()
	bg.name = "Bg"
	bg.color = Color(0.09, 0.08, 0.07, 0.97)
	bg.set_anchors_preset(Control.PRESET_FULL_RECT)
	bg.mouse_filter = Control.MOUSE_FILTER_STOP
	_frame.add_child(bg)
	var title := Label.new()
	title.text = Locale.t("help.title")
	title.position = Vector2(HudWindow.TITLE_INSET, HudWindow.TITLE_TEXT_Y)
	_frame.add_child(title)
	# Round 848: the client's close button (CIFCloseButton's hardcoded art),
	# not a Godot Button reading "X".
	var close_def := UiLayoutParser.ControlDef.new()
	close_def.name = "Close"
	close_def.type = "CIFCloseButton"
	close_def.rect = Rect2i(int(_frame.size.x) - 26, 10, 16, 16)
	var close_btn := _builder.build_control(close_def) as BaseButton if _builder != null else null
	if close_btn != null:
		close_btn.pressed.connect(close)
		_frame.add_child(close_btn)
	add_child(_frame)
	_frame.centre()

## Row geometry of the document list (OURS: the list rows' bar is 24 tall,
## rule 18; the caption 8 in).
const ROW_H := 24.0
const ROW_TEXT_X := 8.0
## The content's record, scroll and the start page's parts (ifgameguide.txt).
const PML_RECORD := "GDR_GUIDE_DATA_PML"
const SCROLL_RECORD := "GDR_GUIDE_DATA_SCL"
const MENU_LAYOUT := "resinfo\\ifggmenu.txt"
const START_PAGE := ["GDR_GUIDE_STARTPGDECO", "GDR_GUIDE_STARTPGDECO_TEXT_1", "GDR_GUIDE_STARTPGDECO_TEXT_2"]

## Lays the document list and the content inside the frame: the list in the
## layout's menu (or a strip inside the frame without one), the content on
## the authored PML record (or a box inside the frame without one).
func _build_body() -> void:
	var frame := _root()
	var w: float = frame.size.x
	var h: float = frame.size.y
	var top := HudWindow.TITLE_BAR_HEIGHT
	var margin := 12.0
	var list_w := minf(150.0, w * 0.32)

	# The authored layout has a document menu of its own, GDR_GUIDE_MENU (the
	# CIFGGMenu frame the original lists its guide sections in, hung to the
	# LEFT of the main frame at x=-206). When it built, the list goes on its
	# tile (GDR_GUIDE_MENU_TILE_2's 22,46 168x322 in ifggmenu.txt, OURS: the
	# menu's own layout is not loaded) and the whole frame is left to the text.
	var list_rect := Rect2(Vector2(margin, top), Vector2(list_w, h - top - margin))
	var content_rect := Rect2(Vector2(margin + list_w + margin, top), Vector2(w - list_w - 3 * margin, h - top - margin))
	var menu: Control = null
	if _authored and _frame != null:
		menu = _frame.node("GDR_GUIDE_MENU") as Control
	if menu != null and menu.size.x > 40.0 and menu.size.y > 60.0:
		list_rect = Rect2(menu.position + Vector2(22.0, 46.0), Vector2(168.0, 322.0))
		# The menu's inside: ifggmenu.txt (its scroll manager's equip_window_
		# frame over the com_bg_tile_d / _b tiles) at the menu's origin
		# (INFERRED: CIFGGMenu's Create was not read; the file is the class's
		# by name). Without it the menu was see-through.
		var mlayout: UiLayoutParser.LayoutDef = _builder.load_layout(MENU_LAYOUT) if _builder != null else null
		var inside := _builder.build_section(mlayout, "Create") if mlayout != null else null
		if inside != null:
			inside.name = "GGMenuInside"
			inside.position = menu.position
			inside.mouse_filter = Control.MOUSE_FILTER_IGNORE
			frame.add_child(inside)
			UiBuilder.settle_authored_rects(inside)
		_build_tabs(frame, menu.position)
	_list = Control.new()
	_list.name = "DocList"
	_list.position = list_rect.position
	_list.size = list_rect.size
	_list.clip_contents = true
	_list.mouse_filter = Control.MOUSE_FILTER_PASS
	frame.add_child(_list)

	var host: Control = _frame.node(PML_RECORD) as Control if _authored and _frame != null else null
	if host != null:
		_content = PmlText.put_on(host, _builder, "")
		host.mouse_filter = Control.MOUSE_FILTER_PASS
	else:
		_content = PmlText.new()
		_content.name = "PmlText"
		_content.position = content_rect.position
		_content.size = content_rect.size
		frame.add_child(_content)
		_content.setup(_builder.font_at(0) if _builder != null else null, UiBuilder.FONT_SIZES[0], Color.WHITE)
	_content.mouse_filter = Control.MOUSE_FILTER_STOP
	_link_scroll()

## CIFGGMenu's three tabs, READ from its Create (CIFGGMenu::vslot_010,
## c:0x7685a0): after loading ifggmenu.txt (0x7685d9) it makes three children
## with the window factory 0xba20b0 (0x7686c9), class 0xee96c0
## (CIFSelectableArea, the same tab class as the stall window's), IDs 0x64 +
## i, at (i * 62 + 14, 12) 60 x 24 relative to the menu (0x76867a..0x7686c1:
## x = (i * 31) * 2 + 0xe, y 0xc, w 0x3c, h 0x18); font 0 (0xba5460(0));
## art `com_tab_on.ddj` / `com_tab_off.ddj` (0x768767 / 0x76878c, 0x64ce30);
## tab 0 selected (0x64cc30(1) at 0x7687c8, the others 0); captions
## UIIT_STT_GAMEGUIDE, UIIT_STT_GAMEEVENTGUIDE, UIIT_STT_QUESTGUIDE1
## (0x7687cd, 0x768813, 0x76884c; "Help", "Guide", "Quest" in the archive's
## English). A press on another tab (0x7688b0) moves the selection and
## refills the menu's list for it (0x768290). Without these the menu's top
## was see-through above its list (round 858: the user's "small box").
## The caption's colour and centring are the bag tabs' (INFERRED, white,
## centred both ways). What the lists hold is OURS: this project's documents
## under the first tab, above the game's own chapters. The second lists the
## guide's pages shown so far (round 1157, EventGuide), the third the quests
## around the character's level by place (round 1158, GameGuide).
const TAB_COUNT := 3
const TAB_ORIGIN := Vector2(14, 12)
const TAB_PITCH := 62.0
const TAB_SIZE := Vector2(60, 24)
const TAB_ON_DDJ := "interface\\ifcommon\\com_tab_on.ddj"
const TAB_OFF_DDJ := "interface\\ifcommon\\com_tab_off.ddj"
const TAB_KEYS := ["UIIT_STT_GAMEGUIDE", "UIIT_STT_GAMEEVENTGUIDE", "UIIT_STT_QUESTGUIDE1"]
const TAB_FALLBACK := ["Help", "Guide", "Quest"]
const TABS_NODE := "GGMenuTabs"

var _tabs: Control
var _tab := 0
## [selected, unselected] art (0x64ce30's two textures).
var _tab_art: Array = [null, null]

static func tab_rect(i: int) -> Rect2:
	return Rect2(TAB_ORIGIN + Vector2(TAB_PITCH * i, 0), TAB_SIZE)

func _build_tabs(frame: Control, origin: Vector2) -> void:
	_tab_art = [_builder.load_texture(TAB_ON_DDJ) if _builder != null else null,
		_builder.load_texture(TAB_OFF_DDJ) if _builder != null else null]
	_tabs = Control.new()
	_tabs.name = TABS_NODE
	_tabs.position = origin
	_tabs.mouse_filter = Control.MOUSE_FILTER_IGNORE
	frame.add_child(_tabs)
	for i in TAB_COUNT:
		var tab := TextureButton.new()
		tab.name = "Tab%d" % i
		tab.ignore_texture_size = true
		tab.stretch_mode = TextureButton.STRETCH_SCALE
		tab.focus_mode = Control.FOCUS_NONE
		# CIFSelectableArea acts on the press (0x64cb80, WM_LBUTTONDOWN).
		tab.action_mode = BaseButton.ACTION_MODE_BUTTON_PRESS
		var r := tab_rect(i)
		tab.position = r.position
		tab.size = r.size
		tab.custom_minimum_size = r.size
		tab.pressed.connect(select_tab.bind(i))
		var caption := Label.new()
		caption.name = "Text"
		var key: String = TAB_KEYS[i]
		var text := _builder.resolve_text(key) if _builder != null else key
		caption.text = TAB_FALLBACK[i] if text == "" or text == key else text
		caption.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		caption.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		caption.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		caption.mouse_filter = Control.MOUSE_FILTER_IGNORE
		if _builder != null and _builder.font_at(0) != null:
			caption.add_theme_font_override("font", _builder.font_at(0))
		caption.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
		tab.add_child(caption)
		_tabs.add_child(tab)
	_paint_tabs()

func _paint_tabs() -> void:
	if _tabs == null:
		return
	for i in _tabs.get_child_count():
		var tab := _tabs.get_child(i) as TextureButton
		if tab != null:
			tab.texture_normal = _tab_art[0] if i == _tab else _tab_art[1]

## Selects a menu tab (0x7688b0): its art on, the others off, the list
## refilled (see TAB_KEYS).
func select_tab(i: int) -> void:
	if i < 0 or i >= TAB_COUNT:
		return
	var changed := i != _tab
	_tab = i
	_paint_tabs()
	if changed and _list != null:
		_chapter = 0
		_page_scroll = 0
		_page = 0
		_selected = -1
		_populate_list()
		if _tab == 0 and not _docs.is_empty():
			_show_doc(0)
		elif _tab == GUIDE_TAB and guide != null and not guide.seen_pages().is_empty():
			show_page(guide.seen_pages()[0])
		else:
			_show_start()

## The selected menu tab.
func selected_tab() -> int:
	return _tab

## The record's CIFVerticalScroll, drawn as the quest detail's (QuestHud).
func _link_scroll() -> void:
	var bar: Control = _frame.node(SCROLL_RECORD) as Control if _authored and _frame != null else null
	if bar == null or _content == null:
		return
	var r: Rect2 = bar.get_meta(UiBuilder.AUTHORED_RECT_META, Rect2(bar.position, bar.size))
	_scroll = HudChat.ChatScroll.new()
	_scroll.name = "GuideScroll"
	if _builder != null:
		_scroll.up_texture = _builder.load_texture(QuestHud.SCROLL_UP_DDJ)
		_scroll.down_texture = _builder.load_texture(QuestHud.SCROLL_DOWN_DDJ)
		_scroll.thumb_texture = _builder.load_texture(QuestHud.SCROLL_THUMB_DDJ)
	_scroll.length = r.size.y
	_scroll.position = r.position - Vector2(0, HudChat.SCROLL_BUTTON.y)
	_scroll.size = Vector2(HudChat.SCROLL_BUTTON.x, HudChat.SCROLL_BUTTON.y * 3 + _scroll.length)
	_scroll.moved.connect(func(pos: int) -> void: _content.set_scroll(pos))
	_content.scrolled.connect(func(pos: int) -> void: _scroll.set_range(_content.max_scroll(), pos))
	bar.get_parent().add_child(_scroll)

func _populate_list() -> void:
	for c in _list.get_children():
		_list.remove_child(c)
		c.queue_free()
	_pages = Control.new()
	_pages.name = "Pages"
	_pages.mouse_filter = Control.MOUSE_FILTER_PASS
	_list.add_child(_pages)
	if not _list.gui_input.is_connected(_on_list_input):
		_list.gui_input.connect(_on_list_input)
	_fill_list()
	_scroll_pages(0)

## The rows of the tab shown, from the top.
func _fill_list() -> void:
	for c in _pages.get_children():
		_pages.remove_child(c)
		c.queue_free()
	_fill_y = 0.0
	match _tab:
		0:
			_add_doc_rows()
			if guide_chapters != null:
				_add_chapters(guide_chapters.help_chapters())
		GUIDE_TAB:
			_populate_guide()
		QUEST_TAB:
			if guide_chapters != null:
				_add_chapters(guide_chapters.quest_chapters())
	_pages.size = Vector2(PAGE_ROW.x, _fill_y)

func _add_doc_rows() -> void:
	for i in _docs.size():
		var row := TextureButton.new()
		row.name = "Doc%d" % i
		row.focus_mode = Control.FOCUS_NONE
		row.mouse_filter = Control.MOUSE_FILTER_PASS
		row.position = Vector2(0, ROW_H * i)
		row.size = Vector2(_list.size.x, ROW_H)
		var bars := Control.new()
		bars.name = "Bar"
		bars.mouse_filter = Control.MOUSE_FILTER_IGNORE
		bars.size = row.size
		row.add_child(bars)
		var cap := Label.new()
		cap.name = "ButtonLabel"
		cap.text = String(_docs[i].get("title", "?"))
		cap.mouse_filter = Control.MOUSE_FILTER_IGNORE
		cap.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		cap.position = Vector2(ROW_TEXT_X, 0)
		cap.size = Vector2(row.size.x - ROW_TEXT_X, ROW_H)
		if _builder != null and _builder.font_at(0) != null:
			cap.add_theme_font_override("font", _builder.font_at(0))
		cap.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
		row.add_child(cap)
		row.pressed.connect(_show_doc.bind(i))
		_pages.add_child(row)
		_fill_y += ROW_H
	_paint_rows()

## Each row's bar: the selected one com_bar01select_, the others com_bar01_.
func _paint_rows() -> void:
	if _pages == null:
		return
	for i in _pages.get_child_count():
		var bars := _pages.get_child(i).get_node_or_null("Bar") as Control
		if bars == null:
			continue
		for c in bars.get_children():
			bars.remove_child(c)
			c.queue_free()
		if _builder != null:
			_builder._add_row_bar_from(bars, UiBuilder.ROW_BAR_SELECTED_DDJ if i == _selected else UiBuilder.ROW_BAR_DDJ, bars.size)

# --- Round 1157: the guide's pages (the second tab) ---------------------------

const GUIDE_TAB := 1
## A page's row, READ c:0x768f20's caller and ifggsubslot.txt: 164 x 28 on
## gd_contents.ddj with the lamp at (33, 7) and the caption at (43, 9) 107 x 12;
## a page of the event guide's chapter (50000) on gd_contents_event.ddj with
## the lamp at x 8 and the caption at x 18, 132 wide. The lamp marks the row
## selected.
const PAGE_ROW := Vector2(164, 28)
const PAGE_CHAPTER := 50000
const PAGE_DDJ := "interface\\guide\\gd_contents.ddj"
const PAGE_EVENT_DDJ := "interface\\guide\\gd_contents_event.ddj"
const PAGE_LAMP_DDJ := "interface\\guide\\gd_contents_lamp.ddj"
## Where a page opened by itself puts the window (READ c:0x765c90). INFERRED:
## the menu hung left of the frame counts, or it would stand off the screen.
const PAGE_AT := Vector2(30, 80)

var guide: EventGuide
## Whether the character is European (EventGuide.EUROPE_TEXT).
var guide_europe := Callable()
var _page := 0
var _pages: Control
var _page_scroll := 0

func set_guide(g: EventGuide, europe: Callable) -> void:
	guide = g
	guide_europe = europe
	g.changed.connect(func() -> void:
		if _tab == GUIDE_TAB and _list != null:
			_populate_list())

func _populate_guide() -> void:
	if guide == null:
		return
	guide.load_texts(_builder.media_archive() if _builder != null else null)
	for page in guide.seen_pages():
		_add_page_row(page, guide.text_of(guide.caption_key(page)), guide.chapter_of(page) == PAGE_CHAPTER,
			Color.WHITE, show_page.bind(page))

func _add_page_row(page: int, caption: String, event: bool, colour: Color, on_press: Callable) -> void:
	var row := _row("Page%d" % page, PAGE_EVENT_DDJ if event else PAGE_DDJ, caption, Rect2(18 if event else 43, 9, 132 if event else 107, 12), colour)
	var lamp := TextureRect.new()
	lamp.name = "Lamp"
	lamp.position = Vector2(8 if event else 33, 7)
	lamp.size = Vector2(8, 16)
	lamp.mouse_filter = Control.MOUSE_FILTER_IGNORE
	lamp.visible = page == _page
	if _builder != null:
		lamp.texture = _builder.load_texture(PAGE_LAMP_DDJ)
	row.add_child(lamp)
	row.pressed.connect(on_press)

## One 164 x 28 row at the list's end, its caption on `where`.
func _row(node_name: String, art: String, caption: String, where: Rect2, colour: Color) -> TextureButton:
	var row := TextureButton.new()
	row.name = node_name
	row.focus_mode = Control.FOCUS_NONE
	row.mouse_filter = Control.MOUSE_FILTER_PASS
	row.ignore_texture_size = true
	row.stretch_mode = TextureButton.STRETCH_SCALE
	row.position = Vector2(0, _fill_y)
	row.size = PAGE_ROW
	if _builder != null:
		row.texture_normal = _builder.load_texture(art)
	var cap := Label.new()
	cap.name = "ButtonLabel"
	cap.text = caption
	cap.position = Vector2(where.position.x, 0)
	cap.size = Vector2(where.size.x, PAGE_ROW.y)
	cap.clip_text = true
	cap.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	cap.mouse_filter = Control.MOUSE_FILTER_IGNORE
	cap.add_theme_color_override("font_color", colour)
	if _builder != null and _builder.font_at(0) != null:
		cap.add_theme_font_override("font", _builder.font_at(0))
	cap.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	row.add_child(cap)
	_pages.add_child(row)
	_fill_y += PAGE_ROW.y
	return row

# --- Round 1158: the chapters (the Help and the Quest tab) --------------------

const QUEST_TAB := 2
## ifggmainslot.txt: the title at (28, 8) 131 x 12, the arrow's button at
## (4, 4) 24 x 24, on gd_index.ddj (READ c:0x765f30, c:0x765fc0).
const CHAPTER_DDJ := "interface\\guide\\gd_index.ddj"
const CHAPTER_OPEN_DDJ := "interface\\guide\\gd_index_button_open.ddj"
const CHAPTER_CLOSED_DDJ := "interface\\guide\\gd_index_button_close.ddj"
const CHAPTER_COLOR := Color8(239, 218, 164)
const QUEST_NAME := "GDR_GUIDE_QUEST_NAME_STA"
## The text's place on the Quest tab, below the quest's name, and on the
## others (READ c:0x765710).
const QUEST_TEXT := Rect2(54, 116, 290, 273)
const OTHER_TEXT := Rect2(53, 96, 290, 303)

var guide_chapters: GameGuide
var quest_tables: QuestTables
## () -> QuestTables: read when a chapter list is first shown.
var tables_from := Callable()
## () -> [level, active quests by id, finished quests by id].
var quest_state := Callable()
## The chapter open, 0 for none: one at a time (READ c:0x766fb0).
var _chapter := 0
var _fill_y := 0.0

func set_chapters(chapters: GameGuide, tables: Callable, state: Callable) -> void:
	guide_chapters = chapters
	tables_from = tables
	quest_state = state

func _words(key: String) -> String:
	var v := guide.text_of(key) if guide != null else ""
	if v == "" and quest_tables != null:
		v = quest_tables.resolve(key, " ")
	return v

func _add_chapters(chapters: Array) -> void:
	if quest_tables == null and tables_from.is_valid():
		quest_tables = tables_from.call()
	if guide != null:
		guide.load_texts(_builder.media_archive() if _builder != null else null)
	var state: Array = quest_state.call() if quest_state.is_valid() else [1, {}, {}]
	for ch: GameGuide.Slot in chapters:
		var open_now := ch.id == _chapter
		var row := _row("Chapter%d" % ch.id, CHAPTER_DDJ, _words(ch.caption), Rect2(28, 8, 131, 12), CHAPTER_COLOR)
		var arrow := TextureRect.new()
		arrow.name = "Arrow"
		arrow.position = Vector2(4, 4)
		arrow.size = Vector2(24, 24)
		arrow.mouse_filter = Control.MOUSE_FILTER_IGNORE
		if _builder != null:
			arrow.texture = _builder.load_texture(CHAPTER_OPEN_DDJ if open_now else CHAPTER_CLOSED_DDJ)
		row.add_child(arrow)
		row.pressed.connect(_press_chapter.bind(ch.id))
		if not open_now:
			continue
		for p: GameGuide.Slot in guide_chapters.pages_of(ch.id):
			var colour := Color.WHITE
			if _tab == QUEST_TAB:
				var q := quest_tables.by_code.get(p.quest) as QuestTables.Quest if quest_tables != null else null
				if q == null or not GameGuide.lists(q, state[0], state[1], state[2]):
					continue
				colour = GameGuide.color_of(q, state[0], state[2])
			_add_page_row(p.id, _words(p.caption), false, colour, _show_slot.bind(p))

## A chapter's row: its pages shown and every other chapter's hidden, or its
## own hidden again; the paper goes back to the start page (READ c:0x766fb0,
## c:0x765570).
func _press_chapter(id: int) -> void:
	_chapter = 0 if _chapter == id else id
	_page = 0
	_selected = -1
	_fill_list()
	_scroll_pages(0)
	_show_start()

func _show_slot(slot: GameGuide.Slot) -> void:
	_selected = -1
	_paint_rows()
	_light_page(slot.id)
	_place_text()
	_name_quest(_words(slot.caption) if _tab == QUEST_TAB else "")
	_content.set_markup(_words(slot.text))
	_shown_text()

func _light_page(page: int) -> void:
	_page = page
	if _pages == null or not is_instance_valid(_pages):
		return
	for row in _pages.get_children():
		var lamp := row.get_node_or_null("Lamp") as Control
		if lamp != null:
			lamp.visible = row.name == "Page%d" % page

func _show_start() -> void:
	_name_quest("")
	_content.set_markup("")
	if _scroll != null:
		_scroll.set_range(0, 0)
	_show_deco(true)

func _show_deco(on: bool) -> void:
	if _frame == null or not _authored:
		return
	for n in START_PAGE:
		var deco := _frame.node(n) as Control
		if deco != null:
			deco.visible = on

func _name_quest(text: String) -> void:
	var label := _frame.node(QUEST_NAME) as Label if _authored and _frame != null else null
	if label == null:
		return
	label.text = text
	# READ c:0x765880: text flag 2, the bold face.
	var bold := HudNotice.bold_file(_builder.font_at(0)) if _builder != null and _builder.font_at(0) != null else null
	if bold != null:
		label.add_theme_font_override("font", bold)

func _place_text() -> void:
	var host := _frame.node(PML_RECORD) as Control if _authored and _frame != null else null
	if host == null:
		return
	var r := QUEST_TEXT if _tab == QUEST_TAB else OTHER_TEXT
	host.position = r.position
	_content.size = r.size

## The list's bar, on the menu's right edge while the rows do not fit (OURS:
## its place and its art, the paper's; the original's scroll manager was not
## read). The wheel moves the list by a row.
var _list_bar: HudChat.ChatScroll = null

func _build_list_bar() -> void:
	_list_bar = HudChat.ChatScroll.new()
	_list_bar.name = "ListScroll"
	if _builder != null:
		_list_bar.up_texture = _builder.load_texture(QuestHud.SCROLL_UP_DDJ)
		_list_bar.down_texture = _builder.load_texture(QuestHud.SCROLL_DOWN_DDJ)
		_list_bar.thumb_texture = _builder.load_texture(QuestHud.SCROLL_THUMB_DDJ)
	_list_bar.length = _list.size.y - HudChat.SCROLL_BUTTON.y * 3
	_list_bar.position = _list.position + Vector2(_list.size.x - 3.0, 0)
	_list_bar.size = Vector2(HudChat.SCROLL_BUTTON.x, _list.size.y)
	_list_bar.moved.connect(func(pos: int) -> void: _scroll_pages(pos - _page_scroll))
	_list.get_parent().add_child(_list_bar)

func _on_list_input(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	if mb.button_index == MOUSE_BUTTON_WHEEL_UP:
		_scroll_pages(-1)
	elif mb.button_index == MOUSE_BUTTON_WHEEL_DOWN:
		_scroll_pages(1)

func _scroll_pages(by: int) -> void:
	if _pages == null or not is_instance_valid(_pages):
		return
	var most := maxi(0, ceili((_pages.size.y - _list.size.y) / PAGE_ROW.y))
	_page_scroll = clampi(_page_scroll + by, 0, most)
	_pages.position.y = -PAGE_ROW.y * _page_scroll
	if _list_bar == null:
		_build_list_bar()
	_list_bar.visible = most > 0
	_list_bar.set_range(most, _page_scroll)

## Shows a page's text, its row lit.
func show_page(page: int) -> void:
	if guide == null:
		return
	guide.load_texts(_builder.media_archive() if _builder != null else null)
	_light_page(page)
	_place_text()
	_name_quest("")
	_content.set_markup(guide.text_of(guide.text_key(page, guide_europe.is_valid() and guide_europe.call())))
	_shown_text()

## A page that is due (READ c:0x79e490): the window up on the Guide tab with
## the page's text.
func open_page(page: int) -> void:
	var was_open := is_open()
	open()
	if not was_open and _frame != null:
		var menu := _frame.node("GDR_GUIDE_MENU") as Control if _authored else null
		_frame.position = PAGE_AT + Vector2(maxf(0.0, -menu.position.x) if menu != null else 0.0, 0.0)
	select_tab(GUIDE_TAB)
	show_page(page)

func selected_page() -> int:
	return _page

func _show_doc(index: int) -> void:
	if index < 0 or index >= _docs.size():
		return
	_selected = index
	_light_page(0)
	_place_text()
	_name_quest("")
	_paint_rows()
	var path := String(_docs[index].get("path", ""))
	_content.set_markup(MdToPml.convert(_load_doc(path)))
	_shown_text()

func _shown_text() -> void:
	if _scroll != null:
		_scroll.set_range(_content.max_scroll(), 0)
	_show_deco(false)

## The selected document's index (-1: none).
func selected() -> int:
	return _selected

## A page in the language of the game, <name>.<code>.md beside the English one;
## the English one where there is none (round 1295).
static func page_path(path: String) -> String:
	var own := "%s.%s.md" % [path.trim_suffix(".md"), GameLanguage.code()]
	return own if FileAccess.file_exists(own) else path

## Reads a bundled doc, dropping the GM-only section for a non-GM.
func _load_doc(path: String) -> String:
	path = page_path(path)
	if not FileAccess.file_exists(path):
		return "# %s\n\n%s" % [Locale.t("help.not_found"), Locale.t("help.not_bundled", {"file": "`%s`" % path})]
	var text := FileAccess.get_file_as_string(path)
	if not _is_gm:
		text = _strip_gm_sections(text)
	return text

## Removes every GM_SECTION_OPEN..GM_SECTION_CLOSE span (inclusive).
static func _strip_gm_sections(text: String) -> String:
	while true:
		var start := text.find(GM_SECTION_OPEN)
		if start < 0:
			break
		var end := text.find(GM_SECTION_CLOSE, start)
		if end < 0:
			text = text.substr(0, start)
			break
		text = text.substr(0, start) + text.substr(end + GM_SECTION_CLOSE.length())
	return text

## Opens the window (the H key, System > Help, the console's /help). READ
## (c:0x79f690 -> 0x79b140(1)): the original makes GDR_GAMEGUIDE afresh on
## every open (0x8b5580 builds the "GameGuide" registry section, then the
## window is shown and handed to the helper 0x79a7e0: snd_window_open) and
## destroys it on every close (0x79b140(0): hidden, the helper, then
## 0x8b59f0). So each open starts as a new window does: the first tab, the
## first document at its top, the window at its place (here centred, OURS).
## This one is built once and hidden instead; an open of a shown window only
## raises it.
func open() -> void:
	var was_open := is_open()
	show()
	if _frame != null:
		_frame.show()
		if not was_open:
			_fresh()
		_frame.move_to_front()
	if not was_open:
		_sound(true)

## Closes the window: the X (vslot_043, CIFGameGuide 0x765680 -> 0x79b140(0)),
## the H key (0x79f690) and Escape (0x79d620, the guide after the System
## window, c:0x79d744) all end here. 0x79b140(0) hides it and runs the helper
## (snd_window_close).
func close() -> void:
	# The root's flag, not is_open(): the X has hidden the frame already.
	var was_open := visible
	if _frame != null:
		_frame.hide()
	hide()
	if was_open:
		_sound(false)

## Whether the window is on screen: the root and its frame both shown.
func is_open() -> bool:
	return visible and (_frame == null or _frame.visible)

## The H key (0x79f690): shown -> closed, else opened.
func toggle() -> void:
	if is_open():
		close()
	else:
		open()

## The state a newly made window starts in (see open): the first tab, the
## first document, scrolled to the top, centred.
func _fresh() -> void:
	_tab = 0
	_paint_tabs()
	_chapter = 0
	_page_scroll = 0
	_page = 0
	_populate_list()
	if not _docs.is_empty():
		_show_doc(0)
	if _frame != null:
		_frame.centre()

func _sound(shown: bool) -> void:
	var parent := get_parent() as CanvasItem
	UiSounds.window_toggled(shown, parent == null or parent.is_visible_in_tree(), "help window")

## Whether the authored ifgameguide frame built (false = the plain fallback).
func has_authored_frame() -> bool:
	return _authored

var _authored := false

func set_is_gm(is_gm: bool) -> void:
	if _is_gm == is_gm:
		return
	_is_gm = is_gm
	# Re-render the current doc so a newly-known GM sees the GM section.
	if _selected >= 0:
		_show_doc(_selected)
