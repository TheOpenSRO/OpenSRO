extends HudWindow
class_name ServerWindow

## Round 949 (OURS): a window the server puts up for a tool (the UI hook,
## UiHookNet; docs/protocol/ui_hook.md), and the hook's menu. The original
## has nothing like it. The tool sends a plain document -- a title and
## blocks: text, a table (rows can be pickable), a list (pick one), a
## single-line input, a row of buttons, tabs (one level) -- and the client
## draws it with its own window parts, the way the Macro window is made
## (BotWindow, round 912):
##
## - the frame is the System window's registry entry (GDR_SYSTEM) with
##   CIFMainFrame's caption, drag strip and close button (HudWindow), and
##   inside it ifsystemwnd.txt's inner frame and tile at that window's place;
## - the buttons are the message boxes' 76x24 button (MsgBoxSimple), the
##   inputs the client's text edit (CifEdit) on the message boxes' black
##   square (MsgBoxTaxModify), the tabs the skill window's com_tab art
##   (MacroParts), the scroll bars the chat's (HudChat.ChatScroll);
## - the text is the client's UI face at its index-0 size.
##
## **The mark.** Under the title, always, a line the client draws itself and
## no document can change or hide: "From the server. The game never asks
## for your password." A tool cannot make a window look like the game's own
## login or ask for a password: there is no password input, nothing is
## drawn from the document but plain text, and the line is there.
##
## A second document for the same window replaces it in place: it keeps its
## place on screen, its tab (by the tab's label, else its index), what the
## player typed in an input of the same id (unless the document gives the
## input a value), the rows picked (when still there) and where each list
## was scrolled to. Tables and lists draw only the rows in view (ten), so a
## 200-row table costs ten rows of labels.
##
## Sizes are OURS: 460 wide, as tall as the document needs up to 510 (the
## least view, 800x600, holds it); past that the window's body scrolls.

## A button was pressed: its id, the window's inputs (id -> text) and its
## picked rows (id -> row from 0).
signal pressed_button(button: String, inputs: Dictionary, picks: Dictionary)
## Menu mode: an entry was picked.
signal picked_entry(entry: String)

const NODE_PREFIX := "Window_server_"
const MENU_NODE := "Window_server_menu"
const WIDTH := 460.0
const MENU_WIDTH := 400.0
const MAX_HEIGHT := 510.0
const MIN_HEIGHT := 140.0
const FRAME_INSET := Vector2(17, 45)
const FRAME_BOTTOM := 16.0
const TILE_UNDER := 8.0
const TEXT_X := 41.0
const MARK_Y := 58.0
const BOTTOM_PAD := 30.0
const GAP := 8.0
const LINE_H := 14.0
const ROW_H := 16.0
const VISIBLE_ROWS := 10
const SCROLL_W := 16.0
const FIELD_H := 24.0
const BUTTON_GAP := 8.0
const TAB_SIZE := Vector2(60, 24)
const TAB_GAP := 2.0
const MENU_ROW := 34.0
const MAX_TABS := 6
const MAX_BUTTONS := 8
const MAX_ROWS := 200
const MAX_COLUMNS := 8
const MAX_INPUT := 64

const MARK_NODE := "ServerMark"
const MARK_TEXT := "From the server. The game never asks for your password."
const MARK_COLOUR := Color(1.0, 0.82, 0.35)
const HEAD_COLOUR := Color(0.93, 0.87, 0.70)
## The client's edit mark colour (CifEdit.MARK_COLOUR's), behind a picked row.
const PICK_COLOUR := Color(0.231, 0.271, 0.478, 0.95)

## A table or list on screen: its rows and the ten labels rows that show them.
class Grid:
	var key := ""
	## The pick's id; "" when the rows cannot be picked.
	var id := ""
	var rows: Array = []
	var cols := 1
	var first := 0
	var cells: Array = []
	var marks: Array = []
	var scroll: HudChat.ChatScroll = null

