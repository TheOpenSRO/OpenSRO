extends CanvasLayer
class_name SceneOverlay

## Round 1034: what a scene draws over the picture -- the sheet of
## S_Lighting, S_SubTitle's black bars over it (READ order) -- and, OURS, what
## keeps keys and clicks from the world while it runs (the original's world
## takes none it can see: its interface is hidden and its camera is taken).
## Releases pass, so nothing held at the start stays held.

const LAYER := 40

var _sheet := ColorRect.new()
var _top := ColorRect.new()
var _bottom := ColorRect.new()
## S_StaticCreateEx's texts by name, and S_TextureFade's pictures:
## [TextureRect, seconds shown, its three times].
var _words := {}
var _pictures: Array = []

func _init() -> void:
	name = "Scene"
	layer = LAYER
	for r in [_sheet, _top, _bottom]:
		(r as ColorRect).color = Color.BLACK
		(r as ColorRect).mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(r)
	_sheet.set_anchors_preset(Control.PRESET_FULL_RECT)
	_top.set_anchors_preset(Control.PRESET_TOP_WIDE)
	_bottom.set_anchors_preset(Control.PRESET_BOTTOM_WIDE)
	set_state(0.0, Color(0, 0, 0, 0))

## The bars' height in the interface's pixels, and the sheet's colour.
func set_state(bars: float, sheet: Color) -> void:
	_sheet.color = sheet
	_sheet.visible = sheet.a > 0.0
	_top.visible = bars > 0.0
	_bottom.visible = bars > 0.0
	_top.offset_bottom = bars
	_bottom.offset_top = -bars

## Where a box stands on a screen (READ, c:0x503f10).
static func place(box: Dictionary, screen: Vector2) -> Rect2:
	var size: Vector2 = box["size"]
	return Rect2((Vector2(box["at"]) * screen / 2.0 - Vector2(box["of"]) * size / 2.0 + Vector2(box["by"])).floor(), size)

## A text in its box, in place of the one of that name. OURS: it wraps at the
## box's width and has the interface's thin shadow.
func words(id: String, box: Dictionary, align: Vector2i, color: Color, font: Font, size: int, text: String) -> void:
	no_words(id)
	var l := Label.new()
	l.text = text
	l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	l.horizontal_alignment = [HORIZONTAL_ALIGNMENT_LEFT, HORIZONTAL_ALIGNMENT_CENTER, HORIZONTAL_ALIGNMENT_RIGHT][align.x]
	l.vertical_alignment = [VERTICAL_ALIGNMENT_TOP, VERTICAL_ALIGNMENT_CENTER, VERTICAL_ALIGNMENT_BOTTOM][align.y]
	l.mouse_filter = Control.MOUSE_FILTER_IGNORE
	if font != null:
		l.add_theme_font_override("font", font)
	l.add_theme_font_size_override("font_size", size)
	l.add_theme_color_override("font_color", color)
	l.add_theme_color_override("font_shadow_color", Color.BLACK)
	add_child(l)
	var r := place(box, _screen())
	l.position = r.position
	l.size = r.size
	_words[id] = l

func no_words(id: String) -> void:
	if _words.has(id):
		(_words[id] as Label).queue_free()
		_words.erase(id)

## A picture that comes, stays and goes, made as large as the screen takes
## (READ, c:0x503fd0). It is under the bars and the texts.
func picture(tex: Texture2D, box: Dictionary, steps: Vector3) -> void:
	var t := TextureRect.new()
	t.texture = tex
	t.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	t.stretch_mode = TextureRect.STRETCH_SCALE
	t.mouse_filter = Control.MOUSE_FILTER_IGNORE
	t.modulate.a = 0.0
	add_child(t)
	move_child(t, 1 + _pictures.size())
	var fit := box.duplicate()
	var screen := _screen()
	fit["size"] = (box["size"] as Vector2) * minf(screen.x / box["size"].x, screen.y / box["size"].y)
	var r := place(fit, screen)
	t.position = r.position
	t.size = r.size
	_pictures.append([t, 0.0, steps])

func step(delta: float) -> void:
	for p in _pictures.duplicate():
		p[1] += delta
		var steps: Vector3 = p[2]
		(p[0] as TextureRect).modulate.a = ScenePlayer.in_and_out(p[1], steps)
		if p[1] > steps.x + steps.y + steps.z:
			(p[0] as TextureRect).queue_free()
			_pictures.erase(p)

func _screen() -> Vector2:
	return get_viewport().get_visible_rect().size if is_inside_tree() else Vector2(1024, 768)

static func swallows(event: InputEvent) -> bool:
	if event is InputEventKey or event is InputEventMouseButton:
		return event.is_pressed()
	return event is InputEventMouseMotion

func _input(event: InputEvent) -> void:
	if swallows(event):
		get_viewport().set_input_as_handled()
