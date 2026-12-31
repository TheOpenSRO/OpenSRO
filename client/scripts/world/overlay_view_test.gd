extends SceneTree

## OverlayView (round 702 rework): the overlay viewport is shown over the
## whole window at any UI scale (the final review found it doubled from the
## top-left corner at content_scale_factor 2.0), and it stops rendering when
## asked (the front-end's backdrop).
##
## `godot4 --headless --path client --script res://scripts/world/overlay_view_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_run.call_deferred()

func _run() -> void:
	await process_frame
	var view := OverlayView.new()
	root.add_child(view)
	var cam := Camera3D.new()
	root.add_child(cam)
	view.follow(cam)
	for scale in [1.0, 1.5, 2.0]:
		root.content_scale_factor = scale
		await process_frame
		await process_frame
		var want := root.get_visible_rect().size
		var got := view.shown_rect().size
		_check(got.distance_to(want) < 1.0,
			"UI scale %.1f: the overlay covers the window's %s UI units (got %s)" % [scale, str(want), str(got)])
	root.content_scale_factor = 1.0
	_check((cam.cull_mask & OverlayView.BIT) == 0, "the followed camera leaves the overlay layer out")
	view.cover()
	_check(OverlayView.twice and cam.compositor == null and OverlayView.layers() == OverlayView.BIT | OverlayView.SCENE_BIT
		and (cam.cull_mask & OverlayView.SCENE_BIT) != 0, "without a RenderingDevice the names are drawn in the 3D view too")
	_check(OverlayView.priority() > 123, "... after the fog, the effects and the sun's flare")
	var env := Environment.new()
	env.tonemap_mode = Environment.TONE_MAPPER_FILMIC
	env.tonemap_white = 6.0
	cam.environment = env
	var bloom := RetailBloom.new(false)
	root.add_child(bloom)
	view.cover(bloom)
	await process_frame
	var mine: Environment = view._camera.environment
	_check(mine.tonemap_mode == env.tonemap_mode and mine.tonemap_white == 6.0, "... and here with the 3D view's tone map")
	_check(not view.shown_rect().visible and bloom._material.get_shader_parameter("overlay_on") == true, "the bloom's pass shows them")
	bloom.visible = false
	await process_frame
	_check(view.shown_rect().visible, "without the bloom the overlay shows them itself")
	bloom.free()
	SceneDepth.add_effect(cam, CompositorEffect.new())
	SceneDepth.add_effect(cam, CompositorEffect.new())
	_check(cam.compositor.compositor_effects.size() == 2, "a camera keeps the effects it had")
	view.set_rendering(false)
	_check(not view.shown_rect().visible, "set_rendering(false) hides the overlay")
	view.set_rendering(true)
	_check(view.shown_rect().visible, "set_rendering(true) shows it again")
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)