var window_id := ""
var doc: Dictionary = {}
var menu_mode := false
var _sec: UiLayoutParser.SectionDef = null
var _small_model: UiLayoutParser.ControlDef = null
var _fsec: UiLayoutParser.SectionDef = null
var _body: Control = null
var _content: Control = null
var _page_scroll: HudChat.ChatScroll = null
var _content_h := 0.0
var _view_h := 0.0
var _tab := 0
var _tab_labels: Array[String] = []
var _tab_buttons: Array[BaseButton] = []
var _pages: Array[Control] = []
var _inputs := {}
var _picks := {}
var _grids := {}
var _table_n := 0

## Builds the window `id` from `the_doc`; `keep` is what the player left in
## it before (view()), {} for a new one. False, having built nothing usable,
## when the archive has no System window to take the parts from.
func build_server(builder: UiBuilder, id: String, the_doc: Dictionary, keep: Dictionary = {}) -> bool:
	window_id = id
	name = NODE_PREFIX + id
	if not _chrome(builder, WIDTH, String(the_doc.get("title", ""))):
		return false
	doc = the_doc
	_rebuild(keep)
	_restore_place(keep)
	return true

## Builds the hook's menu window: one System button per entry, two columns.
func build_menu(builder: UiBuilder, entries: Array) -> bool:
	menu_mode = true
	name = MENU_NODE
	if not _chrome(builder, MENU_WIDTH, "Menu"):
		return false
	set_entries(entries)
	return true

func _chrome(builder: UiBuilder, width: float, title: String) -> bool:
	_builder = builder
	if builder == null:
		return false
	var reg := builder.window_def(BotWindow.MODEL_REGISTRY)
	var layout := builder.load_layout(BotWindow.MODEL_LAYOUT)
	_sec = layout.get_section("Create") if layout != null else null
	if reg == null or not UiBuilder.is_slice_base(reg.ddj) or _sec == null:
		return false
	for part in [BotWindow.MODEL_FRAME, BotWindow.MODEL_TILE, BotWindow.MODEL_BUTTON]:
		if not _sec.control_by_name.has(part):
			return false
	var small := builder.load_layout(BotWindow.SMALL_LAYOUT)
	var ssec: UiLayoutParser.SectionDef = small.get_section(BotWindow.SMALL_SECTION) if small != null else null
	if ssec == null or not ssec.control_by_name.has(BotWindow.SMALL_BUTTON):
		return false
	_small_model = ssec.control_by_name[BotWindow.SMALL_BUTTON]
	_fsec = small.get_section(BotWindow.FIELD_SECTION)
	if _fsec != null and not (_fsec.control_by_name.has(BotWindow.FIELD_TILE) and _fsec.control_by_name.has(BotWindow.FIELD_FRAME)):
		_fsec = null
	custom_minimum_size = Vector2(width, MIN_HEIGHT)
	size = custom_minimum_size
	_add_registry_frame(reg)
	panel_root = Control.new()
	panel_root.name = "ServerPanel"
	panel_root.size = size
	panel_root.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(panel_root)
	_add_title_bar(_plain(title, 48))
	return true

## A second document for this window: replaced in place.
func apply(the_doc: Dictionary) -> void:
	var keep := view()
	doc = the_doc
	set_title(_plain(String(doc.get("title", "")), 48))
	_rebuild(keep)

## What the player left in the window: where it stands, its tab, its typed
## text, its picked rows and where its lists are scrolled.
func view() -> Dictionary:
	var typed := {}
	for id in _inputs:
		typed[id] = (_inputs[id] as LineEdit).text
	var firsts := {}
	for k in _grids:
		firsts[k] = (_grids[k] as Grid).first
	return {"pos": position, "tab": _tab, "tab_label": _tab_labels[_tab] if _tab < _tab_labels.size() else "",
		"inputs": typed, "picks": _picks.duplicate(), "firsts": firsts,
		"page": _page_scroll.pos if _page_scroll != null else 0}

func _restore_place(keep: Dictionary) -> void:
	if keep.get("pos") is Vector2:
		position = keep["pos"]

# --- the body -------------------------------------------------------------------------

