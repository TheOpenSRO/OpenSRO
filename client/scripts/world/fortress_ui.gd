extends Node
class_name FortressUi

## Round 1055: the fortress manager and the official in the client
## (docs/protocol/siege.md, "The fortresses in peace", "Signing up"): the lines,
## the hiring list, the windows and the answers' texts. World3D makes one (_wire_fortress); the
## bytes are FortressNet's.

const KEY_TAX := "fortress_tax"
const KEY_HIRE := "fortress_hire"
const KEY_NOTICE := "fortress_notice"
const KEY_GP := "fortress_gp"
const KEY_WAR := "fortress_war"
const KEY_REQUEST := "fortress_request"
const KEY_STRUCTURES := "fortress_structures"
const KEY_FORGE := "fortress_forge"
const KEY_TRAIN := "fortress_train"
const KEY_GATE := "fortress_gate"
const KEY_HIRE_ONE := "fortress_hire:"
const KEY_BLESS := "fortress_bless"
const KEY_BLESS_ONE := "fortress_bless:"
const KEY_CAVE := "fortress_cave"
const KEY_CAVE_OPEN := "fortress_cave_open"
const KEY_CAVE_ENTER := "fortress_cave_enter"
const KEY_CAVE_LEAVE := "fortress_cave_leave"
const HIRE_GOLD := 30000
## READ s:0x4a8e10: an NPC's interaction range.
const NPC_RANGE := 300.0
## What a guild with the maker's administrator pays and waits, of the whole.
const ADMIN_RATE := 0.85
const HIRE_GP := 3000
## What a guild pays to sign up (READ, siegefortress.txt).
static var REQUEST_FEE := {1: 1000000, 3: 1000000, 6: 500000}
## READ c:0x6fe030: a line that does nothing for this player.
const COLOUR_OFF := Color8(0xff, 0x4a, 0x4a)
## Bit -> the hiring line's text and the NPC's name.
static var STAFF := {1: ["SN_FORTRESS_MANAGER_EMPLOY_BATTLEAIDE", "SN_FORTRESS_MANAGER_NPC_NAME_BATTLEAID"],
	2: ["SN_FORTRESS_MANAGER_EMPLOY_SMITH", "SN_FORTRESS_MANAGER_NPC_NAME_SMITH"],
	4: ["SN_FORTRESS_MANAGER_EMPLOY_TRAINER", "SN_FORTRESS_MANAGER_NPC_NAME_TRAINER"]}
## The refusals' texts (READ, error category 0x1e).
static var ERRORS := {0x2806: "UIIT_MSG_FORT_MANAGER_EMPLOY_NOTGRANT", 0x2807: "UIIT_MSG_FORT_ETC_ERROR_ONLYGUILDMASTER_ACTION",
	0x280b: "UIIT_MSG_FORT_ETC_ERROR_NOTJOINGUILD", 0x280c: "UIIT_MSG_FORT_ETC_ERROR_TOOLESSGUILDLV",
	0x280d: "UIIT_MSG_FORT_ETC_ERROR_TOOLESSGUILDMB", 0x2810: "UIIT_MSG_FORT_OFFICIAL_FORTWAR_APPLY_ERROR_03",
	0x2811: "UIIT_MSG_FORT_ETC_ERROR_ALREADYPOSSESSFORT", 0x2812: "UIIT_MSG_FORT_ETC_ERROR_WRONGALLIANCE",
	0x2813: "UIIT_MSG_FORT_OFFICIAL_FORTWAR_APPLY_ERROR_01", 0x2814: "UIIT_MSG_FORT_OFFICIAL_FORTWAR_APPLY_ERROR_02",
	0x283a: "UIIT_MSG_FORT_OFFICIAL_APPLY_FAIL", 0x283b: "UIIT_MSG_FORT_OFFICIAL_APPLY_FAIL",
	0x2808: "UIIT_MSG_FORT_MANAGER_TAX_ERROR_01", 0x2809: "UIIT_MSG_FORT_MANAGER_EMPLOY_DUPLICATE",
	0x280e: "UIIT_MSG_ERROR_GUILD_LEVEL_UP_GP_DEFICIT", 0x280f: "UIIT_MSG_INTERACTION_FAIL_NOT_ENOUGH_MONEY",
	0x2815: "UIIT_MSG_FORT_MANAGER_TAX_ERROR_02", 0x2818: "UIIT_MSG_FORT_ETC_ERROR_WRONGACTION_FORTWAR",
	0x2838: "UIIT_MSG_FORT_MANAGER_TAX_ERROR_03", 0x283f: "UIIT_MSG_FORTRESS_ERR_OVER_MAX_GUILD_INTRODUCTION_LEN",
	0x2821: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_01", 0x2823: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_01",
	0x2824: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_01", 0x2825: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_01",
	0x2830: "UIIT_MSG_FORT_BATTLEAIDE_REPAIR_FAIL", 0x2831: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_01",
	0x2833: "UIIT_MSG_GUILDERR_PERMISSION_DENIED", 0x2834: "UIIT_MSG_FORT_BATTLEAIDE_UPGRADE_FAIL2",
	0x2835: "UIIT_MSG_FORT_BATTLEAIDE_UPGRADE_FAIL", 0x2836: "UIIT_MSG_FORT_BATTLEAIDE_UPGRADE_FAIL",
	0x2837: "UIIT_MSG_FORT_BATTLEAIDE_UPGRADE_FAIL3", 0x2839: "UIIT_MSG_FORT_BATTLEAIDE_UPGRADE_FAIL4",
	0x280a: "UIIT_MSG_FORT_SMITH_PRODUCT_ERROR_01", 0x2816: "UIIT_MSG_FORT_SMITH_PRODUCT_ERROR_02",
	0x2819: "UIIT_MSG_FORT_SMITH_PRODUCT_ERROR_03", 0x281a: "UIIT_MSG_FORT_SMITH_PRODUCT_ERROR_04",
	0x281b: "UIIT_MSG_FORT_SMITH_PRODUCT_ERROR_05", 0x281c: "UIIT_MSG_STRGERR_INVENTORY_FULL",
	0x284c: "UIIT_MSG_GUILD_INTRODUCE_ERR",
	0x282a: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_04", 0x282b: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_05",
	0x282c: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06", 0x282e: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06",
	0x282f: "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06",
	0x2840: "UIIT_MSG_FORTRESS_ERR_NOT_FOUND_BLESS_BUFF", 0x2841: "UIIT_MSG_FORTRESS_ERR_CANT_ENGAGE_BLESS_BUFF",
	0x2842: "UIIT_MSG_FORTRESS_ERR_NOT_FOUND_DUNGEON", 0x2843: "UIIT_MSG_FORTRESS_ERR_CANT_CREATE_DUNGEON_BY_MAX_COUNT",
	0x2844: "UIIT_MSG_FORTRESS_ERR_ALREADY_CREATED_DUNGEON", 0x2845: "UIIT_MSG_FORTRESS_ERR_FAILED_CREATE_DUNGEON",
	0x2846: "UIIT_MSG_FORTRESS_ERR_FAILED_ENTRY_DUNGEON", 0x2847: "UIIT_MSG_FORTRESS_ERR_NOT_CREATED_DUNGEON",
	0x2848: "UIIT_MSG_FORTRESS_ERR_IMPOSSIBLE_ENTRY_DUNGEON", 0x2849: "UIIT_MSG_FORTRESS_ERR_IMPOSSIBLE_ENTRY_DUNGEON_BY_FULL",
	0x300c: "UIIT_SKILL_USE_FAIL_OVERLAP", 0x284a: "UIIT_SKILL_USE_FAIL_TIMEDELAY_COOL_TIME", 0x284b: "UIIT_MSG_FORTRESS_ERR_NOT_CREATED_TIME_DUNGEON",
	# OURS: the original says nothing for these two.
	0x283d: "UIIT_MSG_FORT_MANAGER_EMPLOY_NOTGRANT", 0x283e: "UIIT_MSG_GUILDERR_PERMISSION_DENIED"}

