extends SceneTree

## Round 1159: the trade calculator's rules and window (SpecialtyDealBox) on
## synthetic tables.
## `godot4 --headless --path client --script res://scripts/ui/hud/specialty_deal_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _box(d: Dictionary) -> SpecialtyDealBox:
	var b := SpecialtyDealBox.new()
	b.deal = d
	b.count = int(d.get("start", 1))
	b._timer = Timer.new()
	b.add_child(b._timer)
	root.add_child(b)
	return b

func _initialize() -> void:
	await process_frame
	var limits := SpecialtyDealBox.parse_limits("0\r\n100\r\n200\r\n300\r\n400\r\n500\r\n".to_utf16_buffer())
	_check(limits == PackedInt64Array([0, 100, 200, 300, 400, 500]), "the limits, one a line: %s" % [limits])
	# gold_min 800: a unit of 1000 (800 x 10 >> 3).
	var d := {"buying": true, "unit": 50, "stack": 100, "start": 100, "most": 100000, "limits": limits,
		"gold_min": 800, "rarity": 1, "capacity": 20}
	_check(SpecialtyDealBox.scale_of(0, d) == 0, "no goods, no stars")
	_check(SpecialtyDealBox.scale_of(2, d) == 0, "under one, no stars")
	_check(SpecialtyDealBox.scale_of(290, d) == 1, "290 x 348 / 1000 = 100: one star")
	_check(SpecialtyDealBox.scale_of(291, d) == 2, "101: two stars")
	_check(SpecialtyDealBox.scale_of(100000, d) == 5, "five is the most")
	_check(SpecialtyDealBox.goods_for(5, d) == 2000, "five stars fill the transport")
	for star in [1, 2, 3, 4]:
		var n := SpecialtyDealBox.goods_for(star, d)
		_check(SpecialtyDealBox.scale_of(n, d) == star and SpecialtyDealBox.scale_of(n + 2, d) == star + 1,
			"%d star(s): %d goods are the most" % [star, n])
	d["rarity"] = 2
	_check(SpecialtyDealBox.scale_of(291, d) == 1 and SpecialtyDealBox.goods_for(1, d) > 291, "a class 2 transport holds more a star")
	d["rarity"] = 1

	var sent: Array = []
	var seen := {"progress": 0, "ended": 0}
	var hook := func(b: SpecialtyDealBox) -> void:
		b.deal_requested.connect(func(n: int) -> void: sent.append(n))
		b.progress_due.connect(func() -> void: seen["progress"] += 1)
		b.ended.connect(func() -> void: seen["ended"] += 1)
	var b := _box(d)
	hook.call(b)
	b._on_typed("250")
	_check(b.count == 250, "a quantity typed")
	b._on_typed("999999999")
	_check(b.count == 100000, "no more than the gold pays")
	b._on_typed("250")
	b.press_ok()
	b.press_ok()
	b.press_close()
	_check(b.dealing and seen["ended"] == 0, "the close button does nothing while a deal runs")
	_check(sent == [100] and seen["progress"] == 1, "one stack goes out, and the progress box: %s" % [sent])
	b.answered(100)
	b.answered(100)
	_check(sent == [100, 100, 50] and seen["ended"] == 0, "each after the last one's answer: %s" % [sent])
	b.answered(50)
	_check(seen["ended"] == 1 and b.is_queued_for_deletion(), "all bought: the window closes")
	sent.clear()
	b = _box({"buying": false, "unit": 50, "sell_unit": 60, "stack": 100, "start": 100, "most": 100})
	hook.call(b)
	b._on_typed("")
	_check(b.count == 100, "an empty field keeps the quantity")
	b.press_ok()
	_check(sent == [100] and seen["progress"] == 1, "one stack sold, no progress box")
	b._timer.timeout.connect(b.finish)
	b._timer.timeout.emit()
	_check(seen["ended"] == 2, "no answer: it ends")
	b = _box(d)
	hook.call(b)
	b.count = 0
	b.press_ok()
	_check(sent == [100] and seen["ended"] == 2, "nothing to buy: the window stays")
	b.free()
	# The pet bag's "Move all to inventory" (PetBagFlow).
	var pet := {2: null, 5: null}
	var moves: Array = []
	var f := PetBagFlow.new()
	f.items = func(_uid: int) -> Dictionary: return pet
	f.used = func() -> Dictionary: return {0: true}
	f.send = func(uid: int, src: int, dst: int) -> void: moves.append([uid, src, dst])
	f.start(7)
	f.start(7)
	_check(moves == [[7, 2, 1]], "the first item to the first free slot, once: %s" % [moves])
	pet.erase(2)
	f.answered({"ok": true, "type": CosNet.BAG_COS_TO_BAG, "cos": 7, "src": 2})
	_check(moves.size() == 2 and moves[1] == [7, 5, 2], "the next after the answer, past the slot just filled: %s" % [moves])
	f.answered({"ok": false, "code": 1})
	_check(f.uid == 0 and moves.size() == 2, "a refusal ends it")
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)
