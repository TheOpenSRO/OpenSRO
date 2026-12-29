extends HudWindow
class_name MacroParts

## Round 922 (OURS): the parts the Macro window and its settings windows are
## made of, all the client's own, as the Bot window's (BotWindow, READ
## there):
## - the frame: the System window's registry entry (GDR_SYSTEM) at the
##   window's size, with CIFMainFrame's caption, drag strip and close
##   button, and ifsystemwnd.txt's inner frame and tile;
## - the big button: that layout's GDR_SYSTEM_BTN_OPTION; the small one the
##   message boxes' 76x24 GDR_SIMPLE_BTN_OK;
## - a check box: UiBuilder.make_checkbox with com_checkbutton_off / _on;
## - a radio button: com_radiobutton_off / _on (PartyMatchBox's, 16x16);
## - an edit line: CifEdit on the message boxes' black square and its tile
##   (MsgBoxTaxModify), as the Bot window's Profile field;
## - text: the client's UI face at its index-0 size, white.

const CHECK_OFF := "interface\\ifcommon\\com_checkbutton_off.ddj"
const RADIO_ON := "interface\\ifcommon\\com_radiobutton_on.ddj"
const RADIO_OFF := "interface\\ifcommon\\com_radiobutton_off.ddj"
const TAB_ON := "interface\\ifcommon\\com_tab_on.ddj"
const TAB_OFF := "interface\\ifcommon\\com_tab_off.ddj"
const BOX := 16.0
const EDIT_H := 15.0
const HEADING_COLOUR := Color(1.0, 0.85, 0.45)

var _sec: UiLayoutParser.SectionDef = null
var _small_model: UiLayoutParser.ControlDef = null
var _field_sec: UiLayoutParser.SectionDef = null

## The frame at `window_size`, titled `title`. False when the archive has no
## System window to take the parts from.
func build_frame(builder: UiBuilder, window_size: Vector2, title: String, node_name: String) -> bool:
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
	var small_layout := builder.load_layout(BotWindow.SMALL_LAYOUT)
	var small_sec: UiLayoutParser.SectionDef = small_layout.get_section(BotWindow.SMALL_SECTION) if small_layout != null else null
	if small_sec == null or not small_sec.control_by_name.has(BotWindow.SMALL_BUTTON):
		return false
	_small_model = small_sec.control_by_name[BotWindow.SMALL_BUTTON]
	_field_sec = small_layout.get_section(BotWindow.FIELD_SECTION)
	if _field_sec != null and not (_field_sec.control_by_name.has(BotWindow.FIELD_FRAME) and _field_sec.control_by_name.has(BotWindow.FIELD_TILE)):
		_field_sec = null
	custom_minimum_size = window_size
	size = window_size
	_add_registry_frame(reg)
	panel_root = Control.new()
	panel_root.name = node_name
	panel_root.size = window_size
	panel_root.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(panel_root)
	var inset := BotWindow.FRAME_INSET
	var under := BotWindow.TILE_UNDER
	_part(panel_root, _sec, BotWindow.MODEL_TILE, node_name + "Tile", Rect2i(int(inset.x + under), int(inset.y + under),
		int(window_size.x - (inset.x + under) * 2.0), int(window_size.y - inset.y - BotWindow.FRAME_BOTTOM - under * 2.0)))
	_part(panel_root, _sec, BotWindow.MODEL_FRAME, node_name + "Frame", Rect2i(int(inset.x), int(inset.y),
		int(window_size.x - inset.x * 2.0), int(window_size.y - inset.y - BotWindow.FRAME_BOTTOM)))
	_add_title_bar(title)
	return true

## One of a layout's controls at `rect`, taking no click.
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

## A line of text in the client's face.
func label(parent: Control, node_name: String, rect: Rect2, text: String = "", colour: Color = Color.WHITE) -> Label:
	var l := Label.new()
	l.name = node_name
	l.position = rect.position
	l.size = rect.size
	l.clip_text = true
	l.vertical_alignment = VERTICAL_ALIGNMENT_TOP
	l.mouse_filter = Control.MOUSE_FILTER_PASS
	l.add_theme_color_override("font_color", colour)
	var font := _builder.font_at(0) if _builder != null else null
	if font != null:
		l.add_theme_font_override("font", font)
	l.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	l.text = text
	parent.add_child(l)
	return l

