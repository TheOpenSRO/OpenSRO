extends CanvasLayer
class_name OverlayView

## The world's screen-space overlays -- name plates, damage numbers, party
## marks and name boxes -- drawn AFTER the bloom (round 702 rework review).
##
## **READ.** The original draws its world, then the bloom
## (`SWorld::vslot_005` -> `Map::FUN_00a1d790`), then the lens flare
## (`Map::FUN_00a21280`); names and numbers are 2D text over the finished
## frame. RetailBloom samples the frame Godot's 3D view leaves, so every
## Label3D / Sprite3D in it was bloomed with it: a name plate's (1.0, 0.94,
## 0.72) came out near (204, 191, 148) / 255 (MEASURED by the review).
##
## **Here (OURS method).** Those nodes are put on their own render layer
## (BIT), which the main camera leaves out; a transparent SubViewport the
## size of the window, sharing the world, renders that layer alone through a
## camera that copies the main one every frame, and this layer shows it above
## the bloom (layer 0: RetailBloom is -1, the world's UI 1).
##
## **What covers a name (round 1279).** READ: the text's draw (c:0x8b4d90)
## gives all four corners of every glyph the depth of the projected head point
## (0x8b4e47..0x8b4e63), and MEASURED: a post hides the letters behind it and
## no others. So `cover` fills this viewport's depth with the scene's
## (SceneDepth) and the plates are drawn with the depth test. Their colours go
## through a linear tone map here (the original draws text colours as they are;
## under the world's Filmic they were lifted).
##
## **Under Compatibility (round 1308)** no pass can keep the depth, and a canvas
## shader cannot read it. There the plates are drawn twice: in the 3D view too
## (SCENE_BIT, after everything else), where the depth test covers them, and
## here with the 3D view's own tone map and nothing before them. Then
## `SHOW` tells per pixel whether the plate came through in the 3D view: only
## then is what is there the plate's colour over something from black to
## white. If so the plate is laid over the bloomed scene as Forward+ does. The lens-flare sun sprite stays in the 3D view:
## it is depth-tested against the scene and is bloomed (OURS, disclosed).

const BIT := 1 << 16
## The 3D view's own copy, under Compatibility.
const SCENE_BIT := 1 << 15
const LAYER_INDEX := 0

var _viewport: SubViewport
var _camera: Camera3D
var _rect: TextureRect
var _source: Camera3D = null
var _depth: SceneDepth = null
var _fill: MeshInstance3D = null

var _bloom: RetailBloom = null

## Whether the overlays are drawn in the 3D view too (Compatibility).
static var twice := false

## The layers of an overlay node.
static func layers() -> int:
	return BIT | SCENE_BIT if twice else BIT

## The render priority of a name's text: in the 3D view after the fog, the
## effects and the sun's flare. A title stands one above, a box one below,
## an outline two below.
static func priority() -> int:
	return 126 if twice else 1

## `srr_overlay`: the overlay's pixel, whether it came through in the 3D view,
## and the picture there. `scene` is the 3D view's pixel, `keep` and `glow` the
## bloom's (1 and 0 without it).
const SHOW := """
uniform sampler2D overlay : filter_linear, repeat_disable;
uniform bool overlay_on = false;
// Whether `scene` can be the overlay's pixel over something.
bool srr_through(vec4 o, vec3 scene, float slack) {
	vec3 under = scene - o.rgb;
	return all(greaterThanEqual(under, vec3(-slack))) && all(lessThanEqual(under, vec3(1.0 - o.a + slack)));
}
vec4 srr_overlay(vec2 uv, vec3 scene, float keep, vec3 glow) {
	vec4 o = textureLod(overlay, uv, 0.0);
	if (!overlay_on || o.a < 0.1 || !srr_through(o, scene, 3.0 / 255.0)) {
		return vec4(0.0);
	}
	vec3 under = scene - o.rgb;
	vec3 own = srr_linear_to_srgb(srr_unshown(o.rgb / o.a)) * o.a;
	return vec4(own + max(under, vec3(0.0)) * keep + glow * (1.0 - o.a), smoothstep(0.1, 0.5, o.a));
}
"""
## Shows the overlays without the bloom's pass.
const SHOW_PLAIN := """shader_type canvas_item;
render_mode blend_premul_alpha;
uniform sampler2D screen_tex : hint_screen_texture, filter_nearest, repeat_disable;
{SHOW}
void fragment() {
	vec4 s = srr_overlay(UV, textureLod(screen_tex, SCREEN_UV, 0.0).rgb, 1.0, vec3(0.0));
	COLOR = vec4(s.rgb * s.a, s.a);
}
"""

