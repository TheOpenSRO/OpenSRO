extends SceneTree

## Box tool (round 1279): a name plate half behind a pillar, drawn through
## OverlayView; counts its pixels free, beside the pillar and
## in front of it, standing and with the camera turning, with MSAA and after
## the window's size changed. --bloom puts the original's bloom under it, --grey
## gives the label an NPC's colour and outline (round 1308).
##   ... --script res://tools/overlay_depth_probe.gd -- --out=/var/tmp/x.png

func _init() -> void:
	_run.call_deferred()

func _count(img: Image, to: Rect2i) -> int:
	var n := 0
	for y in range(to.position.y, to.end.y):
		for x in range(to.position.x, to.end.x):
			var c := img.get_pixel(x, y)
			if c.r > 0.8 and c.g < 0.3 and c.b > 0.8:
				n += 1
	return n

func _run() -> void:
	var out := "/var/tmp/overlay_depth.png"
	for a in OS.get_cmdline_user_args():
		if a.begins_with("--out="):
			out = a.trim_prefix("--out=")
	root.size = Vector2i(1280, 720)
	var cam := Camera3D.new()
	cam.position = Vector3(0, 10, 60)
	cam.near = 0.5
	cam.far = 3000.0
	root.add_child(cam)
	var env := Environment.new()
	env.background_mode = Environment.BG_COLOR
	env.background_color = Color(0.2, 0.3, 0.4)
	# A back wall, for the clear is not tone mapped alike in both renderers.
	var wall := MeshInstance3D.new()
	var wall_mesh := QuadMesh.new()
	wall_mesh.size = Vector2(2000, 2000)
	var wall_mat := StandardMaterial3D.new()
	wall_mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	wall_mat.albedo_color = Color(0.55, 0.5, 0.4)
	wall_mesh.material = wall_mat
	wall.mesh = wall_mesh
	wall.position.z = -200
	root.add_child(wall)
	cam.environment = env
	# As the world's: Filmic, and with --bloom the original's bloom over it.
	env.tonemap_mode = Environment.TONE_MAPPER_FILMIC
	var bloom := RetailBloom.new()
	bloom.visible = "--bloom" in OS.get_cmdline_user_args()
	root.add_child(bloom)
	var view := OverlayView.new()
	root.add_child(view)
	view.follow(cam)
	view.cover(bloom)
	print("PROBE twice %s" % OverlayView.twice)
	var pillar := MeshInstance3D.new()
	var box := BoxMesh.new()
	box.size = Vector3(4, 60, 4)
	var m := StandardMaterial3D.new()
	m.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	m.albedo_color = Color(0.1, 0.5, 0.1)
	box.material = m
	pillar.mesh = box
	root.add_child(pillar)
	var label := Label3D.new()
	label.text = "Event So-Ok Merchant"
	label.font_size = 48
	label.pixel_size = 0.0013
	label.fixed_size = true
	label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	label.modulate = Color(1, 0, 1)
	label.outline_size = 0
	if "--grey" in OS.get_cmdline_user_args():
		label.modulate = Color(0.62, 0.82, 1.0)
		label.outline_size = 8
		label.outline_modulate = Color(0, 0, 0, 0.85)
		label.outline_render_priority = label.render_priority - 2
	label.layers = OverlayView.layers()
	label.render_priority = OverlayView.priority()
	label.position = Vector3(0, 10, -30)
	root.add_child(label)
	var all := Rect2i(0, 0, 1280, 720)
	var got := {}
	for step: Array in [["free", false, 0.0], ["behind", true, 0.0], ["turning", true, 1.5], ["in_front", true, 0.0],
			["antialias", true, 0.0], ["resized", true, 0.0], ["resized_free", false, 0.0], ["back", true, 0.0]]:
		root.msaa_3d = Viewport.MSAA_2X if step[0] == "antialias" else Viewport.MSAA_DISABLED
		if step[0] == "resized":
			for w: int in [1100, 700, 960]:
				root.size = Vector2i(w, w * 9 / 16)
				for i in 3:
					await process_frame
		elif step[0] == "back":
			root.size = Vector2i(1280, 720)
		pillar.visible = step[1]
		label.position.z = 30.0 if step[0] == "in_front" else -30.0
		for i in 12:
			cam.rotate_y(deg_to_rad(float(step[2]) * (1.0 if i % 2 == 0 else -1.0)))
			await process_frame
		if step[0] == "turning":
			cam.rotation = Vector3.ZERO
			await process_frame
		await RenderingServer.frame_post_draw
		var img := root.get_texture().get_image()
		all.size = img.get_size()
		got[step[0]] = _count(img, all)
		img.save_png(out.replace(".png", "_%s.png" % step[0]))
	print("PROBE pixels %s" % str(got))
	quit(0)