## How wide `text` is in the client's face.
func text_width(text: String) -> float:
	var font := _builder.font_at(0) if _builder != null else null
	if font == null:
		return 7.0 * text.length()
	return font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, UiBuilder.FONT_SIZES[0]).x

## A tab: the skill window's com_tab art (SkillBoard._tab) stretched to
## `rect`, its title centred both ways.
func tab(parent: Control, node_name: String, rect: Rect2, title: String, selected: bool) -> TextureButton:
	var b := TextureButton.new()
	b.name = node_name
	b.ignore_texture_size = true
	b.stretch_mode = TextureButton.STRETCH_SCALE
	b.focus_mode = Control.FOCUS_NONE
	b.position = rect.position
	b.size = rect.size
	b.set_meta("tab_on", _builder.load_texture(TAB_ON))
	b.set_meta("tab_off", _builder.load_texture(TAB_OFF))
	var l := label(b, "Title", Rect2(Vector2.ZERO, rect.size), title)
	l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	l.mouse_filter = Control.MOUSE_FILTER_IGNORE
	set_tab(b, selected)
	parent.add_child(b)
	return b

## Lights a tab or puts it out.
static func set_tab(b: BaseButton, selected: bool) -> void:
	var tb := b as TextureButton
	if tb == null:
		return
	tb.texture_normal = tb.get_meta("tab_on" if selected else "tab_off")
	tb.set_meta("selected", selected)

## The small button with `caption` at `at`.
func small_button(parent: Control, node_name: String, caption: String, at: Vector2) -> BaseButton:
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

## A check box at `at`, with `text` beside it (a click on the text toggles
## the box too).
func check_box(parent: Control, node_name: String, at: Vector2, text: String, on: bool, width: float = 0.0) -> TextureButton:
	var holder := Control.new()
	holder.name = node_name + "Holder"
	holder.position = at
	holder.size = Vector2(BOX, BOX)
	holder.mouse_filter = Control.MOUSE_FILTER_IGNORE
	parent.add_child(holder)
	var box := _builder.make_checkbox(holder, CHECK_OFF, on)
	box.name = node_name
	box.focus_mode = Control.FOCUS_NONE
	if text != "":
		var w := width if width > 0.0 else text_width(text) + 4.0
		var l := label(parent, node_name + "Text", Rect2(at.x + BOX + 5.0, at.y + 1.0, w, BOX), text)
		l.mouse_filter = Control.MOUSE_FILTER_STOP
		l.gui_input.connect(func(e: InputEvent) -> void:
			var mb := e as InputEventMouseButton
			if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
				# A toggle button's button_pressed tells `toggled` itself.
				box.button_pressed = not box.button_pressed)
	return box

static func is_on(box: BaseButton) -> bool:
	return box != null and box.button_pressed

## Sets a check box without telling `toggled` (its mark follows).
static func set_on(box: BaseButton, on: bool) -> void:
	if box == null:
		return
	box.set_pressed_no_signal(on)
	var mark := box.get_node_or_null("GDR_STATIC_SELECTED") as CanvasItem
	if mark != null:
		mark.visible = on
	box.queue_redraw()

## Where a row of boxes with `labels` beside them goes from `at`, wrapping
## before `right`: one position per label, and the height taken last.
func flow(labels: Array, at: Vector2, right: float, pitch: float) -> Array:
	var out: Array = []
	var x := at.x
	var y := at.y
	for i in labels.size():
		var w := BOX + 5.0 + text_width(String(labels[i])) + 12.0
		if x > at.x and x + w > right:
			x = at.x
			y += pitch
		out.append(Vector2(x, y))
		x += w
	out.append(y - at.y + pitch)
	return out

## A row of check boxes, one per label; returns [boxes, the height taken].
func check_row(parent: Control, node_name: String, at: Vector2, labels: Array, on: Array, right: float, pitch: float) -> Array:
	var places := flow(labels, at, right, pitch)
	var boxes: Array[TextureButton] = []
	for i in labels.size():
		boxes.append(check_box(parent, "%s%d" % [node_name, i], places[i], String(labels[i]), bool(on[i])))
	return [boxes, places[-1]]

