extends SceneTree

## Round 1085: the equipment view's idle pose advances only while its window
## is shown (READ, vslot_012 0x6ab6b0 tests 0xb8f530). While hidden the phase
## takes the frame's clock back, so the pose stays put (docs/TODO.md, The
## inventory window).
##
## Run headless: godot --headless --path client --script res://scripts/ui/paper_doll_pose_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var t := 10.0
	var phase := 0.4
	var delta := 0.25
	# Hidden: the clock moves on, the phase gives that frame back.
	var held := PaperDoll.held_phase(phase, false, delta)
	_check(is_equal_approx((t + delta) + held, t + phase),
		"a hidden doll's pose stays where it was (phase %.3f -> %.3f)" % [phase, held])
	# Shown: the phase is untouched, so the clock advances the pose.
	_check(PaperDoll.held_phase(phase, true, delta) == phase,
		"a shown doll's phase is left to the clock")

	var world := load("res://scripts/World3D.gd") as GDScript
	_check(world != null and world.get_script_constant_map().has("PAPER_DOLL_META"),
		"World3D tags the doll's skeleton")
	var src := FileAccess.get_file_as_string("res://scripts/World3D.gd")
	_check(src.contains("PaperDoll.held_phase(float(entry[3]), false, delta)"),
		"the animate tick holds the doll's phase while it is hidden")

	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILED %d" % _failures)
	quit(1 if _failures > 0 else 0)
