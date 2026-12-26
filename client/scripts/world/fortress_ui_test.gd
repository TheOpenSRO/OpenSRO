extends SceneTree

## Round 1055: the fortress manager's windows and flow against the real
## Media.pk2 layouts.
##   godot4 --headless --path client --script res://scripts/world/fortress_ui_test.gd

const MEDIA := "/opt/sro-files/client/Media.pk2"

class Hud extends Control:
	var _builder
	class Row:
		var type_ids := PackedInt32Array()
		var max_stack := 5
	func item_row(id: int) -> Object:
		var r := Row.new()
		r.type_ids = PackedInt32Array([3, 3, 1, 10] if id == 70 else [3, 3, 3, 2])
		return r
	func item_name(id: int) -> String:
		return "item %d" % id
	func item_icon_path(_id: int) -> String:
		return "icon\\item\\fort\\repair_kit_01.ddj"
	func _set_item_tip(_icon: Control, _id: int) -> void:
		pass

class World extends Node:
	var player: Node3D
	var _talk_node: Node3D
	var _hud_panels
	var _guild_master := true
	var _talk_npc_code := "NPC_KT_FORTRESS_MANAGER"
	var talk := []
	var log: PackedStringArray = []
	func _talk_npc_uid() -> int:
		return 7
	func _resolve_any_text(_key: String, fallback: String) -> String:
		return fallback
	func _chat_words_ok(t: String) -> bool:
		return not t.contains("badword")
	func _log_system(t: String, _type: int = 0) -> void:
		log.append(t)
	func _show_banner(_k: String, _t: String) -> void:
		pass
	func _structure_world() -> Object:
		return self
	func forge_items(_fortress: int) -> Array:
		return [{"id": 70, "gold": 1500000, "gp": 6819, "minutes": 450}, {"id": 71, "gold": 1, "gp": 1, "minutes": 1}]
	func siege_places() -> Dictionary:
		return {85: Vector2(-12600, -4700), 88: Vector2(-12500, -4650), 90: Vector2(-12550, -4600), 91: Vector2(0, 0)}
	func siege_zones() -> Dictionary:
		return {85: ["GUARD_TOWER", "INS_FORT_JA"], 88: ["GATE", "INS_FORT_JA"], 90: ["BARRICADE", "INS_FORT_JA"], 91: ["BARRICADE", "INS_FORT_HT"]}
	func siege_level(_code: String) -> int:
		return 40
	func siege_upgrades() -> Dictionary:
		return {"STRUCTURE_GUARD_TOWER_01": ["STRUCTURE_LIGHTNING_TOWER_02", "STRUCTURE_BLAZE_TOWER_02", "STRUCTURE_FREEZING_TOWER_02",
			"STRUCTURE_DARK_TOWER_02"], "STRUCTURE_BIG_GATE_JA_01": ["STRUCTURE_BIG_GATE_JA_02"]}
	func siege_details(ref: int) -> Dictionary:
		if ref > 2:
			return {}
		return {"code": ["", "STRUCTURE_GUARD_TOWER_01", "STRUCTURE_BIG_GATE_JA_01"][ref], "name": "N%d" % ref, "level": 1, "max_hp": 1000,
			"repair": 5000, "icon": "etc\\strut_gate.ddj", "defence": 220, "gold": 10000, "gp": 1000}
	func _in_fortress_war() -> bool:
		return true
	func _structure_title(uid: int) -> String:
		return "Gate" if uid == 5 else ""
	func _replace_talk(body: String, services: Array) -> void:
		talk = [body, services]

var _bad := 0
var _done := false
var sent: Array[String] = []

func _check(ok: bool, what: String) -> void:
	if ok:
		print("ok: " + what)
	else:
		_bad += 1
		printerr("FAIL: " + what)