var world: Node
var net: FortressNet
var send: Callable
var tax_window: FortressTaxWindow
var notice_window: FortressNoticeWindow
var business_window: FortressBusinessWindow
var request_window: FortressRequestWindow
var map_window: FortressMapWindow
var forge_window: FortressForgeWindow
var _trainer := false
var _structs: Array = []
var lines: PackedStringArray = []
var _question: PartyMatchBox
var _official := ""
var _npc := 0
var _id := 0

func setup(w: Node) -> void:
	world = w
	net = NetClient.fortress
	net.answered.connect(on_answer)
	net.return_refused.connect(on_return_refused)
	net.period_changed.connect(on_period)
	net.ranked.connect(on_ranked)
	net.notice.connect(on_notice)
	net.taken.connect(on_taken)
	net.unsealed.connect(on_unsealed)
	net.listed.connect(on_listed)
	net.rewarded.connect(on_rewarded)
	net.struct_state.connect(on_struct_state)
	net.camp_fallen.connect(on_camp_fallen)
	net.structs_listed.connect(on_structs)
	net.cave_changed.connect(on_cave)
	net.recorded.connect(show_war)

func _exit_tree() -> void:
	if net != null and net.answered.is_connected(on_answer):
		net.answered.disconnect(on_answer)
		net.return_refused.disconnect(on_return_refused)
		net.period_changed.disconnect(on_period)
		net.ranked.disconnect(on_ranked)
		net.notice.disconnect(on_notice)
		net.taken.disconnect(on_taken)
		net.unsealed.disconnect(on_unsealed)
		net.listed.disconnect(on_listed)
		net.rewarded.disconnect(on_rewarded)
		net.struct_state.disconnect(on_struct_state)
		net.camp_fallen.disconnect(on_camp_fallen)
		net.structs_listed.disconnect(on_structs)
		net.cave_changed.disconnect(on_cave)
		net.recorded.disconnect(show_war)
	world = null

## The manager's lines (READ c:0x6fe030 item 0x33): tax, hiring (red for the
## union's members), the war's business, the blessings, notice, GP history, the
## cave. The official's (item 0x34): the sign-up.
static func services(ids: PackedByteArray, own: int, fortress: int) -> Array:
	if ids.has(FortressNet.ID_OFFICIAL):
		return [NpcServiceReader.Service.new(KEY_REQUEST, "Application / cancellation of fortress war", "SN_FORTRESS_OFFICIAL_WARAPPLY")]
	if ids.has(FortressNet.ID_BATTLE_AIDE):
		return [NpcServiceReader.Service.new(KEY_STRUCTURES, "Combat assistant - Structure management", "SN_FORTRESS_BATTLEAIDE_STRUCTURE")]
	if ids.has(FortressNet.ID_SMITH):
		return [NpcServiceReader.Service.new(KEY_FORGE, "Producing items", "SN_FORTRESS_SMITH_PRODUCT")]
	if ids.has(FortressNet.ID_TRAINER):
		return [NpcServiceReader.Service.new(KEY_TRAIN, "Training", "UIIT_STT_FORT_ETC_TRAINING")]
	if ids.has(FortressNet.ID_CAVE_EXIT):
		return [NpcServiceReader.Service.new(KEY_CAVE_LEAVE, "Exit Fortress Instance Dungeon", "UIIT_STT_FORTRESS_DUNGEON_EXIT")]
	if not ids.has(FortressNet.ID_MANAGER):
		return []
	NpcTalkView.line_colours.erase(KEY_HIRE)
	if own != fortress:
		NpcTalkView.line_colours[KEY_HIRE] = COLOUR_OFF
	var S := NpcServiceReader.Service
	return [S.new(KEY_TAX, "Tax management", "SN_FORTRESS_MANAGER_TAX"), S.new(KEY_HIRE, "Employing fortress NPC", "SN_FORTRESS_MANAGER_NPC"),
		S.new(KEY_WAR, "Jobs for Fortress War", "SN_FORTRESS_MANAGER_SERVICE"),
		S.new(KEY_BLESS, "Fortress War Blessing Buff", "UIIT_STT_FORTRESS_BUFF"),
		S.new(KEY_NOTICE, "About Guild", "UIIT_PAG_GUILD_INTRODUCE"), S.new(KEY_GP, "GP Usage History", "UIIT_STT_GUILD_GP_HISTORY"),
		S.new(KEY_CAVE, "Cave of Discipline (Fortress Instance Dungeon)", "UIIT_STT_FORTRESS_DUNGEON")]

## The state of the gate whose pulley was talked to last.
static var gate_state := 0

## The guild positions that work a pulley (READ c:0x700086): commander, deputy,
## administrator.
static var PULLEY_POSITIONS := [1, 2, 4]

static func may_operate(positions: Array = PULLEY_POSITIONS) -> bool:
	for m: GuildData.Member in NetClient.guild_data.members:
		if m.member_name == NetClient.current_character_name:
			return m.member_class == GuildData.CLASS_MASTER or positions.has(m.siege_authority)
	return false

## Those that send a guard away.
static var GUARD_POSITIONS := [1, 4]

## How the target window shows a monster id of a fortress's: {object, removable},
## {} for a common monster (READ c:0x699540). The button (c:0x564df0) is for the
## guild's own: in peace on a guard, in the war on a barricade.
func target_look(id: int, snap: Object) -> Dictionary:
	var guard: Array = NetClient.fortress.guards.get(id, [])
	# A tablet's monster, in the war, by the commander (READ c:0x564b10, c:0x997ea0).
	if not guard.is_empty() and String(snap.code_name).begins_with("MOB_FW_"):
		return {"object": true, "removable": world.call("_in_fortress_war") and _own_guild(int(guard[0])) and may_operate([1])}
	if not guard.is_empty():
		return {"object": true, "removable": not world.call("_in_fortress_war") and _own_guild(int(guard[0])) and may_operate(GUARD_POSITIONS)}
	var rec: Object = _tables().records.get(id)
	if rec != null and rec.siege != null:
		var wall: bool = rec.kind == StructureSpawnNet.KIND_SIEGE + SiegeStructNet.BARRICADE
		return {"object": wall, "removable": wall and world.call("_in_fortress_war") and _own_guild(_holder(_ground())) and may_operate()}
	return {"object": true, "removable": false} if String(snap.code_name).begins_with("MOB_FW_") else {}

static func _own_guild(id: int) -> bool:
	return NetClient.guild_data.in_guild and id != 0 and id == NetClient.guild_data.guild_id

