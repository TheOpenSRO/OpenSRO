extends TextureButton
class_name MacroToggle

## Round 925 (OURS): a Macro window row's switch, as the original macro's
## (the user's picture: the section's icon in a frame, "on" or "off" over
## its lower left corner). The archive has no art of the original's switch,
## so it is drawn: the section's Action window icon (MacroSpecs.SECTIONS),
## a black ground, a one-pixel line in the gold of the group frame
## (`frameg_wnd_`'s, 189,170,115, ItemChestWindow), and the word in the
## client's face; off, the icon is dimmed. A click toggles it (`toggled`);
## MacroParts.set_on sets it without telling.

const SIZE := Vector2(40, 40)
const ICON := 32.0
const LINE := Color8(189, 170, 115)
const ON_COLOUR := Color(1.0, 0.85, 0.45)
const OFF_COLOUR := Color(0.85, 0.85, 0.85)
const DIM := Color(0.45, 0.45, 0.45)
const GROUND := Color(0.0, 0.0, 0.0, 0.7)
const BADGE := Color(0.0, 0.0, 0.0, 0.8)

var icon_texture: Texture2D
var face: Font
var face_size := 12

func _init(icon: Texture2D = null, font: Font = null, font_size: int = 12) -> void:
	icon_texture = icon
	face = font
	face_size = font_size
	toggle_mode = true
	focus_mode = Control.FOCUS_NONE
	ignore_texture_size = true
	custom_minimum_size = SIZE
	size = SIZE
	mouse_filter = Control.MOUSE_FILTER_STOP
	toggled.connect(func(_on: bool) -> void: queue_redraw())

## The word the switch shows.
func badge() -> String:
	return "on" if button_pressed else "off"

func _draw() -> void:
	draw_rect(Rect2(Vector2.ZERO, size), GROUND)
	if icon_texture != null:
		var r := Rect2((size - Vector2(ICON, ICON)) / 2.0, Vector2(ICON, ICON))
		draw_texture_rect(icon_texture, r, false, Color.WHITE if button_pressed else DIM)
	draw_rect(Rect2(Vector2(0.5, 0.5), size - Vector2.ONE), LINE, false, 1.0)
	if face == null:
		return
	var word := badge()
	var w := face.get_string_size(word, HORIZONTAL_ALIGNMENT_LEFT, -1, face_size).x
	var h := float(face_size) + 2.0
	draw_rect(Rect2(Vector2(2, size.y - h - 2.0), Vector2(w + 6.0, h)), BADGE)
	draw_string(face, Vector2(5, size.y - 4.0 - face.get_descent(face_size) + 1.0), word, HORIZONTAL_ALIGNMENT_LEFT, -1, face_size,
		ON_COLOUR if button_pressed else OFF_COLOUR)
