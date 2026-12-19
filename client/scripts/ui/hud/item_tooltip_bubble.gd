extends Control
class_name ItemTooltipBubble

## The item tooltip window, CNIFHelperBubbleWindow (round 731;
## docs/protocol/item_tooltip.md §1). It replaces Godot's `tooltip_text` for
## every item: that popup is its own sub-window, drawn in Godot's default face
## at 1x and magnified by the UI scale, so at the user's DPI 2.0 it was blurry,
## grey and frameless. This one is a Control in the HUD's own canvas, its text
## in the client's face at FontIndex 0's 12 px through round 672's crisp path,
## so a glyph pixel is whole at every UI scale.
##
## Geometry, each with its source:
##   - the frame: com_tooltip_corner.ddj (8x8, the TOP-LEFT corner) and
##     com_tooltip_edge.ddj (8x4, the LEFT edge, outside in: black, light
##     blue, navy, two dark lines, fill), all eight border widths 8 (READ,
##     0x496b0f..0x496bc4; the orientation MEASURED from the decoded texels:
##     the corner's transparent pixels are its top-left);
##   - the lines: 18 px apart, 14 when the box holds one line (READ, 0x496c90,
##     `+0x374 = (lines != 1) * 4 + 14`); the width the widest line's (READ);
##   - the text's pen at the frame's inner edge, 8 px in, its cap top 3 px
##     below the line's top (MEASURED in XjjJyA5.png: the outer black column
##     at x 346, the first glyph column at 355 after a 1-px bearing, the
##     name's cap top at 239 for the box's top at 228); so its baseline is 12
##     px below the line's top (cap top 3 + a 9-row cap), and each label is
##     placed by that baseline -- line_top + 12 - the face's ascent -- so
##     any face the client loads (Tahoma, or the disclosed Arial fallback a
##     Linux client gets) sits where the original's text sits;
##   - the name icon, com_itemsign.ddj (GDR_ITEMNAME_L, 12x12), at the name
##     line's start; the name is padded with spaces past it (READ, 0x776d20:
##     it adds ceil(12 / space) + 1 spaces -- 16 px at 12 px, MEASURED: the
##     name's first glyph at x 370 = 354 + 16);
##   - every text pixel has a black drop shadow one pixel right and down
##     (MEASURED: #010101 under and right of every glyph pixel, at text
##     colours drawn exact -- the text is opaque);
##   - the frame and fill drawn at alpha 200/255 (MEASURED: 0.77-0.78 from
##     three texels over known ground -- the fill over the screen's black
##     #010101 rows reads #131931 = 0.78 x (24,32,65); the light-blue and
##     black edge columns over #292929 read 0.78. The byte at +0x131 that
##     holds it is not read: the 200 is the measured ratio, INFERRED as a
##     byte);
##   - font 3 (name, seal, set, advanced elixir) is the same face emboldened:
##     the same 9-row cap height with 2-px stems against 1-px (MEASURED); the
##     client's own bold face (weight 600) is not loaded here, so it is drawn
##     with FontVariation's embolden. Grayscale coverage lets us keep
##     small counters open with a lighter stroke.
##
## The placement: READ in round 848 (place()), agreeing with round 731's
## measurement -- right of the hovered slot, top aligned with it, x 346 after
## a slot ending at 345. OURS: the frame's NEAREST filter, so its 1-px lines
## stay whole at UI scale 2.0.

const CORNER_DDJ := "interface\\ifcommon\\com_tooltip_corner.ddj"
const EDGE_DDJ := "interface\\ifcommon\\com_tooltip_edge.ddj"
const ITEM_SIGN_DDJ := "interface\\ifcommon\\com_itemsign.ddj"
const FRAME := 8
const LINE_HEIGHT := 18
const LINE_HEIGHT_SINGLE := 14
const ICON_SIZE := 12
## The text's baseline below its line's top (MEASURED, see above).
const BASELINE := 12
const WINDOW_ALPHA := 200.0 / 255.0
## The fill where no texture is available (a test without an archive): the
## edge's own fill texel, A1R5G5B5 (3, 4, 8) (MEASURED).
const FILL_FALLBACK := Color8(24, 32, 65)
const SHADOW := Color(0, 0, 0)
## FontVariation embolden for font 3: FreeType widens each glyph by
## embolden x size x 4 / 64 px (READ, TextServerAdvanced::_ensure_glyph), so
## 1.4 at 12 px is 1.05 px -- one more pixel of stem (OURS).
const BOLD_EMBOLDEN := 1.05

