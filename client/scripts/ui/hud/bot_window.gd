extends HudWindow
class_name BotWindow

## Round 912 (OURS): the Bot window -- the built-in bot's status, its one
## button, its profile file and its log (BotBuiltin; docs/protocol/
## bot_bridge.md, "The built-in bot"). The original has no such window, so
## nothing here is read from it; it is made of the client's own window
## parts, the way the System window (CIFSystemWnd, a CIFMainFrame) is:
##
## - the window frame is the System window's registry entry (GDR_SYSTEM in
##   ginterface.txt, `mframe_wnd_`) at this window's size, with
##   CIFMainFrame's caption, drag strip and close button (HudWindow's
##   MAINFRAME_* chrome, READ there);
## - inside, ifsystemwnd.txt's own inner frame (GDR_SYSTEM_FRAME, an
##   eight-piece border of 16 px pieces with no middle) at the place that
##   window keeps it (17 in, 45 down), and its tile (GDR_SYSTEM_BGTILE)
##   behind the frame's whole inside. MEASURED: the main frame's pieces
##   cover a 214-wide window's body but not a wider one's, and the frame has
##   no middle, so without a tile under all of it the world showed through
##   the window's top band;
## - the button is that layout's own button (GDR_SYSTEM_BTN_OPTION's def
##   with another caption);
## - the text is the client's UI face at its index-0 size, white, as a
##   CIFStatic's default is;
## - the log's scroll bar is the chat's (HudChat.ChatScroll and its art).
## Size, places and wording are OURS. Opened from the System menu's "Bot"
## row (HudPanels), which exists only when the library loaded.
##
## Closing the window (its X, Escape) does not stop the bot.

const MODEL_REGISTRY := "GDR_SYSTEM"
const MODEL_LAYOUT := "resinfo\\ifsystemwnd.txt"
const MODEL_FRAME := "GDR_SYSTEM_FRAME"
const MODEL_TILE := "GDR_SYSTEM_BGTILE"
const MODEL_BUTTON := "GDR_SYSTEM_BTN_OPTION"

const SIZE := Vector2(440, 398)
const TITLE := "Bot"
## The System window's own place for its inner frame (ifsystemwnd.txt): 17
## in and 45 down; here it ends 16 above the window's bottom (OURS). The
## tile lies under the frame, 8 px inside its outline (OURS: half of the
## border's 16 px pieces, so the border's own art covers the tile's edge).
const FRAME_INSET := Vector2(17, 45)
const FRAME_BOTTOM := 16.0
const TILE_UNDER := 8.0
## OURS: the rows inside.
const TEXT_X := 41.0
const BUTTON_AT := Vector2(41, 62)
const STATUS_Y := 94.0
const PROFILE_Y := 126.0
const FILE_Y := 156.0
const BEHAVIOURS_Y := 172.0
const LOG_Y := 194.0
const LINE_H := 14.0
const LOG_ROWS := 12
const SCROLL_W := 16.0
const TEXT_H := 12.0

const BUTTON_NODE := "BotToggle"
const STATUS_NODE := "BotStatus"
const VERSION_NODE := "BotVersion"
const PROFILE_NODE := "BotProfile"
const FILE_NODE := "BotProfileFile"
const BEHAVIOURS_NODE := "BotBehaviours"
const LOG_NODE := "BotLog"
const SCROLL_NODE := "BotLogScroll"

## The built-in bot (BotBuiltin, or a test's stand-in with its members).
var bot: Node = null
var _button: BaseButton
var _status: Label
var _version: Label
var _profile: Label
var _file: Label
var _behaviours: Label
var _rows: Array[Label] = []
var _scroll: HudChat.ChatScroll
## The first log line shown, and whether the view follows the newest line.
var _first := 0
var _follow := true

