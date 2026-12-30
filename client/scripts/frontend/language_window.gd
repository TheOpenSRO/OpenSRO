extends Control
class_name LanguageWindow

## The login screen's choice of language (round 1272), in the archive's own
## window for it: outer\\sf_language_select_frame.ddj (336 x 260, its drawn
## part 332 wide: a title band, a field at 13,41 308 x 172 and a strip for the
## button), titled by the archive's own words. READ: the client's layouts do
## not place it, so what stands in it and where is OURS. A click on a language
## takes it and closes the window; Cancel, Escape or a click beside it closes
## it with nothing changed.

signal chosen(code: String)
signal closed()

const FRAME_DDJ := "interface\\outer\\sf_language_select_frame.ddj"
const FRAME_SIZE := Vector2(336, 260)
const DRAWN_W := 332.0
const FIELD := Rect2(14, 42, 306, 170)
const ROW_H := 40.0
const TEXT := Color(0.86, 0.84, 0.78)
const GOLD := Color(1.0, 0.84, 0.45)

var window: Control = null
var rows: Array[LanguageRow] = []
var cancel_button: BaseButton = null
var _centre := Vector2.ZERO
var _closing := false

## One language: its name, and a gilt bar under the cursor or behind the one
## in use.
class LanguageRow extends Control:
	signal picked()
	var code := ""
	var label: Label = null
	var in_use := false
	var _over := false

	func _init(language: String, used: bool) -> void:
		code = language
		in_use = used
		name = "Language_" + language
		mouse_filter = Control.MOUSE_FILTER_STOP
		label = Label.new()
		label.text = GameLanguage.name_of(language)
		label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		label.add_theme_font_size_override("font_size", 16)
		label.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		FrontEndUi.text_shadow(label)
		add_child(label)
		mouse_entered.connect(_hover.bind(true))
		mouse_exited.connect(_hover.bind(false))
		_hover(false)

	func _hover(over: bool) -> void:
		_over = over
		label.add_theme_color_override("font_color", GOLD if in_use or over else TEXT)
		queue_redraw()

	func _gui_input(event: InputEvent) -> void:
		var b := event as InputEventMouseButton
		if b != null and b.button_index == MOUSE_BUTTON_LEFT and b.pressed:
			accept_event()
			picked.emit()

	func _draw() -> void:
		var strength := 0.34 if in_use else 0.0
		if _over:
			strength += 0.22
		if strength <= 0.0:
			return
		# Gold at the middle, gone at both ends, with a fine edge.
		var mid := Color(0.80, 0.56, 0.20, strength)
		var gone := Color(mid, 0.0)
		var w := size.x
		var h := size.y - 2.0
		for half in [[0.0, w * 0.5, gone, mid], [w * 0.5, w, mid, gone]]:
			draw_polygon([Vector2(half[0], 1), Vector2(half[1], 1), Vector2(half[1], h), Vector2(half[0], h)],
				[half[2], half[3], half[3], half[2]])
			for y in [1.0, h]:
				draw_polyline_colors([Vector2(half[0], y), Vector2(half[1], y)],
					[Color(half[2], half[2].a * 1.8), Color(half[3], half[3].a * 1.8)], 1.0)

## Builds the window over the screen, its middle at `centre`.
func open(media: Pk2Reader, builder: UiBuilder, text: UiTextTable, languages: PackedStringArray, in_use: String, centre: Vector2) -> void:
	name = "LanguageWindow"
	_centre = centre
	set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	mouse_filter = Control.MOUSE_FILTER_STOP
	window = Control.new()
	window.name = "Window"
	window.size = FRAME_SIZE
	window.mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(window)
	var tex := FrontEndUi.load_ddj(media, FRAME_DDJ)
	if tex != null:
		var art := TextureRect.new()
		art.texture = tex
		art.mouse_filter = Control.MOUSE_FILTER_IGNORE
		window.add_child(art)
	else:
		var plate := FrontEndUi.plate()
		plate.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		plate.mouse_filter = Control.MOUSE_FILTER_IGNORE
		window.add_child(plate)
	var title := Label.new()
	title.name = "Title"
	title.text = text.get_text(GameLanguage.TITLE_KEY, "Select Language") if text != null else "Select Language"
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	title.add_theme_font_size_override("font_size", 13)
	title.add_theme_color_override("font_color", Color.WHITE)
	title.mouse_filter = Control.MOUSE_FILTER_IGNORE
	FrontEndUi.text_shadow(title)
	window.add_child(title)
	title.position = Vector2(0, 2)
	title.size = Vector2(DRAWN_W, 22)
	var h := minf(ROW_H, floorf(FIELD.size.y / maxf(languages.size(), 1.0)))
	var top := FIELD.position.y + floorf((FIELD.size.y - h * languages.size()) * 0.5)
	for i in languages.size():
		var row := LanguageRow.new(languages[i], languages[i] == in_use)
		row.position = Vector2(FIELD.position.x, top + h * i)
		var face := builder.font_for(row.label.text) if builder != null else null
		if face != null:
			row.label.add_theme_font_override("font", face)
		row.size = Vector2(FIELD.size.x, h)
		row.picked.connect(_on_picked.bind(languages[i]))
		window.add_child(row)
		rows.append(row)
	var caption := text.get_text("UIO_COMMON_CTL_CANCEL", "Cancel") if text != null else "Cancel"
	cancel_button = FrontEndUi.cif_button(builder, null, caption, "interface\\ifcommon\\com_button.ddj", Vector2(76, 24))
	cancel_button.pressed.connect(close)
	window.add_child(cancel_button)
	cancel_button.position = Vector2(floorf((DRAWN_W - 76) * 0.5), 219)
	_place()
	resized.connect(_place)
	UiSounds.window_opened("language")

func _place() -> void:
	window.position = (_centre - Vector2(DRAWN_W, FRAME_SIZE.y) * 0.5).floor().max(Vector2.ZERO)

func _on_picked(code: String) -> void:
	if _closing:
		return
	close()
	chosen.emit(code)

func close() -> void:
	if _closing:
		return
	_closing = true
	UiSounds.window_closed("language")
	closed.emit()
	queue_free()

func _gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and (event as InputEventMouseButton).pressed:
		accept_event()
		close()

func _input(event: InputEvent) -> void:
	if event is InputEventKey and (event as InputEventKey).pressed and (event as InputEventKey).keycode == KEY_ESCAPE:
		get_viewport().set_input_as_handled()
		close()
