extends Node
class_name LabelPeek

## Long texts in short labels (round 1273; the exact cut, the tabs and the box
## MEASURED after it). READ in the current client: a CIFStatic's text wider than
## the control keeps the letters that fit, less three, and ends in "..." (four
## letters or fewer: less two, and ".."); its constructor turns that on, a
## CIFButton's turns it off. MEASURED: tabs (CIFSelectableArea) are cut too. Under the mouse the
## whole text shows on black, from the control's left; to its right edge when
## the control's Style has 0x80 or the text would leave the screen.
##
## OURS: only in the languages other than English, whose labels were laid out
## and measured before; and only for texts with a letter, so that no number is
## cut. OPEN: the client turns the cutting off for some labels in code, and
## which ones was not read.

const NODE_NAME := "LabelPeek"
const PEEK_NAME := "PeekFull"
const CUT_NAME := "PeekCut"
## Marks a label whose whole text opens to the left (Style 0x80).
const LEFT_META := "opensro_peek_left"
const STYLE_RIGHT := 0x80
## The black box: 8 px beside the text, 26 px high (MEASURED on one label).
const BOX_SIDE := 8.0
const BOX_HEIGHT := 26.0

## OURS: an overrun this small is left alone. "Mag. balance" is drawn whole 7.7
## px past its box (MEASURED, UiBuilder._apply_font), and "Gold" and "MP" miss
## theirs by less. A tab has none.
const SLACK := 8.0

static var _node: LabelPeek = null

var _labels: Array[WeakRef] = []
var _shown: ColorRect = null
var _over: Label = null
var _mouse := Vector2(-1, -1)

## Cuts `label` to `width` when its text is wider by more than `slack`; true
## when it is cut (it stays so: a shorter text that comes later shows whole).
## The label keeps its whole text; a child shows the cut one.
static func cut(label: Label, width: float, slack: float = SLACK) -> bool:
	if label.has_node(CUT_NAME):
		return true
	if GameLanguage.code() == GameLanguage.ENGLISH or width < 1.0 or label.autowrap_mode != TextServer.AUTOWRAP_OFF \
			or label.text.contains("\n") or not _has_letter(label.text) or text_width(label) <= width + slack:
		return false
	label.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
	label.visible_characters = 0
	var face := Label.new()
	face.name = CUT_NAME
	face.mouse_filter = Control.MOUSE_FILTER_IGNORE
	label.add_child(face)
	label.draw.connect(_refresh.bind(label, face))
	label.resized.connect(_refresh.bind(label, face))
	_refresh(label, face)
	_watch(label)
	return true

## The child follows the label's text, size, colour and font.
static func _refresh(label: Label, face: Label) -> void:
	# A label given several lines after it was cut shows itself again.
	var lines := label.autowrap_mode != TextServer.AUTOWRAP_OFF or label.text.contains("\n")
	if face.visible == lines:
		face.visible = not lines
		label.visible_characters = -1 if lines else 0
		label.text_overrun_behavior = TextServer.OVERRUN_NO_TRIMMING if lines else TextServer.OVERRUN_TRIM_ELLIPSIS
	if lines:
		return
	face.horizontal_alignment = label.horizontal_alignment
	face.vertical_alignment = label.vertical_alignment
	_dress(face, label)
	face.text = shortened(label.text, label.size.x, func(s: String) -> float: return _width(label, s))
	face.position = Vector2.ZERO
	face.size = label.size

static func _dress(to: Label, from: Label) -> void:
	var font := from.get_theme_font("font")
	if to.get_theme_font("font") != font:
		to.add_theme_font_override("font", font)
	var px := from.get_theme_font_size("font_size")
	if to.get_theme_font_size("font_size") != px:
		to.add_theme_font_size_override("font_size", px)
	var color := from.get_theme_color("font_color")
	if to.get_theme_color("font_color") != color:
		to.add_theme_color_override("font_color", color)

## The client's cut of `text` to `width` (0x10b46e0 there); whole when it fits.
static func shortened(text: String, width: float, measure: Callable) -> String:
	if float(measure.call(text)) <= width:
		return text
	var n := text.length()
	while n > 0 and float(measure.call(text.left(n))) > width:
		n -= 1
	return text.left(maxi(n - 2, 0)) + ".." if n <= 4 else text.left(n - 3) + "..."

static func text_width(label: Label) -> float:
	return _width(label, label.text)

static func _width(label: Label, text: String) -> float:
	return label.get_theme_font("font").get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1,
		label.get_theme_font_size("font_size")).x

static func _has_letter(text: String) -> bool:
	for i in text.length():
		if text[i].to_lower() != text[i].to_upper():
			return true
	return false

static func _watch(label: Label) -> void:
	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		return
	if not is_instance_valid(_node):
		_node = LabelPeek.new()
		_node.name = NODE_NAME
		tree.root.add_child.call_deferred(_node)
	_node._labels.append(weakref(label))

func _input(event: InputEvent) -> void:
	if event is InputEventMouse:
		_mouse = (event as InputEventMouse).position

func _process(_delta: float) -> void:
	var now := _under_mouse()
	if now == _over and (now == null or is_instance_valid(_shown)):
		return
	if is_instance_valid(_shown):
		_shown.queue_free()
	_shown = null
	_over = now
	if now != null:
		_shown = show_full(now)

func _under_mouse() -> Label:
	var hovered := get_viewport().gui_get_hovered_control()
	if hovered == null:
		return null
	for i in range(_labels.size() - 1, -1, -1):
		var l := _labels[i].get_ref() as Label
		if l == null:
			_labels.remove_at(i)
			continue
		if not l.is_visible_in_tree() or l.visible_characters != 0 or not Rect2(Vector2.ZERO, l.size).has_point(l.get_global_transform_with_canvas().affine_inverse() * _mouse):
			continue
		# The label lets the mouse through: what is under it must be its own
		# window's, not one that covers it.
		var home := l.get_parent()
		if (hovered.is_ancestor_of(l) or home == hovered or home.is_ancestor_of(hovered)) and text_width(l) > l.size.x:
			return l
	return null

## The whole text on black over `label`.
static func show_full(label: Label) -> ColorRect:
	var wide := ceilf(text_width(label))
	var back := ColorRect.new()
	back.name = PEEK_NAME
	back.color = Color.BLACK
	back.mouse_filter = Control.MOUSE_FILTER_IGNORE
	back.z_index = 1
	back.size = Vector2(wide + BOX_SIDE * 2.0, maxf(BOX_HEIGHT, label.size.y))
	var x := -BOX_SIDE
	if label.has_meta(LEFT_META) or (label.is_inside_tree()
			and label.get_global_transform_with_canvas().origin.x + wide > label.get_viewport_rect().size.x):
		x = label.size.x - wide - BOX_SIDE
	back.position = Vector2(x, roundf((label.size.y - back.size.y) / 2.0))
	var full := Label.new()
	full.text = label.text
	full.vertical_alignment = label.vertical_alignment
	full.mouse_filter = Control.MOUSE_FILTER_IGNORE
	back.add_child(full)
	label.add_child(back)
	_dress(full, label)
	full.position = Vector2(BOX_SIDE, -back.position.y)
	full.size = Vector2(wide, label.size.y)
	return back
