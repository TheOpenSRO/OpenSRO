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
##
## Round 916 (OURS): the window has a second page, **Profile**, where the
## player writes, checks and saves the profile (BotBuiltin.profile_path) in the
## game. A page of this window and not a second window: the window is
## already the smallest view's size class (440x398 in an 800x600 view, the
## least view any UI scale leaves, VideoOptions.MIN_VIEW), Start / Stop stays
## in reach on both pages, and Escape, the X and dragging stay one window's.
## The page is made of the client's own parts too:
##
## - the text field is a TextEdit in the client's UI face, as the guild
##   notice's body and a letter's text are (GuildNoticeWrite.body_edit,
##   CommunityLetters.text_edit: the client's multi-line fields), with
##   CIFEdit's caret (CifEdit.CARET_WIDTH, CARET_BLINK_SEC) and mark colour.
##   The client uses no monospace face anywhere, so it is the window's own.
##   Unlike those two it keeps Godot's selection and its editing keys (copy,
##   cut, paste, undo, select all): a profile is written and pasted, a
##   notice is typed;
## - behind it the message boxes' own edit backdrop (ifmessagebox.txt,
##   MsgBoxTaxModify: the black square GDR_MB_TAX_MODIFY_BLACKSQUARE and its
##   tile GDR_MB_TAX_MODIFY_BLACKSQUARE_BG), and beside it the chat's scroll
##   bar driving the field (OriginalScroll.attach_cif);
## - the small buttons are the message boxes' 76x24 button
##   (ifmessagebox.txt, MsgBoxSimple, GDR_SIMPLE_BTN_OK's def with another
##   caption); they take no keyboard focus, so a click on Check leaves the
##   caret in the field;
## - a question (Example over the player's text, Revert over changes) is the
##   client's generic question box (PartyMatchConfirm: GInterface 0x788270's
##   Yes / No box).
##
## The keys: while the field has the keyboard it is a text line like the
## chat's (HudPanels.is_typing: the focus owner is a TextEdit), so KeyInput
## runs no key of the game but the ones a line never takes (F1-F12,
## PrintScreen), and Enter is the field's. Escape there gives the keyboard
## back to the game and closes nothing (as the chat's line does); the next
## Escape closes the window.
##
## Round 919 (OURS): the Status page shows the run's figures
## (BotBuiltin.stats) in three rows under the behaviours, in the same face:
## time and kills; experience and gold; what was picked up and used, and
## deaths. The log gave up three of its rows for them.
##
## Unsaved text is never lost silently: it is kept (BotBuiltin.editor_text)
## when the page is left, the window closed or the world loaded again, for
## as long as the game runs; a mark says "Not saved", the Status page's file
## line says so, and the bot's log says so at a Start.
##
## Round 922 (OURS): the window is the game's Macro window. Its title is the
## server's name and "Macro" ("TrueSRO Macro"; with no name, the text
## table's UIIT_STT_SRO_MACRO_TITLE), and it has three tabs, the skill
## window's com_tab art: **Macro**, the page it opens on, laid out as the
## original macro's (Auto-Potion, Auto-Skills, Auto-Hunt and Options, each
## a check box, its words and a Configure button), then Status and
## Profile. The check boxes and the settings windows (MacroForm,
## and round 925's one settings window) edit the profile by its keys through the library
## (BotBuiltin.profile_fields / profile_text) and save it at once; the
## library's verdict comes first, and a profile it refuses is not written.
## What a check box takes away is kept for the session, so ticking it again
## puts it back. Everything else of the window is as before, 52 px lower
## for the tabs.
##
## Round 925 (OURS): the Macro page and its settings as the original macro's
## two windows (the user's picture of them). The page is the original's
## rows: each a group frame (`frameg_wnd_`) holding a section's name, its
## switch (MacroToggle: the section's icon, "on" or "off") and an Options
## button; the sections are Auto-Potion, Auto-Skills, Auto-Hunt and
## Auto-Party. Options opens the one settings window (MacroForm) at that
## section's tab, in this window's place: this window hides while it is
## open and comes back when it closes (Save, Cancel, its X or Escape), as
## the original's two windows take turns.
##
## Round 928 (OURS): a fifth row on the Macro page, **Go to**, in the rows'
## frame: a line on the message boxes' edit backdrop (as the Profile page's
## field) for the minimap's X and Y ("6437 1029") or a monster's name
## ("Mangyang"), and the small button, Go, which reads Stop while the
## character is on its way (BotBuiltin.go_to, journey). What the order was
## taken as, and how it went, is said in the page's note. The window is 60
## px taller for the row, still inside the least view (800x600); the Status
## page's log has four more lines and the Profile page's field 60 px more.
##
## Round 1187 (OURS): the profile is the character's own. One without any is
## asked, once a session, whether to start from the profile every character
## shared before (BotBuiltin.old_profile); nothing is taken over unasked.

const MODEL_REGISTRY := "GDR_SYSTEM"
const MODEL_LAYOUT := "resinfo\\ifsystemwnd.txt"
const MODEL_FRAME := "GDR_SYSTEM_FRAME"
const MODEL_TILE := "GDR_SYSTEM_BGTILE"
const MODEL_BUTTON := "GDR_SYSTEM_BTN_OPTION"
## Round 916: the message boxes' small button and edit backdrop.
const SMALL_LAYOUT := "resinfo\\ifmessagebox.txt"
const SMALL_SECTION := "MsgBoxSimple"
const SMALL_BUTTON := "GDR_SIMPLE_BTN_OK"
const SMALL_BUTTON_SIZE := Vector2(76, 24)
const FIELD_SECTION := "MsgBoxTaxModify"
const FIELD_FRAME := "GDR_MB_TAX_MODIFY_BLACKSQUARE"
const FIELD_TILE := "GDR_MB_TAX_MODIFY_BLACKSQUARE_BG"

## Round 922: 52 px taller than round 916's 440x398 for the tabs; round
## 928: 60 px more for the Go to row. Still inside the least view (800x600).
const SIZE := Vector2(440, 510)
## The System window's own place for its inner frame (ifsystemwnd.txt): 17
## in and 45 down; here it ends 16 above the window's bottom (OURS). The
## tile lies under the frame, 8 px inside its outline (OURS: half of the
## border's 16 px pieces, so the border's own art covers the tile's edge).
const FRAME_INSET := Vector2(17, 45)
const FRAME_BOTTOM := 16.0
const TILE_UNDER := 8.0
## OURS: the rows inside.
const TEXT_X := 41.0
## Round 922: the tabs' row, under the inner frame's top border.
const TAB_AT := Vector2(41, 58)
const TAB_SIZE := Vector2(60, 24)
const TAB_GAP := 2.0
const BUTTON_AT := Vector2(41, 94)
const STATUS_Y := 126.0
const PROFILE_Y := 158.0
const FILE_Y := 188.0
const BEHAVIOURS_Y := 204.0
const STATS_Y := 220.0
const LOG_Y := 278.0
const LINE_H := 14.0
const LOG_ROWS := 14
const SCROLL_W := 16.0
const TEXT_H := 12.0
## OURS (round 916): the Profile page's rows -- the field, the verdict
## under it (four lines: the library's longest sentence, the list of a
## profile's sections, takes four), one line of help, the buttons.
const FIELD_Y := 124.0
const FIELD_H := 254.0
const EDIT_STATUS_Y := 382.0
const EDIT_STATUS_LINES := 4
const FIELD_PAD := Vector2(5, 4)
const HINT_Y := 442.0
const EDIT_BUTTONS_Y := 460.0
## OURS (round 925): the Macro page's rows, one under the other from
## MACRO_Y, and its note under them.
const MACRO_Y := 130.0
const MACRO_ROW_H := 54.0
const MACRO_ROW_GAP := 6.0
const MACRO_NAME_X := 16.0
const MACRO_NAME_W := 130.0
const MACRO_BUTTON_IN := 16.0
## Round 928 (OURS): the Go to row's line starts this far right of the
## row's name.
const GO_FIELD_X := 70.0
const GO_ROW_NODE := "BotMacroRow_go"
const GO_NAME_NODE := "BotMacroName_go"
const GO_FIELD_NODE := "BotGoTo"
const GO_BUTTON_NODE := "BotGo"