## The fortress on whose ground the player stands, 0 elsewhere.
func _ground() -> int:
	var region: Vector2i = world.get("_zone_region")
	return int(NetClient.fortress.grounds.get(TextZoneNameReader.region_id(region.x, region.y), 0))

## Its guild: a barricade's record names none (READ c:0x564df0).
static func _holder(fortress: int) -> int:
	return int((NetClient.fortress.rows.get(fortress, {}) as Dictionary).get("guild_id", 0))

## Before a guard or a tablet's monster is put down where the player clicked
## (READ c:0x62a1c0, c:0x62a5a0: boxes 0x25 and 0x26).
func ask_place(guard: bool, on_yes: Callable, on_no: Callable) -> void:
	_ask(_text("UIIT_MSG_FORT_GUARD_SET_WINDOW", "Do you want to assign the guard at this position?") if guard
		else _text("UIIT_MSG_FORT_SUMMONMON_SET_WINDOW", "Do you want to summon the monster to this position?"), on_yes, on_no)

func drop_place_question() -> void:
	_drop_question()

## The button's question (READ c:0x565590), then the command.
func ask_remove(id: int) -> void:
	var snap: Object = world.get("_monster_snapshots").get(id)
	if snap == null or not target_look(id, snap).get("removable", false):
		return
	var cmd: int = FortressNet.CMD_DISMISS if NetClient.fortress.guards.has(id) else FortressNet.CMD_TAKE_DOWN
	var fortress := _ground()
	var question := _text("UIIT_MSG_FORT_SUMMONMON_DISMISS_WINDOW", "Do you want exterminate the summoned monster?") \
		if String(snap.code_name).begins_with("MOB_FW_") \
		else _fill("UIIT_MSG_FORT_STRUCTURE_DELETE_WINDOW", "Do you want to remove [%s]?", [snap.monster_name])
	_ask(question, func() -> void:
		_put(FortressNet.encode(id, cmd, fortress)))

## A gate's pulley's line for the holder's guild (READ c:0x6ff50f): opens a shut
## gate, shuts an open one; red without the position. A broken gate has none.
static func pulley_services(ids: PackedByteArray, code: String) -> Array:
	if not ids.has(FortressNet.ID_PULLEY) or (gate_state != 0 and gate_state != FortressNet.STATE_OPEN):
		return []
	var row: Dictionary = NetClient.fortress.rows.get(StructureWorld.fortress_of_code(code.to_upper()), {})
	var data = NetClient.guild_data
	if not data.in_guild or int(row.get("guild_id", 0)) != data.guild_id:
		return []
	NpcTalkView.line_colours.erase(KEY_GATE)
	if not may_operate():
		NpcTalkView.line_colours[KEY_GATE] = COLOUR_OFF
	if gate_state == 0:
		return [NpcServiceReader.Service.new(KEY_GATE, "Open the gate", "SN_FORTRESS_STRUCTURE_OPERATE_OPEN")]
	return [NpcServiceReader.Service.new(KEY_GATE, "Close the gate", "SN_FORTRESS_STRUCTURE_OPERATE_CLOSE")]

## A line chosen in the talk box; true when it was the manager's.
## The NPC talked to, for how far its windows stay open.
var _npc_node: Node3D

## OURS: the fortress NPCs' windows close when the player leaves the NPC's
## talking range or the zone; the server refuses their orders from there.
func _process(delta: float) -> void:
	_second += delta
	if _second >= 1.0:
		_second = fmod(_second, 1.0)
		tick_war()
	if _npc_node == null:
		return
	var me := world.get("player") as Node3D
	if is_instance_valid(_npc_node) and _npc_node.is_inside_tree() and (me == null
			or me.global_position.distance_to(_npc_node.global_position) <= NPC_RANGE):
		return
	_npc_node = null
	close_windows()

func close_windows() -> void:
	_drop_question()
	for w in [tax_window, notice_window, business_window, request_window, map_window, forge_window]:
		if w != null and is_instance_valid(w):
			w.hide()

## Escape: the question, else the window shown last (OURS: the original's list,
## c:0x79d620, names none of these).
func escape_close() -> bool:
	if _question != null and is_instance_valid(_question) and _question.visible:
		_question.emit_signal("declined")
		_question.hide()
		_drop_question()
		return true
	var top: Control = null
	for w in [tax_window, notice_window, business_window, request_window, map_window, forge_window]:
		if w != null and is_instance_valid(w) and w.visible and (top == null or w.get_index() > top.get_index()):
			top = w
	if top == null:
		return false
	top.hide()
	UiSounds.window_toggled(false, true, "Escape: %s" % top.name)
	return true

func handle_service(key: String) -> bool:
	_npc_node = world.get("_talk_node") as Node3D
	if not key.begins_with("fortress_"):
		return false
	_npc = int(world.call("_talk_npc_uid"))
	_id = FortressNet.fortress_of_staff(String(world.get("_talk_npc_code")))
	match key:
		KEY_GATE:
			_id = StructureWorld.fortress_of_code(String(world.get("_talk_npc_code")).to_upper())
			if may_operate():
				var want := PackedByteArray([0 if gate_state == FortressNet.STATE_OPEN else FortressNet.STATE_OPEN, 0])
				_send(FortressNet.CMD_OPERATE, want)
		KEY_TAX:
			_send(FortressNet.CMD_TAX_INFO)
		KEY_HIRE:
			if net.own == _id:
				_send(FortressNet.CMD_NPC_INFO)
		KEY_WAR:
			_send(FortressNet.CMD_TIMETABLE)
		KEY_REQUEST:
			_official = String(world.get("_talk_npc_code")).to_upper()
			_send(FortressNet.CMD_REQUEST_INFO)
		KEY_STRUCTURES:
			_send(FortressNet.CMD_UPGRADES)
		KEY_FORGE, KEY_TRAIN:
			_trainer = key == KEY_TRAIN
			_send_forge(FortressNet.CMD_FORGE_INFO)
		KEY_NOTICE:
			_send(FortressNet.CMD_NOTICE_READ)
		KEY_GP:
			NetClient.guild_manage(GuildPart2Net.OP_GP_HISTORY, GuildPart2Net.encode_gp_history(_npc))
		KEY_BLESS:
			world.call("_replace_talk", _text("UIIT_MSG_FORTRESS_BUFF_SELECT", "Which blessing buff will you receive?"), bless_lines())
		KEY_CAVE:
			_send(FortressNet.CMD_CAVE_INFO)
		KEY_CAVE_OPEN:
			if not _cave.get("open", true):
				_send(FortressNet.CMD_CAVE_OPEN)
		KEY_CAVE_ENTER:
			enter_cave()
		KEY_CAVE_LEAVE:
			_send(FortressNet.CMD_CAVE_LEAVE)
		_:
			if key.begins_with(KEY_BLESS_ONE):
				ask_blessing(key.trim_prefix(KEY_BLESS_ONE).to_int())
			else:
				ask_hire(key.trim_prefix(KEY_HIRE_ONE).to_int())
	return true

func _send(cmd: int, extra: PackedByteArray = PackedByteArray()) -> void:
	_put(FortressNet.encode(_npc, cmd, _id, extra))

func _put(data: PackedByteArray) -> void:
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

## The blessings this fortress sells, each with its price (READ c:0x6fe030 item
## 0x33 page 2).
func bless_lines() -> Array:
	return _tables().fortress_blessings(_id).map(func(b: Dictionary) -> Object:
		return NpcServiceReader.Service.new("%s%d" % [KEY_BLESS_ONE, b["id"]], _blessing_text(b)))

