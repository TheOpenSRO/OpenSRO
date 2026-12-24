extends Node
class_name FortressUi

## Round 1055: the fortress manager in the client (docs/protocol/siege.md, "The
## fortresses in peace"): the lines, the hiring list, the tax and notice
## windows and the answers' texts. World3D makes one (_wire_fortress); the
## bytes are FortressNet's.

const KEY_TAX := "fortress_tax"
const KEY_HIRE := "fortress_hire"
const KEY_NOTICE := "fortress_notice"
const KEY_GP := "fortress_gp"
const KEY_HIRE_ONE := "fortress_hire:"
const HIRE_GOLD := 30000
const HIRE_GP := 3000
## READ c:0x6fe030: a line that does nothing for this player.
const COLOUR_OFF := Color8(0xff, 0x4a, 0x4a)
## Bit -> the hiring line's text and the NPC's name.
static var STAFF := {1: ["SN_FORTRESS_MANAGER_EMPLOY_BATTLEAIDE", "SN_FORTRESS_MANAGER_NPC_NAME_BATTLEAID"],
	2: ["SN_FORTRESS_MANAGER_EMPLOY_SMITH", "SN_FORTRESS_MANAGER_NPC_NAME_SMITH"],
	4: ["SN_FORTRESS_MANAGER_EMPLOY_TRAINER", "SN_FORTRESS_MANAGER_NPC_NAME_TRAINER"]}
## The refusals' texts (READ, error category 0x1e).
static var ERRORS := {0x2806: "UIIT_MSG_FORT_MANAGER_EMPLOY_NOTGRANT", 0x2807: "UIIT_MSG_FORT_ETC_ERROR_ONLYGUILDMASTER_ACTION",
	0x2808: "UIIT_MSG_FORT_MANAGER_TAX_ERROR_01", 0x2809: "UIIT_MSG_FORT_MANAGER_EMPLOY_DUPLICATE",
	0x280e: "UIIT_MSG_ERROR_GUILD_LEVEL_UP_GP_DEFICIT", 0x280f: "UIIT_MSG_INTERACTION_FAIL_NOT_ENOUGH_MONEY",
	0x2815: "UIIT_MSG_FORT_MANAGER_TAX_ERROR_02", 0x2818: "UIIT_MSG_FORT_ETC_ERROR_WRONGACTION_FORTWAR",
	0x2838: "UIIT_MSG_FORT_MANAGER_TAX_ERROR_03", 0x283f: "UIIT_MSG_FORTRESS_ERR_OVER_MAX_GUILD_INTRODUCTION_LEN",
	0x284c: "UIIT_MSG_GUILD_INTRODUCE_ERR"}

var world: Node
var net: FortressNet
var send: Callable
var tax_window: FortressTaxWindow
var notice_window: FortressNoticeWindow
var lines: PackedStringArray = []
var _question: PartyMatchConfirm
var _npc := 0
var _id := 0

func setup(w: Node) -> void:
	world = w
	net = NetClient.fortress
	net.answered.connect(on_answer)

func _exit_tree() -> void:
	if net != null and net.answered.is_connected(on_answer):
		net.answered.disconnect(on_answer)
	world = null

## The manager's lines (READ c:0x6fe030 item 0x33): tax, hiring (red for the
## union's members), notice, GP history. Not offered, as the server has none of
## them yet: the war's business, the blessing, the dungeon.
static func services(ids: PackedByteArray, own: int, fortress: int) -> Array:
	if not ids.has(FortressNet.ID_MANAGER):
		return []
	NpcTalkView.line_colours.erase(KEY_HIRE)
	if own != fortress:
		NpcTalkView.line_colours[KEY_HIRE] = COLOUR_OFF
	var S := NpcServiceReader.Service
	return [S.new(KEY_TAX, "Tax management", "SN_FORTRESS_MANAGER_TAX"), S.new(KEY_HIRE, "Employing fortress NPC", "SN_FORTRESS_MANAGER_NPC"),
		S.new(KEY_NOTICE, "About Guild", "UIIT_PAG_GUILD_INTRODUCE"), S.new(KEY_GP, "GP Usage History", "UIIT_STT_GUILD_GP_HISTORY")]