func _initialize() -> void:
	await process_frame
	var Ui = load("res://scripts/world/fortress_ui.gd")
	var Net = load("res://scripts/net/fortress_net.gd")
	var media = load("res://scripts/pk2/pk2_reader.gd").open(MEDIA)
	if media == null:
		print("fortress_ui_test: no archive, PASS")
		quit(0)
		return
	var hud := Hud.new()
	hud._builder = load("res://scripts/ui/ui_builder.gd").new(media)
	var world := World.new()
	world._hud_panels = hud
	root.add_child(hud)
	root.add_child(world)
	var ui = Ui.new()
	world.add_child(ui)
	ui.world = world
	ui.net = Net.new()
	ui.net.answered.connect(ui.on_answer)
	ui.net.period_changed.connect(ui.on_period)
	ui.net.ranked.connect(ui.on_ranked)
	ui.net.notice.connect(ui.on_notice)
	ui.net.rewarded.connect(ui.on_rewarded)
	ui.net.struct_state.connect(ui.on_struct_state)
	ui.net.structs_listed.connect(ui.on_structs)
	ui.net.own = 3
	ui.send = func(d: PackedByteArray) -> void: sent.append(d.hex_encode())

	_check((Ui.services(PackedByteArray([0x17]), 3, 3) as Array).size() == 7 and (Ui.services(PackedByteArray([1]), 3, 3) as Array).is_empty(), "the manager's seven lines")
	_check(not ui.handle_service("storage"), "another NPC's line is left alone")
	ui.handle_service("fortress_tax")
	_check(sent == ["070000000003000000"], "tax asks (got %s)" % [sent])
	ui.net.handle_reply("000103000000050039300000000000 00".replace(" ", "").hex_decode())
	var w = ui.tax_window
	_check(w != null and w.shown("TAXCHANGE_SLOT_REGION_DATA_STA") == "5" and w.shown("TAXLEVY_SLOT_TEX_DATA_STA") == "12345", "the window shows the rate and the gold")
	var bar: Control = w.part("TAXCHANGE_SLOT_SLIDERCTRL")
	_check(bar != null and w.get("_thumb") != null and (bar.get_node("Track") as TextureRect).texture != null, "the slider on its track")
	var marks := ""
	for t in w.TARGETS:
		var cb: Control = w.part("TAXLIST_SLOT_%s_CHECKBOX" % t)
		marks += "1" if (cb.get_node("Mark") as Control).visible and (cb.get_node("Box") as Control).size.x > 8 else "0"
	_check(marks == "1111110", "Hotan's fortress taxes six of the seven (got %s)" % marks)
	sent.clear()
	(w.part("TAXCHANGE_SLOT_MODIFY_BTN") as BaseButton).pressed.emit()
	_check(sent.is_empty() and world.log.size() == 1, "an unchanged rate sends nothing and says so")
	w.set_chosen(-99)
	_check(w.chosen == -20, "the slider stops at -20")
	(w.part("TAXCHANGE_SLOT_MODIFY_BTN") as BaseButton).pressed.emit()
	var box = hud.get_node_or_null("FortressConfirm")
	_check(box != null and sent.is_empty(), "a change asks first")
	_check(box.sml.plain_lines().size() == 3, "three lines")
	_check(box.sml.get_rect().end.y <= box._find_button(true).position.y, "the question ends above its buttons")
	w.close()
	_check(hud.get_node_or_null("FortressConfirm") == null, "the question goes with its window")
	# Asked for again, the window is a new one.
	ui.handle_service("fortress_tax")
	ui.net.handle_reply("00010300000005003930000000000000".hex_decode())
	_check(ui.tax_window != w, "a new window")
	ui._ask("really?", func() -> void: pass)
	_check(ui.escape_close() and ui.tax_window.visible, "Escape takes the question first")
	_check(ui.escape_close() and not ui.tax_window.visible and not ui.escape_close(), "then the window, then nothing")
	ui.tax_window.show()
	w = ui.tax_window
	w.set_chosen(-20)
	sent.clear()
	(w.part("TAXCHANGE_SLOT_MODIFY_BTN") as BaseButton).pressed.emit()
	box = hud.get_node_or_null("FortressConfirm")
	box.confirmed.emit()
	_check(sent == ["070000000103000000ecff"], "then sends (got %s)" % [sent])
	ui.net.handle_reply("0101ecff".hex_decode())
	_check(w.rate == -20 and world.log[-1].contains("[-20]%"), "the changed rate (%s)" % world.log[-1])
	sent.clear()
	(w.part("TAXLEVY_SLOT_COLLECT_BTN") as BaseButton).pressed.emit()
	_check(sent == ["0700000002030000003930000000000000"], "collect (got %s)" % [sent])
	ui.net.handle_reply("02013930000000000000".hex_decode())
	_check(w.gold == 0 and w.shown("TAXLEVY_SLOT_TEX_DATA_STA") == "0", "nothing left")

	ui.handle_service("fortress_hire")
	ui.net.handle_reply("030102".hex_decode())
	_check(world.talk.size() == 2 and (world.talk[1] as Array).size() == 3, "the hiring list")
	sent.clear()
	ui.handle_service("fortress_hire:2")
	_check(sent.is_empty(), "a hired smith cannot be hired")
	ui.handle_service("fortress_hire:4")
	box = hud.get_node_or_null("FortressConfirm")
	_check(box != null, "hiring asks first")
	if box != null:
		box.confirmed.emit()
	_check(sent == ["07000000040300000004"], "hire the trainer (got %s)" % [sent])

	ui.net.handle_reply("19010300000002006869".hex_decode())
	_check(ui.notice_window != null and ui.notice_window.edit.text == "hi", "the notice")
	await process_frame
	var tip: Control = ui.notice_window.TwoDtBuilder.child(ui.notice_window.root, 1214)
	var tip_label: Label = tip.get_child(0)
	tip_label.text = "a long guide text ".repeat(8)
	_check(tip_label.get_line_count() > 1 and tip_label.size.x <= tip.size.x, "the guide text wraps inside its box")
	_check(ui.notice_window.fitting("é".repeat(70)).to_utf8_buffer().size() == 120, "120 bytes at most")
	sent.clear()
	ui.notice_window.submitted.emit("yo")
	_check(sent == ["070000001a030000000200796f"], "write it (got %s)" % [sent])
	sent.clear()
	ui.notice_window.submitted.emit("a badword")
	_check(sent.is_empty() and world.log[-1] == HudChat.FILTER_FALLBACK, "a notice with a blocked word is kept back")
	ui.net.handle_reply("01020728".hex_decode())
	_check(world.log[-1].contains("0x2807"), "a refusal is said")
	world._guild_master = false
	ui.handle_service("fortress_tax")
	ui.net.handle_reply("00010300000005003930000000000000".hex_decode())
	_check((ui.tax_window.part("TAXCHANGE_SLOT_MODIFY_BTN") as BaseButton).disabled, "a member can look, not change")
	_signing_up(ui, world, hud)
	_check(_done, "every step ran")
	print("fortress_ui_test: %s" % ("PASS" if _bad == 0 else "%d BAD" % _bad))
	quit(1 if _bad > 0 else 0)

