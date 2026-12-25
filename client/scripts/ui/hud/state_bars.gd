extends Control
class_name StateBars

## Round 1094: the little HP (and MP) bars over heads, the Game tab's four
## "state" rows. READ, sro_client.exe: whose head has one 0x9cf050, the
## drawing 0x9d0da0; two windows, CIFQuickStateWnd (74 x 12, HP over MP,
## 0x55e3e0) for the player and the party, CIFQuickStateHalfWnd (74 x 6, HP
## alone, 0x55e190) for pets and monsters. 25 px above the name (0xe1b8a0).

const FULL := Vector2(74, 12)
const HALF := Vector2(74, 6)
const GAUGE := Vector2(70, 4)
const HP_AT := Vector2(2, 1)
const MP_AT := Vector2(2, 7)
const ABOVE := 25.0
## The guild line lifts it (READ c:0x9df0b2).
const GUILD_LINE := 20.0

## () -> Array of [the name plate (Label3D), HP 0..1, MP 0..1 or -1 for none,
## whether a guild line stands over it].
var heads := Callable()

var _full: Texture2D
var _half: Texture2D
var _hp: Texture2D
var _mp: Texture2D
var _drawn := []

func _init(builder: UiBuilder = null) -> void:
	name = "StateBars"
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	set_anchors_preset(Control.PRESET_FULL_RECT)
	set_process(false)
	if builder != null:
		_full = builder.load_texture_region("interface\\ifcommon\\quick_hpmp_form.ddj", Vector2.ZERO, Vector2(0.973684, 1.0))
		_half = builder.load_texture_region("interface\\ifcommon\\quick_hp_form.ddj", Vector2.ZERO, Vector2(0.973684, 0.75))
		_hp = builder.load_texture("interface\\ifcommon\\quick_hp.ddj")
		_mp = builder.load_texture("interface\\ifcommon\\quick_mp.ddj")

## Whether any of the four rows is on: with none, nothing runs.
func set_on(on: bool) -> void:
	set_process(on)
	visible = on
	_drawn = []

func _process(_delta: float) -> void:
	var cam := get_viewport().get_camera_3d()
	var next := []
	if cam != null and heads.is_valid():
		var to_ui := get_global_transform_with_canvas().affine_inverse()
		for h in heads.call():
			var plate := h[0] as Label3D
			var at := plate.global_position
			if cam.is_position_behind(at):
				continue
			var up := Vector2(0, GUILD_LINE if h[3] else 0.0)
			next.append([(to_ui * cam.unproject_position(at)).round() - up, h[1], h[2]])
	if next != _drawn:
		_drawn = next
		queue_redraw()

## Where the window's top left is for a name at `at`.
static func corner(at: Vector2, with_mp: bool) -> Vector2:
	return at - Vector2(floorf((FULL if with_mp else HALF).x / 2.0), ABOVE)

func _draw() -> void:
	for d in _drawn:
		var with_mp: bool = float(d[2]) >= 0.0
		var p := corner(d[0], with_mp)
		var form := _full if with_mp else _half
		if form != null:
			draw_texture_rect(form, Rect2(p, FULL if with_mp else HALF), false)
		_gauge(_hp, p + HP_AT, float(d[1]))
		if with_mp:
			_gauge(_mp, p + MP_AT, float(d[2]))

func _gauge(fill: Texture2D, at: Vector2, ratio: float) -> void:
	if fill != null and ratio > 0.0:
		draw_texture_rect(fill, Rect2(at, Vector2(roundf(GAUGE.x * clampf(ratio, 0.0, 1.0)), GAUGE.y)), false)
