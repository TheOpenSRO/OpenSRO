extends SceneTree

## Round 1067: the fortress manager's blessings and the Cave of Discipline.

var _fails := 0
var _done := false

func _check(ok: bool, what: String) -> void:
	if not ok:
		_fails += 1
		print("FAIL ", what)

class Tables extends RefCounted:
	func fortress_blessings(fortress: int) -> Array:
		return [{"id": 4, "skill": 900, "gold": 700, "gp": 18}] if fortress == 6 else []
	func fortress_cave(_fortress: int) -> Dictionary:
		return {"per_day": 2, "most": 30, "gold": 600, "gp": 30}

class World extends Node:
	var _talk_node: Node3D
	var _talk_npc_code := "NPC_CH_FORTRESS_MANAGER2"
	var log: PackedStringArray = []
	var page := []
	var tables := Tables.new()
	func _talk_npc_uid() -> int:
		return 7
	func _structure_world() -> Object:
		return tables
	func _resolve_any_text(_key: String, fallback: String) -> String:
		return fallback
	func _log_system(t: String, _type: int = 0) -> void:
		log.append(t)
	func _show_banner(_kind: String, _t: String) -> void:
		pass
	func _replace_talk(body: String, lines: Array) -> void:
		page = [body, lines]

func _run() -> void:
	var Ui: GDScript = load("res://scripts/world/fortress_ui.gd")
	var Talk: GDScript = load("res://scripts/ui/hud/npc_talk_view.gd")
	var net = root.get_node("NetClient").fortress
	var keys: Array = Ui.services(PackedByteArray([0x17]), 6, 6).map(func(s: Object) -> String: return s.key)
	_check(keys == [Ui.KEY_TAX, Ui.KEY_HIRE, Ui.KEY_WAR, Ui.KEY_BLESS, Ui.KEY_NOTICE, Ui.KEY_GP, Ui.KEY_CAVE], "the manager's lines: %s" % str(keys))
	_check(Ui.services(PackedByteArray([0x28]), 0, 0)[0].key == Ui.KEY_CAVE_LEAVE, "the cave's exit")
	var world := World.new()
	root.add_child(world)
	var ui = Ui.new()
	world.add_child(ui)
	ui.setup(world)
	var sent := []
	ui.send = func(data: PackedByteArray) -> void: sent.append(data.slice(4))

	ui.handle_service(Ui.KEY_BLESS)
	_check(world.page[1].size() == 1 and world.page[1][0].key == "fortress_bless:4" and world.page[1][0].label == "900 Buff (700 Gold, 18 GP req'd)",
		"the blessings: %s" % str(world.page[1].map(func(s: Object) -> String: return s.label)))
	net.handle_reply(PackedByteArray([0x1c, 1]))
	_check(world.log[-1] == "You have received the Fortress War Blessing Buff.", "blessed")

	ui.handle_service(Ui.KEY_CAVE)
	_check(sent == [PackedByteArray([0x1d, 6, 0, 0, 0])], "asks after the cave: %s" % str(sent))
	_check(net.handle_reply(PackedByteArray([0x1d, 1, 1, 0, 0])), "none open reads")
	_check(String(world.page[0]).begins_with("Caves left today: 1") and Talk.line_colours.has(Ui.KEY_CAVE_ENTER) and not Talk.line_colours.has(Ui.KEY_CAVE_OPEN),
		"none open: %s" % world.page[0])
	ui.handle_service(Ui.KEY_CAVE_ENTER)
	_check(sent.size() == 1, "no way into none")
	ui.handle_service(Ui.KEY_CAVE_OPEN)
	_check(sent[-1] == PackedByteArray([0x1e, 6, 0, 0, 0]), "opens one")
	_check(net.handle_reply(PackedByteArray([0x1d, 1, 2, 1, 5, 1])), "an open one reads")
	_check(world.page[1][1].label.ends_with("(5/30)") and Talk.line_colours.has(Ui.KEY_CAVE_OPEN) and not Talk.line_colours.has(Ui.KEY_CAVE_ENTER), "an open one")
	ui.handle_service(Ui.KEY_CAVE_ENTER)
	_check(sent[-1] == PackedByteArray([0x1f, 6, 0, 0, 0]), "back in without a question")
	var before := sent.size()
	ui.handle_service(Ui.KEY_CAVE_OPEN)
	_check(sent.size() == before, "one at a time")
	net.handle_reply(PackedByteArray([0x1f, 2, 0x49, 0x28]))
	net.handle_info(PackedByteArray([0x15, 6, 0, 0, 0]))
	net.handle_info(PackedByteArray([0x16, 6, 0, 0, 0]))
	_check(world.log[-1].ends_with("has been removed.") and world.log[-2].ends_with("has been generated."), "the news: %s" % str(world.log))
	world._talk_npc_code = "NPC_SIEGE_DUNGEON_TELEPORT"
	ui.handle_service(Ui.KEY_CAVE_LEAVE)
	_check(sent[-1][0] == 0x20, "leaves")
	world.free()
	_done = true

func _initialize() -> void:
	await process_frame
	_run()
	_check(_done, "the test ran to its end")
	print("ALL PASS" if _fails == 0 else "%d FAILURES" % _fails)
	quit(1 if _fails else 0)