## A row of radio buttons from `at`, one of `labels` chosen; they wrap
## before `right`. Returns [buttons, the height they took].
func radio_row(parent: Control, node_name: String, at: Vector2, labels: Array, chosen: int, right: float, pitch: float) -> Array:
	var on_tex := _builder.load_texture(RADIO_ON)
	var off_tex := _builder.load_texture(RADIO_OFF)
	var buttons: Array[TextureButton] = []
	var places := flow(labels, at, right, pitch)
	for i in labels.size():
		var x: float = places[i].x
		var y: float = places[i].y
		var w := BOX + 5.0 + text_width(String(labels[i])) + 12.0
		var b := TextureButton.new()
		b.name = "%s%d" % [node_name, i]
		b.position = Vector2(x, y)
		b.size = Vector2(BOX, BOX)
		b.focus_mode = Control.FOCUS_NONE
		b.texture_normal = on_tex if i == chosen else off_tex
		parent.add_child(b)
		buttons.append(b)
		var l := label(parent, "%s%dText" % [node_name, i], Rect2(x + BOX + 5.0, y + 1.0, w - BOX - 5.0, BOX), String(labels[i]))
		l.mouse_filter = Control.MOUSE_FILTER_STOP
		var pick := func() -> void:
			for j in buttons.size():
				buttons[j].texture_normal = on_tex if j == i else off_tex
				buttons[j].set_meta("chosen", j == i)
		b.pressed.connect(pick)
		l.gui_input.connect(func(e: InputEvent) -> void:
			var mb := e as InputEventMouseButton
			if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
				pick.call())
		b.set_meta("chosen", i == chosen)
	return [buttons, places[-1]]

## Which of a radio row's buttons is chosen; -1 for none.
static func radio_choice(buttons: Array) -> int:
	for i in buttons.size():
		if bool((buttons[i] as Control).get_meta("chosen", false)):
			return i
	return -1

## Chooses button `i` of a radio row.
static func radio_choose(buttons: Array, i: int) -> void:
	if i >= 0 and i < buttons.size():
		(buttons[i] as BaseButton).pressed.emit()

## An edit line at `rect` on the message boxes' black square.
func edit_line(parent: Control, node_name: String, rect: Rect2, text: String) -> CifEdit:
	if _field_sec != null:
		_part(parent, _field_sec, BotWindow.FIELD_TILE, node_name + "Tile", Rect2i(rect))
		_part(parent, _field_sec, BotWindow.FIELD_FRAME, node_name + "Frame", Rect2i(rect))
	# The line as tall as the client's own one-line edits (15 px: the
	# captcha's GDR edit, Rect 95x15), in the middle of the square; the rect
	# is recorded as the layout's, which CifEdit lays its text by.
	var e := CifEdit.new()
	e.name = node_name
	var line := Rect2(rect.position + Vector2(4, floorf((rect.size.y - EDIT_H) / 2.0)), Vector2(rect.size.x - 8.0, EDIT_H))
	e.position = line.position
	e.size = line.size
	e.set_meta(UiBuilder.AUTHORED_RECT_META, line)
	CifEdit.style(e, Color.WHITE)
	var font := _builder.font_at(0) if _builder != null else null
	if font != null:
		e.add_theme_font_override("font", font)
	e.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	e.text = text
	# Escape in the line gives the keyboard back to the game and closes
	# nothing (as the Bot window's Profile field, round 916).
	e.gui_input.connect(func(ev: InputEvent) -> void:
		var key := ev as InputEventKey
		if key != null and key.pressed and key.keycode == KEY_ESCAPE:
			e.release_focus()
			e.accept_event())
	parent.add_child(e)
	return e

## A text by its key in the player's text table; `fallback` when the table
## has none.
func text_of(key: String, fallback: String) -> String:
	if key.begins_with("macro."):
		return Locale.t(key)
	if key == "" or _builder == null:
		return fallback
	var t := _builder.resolve_text(key)
	return fallback if t == "" or t == key or t == "0" else t
