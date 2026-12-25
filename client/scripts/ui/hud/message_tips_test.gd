extends SceneTree
## Round 1094: the guide messages' table and the marks' small rules. Synthetic data.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _initialize() -> void:
	var tips := MessageTips.new()
	_check(tips.pick(0, 10) == "", "no table: no message")
	tips.parse("1\t1\t0\t1\t40\t0\tT_CH\r\n1\t2\t1\t1\t40\t1\tT_EU\n1\t3\t3\t35\t90\t2\tT_HIGH\n0\t4\t3\t1\t90\t2\tT_OFF\n1\t5\n")
	_check(tips.ids_for(0, 10) == ["T_CH"] and tips.ids_for(1, 10) == ["T_EU"], "by race")
	_check(tips.ids_for(0, 41) == ["T_HIGH"] and tips.ids_for(1, 35) == ["T_EU", "T_HIGH"], "by level, both ends in")
	_check(tips.ids_for(0, 91).is_empty() and tips.pick(0, 91) == "", "none for the rest")
	_check(GuildPlateNet.plate_text("G", "", "Boss") == "[G * (Boss)]" and GuildPlateNet.plate_text("G", "n", "Boss") == "[G * n(Boss)]"
		and GuildPlateNet.plate_text("G", "n") == "[G * n]" and GuildPlateNet.plate_text("", "", "Boss") == "", "the position in the guild line")
	var body := PackedByteArray([7, 0, 0, 0, 9, 0, 0, 0, 1, 0, 0x47, 0, 0])
	body.resize(13 + 12)
	body.append_array([2, 1])
	var d := GuildPlateNet.decode_entity(body)
	_check(int(d.get("role", -1)) == 2 and int(d.get("war_flag", -1)) == 1, "0x30FF's position: %s" % d)
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)
