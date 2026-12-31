extends Control
class_name HudSystemMessage

## The system message window, bottom right (round 639;
## docs/protocol/system_message.md has every address).
##
## READ. Interface child 0x44 (68) is ginterface.txt's
## `GDR_SYSTEM_MESSAGE_VIEW`, a `CIFSystemMessage` (rect 0,552,350,126).
## Its Create (0x7bc150) loads `resinfo\ifsystemmessage.txt` and keeps
##
##   +0x378  GDR_SYETEM_MESSAGE_CHATOPTION_BTN  (ID 13, chat_filter_button.ddj, 337,0)
##   +0x37c  GDR_SYETEM_MESSAGE_SIZE_BTN        (ID 15, chat_zoom.ddj, 337,265)
##   +0x380  GDR_SYETEM_MESSAGE_OPTBOARD        (ID 50, a CIFChatOptionBoard)
##   +0x388  GDR_SYETEM_MESSAGE_VSCROLL         (ID 24, 337,37,16,195)
##   +0x384  GDR_SYETEM_MESSAGE_TEXTBOX         (ID 19, a CIFTextBox, 10,15,316,252)
##
## (the layout's own spelling, SYETEM) over three bands of `chat_window.ddj`
## (IDs 5, 6, 7), the chat's art. The text box gets the chat's settings: a
## 14-pixel pitch (0x638c20(0xe)), 100 lines (+0x3a0), lines stacked from
## the bottom (0x638b50(1)), wrapped with the hanging indent (0x64e380(1));
## its scroll bar starts at the bottom (0x65a5c0(999)). Create sets no hover
## colour (the chat's 0x638cf0 call has no counterpart here), so no hover
## bar is drawn (INFERRED that none shows without it).
##
## **Size modes (0x7b87a0).** The constructor (0x7b8450) starts at mode m = 2
## (+0x370 = 2) with m * 3 = 6 rows (+0x374). The size button's handler
## (0x7b89c0, the message map at 0xebf330: ID 15) steps m by one and wraps 7
## to 1, so the modes are 1..6. For mode m, with the screen W x H:
##
##   window     x = W - 0x165 (357), y = H - 0x177 (375) + (6 - m) * 42,
##              height (H - 0x5a) - y = 285 - (6 - m) * 42 -- its bottom at H - 90
##   text box   316 x m * 42, m * 3 rows
##   scroll bar length m * 42 - 57, hidden in mode 1 (0x7b888e)
##   BG_MID     335 x m * 42 + 25; BG_DOWN right under it; the size button
##              bottom-aligned to BG_DOWN.
##
## Mode 6 is the layout's own geometry (285 = 4 + 277 + 4; the scroll bar's
## 195 = 6 * 42 - 57).
##
## **The add (0x7781b0(type, text)).** A line is dropped unless 0x7b85f0
## passes its type: types 0 and 6 always; 1..5 and 7 by the filter board's
## five checkboxes (CIFChatOptionBoard +0x36c..+0x37c, IDs 10..14: GAIN,
## FIGHT, STATUS, PARTY, GAME, with 7 sharing GAME's); any other type never
## (the switch's default returns 0). Its colour is 0xffbacff2 for type 6 and
## 0xffdbc99b for everything else. The checkboxes start checked (the CIFCheckBox
## constructor 0x656c70 sets +0x36c = 1) and the board's Create (0x7a95f0)
## loads them from `Setting\chop.dat` (5 bytes), and with no file unchecks
## only FIGHT.
##
## **The board (round 1168).** `resinfo\ifchatoptionboard.txt` over the board's
## own art, a piece of window_all.ddj; each box is com_checkbutton_off.ddj with
## the mark over it (CIFCheckBox::Create, 0x656f90). The filter button shows or
## hides it (0x7b8680). A click on any box saves all five (0x7a9510, in the
## board's message map 0xd71710..). A box decides about lines still to come;
## the ones in the window stay. The two buttons have tooltips (0x7bc2ec..).

const UiBuilder = preload("res://scripts/ui/ui_builder.gd")