func _blessing_text(b: Dictionary) -> String:
	return _fill("UIIT_STT_FORTRESS_BUFF_NAME", "%s Buff (%d Gold, %d GP req'd)", [_skill_title(b["skill"]), b["gold"], b["gp"]])

func _skill_title(id: int) -> String:
	var board: Object = world.get("_hud_buff_board")
	if board == null:
		return str(id)
	var code := String(board.catalog.info(id).get("name_code", ""))
	return board.catalog.text_of(code) if code != "" else str(id)

## The same line is the question (READ c:0x6ff8d0).
func ask_blessing(id: int) -> void:
	for b: Dictionary in _tables().fortress_blessings(_id):
		if b["id"] == id:
			_ask(_blessing_text(b), func() -> void: _send(FortressNet.CMD_BLESS, _struct_bytes(id, 0)))

func _tables() -> Object:
	return world.call("_structure_world")

## What the server said of the cave last.
var _cave := {}

## The cave's page (READ c:0x6fe030 item 0x33 page 3): how many the day has
## left, whether one is open, the lines to open and to enter.
func show_cave(v: Dictionary) -> void:
	_cave = v
	var row: Dictionary = _tables().fortress_cave(_id)
	if row.is_empty():
		return
	var left := maxi(int(row["per_day"]) - int(v["used"]), 0)
	var state := _text("UIIT_MSG_FORTRESS_DUNGEON_INTRODUCE_CREATED", "The fortress instance dungeon has been created.") if v["open"] \
		else _text("UIIT_MSG_FORTRESS_DUNGEON_INTRODUCE_NOT_CREATED", "No fortress instance dungeon has been created.")
	NpcTalkView.line_colours.erase(KEY_CAVE_OPEN)
	NpcTalkView.line_colours.erase(KEY_CAVE_ENTER)
	if left == 0 or v["open"]:
		NpcTalkView.line_colours[KEY_CAVE_OPEN] = COLOUR_OFF
	if not v["open"]:
		NpcTalkView.line_colours[KEY_CAVE_ENTER] = COLOUR_OFF
	var S := NpcServiceReader.Service
	world.call("_replace_talk", _fill("UIIT_MSG_FORTRESS_DUNGEON_INTRODUCE", "Caves left today: %d\n%s", [left, state]), [
		S.new(KEY_CAVE_OPEN, _fill("UIIT_STT_FORTRESS_DUNGEON_CREATE", "Generate Cave of Discipline (Fortress Instance Dungeon)", [left])),
		S.new(KEY_CAVE_ENTER, _fill("UIIT_STT_FORTRESS_DUNGEON_ENTER", "Enter Cave of Discipline (Fortress Instance Dungeon) (%d/%d)",
			[v["inside"], row["most"]]))])

## The first way in is paid for, and asked about; back in is free.
func enter_cave() -> void:
	if not _cave.get("open", false):
		return
	var enter := func() -> void: _send(FortressNet.CMD_CAVE_ENTER)
	if _cave["paid"]:
		enter.call()
		return
	var row: Dictionary = _tables().fortress_cave(_id)
	_ask(_fill("UIIT_STT_GUILD_DUNGEON_CREATE_GP_GOLD_CONSUME",
		"Will you enter the Cave of Discipline (Fortress Instance Dungeon)?  [%d] Gold and [%d] GP are required to enter.", [row["gold"], row["gp"]]), enter)

func on_cave(open: bool) -> void:
	if open:
		_news("UIIT_MSG_FORTRESS_DUNGEON_CREATE_COMPLATE_MSG", "Fortress Instance Dungeon has been generated.")
	else:
		_news("UIIT_MSG_FORTRESS_DUNGEON_CLOSE_COMPLATE_MSG", "Fortress Instance Dungeon has been removed.")

func ask_hire(bit: int) -> void:
	if not STAFF.has(bit) or net.hired & bit != 0 or not _is_master():
		return
	var who := _text(STAFF[bit][1], "NPC").strip_edges()
	_ask(_fill("UIIT_MSG_FORT_MANAGER_EMPLOY_WINDOW", "Do you want to employ [%s]?\n[%d]gold and [%d]GP are needed for employing.",
		[who, HIRE_GOLD, HIRE_GP]), func() -> void: _send(FortressNet.CMD_HIRE_NPC, PackedByteArray([bit])))

func on_answer(cmd: int, code: int, v: Dictionary) -> void:
	print("FORTRESS answer %d code 0x%x %s" % [cmd, code, v])
	if code != 0 and cmd == FortressNet.CMD_OPERATE:
		_line("UIIT_MSG_FORT_STRUCTURE_OPERATE_FAIL", "It is not allowed to operate [%s].", [_text("SN_STRUCTURE_GATE_PULLEY", "Gate pulley")])
		return
	if code != 0:
		_line(ERRORS.get(code, ""), Locale.t("error.fortress", {"code": "0x%x" % code}))
		return
	if cmd >= FortressNet.CMD_FORGE_INFO and cmd <= FortressNet.CMD_FORGE_COLLECT + FortressNet.CMD_TRAINER:
		_on_forge(cmd, v)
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
		FortressNet.CMD_TIMETABLE:
			_open_business(v)
		FortressNet.CMD_REQUEST_INFO:
			_open_request(v)
		FortressNet.CMD_REQUEST:
			_id = int(v["fortress"])
			if v["union"]:
				_line("UIIT_MSG_FORT_OFFICIAL_UNIONAPPLY_COMPLETE", "[%s] Your application for defending is completed.", [_name()])
			else:
				_line("UIIT_MSG_FORT_OFFICIAL_WARAPPLY_COMPLETE", "[%s] Your application for occupation is completed.", [_name()])
			_fill_request()
		FortressNet.CMD_UNREQUEST:
			_id = int(v["fortress"])
			if v["union"]:
				_line("UIIT_MSG_FORT_OFFICIAL_UNIONAPPLY_CANCEL", "[%s] The application for defending is cancelled.", [_name()])
			else:
				_line("UIIT_MSG_FORT_OFFICIAL_WARAPPLY_CANCEL", "[%s] The application for occupation is cancelled.", [_name()])
			_fill_request()
		FortressNet.CMD_UPGRADES:
			_id = int(v["fortress"])
			_open_map(v["waits"])
		FortressNet.CMD_REPAIR:
			_line("UIIT_MSG_FORT_BATTLEAIDE_REPAIR_COMPLETE", "[%s] Repair is complete.", [_struct_name(int(v["id"]))])
		FortressNet.CMD_UPGRADE:
			if _just_built(int(v["id"])):
				_line("UIIT_MSG_FORT_BATTLEAIDE_CONSTRUCTION_COMPLETE", "[%s] Construction is complete.", [_struct_name(int(v["id"]))])
			else:
				_line("UIIT_MSG_FORT_BATTLEAIDE_UPGRADE_COMPLETE", "[%s] Upgrade is complete.", [_struct_name(int(v["id"]))])
			_send(FortressNet.CMD_UPGRADES)
		FortressNet.CMD_DISMISS:
			_line("UIIT_MSG_FORT_COMMON_DISMISS_COMPLETE", "Guard/monster are exterminated.")
		FortressNet.CMD_BLESS:
			_line("UIIT_MSG_FORTRESS_BUFF", "You have received the Fortress War Blessing Buff.")
		FortressNet.CMD_CAVE_INFO:
			show_cave(v)
		FortressNet.CMD_CAVE_OPEN:
			_send(FortressNet.CMD_CAVE_INFO)
		FortressNet.CMD_NOTICE_READ:
			_open_notice(String(v["notice"]))
		FortressNet.CMD_NOTICE_WRITE:
			var t := _line("UIIT_MSG_GUILD_INTRODUCE_CHANGE", "About Guild has been updated.")
			world.call("_show_banner", "gm_notice", t)

