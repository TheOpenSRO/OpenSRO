extends SceneTree

## Round 1071: a fortress war's icons at the player's block and the heart's
## countdown.
##   godot4 --headless --path client --script res://scripts/world/fortress_record1071_test.gd

class Info extends Node:
	var art := "?"
	var tip := "?"
	var fort := "?"
	func set_battle_rank(a: String, t: String) -> void:
		art = a
		tip = t
	func set_fortress(t: String) -> void:
		fort = t

class World extends Node:
	var _hud_player_info := Info.new()
	var _zone_region := Vector2i(1, 0)
	var war := true
	var log: PackedStringArray = []
	func _in_fortress_war() -> bool:
		return war
	func _structure_world() -> Object:
		return self
	func battle_ranks() -> Array:
		return [{"kills": 2, "icon": "icon\\a.ddj"}, {"kills": 3, "icon": "icon\\b.ddj"}]
	func _resolve_any_text(_key: String, fallback: String) -> String:
		return fallback
	func _log_system(t: String, _type: int = 0) -> void:
		log.append(t)
	func _show_banner(_k: String, _t: String) -> void:
		pass

var _failed := 0

func _check(ok: bool, what: String) -> void:
	if not ok:
		_failed += 1
		print("FAIL ", what)

func _record(kills: int, deaths: int) -> PackedByteArray:
	var b := PackedByteArray([0x11])
	for v in [1, kills, deaths]:
		b.resize(b.size() + 4)
		b.encode_u32(b.size() - 4, v)
	return b

func _initialize() -> void:
	await process_frame
	var client: Object = root.get_node("NetClient")
	var net: Object = client.get("fortress")
	var ui: Node = load("res://scripts/world/fortress_ui.gd").new()
	var w := World.new()
	root.add_child(w)
	root.add_child(ui)
	ui.call("setup", w)
	ui.set_process(false)
	var region: int = load("res://scripts/regioninfo/text_zone_name_reader.gd").region_id(1, 0)
	net.set("grounds", {region: 1})
	net.set("rows", {1: {"guild": "Holders", "guild_id": 9}})
	var info := w._hud_player_info
	_check(net.call("handle_info", _record(1, 4)), "a record is read")
	_check(info.art == "" and info.fort.contains("Holders"), "one kill is no rank: %s, %s" % [info.art, info.fort])
	net.call("handle_info", _record(2, 4))
	_check(info.art == "icon\\a.ddj" and info.tip.ends_with("Current PK number: 2\nCurrent number subject to PK: 4"), "the first rank: %s %s" % [info.art, info.tip])
	net.call("handle_info", _record(9, 4))
	_check(info.art == "icon\\b.ddj", "the highest rank: %s" % info.art)
	_check(not net.call("handle_info", _record(1, 1).slice(0, 9)) and net.get("kills") == 9, "a short record changes nothing")
	ui.call("on_unsealed", 1)
	w.log.clear()
	for i in 180:
		ui.call("tick_war")
		if i == 0:
			_check(info.fort.contains("2Minute(s) 59Second(s)"), "the wait in the tip: %s" % info.fort)
	_check(w.log.size() == 33 and w.log[0].contains("120 ") and w.log[-1].contains(" 1 "), "the wait is told at 120, 90, 60 and from 30 on: %d" % w.log.size())
	_check(not info.fort.contains("heart"), "and is over: %s" % info.fort)
	w.war = false
	ui.call("show_war")
	_check(info.art == "" and info.fort == "", "no icon off the ground")
	net.set("periods", 1)
	net.set("part", 1)
	net.set("waits", {1: [62, 0]})
	ui.call("on_listed")
	_check(info.fort.contains("Holders") and info.fort.ends_with("entering the fortress : 1Minute(s) 2Second(s)"), "outside with a part in it: %s" % info.fort)
	w.log.clear()
	ui.call("tick_war")
	_check(w.log.is_empty(), "61 is not told")
	ui.call("tick_war")
	_check(w.log.size() == 1 and w.log[0].contains("60 "), "60 is: %s" % [w.log])
	print("FAILURES: %d" % _failed if _failed > 0 else "ALL PASS")
	quit(1 if _failed > 0 else 0)