func _init() -> void:
	name = "OverlayView"
	layer = LAYER_INDEX
	_viewport = SubViewport.new()
	_viewport.name = "Overlays"
	_viewport.transparent_bg = true
	_viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
	_viewport.handle_input_locally = false
	_viewport.gui_disable_input = true
	_camera = Camera3D.new()
	_camera.cull_mask = BIT
	var env := Environment.new()
	env.background_mode = Environment.BG_CLEAR_COLOR
	env.tonemap_mode = Environment.TONE_MAPPER_LINEAR
	_camera.environment = env
	_viewport.add_child(_camera)
	add_child(_viewport)
	_rect = TextureRect.new()
	_rect.name = "Show"
	_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	# The texture is the window in physical pixels; under a UI scale other than
	# 1 that is bigger than the full rect in UI units, so the rect must not
	# take the texture's size as its minimum (round 702 final review: at 2.0 it
	# showed the overlay doubled from the top-left corner).
	_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	_rect.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	_rect.stretch_mode = TextureRect.STRETCH_SCALE
	# The viewport's colour over a transparent clear is premultiplied.
	var m := CanvasItemMaterial.new()
	m.blend_mode = CanvasItemMaterial.BLEND_MODE_PREMULT_ALPHA
	_rect.material = m
	add_child(_rect)

func _ready() -> void:
	_rect.texture = _viewport.get_texture()
	process_priority = 1000

## The camera whose view the overlays follow; it stops drawing them.
func follow(source: Camera3D) -> void:
	_source = source
	if source != null:
		source.cull_mask &= ~BIT

## Lets the scene seen by the followed camera cover what this one draws.
## `bloom`: the bloom under it, which shows the overlays under Compatibility.
func cover(bloom: RetailBloom = null) -> void:
	twice = _source != null and not SceneDepth.possible()
	if twice:
		_bloom = bloom
		var show_mat := ShaderMaterial.new()
		show_mat.shader = Shader.new()
		show_mat.shader.code = SHOW_PLAIN.replace("{SHOW}", show_code())
		show_mat.set_shader_parameter("overlay", _viewport.get_texture())
		show_mat.set_shader_parameter("overlay_on", true)
		_rect.material = show_mat
		return
	if _source == null or _depth != null:
		return
	_depth = SceneDepth.new()
	SceneDepth.add_effect(_source, _depth)
	var mat := ShaderMaterial.new()
	mat.shader = Shader.new()
	mat.shader.code = SceneDepth.QUAD_SHADER
	mat.render_priority = Material.RENDER_PRIORITY_MIN
	mat.set_shader_parameter("scene_far", _depth.far)
	mat.set_shader_parameter("scene_eye", _depth.eye)
	var quad := QuadMesh.new()
	quad.size = Vector2(2, 2)
	quad.material = mat
	_fill = MeshInstance3D.new()
	_fill.name = "SceneDepth"
	_fill.mesh = quad
	_fill.layers = BIT
	_fill.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
	_fill.extra_cull_margin = 16384.0
	_fill.position = Vector3(0, 0, -1)
	_fill.visible = false
	_camera.add_child(_fill)

## SHOW with the tone map's functions.
static func show_code() -> String:
	return ShaderColour.DECODE_FN + WorldFog.FORWARD_DECL + SHOW

## Compatibility: the 3D view's tone map, and who shows the overlays.
func _step_twice() -> void:
	var env := _source.environment if _source.environment != null else _source.get_world_3d().environment
	var mine := _camera.environment
	mine.tonemap_mode = env.tonemap_mode if env != null else Environment.TONE_MAPPER_LINEAR
	mine.tonemap_exposure = env.tonemap_exposure if env != null else 1.0
	mine.tonemap_white = env.tonemap_white if env != null else 1.0
	var on := _viewport.render_target_update_mode != SubViewport.UPDATE_DISABLED
	var by_bloom := _bloom != null and _bloom.visible and not _bloom.uses_grid()
	_rect.visible = on and not by_bloom
	if by_bloom:
		_bloom.show_overlay(_viewport.get_texture() if on else null, mine)
	else:
		tone_map((_rect.material as ShaderMaterial), mine)

static func tone_map(m: ShaderMaterial, env: Environment) -> void:
	m.set_shader_parameter("tm_exposure", env.tonemap_exposure)
	m.set_shader_parameter("tm_white", env.tonemap_white)
	m.set_shader_parameter("tm_filmic", env.tonemap_mode == Environment.TONE_MAPPER_FILMIC)

## Stops (or resumes) rendering the overlay viewport: the front-end's 3D
## backdrop has nothing on the overlay layer (round 702 final review, L1).
func set_rendering(on: bool) -> void:
	_viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS if on else SubViewport.UPDATE_DISABLED
	_rect.visible = on

## The rect the overlay is shown in, for the test.
func shown_rect() -> Control:
	return _rect

## Puts a node (and every visual under it) on the overlay layer.
static func adopt(node: Node) -> void:
	if node is VisualInstance3D:
		(node as VisualInstance3D).layers = layers()
	for c in node.get_children():
		adopt(c)

func _process(_delta: float) -> void:
	if _source == null or not is_instance_valid(_source):
		return
	var size := get_viewport().get_window().size if get_viewport().get_window() != null else Vector2i(get_viewport().get_visible_rect().size)
	if _viewport.size != size:
		_viewport.size = size
	if twice:
		_step_twice()
	if _fill != null and not _fill.visible and _depth.kept:
		_fill.visible = true
	_camera.global_transform = _source.global_transform
	_camera.fov = _source.fov
	_camera.near = _source.near
	_camera.far = _source.far
	_camera.keep_aspect = _source.keep_aspect
	_camera.projection = _source.projection
	_camera.size = _source.size
	_camera.h_offset = _source.h_offset
	_camera.v_offset = _source.v_offset