const LAYOUT_PATH := "resinfo\\ifsystemmessage.txt"
const BOARD_PATH := "resinfo\\ifchatoptionboard.txt"
const CHECK_OFF := "interface\\ifcommon\\com_checkbutton_off.ddj"
const REGISTRY_NAME := "GDR_SYSTEM_MESSAGE_VIEW"
## Fallback width (the registry's 350) when the registry is unreadable.
const SIZE_WIDTH := 350.0

# --- The message types (READ: 0x7b85f0, 0x7781b0, the callers) -------------

## Always shown, tan: errors (0x778190's error codes), notices, the chat's
## own refusals from the server (0x877340), the camera-view line (0x780420).
const TYPE_ALWAYS := 0
## The GAIN checkbox: experience, skill experience, gold and item pickups
## (Client_ApplyExpAndLevelUp 0x8a97c0, 0x87ba20, 0x8a70d0).
const TYPE_GAIN := 1
## The FIGHT (battle) checkbox; unchecked with no chop.dat.
const TYPE_FIGHT := 2
## The STATUS checkbox (UI_STATE 0x7836d0's curse release, for one).
const TYPE_STATUS := 3
## The PARTY checkbox: party joins and leaves (UI_PARTY 0x886b10) and the
## chat's party/guild/academy refusals (0x7ad400).
const TYPE_PARTY := 4
## The GAME checkbox (equip refusals, deals, job guild, ...).
const TYPE_GAME := 5
## Always shown, blue: the one caller is the guide line CGInterface's vslot 5
## writes (0x789e53), gated by an option.
const TYPE_GUIDE := 6
## Filtered with GAME (0x7b85f0's case 7).
const TYPE_GAME2 := 7

const COLOR_DEFAULT := 0xffdbc99b
const COLOR_GUIDE := 0xffbacff2

## The filter checkboxes' defaults with no Setting\chop.dat (0x7a95f0):
## every one checked but FIGHT.
const FILTER_DEFAULTS := {TYPE_GAIN: true, TYPE_FIGHT: false, TYPE_STATUS: true, TYPE_PARTY: true,
	TYPE_GAME: true}

## The board's boxes in chop.dat's order: [control, type].
const FILTER_BOXES := [["GDR_COB_CB_GAIN", TYPE_GAIN], ["GDR_COB_CB_FIGHT", TYPE_FIGHT],
	["GDR_COB_CB_STATUS", TYPE_STATUS], ["GDR_COB_CB_PARTY", TYPE_PARTY], ["GDR_COB_CB_GAME", TYPE_GAME]]
const BUTTON_TIPS := {
	"GDR_SYETEM_MESSAGE_CHATOPTION_BTN": ["UIIT_STT_MESSAGE_FILTERING", "Message filtering"],
	"GDR_SYETEM_MESSAGE_SIZE_BTN": ["UIIT_STT_TOGGLE_CHATING_WINDOW_SETING", "Extend/lessen chatting window"],
}

# --- Geometry (READ: 0x7b87a0, 0x7b89c0, the constructor 0x7b8450) ---------

const MODE_DEFAULT := 2
const MODE_MIN := 1
const MODE_MAX := 6
const MODE_STEP := 42
const ROWS_PER_MODE := 3
const RIGHT_INSET := 0x165
const TOP_FROM_BOTTOM := 0x177
const BOTTOM_INSET := 0x5a
const LIST_WIDTH := 316.0
const SCROLL_TOP := Vector2(337, 37)
const SCROLL_BUTTON := Vector2(16, 16)
const MAX_LINES := 100
const LINE_PITCH := 14

const BG_MID := "GDR_SYETEM_MESSAGE_BG_MID"
const BG_DOWN := "GDR_SYETEM_MESSAGE_BG_DOWN"
const BG_UP := "GDR_SYETEM_MESSAGE_BG_UP"
const TEXTBOX := "GDR_SYETEM_MESSAGE_TEXTBOX"
const VSCROLL := "GDR_SYETEM_MESSAGE_VSCROLL"
const SIZE_BTN := "GDR_SYETEM_MESSAGE_SIZE_BTN"
const FILTER_BTN := "GDR_SYETEM_MESSAGE_CHATOPTION_BTN"
const OPTBOARD := "GDR_SYETEM_MESSAGE_OPTBOARD"