## The war's start and end, to everybody (READ c:0x895bb0).
func on_period(kind: int) -> void:
	var t := ""
	match kind:
		FortressNet.INFO_WAR_START:
			t = _line("UIIT_MSG_FORT_WAR_BEGIN", "The fortress war has just started.")
		FortressNet.INFO_WAR_END:
			t = _line("UIIT_MSG_FORT_WAR_END", "The fortress war has just ended.")
			_seal.clear()
	if t != "":
		world.call("_show_banner", "gm_notice", t)
	show_war()

## The war's news on the banner and in the system window (READ c:0x895bb0).
func _news(key: String, english: String, args: Array = []) -> void:
	world.call("_show_banner", "gm_notice", _line(key, english, args))

func on_notice(start: bool, minutes: int) -> void:
	if start:
		_news("UIIT_MSG_FORT_WAR_BEFOREBEGIN", "It is [%d] minutes before start of the fortress war.", [minutes])
	else:
		_news("UIIT_MSG_FORT_WAR_BEFOREEND", "It is [%d] minutes before end of the fortress war.", [minutes])

func on_taken(fortress: int, guild: String) -> void:
	_news("UIIT_MSG_FORT_WAR_CONQUER", "[%s] guild occupied [%s].", [guild, _fortress_text(fortress)])

func on_unsealed(fortress: int) -> void:
	_seal[fortress] = SEAL_SECONDS
	_line("UIIT_MSG_FORT_STRUCTURE_STATUS_CANCEL", "All of the seals protecting Fortress Heart is now being removed. You can attack Fortress Heart in a minute.")

## OURS: a full bag gets its own line (the original shows the first for both).
func on_rewarded(ok: bool) -> void:
	if ok:
		_line("UIIT_STT_FORT_REWARD_MESSAGE_MASTER", "Reward item has been given out to you.")
	else:
		_line("UIIT_STT_FORT_REWARD_MESSAGE_MASTER_ERR", "Unable to give reward item, because inventory has no empty space.")

## A structure that broke, told on the fortress's ground.
func on_struct_state(uid: int, state: int) -> void:
	if state & 1 == 0 or not world.call("_in_fortress_war"):
		return
	var called := String(world.call("_structure_title", uid))
	if called != "":
		_news("UIIT_MSG_FORT_STRUCTURE_STATUS_DESTROY", "[%s] is destroyed.", [called])

## A command post broken (READ c:0x896dd1).
func on_camp_fallen(uid: int, guild: String) -> void:
	var called := String(world.call("_structure_title", uid)) if world.call("_in_fortress_war") else ""
	if called != "":
		_news("UIIT_MSG_FORT_CAMP_STATUS_DESTROY", "[%s] of Guild [%s] is destroyed.", [called, guild])

## The ranks' names, which are their buffs' (siegefortressbattlerank.txt names the
## skill).
static var RANKS := ["SN_SKILL_ASSAULTING_SOILDER", "SN_SKILL_ELITE_ASSAULTING_SOILDER", "SN_SKILL_CENTURION",
	"SN_SKILL_ASSAULTING_LEADER", "SN_SKILL_ELITE_IMPERIAL_GUARD", "SN_SKILL_COMBAT_COMMANDER"]

## Seconds until a heart whose guard towers all fell can be struck (READ
## c:0x896b89, by fortress).
const SEAL_SECONDS := 180
var _seal := {}
## And until the attackers may come in again after a capture.
var _entry := {}
var _second := 0.0

## A second of the war on this client (READ c:0x93a450, c:0x7b7580).
func tick_war() -> void:
	for waits: Dictionary in [_entry, _seal]:
		for id: int in waits.keys():
			waits[id] -= 1
			if waits[id] <= 0:
				waits.erase(id)
	show_war(true)
	_sweep_return()

## The longest wait to return (READ c:0xd83088), for the clock over its button.
const RETURN_WAIT := 600.0
var _swept := -1

func _sweep_return() -> void:
	var left := net.return_wait()
	var frame := SkillCooldowns.delay_frame(minf(left / RETURN_WAIT, 1.0))
	if frame == _swept or world.get("_hud_panels") == null:
		return
	_swept = frame
	var pane = _hud().get("action_pane")
	if pane != null:
		pane.sweep_return(frame)
	if world.has_method("_sweep_action_slots"):
		world.call("_sweep_action_slots", HudActionPane.FORT_RETURN, frame, left * 1000)

func on_listed() -> void:
	_entry.clear()
	_seal.clear()
	for id: int in net.waits:
		if int(net.waits[id][0]) > 0:
			_entry[id] = int(net.waits[id][0])
		if int(net.waits[id][1]) > 0:
			_seal[id] = int(net.waits[id][1])
	show_war()

## When a wait is told (READ c:0x7b69a0).
static func seal_told(left: int) -> bool:
	return left > 0 and (left % 60 == 0 or left == 90 or left < 31)

## The two icons at the player's block (READ c:0x7b62c0, c:0x7b69a0): wherever
## a member of a guild with a part in the war is, and on the ground.
func show_war(count := false) -> void:
	var info = world.get("_hud_player_info") if world != null else null
	if info == null:
		return
	var id: int = net.part if net.periods & FortressNet.PERIOD_WAR != 0 else 0
	if id == 0 and world.call("_in_fortress_war"):
		id = _ground()
	if id == 0:
		info.set_battle_rank("", "")
		info.set_fortress("")
		return
	var left := int(_seal.get(id, 0))
	var closed := int(_entry.get(id, 0))
	info.set_fortress(war_tip(id, left, closed))
	if count and seal_told(closed):
		_line("UIIT_MSG_FORT_ETC_ENTER_COUNTDOWN", "It is allowed to enter the fortress after %d seconds.", [closed])
	if count and seal_told(left):
		_line("UIIT_MSG_FORT_ATTACK_FORT_STONE_COUNTDOWN", "It is allowed to attack Fortress Heart after %d seconds.", [left])
	var ranks: Array = _tables().battle_ranks()
	var rank := rank_of(ranks, net.kills)
	if rank == 0:
		info.set_battle_rank("", "")
		return
	info.set_battle_rank(String(ranks[rank - 1]["icon"]), "\n".join([_text(RANKS[rank - 1], RANKS[rank - 1]),
		_fill("UIIT_STT_FORT_PK_NUM_01", "Current PK number: %d", [net.kills]),
		_fill("UIIT_STT_FORT_PK_NUM_02", "Current number subject to PK: %d", [net.deaths])]))

static func rank_of(ranks: Array, kills: int) -> int:
	var rank := 0
	for i in mini(ranks.size(), RANKS.size()):
		if kills >= int(ranks[i]["kills"]):
			rank = i + 1
	return rank