## Builds the window for `the_bot`. False, having built nothing usable, when
## the archive has no System window to take the parts from.
func build_bot(builder: UiBuilder, the_bot: Node) -> bool:
	_builder = builder
	bot = the_bot
	if builder == null:
		return false
	var reg := builder.window_def(MODEL_REGISTRY)
	var layout := builder.load_layout(MODEL_LAYOUT)
	var sec: UiLayoutParser.SectionDef = layout.get_section("Create") if layout != null else null
	if reg == null or not UiBuilder.is_slice_base(reg.ddj) or sec == null:
		return false
	for part in [MODEL_FRAME, MODEL_TILE, MODEL_BUTTON]:
		if not sec.control_by_name.has(part):
			return false
	custom_minimum_size = SIZE
	size = SIZE
	_add_registry_frame(reg)
	panel_root = Control.new()
	panel_root.name = "BotPanel"
	panel_root.size = SIZE
	panel_root.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(panel_root)
	# The tile behind the inner frame, as the layout declares them.
	_part(sec, MODEL_TILE, "BotTile", Rect2i(int(FRAME_INSET.x + TILE_UNDER), int(FRAME_INSET.y + TILE_UNDER),
		int(SIZE.x - (FRAME_INSET.x + TILE_UNDER) * 2.0), int(SIZE.y - FRAME_INSET.y - FRAME_BOTTOM - TILE_UNDER * 2.0)))
	_part(sec, MODEL_FRAME, "BotFrame", Rect2i(int(FRAME_INSET.x), int(FRAME_INSET.y),
		int(SIZE.x - FRAME_INSET.x * 2.0), int(SIZE.y - FRAME_INSET.y - FRAME_BOTTOM)))
	var button_def: UiLayoutParser.ControlDef = sec.control_by_name[MODEL_BUTTON]
	button_def = button_def.with_rect(Rect2i(Vector2i(BUTTON_AT), button_def.rect.size))
	button_def.name = BUTTON_NODE
	button_def.text = "Start"
	_button = builder.build_control(button_def) as BaseButton
	if _button == null:
		return false
	_button.name = BUTTON_NODE
	_button.pressed.connect(_on_button)
	panel_root.add_child(_button)
	var art := (_button as TextureButton).texture_normal if _button is TextureButton else null
	var button_w: float = art.get_size().x if art != null else 152.0
	var right := SIZE.x - TEXT_X
	_version = _text(VERSION_NODE, Rect2(BUTTON_AT.x + button_w + 10.0, BUTTON_AT.y + 6.0, right - (BUTTON_AT.x + button_w + 10.0), TEXT_H))
	_version.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_status = _text(STATUS_NODE, Rect2(TEXT_X, STATUS_Y, right - TEXT_X, TEXT_H * 2.0 + 2.0))
	_status.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_status.clip_text = false
	_status.max_lines_visible = 2
	# A path has no spaces to break at: it goes on at any character.
	_profile = _text(PROFILE_NODE, Rect2(TEXT_X, PROFILE_Y, right - TEXT_X, TEXT_H * 2.0 + 2.0))
	_profile.autowrap_mode = TextServer.AUTOWRAP_ARBITRARY
	_profile.clip_text = false
	_profile.max_lines_visible = 2
	_file = _text(FILE_NODE, Rect2(TEXT_X, FILE_Y, right - TEXT_X, TEXT_H))
	_behaviours = _text(BEHAVIOURS_NODE, Rect2(TEXT_X, BEHAVIOURS_Y, right - TEXT_X, TEXT_H))
	var log_box := Control.new()
	log_box.name = LOG_NODE
	log_box.position = Vector2(TEXT_X, LOG_Y)
	log_box.size = Vector2(right - TEXT_X - SCROLL_W - 4.0, LINE_H * LOG_ROWS)
	log_box.clip_contents = true
	log_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	panel_root.add_child(log_box)
	_log_width = log_box.size.x
	for i in LOG_ROWS:
		var row := _label("Line%d" % i, Rect2(0, LINE_H * i, log_box.size.x, LINE_H))
		log_box.add_child(row)
		_rows.append(row)
	_scroll = HudChat.ChatScroll.new()
	_scroll.name = SCROLL_NODE
	_scroll.up_texture = builder.load_texture(HudChat.ARROW_UP_DDJ)
	_scroll.down_texture = builder.load_texture(HudChat.ARROW_DOWN_DDJ)
	_scroll.bar_texture = builder.load_texture(HudChat.SCROLL_BAR_DDJ)
	_scroll.thumb_texture = builder.load_texture(HudChat.SCROLL_THUMB_DDJ)
	_scroll.length = LINE_H * LOG_ROWS - HudChat.SCROLL_BUTTON.y * 3.0
	_scroll.position = Vector2(right - SCROLL_W, LOG_Y)
	_scroll.size = Vector2(SCROLL_W, LINE_H * LOG_ROWS)
	_scroll.moved.connect(_on_scrolled)
	panel_root.add_child(_scroll)
	_add_title_bar(TITLE)
	_settle()
	if bot != null:
		bot.changed.connect(refresh)
		bot.log_changed.connect(_lay_log)
	visibility_changed.connect(func() -> void:
		if is_visible_in_tree():
			refresh())
	refresh()
	return true

## One of the System layout's own controls at this window's rect.
func _part(sec: UiLayoutParser.SectionDef, model: String, node_name: String, rect: Rect2i) -> void:
	var def: UiLayoutParser.ControlDef = (sec.control_by_name[model] as UiLayoutParser.ControlDef).with_rect(rect)
	def.name = node_name
	var node := _builder.build_control(def)
	if node == null:
		return
	node.name = node_name
	node.visible = true
	node.mouse_filter = Control.MOUSE_FILTER_IGNORE
	panel_root.add_child(node)

## A line of text in the client's face (font 0, white, top left).
func _label(node_name: String, rect: Rect2) -> Label:
	var l := Label.new()
	l.name = node_name
	l.position = rect.position
	l.size = rect.size
	l.clip_text = true
	l.vertical_alignment = VERTICAL_ALIGNMENT_TOP
	l.mouse_filter = Control.MOUSE_FILTER_IGNORE
	l.add_theme_color_override("font_color", Color.WHITE)
	var font := _builder.font_at(0) if _builder != null else null
	if font != null:
		l.add_theme_font_override("font", font)
	l.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	return l