const BUTTON_NODE := "BotToggle"
const STATUS_NODE := "BotStatus"
const VERSION_NODE := "BotVersion"
const PROFILE_NODE := "BotProfile"
const FILE_NODE := "BotProfileFile"
const BEHAVIOURS_NODE := "BotBehaviours"
## Round 919: the figures' rows are STATS_NODE + 0, 1, 2.
const STATS_NODE := "BotStats"
## Which of the library's figures share a row, by the names it gives them.
## Round 935: a fourth row, the level and the most worn item's durability
## (oBot 0.2.2 gives them once the game has told them); the log is a row
## shorter for it.
const STATS_ROWS := [["Time", "Kills"], ["Experience", "Gold"], ["Picked up", "Items used", "Deaths"], ["Level", "Durability"]]
const STATS_GAP := "     "
## The names the bot's library gives them -> their texts.
const STATS_TEXTS := {"Time": "bot.stat_time", "Kills": "bot.stat_kills", "Experience": "bot.stat_experience", "Gold": "bot.stat_gold",
	"Picked up": "bot.stat_picked_up", "Items used": "bot.stat_items_used", "Deaths": "bot.stat_deaths", "Level": "bot.stat_level",
	"Durability": "bot.stat_durability"}
const STATS_NONE := "bot.stats_none"
const LOG_NODE := "BotLog"
const SCROLL_NODE := "BotLogScroll"
## Round 916; round 922's tabs and Macro page.
const PAGE_STATUS_NODE := "BotPageStatus"
const PAGE_PROFILE_NODE := "BotPageProfile"
const PAGE_MACRO_NODE := "BotPageMacro"
const TABS := ["macro", "status", "profile"]
const TAB_NODES := {"macro": "BotTabMacro", "status": "BotTabStatus", "profile": "BotTabProfile"}
const TAB_CAPTIONS := {"macro": "bot.tab_macro", "status": "bot.tab_status", "profile": "bot.tab_profile"}
## A row's switch (MacroToggle) and Options button are these + its
## section ("potion", "skills", "hunt", "party"); its frame is
## MACRO_ROW_NODE + it.
const MACRO_BOX_NODE := "BotMacroBox_"
const MACRO_CONFIGURE_NODE := "BotMacroConfigure_"
const MACRO_ROW_NODE := "BotMacroRow_"
const SETTINGS_NODE := "Window_macro_settings"
const MACRO_NOTE_NODE := "BotMacroNote"
const EDIT_NODE := "BotProfileText"
const EDIT_STATUS_NODE := "BotProfileVerdict"
const MARK_NODE := "BotProfileMark"
const HINT_NODE := "BotProfileHint"
const SAVE_NODE := "BotProfileSave"
const CHECK_NODE := "BotProfileCheck"
const EXAMPLE_NODE := "BotProfileExample"
const REVERT_NODE := "BotProfileRevert"
const ASK_NODE := "BotProfileAsk"

const MARK_SAVED := "bot.mark_saved"
const MARK_UNSAVED := "bot.mark_unsaved"
const HINT_TEXT := "bot.hint"
const ASK_EXAMPLE := "bot.ask_example"
const ASK_OLD := "bot.ask_old"
const ASK_REVERT := "bot.ask_revert"

## The built-in bot (BotBuiltin, or a test's stand-in with its members).
var bot: Node = null
var _button: BaseButton
var _status: Label
var _version: Label
var _profile: Label
var _file: Label
var _behaviours: Label
var _stats: Array[Label] = []
var _rows: Array[Label] = []
var _scroll: HudChat.ChatScroll
## The first log line shown, and whether the view follows the newest line.
var _first := 0
var _follow := true
## Round 916: the two pages and the Profile page's parts (null when the
## archive has no message box layout: the window is then round 912's).
var _page_status: Control
var _page_profile: Control
## Round 922: the Macro page and the tabs (empty with no message box
## layout: the window is then round 912's).
var _page_macro: Control
var _tabs := {}
var _macro_boxes := {}
var _macro_buttons := {}
var _macro_note: Label
## Round 928: the Go to row's line and button.
var _go_field: CifEdit = null
var _go_button: BaseButton = null
## The profile's keys as the Macro page last read or wrote them, whether
## they could be read, what the check boxes took away (to put it back), and
## whether the text had comments (which a write by keys does not keep).
var macro_fields := {}
var macro_ready := false
var macro_stash := {}
## The profile's file `macro_stash` was kept from (round 1187).
var _stash_of := ""
var _macro_comments := false
## The settings window open now (MacroForm), or null; the section whose
## switch asked for it (its Save turns that section on); whether this
## window is hiding for it (so the hiding closes nothing), whether its
## closing brings this window back, and what the page says then.
var _settings: HudWindow = null
var _pending_on := ""
var _swapping := false
var _reshow := true
var _after_note := ""
## The character's acquired skills for MacroSkills (HudPanels.
## macro_known_skills), and where it stands as the minimap shows it
## (World3D, through HudPanels), for the hunting range's Here.
var known_skills: Callable
var where_now: Callable
var _edit: TextEdit
var _edit_status: Label
var _mark: Label
var _hint: Label
var _save: BaseButton
var _check: BaseButton
var _example: BaseButton
var _revert: BaseButton
var _ask_box: PartyMatchConfirm = null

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
	_part(panel_root, sec, MODEL_TILE, "BotTile", Rect2i(int(FRAME_INSET.x + TILE_UNDER), int(FRAME_INSET.y + TILE_UNDER),
		int(SIZE.x - (FRAME_INSET.x + TILE_UNDER) * 2.0), int(SIZE.y - FRAME_INSET.y - FRAME_BOTTOM - TILE_UNDER * 2.0)))
	_part(panel_root, sec, MODEL_FRAME, "BotFrame", Rect2i(int(FRAME_INSET.x), int(FRAME_INSET.y),
		int(SIZE.x - FRAME_INSET.x * 2.0), int(SIZE.y - FRAME_INSET.y - FRAME_BOTTOM)))
	var button_def: UiLayoutParser.ControlDef = sec.control_by_name[MODEL_BUTTON]
	button_def = button_def.with_rect(Rect2i(Vector2i(BUTTON_AT), button_def.rect.size))
	button_def.name = BUTTON_NODE
	button_def.text = Locale.t("bot.start")
	_button = builder.build_control(button_def) as BaseButton
	if _button == null:
		return false
	_button.name = BUTTON_NODE
	_button.pressed.connect(_on_button)
	panel_root.add_child(_button)
	var art := (_button as TextureButton).texture_normal if _button is TextureButton else null
	var button_w: float = art.get_size().x if art != null else 152.0
	var button_h: float = art.get_size().y if art != null else SMALL_BUTTON_SIZE.y
	var right := SIZE.x - TEXT_X
	_page_status = _page(PAGE_STATUS_NODE)
	# Round 922: the tabs, when the message boxes' small button is there
	# (the Macro and Profile pages are made with it); the version (and on
	# the Profile page the mark) takes the rest of Start's row.
	var small := _small_def()
	var row_x := BUTTON_AT.x + button_w + 10.0
	if small != null:
		_build_tabs()
	_version = _text(panel_root, VERSION_NODE, Rect2(row_x, BUTTON_AT.y + floorf((button_h - TEXT_H) / 2.0), right - row_x, TEXT_H))
	_version.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_status = _text(_page_status, STATUS_NODE, Rect2(TEXT_X, STATUS_Y, right - TEXT_X, TEXT_H * 2.0 + 2.0))
	_status.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_status.clip_text = false
	_status.max_lines_visible = 2
	# A path has no spaces to break at: it goes on at any character.
	_profile = _text(_page_status, PROFILE_NODE, Rect2(TEXT_X, PROFILE_Y, right - TEXT_X, TEXT_H * 2.0 + 2.0))
	_profile.autowrap_mode = TextServer.AUTOWRAP_ARBITRARY
	_profile.clip_text = false
	_profile.max_lines_visible = 2
	_file = _text(_page_status, FILE_NODE, Rect2(TEXT_X, FILE_Y, right - TEXT_X, TEXT_H))
	_behaviours = _text(_page_status, BEHAVIOURS_NODE, Rect2(TEXT_X, BEHAVIOURS_Y, right - TEXT_X, TEXT_H))
	for i in STATS_ROWS.size():
		_stats.append(_text(_page_status, "%s%d" % [STATS_NODE, i], Rect2(TEXT_X, STATS_Y + LINE_H * i, right - TEXT_X, TEXT_H)))
	var log_box := Control.new()
	log_box.name = LOG_NODE
	log_box.position = Vector2(TEXT_X, LOG_Y)
	log_box.size = Vector2(right - TEXT_X - SCROLL_W - 4.0, LINE_H * LOG_ROWS)
	log_box.clip_contents = true
	log_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_page_status.add_child(log_box)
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
	_page_status.add_child(_scroll)
	if not _tabs.is_empty():
		_build_profile_page(small, right)
		_build_macro_page(right)
		_page_status.visible = false
	_add_title_bar(macro_title(builder))
	_settle()
	if bot != null:
		bot.changed.connect(refresh)
		bot.log_changed.connect(_lay_log)
		if bot.has_signal("stats_changed"):
			bot.stats_changed.connect(_lay_stats)
		if bot.has_signal("journey_changed"):
			bot.journey_changed.connect(_on_journey)
	visibility_changed.connect(func() -> void:
		if is_visible_in_tree():
			# Shown again while its settings window is open (the System
			# menu's row): the settings window goes, unsaved.
			if settings_window() != null:
				close_settings(false)
			if is_profile_page():
				_enter_profile_page()
			elif is_macro_page():
				macro_load()
			refresh()
		elif not _swapping:
			close_settings(false))
	if is_macro_page():
		macro_load()
	refresh()
	return true

