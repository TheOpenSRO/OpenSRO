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

static func swallows(event: InputEvent) -> bool:
	if event is InputEventKey or event is InputEventMouseButton:
		return event.is_pressed()
	return event is InputEventMouseMotion

func _input(event: InputEvent) -> void:
	if swallows(event):
		get_viewport().set_input_as_handled()