var _builder: UiBuilder
var _font: Font
var _bold: Font
var _size := UiBuilder.FONT_SIZES[0]
var _tex := {}
var _fill := FILL_FALLBACK
# OURS. Give item descriptions room for a sentence, while keeping short
# stat lines and the original single-line style at their natural width.
const ITEM_WRAP := 320.0
const GUTTER := 4.0
const SCROLL_STEP := 3
var _original: Array = []
var _lines: Array = []
var _anchor := Rect2()
var _view := Rect2()
var _preferred := 0.0
var _offset := 0
var _capacity := 0
var _tracks_source := false
var _canvas_anchor := false
var _labels: Array[Label] = []
var _icon: TextureRect
## Round 786: a sign on more than one row (the skill tooltip's condition
## headers, SkillTooltipLines) -- the first is _icon, the rest pooled here.
var _icons: Array[TextureRect] = []
var _sign: Texture2D = null
var _line_height := LINE_HEIGHT
## The control the bubble describes; it closes when that one leaves the screen.
var source: Control = null
## Whether the bubble hides itself when the cursor enters it (_process);
## HelpTips, which re-shows by the frame, does that test itself.
var hide_under_cursor := true

func _init(builder: UiBuilder = null) -> void:
	name = "ItemTooltipBubble"
	_builder = builder
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	top_level = true
	z_index = 4000
	z_as_relative = false
	visible = false
	set_process_input(false)
	texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	self_modulate = Color(1, 1, 1, WINDOW_ALPHA)
	_font = builder.font_at(0) if builder != null else null
	if _font == null:
		_font = ThemeDB.fallback_font
	# Round 760: through FontOversampling, so the stroke is 4.2.2's at every
	# UI scale (4.7.2 keys embolden by the oversampled size).
	_bold = FontOversampling.bold(_font, BOLD_EMBOLDEN)
	_load_frame()
	_sign = builder.load_texture(ITEM_SIGN_DDJ) if builder != null else null
	_icon = _new_icon("ItemSign")

func _new_icon(n: String) -> TextureRect:
	var r := TextureRect.new()
	r.name = n
	r.mouse_filter = Control.MOUSE_FILTER_IGNORE
	r.stretch_mode = TextureRect.STRETCH_KEEP
	r.texture = _sign
	r.visible = false
	add_child(r)
	return r

func _load_frame() -> void:
	if _builder == null:
		return
	var corner := _builder.load_image(CORNER_DDJ)
	var edge := _builder.load_image(EDGE_DDJ)
	if corner == null or edge == null:
		return
	_fill = edge.get_pixel(edge.get_width() - 1, 0)
	_tex["tl"] = ImageTexture.create_from_image(corner)
	var c := corner.duplicate() as Image
	c.flip_x()
	_tex["tr"] = ImageTexture.create_from_image(c)
	c = corner.duplicate() as Image
	c.flip_y()
	_tex["bl"] = ImageTexture.create_from_image(c)
	c = c.duplicate() as Image
	c.flip_x()
	_tex["br"] = ImageTexture.create_from_image(c)
	_tex["l"] = ImageTexture.create_from_image(edge)
	var e := edge.duplicate() as Image
	e.flip_x()
	_tex["r"] = ImageTexture.create_from_image(e)
	# The top: the left edge turned so its outside (column 0) is row 0.
	var t := edge.duplicate() as Image
	t.rotate_90(CLOCKWISE)
	_tex["t"] = ImageTexture.create_from_image(t)
	var b := t.duplicate() as Image
	b.flip_y()
	_tex["b"] = ImageTexture.create_from_image(b)

## The pixel width of a line's text in its face.
func text_width(line: Dictionary) -> float:
	var f: Font = _bold if line.get("bold", false) else _font
	return f.get_string_size(String(line["text"]), HORIZONTAL_ALIGNMENT_LEFT, -1, _size).x