## Round 922: the window's title, the server's name and "Macro" ("TrueSRO
## Macro", as the game window's title and its leaving words name the
## server); with no name, the player's text table's (UIIT_STT_SRO_MACRO_TITLE,
## "SRO Macro").
static func macro_title(builder: UiBuilder) -> String:
	var server := ClientSettings.server_name().strip_edges()
	if server != "":
		return "%s Macro" % server
	var t := builder.resolve_text(MacroSpecs.TITLE_KEY) if builder != null else ""
	return t if t != "" and t != MacroSpecs.TITLE_KEY and t != "0" else MacroSpecs.TITLE_FALLBACK

## A text by its key in the player's text table, `fallback` when the table
## has none.
func _t(key: String, fallback: String) -> String:
	if key.begins_with("macro."):
		return Locale.t(key)
	if key == "" or _builder == null:
		return fallback
	var t := _builder.resolve_text(key)
	return fallback if t == "" or t == key or t == "0" else t

# --- the tabs and the Macro page (round 922) --------------------------------------------

func _build_tabs() -> void:
	var on_tex := _builder.load_texture(MacroParts.TAB_ON)
	var off_tex := _builder.load_texture(MacroParts.TAB_OFF)
	for i in TABS.size():
		var which := String(TABS[i])
		var b := TextureButton.new()
		b.name = String(TAB_NODES[which])
		b.ignore_texture_size = true
		b.stretch_mode = TextureButton.STRETCH_SCALE
		b.focus_mode = Control.FOCUS_NONE
		b.position = TAB_AT + Vector2((TAB_SIZE.x + TAB_GAP) * i, 0)
		b.size = TAB_SIZE
		b.set_meta("tab_on", on_tex)
		b.set_meta("tab_off", off_tex)
		var l := _label("Title", Rect2(Vector2.ZERO, TAB_SIZE))
		l.text = Locale.t(TAB_CAPTIONS[which])
		l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		b.add_child(l)
		MacroParts.set_tab(b, which == "macro")
		b.pressed.connect(func() -> void: show_tab(which))
		panel_root.add_child(b)
		_tabs[which] = b

## Round 925: the original macro's rows (MacroSpecs.SECTIONS): a group frame
## each, the section's name at its left, its switch in the middle and an
## Options button at its right; the note under them.
func _build_macro_page(right: float) -> void:
	_page_macro = _page(PAGE_MACRO_NODE)
	var small := _small_def()
	var face := _builder.font_at(0)
	var y := MACRO_Y
	for s in MacroSpecs.SECTIONS:
		var which := String(s[0])
		var r := Rect2(TEXT_X, y, right - TEXT_X, MACRO_ROW_H)
		var def := UiLayoutParser.ControlDef.new()
		def.ddj = MacroForm.GROUP_FRAME
		def.rect = Rect2i(Vector2i.ZERO, Vector2i(r.size))
		var frame := _builder._build_frame(def)
		frame.name = MACRO_ROW_NODE + which
		frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
		frame.position = r.position
		frame.size = r.size
		frame.set_meta(UiBuilder.AUTHORED_RECT_META, r)
		_page_macro.add_child(frame)
		var title := _text(_page_macro, "BotMacroName_" + which, Rect2(TEXT_X + MACRO_NAME_X, y + floorf((MACRO_ROW_H - TEXT_H) / 2.0) - 1.0, MACRO_NAME_W, TEXT_H + 2.0))
		title.text = _t(String(s[1]), String(s[2]))
		var sw := MacroToggle.new(_builder.load_texture(String(s[3])), face, UiBuilder.FONT_SIZES[0])
		sw.name = MACRO_BOX_NODE + which
		sw.position = Vector2(floorf(TEXT_X + (right - TEXT_X - MacroToggle.SIZE.x) / 2.0), y + floorf((MACRO_ROW_H - MacroToggle.SIZE.y) / 2.0))
		sw.toggled.connect(func(on: bool) -> void: _on_macro_box(which, on))
		_page_macro.add_child(sw)
		_macro_boxes[which] = sw
		if small != null:
			var b := _small(_page_macro, small, MACRO_CONFIGURE_NODE + which, _t(MacroSpecs.OPTIONS_KEY, MacroSpecs.OPTIONS_FALLBACK),
				Vector2(right - MACRO_BUTTON_IN - SMALL_BUTTON_SIZE.x, y + floorf((MACRO_ROW_H - SMALL_BUTTON_SIZE.y) / 2.0)))
			if b != null:
				b.pressed.connect(func() -> void: open_settings(which))
				_macro_buttons[which] = b
				if MacroSpecs.OPTION_TIPS.has(which): # READ in the current client (0xed0850)
					HelpTips.set_tip(b, _t(MacroSpecs.OPTION_TIPS[which], ""))
		y += MACRO_ROW_H + MACRO_ROW_GAP
	_build_go_row(small, right, y)
	y += MACRO_ROW_H + MACRO_ROW_GAP
	_macro_note = _text(_page_macro, MACRO_NOTE_NODE, Rect2(TEXT_X, y, right - TEXT_X, (TEXT_H + 1.0) * 2.0 + 2.0))
	_macro_note.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_macro_note.clip_text = false
	_macro_note.max_lines_visible = 2

