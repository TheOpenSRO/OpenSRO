extends Control

## A text box whose rows are picked with the mouse (CIFTextBox with its row
## messages on): the row under the mouse gets a bar, a left press on one posts
## 0x806d. The chat's whisper list and command list (round 1168).

const UiBuilder = preload("res://scripts/ui/ui_builder.gd")

signal row_pressed(index: int)

var entries: PackedStringArray = []
var font: Font
var font_size := 12
## Rows shown, and how far apart (+0x3a4, +0x39c).
var rows := 7
var pitch := 16
## Where the text starts in its row (+0x3ac, +0x3b0).
var text_at := Vector2.ZERO
## The bar's colour, and whether it is the whole row's height (+0x384) or the
## text's.
var bar := 0x66ffffff
var full_bar := false
var first := 0
var hover := -1

func _init() -> void:
	set_meta(UiBuilder.TEXT_NODE_META, true)
	UiBuilder.crisp_text(self)
	mouse_filter = Control.MOUSE_FILTER_PASS

func _ready() -> void:
	mouse_exited.connect(func() -> void:
		hover = -1
		queue_redraw())

func first_max() -> int:
	return maxi(0, entries.size() - rows)

func scroll_to(pos: int) -> void:
	first = clampi(pos, 0, first_max())
	queue_redraw()

func row_at(y: float) -> int:
	var row := int(floorf(y / pitch))
	return first + row if row >= 0 and row < rows and first + row < entries.size() else -1

func _gui_input(event: InputEvent) -> void:
	if event is InputEventMouseMotion:
		var row := row_at((event as InputEventMouseMotion).position.y)
		if row != hover:
			hover = row
			queue_redraw()
		return
	var mb := event as InputEventMouseButton
	if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
		accept_event()
		var row := row_at(mb.position.y)
		if row >= 0:
			row_pressed.emit(row)

func _draw() -> void:
	if font == null:
		return
	for i in range(first, mini(first + rows, entries.size())):
		var top := float((i - first) * pitch)
		if i == hover:
			draw_rect(Rect2(0, top, size.x, float(pitch) if full_bar else font.get_height(font_size)), HudChat.argb(bar))
		var at := Vector2(text_at.x, top + text_at.y + font.get_ascent(font_size))
		draw_string(font, at + HudChat.SHADOW_OFFSET, entries[i], HORIZONTAL_ALIGNMENT_LEFT, -1, font_size, Color.BLACK)
		draw_string(font, at, entries[i], HORIZONTAL_ALIGNMENT_LEFT, -1, font_size, Color.WHITE)