func _rebuild(keep: Dictionary) -> void:
	if _body != null:
		panel_root.remove_child(_body)
		_body.queue_free()
	_body = null
	_page_scroll = null
	_inputs.clear()
	_grids.clear()
	_pages.clear()
	_tab_buttons.clear()
	_tab_labels.clear()
	_picks = {}
	_table_n = 0
	var width := size.x
	var w := width - TEXT_X * 2.0
	var mark_h := maxf(_text_height(MARK_TEXT, w), LINE_H)
	var content_y := MARK_Y + mark_h + 8.0
	var avail := MAX_HEIGHT - content_y - BOTTOM_PAD
	var content := _new_content(w)
	var h := _lay(content, w, keep)
	var scrolled := false
	if h > avail:
		content.free()
		_inputs.clear()
		_grids.clear()
		_pages.clear()
		_tab_buttons.clear()
		_tab_labels.clear()
		_picks = {}
		_table_n = 0
		content = _new_content(w - SCROLL_W - 4.0)
		h = _lay(content, w - SCROLL_W - 4.0, keep)
		scrolled = true
	_content_h = h
	_view_h = minf(h, avail)
	var height := maxf(content_y + _view_h + BOTTOM_PAD, MIN_HEIGHT)
	if not is_equal_approx(height, size.y):
		set_registry_size(Vector2(width, height))
		panel_root.size = size
	_body = Control.new()
	_body.name = "ServerBody"
	_body.size = size
	_body.mouse_filter = Control.MOUSE_FILTER_IGNORE
	panel_root.add_child(_body)
	_part(_body, _sec, BotWindow.MODEL_TILE, "ServerTile", Rect2i(int(FRAME_INSET.x + TILE_UNDER), int(FRAME_INSET.y + TILE_UNDER),
		int(width - (FRAME_INSET.x + TILE_UNDER) * 2.0), int(height - FRAME_INSET.y - FRAME_BOTTOM - TILE_UNDER * 2.0)))
	_part(_body, _sec, BotWindow.MODEL_FRAME, "ServerFrame", Rect2i(int(FRAME_INSET.x), int(FRAME_INSET.y),
		int(width - FRAME_INSET.x * 2.0), int(height - FRAME_INSET.y - FRAME_BOTTOM)))
	var mark := _label(MARK_NODE, Rect2(TEXT_X, MARK_Y, w, mark_h))
	mark.text = MARK_TEXT
	mark.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	mark.clip_text = false
	mark.add_theme_color_override("font_color", MARK_COLOUR)
	_body.add_child(mark)
	var clip := Control.new()
	clip.name = "ServerView"
	clip.position = Vector2(TEXT_X, content_y)
	clip.size = Vector2(w, _view_h)
	clip.clip_contents = true
	clip.mouse_filter = Control.MOUSE_FILTER_PASS
	_body.add_child(clip)
	clip.add_child(content)
	_content = content
	if scrolled:
		_page_scroll = _new_scroll("ServerPageScroll", Vector2(TEXT_X + w - SCROLL_W, content_y), _view_h)
		_page_scroll.set_range(int(ceilf((_content_h - _view_h) / LINE_H)), clampi(int(keep.get("page", 0)), 0, int(ceilf((_content_h - _view_h) / LINE_H))))
		_page_scroll.moved.connect(func(p: int) -> void: _scroll_page_to(p))
		_body.add_child(_page_scroll)
		clip.gui_input.connect(func(ev: InputEvent) -> void: _wheel_page(ev))
		_scroll_page_to(_page_scroll.pos)
	for g in _grids.values():
		_fill(g)
	_settle()

func _new_content(w: float) -> Control:
	var c := Control.new()
	c.name = "ServerContent"
	c.size = Vector2(w, 0)
	c.mouse_filter = Control.MOUSE_FILTER_IGNORE
	return c

## Lays the document (or the menu) into `content`; its height.
func _lay(content: Control, w: float, keep: Dictionary) -> float:
	var h := _lay_menu(content, w) if menu_mode else _lay_blocks(content, doc.get("blocks", []), w, keep, false)
	content.size = Vector2(w, h)
	return h

func _scroll_page_to(p: int) -> void:
	if _content != null:
		_content.position.y = -minf(float(p) * LINE_H, maxf(_content_h - _view_h, 0.0))

