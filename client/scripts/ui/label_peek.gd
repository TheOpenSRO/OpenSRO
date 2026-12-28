extends Node
class_name LabelPeek

## Long texts in short labels (round 1273). READ in the current client: a
## CIFStatic's text wider than the control is cut and ends in "..." (its
## constructor turns that on; a CIFButton's turns it off), and under the mouse
## the whole text shows, from the control's left, on black.
##
## OURS: only in the languages other than English, whose labels were laid out
## and measured before; only for texts with a letter, so that no number is cut;
## and the dots are the font's one-letter ellipsis. OPEN: the client turns the
## cutting off for some labels in code, and which ones was not read.

## OURS: an overrun this small is left alone. "Mag. balance" is drawn whole 7.7
## px past its box (MEASURED, UiBuilder._apply_font), and "Gold" and "MP" miss
## theirs by less.
const SLACK := 8.0

const NODE_NAME := "LabelPeek"
const PEEK_NAME := "PeekFull"

static var _node: LabelPeek = null

var _labels: Array[WeakRef] = []
var _shown: ColorRect = null
var _over: Label = null
var _mouse := Vector2(-1, -1)

## Cuts `label` to `width` when its text is wider; true when it is cut (it
## stays so: a shorter text that comes later simply fits).
static func cut(label: Label, width: float) -> bool:
	if label.text_overrun_behavior == TextServer.OVERRUN_TRIM_ELLIPSIS:
		return true
	if GameLanguage.code() == GameLanguage.ENGLISH or width < 1.0 or label.autowrap_mode != TextServer.AUTOWRAP_OFF \
			or label.text.contains("\n") or not _has_letter(label.text) or text_width(label) <= width + SLACK:
		return false
	label.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
	_watch(label)
	return true

static func text_width(label: Label) -> float:
	return label.get_theme_font("font").get_string_size(label.text, HORIZONTAL_ALIGNMENT_LEFT, -1,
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
		if not l.is_visible_in_tree() or not Rect2(Vector2.ZERO, l.size).has_point(l.get_global_transform_with_canvas().affine_inverse() * _mouse):
			continue
		# The label lets the mouse through: what is under it must be its own
		# window's, not one that covers it.
		var home := l.get_parent()
		if (hovered.is_ancestor_of(l) or home == hovered or home.is_ancestor_of(hovered)) and text_width(l) > l.size.x:
			return l
	return null

## The whole text on black over `label`.
static func show_full(label: Label) -> ColorRect:
	var back := ColorRect.new()
	back.name = PEEK_NAME
	back.color = Color.BLACK
	back.mouse_filter = Control.MOUSE_FILTER_IGNORE
	back.z_index = 1
	back.size = Vector2(ceilf(text_width(label)) + 2.0, label.size.y)
	var full := Label.new()
	full.text = label.text
	full.vertical_alignment = label.vertical_alignment
	full.mouse_filter = Control.MOUSE_FILTER_IGNORE
	full.add_theme_font_override("font", label.get_theme_font("font"))
	full.add_theme_font_size_override("font_size", label.get_theme_font_size("font_size"))
	full.add_theme_color_override("font_color", label.get_theme_color("font_color"))
	back.add_child(full)
	full.size = back.size
	label.add_child(back)
	return back
