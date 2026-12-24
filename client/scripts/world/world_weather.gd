extends Node3D
class_name WorldWeather

## Round 958. One weather manager per world, centred on the point the
## camera looks at (round 1074). The server
## chooses kind and amount. The client eases the amount, emits particles
## and lets old ones finish on kind changes. See docs/protocol/weather.md.

const CLEAR := 1
const RAIN := 2
const SNOW := 3
const RAMP_SECONDS := 5.0
const WAVE_SECONDS := 1.2
const WEATHER_SHADER := preload("res://scripts/world/world_weather.gdshader")

class Particle:
	var pos: Vector3
	var ground := NAN
	var drift := Vector2.ZERO
	var age := 0.0

class Batch:
	var path: String
	var particles: Array[Particle] = []
	var instances: MultiMesh
	var loaded := false

	func _init(filename: String) -> void:
		path = "Weather\\" + filename + ".ddj"

var texture_for: Callable
var ground_at: Callable
## Where the camera looks: the character, not the camera's own position
## (READ c:0xa427c0; c:0xbae580 places the camera behind this point).
var centre_at: Callable
var _kind := CLEAR
var _intensity := 0
var _target := 0
var _start := 0
var _elapsed := 0.0
var _carry := 0.0
var _rng := RandomNumberGenerator.new()
var _rain := Batch.new("rain1")
var _waves := Batch.new("rain2")
var _snow := Batch.new("snow1")
var _slow_snow := Batch.new("snow2")
var _batches: Array[Batch] = [_rain, _waves, _snow, _slow_snow]
var _triangle_grid: ArrayMesh
var _flash: ColorRect
var _flash_age := -1.0
var _next_flash := -1.0

func _ready() -> void:
	top_level = true
	global_transform = Transform3D.IDENTITY
	set_process(false)

func set_weather(kind: int, intensity: int) -> void:
	_kind = kind if kind == RAIN or kind == SNOW else CLEAR
	if _kind == CLEAR and intensity == 0:
		# An explicit off also clears old flakes and pending lightning.
		_target = 0
		_intensity = 0
		_carry = 0.0
		_flash_age = -1.0
		_next_flash = -1.0
		if _flash != null:
			_flash.hide()
		for batch in _batches:
			batch.particles.clear()
			if batch.instances != null:
				batch.instances.visible_instance_count = 0
		set_process(false)
		return
	if intensity != _target:
		_start = _intensity
		_target = intensity
		_elapsed = 0.0
	set_process(true)

func _process(delta: float) -> void:
	var camera := get_viewport().get_camera_3d()
	if camera == null:
		return
	_step(delta, centre_at.call() if centre_at.is_valid() else camera.global_position)
	for batch in _batches:
		_draw(batch)

func _step(delta: float, centre: Vector3) -> void:
	# READ c:0xa427c0, 0x9d4e80. An unchanged target keeps its ramp.
	if _intensity != _target:
		_elapsed = minf(_elapsed + delta, RAMP_SECONDS)
		_intensity = int(lerpf(_start, _target, _elapsed / RAMP_SECONDS))
	_advance(_waves, delta, centre)
	_advance(_rain, delta, centre)
	_advance(_snow, delta, centre)
	_advance(_slow_snow, delta, centre)
	_lightning(delta)
	if _kind == CLEAR:
		if _intensity == _target and _flash_age < 0.0 and _next_flash < 0.0:
			for batch in _batches:
				if not batch.particles.is_empty():
					return
			set_process(false)
		return
	# Don't replay missed births after a long pause or a scene load.
	_carry += minf(delta, 1.0) * _intensity * (2.0 if _kind == RAIN else 0.5)
	var count := int(_carry)
	_carry -= count
	for i in count:
		_emit(centre)

func _emit(centre: Vector3) -> void:
	var p := Particle.new()
	var radius := 600 if _kind == RAIN else 1000
	p.pos = centre + Vector3(_rng.randi_range(-radius, radius - 1),
			_rng.randi_range(500, 1499), _rng.randi_range(-radius, radius - 1)) * 0.1
	if _kind == RAIN:
		if ground_at.is_valid():
			p.ground = ground_at.call(p.pos)
		_rain.particles.append(p)
	else:
		p.drift = Vector2(_sign(), _sign()) * 2.0
		var batch := _slow_snow if _rng.randi() % 4 == 0 else _snow
		batch.particles.append(p)

func _sign() -> float:
	return -1.0 if _rng.randi() % 2 == 0 else 1.0