func _wheel_page(ev: InputEvent) -> void:
	var mb := ev as InputEventMouseButton
	if mb == null or not mb.pressed or _page_scroll == null:
		return
	if mb.button_index == MOUSE_BUTTON_WHEEL_UP or mb.button_index == MOUSE_BUTTON_WHEEL_DOWN:
		var d := -3 if mb.button_index == MOUSE_BUTTON_WHEEL_UP else 3
		_page_scroll.set_range(_page_scroll.maximum, clampi(_page_scroll.pos + d, 0, _page_scroll.maximum))
		_scroll_page_to(_page_scroll.pos)
		accept_event()

func _lay_blocks(parent: Control, blocks, w: float, keep: Dictionary, in_tab: bool) -> float:
	if not (blocks is Array):
		return 0.0
	var y := 0.0
	var any := false
	for b in blocks:
		if not (b is Dictionary):
			continue
		var h := _lay_block(parent, b, y, w, keep, in_tab)
		if h <= 0.0:
			continue
		y += h + GAP
		any = true
	return y - GAP if any else 0.0

func _lay_block(parent: Control, b: Dictionary, y: float, w: float, keep: Dictionary, in_tab: bool) -> float:
	match String(b.get("kind", "")):
		"text":
			var text := _plain(String(b.get("text", "")), 2000, true)
			var h := maxf(_text_height(text, w), LINE_H)
			var l := _label("ServerText%d" % parent.get_child_count(), Rect2(0, y, w, h + 2.0))
			l.text = text
			l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
			l.clip_text = false
			parent.add_child(l)
			return h
		"table":
			var pick := bool(b.get("pick", false))
			var key := String(b.get("id", "")) if pick else "table%d" % _table_n
			_table_n += 1
			return _lay_grid(parent, key, String(b.get("id", "")) if pick else "", _array(b.get("columns")), _array(b.get("rows")), true, y, w, keep)
		"list":
			var rows: Array = []
			for it in _array(b.get("items")).slice(0, MAX_ROWS):
				rows.append([it])
			var id := String(b.get("id", ""))
			return _lay_grid(parent, id, id, [""], rows, false, y, w, keep)
		"input":
			return _lay_input(parent, b, y, w, keep)
		"buttons":
			return _lay_buttons(parent, _array(b.get("buttons")), y, w)
		"tabs":
			if in_tab or not _tab_labels.is_empty():
				return 0.0
			return _lay_tabs(parent, _array(b.get("tabs")), y, w, keep)
	return 0.0

func _lay_tabs(parent: Control, tabs: Array, y: float, w: float, keep: Dictionary) -> float:
	tabs = tabs.filter(func(t) -> bool: return t is Dictionary).slice(0, MAX_TABS)
	if tabs.is_empty():
		return 0.0
	for t in tabs:
		_tab_labels.append(_plain(String(t.get("label", "")), 32))
	var at := _tab_labels.find(String(keep.get("tab_label", "")))
	if at < 0:
		at = clampi(int(keep.get("tab", 0)), 0, tabs.size() - 1)
	_tab = at
	var on_tex := _builder.load_texture(MacroParts.TAB_ON)
	var off_tex := _builder.load_texture(MacroParts.TAB_OFF)
	for i in tabs.size():
		var b := TextureButton.new()
		b.name = "ServerTab%d" % i
		b.ignore_texture_size = true
		b.stretch_mode = TextureButton.STRETCH_SCALE
		b.focus_mode = Control.FOCUS_NONE
		b.position = Vector2((TAB_SIZE.x + TAB_GAP) * i, y)
		b.size = TAB_SIZE
		b.set_meta("tab_on", on_tex)
		b.set_meta("tab_off", off_tex)
		var l := _label("Title", Rect2(Vector2.ZERO, TAB_SIZE))
		l.text = _tab_labels[i]
		l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		b.add_child(l)
		MacroParts.set_tab(b, i == _tab)
		var which := i
		b.pressed.connect(func() -> void: show_tab(which))
		parent.add_child(b)
		_tab_buttons.append(b)
	var page_y := y + TAB_SIZE.y + 6.0
	var page_h := 0.0
	for i in tabs.size():
		var page := Control.new()
		page.name = "ServerPage%d" % i
		page.position = Vector2(0, page_y)
		page.size = Vector2(w, 0)
		page.mouse_filter = Control.MOUSE_FILTER_IGNORE
		parent.add_child(page)
		var h := _lay_blocks(page, tabs[i].get("blocks", []), w, keep, true)
		page.size.y = h
		page.visible = i == _tab
		_pages.append(page)
		page_h = maxf(page_h, h)
	return TAB_SIZE.y + 6.0 + page_h

