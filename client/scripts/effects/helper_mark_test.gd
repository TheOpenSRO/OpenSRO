extends SceneTree

## The helper mark shares one decoration slot with the cape and war marks:
## cape mark first, then the guild war mark, then the helper mark.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _init() -> void:
	_check(HelperMark.shown(true, false, false, false), "the helper mark shows when its slot is free")
	_check(not HelperMark.shown(true, true, false, false), "a cape mark takes the slot first")
	_check(not HelperMark.shown(true, false, true, false), "a cape change hides it")
	_check(not HelperMark.shown(true, false, false, true), "the guild war mark takes the slot before it")
	_check(HelperMark.shown(true, false, false, false), "and it comes back when the earlier mark goes")
	_check(not HelperMark.shown(false, false, false, false), "no flag, no mark")
	if _failures > 0:
		print("%d failure(s)" % _failures)
		quit(1)
	else:
		print("ALL PASS")
		quit(0)