# --- Auto-hide (round 641; docs/protocol/system_message.md "Auto-hide") ----
#
# READ. CGInterface's update (CGInterface::vslot_012, 0x77b385..0x77b3db)
# runs every frame and fetches child 0x44 (this window). With the game
# option at settings+7 set (0x4f9d00 -> CGame 0xeece80 + 0x543), the frame
# is shown while 0x7b85a0 holds -- the mouse inside the window's rect
# (0xb8f3d0, both edges inclusive), or the filter board shown (+0x61,
# 0xb8f530) and the mouse inside its rect -- and hidden otherwise; with the
# option clear, it is shown whenever it is not. Decided every frame: no
# delay and no fade. The frame (0x7b84e0(show), state kept at +0x36c) is
# the three bands (IDs 5, 6, 7), the filter button (+0x378), the size
# button (+0x37c), the scroll bar (+0x388) unless mode 1, and the board
# (+0x380) only when it is shown; the text box (+0x384) is never touched, so
# the lines stay, with their shadow and no background. A mode change
# (0x7b87a0, 0x7b8885) shows the scroll bar only while the frame is shown.
#
# Retail's toggle is that option: the Game options' checkbox
# UIIT_MSG_SYSTEM_WND_HIDEMSG "System UI Autohide" (0x600140 lists it,
# entry +0x197c <-> settings+7 in 0x5fddd0 / 0x5f6a30; CIFOption_Game
# 0x6efe60 / 0x6f0210 read and write it through checkbox 4), saved in
# Setting\SROptionSet.dat as tag 0x7d8 (0x502680's handler 0x502cb2 reads
# one byte to +7; 0x5f7ce0 saves). Its default with no file is OPEN; the
# box's file (a private server's client) holds 1 (MEASURED).
#
# Round 1094: the Game tab has the row (GameOptions "system_autohide", on by
# default as 0x7776c0 has it).
const FRAME_NODES := [BG_UP, BG_MID, BG_DOWN, FILTER_BTN, SIZE_BTN]

var _builder: UiBuilder
var _root: Control
var _list: HudChat.ChatList
var _scroll: HudChat.ChatScroll
var _font: Font
var _font_size := 12
## The size mode, 1..6.
var mode := MODE_DEFAULT
## The filter checkboxes: type -> shown (FILTER_DEFAULTS).
var filters := FILTER_DEFAULTS.duplicate()
## Every line added and every line dropped, for the log and the tests:
## {type, text, shown}.
var history: Array = []
## Whether the frame is shown now (+0x36c; see "Auto-hide" above).
var frame_shown := true

func _init(builder: UiBuilder = null) -> void:
	_builder = builder

