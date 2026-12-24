extends SceneTree

## Round 958. Synthetic 0x3809 updates, ground heights and textures.
var _failures := 0

func _check(ok: bool, label: String) -> void:
	if not ok:
		_failures += 1
	print(("ok  " if ok else "FAIL ") + label)

func _init() -> void:
	call_deferred("_run")

func _run() -> void:
	var w := WorldWeather.new()
	root.add_child(w)
	w._rng.seed = 17
	w.ground_at = func(_p: Vector3) -> float: return 0.0
	var image := Image.create_empty(4, 4, false, Image.FORMAT_RGBA8)
	image.fill(Color.WHITE)
	var art := ImageTexture.create_from_image(image)
	w.texture_for = func(_path: String) -> Texture2D: return art
	var eye := Vector3(260, 40, 40)
	_check(not w.is_processing(), "idle at startup")
	w.set_weather(w.RAIN, 100)
	for i in 10:
		w._step(0.25, eye)
	_check(w._intensity == 50, "half strength after 2.5 seconds")
	w.set_weather(w.RAIN, 100)
	for i in 10:
		w._step(0.25, eye)
	_check(w._intensity == 100, "repeat does not restart the ramp")
	_check(not w._waves.particles.is_empty(), "landed drops make waves")
	var wave := w._waves.particles[0]
	_check(wave.pos.y == 0.5, "surface offset")
	w._advance(w._waves, 1.2, eye)
	_check(w._waves.particles.is_empty(), "waves expire at 1.2 seconds")
	w._rain.particles.clear()
	w._carry = 0.0
	w._step(0.25, eye)
	_check(w._rain.particles.size() == 50, "rain rate is twice the amount per second")
	var drop := w._rain.particles[0]
	var pos := drop.pos
	var offset := pos - eye
	_check(absf(offset.x) <= 60 and absf(offset.z) <= 60 and offset.y >= 50 and offset.y < 150, "camera-relative spawn volume")
	w._draw(w._rain)
	_check(w._rain.instances.visible_instance_count == 50 and w._triangle_grid.surface_get_array_len(0) == 27, "nine triangles per drop in one batch")
	w.set_weather(w.RAIN, 0)
	w._step(0.25, eye)
	_check(w._intensity == 95 and is_equal_approx(drop.pos.y, pos.y - 4.9 * 0.25 * 20.25), "ramp down and accelerating fall")
	w.set_weather(w.CLEAR, 120)
	for i in 24:
		w._step(0.25, eye)
	w._draw(w._rain)
	_check(w._rain.instances.visible_instance_count == 0 and w._waves.particles.is_empty() and not w.is_processing(), "natural clearing drains and sleeps")
	w.set_weather(w.CLEAR, 0)
	w.set_weather(w.SNOW, 8)
	for i in 20:
		w._step(0.25, eye)
	w._snow.particles.clear()
	w._slow_snow.particles.clear()
	w._carry = 0.0
	for i in 60:
		w._step(0.25, eye)
	_check(w._snow.particles.size() + w._slow_snow.particles.size() == 60, "snow rate is half the amount per second")
	_check(not w._snow.particles.is_empty() and not w._slow_snow.particles.is_empty(), "both snow speeds emitted")
	eye.x += 400.0
	for batch in [w._snow, w._slow_snow]:
		var flake: WorldWeather.Particle = batch.particles[0]
		var height := flake.pos.y
		w._advance(batch, 0.25, eye)
		var speed := 12.0 if batch == w._snow else 10.0
		_check(is_equal_approx(height - flake.pos.y, speed * 0.25) and absf(flake.pos.x - eye.x) <= 100, "flake falls and wraps by camera")
		w._draw(batch)
	w._next_flash = 0.001
	w._lightning(0.05)
	_check(w._flash.visible and w._flash.mouse_filter == Control.MOUSE_FILTER_IGNORE, "delayed flash leaves input alone")
	w.set_weather(w.CLEAR, 0)
	_check(not w.is_processing() and not w._flash.visible and w._snow.instances.visible_instance_count == 0 and w._slow_snow.instances.visible_instance_count == 0, "off immediately clears batches and lightning")
	# Round 1059: a zero-amount rain (the server's kind-change step) rolls no
	# thunder/flash.
	w.set_weather(w.RAIN, 0)
	w._rng.seed = 1
	var flashed := false
	for i in 20000:
		w._flash_age = -1.0
		w._next_flash = -1.0
		w._lightning(0.0)
		if w._flash_age >= 0.0:
			flashed = true
	_check(not flashed, "no lightning at rain intensity 0")
	w.free()
	print("world_weather: %d failures" % _failures)
	quit(1 if _failures > 0 else 0)
