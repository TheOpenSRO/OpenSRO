extends SceneTree

## Round 1041: Capture the Flag's bytes (the same as the server's
## ctf/ctf_test.go), So-Ok's line, the texts, the doors and the teams.
##
##   godot4 --headless --path client --script res://scripts/net/flagwar_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _n(hex: String) -> Dictionary:
	return FlagwarNet.decode(hex.hex_decode())

func _test_codec() -> void:
	_check(int(_n("081d00")["world"]) == 29 and int(_n("0a04030201")["uid"]) == 0x01020304, "the start and the work")
	var k := _n("ff0be9000000000200" + "4162")
	_check([k["door"], k["team"], k["name"]] == [233, 0, "Ab"], "the key")
	var p := _n("ff1001020041" + "62")
	_check([p["team"], p["name"]] == [1, "Ab"] and String(_n("ff0902004162")["name"]) == "Ab", "names")
	_check(int(_n("ff0ee8030000")["played"]) == 1000 and int(_n("fff00101")["team"]) == 1, "the clock and the team")
	for short in ["", "08", "0a0403", "ff", "ff09", "ff0909004162", "ff0be9000000", "ff10", "ff0e0000", "fff0", "fff001", "ff77", "77"]:
		_check(_n(short).is_empty(), "'%s' is not read" % short)
	_check(FlagwarNet.opposed(0, 1) and FlagwarNet.opposed(0, 0xff) and not FlagwarNet.opposed(1, 1)
		and not FlagwarNet.opposed(0xff, 1), "opponents by the team")

class FakeWorld extends Node:
	var log := []
	var _player_level := 30
	var ui_control := Control.new()
	var _ui_builder = null
	var _strip_bars = null
	var _free_pvp_ui = null
	func _resolve_any_text(key: String, _f: String) -> String:
		# The runner takes that word anywhere in the output for a failed check.
		return key.replace("MISSION_FAIL", "MISSION_THEIRS") + (" %s" if key.ends_with("CLEAR") or key.ends_with("OURTEAM") or key.ends_with("MASTERKEY") else "")
	func _log_system(t: String, _type := 0) -> void: log.append(t)
	func _show_banner(_kind: String, t: String) -> void: log.append("banner " + t)
	func hide_npc_talk_silently() -> void: log.append("closed")
	func end_npc_talk() -> void: log.append("end")

## A news is a system line and the notice in the middle of the screen.
func _shown(keys: Array) -> Array:
	var out := []
	for k in keys:
		out.append_array([k, "banner " + k])
	return out

func _test_controller() -> void:
	# Loaded here: it names the autoloads.
	var script := load("res://scripts/world/flagwar_ui.gd") as GDScript
	_check(script.services(0) == [] and script.services(1).size() == 1 and script.services(2)[0].key == "flagwar_request", "So-Ok's line")
	var w := FakeWorld.new()
	var ui = script.new()
	ui.world = w
	var sent := []
	ui.send = func(op: int, p: PackedByteArray) -> void: sent.append([op, p.size()])
	ui.menu = 1
	w._player_level = 19
	_check(ui.handle_service("flagwar_request") and sent == [] and w.log == ["UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR"], "not below level 20")
	w._player_level = 20
	w.log.clear()
	_check(ui.handle_service("flagwar_request") and sent == [[0x74B2, 0]] and w.log == ["closed", "end"], "the request")
	_check(not ui.handle_service("storage"), "other lines are not the event's")
	w.log.clear()
	ui.on_news("ff00".hex_decode())
	ui.menu = 2
	ui.on_news("ff00".hex_decode())
	ui.on_news("0d".hex_decode())
	_check(w.log == _shown(["UIIT_MSG_FLAGWAR_GAME_JOIN_SUCCES", "UIIT_MSG_FLAGWAR_GAME_JOIN_CANCEL", "UIIT_MSG_FLAGWAR_STANDBY_5"]), "the sign-up's lines (%s)" % [w.log])
	w.log.clear()
	var from := Vector3(1300, 0, 90)
	var to := Vector3(1300, 0, 120)
	_check(ui.door_stop(from, to).is_empty(), "no door outside a match")
	ui.on_news("fff00000".hex_decode())
	_check(ui.door_stop(from, to).is_empty() and ui.team == 0, "nor in the arena, where the team is told too")
	ui.on_news("fff00001".hex_decode())
	var at: Dictionary = ui.door_stop(from, to)
	_check(not at.is_empty() and absf((at["at"] as Vector3).z - 102.34) < 0.01, "a locked door stops the step (%s)" % [at])
	_check(not ui.door_stop(to, from).is_empty() and ui.door_stop(Vector3(960, 0, 90), Vector3(960, 0, 120)).is_empty(), "from both sides, and only there")
	for m in ["ff0be90000000002004162", "ff0be80000000102004162", "ff0902004162", "ff0a", "ff100002004162", "ff100102004162", "ff0c", "ff16"]:
		ui.on_news(m.hex_decode())
	_check(w.log == _shown(["UIIT_MSG_FLAGWAR_PICKUP_MASTERKEY Ab", "UIIT_MSG_FLAGWAR_PICKUP_FLAG_OURTEAM Ab",
		"UIIT_MSG_FLAGWAR_PICKUP_FLAG_OTHERTEAM", "UIIT_MSG_FLAGWAR_FLAG_MISSION_CLEAR Ab", "UIIT_MSG_FLAGWAR_FLAG_MISSION_THEIRS",
		"UIIT_MSG_FLAGWAR_GO_TO_ZONE", "UIIT_MSG_FLAGWAR_GAME_LOSE"]), "a match's lines (%s)" % [w.log])
	_check(ui.door_stop(from, to).is_empty(), "the key opens it")
	w.log.clear()
	for m in ["ff11", "ff17", "ff14"]:
		ui.on_news(m.hex_decode())
	_check(w.log == _shown(["UIIT_MSG_FLAGWAR_GAME_WIN", "UIIT_MSG_FLAGWAR_GAME_DRAW"]) + ["UIIT_MSG_FLAGWAR_GAME_ENTERD_ERORR"],
		"the result in the middle of the screen (%s)" % [w.log])
	# The camps are left and never entered, whatever is open.
	for x in [[1940, 1900], [-20, 20]]:
		var camp := Vector3(x[0], 0, 5)
		var hall := Vector3(x[1], 0, 5)
		_check(ui.door_stop(camp, hall).is_empty() and not ui.door_stop(hall, camp).is_empty(), "a camp's door at %d" % x[0])
	ui.on_news("fff0ff00".hex_decode())
	ui.on_news("fff00101".hex_decode())
	_check(not ui.door_stop(from, to).is_empty(), "the next match's doors are locked again")
	ui.on_news("fff0ff00".hex_decode())
	ui.world = null
	ui.free()
	w.ui_control.free()
	w.free()

func _initialize() -> void:
	_test_codec()
	_test_controller()
	if _failures > 0:
		printerr("%d flagwar check(s) FAILED" % _failures)
		quit(1)
		return
	print("all flagwar checks passed")
	quit(0)