func _words(n: Node) -> String:
	for l in n.find_children("*", "Label", true, false):
		return (l as Label).text
	return ""

func _signing_up(ui, world, hud) -> void:
	ui.handle_service("fortress_war")
	ui.net.handle_reply("05010301000d1e0302010d1e01".hex_decode())
	var b = ui.business_window
	_check(b != null and b.shown("NEXTWAR_EDIT").contains("03-02") and b.shown("NEXTWAR_EDIT").ends_with("13:30"), "the next war (%s)" % (b.shown("NEXTWAR_EDIT") if b != null else ""))
	_check(b.shown("APPLY_GUILD_EXIST_OR_NOT").begins_with("There is"), "somebody wants to attack")
	for c in b.root.get_children():
		_check(c.position.y + c.size.y <= b.size.y, "%s lies inside the window" % c.name)

	world._talk_npc_code = "NPC_CH_FORTRESS_OFFICIAL"
	_check((ui.services(PackedByteArray([0x18]), 0, 0) as Array).size() == 1, "the official's line")
	sent.clear()
	ui.net.request = {}
	ui.handle_service("fortress_request")
	_check(sent == ["070000000600000000"], "asks the dates (got %s)" % [sent])
	net_rows_tip(ui)
	ui.net.rows = {1: {"guild": ""}, 6: {"guild": ""}}
	ui.net.handle_reply("060103020d1e03020f1e0303000003030c0000".hex_decode())
	var w = ui.request_window
	_check(w != null and w.rows.keys() == [1, 6], "Jangan's official lists two fortresses")
	var zeros := []
	for l in w.find_children("*", "Label", true, false):
		if (l as Label).text == "0":
			zeros.append(l.get_path())
	_check(zeros.is_empty(), "no stray 0 on the header (%s)" % [zeros])
	_check(w.row_button(1).size.x > 40 and _words(w.row_button(1)) != "", "a button with words")
	sent.clear()
	w.row_button(6).pressed.emit()
	var box = hud.get_node_or_null("FortressConfirm")
	_check(box != null and sent.is_empty() and box.sml.markup.contains("500000"), "signing up asks first, with the fee")
	box.confirmed.emit()
	_check(sent == ["07000000070600000000"], "signs up to attack (got %s)" % [sent])
	ui.net.handle_reply("07010600000000".hex_decode())
	_check(world.log[-1].contains("completed"), "says so")
	sent.clear()
	w.row_button(6).pressed.emit()
	box = hud.get_node_or_null("FortressConfirm")
	box.confirmed.emit()
	_check(sent == ["07000000080600000000"], "the same button withdraws (got %s)" % [sent])
	var R = load("res://scripts/ui/hud/fortress_request_window.gd")
	_check(R.state_of(1, {}, true) == R.DEFEND and R.state_of(1, {"fortress": 1, "union": true}, true) == R.CANCEL_DEFEND
		and R.state_of(1, {"fortress": 6, "union": false}, false) == R.ATTACK, "what the button does")
	ui.net.handle_reply("07021428".hex_decode())
	_check(world.log[-1].contains("0x2814"), "too late is said")
	ui.net.handle_info(PackedByteArray([2]))
	_check(world.log[-1].contains("just started"), "the war's start is said")
	ui.net.handle_info(PackedByteArray([0x0e, 0, 2, 0, 0x41, 0x62, 6]))
	_check(world.log[-1].contains("[Ab]") and world.log[-1].contains("COMMANDER"), "the last rank is said: %s" % world.log[-1])
	ui.net.handle_info(PackedByteArray([0x13]))
	_check(world.log[-1] == "Reward item has been given out to you.", "the reward: %s" % world.log[-1])
	ui.net.handle_info(PackedByteArray([0x14, 0]))
	_check(world.log[-1].begins_with("Unable to give reward item"), "no room: %s" % world.log[-1])
	ui.net.handle_info(PackedByteArray([4]))
	_check(world.log[-1] == "It is [20] minutes before end of the fortress war.", "a notice: %s" % world.log[-1])
	ui.net.handle_info("0b0100000005000000580000000100".hex_decode())
	_check(world.log[-1] == "[Gate] is destroyed.", "a broken structure: %s" % world.log[-1])
	_battle_aide(ui, world, hud)
	_smith(ui, world, hud)
	_world_map(ui, hud)
	_done = true

