extends SceneTree

## Round 895: the skill withdrawal's wire and rules (SkillWithdrawNet) and the
## gold table's reader (LevelDataReader.parse_gold_min). Synthetic values only.
##
##   godot4 --headless --path client --script res://scripts/net/skill_withdraw_net_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _test_request() -> void:
	var b := SkillWithdrawNet.encode_request(3001, 1234, 2)
	_check(b.size() == 9, "the request is 9 bytes: u32 potion, u32 id, u8 target")
	_check(b.decode_u32(0) == 3001 and b.decode_u32(4) == 1234 and b.decode_u8(8) == 2, "its fields round-trip")

func _test_results() -> void:
	var ok := PackedByteArray([1, 0x66, 0, 0, 0])
	var r := SkillWithdrawNet.decode_result(SkillWithdrawNet.OP_SKILL_RESULT, ok)
	_check(r.get("ok") == true and int(r.get("id")) == 102, "0xB202 {1, u32 id} reads the id")
	var mok := PackedByteArray([1, 1, 1, 0, 0, 4])
	var m := SkillWithdrawNet.decode_result(SkillWithdrawNet.OP_MASTERY_RESULT, mok)
	_check(m.get("ok") == true and int(m.get("id")) == 257 and int(m.get("level")) == 4, "0xB203 {1, u32 mastery, u8 level}")
	_check(SkillWithdrawNet.decode_result(SkillWithdrawNet.OP_MASTERY_RESULT, ok).is_empty(), "a 0xB203 without its level does not read")
	var fail := PackedByteArray([2, 0x05, 0x78])
	var f := SkillWithdrawNet.decode_result(SkillWithdrawNet.OP_SKILL_RESULT, fail)
	_check(f.get("ok") == false and int(f.get("code")) == 0x7805, "{2, u16 code} reads the refusal")
	_check(SkillWithdrawNet.decode_result(SkillWithdrawNet.OP_SKILL_RESULT, PackedByteArray([2, 1])).is_empty(), "a short refusal does not read")
	_check(SkillWithdrawNet.decode_result(SkillWithdrawNet.OP_SKILL_RESULT, PackedByteArray([3, 0, 0, 0, 0])).is_empty(), "another result byte does not read")

func _test_skill_points() -> void:
	var b := PackedByteArray([2, 0x3f, 0, 0, 0, 1])
	var sp := SkillWithdrawNet.decode_skill_points(b)
	_check(sp.size() == 2 and int(sp[0]) == 63 and sp[1] == true, "0x304E kind 2 reads the skill points")
	_check(SkillWithdrawNet.decode_skill_points(PackedByteArray([1, 0, 0, 0, 0, 0, 0, 0, 0, 1])).is_empty(), "kind 1 (gold) is not the skill points")
	_check(RewardNoticeNet.decode_gold(b).is_empty(), "and kind 2 is not gold")

func _test_bag_type() -> void:
	var t := PackedInt32Array([3, 3, 13, 1])
	_check(SkillWithdrawNet.bag_window_type("ITEM_MALL_SKILL_RESTORATION_POTION", t) == SkillWithdrawNet.TYPE_POTION, "the mall potion opens type 3")
	_check(SkillWithdrawNet.bag_window_type("ITEM_QNO_RM_OLDWOMAN_2_02", t) == SkillWithdrawNet.TYPE_POTION, "the scroll opens type 3")
	_check(SkillWithdrawNet.bag_window_type("ITEM_QSP_ALL_POTION_1_01", PackedInt32Array([3, 3, 9, 1])) == 0, "the herbalist's potion does not open from the bag")
	_check(SkillWithdrawNet.bag_window_type("ITEM_MALL_SKILL_RESTORATION_POTION", PackedInt32Array([3, 3, 13, 9])) == 0, "TypeID4 9 is excluded")
	_check(SkillWithdrawNet.bag_window_type("ITEM_MALL_SKILL_RESTORATION_POTION", PackedInt32Array([3, 3, 13, 0x11])) == 0, "TypeID4 0x11 is excluded")
	_check(SkillWithdrawNet.bag_window_type("ITEM_EVENT_SKILL_RESTORATION_POTION", t) == 0, "the event potion is not one of them")