func war_tip(id: int, left: int, closed := 0) -> String:
	var tip := "%s : %s\n%s : %s" % [_text("UIIT_STT_FORT_OFFICAL_FORTRESSNAME", "Fortress name"), _fortress_text(id),
		_text("UIIT_STT_FORT_OFFICAL_OCCUPYGUILD", "Occupying guild"), String((net.rows.get(id, {}) as Dictionary).get("guild", ""))]
	if closed > 0:
		tip += "\n%s : %s" % [_text("UIIT_STT_FORT_ETC_ENTER_COUNTDOWN", "Period available of entering the fortress"), _wait_text(closed)]
	if left > 0:
		tip += "\n%s : %s" % [_text("UIIT_STT_FORT_ETC_ATTACK_FORT_STONE_COUNTDOWN", "Period available of attacking the heart"), _wait_text(left)]
	return tip

func _wait_text(left: int) -> String:
	var time := "%d%s" % [left % 60, _text("PARAM_SECOND", "Second(s)")]
	return time if left < 60 else "%d%s %s" % [left / 60, _text("PARAM_MINUTE", "Minute(s)"), time]

func on_ranked(who: String, rank: int) -> void:
	if rank < 1 or rank > RANKS.size():
		return
	var key := String(RANKS[rank - 1])
	_line("UIIT_MSG_FORT_BATTLERANK_GRANT", "[%s] acquired position [%s].",
		[who if who != "" else NetClient.current_character_name, _text(key, key)])

func _open_business(v: Dictionary) -> void:
	if business_window != null and is_instance_valid(business_window):
		business_window.queue_free()
	var w := FortressBusinessWindow.new()
	if not w.build_business(_hud().get("_builder"), _text("UIIT_PAG_FORT_MANAGER_WAR", "Fortress war")):
		w.free()
		return
	w.show_state(v["last"], v["next"], v["attacked"])
	_show(w)
	w.centre_on(_hud().get_viewport_rect().size)
	business_window = w

func _open_request(v: Dictionary) -> void:
	if request_window != null and is_instance_valid(request_window):
		request_window.queue_free()
	var w := FortressRequestWindow.new()
	if not w.build_request(_hud().get("_builder"), _text("UIIT_PAG_FORT_OFFICIAL_WARAPPLY", "Fortress war")):
		w.free()
		return
	w.show_dates(v["war_start"], v["war_end"], v["request_start"], v["request_end"])
	w.asked.connect(ask_request)
	w.visibility_changed.connect(func() -> void:
		if not w.visible:
			_drop_question())
	_show(w)
	w.centre_on(_hud().get_viewport_rect().size)
	request_window = w
	_fill_request()

func _fill_request() -> void:
	if request_window == null or not is_instance_valid(request_window):
		return
	var rows := []
	for id: int in FortressNet.OFFICIALS.get(_official, []):
		var guild := String((net.rows.get(id, {}) as Dictionary).get("guild", ""))
		var key := FortressNet.name_strid(id)
		rows.append({"id": id, "name": _text(key, key), "guild": guild,
			"state": FortressRequestWindow.state_of(id, net.request, guild != "" and NetClient.guild_data.union.is_allied(guild))})
	request_window.show_rows(rows)

## Each button asks first (READ c:0x7632f0).
func ask_request(id: int, state: int) -> void:
	_id = id
	var R := FortressRequestWindow
	var q := ""
	match state:
		R.ATTACK:
			q = _fill("UIIT_MSG_FORT_OFFICIAL_WARAPPLY_WINDOW", "[%s] Do you want to apply for occupation?\n[%d]gold is demanded for application.",
				[_name(), int(REQUEST_FEE.get(id, 0))])
		R.DEFEND:
			q = _fill("UIIT_MSG_FORT_OFFICIAL_UNIONAPPLY_WINDOW", "[%s] Do you want to apply for defending?", [_name()])
		R.CANCEL_ATTACK:
			q = _fill("UIIT_MSG_FORT_OFFICIAL_WARAPPLY_CANCEL_WINDOW", "[%s] Do you want to cancel the application for occupation?\nThe application charge is not reimbursed.", [_name()])
		_:
			q = _fill("UIIT_MSG_FORT_OFFICIAL_UNIONAPPLY_CANCEL_WINDOW", "[%s] Do you want to cancel the application for defending?", [_name()])
	_ask(q, func() -> void:
		_send(FortressNet.CMD_REQUEST if state in [R.ATTACK, R.DEFEND] else FortressNet.CMD_UNREQUEST,
			PackedByteArray([1 if state in [R.DEFEND, R.CANCEL_DEFEND] else 0])))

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

## A fortress's structures as they are: each with its row, its place on the map
## and what it can become.
func on_structs(fortress: int, list: Array) -> void:
	var sw: Object = world.call("_structure_world")
	var places: Dictionary = sw.siege_places()
	_structs = []
	for s: Dictionary in list:
		var row: Dictionary = sw.siege_details(int(s["ref"]))
		if row.is_empty() or not places.has(s["id"]):
			continue
		s = s.duplicate()
		s.merge(row)
		s["title"] = _text(row["name"], row["code"])
		s["at"] = places[s["id"]]
		s["next"] = sw.siege_upgrades().get(row["code"], [])
		s["next_level"] = sw.siege_level(s["next"][0]) if not (s["next"] as Array).is_empty() else 0
		_structs.append(s)
	_keep_for_map(fortress, _structs)
	if map_window != null and is_instance_valid(map_window) and map_window.fortress == fortress:
		map_window.show_structs(_structs)

## Round 1161: fortress -> its structures as last told, for the world map.
var _map_lists := {}

## One that lost health since the list before is under attack (READ c:0x897657
## keeps the old health, c:0x624e4c compares).
func _keep_for_map(fortress: int, list: Array) -> void:
	var before := {}
	for s: Dictionary in _map_lists.get(fortress, []):
		before[s["id"]] = s["hp"]
	var out := []
	for s: Dictionary in list:
		s = s.duplicate()
		var hp := int(s["hp"])
		s["hurt"] = hp > 0 and hp < int(before.get(s["id"], 0)) and hp < int(s["max_hp"])
		out.append(s)
	_map_lists[fortress] = out

const MAP_WORLDS := {1001: "INS_FORT_JA", 1002: "INS_FORT_BJ", 1003: "INS_FORT_HT"}

## The rows of FortressMapIcons for a fortress's page. READ c:0x6205b0: every
## barricade's place has its fence, a structure needs the server's list;
## c:0x624a50: which barricades stand is for the holder's side.
func map_rows(link: int) -> Array:
	var id := int(MAP_FORTRESS.get(link, 0))
	if id == 0:
		return []
	var sw: Object = world.call("_structure_world")
	var zones: Dictionary = sw.siege_zones()
	var places: Dictionary = sw.siege_places()
	var guild := String((NetClient.fortress.rows.get(id, {}) as Dictionary).get("guild", ""))
	var ours := _own_guild(_holder(id)) or (guild != "" and NetClient.guild_data.union.is_allied(guild))
	var known := {}
	var out := []
	for s: Dictionary in _map_lists.get(id, []):
		known[s["id"]] = s
		var kind := String((zones.get(s["id"], [""]) as Array)[0])
		if kind == "BARRICADE" or String(s["icon"]) in ["", "xxx"]:
			continue
		var row := s.duplicate()
		row["tip"] = _map_words(s, kind == "HEADQUARTERS", ours)
		out.append(row)
	for zone: int in zones:
		if zones[zone][0] != "BARRICADE" or zones[zone][1] != MAP_WORLDS[link] or not places.has(zone):
			continue
		var s: Dictionary = known.get(zone, {})
		out.append({"id": zone, "at": places[zone], "fence": ours and int(s.get("hp", 0)) > 0,
			"tip": "" if s.is_empty() else String(s["title"]) if not ours else "\n".join(FortressMapWindow.state_lines(s, _text))})
	return out