## Shows the tab `i` (from 0).
func show_tab(i: int) -> void:
	if i < 0 or i >= _pages.size():
		return
	_tab = i
	for j in _pages.size():
		_pages[j].visible = j == i
		MacroParts.set_tab(_tab_buttons[j], j == i)

func current_tab() -> int:
	return _tab

func _lay_input(parent: Control, b: Dictionary, y: float, w: float, keep: Dictionary) -> float:
	var id := String(b.get("id", ""))
	if id == "" or _inputs.has(id):
		return 0.0
	var caption := _plain(String(b.get("label", "")), 32)
	var lw := 0.0
	if caption != "":
		lw = minf(_text_width(caption) + 10.0, 140.0)
		var l := _label("ServerInputLabel_" + id, Rect2(0, y + floorf((FIELD_H - LINE_H) / 2.0), lw - 6.0, LINE_H + 2.0))
		l.text = caption
		parent.add_child(l)
	var field := Rect2(lw, y, w - lw, FIELD_H)
	if _fsec != null:
		_part(parent, _fsec, BotWindow.FIELD_TILE, "ServerInputTile_" + id, Rect2i(field))
		_part(parent, _fsec, BotWindow.FIELD_FRAME, "ServerInputFrame_" + id, Rect2i(field))
	var e := CifEdit.new()
	e.name = "ServerInput_" + id
	var line := Rect2(field.position + Vector2(4, floorf((field.size.y - MacroParts.EDIT_H) / 2.0)), Vector2(field.size.x - 8.0, MacroParts.EDIT_H))
	e.position = line.position
	e.size = line.size
	CifEdit.style(e, Color.WHITE)
	var font := _builder.font_at(0)
	if font != null:
		e.add_theme_font_override("font", font)
	e.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	e.max_length = clampi(int(b.get("max", MAX_INPUT)), 1, MAX_INPUT)
	var typed: Dictionary = keep.get("inputs", {})
	if b.has("value"):
		e.text = _plain(String(b["value"]), e.max_length)
	elif typed.has(id):
		e.text = String(typed[id])
	e.gui_input.connect(func(ev: InputEvent) -> void:
		var key := ev as InputEventKey
		if key != null and key.pressed and key.keycode == KEY_ESCAPE:
			e.release_focus()
			e.accept_event())
	parent.add_child(e)
	_inputs[id] = e
	return FIELD_H

func _lay_buttons(parent: Control, list: Array, y: float, w: float) -> float:
	list = list.filter(func(x) -> bool: return x is Dictionary and String(x.get("id", "")) != "").slice(0, MAX_BUTTONS)
	if list.is_empty():
		return 0.0
	var size_b := BotWindow.SMALL_BUTTON_SIZE
	var per_row := maxi(1, int(floorf((w + BUTTON_GAP) / (size_b.x + BUTTON_GAP))))
	for i in list.size():
		var id := String(list[i]["id"])
		var at := Vector2((size_b.x + BUTTON_GAP) * (i % per_row), y + (size_b.y + BUTTON_GAP) * (i / per_row))
		var b := _small(parent, "ServerButton_" + id, _plain(String(list[i].get("label", "")), 32), at)
		if b != null:
			b.pressed.connect(func() -> void: press(id))
	var rows := int(ceilf(float(list.size()) / float(per_row)))
	return rows * size_b.y + (rows - 1) * BUTTON_GAP

## A button of the window pressed (the player's click, or a test's).
func press(button: String) -> void:
	var inputs := {}
	for id in _inputs:
		inputs[id] = (_inputs[id] as LineEdit).text
	var picks := {}
	for id in _picks:
		if int(_picks[id]) >= 0:
			picks[id] = int(_picks[id])
	pressed_button.emit(button, inputs, picks)

# --- tables and lists ---------------------------------------------------------------

