extends SceneTree

## Round 1060: a skill sees the most time left among its own and its group's
## records (an older expired record must not hide an active group one).
var _failures := 0

func _check(ok: bool, label: String) -> void:
	if not ok:
		_failures += 1
	print(("ok  " if ok else "FAIL ") + label)

func _init() -> void:
	var sc := SkillCooldowns.new()
	# A (group 2) is short, B (group 2) is long; B was armed while A still ran.
	sc.arm(1, 2, 1000)
	sc.arm(2, 2, 10000)
	sc.tick(1000)
	_check(sc.remaining_ms(2, 2) == 9000, "B still has 9000 ms")
	_check(sc.remaining_ms(3, 2) == 9000, "another skill of group 2 sees B's 9000 ms")
	_check(is_equal_approx(sc.ratio(3, 2), 0.9), "the bar ratio is 0.9, not 0")
	_check(sc.flash(3, 2) == 0.0, "no ready flash while the group is busy")
	# After the long one expires: tail flash shows on a group member.
	sc.tick(9000)
	_check(sc.remaining_ms(3, 2) == 0, "group free once the long record ends")
	_check(sc.flash(3, 2) > 0.0, "group ready flash shows")
	print("skill_cooldowns: %d failure(s)" % _failures)
	quit(1 if _failures > 0 else 0)