## Round 1161: the structures on the fortress's page of the world map.
func _world_map(ui, hud) -> void:
	var Icons = load("res://scripts/ui/hud/fortress_map_icons.gd")
	ui._map_lists.clear()
	_check(ui.map_rows(1001).size() == 1 and ui.map_rows(1001)[0]["id"] == 90 and not ui.map_rows(1001)[0]["fence"], "without a list only the barricade's place")
	_check(ui.map_rows(5).is_empty(), "nothing on another map")
	ui.net.handle_info(_structs(1000, 1000))
	ui.net.handle_info(_structs(1000, 400))
	var rows: Array = ui.map_rows(1001)
	_check(rows.size() == 3 and not rows[0]["hurt"] and rows[1]["id"] == 88 and rows[1]["hurt"], "the gate lost health since the last list")
	_check(Icons.path_of(rows[1], 0).ends_with("strut_gate_d.ddj") and Icons.path_of(rows[1], 1).ends_with("strut_gate_r.ddj"), "it flashes between two pictures")
	_check(not String(rows[0]["tip"]).contains("1000"), "a stranger reads its name only: %s" % rows[0]["tip"])
	ui.net.handle_info(_structs(1000, 400))
	rows = ui.map_rows(1001)
	_check(not rows[1]["hurt"] and Icons.path_of(rows[1], 0).ends_with("strut_gate_r.ddj"), "no new blow, no flash")
	var s: Dictionary = rows[1]
	_check(ui._map_words(s, false, true).contains("400/1000") and not ui._map_words(s, true, true).contains("400"), "the holder's side reads how it is, a camp's name only")
	var map = load("res://scripts/worldmap/worldmap_info_reader.gd").load_from(hud._builder.media_archive()).by_id(1001)
	var icons = Icons.new()
	icons.builder = hud._builder
	icons.page = func(): return map
	icons.rows_of = ui.map_rows
	root.add_child(icons)
	icons.refresh()
	var gate = icons.get_node_or_null("Struct88")
	_check(icons.get_child_count() == 3 and gate != null and gate.size == Vector2(24, 24) and gate.has_meta("help_tip"), "three pictures on the page")
	icons.page = func(): return null
	icons.refresh()
	_check(icons.get_child_count() == 0, "none on another page")
	icons.queue_free()