func setup() -> void:
	var w := SIZE_WIDTH
	if _builder != null:
		var reg := _builder.window_def(REGISTRY_NAME)
		if reg != null and reg.rect.size.x > 0:
			w = float(reg.rect.size.x)
	size = Vector2(w, float(mode_geometry(mode)["height"]))
	custom_minimum_size = size
	# Clicks on the window stay in it (the chat's rule, HudChat.setup).
	mouse_filter = Control.MOUSE_FILTER_STOP
	if _builder != null:
		_font = _builder.font_at(0)
		_font_size = UiBuilder.FONT_SIZES[0]
	if _font == null:
		_font = ThemeDB.fallback_font
	if _builder != null:
		# The file has no #ifdef branches, so it is read as it stands.
		var layout := _builder.load_layout(LAYOUT_PATH)
		if layout != null:
			_root = _builder.build_section(layout, "Create")
	if _root == null:
		# No archive: a bare list, so lines are still kept (tests).
		_root = Control.new()
		_root.name = "Create"
		_root.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_root)
	UiBuilder.settle_authored_rects(_root)
	_install_list()
	_install_scroll()
	var size_btn := _root.get_node_or_null(SIZE_BTN) as BaseButton
	if size_btn != null:
		size_btn.pressed.connect(cycle_mode)
		size_btn.focus_mode = Control.FOCUS_NONE
	var filter_btn := _root.get_node_or_null(FILTER_BTN) as BaseButton
	if filter_btn != null:
		filter_btn.focus_mode = Control.FOCUS_NONE
		filter_btn.pressed.connect(toggle_board)
	_build_board()
	for n in BUTTON_TIPS:
		var tip: Array = BUTTON_TIPS[n]
		HelpTips.set_tip(_root.get_node_or_null(n) as Control, _text(tip[0], tip[1]))
	# The layout's scroll control is a plain container; ChatScroll draws and
	# takes the input (HudChat's reason: at its layout height it would lie
	# over the size button in the small modes).
	var vscroll := _root.get_node_or_null(VSCROLL) as Control
	if vscroll != null:
		vscroll.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var watch := HudChat.FrameWatch.new()
	watch.name = "FrameWatch"
	watch.target = self
	add_child(watch)
	_apply_mode(mode)

# --- The filter board (round 1168) ------------------------------------------

## Whether a click on a box is kept for the next run (use_saved_filters).
var _keep_filters := false

func _build_board() -> void:
	var board := _root.get_node_or_null(OPTBOARD) as Control
	if board == null or _builder == null:
		return
	board.mouse_filter = Control.MOUSE_FILTER_STOP
	var layout := _builder.load_layout(LAYOUT_PATH)
	var section := layout.get_section("Create") if layout != null else null
	if section != null:
		for def: UiLayoutParser.ControlDef in section.controls:
			if def.name == OPTBOARD and def.ddj != "":
				var art := TextureRect.new()
				art.name = "Art"
				art.texture = _builder.load_texture_region(def.ddj, def.uv_lt, def.uv_rb)
				art.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
				art.mouse_filter = Control.MOUSE_FILTER_IGNORE
				art.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
				board.add_child(art)
	var file := _builder.load_layout(BOARD_PATH)
	var body := _builder.build_section(file, "Create") if file != null else null
	if body == null:
		return
	body.mouse_filter = Control.MOUSE_FILTER_IGNORE
	board.add_child(body)
	UiBuilder.settle_authored_rects(body)
	for row in FILTER_BOXES:
		var holder := body.get_node_or_null(row[0]) as Control
		if holder == null:
			continue
		var type: int = row[1]
		var box := _builder.make_checkbox(holder, CHECK_OFF, bool(filters[type]))
		box.focus_mode = Control.FOCUS_NONE
		box.toggled.connect(func(on: bool) -> void: _filter_clicked(type, on))
		_boxes[type] = box

func _text(key: String, fallback: String) -> String:
	var t := _builder.resolve_text(key) if _builder != null else key
	return fallback if t == "" or t == key else t

## Type -> its check box on the board.
var _boxes: Dictionary = {}

## 0x7b8680: the filter button.
func toggle_board() -> void:
	var board := _root.get_node_or_null(OPTBOARD) as CanvasItem if _root != null else null
	if board != null:
		board.visible = not board.visible

func _filter_clicked(type: int, on: bool) -> void:
	filters[type] = on
	if _keep_filters:
		ClientSettings.set_value(ClientSettings.SECTION_UI, ClientSettings.KEY_SYSTEM_FILTERS, filter_list())

## The five boxes as chop.dat has them.
func filter_list() -> Array:
	return FILTER_BOXES.map(func(row: Array) -> bool: return bool(filters[row[1]]))