## A line chosen in the talk box; true when it was the manager's.
func handle_service(key: String) -> bool:
	if not key.begins_with("fortress_"):
		return false
	_npc = int(world.call("_talk_npc_uid"))
	_id = FortressNet.fortress_of_staff(String(world.get("_talk_npc_code")))
	match key:
		KEY_TAX:
			_send(FortressNet.CMD_TAX_INFO)
		KEY_HIRE:
			if net.own == _id:
				_send(FortressNet.CMD_NPC_INFO)
		KEY_NOTICE:
			_send(FortressNet.CMD_NOTICE_READ)
		KEY_GP:
			NetClient.guild_manage(GuildPart2Net.OP_GP_HISTORY, GuildPart2Net.encode_gp_history(_npc))
		_:
			ask_hire(key.trim_prefix(KEY_HIRE_ONE).to_int())
	return true

func _send(cmd: int, extra: PackedByteArray = PackedByteArray()) -> void:
	var data := FortressNet.encode(_npc, cmd, _id, extra)
	print("FORTRESS sent %s" % data.hex_encode())
	if send.is_valid():
		send.call(data)
	else:
		NetClient.call("_send", FortressNet.OP_COMMAND, data)

func _is_master() -> bool:
	return bool(world.get("_guild_master")) and net.own == _id

## The hiring list in the talk box (READ c:0x6fe030 item 0x33 page 1): each NPC
## with its price, red once hired or for all but the master.
func hire_lines() -> Array:
	var fee := _fill("SN_FORTRESS_MANAGER_EMPLOY_FEE", "([%d] Gold, [%d]GP)", [HIRE_GOLD, HIRE_GP])
	var out := []
	for bit in STAFF:
		var key := "%s%d" % [KEY_HIRE_ONE, bit]
		NpcTalkView.line_colours.erase(key)
		if net.hired & bit != 0 or not _is_master():
			NpcTalkView.line_colours[key] = COLOUR_OFF
		out.append(NpcServiceReader.Service.new(key, "%s %s" % [_text(STAFF[bit][0], STAFF[bit][0]), fee]))
	return out

func ask_hire(bit: int) -> void:
	if not STAFF.has(bit) or net.hired & bit != 0 or not _is_master():
		return
	var who := _text(STAFF[bit][1], "NPC").strip_edges()
	_ask(_fill("UIIT_MSG_FORT_MANAGER_EMPLOY_WINDOW", "Do you want to employ [%s]?\n[%d]gold and [%d]GP are needed for employing.",
		[who, HIRE_GOLD, HIRE_GP]), func() -> void: _send(FortressNet.CMD_HIRE_NPC, PackedByteArray([bit])))

func on_answer(cmd: int, code: int, v: Dictionary) -> void:
	print("FORTRESS answer %d code 0x%x %s" % [cmd, code, v])
	if code != 0:
		_line(ERRORS.get(code, ""), "The fortress refused that (0x%x)." % code)
		return
	match cmd:
		FortressNet.CMD_TAX_INFO:
			_open_tax(v)
		FortressNet.CMD_SET_TAX_RATIO:
			if tax_window != null and is_instance_valid(tax_window):
				tax_window.set_rate(int(v["rate"]))
			_line("UIIT_MSG_FORT_MANAGER_TAXCHANGE_COMPLETE", "Tax rate of [%s] has been changed to [%d]%%.", [_name(), int(v["rate"])])
		FortressNet.CMD_TAX_COLLECT:
			if tax_window != null and is_instance_valid(tax_window):
				tax_window.set_gold(tax_window.gold - int(v["gold"]))
			_line("UIIT_MSG_FORT_MANAGER_TAXLEVY_COMPLETE", "[%s] gold was levied as the tax.", [str(v["gold"])])
		FortressNet.CMD_NPC_INFO, FortressNet.CMD_HIRE_NPC:
			world.call("_replace_talk", _text("UIIT_STT_FORT_MANAGER_HIRE", "Who will you employ?"), hire_lines())
		FortressNet.CMD_NOTICE_READ:
			_open_notice(String(v["notice"]))
		FortressNet.CMD_NOTICE_WRITE:
			var t := _line("UIIT_MSG_GUILD_INTRODUCE_CHANGE", "About Guild has been updated.")
			world.call("_show_banner", "gm_notice", t)