## Round 1062: the battle aide's map: choosing, repairing, upgrading.
func _battle_aide(ui, world, hud) -> void:
	world._talk_npc_code = "NPC_CH_FORTRESS_BATTLEAIDE"
	var s: Array = ui.services(PackedByteArray([0x19]), 1, 1)
	_check(s.size() == 1 and s[0].key == "fortress_structures", "the battle aide's one line")
	sent.clear()
	ui.handle_service("fortress_structures")
	_check(sent.size() == 1 and sent[0].begins_with("0700000018"), "asks for the structures (got %s)" % [sent])
	ui._id = 1
	# A whole tower, a gate at 400 of 1000, one whose row is unknown.
	ui.net.handle_info(_structs(1000, 400))
	ui.net.handle_reply("180101000000025500000000000000580000000f0e0000".hex_decode())
	var m = ui.map_window
	_check(m != null and m.icon(85) != null and m.icon(88) != null and m.icon(99) == null, "an icon for each known structure")
	if m == null:
		return
	_check(m.icon_path({"hp": 5, "max_hp": 5, "icon": "etc\\a.ddj"}) == "icon\\etc\\a.ddj"
		and m.icon_path({"hp": 0, "max_hp": 5, "icon": "etc\\a.ddj"}) == "icon\\etc\\a_d.ddj"
		and m.icon_path({"hp": 3, "max_hp": 5, "icon": "etc\\a.ddj"}) == "icon\\etc\\a_r.ddj", "whole, destroyed, damaged")
	var repair = m.button("GDR_FORTRESS_MAP_REPAIR_BTN")
	var upgrade = m.button("GDR_FORTRESS_MAP_UPGRADE_BTN")
	_check(repair.disabled and upgrade.disabled, "nothing chosen, nothing to press")
	m.icon(88).pressed.emit()
	_check(m.shown("DURA_STA_STR") == "400/1000" and m.shown("STATE_STA_STR") == "Repair required", "the gate is damaged (%s, %s)" % [m.shown("DURA_STA_STR"), m.shown("STATE_STA_STR")])
	_check(m.shown("SPECIAL_STA_STR").contains("1") and not repair.disabled and upgrade.disabled, "repair before upgrade; its wait: %s" % m.shown("SPECIAL_STA_STR"))
	sent.clear()
	repair.pressed.emit()
	var box = hud.get_node_or_null("FortressConfirm")
	_check(box != null and sent.is_empty() and box.sml.markup.contains("3,000"), "the price first")
	box.confirmed.emit()
	_check(sent.size() == 1 and sent[0].ends_with("0c010000005800000000000000"), "repairs (got %s)" % [sent])
	ui.net.handle_info(_structs(1000, 1000))
	ui.net.handle_reply("0c010100000058000000e8030000".hex_decode())
	_check(m.shown("STATE_STA_STR") == "Normal" and repair.disabled and not upgrade.disabled, "whole again, now it can be upgraded")
	_check(world.log[-1] == "[STRUCTURE_BIG_GATE_JA_01] Repair is complete.", "says so: %s" % world.log[-1])
	sent.clear()
	upgrade.pressed.emit()
	box = hud.get_node_or_null("FortressConfirm")
	box.confirmed.emit()
	_check(sent.size() == 1 and sent[0].ends_with("0b010000005800000000"), "a gate has one way up (got %s)" % [sent])
	m.icon(85).pressed.emit()
	var tip: String = m.tip(85)
	_check(tip.contains("Defense power : ") and tip.contains("Upgrade cost 10000 Gold") and tip.contains("Upgrading GP 1000 GP") and tip.contains("Required level 40"),
		"the icon's help: %s" % tip.replace("\n", " / "))
	sent.clear()
	upgrade.pressed.emit()
	var c = m.class_window
	_check(c != null and sent.is_empty(), "a tower asks its class")
	c.choose("class", 2)
	c.button("GDR_GUILD_POSITION_GRANT_BTN_OK").pressed.emit()
	box = hud.get_node_or_null("FortressConfirm")
	box.confirmed.emit()
	_check(sent.size() == 1 and sent[0].ends_with("0b010000005500000002"), "the freezing class (got %s)" % [sent])
	ui.net.handle_reply("0b023728".hex_decode())
	_check(world.log[-1].contains("0x2837"), "too soon is said: %s" % world.log[-1])
	var F = m.get_script()
	_check(F.allowed({"code": "STRUCTURE_BIG_DEFENSIVE_POSITION_00", "level": 0, "hp": 0, "max_hp": 0, "next": ["x"]}) == [true, false, false], "an empty place is built on")
	_check(F.repair_price(149760, 0, 936000) == 935999 and F.repair_price(5000, 1000, 1000) == 0 and F.commas(1234567) == "1,234,567", "prices")

