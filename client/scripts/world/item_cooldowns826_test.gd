extends SceneTree

## Round 826: the item re-use timers (ItemCooldowns, READ 0x87a7b0 /
## 0x67cbf0) and the item reader's COOLTIME pair -- no game data.
## `godot4 --headless --path client --script res://scripts/world/item_cooldowns826_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var hp := PackedInt32Array([3, 3, 1, 1])
	var mp := PackedInt32Array([3, 3, 1, 2])
	_check(ItemCooldowns.arms_of(5, hp, 0, 0, 0, 0, false, 0) == [["k1", 1000]], "a China HP potion: kind 1 for 1000 ms")
	_check(ItemCooldowns.arms_of(5, hp, 0, 0, 0, 0, true, 0) == [["k1", 15000]], "a Europe one: 15000 ms")
	_check(ItemCooldowns.arms_of(5, hp, 0, 0, 30, 0, true, 0) == [["k1", 4000]], "a percentage potion: 4000 ms either way")
	_check(ItemCooldowns.arms_of(5, hp, 0, 0, 0, 0, false, ItemCooldowns.PANIC) == [["k1", 5000]], "in panic: + 4000")
	_check(ItemCooldowns.arms_of(6, mp, 0, 0, 0, 0, false, ItemCooldowns.COMBUSTION) == [["k2", 5000]], "an MP potion in combustion: kind 2, + 4000")
	_check(ItemCooldowns.arms_of(7, PackedInt32Array([3, 3, 1, 3]), 9, 2000, 0, 0, false, 0) == [["g9", 2000]],
		"a vigor potion with a COOLTIME: the group's entry, not kind 3")
	_check(ItemCooldowns.arms_of(8, PackedInt32Array([3, 3, 2, 1]), 0, 0, 0, 0, true, 0) == [["k13", 20000]], "pill TypeID4 1: kind 0xd, 20000")
	_check(ItemCooldowns.arms_of(9, PackedInt32Array([3, 3, 3, 1]), 0, 23000, 0, 0, false, 0) == [["r9", 23000]],
		"any item with a COOLTIME of group 0: its own id's entry")
	_check(ItemCooldowns.arms_of(9, PackedInt32Array([1, 1, 1, 1]), 0, 0, 0, 0, false, 0).is_empty(), "armour: nothing")
	# The key a slot shows.
	_check(ItemCooldowns.key_of(5, hp, 0, 0) == "k1" and ItemCooldowns.key_of(7, PackedInt32Array([3, 3, 1, 7]), 0, 0) == "k6",
		"slot keys: TypeID4 1 kind 1, 7 kind 6")
	_check(ItemCooldowns.key_of(7, PackedInt32Array([3, 3, 1, 6]), 0, 0) == "", "TypeID4 6 shows none")
	_check(ItemCooldowns.key_of(7, PackedInt32Array([3, 1, 7, 1]), 0, 0) == "k16" and ItemCooldowns.key_of(8, PackedInt32Array([3, 1, 7, 3]), 0, 0) == "k16"
		and ItemCooldowns.key_of(9, PackedInt32Array([3, 1, 7, 5]), 0, 0) == "r9", "all job suits show one time, a cape its own")
	_check(ItemCooldowns.key_of(7, PackedInt32Array([3, 3, 1, 3]), 9, 2000) == "g9", "a COOLTIME vigor potion shows its group")
	# Round 1150: the special items.
	var arms := func(t3: int, t4: int, cool: int) -> Array:
		return ItemCooldowns.arms_of(7, PackedInt32Array([3, 3, t3, t4]), 0, cool, 0, 0, false, 0)
	var key := func(t3: int, t4: int, cool: int) -> String:
		return ItemCooldowns.key_of(7, PackedInt32Array([3, 3, t3, t4]), 0, cool)
	var kinds := {1: 19, 2: 20, 3: 21, 6: 22, 7: 23, 8: 24, 9: 25, 10: 26, 11: 27}
	var right := true
	for t4 in range(1, 17):
		var want: Array = [["k%d" % kinds[t4], 1000]] if kinds.has(t4) else []
		var shown: String = "k%d" % kinds[t4] if kinds.has(t4) else ("" if t4 <= 11 else "r7")
		right = right and arms.call(13, t4, 0) == want and key.call(13, t4, 0) == shown
	_check(right, "3/3/13 with no COOLTIME: kinds 0x13..0x1b, one second")
	_check(arms.call(13, 1, 600000) == [["r7", 600000]] and key.call(13, 1, 600000) == "r7", "3/3/13 with a COOLTIME: its own time alone")
	_check(arms.call(6, 1, 0) == [["k31", 1000]] and key.call(6, 1, 0) == "k31", "a firework: one second")
	_check(arms.call(6, 2, 5000) == [["r7", 5000], ["k31", 1000]] and key.call(6, 2, 5000) == "r7", "the shock bomb shows its own COOLTIME")
	_check(arms.call(12, 3, 0) == [["k29", 3600000]] and key.call(12, 3, 0) == "k29", "the guild recall: an hour")
	_check(key.call(12, 1, 0) == "k30" and key.call(12, 2, 0) == "" and key.call(3, 2, 0) == "", "the soldiers' own kind; a crest item and a camel show none")
	_check(ItemCooldowns.key_of(9, PackedInt32Array([3, 3, 12, 7]), 113, 18000000) == "g113", "a Dimension hole shows its group")
	var j := ItemCooldowns.new()
	_check(j.restore_job(3, 1800000) and is_equal_approx(j.ratio("k29"), 0.5) and j.restore_job(4, 600000) \
		and is_equal_approx(j.ratio("k30"), 0.5) and not j.restore_job(5, 1000), "0x320C kind 2: job 3 the recall's, 4 the soldiers', 5 neither")
	# The timer.
	var c := ItemCooldowns.new()
	c.arm("k1", 1000)
	c.tick(250)
	_check(c.left_ms("k1") == 750 and is_equal_approx(c.ratio("k1"), 0.75), "250 ms in: 750 left, ratio 0.75")
	c.tick(800)
	_check(c.left_ms("k1") == 0 and c.count() == 0, "at 0 the entry goes")
	# The reader's COOLTIME pair.
	var cols := PackedStringArray()
	cols.resize(160)
	for i in cols.size():
		cols[i] = "0"
	cols[128] = "20000"
	cols[129] = "COOLTIME:0x00000010"
	_check(ItemTableReader.cooltime_of(cols) == [16, 20000], "COOLTIME:0x10 over Param6 20000 -> group 16, 20000 ms")
	cols[129] = "cooltime:A"
	_check(ItemTableReader.cooltime_of(cols) == [10, 20000], "any case, the group in base 16")
	cols[129] = "xxx"
	_check(ItemTableReader.cooltime_of(cols) == [0, 0], "no descriptor: none")
	print("ALL PASS" if _failures == 0 else "FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)
