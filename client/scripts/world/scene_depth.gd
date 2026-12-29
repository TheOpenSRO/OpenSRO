extends CompositorEffect
class_name SceneDepth

## The world camera's depth, kept for the overlay viewport (round 1279,
## OverlayView.cover): after each frame's 3D view a compute pass writes how far
## every pixel is from the eye, and the camera it was seen with. Forward+ only.
##
## The overlay viewport is drawn before the main one (Godot draws a child
## viewport first), so it reads the frame before. QUAD_SHADER allows for the
## camera's turn and step since: only something that moved by itself is a frame
## behind.

const COMPUTE := """#version 450
layout(local_size_x = 8, local_size_y = 8, local_size_z = 1) in;
// The head of Godot's SceneData, as EfpDisplayPass reads it.
layout(set = 0, binding = 0, std140) uniform SceneDataBlock {
	mat4 projection_matrix;
	mat4 inv_projection_matrix;
	vec4 inv_view_rows[3];
	vec4 view_rows[3];
} scene;
layout(set = 0, binding = 1) uniform sampler2D scene_depth;
layout(set = 0, binding = 2, r32f) uniform restrict writeonly image2D far_image;
layout(set = 0, binding = 3, rgba32f) uniform restrict writeonly image2D eye_image;
void main() {
	ivec2 p = ivec2(gl_GlobalInvocationID.xy);
	ivec2 size = imageSize(far_image);
	if (p.x < size.x && p.y < size.y) {
		vec2 ndc = (vec2(p) + 0.5) / vec2(size) * 2.0 - 1.0;
		vec4 v = scene.inv_projection_matrix * vec4(ndc, texelFetch(scene_depth, p, 0).r, 1.0);
		imageStore(far_image, p, vec4(-v.z / v.w));
	}
	if (p.y == 0 && p.x < 4) {
		mat4 m = scene.projection_matrix;
		imageStore(eye_image, p, p.x < 3 ? scene.inv_view_rows[p.x] : vec4(m[0][0], m[1][1], m[2][0], m[2][1]));
	}
}
"""

## Fills the overlay viewport's depth before anything else is drawn in it, and
## no colour.
const QUAD_SHADER := """shader_type spatial;
render_mode unshaded, blend_mix, depth_draw_always, cull_disabled, fog_disabled, shadows_disabled, skip_vertex_transform;
uniform sampler2D scene_far : filter_nearest, repeat_disable;
uniform sampler2D scene_eye : filter_nearest, repeat_disable;
void vertex() {
	POSITION = vec4(VERTEX.xy, 1.0, 1.0);
}
void fragment() {
	vec4 r0 = texelFetch(scene_eye, ivec2(0, 0), 0);
	vec4 r1 = texelFetch(scene_eye, ivec2(1, 0), 0);
	vec4 r2 = texelFetch(scene_eye, ivec2(2, 0), 0);
	vec4 lens = texelFetch(scene_eye, ivec2(3, 0), 0);
	vec4 v = INV_PROJECTION_MATRIX * vec4(SCREEN_UV * 2.0 - 1.0, 0.5, 1.0);
	vec3 ray = mat3(INV_VIEW_MATRIX) * (v.xyz / v.w);
	// The same direction from the eye the depth was seen with.
	vec3 was = r0.xyz * ray.x + r1.xyz * ray.y + r2.xyz * ray.z;
	vec2 uv = vec2(lens.x * was.x + lens.z * was.z, lens.y * was.y + lens.w * was.z) / -was.z * 0.5 + 0.5;
	DEPTH = 0.0;
	if (was.z < 0.0 && uv.x >= 0.0 && uv.x <= 1.0 && uv.y >= 0.0 && uv.y <= 1.0) {
		vec3 seen = was / -was.z * texture(scene_far, uv).r;
		vec3 at = vec3(dot(r0.xyz, seen) + r0.w, dot(r1.xyz, seen) + r1.w, dot(r2.xyz, seen) + r2.w);
		vec4 clip = PROJECTION_MATRIX * (VIEW_MATRIX * vec4(at, 1.0));
		DEPTH = clip.w > 0.0 ? clamp(clip.z / clip.w, 0.0, 1.0) : 1.0;
	}
	ALBEDO = vec3(0.0);
	ALPHA = 0.0;
}
"""

## What QUAD_SHADER reads; empty until the first frame.
var far := Texture2DRD.new()
var eye := Texture2DRD.new()
## A frame has been kept.
var kept := false