## Round 1063: the blacksmith's window: ordering, waiting, collecting.
func _smith(ui, world, hud) -> void:
	world._talk_npc_code = "NPC_CH_FORTRESS_SMITH1"
	world._guild_master = true
	var s: Array = ui.services(PackedByteArray([4, 0x1a]), 1, 1)
	_check(s.size() == 1 and s[0].key == "fortress_forge", "the blacksmith's line")
	_check(ui.services(PackedByteArray([0x1b]), 1, 1)[0].key == "fortress_train", "the trainer's line")
	ui.net.own = 1
	sent.clear()
	ui.handle_service("fortress_forge")
	_check(sent.size() == 1 and sent[0].ends_with("0d01000000"), "asks what is made (got %s)" % [sent])
	ui.net.handle_reply("0d010100000000".hex_decode())
	var w = ui.forge_window
	_check(w != null and w.make_buttons.size() == 1 and not w.make_buttons[70].disabled, "one thing to make, the scroll is the trainer's")
	if w == null:
		return
	_check(w.make_buttons[70].is_visible_in_tree(), "its button shows")
	_check(w.shown("STA_NUM") == "" and not w.button("GDR_FORTRESS_MAKEITEM_SLOT_BTN_CANCEL").visible, "nothing is made")
	w.make_buttons[70].pressed.emit()
	var box = hud.get_node_or_null("FortressConfirm")
	_check(box != null and box.price.text.begins_with("1,500,000 ") and box.price.text.contains("6819") and box.price.text.contains("7Hour 30"), "what one takes: %s" % [box.price.text if box != null else ""])
	box.edit.text = "7x5"
	box._on_typed("7x5")
	_check(box.count() == 20, "twenty at most, digits only (%s)" % box.edit.text)
	box.edit.text = "7"
	sent.clear()
	box.accept_count()
	_check(sent.size() == 1 and sent[0].ends_with("0e01000000460000000700"), "orders seven (got %s)" % [sent])
	ui.net.handle_reply("0e01010000004600000007007061020000000000".hex_decode())
	_check(ui.forge_window == w and w.shown("STA_NUM") == "7" and w.shown("STA_2").contains("1Day 19Hour 20"), "seven under way: %s" % w.shown("STA_2"))
	_check(w.make_buttons[70].disabled and w.button("GDR_FORTRESS_MAKEITEM_SLOT_BTN_CANCEL").visible and w.gauge().value > 0, "no second order")
	w.button("GDR_FORTRESS_MAKEITEM_SLOT_BTN_CANCEL").pressed.emit()
	sent.clear()
	hud.get_node_or_null("FortressConfirm").confirmed.emit()
	_check(sent.size() == 1 and sent[0].ends_with("0f0100000046000000"), "cancels (got %s)" % [sent])
	ui.net.handle_reply("0f010100000046000000".hex_decode())
	_check(w.shown("STA_NUM") == "" and world.log[-1] == "Production of [item 70] is cancelled.", "cancelled: %s" % world.log[-1])
	ui.net.handle_reply("0d0101000000014600000007000100000000 00000000".replace(" ", "").hex_decode())
	var done = w.button("GDR_FORTRESS_MAKEITEM_SLOT_BTN_COMPLETE")
	sent.clear()
	done.pressed.emit()
	_check(done.visible and sent.size() == 1 and sent[0].ends_with("1001000000460000000500"), "a stack of five at a time (got %s)" % [sent])
	sent.clear()
	ui.net.handle_reply("1001010000004600000005 00".replace(" ", "").hex_decode())
	_check(sent.size() == 1 and sent[0].ends_with("0d01000000"), "then asks what is left (got %s)" % [sent])
	ui.net.handle_reply("0e020f28".hex_decode())
	_check(world.log[-1] != "", "a refusal is said: %s" % world.log[-1])
	world._guild_master = false
	w.set_may(ui._may_forge())
	_check(not done.visible, "a plain member may not")
	var npc := Node3D.new()
	world.add_child(npc)
	var me := Node3D.new()
	world.add_child(me)
	world.player = me
	world._talk_node = npc
	ui.handle_service("fortress_forge")
	me.position.x = 299
	ui._process(0.0)
	_check(w.visible, "in range it stays")
	me.position.x = 301
	ui._process(0.0)
	_check(not w.visible, "out of range it closes")

