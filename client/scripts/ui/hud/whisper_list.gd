extends RefCounted

## The chat's whisper list (CIFWhisperList, GDR_WHISPERLIST, ID 51; round
## 1168): the names of everyone the player whispered to or got a whisper from,
## opened by the chat's whisper button (0x7a99d0). READ:
## - `resinfo\\ifwhisperlist.txt` over the window's own art, a piece of
##   window_all.ddj;
## - a name is added once and never the player's own (0x7acfd0, 0x7bc910), when
##   a whisper is typed (0x7add83) or arrives (0x8770bf); past 30 the oldest
##   goes;
## - Create (0x7bcc30): 7 rows, 18 apart, the text 6 right and 3 down in its
##   row, white, the row under the mouse in 0x66ff8400 over its whole height;
## - a new name scrolls the list to its end; the wheel moves it (0x7bc820);
## - a click on a name puts "$name " into the chat line and the keyboard on it
##   (0x7bcb70, the text box's row message 0x806d); the list stays open.

const UiBuilder = preload("res://scripts/ui/ui_builder.gd")
const UiLayoutParser = preload("res://scripts/ui/ui_layout_parser.gd")

const PickRows = preload("res://scripts/ui/hud/pick_rows.gd")
const LAYOUT_PATH := "resinfo\\ifwhisperlist.txt"
const NAMES_MAX := 30
const ROWS := 7
const PITCH := 18
const TEXT_AT := Vector2(6, 3)
const HOVER := 0x66ff8400

signal name_picked(who: String)

var names: PackedStringArray:
	get: return _view.entries
var _box: Control
var _view := PickRows.new()
var _scroll: HudChat.ChatScroll

## Fills the chat's own list control `box`.
func build(builder: UiBuilder, box: Control, art: UiLayoutParser.ControlDef, font: Font, font_size: int) -> void:
	_box = box
	box.visible = false
	box.mouse_filter = Control.MOUSE_FILTER_STOP
	if art != null and art.ddj != "":
		var back := TextureRect.new()
		back.name = "Art"
		back.texture = builder.load_texture_region(art.ddj, art.uv_lt, art.uv_rb)
		back.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		back.mouse_filter = Control.MOUSE_FILTER_IGNORE
		back.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		box.add_child(back)
	var layout := builder.load_layout(LAYOUT_PATH)
	var body := builder.build_section(layout, "Create") if layout != null else null
	if body == null:
		return
	box.add_child(body)
	UiBuilder.settle_authored_rects(body)
	var title := body.get_node_or_null("GDR_LIST_TITLE") as Control
	if title != null:
		title.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var place := body.get_node_or_null("GDR_LIST_WHISPERLIST") as Control
	if place != null:
		_view.name = "Names"
		_view.rows = ROWS
		_view.pitch = PITCH
		_view.text_at = TEXT_AT
		_view.bar = HOVER
		_view.full_bar = true
		_view.row_pressed.connect(func(i: int) -> void: name_picked.emit(_view.entries[i]))
		_view.font = font
		_view.font_size = font_size
		_view.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		place.add_child(_view)
	var bar := body.get_node_or_null("GDR_CHAT_VSCROLL") as Control
	if bar != null:
		bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
		_scroll = HudChat.ChatScroll.new()
		_scroll.name = "Scroll"
		_scroll.up_texture = builder.load_texture(HudChat.ARROW_UP_DDJ)
		_scroll.down_texture = builder.load_texture(HudChat.ARROW_DOWN_DDJ)
		_scroll.bar_texture = builder.load_texture(HudChat.SCROLL_BAR_DDJ)
		_scroll.thumb_texture = builder.load_texture(HudChat.SCROLL_THUMB_DDJ)
		_scroll.length = bar.size.y
		_scroll.position = bar.position - Vector2(0, HudChat.SCROLL_BUTTON.y)
		_scroll.size = Vector2(HudChat.SCROLL_BUTTON.x, HudChat.SCROLL_BUTTON.y * 3 + bar.size.y)
		_scroll.moved.connect(scroll_to)
		body.add_child(_scroll)
	box.gui_input.connect(_wheel)

func toggle() -> void:
	if _box != null:
		_box.visible = not _box.visible
		# INFERRED: a window shown comes to the front; the chat's lists would
		# otherwise take its clicks.
		_box.move_to_front()

func shown() -> bool:
	return _box != null and _box.visible

func add(who: String, own: String) -> void:
	if who == "" or who == own or names.has(who):
		return
	if _view.entries.size() >= NAMES_MAX:
		_view.entries.remove_at(0)
	_view.entries.append(who)
	scroll_to(_view.first_max())

func scroll_to(pos: int) -> void:
	_view.scroll_to(pos)
	if _scroll != null:
		_scroll.set_range(_view.first_max(), _view.first)

func _notification(what: int) -> void:
	if what == NOTIFICATION_PREDELETE and is_instance_valid(_view) and not _view.is_inside_tree() and _view.get_parent() == null:
		_view.free()

func _wheel(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	if mb.button_index == MOUSE_BUTTON_WHEEL_UP:
		scroll_to(_view.first - 1)
		_box.accept_event()
	elif mb.button_index == MOUSE_BUTTON_WHEEL_DOWN:
		scroll_to(_view.first + 1)
		_box.accept_event()