func _lay_grid(parent: Control, key: String, pick_id: String, columns: Array, rows: Array, header: bool, y: float, w: float, keep: Dictionary) -> float:
	if key == "" or _grids.has(key):
		return 0.0
	var g := Grid.new()
	g.key = key
	g.id = pick_id
	g.cols = clampi(columns.size(), 1, MAX_COLUMNS)
	g.rows = rows.slice(0, MAX_ROWS)
	var shown := mini(g.rows.size(), VISIBLE_ROWS)
	var scrolled := g.rows.size() > VISIBLE_ROWS
	var inner := w - (SCROLL_W + 4.0 if scrolled else 0.0)
	var cw := floorf(inner / float(g.cols))
	var top := 0.0
	var box := Control.new()
	box.name = "ServerGrid_" + key
	box.position = Vector2(0, y)
	box.mouse_filter = Control.MOUSE_FILTER_PASS
	parent.add_child(box)
	if header:
		for c in g.cols:
			var h := _label("Head%d" % c, Rect2(cw * c, 0, cw - 4.0, LINE_H + 2.0))
			h.text = _plain(str(columns[c]), 32)
			h.add_theme_color_override("font_color", HEAD_COLOUR)
			box.add_child(h)
		top = ROW_H + 2.0
	for i in shown:
		var row := Control.new()
		row.name = "ServerRow_%s_%d" % [key, i]
		row.position = Vector2(0, top + ROW_H * i)
		row.size = Vector2(inner, ROW_H)
		row.mouse_filter = Control.MOUSE_FILTER_STOP if pick_id != "" else Control.MOUSE_FILTER_PASS
		var mark := ColorRect.new()
		mark.name = "Mark"
		mark.color = PICK_COLOUR
		mark.size = row.size
		mark.mouse_filter = Control.MOUSE_FILTER_IGNORE
		mark.visible = false
		row.add_child(mark)
		var cells: Array = []
		for c in g.cols:
			var l := _label("Cell%d" % c, Rect2(cw * c + 2.0, 1, cw - 4.0, ROW_H - 1.0))
			row.add_child(l)
			cells.append(l)
		g.cells.append(cells)
		g.marks.append(mark)
		var at := i
		row.gui_input.connect(func(ev: InputEvent) -> void: _row_input(g, at, ev))
		box.add_child(row)
	var body_h := ROW_H * maxi(shown, 1)
	box.size = Vector2(w, top + body_h)
	var firsts: Dictionary = keep.get("firsts", {})
	g.first = clampi(int(firsts.get(key, 0)), 0, maxi(g.rows.size() - VISIBLE_ROWS, 0))
	if scrolled:
		g.scroll = _new_scroll("Scroll", Vector2(w - SCROLL_W, top), body_h)
		g.scroll.set_range(g.rows.size() - VISIBLE_ROWS, g.first)
		g.scroll.moved.connect(func(p: int) -> void:
			g.first = p
			_fill(g))
		box.add_child(g.scroll)
	box.gui_input.connect(func(ev: InputEvent) -> void: _grid_wheel(g, ev))
	if pick_id != "":
		var kept: Dictionary = keep.get("picks", {})
		var row_at := int(kept.get(pick_id, -1))
		_picks[pick_id] = row_at if row_at >= 0 and row_at < g.rows.size() else -1
	_grids[key] = g
	return top + body_h

func _fill(g: Grid) -> void:
	for i in g.cells.size():
		var r := g.first + i
		var row: Array = g.rows[r] if r < g.rows.size() and g.rows[r] is Array else []
		for c in g.cols:
			(g.cells[i][c] as Label).text = _plain(str(row[c]), 64) if c < row.size() else ""
		(g.marks[i] as ColorRect).visible = g.id != "" and int(_picks.get(g.id, -1)) == r

func _row_input(g: Grid, i: int, ev: InputEvent) -> void:
	var mb := ev as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	if mb.button_index == MOUSE_BUTTON_LEFT and g.id != "":
		pick(g.id, g.first + i)
		accept_event()
	elif mb.button_index == MOUSE_BUTTON_WHEEL_UP or mb.button_index == MOUSE_BUTTON_WHEEL_DOWN:
		_grid_wheel(g, ev)