func _structs(tower: int, gate: int) -> PackedByteArray:
	var b := PackedByteArray([0x0f, 1, 0, 0, 0, 3])
	for r in [[85, 1, tower], [88, 2, gate], [99, 3, 5]]:
		var o := PackedByteArray()
		o.resize(15)
		for i in 3:
			o.encode_u32(i * 4, r[i])
		b.append_array(o)
	return b

## The world map's sign of a fortress (round 1071).
func net_rows_tip(ui: Node) -> void:
	var net = root.get_node("NetClient").fortress
	var old: Dictionary = net.rows
	net.rows = {6: {"guild": "Holders", "master": "Aria", "notice": "Hello"}}
	var held: String = ui.map_tip(1002)
	_check(held.contains("(Small)") and held.contains("Occupying guild : Holders") and held.contains("Aria") and held.ends_with("Hello"), "a held fortress's sign: %s" % held)
	_check(String(ui.map_tip(1001)).ends_with("Occupying guild : None") and ui.map_tip(1004) == "", "a free one's: %s" % ui.map_tip(1001))
	_check(ui.map_holder(1002) == "Occupying guild - Holders" and ui.map_holder(1003) == "Occupying guild - None", "the map's title: %s" % ui.map_holder(1002))
	net.rows = old
	var was: int = net.own
	net.own = 0
	var n: int = ui.world.log.size()
	_check(ui.return_home() == "no fortress held" and ui.world.log.size() == n + 1, "no return without a fortress")
	net.own = 6
	net.set_return_wait(65)
	_check(ui.return_home().begins_with("wait") and String(ui.return_wait_line()).ends_with(": 1 minute 5 second"), "its wait: %s" % ui.return_wait_line())
	net.set_return_wait(0)
	_check(ui.return_home() == "asked for fortress 6" and ui.return_wait_line() == "", "the return is asked")
	net.own = was
	var had: Array = ui._structs
	ui._structs = [{"id": 5, "code": "STRUCTURE_DEFENSIVE_POSITION_A", "level": 0, "hp": 10, "max_hp": 10, "next": [1], "title": "Post"}]
	_check(ui._just_built(5), "a position's first level is a construction")
	ui._structs[0]["level"] = 1
	_check(not ui._just_built(5) and not ui._just_built(6), "its next an upgrade")
	ui._structs = had