func _test_fail_lines() -> void:
	_check(SkillWithdrawNet.fail_line(0x7805, null) == "Cannot withdraw the skill due to insufficient liquid of refreshment.", "0x7805's English line")
	_check(SkillWithdrawNet.fail_line(0x7806, null) == "Cannot withdraw the skill because it is required by other skill.", "0x7806's English line")
	_check(SkillWithdrawNet.fail_line(0x7800, null) == "", "a code without a message has no line")
	var rows := "1\tUIIT_MSG_WITHDRAW_SKILL_FAIL_NOT_ENOUGH_GOLD\t\t\t\t\t\t\t<gold words>"
	var table := UiTextTable.parse(rows.to_utf16_buffer())
	_check(SkillWithdrawNet.fail_line(0x7804, table) == "<gold words>", "the table's words win over the fallback")
	for code in range(0x7801, 0x7807):
		_check(SkillWithdrawNet.fail_line(code, null) != "", "0x%x has a message" % code)

func _test_box_rules() -> void:
	_check(SkillWithdrawNet.n_max(3, 5) == 3, "n_max is the dependency limit under the potions")
	_check(SkillWithdrawNet.n_max(3, 1) == 1, "and the potions under the limit")
	_check(SkillWithdrawNet.skill_limit(3, []) == 3, "no dependant: every level can go")
	_check(SkillWithdrawNet.skill_limit(3, [2, 1]) == 1, "a dependant needing level 2 leaves one level")
	_check(SkillWithdrawNet.skill_limit(2, [2]) == 0, "a dependant needing the level leaves none")
	_check(SkillWithdrawNet.mastery_limit(10, [5, 4]) == 5, "the mastery keeps the highest level a skill of it needs")
	_check(SkillWithdrawNet.sp_shown([30, 20, 10], 2, SkillWithdrawNet.TYPE_POTION) == 50, "type 3 shows the whole SP")
	_check(SkillWithdrawNet.sp_shown([30, 20, 10], 3, SkillWithdrawNet.TYPE_HERBALIST) == 48, "type 2 shows SP - SP*20/100")
	_check(SkillWithdrawNet.sp_shown([9], 1, SkillWithdrawNet.TYPE_HERBALIST) == 8, "and truncates (9 -> 8)")
	_check(SkillWithdrawNet.link_gold(7, 5) == 1050, "a link's gold: (5/10+1) * 7*100")
	_check(SkillWithdrawNet.link_gold(7, 3) == 910, "(3/10+1) * 700")
	_check(SkillWithdrawNet.link_gold(0, 3) == 0, "no gold table, no price")
	_check(SkillWithdrawNet.gold_needed(7, [5, 3, 1], 3) == 2730, "three links' gold summed")
	_check(SkillWithdrawNet.gold_needed(7, [9, 8, 7, 6, 5], 5) == 5950, "a mastery's five steps (levels 9..5)")

func _test_gold_table() -> void:
	var text := "1\t7\t0\n2\t10\t0\n// note\nbad\trow\n"
	var t := LevelDataReader.parse_gold_min(text.to_utf16_buffer())
	_check(t.size() == 2 and int(t[1]) == 7 and int(t[2]) == 10, "levelgold: level -> minimum (columns 0, 1)")
	_check(LevelDataReader.parse_gold_min(PackedByteArray()).is_empty(), "an empty table reads empty")

func _init() -> void:
	_test_request()
	_test_results()
	_test_skill_points()
	_test_bag_type()
	_test_fail_lines()
	_test_box_rules()
	_test_gold_table()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)
