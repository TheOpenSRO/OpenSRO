extends SceneTree

## Box tool (round 1301): a glow (EfpEffect.make_glow) behind a post, a wall
## and its own lamp, and with its middle past the screen's edge; counts the
## pixels it lights. Run it under both renderers (--rendering-method).
##   ... --script res://tools/glow_cover_probe.gd -- --out=/var/tmp/x.png

func _init() -> void:
	_run.call_deferred()

func _cmd(name: String, value = null) -> EfpReader.EfpCommand:
	var c := EfpReader.EfpCommand.new()
	c.name = name
	c.value = value
	c.space = 0
	c.time_flags = 0
	c.start = 0.0
	c.step = 1.0
	c.end = 0.0
	return c

func _state() -> EfpReader.EfpRenderState:
	var s := EfpReader.EfpRenderState.new()
	s.cull = 1
	s.src_blend = 5
	s.dest_blend = 2
	s.color_arg1 = 2
	s.color_arg2 = 0
	s.color_op = 4
	s.alpha_arg1 = 2
	s.alpha_arg2 = 0
	s.alpha_op = 4
	return s

func _plate() -> EfpReader.EfpNode:
	var n := EfpReader.EfpNode.new()
	n.name = "n"
	n.frames = 30
	n.extinct = _cmd("NormalTimeExtinct")
	n.emit.append(_cmd("StaticEmit", {"type": "SEFStaticEmit", "delay": 0, "duration": 400,
		"interval": 1, "max_live": 1, "per_trigger": 1.0}))
	n.view = _cmd("ViewBillboard")
	n.render = _cmd("RenderPlate")
	n.state = _state()
	var ref := EfpReader.EfpMeshRef.new()
	ref.mesh = ""
	ref.textures = PackedStringArray(["t.ddj"])
	n.meshes.append(ref)
	n.flags = {"u6": 1, "b1": 1}
	return n

func _box(size: Vector3, at: Vector3) -> MeshInstance3D:
	var out := MeshInstance3D.new()
	var box := BoxMesh.new()
	box.size = size
	var m := StandardMaterial3D.new()
	m.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	m.albedo_color = Color(0.05, 0.2, 0.05)
	box.material = m
	out.mesh = box
	out.position = at
	out.visible = false
	root.add_child(out)
	return out

func _picture() -> Image:
	for i in 4:
		await process_frame
		if EfpDisplayPass.active != null:
			EfpDisplayPass.active.submit(root.get_camera_3d())
	await RenderingServer.frame_post_draw
	return root.get_texture().get_image()

func _lit(a: Image, b: Image) -> int:
	var n := 0
	for y in range(0, a.get_height(), 2):
		for x in range(0, a.get_width(), 2):
			if a.get_pixel(x, y).r - b.get_pixel(x, y).r > 0.1:
				n += 1
	return n

func _run() -> void:
	var out := "/var/tmp/glow_cover.png"
	for a in OS.get_cmdline_user_args():
		if a.begins_with("--out="):
			out = a.trim_prefix("--out=")
	root.size = Vector2i(960, 540)
	EfpEffect.tick_gate = false
	var cam := Camera3D.new()
	cam.near = 1.0
	cam.far = 3000.0
	root.add_child(cam)
	var env := Environment.new()
	env.background_mode = Environment.BG_COLOR
	env.background_color = Color(0.1, 0.1, 0.2)
	cam.environment = env
	if RenderingServer.get_current_rendering_method() == "forward_plus":
		var p := EfpDisplayPass.new()
		EfpDisplayPass.active = p
		var c := Compositor.new()
		c.compositor_effects = [p]
		cam.compositor = c
	# The glow 100 before the eye, its bias 19.
	var host := Node3D.new()
	host.add_child(Skeleton3D.new())
	host.position = Vector3(0, 0, -100)
	root.add_child(host)
	var tree := _plate()
	var image := Image.create(16, 16, false, Image.FORMAT_RGBA8)
	image.fill(Color.WHITE)
	var white := ImageTexture.create_from_image(image)
	var fx := EfpEffect.from_template(EfpSim.compile(tree), func(_p): return white, func(_p): return null, 7)
	fx.loop = true
	fx.effect_scale = float(OS.get_environment("GLOW_SCALE")) if OS.has_environment("GLOW_SCALE") else 20.0
	host.add_child(fx)
	fx.follow_host(host, "", Vector3.ZERO)
	fx.use_display_blend()
	fx.make_glow()
	fx.set_glow_bias(19.0)
	fx.set_glow_alpha(255)
	var post := _box(Vector3(4, 200, 4), Vector3(0, 0, -60))
	var lamp := _box(Vector3(4, 200, 4), Vector3(0, 0, -90))
	var wall := _box(Vector3(300, 200, 4), Vector3(0, 0, -60))
	var got := {}
	for step: Array in [["free", null, 0.0], ["post", post, 0.0], ["lamp", lamp, 0.0], ["wall", wall, 0.0], ["edge", null, 1.0]]:
		if step[1] != null:
			(step[1] as Node3D).visible = true
		# Turned until the glow's middle is just past the screen's edge.
		cam.rotation.y = (atan(tan(deg_to_rad(cam.fov * 0.5)) * 16.0 / 9.0) + deg_to_rad(0.8)) * float(step[2])
		fx.set_glow_alpha(0)
		var without: Image = await _picture()
		fx.set_glow_alpha(255)
		var with: Image = await _picture()
		got[step[0]] = _lit(with, without)
		if step[0] == "edge":
			got["edge_middle_on_screen"] = cam.is_position_in_frustum(fx.placed_at())
		with.save_png(out.replace(".png", "_%s.png" % step[0]))
		if step[1] != null:
			(step[1] as Node3D).visible = false
	print("PROBE %s %s" % [RenderingServer.get_current_rendering_method(), str(got)])
	EfpDisplayPass.active = null
	print("PROBE %s sun %s" % [RenderingServer.get_current_rendering_method(), str(await _sun(cam, white))])
	quit(0)

## A wall's edge drawn over the sun in steps of 6 pixels: the light the flare
## adds to a pixel of the sky beside it, in 255ths.
func _sun(cam: Camera3D, white: Texture2D) -> Array:
	cam.compositor = null
	cam.rotation = Vector3.ZERO
	var flare := LensFlare.new()
	cam.add_child(flare)
	flare.setup({3: white})
	for i in [0, 1]:
		(flare.get_child(i) as Node3D).visible = i == 0
	var a_pixel := 2.0 * tan(deg_to_rad(cam.fov * 0.5)) * 100.0 / 540.0
	var wall := _box(Vector3(400, 400, 1), Vector3.ZERO)
	wall.visible = true
	var out := []
	for px in range(-36, 37, 6):
		wall.position = Vector3(-200.0 + px * a_pixel, 0, -100.5)
		flare.set_sun(Vector3(0, 0, -1), false)
		var without: Image = await _picture()
		flare.set_sun(Vector3(0, 0, -1), true)
		var with: Image = await _picture()
		out.append(roundi((with.get_pixel(480 + 60, 270).r - without.get_pixel(480 + 60, 270).r) * 255.0))
	return out