func _grid_wheel(g: Grid, ev: InputEvent) -> void:
	var mb := ev as InputEventMouseButton
	if mb == null or not mb.pressed or g.scroll == null:
		return
	if mb.button_index != MOUSE_BUTTON_WHEEL_UP and mb.button_index != MOUSE_BUTTON_WHEEL_DOWN:
		return
	scroll_grid(g.key, g.first + (-3 if mb.button_index == MOUSE_BUTTON_WHEEL_UP else 3))
	accept_event()

## Picks row `row` (from 0) of the pickable table or list `id`.
func pick(id: String, row: int) -> void:
	for g in _grids.values():
		if (g as Grid).id == id and row >= 0 and row < (g as Grid).rows.size():
			_picks[id] = row
			_fill(g)

## Scrolls the table or list `key` so `first` is its top row.
func scroll_grid(key: String, first: int) -> void:
	var g: Grid = _grids.get(key)
	if g == null:
		return
	g.first = clampi(first, 0, maxi(g.rows.size() - VISIBLE_ROWS, 0))
	if g.scroll != null:
		g.scroll.set_range(g.scroll.maximum, g.first)
	_fill(g)

## QA and tests: what the window shows.
func state() -> Dictionary:
	var grids := {}
	for k in _grids:
		var g: Grid = _grids[k]
		var shown: Array = []
		for cells in g.cells:
			shown.append((cells[0] as Label).text)
		grids[k] = {"rows": g.rows.size(), "first": g.first, "labels": g.cells.size() * g.cols, "shown": shown}
	var inputs := {}
	for id in _inputs:
		inputs[id] = {"text": (_inputs[id] as LineEdit).text, "max": (_inputs[id] as LineEdit).max_length}
	var mark := find_child(MARK_NODE, true, false) as Label
	return {"id": window_id, "title": (get_node("TitleBar") as Label).text if get_node_or_null("TitleBar") != null else "",
		"mark": mark.text if mark != null and mark.is_visible_in_tree() else "", "tab": _tab, "tabs": _tab_labels.duplicate(),
		"grids": grids, "inputs": inputs, "picks": _picks.duplicate(), "size": size, "pos": position,
		"scrolled": _page_scroll != null}

# --- the menu -------------------------------------------------------------------------------

var _entries: Array = []

## The menu's entries ([{"id", "label"}]): the window laid again.
func set_entries(entries: Array) -> void:
	_entries = entries.slice(0, 16)
	var place := position
	_rebuild({})
	position = place

func _lay_menu(content: Control, w: float) -> float:
	if _entries.is_empty():
		return 0.0
	# The model's rect has no size and the builder places a button by its
	# definition's rect: the art's size is measured on one built first, as
	# BotWindow's Start (152 x 24 when the art is missing).
	var model: UiLayoutParser.ControlDef = _sec.control_by_name[BotWindow.MODEL_BUTTON]
	var bsize := Vector2(152, 24)
	var probe := _builder.build_control(model.with_rect(Rect2i(Vector2i.ZERO, model.rect.size)))
	if probe is TextureButton and (probe as TextureButton).texture_normal != null:
		bsize = (probe as TextureButton).texture_normal.get_size()
	if probe != null:
		probe.free()
	var cols := 2 if bsize.x * 2.0 + 10.0 <= w else 1
	var x0 := floorf((w - (bsize.x * cols + 10.0 * (cols - 1))) / 2.0)
	var n := 0
	for e in _entries:
		var id := String((e as Dictionary).get("id", ""))
		var at := Vector2(x0 + (bsize.x + 10.0) * float(n % cols), MENU_ROW * float(n / cols))
		var def := model.with_rect(Rect2i(Vector2i(at), Vector2i(bsize)))
		def.name = "ServerMenuEntry_" + id
		def.id = 0
		def.text = _plain(String((e as Dictionary).get("label", "")), 32)
		var b := _builder.build_control(def) as BaseButton
		if b == null:
			continue
		b.name = "ServerMenuEntry_" + id
		b.focus_mode = Control.FOCUS_NONE
		_builder.set_button_text(b, def.text)
		b.pressed.connect(func() -> void: picked_entry.emit(id))
		content.add_child(b)
		n += 1
	var rows := ceili(float(n) / float(cols))
	return MENU_ROW * float(rows - 1) + bsize.y if rows > 0 else 0.0