## Sets the boxes from a saved list; anything but five entries is no file.
func set_filter_list(saved: Variant) -> void:
	if not (saved is Array) or (saved as Array).size() != FILTER_BOXES.size():
		return
	for i in FILTER_BOXES.size():
		var type: int = FILTER_BOXES[i][1]
		filters[type] = bool(saved[i])
		if _boxes.has(type):
			var box: TextureButton = _boxes[type]
			box.set_pressed_no_signal(filters[type])
			(box.get_node("GDR_STATIC_SELECTED") as CanvasItem).visible = filters[type]

## Loads the last run's boxes and keeps every click from now on.
func use_saved_filters() -> void:
	set_filter_list(ClientSettings.get_value(ClientSettings.SECTION_UI, ClientSettings.KEY_SYSTEM_FILTERS, []))
	_keep_filters = true

# --- Auto-hide (0x77b385, 0x7b85a0, 0x7b84e0) --------------------------------

## The update's frame test, every frame: the real mouse against the window.
func _process(_delta: float) -> void:
	update_frame(get_global_mouse_position())

## OURS: a mouse event also runs the test at once, at its own position
## (HudChat.FrameWatch, added in setup), as the chat's does.

## One pass of CGInterface's update for this window, with the mouse at
## `point` (global).
func update_frame(point: Vector2) -> void:
	var want := frame_wanted(point) if GameOptions.on("system_autohide") else true
	if want != frame_shown:
		set_frame_shown(want)

## 0x7b85a0: the mouse inside the window's rect, or inside the filter board
## while the board is shown.
func frame_wanted(point: Vector2) -> bool:
	if HudChat._inside(get_global_rect(), point):
		return true
	var board := _root.get_node_or_null(OPTBOARD) as Control if _root != null else null
	return board != null and board.visible and HudChat._inside(board.get_global_rect(), point)

## The window keeps a click on its inclusive edges, as 0xb8f3d0 does
## (HudChat._has_point).
func _has_point(point: Vector2) -> bool:
	return HudChat._inside(Rect2(Vector2.ZERO, size), point)

## 0x7b84e0(show).
func set_frame_shown(show: bool) -> void:
	if show != frame_shown and is_inside_tree() and HudChat.frame_log():
		print("SYSTEM FRAME %s rect=%s" % ["shown" if show else "hidden", get_global_rect()])
	frame_shown = show
	if _root == null:
		return
	for n in FRAME_NODES:
		var c := _root.get_node_or_null(n) as CanvasItem
		if c != null:
			c.visible = show
	if mode != MODE_MIN:
		_set_scroll_visible(show)
	var board := _root.get_node_or_null(OPTBOARD) as CanvasItem
	if board != null and board.visible:
		board.visible = show

func _set_scroll_visible(v: bool) -> void:
	var vscroll := _root.get_node_or_null(VSCROLL) as CanvasItem if _root != null else null
	if vscroll != null:
		vscroll.visible = v
	if _scroll != null:
		_scroll.visible = v

func _install_list() -> void:
	var box := _root.get_node_or_null(TEXTBOX) as Control
	_list = HudChat.ChatList.new()
	_list.name = "Messages"
	_list.font = _font
	_list.font_size = _font_size
	_list.hover_enabled = false
	_list.markable = true
	_list.message_copied.connect(DisplayServer.clipboard_set)
	_list.max_lines = MAX_LINES
	_list.mouse_filter = Control.MOUSE_FILTER_PASS
	_list.changed.connect(_sync_scroll)
	if box != null:
		_list.set_anchors_preset(Control.PRESET_FULL_RECT)
		box.add_child(_list)
	else:
		_list.position = Vector2(10, 15)
		_list.size = Vector2(LIST_WIDTH, MODE_DEFAULT * MODE_STEP)
		_root.add_child(_list)

func _install_scroll() -> void:
	_scroll = HudChat.ChatScroll.new()
	_scroll.name = "SystemScroll"
	if _builder != null:
		_scroll.up_texture = _builder.load_texture(HudChat.ARROW_UP_DDJ)
		_scroll.down_texture = _builder.load_texture(HudChat.ARROW_DOWN_DDJ)
		_scroll.bar_texture = _builder.load_texture(HudChat.SCROLL_BAR_DDJ)
		_scroll.thumb_texture = _builder.load_texture(HudChat.SCROLL_THUMB_DDJ)
	_scroll.position = SCROLL_TOP - Vector2(0, SCROLL_BUTTON.y)
	_scroll.moved.connect(func(pos: int) -> void: _list.set_first(pos))
	_root.add_child(_scroll)

