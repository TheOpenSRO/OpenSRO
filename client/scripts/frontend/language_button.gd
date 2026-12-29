extends TextureButton
class_name LanguageButton

## The login screen's language button (round 1272, OURS): a globe in a gold
## ring like the login window's frame, and the language in use under it. The
## archive's own button for this (outer\\sf_language_button.ddj) was never
## finished: a flat plate with a Korean placeholder painted on it.
##
## The globe is drawn by a shader, so it is sharp at every UI scale. Under the
## cursor it lights up and turns.

const GLOBE := 46.0
const CAPTION_H := 18.0
const SIZE := Vector2(84, GLOBE + CAPTION_H)
const CAPTION := Color(0.93, 0.82, 0.56)
const TURN := 0.5 # radians a second

const SHADER := """shader_type canvas_item;
uniform float glow = 0.0;
uniform float turn = 0.0;
uniform float press = 0.0;

float line(float d, float width, float px) {
	return 1.0 - smoothstep(width - px, width + px, abs(d));
}

void fragment() {
	vec2 p = UV * 2.0 - 1.0;
	float r = length(p);
	float px = max(fwidth(p.x), 0.0001);
	vec2 to_light = normalize(vec2(-0.5, -0.85));
	vec3 col = vec3(0.0);
	// The ring: two rounded gold bands with a dark groove between them.
	float lit = dot(r > 0.0 ? p / r : vec2(0.0), to_light);
	float band = r > 0.86 ? (r - 0.92) / 0.06 : (r - 0.81) / 0.04;
	float slope = clamp(1.0 - band * band, 0.0, 1.0);
	vec3 gold = mix(vec3(0.24, 0.15, 0.05), vec3(0.98, 0.84, 0.50), clamp(0.40 + 0.34 * lit - 0.30 * band * lit + 0.18 * slope, 0.0, 1.0));
	gold *= mix(0.35, 1.0, smoothstep(0.0, 0.35, slope));
	// The globe.
	vec2 q = p / 0.77;
	float d2 = dot(q, q);
	float z = sqrt(max(1.0 - d2, 0.0));
	float day = clamp(dot(vec3(q, z), normalize(vec3(-0.45, -0.60, 0.70))), 0.0, 1.0);
	vec3 ball = mix(vec3(0.02, 0.03, 0.06), vec3(0.13, 0.25, 0.42), day);
	float c = sqrt(max(1.0 - q.y * q.y, 0.0));
	float w = 0.026;
	float qpx = px / 0.77;
	float grid = line(q.y, w, qpx);
	grid = max(grid, line(q.y - 0.5, w, qpx));
	grid = max(grid, line(q.y + 0.5, w, qpx));
	float step_a = 0.7853982;
	float first = mod(turn, step_a) - 1.5707963;
	for (int i = 0; i < 5; i++) {
		float a = first + step_a * float(i);
		if (abs(a) < 1.5707) {
			grid = max(grid, line(q.x - c * sin(a), w * max(cos(a), 0.45), qpx) * smoothstep(0.0, 0.5, cos(a)));
		}
	}
	ball = mix(ball, vec3(0.95, 0.79, 0.44) * (0.45 + 0.65 * day), grid);
	ball += vec3(0.85, 0.92, 1.0) * pow(day, 22.0) * 0.30;
	float in_ball = 1.0 - smoothstep(0.77 - px, 0.77 + px, r);
	col = mix(gold, ball, in_ball);
	col *= 1.0 + 0.35 * glow - 0.25 * press;
	// Times what came in: the title fades the button with the login window.
	COLOR *= vec4(col, 1.0 - smoothstep(0.98 - px, 0.98 + px, r));
}
"""

var globe: ColorRect = null
var caption: Label = null
var _material: ShaderMaterial = null
var _turn := 0.0
var _glow := 0.0

func _init() -> void:
	name = "LanguageButton"
	custom_minimum_size = SIZE
	size = SIZE
	focus_mode = Control.FOCUS_NONE
	mouse_default_cursor_shape = Control.CURSOR_ARROW
	globe = ColorRect.new()
	globe.position = Vector2((SIZE.x - GLOBE) * 0.5, 0)
	globe.size = Vector2(GLOBE, GLOBE)
	globe.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var shader := Shader.new()
	shader.code = SHADER
	_material = ShaderMaterial.new()
	_material.shader = shader
	globe.material = _material
	add_child(globe)
	caption = Label.new()
	caption.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	caption.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	caption.add_theme_font_size_override("font_size", 12)
	caption.add_theme_color_override("font_color", CAPTION)
	caption.mouse_filter = Control.MOUSE_FILTER_IGNORE
	# Edged in black: it stands on the bare title scene, dark or bright.
	caption.add_theme_color_override("font_outline_color", Color(0.0, 0.0, 0.0, 0.9))
	caption.add_theme_constant_override("outline_size", 4)
	add_child(caption)
	caption.position = Vector2(0, GLOBE)
	caption.size = Vector2(SIZE.x, CAPTION_H)

func show_language(code: String) -> void:
	caption.text = GameLanguage.name_of(GameLanguage.known(code))

func _process(delta: float) -> void:
	var over := is_hovered() and is_visible_in_tree()
	var glow := move_toward(_glow, 1.0 if over else 0.0, delta * 6.0)
	if not over and glow == _glow:
		return
	_glow = glow
	if over:
		_turn = fmod(_turn + TURN * delta, TAU)
	_material.set_shader_parameter("glow", _glow)
	_material.set_shader_parameter("turn", _turn)
	_material.set_shader_parameter("press", 1.0 if button_pressed else 0.0)
	caption.add_theme_color_override("font_color", CAPTION.lerp(Color(1.0, 0.95, 0.80), _glow))