## The name's indent: ceil(icon / space) + 1 spaces (READ, 0x776d20).
func icon_indent() -> float:
	var sp := _font.get_string_size(" ", HORIZONTAL_ALIGNMENT_LEFT, -1, _size).x
	if sp <= 0.0:
		return ICON_SIZE + 4.0
	return (ceilf(ICON_SIZE / sp) + 1.0) * sp

## Shows `lines` (ItemTooltipLines.compose) beside `anchor`, a rect in this
## canvas's coordinates (the hovered slot's), for `from`.
## Width is a preference in HUD units. A resized or scaled viewport
## can narrow the box, or give a tall description room for fewer breaks.
func show_lines(lines: Array, anchor: Rect2, from: Control = null, wrap_width: float = 0.0) -> void:
	if lines.is_empty():
		hide_bubble()
		return
	if not visible or from != source or from == null:
		_offset = 0
	_original = lines
	source = from
	_anchor = anchor
	_preferred = wrap_width if wrap_width > 0.0 else ITEM_WRAP
	_tracks_source = from != null and from.is_inside_tree()
	_canvas_anchor = _tracks_source and anchor == HelpTips.canvas_rect(from) and anchor != from.get_global_rect()
	_layout()

func _layout() -> void:
	_view = _view_rect()
	var available := _view.size - Vector2.ONE * (FRAME * 2 + GUTTER * 2)
	var side := floorf(maxf(_anchor.position.x - _view.position.x, _view.end.x - _anchor.end.x) - FRAME * 2 - GUTTER)
	var above_below := maxf(_anchor.position.y - _view.position.y, _view.end.y - _anchor.end.y)
	# A wide control (e.g. a table row) can leave little room on either
	# side. Prefer the space above or below it in that case.
	var stack := side < minf(_preferred, 200.0) and above_below >= 3 * LINE_HEIGHT + FRAME * 2 + GUTTER
	var limit := maxf(1.0, floorf(available.x if stack or side < 48 else minf(side, available.x)))
	var height := minf(available.y, above_below - FRAME * 2 - GUTTER) if stack else available.y
	_capacity = maxi(1, floori(height / LINE_HEIGHT))
	var width := minf(_preferred, limit)
	_lines = wrapped(_original, width)
	# Widen a long list of stats before paging it, without stretching
	# paragraphs across an ultrawide display.
	var wider := minf(limit, maxf(ITEM_WRAP, width * 1.5))
	if _lines.size() > _capacity and wider > width:
		_lines = wrapped(_original, wider)
	_offset = clampi(_offset, 0, maxi(0, _lines.size() - _capacity))
	_line_height = LINE_HEIGHT if _lines.size() != 1 else LINE_HEIGHT_SINGLE
	# Keep the frame fixed while scrolling, including on the last page.
	var widest := 0.0
	for row in _lines:
		widest = maxf(widest, text_width(row) + (icon_indent() if row.get("icon", false) else 0.0))
	size = Vector2(ceilf(widest), mini(_lines.size(), _capacity) * _line_height) + Vector2.ONE * (FRAME * 2)
	position = place(_anchor, size, _view)
	visible = true
	set_process_input(_lines.size() > _capacity)
	_paint_rows()

func _paint_rows() -> void:
	var lines := _lines.slice(_offset, _offset + _capacity)
	var signs := 0
	for i in lines.size():
		var l: Dictionary = lines[i]
		var label: Label
		if i < _labels.size():
			label = _labels[i]
		else:
			label = Label.new()
			label.mouse_filter = Control.MOUSE_FILTER_IGNORE
			label.vertical_alignment = VERTICAL_ALIGNMENT_TOP
			label.add_theme_color_override("font_shadow_color", SHADOW)
			label.add_theme_constant_override("shadow_offset_x", 1)
			label.add_theme_constant_override("shadow_offset_y", 1)
			label.add_theme_constant_override("shadow_outline_size", 0)
			label.add_theme_font_size_override("font_size", _size)
			label.add_theme_stylebox_override("normal", StyleBoxEmpty.new())
			UiBuilder.crisp_text(label)
			add_child(label)
			_labels.append(label)
		label.visible = true
		label.text = String(l["text"])
		label.add_theme_font_override("font", _bold if l.get("bold", false) else _font)
		label.add_theme_color_override("font_color", l["color"])
		var x := FRAME + (icon_indent() if l.get("icon", false) else 0.0)
		var face: Font = _bold if l.get("bold", false) else _font
		label.position = Vector2(x, FRAME + i * _line_height + BASELINE - roundf(face.get_ascent(_size)))
		label.size = Vector2(maxf(text_width(l), 1.0) + 2.0, _line_height)
		if l.get("icon", false):
			var sign := _sign_for(signs)
			signs += 1
			sign.visible = sign.texture != null
			sign.position = Vector2(FRAME, FRAME + i * _line_height)
			sign.size = Vector2(ICON_SIZE, ICON_SIZE)
	for j in range(lines.size(), _labels.size()):
		_labels[j].visible = false
	_icon.visible = _icon.visible and signs > 0
	for k in range(maxi(signs - 1, 0), _icons.size()):
		_icons[k].visible = false
	queue_redraw()

