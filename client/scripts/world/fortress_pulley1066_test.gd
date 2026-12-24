extends SceneTree

## Round 1066: a fortress gate's pulley: its line, its command and answer.

var _fails := 0
var _done := false

func _check(ok: bool, what: String) -> void:
	if not ok:
		_fails += 1
		print("FAIL ", what)

class World extends Node:
	var _talk_node: Node3D
	var _talk_npc_code := "STRUCTURE_GATE_PULLEY_HT_02"
	var log: PackedStringArray = []
	func _talk_npc_uid() -> int:
		return 7
	func _resolve_any_text(_key: String, fallback: String) -> String:
		return fallback
	func _log_system(t: String, _type: int = 0) -> void:
		log.append(t)

func _run() -> void:
	var Ui: GDScript = load("res://scripts/world/fortress_ui.gd")
	var Talk: GDScript = load("res://scripts/ui/hud/npc_talk_view.gd")
	var net_client: Node = root.get_node("NetClient")
	var guild = net_client.guild_data
	var code := "STRUCTURE_GATE_PULLEY_HT_02"
	var pulley := PackedByteArray([0x1f])
	net_client.current_character_name = "Aria"
	net_client.fortress.rows = {3: {"guild_id": 5, "guild": "Holders"}}
	_check(Ui.pulley_services(pulley, code).is_empty(), "no line without a guild")
	guild.in_guild = true
	guild.guild_id = 5
	var me = guild.Member.new()
	me.member_name = "Aria"
	guild.members.assign([me])
	_check(Ui.pulley_services(PackedByteArray([1]), code).is_empty(), "no line at another NPC")
	Ui.gate_state = 0
	var line: Array = Ui.pulley_services(pulley, code)
	_check(line.size() == 1 and line[0].strid == "SN_FORTRESS_STRUCTURE_OPERATE_OPEN" and Talk.line_colours.has(Ui.KEY_GATE), "a member's line, red")

	var world := World.new()
	root.add_child(world)
	var ui = Ui.new()
	world.add_child(ui)
	ui.setup(world)
	var sent := []
	ui.send = func(data: PackedByteArray) -> void: sent.append(data)
	_check(ui.handle_service(Ui.KEY_GATE) and sent.is_empty(), "a member sends nothing")
	for position in [1, 2, 4]:
		me.siege_authority = position
		Ui.pulley_services(pulley, code)
		_check(Ui.may_operate() and not Talk.line_colours.has(Ui.KEY_GATE), "position %d works it" % position)
	me.siege_authority = 8
	_check(not Ui.may_operate(), "position 8 does not")
	me.siege_authority = 2
	ui.handle_service(Ui.KEY_GATE)
	Ui.gate_state = 2
	line = Ui.pulley_services(pulley, code)
	_check(line.size() == 1 and line[0].strid == "SN_FORTRESS_STRUCTURE_OPERATE_CLOSE", "an open gate's line")
	ui.handle_service(Ui.KEY_GATE)
	_check(sent == [PackedByteArray([7, 0, 0, 0, 0x15, 3, 0, 0, 0, 2, 0]), PackedByteArray([7, 0, 0, 0, 0x15, 3, 0, 0, 0, 0, 0])], "the commands: %s" % str(sent))
	Ui.gate_state = 1
	_check(Ui.pulley_services(pulley, code).is_empty(), "a broken gate's pulley has no line")
	Ui.gate_state = 0
	guild.guild_id = 6
	_check(Ui.pulley_services(pulley, code).is_empty(), "nor another guild's")

	var got := []
	net_client.fortress.answered.connect(func(cmd: int, refusal: int, v: Dictionary) -> void: got.append([cmd, refusal, v]))
	_check(net_client.fortress.handle_reply(PackedByteArray([0x15, 1, 3, 0, 0, 0, 185, 0, 0, 0, 2, 0])), "the answer reads")
	_check(got == [[0x15, 0, {"fortress": 3, "id": 185, "state": 2}]], "as sent: %s" % str(got))
	_check(world.log.is_empty(), "and says nothing: %s" % str(world.log))
	net_client.fortress.handle_reply(PackedByteArray([0x15, 2, 0x3c, 0x28]))
	_check(world.log.size() == 1 and world.log[0].begins_with("It is not allowed to operate ["), "a refusal's text: %s" % str(world.log))
	world.free()
	_done = true

func _initialize() -> void:
	await process_frame
	_run()
	_check(_done, "the test ran to its end")
	print("ALL PASS" if _fails == 0 else "%d FAILURES" % _fails)
	quit(1 if _fails else 0)