## Round 928: the Go to row at `y`: its frame, its name, the line and Go.
func _build_go_row(small: UiLayoutParser.ControlDef, right: float, y: float) -> void:
	var r := Rect2(TEXT_X, y, right - TEXT_X, MACRO_ROW_H)
	var def := UiLayoutParser.ControlDef.new()
	def.ddj = MacroForm.GROUP_FRAME
	def.rect = Rect2i(Vector2i.ZERO, Vector2i(r.size))
	var frame := _builder._build_frame(def)
	frame.name = GO_ROW_NODE
	frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
	frame.position = r.position
	frame.size = r.size
	frame.set_meta(UiBuilder.AUTHORED_RECT_META, r)
	_page_macro.add_child(frame)
	var name_x := TEXT_X + MACRO_NAME_X
	var title := _text(_page_macro, GO_NAME_NODE, Rect2(name_x, y + floorf((MACRO_ROW_H - TEXT_H) / 2.0) - 1.0, GO_FIELD_X - 6.0, TEXT_H + 2.0))
	title.text = Locale.t("bot.go_to_title")
	var bx := right - MACRO_BUTTON_IN - SMALL_BUTTON_SIZE.x
	var by := y + floorf((MACRO_ROW_H - SMALL_BUTTON_SIZE.y) / 2.0)
	var fx := name_x + GO_FIELD_X
	var field := Rect2(fx, by, bx - 8.0 - fx, SMALL_BUTTON_SIZE.y)
	var layout := _builder.load_layout(SMALL_LAYOUT)
	var fsec: UiLayoutParser.SectionDef = layout.get_section(FIELD_SECTION) if layout != null else null
	if fsec != null and fsec.control_by_name.has(FIELD_TILE) and fsec.control_by_name.has(FIELD_FRAME):
		_part(_page_macro, fsec, FIELD_TILE, GO_FIELD_NODE + "Tile", Rect2i(field))
		_part(_page_macro, fsec, FIELD_FRAME, GO_FIELD_NODE + "Frame", Rect2i(field))
	# The line as MacroParts.edit_line makes it: the client's one-line edit
	# height, in the middle of the square.
	var e := CifEdit.new()
	e.name = GO_FIELD_NODE
	var line := Rect2(field.position + Vector2(4, floorf((field.size.y - MacroParts.EDIT_H) / 2.0)), Vector2(field.size.x - 8.0, MacroParts.EDIT_H))
	e.position = line.position
	e.size = line.size
	e.set_meta(UiBuilder.AUTHORED_RECT_META, line)
	CifEdit.style(e, Color.WHITE)
	var font := _builder.font_at(0)
	if font != null:
		e.add_theme_font_override("font", font)
	e.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	HelpTips.set_tip(e, Locale.t("bot.go_tip"))
	e.gui_input.connect(func(ev: InputEvent) -> void:
		var key := ev as InputEventKey
		if key != null and key.pressed and key.keycode == KEY_ESCAPE:
			e.release_focus()
			e.accept_event())
	e.text_submitted.connect(func(_text: String) -> void: _on_go())
	_page_macro.add_child(e)
	_go_field = e
	if small != null:
		_go_button = _small(_page_macro, small, GO_BUTTON_NODE, Locale.t("bot.go"), Vector2(bx, by))
		if _go_button != null:
			_go_button.pressed.connect(_on_go)

## Go, or Stop while the character is on its way.
func _on_go() -> void:
	if bot == null:
		return
	if String(bot.journey) == BotBuiltin.JOURNEY_GOING:
		bot.stop_going()
		_sync_go()
		return
	var answer := String(bot.go_to(_go_field.text if _go_field != null else ""))
	var words := answer.substr(7) if answer.begins_with("error: ") else answer
	_macro_say(Locale.t("bot.go_to", {"where": words.trim_suffix(".")}))
	_sync_go()

## How the order went changed: said in the note, but for "on the way",
## which the order's own words already said.
func _on_journey() -> void:
	_sync_go()
	var words := String(bot.journey) if bot != null else ""
	if words != "" and words != "no order" and words != BotBuiltin.JOURNEY_GOING:
		_macro_say(Locale.t("bot.go_to", {"where": words}))

func _sync_go() -> void:
	if _go_button != null and _builder != null:
		var going := bot != null and String(bot.journey) == BotBuiltin.JOURNEY_GOING
		_builder.set_button_text(_go_button, Locale.t("bot.stop") if going else Locale.t("bot.go"))

## The page shown: "macro", "status" or "profile" ("status" in round 912's
## window, which has no tabs).
func current_tab() -> String:
	if is_profile_page():
		return "profile"
	if is_macro_page():
		return "macro"
	return "status"

func is_macro_page() -> bool:
	return _page_macro != null and _page_macro.visible

## Shows one of the pages and lights its tab. Leaving the Profile page keeps
## its text (BotBuiltin.editor_text); the Macro page reads the profile again.
func show_tab(which: String) -> void:
	if _tabs.is_empty() or not TABS.has(which) or which == current_tab():
		return
	_page_macro.visible = which == "macro"
	_page_status.visible = which == "status"
	_page_profile.visible = which == "profile"
	_version.visible = which != "profile"
	for t in _tabs:
		MacroParts.set_tab(_tabs[t], t == which)
	if which == "profile":
		_enter_profile_page()
	elif which == "macro":
		macro_load()
	refresh()

## Round 916's call: the Profile page or the Status page.
func show_page(profile: bool) -> void:
	show_tab("profile" if profile else "status")

## Why the Macro page cannot edit the profile now, "" when it can.
func _macro_block() -> String:
	if bot == null:
		return Locale.t("bot.none")
	if not bool(bot.can_edit_fields()):
		return Locale.t("bot.library_cannot_change")
	if _profile_page_unsaved():
		return Locale.t("bot.profile_page_unsaved")
	return ""

## Whether the Profile page holds text of the player's that is not saved
## (the library's example, shown with no file, is not the player's).
func _profile_page_unsaved() -> bool:
	if not bool(bot.editor_unsaved()):
		return false
	return not (bot.editor_disk == null and String(bot.editor_text) == String(bot.example_profile()))

