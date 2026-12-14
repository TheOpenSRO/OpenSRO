extends SceneTree

## Round 894: monsters knock players down and back (PlayerKnock) -- the knock
## on the wire (CombatNet.StrikeKnock after OpMonsterAttacked's blow list),
## the knockdown's book and timer, and World3D's wiring of it.
##   godot4 --headless --path client --script res://scripts/world/player_knock894_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_wire()
	_book()
	_wiring()
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

## A synthetic blow: the 33 bytes, the 13-byte wall block (zero), the skill
## id, then -- when `blows` or `knock` -- the blow count and its entries, then
## the knock [kind, region, x, y, z].
static func _payload(skill: int, blows: Array, knock: Array) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(33)
	b.encode_s64(0, 9894300)
	b.encode_s64(8, 7)
	b.encode_s32(16, 20)
	b.encode_s32(21, 80)
	if skill == 0 and blows.is_empty() and knock.is_empty():
		return b
	b.resize(33 + 13 + 4)
	b.encode_u32(46, skill)
	if blows.is_empty() and knock.is_empty():
		return b
	b.append(blows.size())
	for d in blows:
		var e := PackedByteArray()
		e.resize(5)
		e.encode_s32(0, int(d))
		b.append_array(e)
	if not knock.is_empty():
		var k := PackedByteArray()
		k.resize(15)
		k.encode_u8(0, int(knock[0]))
		k.encode_u16(1, int(knock[1]))
		k.encode_s32(3, int(knock[2]))
		k.encode_s32(7, int(knock[3]))
		k.encode_s32(11, int(knock[4]))
		b.append_array(k)
	return b

func _wire() -> void:
	var m := CombatNet.decode_monster_attacked(_payload(9894001, [], [4, 0x61a8, 1002, -32, 1020]))
	_check(m != null and m.knock != null and m.knock.kind == 4 and m.knock.region == 0x61a8
		and m.knock.point == Vector3(1002, -32, 1020), "a knockdown after a one-blow swing (count 0) decodes")
	_check(m != null and m.skill_id == 9894001 and m.hits.is_empty() and m.wall == null and m.damage == 20,
		"the blow itself reads as before under the knock")
	var multi := CombatNet.decode_monster_attacked(_payload(9894001, [11, 12, 0], [5, 0x61a8, 900, 0, 950]))
	_check(multi != null and multi.hits.size() == 3 and multi.knock != null and multi.knock.kind == 5
		and multi.knock.point == Vector3(900, 0, 950), "a knockback after a three-blow list decodes")
	var plain := CombatNet.decode_monster_attacked(_payload(9894001, [], []))
	_check(plain != null and plain.knock == null and plain.skill_id == 9894001, "no knock: null")
	_check(CombatNet.decode_monster_attacked(_payload(0, [], [])).knock == null, "a bare 33-byte blow: no knock")
	var bad := CombatNet.decode_monster_attacked(_payload(9894001, [], [9, 1, 2, 3, 4]))
	_check(bad != null and bad.knock == null, "a kind that is no knock is not one")
	var cut := _payload(9894001, [], [4, 1, 2, 3, 4])
	cut.resize(cut.size() - 2)
	_check(CombatNet.decode_monster_attacked(cut).knock == null, "a cut suffix is no knock")

func _book() -> void:
	var k := PlayerKnock.new()
	_check(not k.any() and not k.is_down(7), "nobody down at first")
	_check(k.knock_down(7, 1000), "a knockdown starts")
	_check(k.is_down(7) and k.due_at(7) == 4500, "down until 3000 + 500 ms later (KO_RecoverTime + the enter's 500)")
	_check(not k.knock_down(7, 2000) and k.due_at(7) == 4500, "no knockdown on one already down")
	_check(k.stand_ups(4499).is_empty() and k.is_down(7), "not up a millisecond early")
	_check(k.stand_ups(4500) == [7] and not k.is_down(7) and not k.any(), "up at 3.5 s, off the book")
	_check(PlayerKnock.hit_clip(true, 3) == 64 and PlayerKnock.hit_clip(false, 3) == 3, "a hit while down plays 64")
	k.knock_down(8, 0)
	k.forget(8)
	_check(not k.is_down(8), "forget")

func _wiring() -> void:
	var src := FileAccess.get_file_as_string("res://scripts/World3D.gd")
	var draw := src.find("func _draw_monster_strike(")
	var land := src.find("_after(strike_after, _land_player_knock.bind(attacked, on_self))", draw)
	_check(draw > 0 and land > draw and land < src.find("\nfunc ", draw + 10), "the blow's knock lands at its landing")
	_check(src.contains("PlayerKnock.hit_clip(_own_knocked_down(), BsrReader.AnimationEntry.TYPE_HIT)"), "this player's hit while down")
	_check(src.contains("PlayerKnock.hit_clip(_knock.is_down(character_id), BsrReader.AnimationEntry.TYPE_HIT)"), "another's hit while down")
	_check(src.contains("return _sit.locked(_player_anim_time) or _own_knocked_down()"), "the move lock holds a downed player")
	for f in ["func _cast_skill(", "func _attack_pvp(", "func _cast_on_character(", "func _attack_monster(", "func _own_move_blocked("]:
		var at := src.find(f)
		var held := src.find("_knock_holds(", at)
		_check(at > 0 and held > at and held < src.find("\nfunc ", at + 10), "%s holds while down" % f)
	_check(src.contains("_step_player_knocks()"), "the stand-up timer runs")
	_check(src.contains("action = PlayerKnock.ANI_DOWN_RM") and src.contains("return PlayerKnock.ANI_DOWN_RM"), "the lying loop, both bodies")
