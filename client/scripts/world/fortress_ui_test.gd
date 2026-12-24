extends SceneTree

## Round 1055: the fortress manager's windows and flow against the real
## Media.pk2 layouts.
##   godot4 --headless --path client --script res://scripts/world/fortress_ui_test.gd

const MEDIA := "/opt/sro-files/client/Media.pk2"

class Hud extends Control:
	var _builder

class World extends Node:
	var _hud_panels
	var _guild_master := true
	var _talk_npc_code := "NPC_KT_FORTRESS_MANAGER"
	var talk := []
	var log: PackedStringArray = []
	func _talk_npc_uid() -> int:
		return 7
	func _resolve_any_text(_key: String, fallback: String) -> String:
		return fallback
	func _log_system(t: String, _type: int = 0) -> void:
		log.append(t)
	func _show_banner(_k: String, _t: String) -> void:
		pass
	func _replace_talk(body: String, services: Array) -> void:
		talk = [body, services]

var _bad := 0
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
	ui.net.own = 3
	ui.send = func(d: PackedByteArray) -> void: sent.append(d.hex_encode())

	_check((Ui.services(PackedByteArray([0x17]), 3, 3) as Array).size() == 4 and (Ui.services(PackedByteArray([1]), 3, 3) as Array).is_empty(), "the manager's four lines")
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
	ui.net.handle_reply("01020728".hex_decode())
	_check(world.log[-1].contains("0x2807"), "a refusal is said")
	world._guild_master = false
	ui.handle_service("fortress_tax")
	ui.net.handle_reply("00010300000005003930000000000000".hex_decode())
	_check((ui.tax_window.part("TAXCHANGE_SLOT_MODIFY_BTN") as BaseButton).disabled, "a member can look, not change")
	print("fortress_ui_test: %s" % ("PASS" if _bad == 0 else "%d BAD" % _bad))
	quit(1 if _bad > 0 else 0)