## Reads the profile's keys for the page: the saved file's, or with no file
## the library's example's (a change then saves them as the profile).
func macro_load() -> void:
	macro_ready = false
	if bot != null:
		bot.follow_character()
		if _stash_of != String(bot.profile_path):
			_stash_of = String(bot.profile_path)
			macro_stash = {}
	var why := _macro_block()
	var no_file := false
	if why == "":
		no_file = not bool(bot.profile_exists())
		var text := String(bot.example_profile()) if no_file else String(bot.read_profile()).replace("\r\n", "\n")
		var got: Dictionary = bot.profile_fields(text)
		if got.has("error"):
			why = Locale.t("bot.profile_unreadable", {"reason": String(got["error"]).trim_suffix(".")})
		else:
			macro_fields = got.get("fields", {})
			macro_ready = true
			_macro_comments = not no_file and _has_comments(text)
	_sync_boxes()
	for b in _macro_buttons.values():
		(b as BaseButton).disabled = not macro_ready
	if why != "":
		_macro_say(why)
	elif no_file:
		_macro_say(Locale.t("bot.example_settings" if String(bot.server_profile()) == "" else "bot.servers_settings"))
		_offer_old_profile()
	else:
		_macro_say(Locale.t("bot.saved_at_once", {"when": _next_start_words()}))

## Asks once a session whether a character without a profile starts from the
## one every character shared before round 1187. No leaves everything as it is.
func _offer_old_profile() -> void:
	var old := String(bot.old_profile())
	var path := String(bot.profile_path)
	if old == "" or not is_visible_in_tree() or bot.old_profile_offered.has(path):
		return
	bot.old_profile_offered[path] = true
	_ask(Locale.t(ASK_OLD), func() -> void:
		if String(bot.profile_path) != path or bool(bot.profile_exists()):
			return
		var why := String(bot.save_profile(old))
		macro_load()
		_macro_say(Locale.t("bot.copied") if why == "" else Locale.t("bot.not_copied", {"reason": why}))
		refresh())

## Whether a profile's text has a comment: a `#` outside a string on its
## line (TOML's multi-line strings are not looked into).
static func _has_comments(text: String) -> bool:
	for line in text.split("\n"):
		var quote := ""
		for i in line.length():
			var c := line[i]
			if quote != "":
				if c == quote and (quote == "'" or i == 0 or line[i - 1] != "\\"):
					quote = ""
			elif c == "\"" or c == "'":
				quote = c
			elif c == "#":
				return true
	return false

func _sync_boxes() -> void:
	for which in _macro_boxes:
		var box: BaseButton = _macro_boxes[which]
		MacroParts.set_on(box, macro_ready and MacroSpecs.section_on(macro_fields, which))
		box.disabled = not macro_ready

func _macro_say(line: String) -> void:
	if _macro_note != null:
		_macro_note.text = line
		HelpTips.set_tip(_macro_note, line)

func macro_note() -> String:
	return _macro_note.text if _macro_note != null else ""

## OURS: selecting a training place saves a profile setting. It never
## starts the bot or interrupts a trip already under way.
func set_training_place(point: Vector2i, region: int = 0) -> String:
	var block := _macro_block()
	if block != "":
		return block
	if settings_window() != null:
		return Locale.t("bot.close_settings_first")
	bot.follow_character()
	var text := String(bot.read_profile())
	var got: Dictionary = bot.profile_fields(text)
	if got.has("error"):
		return String(got["error"])
	var fields: Dictionary = got["fields"]
	var stash := macro_stash.duplicate(true)
	if not MacroSpecs.section_on(fields, "hunt"):
		MacroSpecs.set_section(fields, "hunt", true, stash)
	var area: Variant = MacroSpecs.get_at(fields, "hunt.area")
	var radius := float(MacroSpecs.RANGES[0])
	if area is Dictionary and area.has("radius"):
		radius = float(area.radius) / (10.0 if area.has("z") else 1.0)
	var circle := {"x": point.x, "y": point.y, "radius": radius}
	if region:
		circle = {"dungeon": region, "x": point.x, "z": point.y, "radius": radius * 10.0}
	MacroSpecs.set_at(fields, "hunt.area", circle)
	_macro_comments = _has_comments(text)
	var why := macro_write(fields)
	if why != "":
		return why
	macro_stash = stash
	macro_ready = true
	if is_profile_page():
		_set_field(String(bot.editor_text))
	if region:
		return Locale.t("bot.dungeon_place_saved", {"dungeon": region, "x": int(point.x), "z": int(point.y), "radius": str(radius)})
	return Locale.t("bot.place_saved", {"x": int(point.x), "y": int(point.y), "radius": str(radius)})

## Writes `fields` as the profile: the library makes the text and gives its
## verdict first, and a text it refuses is not written. "" when written,
## else why not. The Profile page's text follows the file.
func macro_write(fields: Dictionary) -> String:
	var got: Dictionary = bot.profile_text(MacroSpecs.wholes(fields))
	if got.has("error"):
		return String(got["error"]).trim_suffix(".")
	var text := String(got.get("text", ""))
	var verdict := String(bot.check_profile(text))
	if verdict != "":
		return verdict.trim_suffix(".")
	var why := String(bot.save_profile(text))
	if why != "":
		return why
	if bool(bot.editor_loaded):
		bot.editor_text = text
	bot.editor_disk = text
	macro_fields = fields
	_sync_boxes()
	var words := Locale.t("bot.saved_when", {"when": _next_start_words()})
	if _macro_comments:
		words += " " + Locale.t("bot.comments_lost")
		_macro_comments = false
	_macro_say(words)
	_after_note = words
	refresh()
	return ""

func _on_macro_box(which: String, on: bool) -> void:
	var box: BaseButton = _macro_boxes[which]
	if not macro_ready:
		MacroParts.set_on(box, not on)
		return
	var f: Dictionary = macro_fields.duplicate(true)
	var kept: Dictionary = macro_stash.duplicate(true)
	if not MacroSpecs.set_section(f, which, on, macro_stash):
		MacroParts.set_on(box, false)
		var attack_kept: bool = (macro_stash.get("skills", {}) as Dictionary).has("attack")
		if which == "skills" and attack_kept and not MacroSpecs.section_on(f, "hunt"):
			_macro_say(Locale.t("bot.auto_hunt_first"))
			return
		open_settings(which, true)
		var w := settings_window()
		if w != null:
			w.call("say", Locale.t("bot.choose_skills") if which == "skills" else Locale.t("bot.choose_party"))
		return
	var why := macro_write(f)
	if why != "":
		macro_stash = kept
		MacroParts.set_on(box, not on)
		_macro_say(Locale.t("bot.not_saved", {"reason": why}))

## Opens the settings window at a section's tab ("potion", "skills",
## "hunt", "party"), in this window's place: this window hides until it
## closes. `turn_on`: the section's switch asked for it (the skills or the
## party, which are chosen first), so its Save turns that section on. A
## switched-off section shows what it keeps (the stash).
func open_settings(which: String, turn_on: bool = false) -> void:
	close_settings(false)
	if not macro_ready:
		return
	var f: Dictionary = macro_fields.duplicate(true)
	for s in MacroSpecs.SWITCHED:
		var table := MacroSpecs.table_of(String(s))
		if not (f.get(table) is Dictionary) and macro_stash.get(table) is Dictionary:
			f[table] = (macro_stash[table] as Dictionary).duplicate(true)
	var attack := MacroSpecs.skill_list(f, "attack")
	var buffs := MacroSpecs.skill_list(f, "buffs")
	var kept: Dictionary = macro_stash.get("skills", {})
	if attack.is_empty() and kept.has("attack"):
		attack = kept["attack"]
	if buffs.is_empty() and kept.has("buffs"):
		buffs = kept["buffs"]
	var known: Array = known_skills.call() if known_skills.is_valid() else []
	var host: Node = get_parent() if get_parent() != null else self
	var form := MacroForm.new()
	form.name = SETTINGS_NODE
	host.add_child(form)
	if not form.build_form(_builder, macro_title(_builder), f, where_now, known, attack, buffs, which):
		host.remove_child(form)
		form.queue_free()
		_macro_say(Locale.t("bot.settings_not_built"))
		return
	form.saved.connect(func(out: Dictionary) -> void: _on_form_saved(form, out))
	form.closed.connect(func() -> void: _on_settings_closed(form))
	_pending_on = which if turn_on else ""
	_after_note = ""
	_settings = form
	form.centre()
	form.show()
	form.move_to_front()
	if visible:
		_swapping = true
		hide()
		_swapping = false

