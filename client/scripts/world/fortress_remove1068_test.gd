extends SceneTree

## Round 1068: which targets of a fortress's have the remove button, its
## question and its commands.

var _fails := 0
var _done := false

func _check(ok: bool, what: String) -> void:
	if not ok:
		_fails += 1
		print("FAIL ", what)

class Snap extends RefCounted:
	var code_name := ""
	var monster_name := "Thing"

class Rec extends RefCounted:
	var kind := 0
	var siege: Object = null

class Tables extends RefCounted:
	var records := {}

class World extends Node:
	var _talk_node: Node3D
	var _talk_npc_code := ""
	var _zone_region := Vector2i(70, 70)
	var _monster_snapshots := {}
	var war := false
	var log: PackedStringArray = []
	var tables := Tables.new()
	func _structure_world() -> Object:
		return tables
	func _in_fortress_war() -> bool:
		return war
	func _resolve_any_text(_key: String, fallback: String) -> String:
		return fallback
	func _log_system(t: String, _type: int = 0) -> void:
		log.append(t)

func _run() -> void:
	var Ui: GDScript = load("res://scripts/world/fortress_ui.gd")
	var SiegeNet: GDScript = load("res://scripts/net/siege_struct_net.gd")
	var Spawn: GDScript = load("res://scripts/net/structure_spawn.gd")
	var net_client: Node = root.get_node("NetClient")
	var guild = net_client.guild_data
	net_client.current_character_name = "Aria"
	guild.in_guild = true
	guild.guild_id = 5
	var me = guild.Member.new()
	me.member_name = "Aria"
	guild.members.assign([me])
	net_client.fortress.guards = {8: [5, "Holders"], 9: [6, "Others"]}
	var region: int = load("res://scripts/regioninfo/text_zone_name_reader.gd").region_id(70, 70)
	net_client.fortress.grounds = {region: 1}
	net_client.fortress.rows = {1: {"guild_id": 5}}
	var world := World.new()
	root.add_child(world)
	var ui = Ui.new()
	world.add_child(ui)
	ui.setup(world)
	for id in [1, 2]:
		var rec := Rec.new()
		rec.kind = Spawn.KIND_SIEGE + (SiegeNet.BARRICADE if id == 2 else 1)
		rec.siege = RefCounted.new()
		world.tables.records[id] = rec
	var look := func(id: int, code: String = "") -> Dictionary:
		var s := Snap.new()
		s.code_name = code
		return ui.target_look(id, s)
	_check(look.call(50).is_empty() and look.call(50, "MOB_FW_HANGA_001") == {"object": true, "removable": false}, "monsters")
	_check(look.call(1) == {"object": false, "removable": false}, "the heart")
	for row in [[0, false, false], [1, true, true], [2, false, true], [4, true, true], [8, false, false]]:
		me.siege_authority = row[0]
		world.war = false
		_check(look.call(8)["removable"] == row[1] and not look.call(9)["removable"] and not look.call(2)["removable"], "position %d in peace" % row[0])
		world.war = true
		_check(look.call(2)["removable"] == row[2] and not look.call(8)["removable"], "position %d in the war" % row[0])
		_check(look.call(8, "MOB_FW_HANGA_001")["removable"] == (row[0] == 1) and not look.call(9, "MOB_FW_HANGA_001")["removable"],
			"position %d and a summoned monster in the war" % row[0])
		world.war = false
		_check(not look.call(8, "MOB_FW_HANGA_001")["removable"], "position %d and a summoned monster in peace" % row[0])
	net_client.fortress.rows = {1: {"guild_id": 6}}
	_check(not look.call(2)["removable"], "another guild's fortress")
	me.siege_authority = 1
	var sent := []
	ui.send = func(data: PackedByteArray) -> void: sent.append(data)
	ui.ask_remove(8)
	_check(sent.is_empty(), "nothing goes unasked")
	net_client.fortress.handle_reply(PackedByteArray([0x16, 1]))
	_check(world.log == PackedStringArray(["Guard/monster are exterminated."]), "dismissed: %s" % str(world.log))
	_check(net_client.fortress.handle_reply(PackedByteArray([0x17, 1, 3, 0, 0, 0])), "taken down reads")
	world.free()
	_done = true

func _initialize() -> void:
	await process_frame
	_run()
	_check(_done, "the test ran to its end")
	print("ALL PASS" if _fails == 0 else "%d FAILURES" % _fails)
	quit(1 if _fails else 0)