# --- Geometry ---------------------------------------------------------------

## Mode m's geometry, window-local (0x7b87a0; see the class comment).
static func mode_geometry(m: int) -> Dictionary:
	var mm := clampi(m, MODE_MIN, MODE_MAX)
	return {
		"height": 285 - (MODE_MAX - mm) * MODE_STEP,
		"list_h": mm * MODE_STEP,
		"rows": mm * ROWS_PER_MODE,
		"scroll_len": mm * MODE_STEP - 57,
		"scroll_shown": mm != 1,
		"mid_h": mm * MODE_STEP + 25,
		"down_y": mm * MODE_STEP + 29,
	}

## Where 0x7b87a0 puts the window on a W x H screen: x = W - 357, y =
## H - 375 + (6 - m) * 42, the height up to H - 90.
static func screen_rect(m: int, screen: Vector2) -> Rect2:
	var g := mode_geometry(m)
	var y := screen.y - TOP_FROM_BOTTOM + (MODE_MAX - clampi(m, MODE_MIN, MODE_MAX)) * MODE_STEP
	return Rect2(screen.x - RIGHT_INSET, y, SIZE_WIDTH, float(g["height"]))

## Anchors the window to the screen's bottom-right corner at 0x7b87a0's
## offsets: its left edge 357 in from the right, its bottom 90 up from the
## bottom, whatever the screen size (the function runs again on a resolution
## change, 0x79f030).
func anchor_bottom_right() -> void:
	# Taken first: each anchor change keeps the window where it is on screen
	# by moving its offsets, which changes `size` until all four are set.
	var w := size.x
	var h := size.y
	anchor_left = 1.0
	anchor_right = 1.0
	anchor_top = 1.0
	anchor_bottom = 1.0
	grow_horizontal = Control.GROW_DIRECTION_BEGIN
	grow_vertical = Control.GROW_DIRECTION_BEGIN
	offset_left = -RIGHT_INSET
	offset_right = -RIGHT_INSET + w
	offset_bottom = -BOTTOM_INSET
	offset_top = -BOTTOM_INSET - h
	_apply_mode(mode)

## The size button (0x7b89c0): the next mode, 6 wrapping to 1.
func cycle_mode() -> void:
	var m := mode + 1
	if m > MODE_MAX:
		m = MODE_MIN
	print("SYSTEM WINDOW MODE %d -> %d" % [mode, m])
	_apply_mode(m)

func set_mode(m: int) -> void:
	_apply_mode(clampi(m, MODE_MIN, MODE_MAX))

## Lays the window out for mode m; the bottom edge stays where it is (the
## client puts it at H - 90 in every mode). Anchored bottom-right by
## World3D, so the height grows upward through offset_top.
func _apply_mode(m: int) -> void:
	mode = clampi(m, MODE_MIN, MODE_MAX)
	var g := mode_geometry(mode)
	var h := float(g["height"])
	if anchor_bottom == 1.0:
		# Anchored (anchor_bottom_right): the bottom stays, the top moves.
		custom_minimum_size = Vector2(offset_right - offset_left, h)
		offset_top = offset_bottom - h
	else:
		custom_minimum_size = Vector2(size.x, h)
		size = Vector2(size.x, h)
	_place(BG_MID, -1, float(g["mid_h"]))
	_place(BG_DOWN, float(g["down_y"]))
	_place(TEXTBOX, -1, float(g["list_h"]))
	var btn := _root.get_node_or_null(SIZE_BTN) as Control if _root != null else null
	if btn != null:
		var bh := btn.size.y
		if btn.has_meta(UiBuilder.AUTHORED_RECT_META):
			bh = (btn.get_meta(UiBuilder.AUTHORED_RECT_META) as Rect2).size.y
		_place(SIZE_BTN, float(g["down_y"]) + 4.0 - bh)
	if _list != null:
		_list.rows = int(g["rows"])
		if _list.get_parent() == _root:
			_list.size.y = float(g["list_h"])
	var shown := bool(g["scroll_shown"])
	var vscroll := _root.get_node_or_null(VSCROLL) as Control if _root != null else null
	if vscroll != null and shown:
		_place(VSCROLL, -1, float(g["scroll_len"]))
	# 0x7b8885: the scroll bar's visibility is set only while the frame is
	# shown -- hidden in mode 1, shown otherwise.
	if frame_shown:
		_set_scroll_visible(shown)
	if _scroll != null:
		_scroll.length = maxf(0.0, float(g["scroll_len"]))
		_scroll.size = Vector2(SCROLL_BUTTON.x, SCROLL_BUTTON.y * 3 + _scroll.length)
		_scroll.queue_redraw()
	# 0x7b87a0 ends by scrolling to 999, the bottom.
	if _list != null:
		_list.scroll_to_bottom()
	_sync_scroll()