## The settings window has closed (Save, Cancel, its X, Escape): this
## window comes back, with what the last Save did, unless the closing was
## this window's own (it is being hidden or shown by itself).
func _on_settings_closed(form: HudWindow) -> void:
	if _settings != form:
		return
	_settings = null
	_pending_on = ""
	var words := _after_note
	_after_note = ""
	if _reshow:
		show()
		move_to_front()
		if words != "":
			_macro_say(words)

## The settings window's Save. A switched section (Auto-Potion, Auto-Hunt,
## Auto-Party) that is off keeps what was set for it, to be used when it is
## switched on, and it is not written. The skills' lists are written when
## they were changed: that is what turns Auto-Skills on (or off, both
## emptied); attack skills without Auto-Hunt are kept with it.
func _on_form_saved(form: MacroForm, out: Dictionary) -> void:
	var f := out.duplicate(true)
	var stash := macro_stash.duplicate(true)
	if form.skills != null and form.skills.changed():
		MacroSpecs.put_skills(f, form.skills.attack, form.skills.buffs)
		stash.erase("skills")
	var kept_now: Array = []
	for s in MacroSpecs.SWITCHED:
		var which := String(s)
		var table := MacroSpecs.table_of(which)
		if MacroSpecs.section_on(macro_fields, which) or which == _pending_on:
			if which == _pending_on and not (f.get(table) is Dictionary):
				f[table] = {}
			stash.erase(table)
			continue
		if f.get(table) is Dictionary:
			if stash.get(table) != f[table]:
				kept_now.append(_section_words(which))
			stash[table] = (f[table] as Dictionary).duplicate(true)
			f.erase(table)
	var why := macro_write(f)
	if why != "":
		form.say(Locale.t("bot.not_saved", {"reason": why}))
		return
	macro_stash = stash
	if not kept_now.is_empty():
		_after_note = Locale.t("bot.saved_kept", {"what": ", ".join(PackedStringArray(kept_now))})
	form.close()

func _section_words(which: String) -> String:
	for s in MacroSpecs.SECTIONS:
		if String(s[0]) == which:
			return _t(String(s[1]), String(s[2]))
	return which

## Closes the settings window that is open, unsaved; `reshow`: this window
## comes back (as after Cancel). True when there was one.
func close_settings(reshow: bool = true) -> bool:
	if _settings != null and is_instance_valid(_settings) and _settings.visible:
		_reshow = reshow
		_settings.call("close")
		_reshow = true
		_settings = null
		return true
	_settings = null
	return false

## The settings window open now, or null.
## Round 954: the server's skill state arrived (HudPanels asks for it when
## this window opens): an open settings window's acquired skills are filled
## again, and its "none known yet" line goes.
func skills_arrived() -> void:
	var form := settings_window() as MacroForm
	if form == null or form.skills == null or not known_skills.is_valid():
		return
	var before := form.skills.greeting()
	form.skills.set_known(known_skills.call())
	if before != "" and form.note() == before:
		form.say(form.skills.greeting())

func settings_window() -> HudWindow:
	return _settings if _settings != null and is_instance_valid(_settings) and _settings.visible else null

## QA and tests: the Macro page as it is.
func macro_state() -> Dictionary:
	var boxes := {}
	var badges := {}
	for which in _macro_boxes:
		boxes[which] = (_macro_boxes[which] as BaseButton).button_pressed
		badges[which] = String(_macro_boxes[which].call("badge")) if _macro_boxes[which].has_method("badge") else ""
	var settings := settings_window()
	return {
		"page": current_tab(),
		"ready": macro_ready,
		"boxes": boxes,
		"note": macro_note(),
		"settings": String(settings.name) if settings != null else "",
		"settings_tab": String(settings.call("tab_shown")) if settings != null else "",
		"badges": badges,
		"title": (get_node("TitleBar") as Label).text if get_node_or_null("TitleBar") != null else "",
	}

## One of the System layout's own controls at this window's rect.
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

## A page: a holder the size of the window that takes no click itself.
func _page(node_name: String) -> Control:
	var p := Control.new()
	p.name = node_name
	p.size = SIZE
	p.mouse_filter = Control.MOUSE_FILTER_IGNORE
	panel_root.add_child(p)
	return p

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

func _text(parent: Control, node_name: String, rect: Rect2) -> Label:
	var l := _label(node_name, rect)
	l.mouse_filter = Control.MOUSE_FILTER_PASS
	parent.add_child(l)
	return l

func _on_button() -> void:
	if bot != null:
		bot.toggle()

# --- the Profile page (round 916) ------------------------------------------------------

## The message boxes' small button's def, null when the archive has none.
func _small_def() -> UiLayoutParser.ControlDef:
	var layout := _builder.load_layout(SMALL_LAYOUT)
	var sec: UiLayoutParser.SectionDef = layout.get_section(SMALL_SECTION) if layout != null else null
	if sec == null or not sec.control_by_name.has(SMALL_BUTTON):
		return null
	return sec.control_by_name[SMALL_BUTTON]

## One small button with `caption` at `at`. It takes no keyboard focus: a
## click on it leaves the caret where it is (the field).
func _small(parent: Control, model: UiLayoutParser.ControlDef, node_name: String, caption: String, at: Vector2) -> BaseButton:
	var def := model.with_rect(Rect2i(Vector2i(at), Vector2i(SMALL_BUTTON_SIZE)))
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

