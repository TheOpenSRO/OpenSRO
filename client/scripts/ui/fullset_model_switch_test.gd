extends SceneTree

## Round 1050 follow-up: an armour slot of a complete set that lists two
## models wears model [1] (the `_fullset.bsr`), as the original's
## FUN_00a60c60 does (READ); taking any piece off brings model [0] back.
##
## Run headless: godot --headless --path client --script res://scripts/ui/fullset_model_switch_test.gd

var _failures := 0

const TYPES := [[3, 1, 1, 1], [3, 1, 1, 2], [3, 1, 1, 3], [3, 1, 1, 4], [3, 1, 1, 5], [3, 1, 1, 6]]

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _appearance() -> CharacterAppearance:
	var a := CharacterAppearance.new()
	a._items[100] = {"models": PackedStringArray(["hat.bsr", "hat_fullset.bsr"]), "type_ids": PackedInt32Array([3, 1, 1, 1]),
		"code": "HAT", "word": 0, "param7": 0, "set_id": 11}
	a._items[101] = {"models": PackedStringArray(["shoulder.bsr", "shoulder_fullset.bsr"]), "type_ids": PackedInt32Array([3, 1, 1, 2]),
		"code": "SHOULDER", "word": 0, "param7": 0, "set_id": 11}
	a._items[102] = {"models": PackedStringArray(["chest.bsr", "chest_fullset.bsr"]), "type_ids": PackedInt32Array([3, 1, 1, 3]),
		"code": "CHEST", "word": 0, "param7": 0, "set_id": 11}
	a._items[103] = {"models": PackedStringArray(["legs.bsr", "legs_fullset.bsr"]), "type_ids": PackedInt32Array([3, 1, 1, 4]),
		"code": "LEGS", "word": 0, "param7": 0, "set_id": 11}
	a._items[104] = {"models": PackedStringArray(["hands.bsr"]), "type_ids": PackedInt32Array([3, 1, 1, 5]),
		"code": "HANDS", "word": 0, "param7": 0, "set_id": 11}
	a._items[105] = {"models": PackedStringArray(["feet_fullset.bsr"]), "type_ids": PackedInt32Array([3, 1, 1, 6]),
		"code": "FEET", "word": 0, "param7": 0, "set_id": 11}
	a._items[106] = {"models": PackedStringArray(["other.bsr", "other_fullset.bsr"]), "type_ids": PackedInt32Array([3, 1, 6, 2]),
		"code": "OTHER", "word": 0, "param7": 0, "set_id": 12}
	return a

func _models(resolved: Array) -> Dictionary:
	var out := {}
	for w in resolved:
		out[int(w["id"])] = (w["models"] as PackedStringArray)[0]
	return out

func _initialize() -> void:
	var old_sizes := SetItemFx._sizes
	var old_loaded := SetItemFx._sizes_loaded
	SetItemFx._sizes = {11: 6, 12: 6}
	SetItemFx._sizes_loaded = true

	var a := _appearance()
	var whole := [{"id": 100}, {"id": 101}, {"id": 102}, {"id": 103}, {"id": 104}, {"id": 105}]
	var m := _models(a._resolve_wears(whole, false, false)[0])
	_check(m.get(100) == "hat_fullset.bsr", "a complete set's two-model slot wears model [1] (got %s)" % m.get(100))
	_check(m.get(101) == "shoulder_fullset.bsr" and m.get(102) == "chest_fullset.bsr"
		and m.get(103) == "legs_fullset.bsr", "every two-model armour slot switches")
	_check(m.get(104) == "hands.bsr", "a one-model slot stays its model")

	var missing_one := [{"id": 100}, {"id": 101}, {"id": 102}, {"id": 103}, {"id": 104}]
	var broken := _models(a._resolve_wears(missing_one, false, false)[0])
	_check(broken.get(100) == "hat.bsr", "one piece short: model [0] is back (got %s)" % broken.get(100))

	var mixed := [{"id": 100}, {"id": 101}, {"id": 102}, {"id": 103}, {"id": 104}, {"id": 105}, {"id": 106}]
	var both := _models(a._resolve_wears(mixed, false, false)[0])
	_check(both.get(100) == "hat_fullset.bsr" and both.get(106) == "other.bsr",
		"a complete armour set switches while a weapon row keeps model [0]")

	_check(CharacterAppearance.fullset_model(PackedStringArray(["a.bsr", "a_fullset.bsr"]), 6, 11, {11: true}) == "a.bsr",
		"a weapon slot is not an armour slot")
	_check(CharacterAppearance.fullset_model(PackedStringArray(["a.bsr", "a_fullset.bsr"]), 0, 0, {11: true}) == "a.bsr",
		"no set, no switch")
	_check(CharacterAppearance.fullset_model(PackedStringArray(["a.bsr", "a_fullset.bsr"]), 0, 11, {11: true}) == "a_fullset.bsr",
		"armour slot, complete set: model [1]")
	_check(CharacterAppearance.fullset_model(PackedStringArray(["a.bsr"]), 0, 11, {11: true}) == "a.bsr",
		"one model: itself")

	SetItemFx._sizes = old_sizes
	SetItemFx._sizes_loaded = old_loaded
	if _failures == 0:
		print("ALL PASS")
	quit(1 if _failures > 0 else 0)