func _advance(batch: Batch, delta: float, centre: Vector3) -> void:
	var particles := batch.particles
	for i in range(particles.size() - 1, -1, -1):
		var p := particles[i]
		p.age += delta
		if batch == _waves:
			if p.age < WAVE_SECONDS:
				continue
		elif batch == _rain:
			# Difference of 4.9 * (10 + t)^2 at the two times.
			p.pos.y -= 4.9 * delta * (20.0 + 2.0 * p.age - delta)
			if p.pos.y >= centre.y - 500.0:
				if is_nan(p.ground) or p.pos.y >= p.ground:
					continue
				p.age = 0.0
				p.pos.y = p.ground + 0.5
				_waves.particles.append(p)
		else:
			p.pos.y -= delta * (10.0 if batch == _slow_snow else 12.0)
			if p.pos.y >= centre.y - 500.0:
				p.pos.x = wrapf(p.pos.x + p.drift.x * delta, centre.x - 100.0, centre.x + 100.0)
				p.pos.z = wrapf(p.pos.z + p.drift.y * delta, centre.z - 100.0, centre.z + 100.0)
				if Engine.get_process_frames() & 16:
					p.drift *= Vector2(_sign(), _sign())
				continue
		particles[i] = particles.back()
		particles.pop_back()

func _lightning(delta: float) -> void:
	# READ c:0xa427c0, 0xa42cc0. The sound starts immediately. The
	# second variant has only a delayed flash, the others a double flash.
	if _next_flash >= 0.0:
		_next_flash -= delta
		if _next_flash <= 0.0:
			_flash_age = 0.0
			_next_flash = -1.0
	elif _kind == RAIN and _flash_age < 0.0 and _rng.randi() % 3000 == 0:
		var sample := _rng.randi_range(1, 3)
		var audio := AudioService.instance()
		if audio != null:
			audio.play_file("prim\\snd\\etc\\lightning%d.wav" % sample)
		_next_flash = 0.5 if sample == 3 else 1.0
		if sample != 2:
			_flash_age = 0.0
	if _flash_age < 0.0:
		return
	if _flash == null:
		var layer := CanvasLayer.new()
		layer.layer = -1
		add_child(layer)
		_flash = ColorRect.new()
		_flash.mouse_filter = Control.MOUSE_FILTER_IGNORE
		_flash.set_anchors_preset(Control.PRESET_FULL_RECT)
		layer.add_child(_flash)
	_flash_age += delta
	var strength := maxf(0.0, 1.0 - absf(_flash_age - 0.1) / 0.1)
	_flash.color = Color(1, 1, 1, strength * 0.31)
	_flash.visible = strength > 0.0
	if _flash_age >= 0.2:
		_flash_age = -1.0

## The nine triangles share one transform per drop. The grid stays aligned
## to world X/Z, even under camera yaw and pitch (c:0xa44560, 0xa45710).
static func _grid() -> ArrayMesh:
	var vertices := PackedVector3Array()
	var uv := PackedVector2Array()
	for x in [-50, 0, 50]:
		for z in [-50, 0, 50]:
			for corner in [Vector2(0.5, 0.0), Vector2(1, 1), Vector2(0, 1)]:
				vertices.append(Vector3(x, 0, z))
				uv.append(corner)
	var arrays := []
	arrays.resize(Mesh.ARRAY_MAX)
	arrays[Mesh.ARRAY_VERTEX] = vertices
	arrays[Mesh.ARRAY_TEX_UV] = uv
	var mesh := ArrayMesh.new()
	mesh.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLES, arrays)
	mesh.custom_aabb = AABB(Vector3(-51, -1, -51), Vector3(102, 12, 102))
	return mesh

func _load_batch(batch: Batch) -> void:
	batch.loaded = true
	if not texture_for.is_valid():
		return
	var tex: Texture2D = texture_for.call(batch.path)
	if tex == null:
		return
	var view := MultiMeshInstance3D.new()
	view.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
	var mm := MultiMesh.new()
	mm.transform_format = MultiMesh.TRANSFORM_3D
	if batch == _waves:
		var mat := StandardMaterial3D.new()
		mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		mat.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
		mat.vertex_color_use_as_albedo = true
		mat.albedo_texture = tex
		mm.use_colors = true
		mm.mesh = PlaneMesh.new()
		view.material_override = mat
	else:
		var mat := ShaderMaterial.new()
		mat.shader = WEATHER_SHADER
		mat.set_shader_parameter("art", tex)
		mat.set_shader_parameter("rain", batch == _rain)
		if _triangle_grid == null:
			_triangle_grid = _grid()
		mm.mesh = _triangle_grid
		view.material_override = mat
	batch.instances = mm
	view.multimesh = mm
	add_child(view)

func _draw(batch: Batch) -> void:
	var count := batch.particles.size()
	if count > 0 and not batch.loaded:
		_load_batch(batch)
	var mm := batch.instances
	if mm == null:
		return
	if count > mm.instance_count:
		mm.instance_count = maxi(64, nearest_po2(count))
	mm.visible_instance_count = count
	for i in count:
		var p := batch.particles[i]
		var transform_at := Transform3D(Basis.IDENTITY, p.pos)
		if batch == _waves:
			var scale_at := maxf(0.001, p.age / 0.3)
			transform_at.basis = Basis.from_scale(Vector3(scale_at, 1.0, scale_at))
			mm.set_instance_color(i, Color(1, 1, 1, 1.0 - scale_at * 63.0 / 255.0))
		mm.set_instance_transform(i, transform_at)