func _build_profile_page(small: UiLayoutParser.ControlDef, right: float) -> void:
	_page_profile = _page(PAGE_PROFILE_NODE)
	_page_profile.visible = false
	# The mark, where the Status page shows the library's version.
	_mark = _text(_page_profile, MARK_NODE, Rect2(_version.position, _version.size))
	_mark.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_edit_status = _text(_page_profile, EDIT_STATUS_NODE, Rect2(TEXT_X, EDIT_STATUS_Y, right - TEXT_X, (TEXT_H + 1.0) * EDIT_STATUS_LINES + 2.0))
	_edit_status.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_edit_status.clip_text = false
	_edit_status.max_lines_visible = EDIT_STATUS_LINES
	# The field's backdrop: the message boxes' black square and its tile.
	var field := Rect2(TEXT_X, FIELD_Y, right - TEXT_X - SCROLL_W - 4.0, FIELD_H)
	var layout := _builder.load_layout(SMALL_LAYOUT)
	var fsec: UiLayoutParser.SectionDef = layout.get_section(FIELD_SECTION) if layout != null else null
	if fsec != null and fsec.control_by_name.has(FIELD_TILE) and fsec.control_by_name.has(FIELD_FRAME):
		_part(_page_profile, fsec, FIELD_TILE, "BotProfileFieldTile", Rect2i(field))
		_part(_page_profile, fsec, FIELD_FRAME, "BotProfileFieldFrame", Rect2i(field))
	_edit = TextEdit.new()
	_edit.name = EDIT_NODE
	_edit.position = field.position + FIELD_PAD
	_edit.size = field.size - FIELD_PAD * 2.0
	_edit.wrap_mode = TextEdit.LINE_WRAPPING_BOUNDARY
	for style in ["normal", "focus", "read_only"]:
		_edit.add_theme_stylebox_override(style, StyleBoxEmpty.new())
	style_field(_edit)
	if _builder.font_at(0) != null:
		_edit.add_theme_font_override("font", _builder.font_at(0))
	_edit.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	_edit.text_changed.connect(_on_edit_changed)
	_edit.gui_input.connect(_on_edit_input)
	_page_profile.add_child(_edit)
	# The chat's scroll bar, driving the field: its top is 16 under the
	# field's (the up arrow sits above it), as the log's.
	var bar_host := Control.new()
	bar_host.name = "BotProfileScroll"
	bar_host.position = Vector2(right - SCROLL_W, FIELD_Y + HudChat.SCROLL_BUTTON.y)
	bar_host.size = Vector2(SCROLL_W, FIELD_H - HudChat.SCROLL_BUTTON.y * 3.0)
	bar_host.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_page_profile.add_child(bar_host)
	OriginalScroll.attach_cif(_edit, _builder, bar_host, FIELD_H - HudChat.SCROLL_BUTTON.y * 3.0)
	_hint = _text(_page_profile, HINT_NODE, Rect2(TEXT_X, HINT_Y, right - TEXT_X, TEXT_H + 2.0))
	_hint.text = Locale.t(HINT_TEXT)
	# Save and Revert always; Check and Example when the library has them.
	var row: Array = [[SAVE_NODE, Locale.t("bot.save"), _on_save]]
	if bot != null and bool(bot.can_check()):
		row.append([CHECK_NODE, Locale.t("bot.check"), _on_check])
	if bot != null and bool(bot.has_example()):
		row.append([EXAMPLE_NODE, Locale.t("bot.example"), _on_example])
	row.append([REVERT_NODE, Locale.t("bot.revert"), _on_revert])
	var pitch := floorf((right - TEXT_X - SMALL_BUTTON_SIZE.x) / 3.0)
	for i in row.size():
		var b := _small(_page_profile, small, String(row[i][0]), String(row[i][1]), Vector2(TEXT_X + pitch * i, EDIT_BUTTONS_Y))
		if b == null:
			continue
		b.pressed.connect(row[i][2])
		match String(row[i][0]):
			SAVE_NODE:
				_save = b
			CHECK_NODE:
				_check = b
			EXAMPLE_NODE:
				_example = b
			REVERT_NODE:
				_revert = b

## The field's look and rules: CIFEdit's caret and mark colour on a
## TextEdit that keeps its selection and its editing keys. No menu on a
## right click and no middle-button paste, as every text line of the client
## (HelpTips, READ there).
static func style_field(edit: TextEdit) -> void:
	edit.context_menu_enabled = false
	edit.middle_mouse_paste_enabled = false
	edit.shortcut_keys_enabled = true
	edit.selecting_enabled = true
	if "emoji_menu_enabled" in edit:
		edit.set("emoji_menu_enabled", false)
	edit.caret_blink = true
	edit.caret_blink_interval = CifEdit.CARET_BLINK_SEC
	edit.highlight_current_line = false
	edit.highlight_all_occurrences = false
	edit.add_theme_constant_override("caret_width", CifEdit.CARET_WIDTH)
	edit.add_theme_constant_override("line_spacing", 2)
	for c in ["font_color", "caret_color", "font_readonly_color", "font_selected_color"]:
		edit.add_theme_color_override(c, Color.WHITE)
	edit.add_theme_color_override("selection_color", CifEdit.MARK_COLOUR)
	edit.add_theme_color_override("background_color", Color(0, 0, 0, 0))

## Escape in the field gives the keyboard back to the game and closes
## nothing (the signal runs before TextEdit's own handling and before
## HudPanels' Escape).
func _on_edit_input(event: InputEvent) -> void:
	var key := event as InputEventKey
	if key != null and key.pressed and key.keycode == KEY_ESCAPE and not key.ctrl_pressed and not key.alt_pressed:
		_edit.release_focus()
		_edit.accept_event()

func is_profile_page() -> bool:
	return _page_profile != null and _page_profile.visible

## The file's text now, with one kind of line end; null when there is none.
func _read_disk():
	if not bool(bot.profile_exists()):
		return null
	return String(bot.read_profile()).replace("\r\n", "\n")

## The Profile page comes into view. The first time in a session the field
## is filled: with the file, or with no file the library's example (not
## saved, and marked so). Later the kept text stays, unless it was the
## file's own and the file has changed since (written by hand outside).
func _enter_profile_page() -> void:
	if bot == null or _edit == null:
		return
	bot.follow_character()
	var disk = _read_disk()
	if not bool(bot.editor_loaded):
		bot.editor_loaded = true
		bot.editor_disk = disk
		if disk != null:
			_set_field(String(disk))
			_say(Locale.t("bot.is_saved_profile"))
		else:
			var example := String(bot.example_profile())
			_set_field(example)
			_say(Locale.t("bot.no_profile_example") if example != ""
				else Locale.t("bot.no_profile_write"))
		return
	var was_file: bool = bot.editor_disk != null and String(bot.editor_text) == String(bot.editor_disk)
	var changed_outside: bool = (disk == null) != (bot.editor_disk == null) or (disk != null and String(disk) != String(bot.editor_disk))
	bot.editor_disk = disk
	if changed_outside and was_file and disk != null:
		_set_field(String(disk))
		_say(Locale.t("bot.file_changed"))
	elif _edit.text != String(bot.editor_text):
		_set_field(String(bot.editor_text))
	else:
		_update_mark()

## Puts `text` in the field (not typed: the undo history starts again).
func _set_field(text: String) -> void:
	_edit.text = text
	_edit.clear_undo_history()
	_edit.set_caret_line(0)
	_edit.set_caret_column(0)
	_on_edit_changed()

func _on_edit_changed() -> void:
	if bot != null:
		bot.editor_text = _edit.text
	_update_mark()

## TextEdit tells of a typed change at the frame's end (text_changed is
## queued): a button pressed in that same frame takes the field as it is.
func _sync() -> void:
	if bot != null and _edit != null and is_profile_page():
		bot.editor_text = _edit.text

func _update_mark() -> void:
	if _mark == null or bot == null:
		return
	if bool(bot.editor_unsaved()):
		_mark.text = Locale.t(MARK_UNSAVED)
	else:
		_mark.text = Locale.t(MARK_SAVED) if bot.editor_disk != null else ""

## The Profile page's status line; the whole sentence is its help too, for
## one longer than the line's four rows.
func _say(line: String) -> void:
	_edit_status.text = line
	_edit_status.tooltip_text = line

## What a saved profile means for a bot that is on, or off.
func _next_start_words() -> String:
	if int(bot.state) != BotBuiltin.State.OFF:
		return Locale.t("bot.next_start_running")
	return Locale.t("bot.next_start")