# Keep the cursor on the source. The bubble itself ignores mouse events.
func _input(event: InputEvent) -> void:
	if not visible or _lines.size() <= _capacity or not event.is_pressed():
		return
	var step := 0
	if event is InputEventMouseButton:
		if event.button_index == MOUSE_BUTTON_WHEEL_DOWN:
			step = SCROLL_STEP
		elif event.button_index == MOUSE_BUTTON_WHEEL_UP:
			step = -SCROLL_STEP
	elif event is InputEventKey:
		if event.keycode == KEY_PAGEDOWN:
			step = maxi(1, _capacity - 1)
		elif event.keycode == KEY_PAGEUP:
			step = -maxi(1, _capacity - 1)
	if step != 0:
		get_viewport().set_input_as_handled()
		_offset = clampi(_offset + step, 0, _lines.size() - _capacity)
		_paint_rows()

## The n-th row sign: _icon, then the pool.
func _sign_for(n: int) -> TextureRect:
	if n == 0:
		return _icon
	while _icons.size() < n:
		_icons.append(_new_icon("RowSign%d" % (_icons.size() + 1)))
	return _icons[n - 1]

## Shape using the same face as the labels. Prefer word boundaries,
## falling back to grapheme boundaries for long names and unspaced text.
## A continuation keeps the colour and weight, without repeating a sign.
func wrapped(lines: Array, width: float) -> Array:
	var out: Array = []
	var ts := TextServerManager.get_primary_interface()
	var flags := TextServer.BREAK_MANDATORY | TextServer.BREAK_WORD_BOUND | TextServer.BREAK_ADAPTIVE | TextServer.BREAK_TRIM_EDGE_SPACES
	for line in lines:
		var l: Dictionary = line
		var indent := icon_indent() if l.get("icon", false) else 0.0
		var text := String(l["text"]).replace("\\n", "\n")
		if width <= 0 or (not text.contains("\n") and text_width(l) + indent <= width):
			out.append(l)
			continue
		var face := _bold if l.get("bold", false) else _font
		var first := true
		for part in text.replace("\r", "").split("\n"):
			var shaped := ts.create_shaped_text()
			ts.shaped_text_add_string(shaped, part, face.get_rids(), _size, face.get_opentype_features())
			var breaks := ts.shaped_text_get_line_breaks(shaped, maxf(1.0, width - indent - 1.0), 0, flags)
			ts.free_rid(shaped)
			if breaks.is_empty():
				breaks = PackedInt32Array([0, part.length()])
			for i in range(0, breaks.size(), 2):
				var row := l.duplicate()
				row["text"] = part.substr(breaks[i], breaks[i + 1] - breaks[i])
				row["icon"] = first and l.get("icon", false)
				out.append(row)
				first = false
	return out

func hide_bubble() -> void:
	set_process_input(false)
	_original = []
	visible = false
	source = null