func _open_tax(v: Dictionary) -> void:
	if tax_window != null and is_instance_valid(tax_window):
		tax_window.queue_free()
	var w := FortressTaxWindow.new()
	if not w.build_tax(_hud().get("_builder"), _text("SN_FORTRESS_MANAGER_TAX", "Tax management"), _name(),
			int(FortressNet.TAXED.get(_id, 0)), _is_master()):
		w.free()
		return
	w.show_state(int(v["fortress"]), int(v["rate"]), int(v["gold"]))
	w.unchanged.connect(func() -> void: _line("UIIT_MSG_FORT_MANAGER_TAX_ERROR_03", "You are not allowed to change the tax rate to an identical rate."))
	w.change_asked.connect(func(rate: int) -> void:
		_ask("\n".join([_fill("UIIT_MSG_FORT_MANAGER_TAXCHANGE_WINDOW1", "Do you want to adjust tax rate of [%s]?", [_name()]),
			_fill("UIIT_MSG_FORT_MANAGER_TAXCHANGE_WINDOW2", "Current tax rate [%d]%%", [w.rate]),
			_fill("UIIT_MSG_FORT_MANAGER_TAXCHANGE_WINDOW3", "Changed tax rate [%d]%%", [rate])]), func() -> void:
				var b := PackedByteArray([0, 0])
				b.encode_s16(0, rate)
				_send(FortressNet.CMD_SET_TAX_RATIO, b)))
	w.collect_asked.connect(func(gold: int) -> void:
		var b := PackedByteArray()
		b.resize(8)
		b.encode_u64(0, gold)
		_send(FortressNet.CMD_TAX_COLLECT, b))
	w.visibility_changed.connect(func() -> void:
		if not w.visible:
			_drop_question())
	_show(w)
	w.centre_on(_hud().get_viewport_rect().size)
	tax_window = w

func _open_notice(words: String) -> void:
	if notice_window != null and is_instance_valid(notice_window):
		notice_window.queue_free()
	var w := FortressNoticeWindow.new()
	if not w.build_notice(_hud().get("_builder"), _id, words, _is_master()):
		w.free()
		return
	w.submitted.connect(func(t: String) -> void: _send(FortressNet.CMD_NOTICE_WRITE, FortressNet.text_bytes(t)))
	_show(w)
	w.position = ((_hud().get_viewport_rect().size - w.size) / 2.0).round()
	notice_window = w

func _show(w: Control) -> void:
	_hud().add_child(w)
	w.move_to_front()

func _hud() -> Control:
	return world.get("_hud_panels") as Control

## One question at a time, and none left behind by its window.
func _drop_question() -> void:
	if _question != null and is_instance_valid(_question):
		_question.name = "FortressConfirmOld"
		_question.queue_free()
	_question = null

func _ask(question: String, on_yes: Callable) -> void:
	_drop_question()
	var box := PartyMatchConfirm.new()
	if not box.build_formatted(_hud().get("_builder"), question.replace("\n", "<br>")):
		box.free()
		return
	_question = box
	box.name = "FortressConfirm"
	box.confirmed.connect(on_yes)
	_show(box)
	box.centre_on(_hud().get_viewport_rect().size)

func _name() -> String:
	var key := FortressNet.name_strid(_id)
	return _text(key, key)

func _text(key: String, fallback: String) -> String:
	return String(world.call("_resolve_any_text", key, fallback)) if world != null else fallback

func _fill(key: String, fallback: String, values: Array) -> String:
	return ArenaNet.fill(_text(key, fallback), values).replace("%%", "%").replace("\\n", "\n")

func _line(key: String, fallback: String, values: Array = []) -> String:
	var t := _fill(key, fallback, values)
	lines.append(t)
	print("FORTRESS line %s" % t)
	if world != null:
		world.call("_log_system", t, HudSystemMessage.TYPE_ALWAYS)
	return t