## The help over a structure (READ c:0x613260): the holder's side reads how it
## is; the others its name, and a guild how its own camp is.
func _map_words(s: Dictionary, camp: bool, ours: bool) -> String:
	if ours and not camp:
		return "\n".join(FortressMapWindow.state_lines(s, _text))
	var out := PackedStringArray([s["title"]])
	if not ours and camp and int(s["hp"]) > 0 and NetClient.guild_data.in_guild and String(s.get("guild", "")) == NetClient.guild_data.guild_name:
		out.append_array(["", "%s : %s" % [_text("UIIT_STT_FORT_HEADQUARTERS_GUILD", "Guild"), s["guild"]],
			"%s : %d" % [_text("UIIT_STT_FORT_BATTLEAIDE_DEFENSE", "Defense power"), s["defence"]],
			"%s : %d/%d" % [_text("PARAM_DUR", "Durability"), s["hp"], s["max_hp"]]])
	return "\n".join(out)

## Whether structure `id` stood empty before the server's answer (READ
## c:0x8798b8: a defensive position's first level is a construction).
func _just_built(id: int) -> bool:
	for s in _structs:
		if s["id"] == id:
			return FortressMapWindow.allowed(s)[0]
	return false

func _struct_name(id: int) -> String:
	for s in _structs:
		if s["id"] == id:
			return s["title"]
	return ""

func _open_map(waits: Dictionary) -> void:
	if map_window != null and is_instance_valid(map_window) and map_window.visible and map_window.fortress == _id:
		map_window.show_waits(waits)
		return
	if map_window != null and is_instance_valid(map_window):
		map_window.queue_free()
	var w := FortressMapWindow.new()
	if not w.build_map(_hud().get("_builder"), _text("UIIT_PAG_FORT_BATTLEAIDE_STRUCTURE", "Combat assistant - Structure management"),
			_id, FortressNet.name_strid(_id)):
		w.free()
		return
	w.show_structs(_structs)
	w.show_waits(waits)
	w.repair_asked.connect(func(id: int, name_: String, gold: int) -> void:
		_ask(_fill("UIIT_MSG_FORT_BATTLEAIDE_REPAIR_WINDOW_IMPROVE", "Do you want to repair [%s]?<br>[%s] gold is demanded for repair.",
			[name_, FortressMapWindow.commas(gold)]), func() -> void: _send(FortressNet.CMD_REPAIR, _struct_bytes(id, 4))))
	w.upgrade_asked.connect(func(id: int, name_: String, gold: int, gp: int, kind: int, build: bool) -> void:
		_ask(_fill("UIIT_MSG_FORT_BATTLEAIDE_%s_WINDOW_IMPROVE" % ("CONSTRUCTION" if build else "UPGRADE"),
			"Do you want to upgrade [%s]?<br>[%s] gold and [%d] GP are demanded for upgrade.",
			[name_, FortressMapWindow.commas(gold), gp]), func() -> void: _send(FortressNet.CMD_UPGRADE, _struct_bytes(id, 1, kind))))
	w.visibility_changed.connect(func() -> void:
		if not w.visible:
			_drop_question())
	_show(w)
	w.centre_on(_hud().get_viewport_rect().size)
	map_window = w

## {u32 structure} and `more` bytes, the first being `value`.
static func _struct_bytes(id: int, more: int, value: int = 0) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(4 + more)
	b.encode_u32(0, id)
	if more > 0:
		b[4] = value
	return b

## The blacksmith's window and the trainer's ("The blacksmith").
func _on_forge(cmd: int, v: Dictionary) -> void:
	var trainer := cmd > FortressNet.CMD_FORGE_COLLECT
	var base := cmd - FortressNet.CMD_TRAINER if trainer else cmd
	_id = int(v["fortress"])
	_trainer = trainer
	var called := _item_title(int(v["item"])) if v.has("item") else ""
	match base:
		FortressNet.CMD_FORGE_INFO, FortressNet.CMD_FORGE_ORDER:
			_open_forge(v if v.has("item") else {})
		FortressNet.CMD_FORGE_CANCEL:
			_line("UIIT_MSG_FORT_SMITH_PRODUCT_FAIL", "Production of [%s] is cancelled.", [called])
			_open_forge({})
		FortressNet.CMD_FORGE_COLLECT:
			_line("UIIT_MSG_FORT_SMITH_PRODUCT_COMPLETE", "Production of [%s] is completed.", [called])
			# A stack at a time: what is left is asked for.
			_send_forge(FortressNet.CMD_FORGE_INFO)

func _send_forge(cmd: int, extra: PackedByteArray = PackedByteArray()) -> void:
	_send(cmd + (FortressNet.CMD_TRAINER if _trainer else 0), extra)

func _open_forge(order: Dictionary) -> void:
	var key := "FortressForge:%d:%s" % [_id, _trainer]
	if forge_window != null and is_instance_valid(forge_window) and forge_window.visible and forge_window.get_meta("of", "") == key:
		forge_window.show_order(order)
		return
	if forge_window != null and is_instance_valid(forge_window):
		forge_window.queue_free()
	var w := FortressForgeWindow.new()
	var title := _text("UIIT_STT_FORT_ETC_TRAINING", "Training") if _trainer else _text("SN_FORTRESS_SMITH_PRODUCT", "Producing items")
	if not w.build_forge(_hud().get("_builder"), title,
			_text("SN_TAB_VEHICLE", "Vehicle") if _trainer else _text("UIIT_STT_FORT_ETC_SIEGEWEAPON", "Siege weapon")):
		w.free()
		return
	w.set_meta("of", key)
	w.item_help = func(icon: Control, item: int) -> void: _hud().call("_set_item_tip", icon, item)
	w.show_items(_made_here())
	w.set_may(_may_forge())
	w.show_order(order)
	w.make_asked.connect(_ask_make)
	w.cancel_asked.connect(func(item: int) -> void:
		_ask(_fill("UIIT_MSG_FORT_SMITH_PRODUCT_CANCEL_WINDOW", "Do you want to cancel production of [%s]?", [_item_title(item)]),
			func() -> void: _send_forge(FortressNet.CMD_FORGE_CANCEL, _struct_bytes(item, 0))))
	w.collect_asked.connect(func(item: int, count: int) -> void:
		_send_forge(FortressNet.CMD_FORGE_COLLECT, _item_bytes(item, count)))
	w.time_up.connect(func() -> void: _send_forge(FortressNet.CMD_FORGE_INFO))
	w.visibility_changed.connect(func() -> void:
		if not w.visible:
			_drop_question())
	_show(w)
	w.centre_on(_hud().get_viewport_rect().size)
	forge_window = w