## A slot hidden or freed under the mouse sends no mouse_exited in 4.2, so
## the bubble checks its source itself.
func _process(_delta: float) -> void:
	if not visible:
		return
	if _tracks_source and (not is_instance_valid(source) or not source.is_visible_in_tree()):
		hide_bubble()
		return
	var anchor := _anchor
	if _tracks_source:
		anchor = HelpTips.canvas_rect(source) if _canvas_anchor else source.get_global_rect()
	if _view != _view_rect() or anchor != _anchor:
		_anchor = anchor
		_layout()
	# CIFHelperBubbleWindow::vslot_013 (0x776bb0, READ round 848): the
	# bubble hides itself while the cursor is inside its window rect (the
	# frame is drawn outside that rect). HelpTips does this itself.
	if visible and hide_under_cursor and is_inside_tree():
		var inner := Rect2(position + Vector2(FRAME, FRAME), size - Vector2(FRAME, FRAME) * 2.0)
		if inner.has_point(get_viewport().get_mouse_position()):
			hide_bubble()

## The lines on show, for tests and logs.
func shown_lines() -> Array:
	return _lines if visible else []

func _view_rect() -> Rect2:
	if is_inside_tree():
		return get_viewport_rect()
	return Rect2(0, 0, 1e6, 1e6)

## Where the bubble goes for the hovered control's rect `anchor` (READ, round
## 848: CIFHelperBubbleWindow's 0x776c00 and CNIFHelperBubbleWindow's
## 0x497350, the same code; CIFSlotWithHelp::vslot_048 0x686db0, the generic
## help 0x6528c0 and the world map's signs all call it with the control's own
## rect, +0x40..+0x4c). In the window's own coordinates, whose 8-px frame is
## drawn outside it: x = anchor right + 8, or anchor left - width - 8 when
## anchor left + anchor width + width + 0x14 > the screen's width; y = anchor
## top + 8, or the screen's height - height - 0xf when anchor top + 8 + height
## >= the screen's height - 0xf. OURS clamps all four edges. With the
## frame outside: the box touches the anchor's right edge, top aligned with
## it (round 731's measurement, x 346 after a slot ending at 345); it flips
## when its right edge would come within 4 px of the screen's; and a low one
## ends 7 px above the bottom. `box` is the whole box, frame included.
## (The style word +0x204 == 1 instead puts the window at the anchor's
## top-left less 40 in y; no OpenSRO control sets it.)
static func place(anchor: Rect2, box: Vector2, view: Rect2) -> Vector2:
	var x := anchor.end.x
	var y := minf(anchor.position.y, view.end.y - box.y - 7.0)
	if x + box.x + GUTTER > view.end.x:
		if anchor.position.x - box.x >= view.position.x:
			x = anchor.position.x - box.x
		elif x + box.x > view.end.x:
			x = anchor.position.x
			y = anchor.end.y if anchor.end.y + box.y <= view.end.y else anchor.position.y - box.y
	return Vector2(x, y).round().clamp(view.position.ceil(), (view.end - box).floor().max(view.position.ceil()))

func _draw() -> void:
	var w := size.x
	var h := size.y
	_draw_frame(w, h)
	if _lines.size() > _capacity:
		var track := h - FRAME * 2
		var thumb := maxf(6.0, track * _capacity / _lines.size())
		var y := FRAME + (track - thumb) * _offset / (_lines.size() - _capacity)
		draw_rect(Rect2(w - FRAME + 1, y, 2, thumb), Color.WHITE)

func _draw_frame(w: float, h: float) -> void:
	if _tex.is_empty():
		draw_rect(Rect2(Vector2.ZERO, size), _fill)
		return
	draw_rect(Rect2(FRAME, FRAME, w - FRAME * 2, h - FRAME * 2), _fill)
	draw_texture(_tex["tl"], Vector2.ZERO)
	draw_texture(_tex["tr"], Vector2(w - FRAME, 0))
	draw_texture(_tex["bl"], Vector2(0, h - FRAME))
	draw_texture(_tex["br"], Vector2(w - FRAME, h - FRAME))
	draw_texture_rect(_tex["l"], Rect2(0, FRAME, FRAME, h - FRAME * 2), true)
	draw_texture_rect(_tex["r"], Rect2(w - FRAME, FRAME, FRAME, h - FRAME * 2), true)
	draw_texture_rect(_tex["t"], Rect2(FRAME, 0, w - FRAME * 2, FRAME), true)
	draw_texture_rect(_tex["b"], Rect2(FRAME, h - FRAME, w - FRAME * 2, FRAME), true)