func _place(control_name: String, y: float, h: float = -1.0) -> void:
	if _root == null:
		return
	var c := _root.get_node_or_null(control_name) as Control
	if c == null:
		return
	var r := Rect2(c.position, c.size)
	if c.has_meta(UiBuilder.AUTHORED_RECT_META):
		r = c.get_meta(UiBuilder.AUTHORED_RECT_META)
	if y >= 0.0:
		r.position.y = y
	if h >= 0.0:
		r.size.y = h
	c.set_meta(UiBuilder.AUTHORED_RECT_META, r)
	c.position = r.position
	c.size = r.size

# --- Lines ------------------------------------------------------------------

## Whether 0x7b85f0 lets a line of `type` in.
func passes(type: int) -> bool:
	match type:
		TYPE_ALWAYS, TYPE_GUIDE:
			return true
		TYPE_GAIN, TYPE_FIGHT, TYPE_STATUS, TYPE_PARTY, TYPE_GAME:
			return bool(filters.get(type, true))
		TYPE_GAME2:
			return bool(filters.get(TYPE_GAME, true))
	return false

## 0x7781b0's colour: blue for type 6, tan for the rest.
static func color_for(type: int) -> Color:
	return HudChat.argb(COLOR_GUIDE if type == TYPE_GUIDE else COLOR_DEFAULT)

## 0x7781b0(type, text): the line is added when the filter passes it. Line
## breaks inside the text are dropped (OURS: the text box's handling of one
## was not read; the chat drops them, 0x876930).
func add_message(type: int, text: String) -> bool:
	var line := text.replace("\r", "").replace("\n", " ")
	var shown := passes(type) and line != ""
	history.append({"type": type, "text": line, "shown": shown})
	while history.size() > MAX_LINES * 4:
		history.pop_front()
	print("SYSLOG [%d]%s %s" % [type, "" if shown else " (filtered)", line])
	if shown and _list != null:
		_list.add_line(line, color_for(type))
	return shown

## The messages the window holds, oldest first: {text, color}.
func messages() -> Array:
	return _list.messages.duplicate() if _list != null else []

## The wrapped lines, oldest first: {text, color}.
func lines() -> Array:
	return _list.lines.duplicate() if _list != null else []

func list() -> HudChat.ChatList:
	return _list

func scroll_bar() -> HudChat.ChatScroll:
	return _scroll

func _sync_scroll() -> void:
	if _scroll != null and _list != null:
		_scroll.set_range(_list.max_first(), _list.first)

## One line per wheel notch, as the chat (OURS there too).
func _gui_input(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed or _list == null:
		return
	if mb.button_index == MOUSE_BUTTON_WHEEL_UP:
		_list.set_first(_list.first - 1)
		accept_event()
	elif mb.button_index == MOUSE_BUTTON_WHEEL_DOWN:
		_list.set_first(_list.first + 1)
		accept_event()