## Save: the file is written whatever the text (a player may stop half-way),
## then the library's verdict on it, when the library gives one.
func _on_save() -> void:
	_sync()
	var text := _edit.text
	var err := String(bot.save_profile(text))
	if err != "":
		_say(Locale.t("bot.not_saved", {"reason": err}))
		return
	bot.editor_disk = text
	_update_mark()
	if text.strip_edges() == "":
		_say(Locale.t("bot.saved_empty"))
	elif not bool(bot.can_check()):
		_say(Locale.t("bot.saved_when", {"when": _next_start_words()}))
	else:
		var verdict := String(bot.check_profile(text))
		if verdict == "":
			_say(Locale.t("bot.saved_good", {"when": _next_start_words()}))
		else:
			_say(Locale.t("bot.saved_bad", {"reason": verdict.trim_suffix(".")})
				+ (" " + Locale.t("bot.running_keeps") if int(bot.state) != BotBuiltin.State.OFF else ""))
	refresh()

## Check: the verdict, nothing written.
func _on_check() -> void:
	_sync()
	var verdict := String(bot.check_profile(_edit.text))
	var unsaved := " " + Locale.t("bot.it_is_not_saved") if bool(bot.editor_unsaved()) else ""
	if verdict == "":
		_say(Locale.t("bot.good") + unsaved)
	else:
		_say(Locale.t("bot.not_right", {"reason": verdict.trim_suffix(".")}) + unsaved)

## Example: the library's example into the field; over text of the
## player's own it asks first.
func _on_example() -> void:
	_sync()
	var example := String(bot.example_profile())
	if _edit.text.strip_edges() != "" and _edit.text != example:
		_ask(Locale.t(ASK_EXAMPLE), _put_example)
	else:
		_put_example()

func _put_example() -> void:
	_set_field(String(bot.example_profile()))
	_say(Locale.t("bot.example_unsaved") if bool(bot.editor_unsaved()) else Locale.t("bot.example_saved"))

## Revert: the file is read again (with no file, the example comes back);
## over changes that would be lost it asks first.
func _on_revert() -> void:
	_sync()
	var disk = _read_disk()
	var back := String(disk) if disk != null else String(bot.example_profile())
	if bool(bot.editor_unsaved()) and _edit.text != back and _edit.text.strip_edges() != "":
		_ask(Locale.t(ASK_REVERT), _do_revert)
	else:
		_do_revert()

func _do_revert() -> void:
	var disk = _read_disk()
	bot.editor_disk = disk
	if disk != null:
		_set_field(String(disk))
		_say(Locale.t("bot.read_again"))
	else:
		_set_field(String(bot.example_profile()))
		_say(Locale.t("bot.example_again") if _edit.text != "" else Locale.t("bot.no_profile"))

## The client's question box with Yes and No; `on_yes` runs on Yes. One at
## a time: a new question takes the place of an open one.
func _ask(message: String, on_yes: Callable) -> void:
	if _ask_box != null and is_instance_valid(_ask_box):
		_ask_box.close()
	_ask_box = null
	var box := PartyMatchConfirm.new()
	if not box.build(_builder, message):
		box.queue_free()
		_say(Locale.t("bot.question_failed"))
		return
	box.name = ASK_NODE
	box.confirmed.connect(on_yes)
	# Beside the window (in HudPanels, as its other question boxes), in the
	# middle of the screen.
	var host: Node = get_parent() if get_parent() is Control else self
	host.add_child(box)
	box.global_position = ((get_viewport_rect().size - box.size) / 2.0).floor()
	if host != self and host.has_method("_message_box_sounds"):
		host.call("_message_box_sounds", box)
	_ask_box = box

## The open question box, or null.
func ask_box() -> PartyMatchConfirm:
	return _ask_box if _ask_box != null and is_instance_valid(_ask_box) and _ask_box.visible and not _ask_box.is_queued_for_deletion() else null

# --- what it shows ---------------------------------------------------------------------

## The status line, the button's caption, the profile's lines, the
## behaviours and the log, from the bot as it is now.
func refresh() -> void:
	if bot == null or _status == null:
		return
	_status.text = Locale.t("bot.status", {"status": String(bot.status_text())})
	if _builder != null:
		_builder.set_button_text(_button, Locale.t("bot.start") if int(bot.state) == BotBuiltin.State.OFF else Locale.t("bot.stop"))
	_version.text = OBotLibrary.version()
	var path := String(bot.profile_path)
	var where := ProjectSettings.globalize_path(path)
	_profile.text = Locale.t("bot.profile_file", {"file": where})
	if _tabs.is_empty():
		_file.text = Locale.t("bot.file_there") if FileAccess.file_exists(path) \
			else Locale.t("bot.file_missing")
	elif bool(bot.editor_unsaved()) and FileAccess.file_exists(path):
		_file.text = Locale.t("bot.file_unsaved")
	elif FileAccess.file_exists(path):
		_file.text = Locale.t("bot.file_saved")
	else:
		_file.text = Locale.t("bot.file_none")
	var names: PackedStringArray = bot.behaviours
	var reading := int(bot.state) == BotBuiltin.State.ON and not bool(bot.files_read)
	_behaviours.text = Locale.t("bot.behaviours", {"list": Locale.t("bot.reading_files") if reading else (", ".join(names) if not names.is_empty() else "-")})
	_update_mark()
	_lay_stats()
	_lay_log()

## Round 919: the figures' rows, "Time 2:00     Kills 15 (450/h)"; a figure
## the library does not give is left out. With none (before the first start,
## or from a library without them) the first row says so.
func _lay_stats() -> void:
	if bot == null or _stats.is_empty():
		return
	var got := {}
	var pairs = bot.get("stats")
	if pairs is Array:
		for pair in pairs:
			got[String(pair[0])] = String(pair[1])
	for i in _stats.size():
		var parts := PackedStringArray()
		for what in STATS_ROWS[i]:
			if got.has(what):
				parts.append("%s %s" % [Locale.t(STATS_TEXTS[what]), got[what]])
		_stats[i].text = STATS_GAP.join(parts)
	if got.is_empty():
		_stats[0].text = Locale.t(STATS_NONE)

## QA and tests: the figures' rows as shown.
func shown_stats() -> PackedStringArray:
	var out := PackedStringArray()
	for s in _stats:
		out.append(s.text)
	return out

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

## The wheel over the window scrolls the log (on the Status page; the
## Profile page's field scrolls itself).
func _gui_input(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb != null and mb.pressed and (mb.button_index == MOUSE_BUTTON_WHEEL_UP or mb.button_index == MOUSE_BUTTON_WHEEL_DOWN):
		if current_tab() == "status":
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

## QA and tests: the Profile page as it is (empty when the window has none).
func profile_state() -> Dictionary:
	if _page_profile == null:
		return {}
	_sync()
	_update_mark()
	var buttons: Array = []
	for b in [_save, _check, _example, _revert]:
		if b != null and b.is_visible_in_tree():
			buttons.append("%s@%d" % [b.name, roundi(b.position.x)])
	return {
		"page": current_tab(),
		"text": _edit.text,
		"lines": _edit.get_line_count(),
		"caret": [_edit.get_caret_line(), _edit.get_caret_column()],
		"focus": _edit.has_focus(),
		"mark": _mark.text,
		"verdict": _edit_status.text,
		"buttons": buttons,
		"ask": ask_box() != null,
		"scroll": int(_edit.get_v_scroll_bar().value),
		"scroll_max": int(maxf(0.0, _edit.get_v_scroll_bar().max_value - _edit.get_v_scroll_bar().page)),
	}