# --- parts --------------------------------------------------------------------------------

func _part(parent: Control, sec: UiLayoutParser.SectionDef, model: String, node_name: String, rect: Rect2i) -> Control:
	var def: UiLayoutParser.ControlDef = (sec.control_by_name[model] as UiLayoutParser.ControlDef).with_rect(rect)
	def.name = node_name
	var node := _builder.build_control(def)
	if node == null:
		return null
	node.name = node_name
	node.visible = true
	node.mouse_filter = Control.MOUSE_FILTER_IGNORE
	parent.add_child(node)
	return node

func _small(parent: Control, node_name: String, caption: String, at: Vector2) -> BaseButton:
	var def := _small_model.with_rect(Rect2i(Vector2i(at), Vector2i(BotWindow.SMALL_BUTTON_SIZE)))
	def.name = node_name
	def.id = 0
	def.text = caption
	var b := _builder.build_control(def) as BaseButton
	if b == null:
		return null
	b.name = node_name
	b.focus_mode = Control.FOCUS_NONE
	_builder.set_button_text(b, caption)
	parent.add_child(b)
	return b

func _new_scroll(node_name: String, at: Vector2, h: float) -> HudChat.ChatScroll:
	var s := HudChat.ChatScroll.new()
	s.name = node_name
	s.up_texture = _builder.load_texture(HudChat.ARROW_UP_DDJ)
	s.down_texture = _builder.load_texture(HudChat.ARROW_DOWN_DDJ)
	s.bar_texture = _builder.load_texture(HudChat.SCROLL_BAR_DDJ)
	s.thumb_texture = _builder.load_texture(HudChat.SCROLL_THUMB_DDJ)
	s.length = maxf(h - HudChat.SCROLL_BUTTON.y * 3.0, HudChat.SCROLL_BUTTON.y)
	s.position = at
	s.size = Vector2(SCROLL_W, h)
	return s

func _label(node_name: String, rect: Rect2) -> Label:
	var l := Label.new()
	l.name = node_name
	l.position = rect.position
	l.size = rect.size
	l.clip_text = true
	l.vertical_alignment = VERTICAL_ALIGNMENT_TOP
	l.mouse_filter = Control.MOUSE_FILTER_IGNORE
	l.add_theme_color_override("font_color", Color.WHITE)
	l.add_theme_constant_override("line_spacing", 0)
	var font := _builder.font_at(0) if _builder != null else null
	if font != null:
		l.add_theme_font_override("font", font)
	l.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	return l

func _text_height(text: String, w: float) -> float:
	var font := _builder.font_at(0) if _builder != null else null
	if font == null:
		return LINE_H * float(text.count("\n") + 1 + text.length() / 60)
	var flags := TextServer.BREAK_MANDATORY | TextServer.BREAK_WORD_BOUND | TextServer.BREAK_ADAPTIVE
	return ceilf(font.get_multiline_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, w, UiBuilder.FONT_SIZES[0], -1, flags).y)

func _text_width(text: String) -> float:
	var font := _builder.font_at(0) if _builder != null else null
	if font == null:
		return 7.0 * text.length()
	return ceilf(font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, UiBuilder.FONT_SIZES[0]).x)

static func _array(v) -> Array:
	return v if v is Array else []

## Plain text, as the server checked it, checked again: no control
## character (a line break only where lines are allowed), no direction
## override, at most `most` characters.
static func _plain(s: String, most: int, lines: bool = false) -> String:
	var out := ""
	var n := 0
	for i in s.length():
		var c := s.unicode_at(i)
		if c == 10 and lines:
			pass
		elif c < 32 or c == 127 or (c >= 0x80 and c <= 0x9f) or c == 0x2028 or c == 0x2029 \
				or (c >= 0x202a and c <= 0x202e) or (c >= 0x2066 and c <= 0x2069) or (c >= 0xfff9 and c <= 0xfffb):
			continue
		if n == most:
			break
		out += String.chr(c)
		n += 1
	return out