func _admin_post() -> int:
	return FortressNet.TRAINER_ADMIN if _trainer else FortressNet.PRODUCER

## [the maker's administrator is in the guild, and is this player].
func _admin() -> Array:
	var there := false
	for m in NetClient.guild_data.members:
		if m.siege_authority == _admin_post():
			there = true
			if m.member_name == NetClient.guild_data.own_name:
				return [true, true]
	return [there, false]

func _may_forge() -> bool:
	return _is_master() or (net.own == _id and _admin()[1])

## What this NPC makes here, as the window takes it.
func _made_here() -> Array:
	var rate := ADMIN_RATE if _admin()[0] else 1.0
	var out := []
	for r: Dictionary in world.call("_structure_world").forge_items(_id):
		var row: Object = _hud().call("item_row", r["id"])
		if row == null or FortressNet.trained(Array(row.type_ids)) != _trainer:
			continue
		out.append({"id": r["id"], "title": _item_title(r["id"]), "icon": _hud().call("item_icon_path", r["id"]), "stack": row.max_stack,
			"gold": r["gold"] * rate, "gp": r["gp"] * rate, "seconds": r["minutes"] * 60 * rate})
	return out

func _item_title(item: int) -> String:
	return String(_hud().call("item_name", item))

## {u32 item, u16 count}.
static func _item_bytes(item: int, count: int) -> PackedByteArray:
	var b := _struct_bytes(item, 2)
	b.encode_u16(4, count)
	return b

## How many, and OURS: what they take, which the original's box does not say.
func _ask_make(item: int) -> void:
	var it := {}
	for r in _made_here():
		if r["id"] == item:
			it = r
	if it.is_empty():
		return
	_drop_question()
	var box := FortressMakeBox.new()
	if not box.build_make(_hud().get("_builder"), _fill("UIIT_MSG_FORT_SMITH_PRODUCT_WINDOW", "Do you want to produce [%s]?", [it["title"]]), it):
		box.free()
		return
	_question = box
	box.name = "FortressConfirm"
	box.counted.connect(func(count: int) -> void: _send_forge(FortressNet.CMD_FORGE_ORDER, _item_bytes(item, count)))
	_show(box)
	box.centre_on(_hud().get_viewport_rect().size)

func _open_notice(words: String) -> void:
	if notice_window != null and is_instance_valid(notice_window):
		notice_window.queue_free()
	var w := FortressNoticeWindow.new()
	if not w.build_notice(_hud().get("_builder"), _id, words, _is_master()):
		w.free()
		return
	w.submitted.connect(_write_notice)
	_show(w)
	w.position = ((_hud().get_viewport_rect().size - w.size) / 2.0).round()
	notice_window = w

## Round 1185, READ c:0x5b73ac: a notice with a blocked chat word is not sent.
func _write_notice(words: String) -> void:
	if world.has_method("_chat_words_ok") and not world.call("_chat_words_ok", words):
		_line(HudChat.FILTER_KEY, HudChat.FILTER_FALLBACK)
		return
	_send(FortressNet.CMD_NOTICE_WRITE, FortressNet.text_bytes(words))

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

func _ask(question: String, on_yes: Callable, on_no := Callable()) -> void:
	_drop_question()
	var box := PartyMatchConfirm.new()
	if not box.build_formatted(_hud().get("_builder"), question.replace("\n", "<br>")):
		box.free()
		return
	_question = box
	box.name = "FortressConfirm"
	box.confirmed.connect(on_yes)
	if on_no.is_valid():
		box.declined.connect(on_no)
	_show(box)
	box.centre_on(_hud().get_viewport_rect().size)

## Why a return to the fortress was refused (READ c:0x7bb197).
static var RETURN_TEXTS := {0x7c06: ["UIIT_MSG_FORT_PORTALSTONE_FAIL_02", "Cannot return to the fortress wearing the uniform indicating your job."],
	0x7c07: ["UIIT_MSG_FORT_PORTALSTONE_FAIL_03", "Cannot return to the fortress if there is no occupied fortress."],
	0x7c08: ["UIIT_MSG_FORT_PORTALSTONE_FAIL_01", "Cannot to return to the fortress yet."],
	0x7c09: ["UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06", "The behavior is not allowed."]}

func on_return_refused(code: int) -> void:
	if RETURN_TEXTS.has(code):
		_line(RETURN_TEXTS[code][0], RETURN_TEXTS[code][1])

## The action window's "Return to fortress" (READ c:0x7941a0).
func return_home() -> String:
	var net: FortressNet = NetClient.fortress
	if net.own == 0:
		on_return_refused(0x7c07)
		return "no fortress held"
	if net.return_wait() > 0:
		on_return_refused(0x7c08)
		return "wait %d s" % net.return_wait()
	var b := PackedByteArray()
	b.resize(4)
	b.encode_u32(0, net.own)
	if send.is_valid():
		send.call(b)
	else:
		NetClient.call("_send", FortressNet.OP_RETURN, b)
	return "asked for fortress %d" % net.own

## Its wait, under its name in the action window (READ c:0x66ef34).
func return_wait_line() -> String:
	var left: int = NetClient.fortress.return_wait()
	if left == 0:
		return ""
	return "%s: %s" % [_text("UIIT_STT_ITEM_FORMAT_COOLTIME", "Reuse time"),
		_fill("UIIT_STT_FORT_PORTALACTION_REMAINTIME", "%d minute %d second", [left / 60, left % 60])]

## The fortress of a world map sign's map, and the smaller ones
## (siegefortress.txt column 7).
static var MAP_FORTRESS := {1001: 1, 1002: 6, 1003: 3}
static var SMALL := [6]

## The help over its sign (READ c:0x6133a7): the name and size, who holds it,
## the guild's master and its words.
func map_tip(link: int) -> String:
	var id := int(MAP_FORTRESS.get(link, 0))
	if id == 0:
		return ""
	var row: Dictionary = NetClient.fortress.rows.get(id, {})
	var guild := String(row.get("guild", ""))
	var out := PackedStringArray(["%s(%s)" % [_fortress_text(id), _text("UIIT_STT_FORT_SCALE_SMALL", "Small") if SMALL.has(id)
		else _text("UIIT_STT_FORT_SCALE_BIG", "Large")]])
	out.append("%s : %s" % [_text("UIIT_STT_FORT_OFFICAL_OCCUPYGUILD", "Occupying guild"), guild if guild != "" else _text("UIIT_STT_NONE", "None")])
	if guild != "":
		out.append(_fill("UIIT_STT_MAP_FORTRESS_GUILD_MASTER", "Guild master : %s", [String(row.get("master", ""))]))
		if String(row.get("notice", "")) != "":
			out.append(String(row["notice"]))
	return "\n".join(out)

## The end of a fortress map's title (READ c:0x61312c).
func map_holder(link: int) -> String:
	var guild := String((NetClient.fortress.rows.get(int(MAP_FORTRESS.get(link, 0)), {}) as Dictionary).get("guild", ""))
	return "%s - %s" % [_text("UIIT_STT_FORT_OFFICAL_OCCUPYGUILD", "Occupying guild"), guild if guild != "" else _text("UIIT_STT_NONE", "None")]

func _name() -> String:
	return _fortress_text(_id)

func _fortress_text(id: int) -> String:
	var key := FortressNet.name_strid(id)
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