var _rd: RenderingDevice
var _shader := RID()
var _pipeline := RID()
var _sampler := RID()
var _far := RID()
var _eye := RID()
var _size := Vector2i.ZERO
var _failed := false

## Whether this renderer can keep its depth (Forward+, not headless).
static func possible() -> bool:
	return VideoOptions.forward_plus_running() and RenderingServer.get_rendering_device() != null

## Adds `effect` after the ones `camera` has.
static func add_effect(camera: Camera3D, effect: CompositorEffect) -> void:
	var comp := camera.compositor if camera.compositor != null else Compositor.new()
	var all := comp.compositor_effects
	all.append(effect)
	comp.compositor_effects = all
	camera.compositor = comp

func _init() -> void:
	effect_callback_type = EFFECT_CALLBACK_TYPE_POST_TRANSPARENT
	access_resolved_depth = true

func _notification(what: int) -> void:
	if what == NOTIFICATION_PREDELETE and _rd != null:
		var rids := [_pipeline, _shader, _sampler, _far, _eye]
		var rd := _rd
		RenderingServer.call_on_render_thread(func() -> void:
			for r: RID in rids:
				if r.is_valid():
					rd.free_rid(r))

func _start() -> bool:
	_rd = RenderingServer.get_rendering_device()
	if _rd == null:
		return false
	var src := RDShaderSource.new()
	src.language = RenderingDevice.SHADER_LANGUAGE_GLSL
	src.source_compute = COMPUTE
	var spirv := _rd.shader_compile_spirv_from_source(src)
	var err := spirv.get_stage_compile_error(RenderingDevice.SHADER_STAGE_COMPUTE)
	if err != "":
		push_error("SceneDepth: %s" % err)
		return false
	_shader = _rd.shader_create_from_spirv(spirv)
	_pipeline = _rd.compute_pipeline_create(_shader)
	_sampler = _rd.sampler_create(RDSamplerState.new())
	_eye = _texture(Vector2i(4, 1), RenderingDevice.DATA_FORMAT_R32G32B32A32_SFLOAT)
	eye.texture_rd_rid = _eye
	return true

func _texture(size: Vector2i, format: RenderingDevice.DataFormat) -> RID:
	var tf := RDTextureFormat.new()
	tf.width = size.x
	tf.height = size.y
	tf.format = format
	tf.usage_bits = RenderingDevice.TEXTURE_USAGE_STORAGE_BIT | RenderingDevice.TEXTURE_USAGE_SAMPLING_BIT
	return _rd.texture_create(tf, RDTextureView.new())

func _render_callback(_type: int, render_data: RenderData) -> void:
	if _failed:
		return
	if _rd == null and not _start():
		_failed = true
		return
	var rsb := render_data.get_render_scene_buffers() as RenderSceneBuffersRD
	var rsd := render_data.get_render_scene_data() as RenderSceneDataRD
	if rsb == null or rsd == null:
		return
	var size := rsb.get_internal_size()
	if size.x <= 0 or size.y <= 0:
		return
	if size != _size:
		var old := _far
		_far = _texture(size, RenderingDevice.DATA_FORMAT_R32_SFLOAT)
		far.texture_rd_rid = _far
		if old.is_valid():
			_rd.free_rid(old)
		_size = size
	var uniforms: Array[RDUniform] = []
	for u: Array in [[RenderingDevice.UNIFORM_TYPE_UNIFORM_BUFFER, [rsd.get_uniform_buffer()]],
			[RenderingDevice.UNIFORM_TYPE_SAMPLER_WITH_TEXTURE, [_sampler, rsb.get_depth_layer(0)]],
			[RenderingDevice.UNIFORM_TYPE_IMAGE, [_far]], [RenderingDevice.UNIFORM_TYPE_IMAGE, [_eye]]]:
		var x := RDUniform.new()
		x.uniform_type = u[0]
		x.binding = uniforms.size()
		for id: RID in u[1]:
			x.add_id(id)
		uniforms.append(x)
	var list := _rd.compute_list_begin()
	_rd.compute_list_bind_compute_pipeline(list, _pipeline)
	_rd.compute_list_bind_uniform_set(list, UniformSetCacheRD.get_cache(_shader, 0, uniforms), 0)
	_rd.compute_list_dispatch(list, (size.x + 7) >> 3, (size.y + 7) >> 3, 1)
	_rd.compute_list_end()
	kept = true