func _text(node_name: String, rect: Rect2) -> Label:
	var l := _label(node_name, rect)
	l.mouse_filter = Control.MOUSE_FILTER_PASS
	panel_root.add_child(l)
	return l

func _on_button() -> void:
	if bot != null:
		bot.toggle()

# --- what it shows ---------------------------------------------------------------------

## The status line, the button's caption, the profile's lines, the
## behaviours and the log, from the bot as it is now.
func refresh() -> void:
	if bot == null or _status == null:
		return
	_status.text = "Status: %s" % String(bot.status_text())
	if _builder != null:
		_builder.set_button_text(_button, "Start" if int(bot.state) == BotBuiltin.State.OFF else "Stop")
	_version.text = OBotLibrary.version()
	var path := String(bot.profile_path)
	var where := ProjectSettings.globalize_path(path)
	_profile.text = "Profile: %s" % where
	_file.text = "The file is there; it is read at every start." if FileAccess.file_exists(path) \
		else "No such file: the bot starts with nothing to do."
	var names: PackedStringArray = bot.behaviours
	var reading := int(bot.state) == BotBuiltin.State.ON and not bool(bot.files_read)
	_behaviours.text = "Behaviours: %s" % ("reading your game files" if reading else (", ".join(names) if not names.is_empty() else "-"))
	_lay_log()

## The log's rows from the bot's lines: the newest at the bottom while the
## view follows; scrolled up, the same rows stay in view as new ones come.
## A line wider than the log goes on in the next row (_wrap).
func _lay_log() -> void:
	if bot == null or _rows.is_empty():
		return
	var dropped := _sync_rows()
	var top := maxi(0, _disp.size() - LOG_ROWS)
	if _follow:
		_first = top
	else:
		_first = clampi(_first - dropped, 0, top)
	for i in LOG_ROWS:
		var at := _first + i
		_rows[i].text = _disp[at] if at < _disp.size() else ""
	if _scroll != null:
		_scroll.set_range(top, _first)

## The rows shown for the bot's kept lines, the rows each line took, and how
## many of the bot's lines (of all it ever said) are in them.
var _disp: Array[String] = []
var _disp_counts: Array[int] = []
var _wrapped_total := 0
var _log_width := 0.0

## Brings the rows up to the bot's lines: only the new lines are wrapped,
## and the rows of lines the bot no longer keeps go. Returns the rows that
## went from the front.
func _sync_rows() -> int:
	var lines: Array = bot.lines
	var total := int(bot.lines_total)
	var fresh := mini(total - _wrapped_total, lines.size())
	var gone := 0
	while _disp_counts.size() > lines.size() - fresh:
		var n: int = _disp_counts.pop_front()
		_disp = _disp.slice(n)
		gone += n
	for i in range(lines.size() - fresh, lines.size()):
		var rows := _wrap(String(lines[i]))
		_disp.append_array(rows)
		_disp_counts.append(rows.size())
	_wrapped_total = total
	return gone

## One line as the rows it takes in the log's width, broken at spaces (a
## word wider than the log, at a character).
func _wrap(line: String) -> PackedStringArray:
	var out := PackedStringArray()
	var font := _builder.font_at(0) if _builder != null else null
	if font == null or _log_width <= 0.0:
		out.append(line)
		return out
	var px: int = UiBuilder.FONT_SIZES[0]
	var row := ""
	for word in line.split(" "):
		var tried := word if row == "" else row + " " + word
		if font.get_string_size(tried, HORIZONTAL_ALIGNMENT_LEFT, -1, px).x <= _log_width:
			row = tried
			continue
		if row != "":
			out.append(row)
		row = word
		while row.length() > 1 and font.get_string_size(row, HORIZONTAL_ALIGNMENT_LEFT, -1, px).x > _log_width:
			var cut := row.length() - 1
			while cut > 1 and font.get_string_size(row.substr(0, cut), HORIZONTAL_ALIGNMENT_LEFT, -1, px).x > _log_width:
				cut -= 1
			out.append(row.substr(0, cut))
			row = row.substr(cut)
	out.append(row)
	return out

func _on_scrolled(pos: int) -> void:
	var top := maxi(0, _disp.size() - LOG_ROWS)
	_first = clampi(pos, 0, top)
	_follow = _first >= top
	_lay_log()

## The wheel over the window scrolls the log.
func _gui_input(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb != null and mb.pressed and (mb.button_index == MOUSE_BUTTON_WHEEL_UP or mb.button_index == MOUSE_BUTTON_WHEEL_DOWN):
		_on_scrolled(_first + (-1 if mb.button_index == MOUSE_BUTTON_WHEEL_UP else 1))
		accept_event()
		return
	super._gui_input(event)

## QA and tests: the log's rows as shown.
func shown_lines() -> PackedStringArray:
	var out := PackedStringArray()
	for r in _rows:
		out.append(r.text)
	return out

func first_line() -> int:
	return _first
