extends SceneTree

## Round 910 (OURS): the bot bridge (docs/protocol/bot_bridge.md) -- its
## messages and token, the request decoders against the client's encoders,
## the attach and each verdict over a real loopback connection, every entry
## of the request table carried out through a stand-in world and NetClient,
## the refusals, the rate limit, the tap on NetClient's dispatch (held frames
## and qa_receive included) and the setting's off-means-off.
##
##   godot --headless --path client --script res://scripts/bot/bot_bridge_test.gd

const P := preload("res://scripts/bot/bot_bridge_proto.gd")
const NAME := "Asha"
const TOKEN_FILE := "user://r910_bridge_test.token"

var _failures := 0
var _now := 100000

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok   ", msg)
	else:
		_failures += 1
		print("FAIL ", msg)

var _ran := false

## The tests run in the first frame, not in _initialize: the label and the
## world lookup need the tree.
func _process(_delta: float) -> bool:
	if _ran:
		return false
	_ran = true
	_run()
	return false

func _run() -> void:
	_test_proto()
	_test_decoders()
	_test_chat_line()
	_test_attach()
	_test_requests()
	_test_tap()
	_test_repeated_spawn()
	_test_setting()
	DirAccess.remove_absolute(ProjectSettings.globalize_path(TOKEN_FILE))
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

# --- stand-ins ------------------------------------------------------------------

class FakeNet:
	extends Node
	var calls: Array = []
	var sent: Array = []
	var current_character_name := "Asha"
	var own_character_id := 4242
	var current_zone := "field"
	var view_frame := "97/168"
	var _spawn_frame := Vector2i(97, 168)
	var _spawn_dungeon := -1
	var user_guilds := {}
	var party := PartyState.new()
	var bot_bridge: Node = null
	var online := true
	var handlers := {}
	func is_connected_to_server() -> bool:
		return online
	func _send(op: int, data: PackedByteArray = PackedByteArray()) -> void:
		sent.append([op, data])
	func send_ping(t: int) -> void:
		_send(ActionNet.OP_PING, ActionNet.encode_ping(t))
	func register_handler(op: int, h: Callable) -> void:
		handlers[op] = h
	func wire_y(y: float) -> float:
		return y + 100.0
	func scene_y(y: float) -> float:
		return y - 100.0
	func shop_buy(n, i, q) -> void: calls.append(["shop_buy", n, i, q])
	func sell_item_retail(s, c, n) -> void: calls.append(["sell", s, c, n])
	func deposit_retail(s, d, n) -> void: calls.append(["deposit", s, d, n])
	func repair(n, s) -> void: calls.append(["repair", n, s])
	func teleport_use(g, d) -> void: calls.append(["teleport", g, d])
	func withdraw_from_storage(n, s, q) -> void: calls.append(["withdraw", n, s, q])
	func party_invite(i) -> void: calls.append(["party_invite", i])
	func party_leave() -> void: calls.append(["party_leave"])
	func party_kick(i) -> void: calls.append(["party_kick", i])
	func send_cos_attack(u, t) -> void: calls.append(["cos_attack", u, t])
	func send_cos_pick(u, t) -> void: calls.append(["cos_pick", u, t])
	func send_cos_follow(u) -> void: calls.append(["cos_follow", u])
	func send_cos_unsummon(u) -> void: calls.append(["cos_unsummon", u])
	func learn_skill(n, s) -> void: calls.append(["learn_skill", n, s])
	func list_monsters() -> void: calls.append(["list_monsters"])
	func list_ground_items() -> void: calls.append(["list_ground"])
	func character_stats(n) -> void: calls.append(["stats", n])
	func list_inventory(n) -> void: calls.append(["bag", n])
	func list_equipment(n) -> void: calls.append(["worn", n])
	func list_skills(n) -> void: calls.append(["skills", n])
	func skill_state(n) -> void: calls.append(["skill_state", n])
	func berserk(n) -> void: calls.append(["berserk", n])

class FakeHud:
	extends Node
	var calls: Array = []
	var known := {}
	var reach := {}
	var use_answer := ""
	func is_skill_known(s: int) -> bool:
		return known.has(s)
	func skill_reach(s: int) -> Dictionary:
		return reach.get(s, {})
	func close_party_invitation() -> void:
		calls.append(["close_invitation"])
	func use_bag_slot_plain(slot: int) -> String:
		calls.append(["use", slot])
		return use_answer
	func use_bag_slot_on_pet(slot: int, target: int) -> String:
		calls.append(["use_on_pet", slot, target])
		return use_answer

class FakeGround:
	extends RefCounted
	var at := {}
	func position_of(id: int) -> Vector3:
		return at.get(id, Vector3.INF)

class FakeInfo:
	extends RefCounted
	var hp_now := 180
	var hp_max := 200
	var orbs := -1
	func hwan_known() -> bool:
		return orbs >= 0
	func hwan_ready() -> bool:
		return orbs >= 5
	func hwan_charges() -> int:
		return maxi(orbs, 0)

class FakeWorld:
	extends Node
	var calls: Array = []
	## Round 935: the banners raised, [kind, text].
	var banners: Array = []
	func _show_banner(kind: String, text: String) -> void:
		banners.append([kind, text])
	var player := CharacterBody3D.new()
	var _player_dead := false
	var _teleport_request_pending := false
	var _has_move_target := false
	var _move_heading_run := false
	var _pending_pickup_id := -1
	var _last_attack_target := -1
	var _selected_character := -1
	var _monster_snapshots := {}
	var _other_bodies := {}
	var _hud_panels = null
	var _ground_items = null
	var _loading_screen = null
	var _ready_report := ArrivalGuard.ReadyReport.new()
	var _hud_player_info = null
	var _last_enter_world_hp := 0
	var _last_enter_world_max_hp := 0
	var gait_speed := 0.0
	func _gait_speed() -> float:
		return gait_speed
	func _own_walk_speed() -> float:
		return 16.0
	var walk_answer := "walk"
	var cooldown := 0
	var at_cursor := false
	func _issue_walk(p: Vector3) -> String:
		calls.append(["walk", p])
		return walk_answer
	func _terrain_height_at(_p: Vector3) -> float:
		return 7.0
	func _walkable_point(p: Vector3) -> Vector3:
		return p
	## The surfaces at a point, as heights; none: no region covers it.
	var surfaces := PackedFloat32Array()
	func _walkable_point_near(p: Vector3) -> Vector3:
		var best := NAN
		for h in surfaces:
			if is_nan(best) or absf(h - p.y) < absf(best - p.y):
				best = h
		return Vector3.INF if is_nan(best) else Vector3(p.x, best, p.z)
	func _drop_pending_attack() -> void: calls.append(["drop_attack"])
	func _stop_own_walk() -> void:
		_has_move_target = false
		calls.append(["stop_walk"])
	func _send_stop() -> void: calls.append(["send_stop"])
	func _show_target(id: int) -> void: calls.append(["show_target", id])
	func _ring_on_monster(id: int) -> void: calls.append(["ring", id])
	func _attack_monster(id: int, _s: int = 0, _c: String = "") -> void: calls.append(["attack", id])
	func _skill_cooldown_left(_s: int) -> int:
		return cooldown
	func _skill_casts_at_cursor(_s: int) -> bool:
		return at_cursor
	func _cast_skill(s: int, _c: String) -> void: calls.append(["cast", s, _last_attack_target, _selected_character])
	func _own_id() -> int:
		return 4242
	func _select_character(id: int, _n: String) -> void:
		_selected_character = id
		_last_attack_target = -1
	func _pick_up_ground_item(id: int) -> void: calls.append(["pick_up", id])
	func _on_party_answer_requested(a: bool) -> void: calls.append(["party_answer", a])
	func _on_resurrect_answered(a: bool) -> void: calls.append(["resurrect_answer", a])
	func _on_revive_requested(o: int = 1) -> void: calls.append(["revive", o])
	func _send_chat(t: String) -> void: calls.append(["chat", t])
	func _on_party_create_requested(t: int) -> void: calls.append(["party_create", t])
	var npc_answer := ""
	func bot_open_npc(uid: int, id: int) -> String:
		calls.append(["open_npc", uid, id])
		return npc_answer
	func bot_leave_npc(uid: int = 0) -> String:
		calls.append(["leave_npc", uid])
		return ""

## The program's end of a connection.
class Prog:
	extends RefCounted
	var peer := StreamPeerTCP.new()
	var reader := PacketReader.new()
	var got: Array = []
	func send(op: int, data: PackedByteArray = PackedByteArray()) -> void:
		peer.put_data(Packet.new(op, data).encode())
	func read() -> void:
		peer.poll()
		if peer.get_status() != StreamPeerTCP.STATUS_CONNECTED:
			return
		while true:
			var p := reader.poll(peer)
			if p == null:
				return
			got.append(p)
	func closed() -> bool:
		peer.poll()
		return peer.get_status() != StreamPeerTCP.STATUS_CONNECTED
	func take(op: int) -> Array:
		var out: Array = []
		var rest: Array = []
		for p in got:
			if p.opcode == op:
				out.append(p)
			else:
				rest.append(p)
		got = rest
		return out

var _net: FakeNet
var _world: FakeWorld
var _hud: FakeHud
var _bridge: BotBridge

func _setup() -> void:
	_net = FakeNet.new()
	_world = FakeWorld.new()
	_hud = FakeHud.new()
	_world._hud_panels = _hud
	_world._ground_items = FakeGround.new()
	_world._hud_player_info = FakeInfo.new()
	_world.player.position = Vector3(10.0, 3.0, -20.0)
	_world.player.rotation.y = 0.5
	_bridge = BotBridge.new()
	_bridge.net = _net
	_bridge.world_override = _world
	_bridge.token_path = TOKEN_FILE
	var started := false
	for port in range(25911, 25931):
		_bridge.port = port
		if _bridge.start():
			started = true
			break
	_check(started, "the bridge listens on a loopback port")
	root.add_child(_bridge)
	_bridge.set_process(false)

func _teardown() -> void:
	_bridge.shut_down("the test is over")
	_world.player.free()
	_world.free()
	_hud.free()
	_net.free()

func _pump(progs: Array, rounds: int = 25) -> void:
	for i in rounds:
		_bridge.poll(_now)
		for g in progs:
			g.read()
		OS.delay_msec(1)

func _dial() -> Prog:
	var g := Prog.new()
	g.peer.connect_to_host(P.HOST, _bridge.port)
	for i in 200:
		g.peer.poll()
		if g.peer.get_status() == StreamPeerTCP.STATUS_CONNECTED:
			break
		OS.delay_msec(1)
	# As the doc tells a program to: small requests are not held back.
	g.peer.set_no_delay(true)
	return g

func _token() -> String:
	return P.read_token(TOKEN_FILE)

## A program attached and accepted by the server; the handshake's frames are
## taken off both sides.
func _attach() -> Prog:
	var g := _dial()
	g.send(P.OP_ATTACH, P.encode_attach(_token()))
	_pump([g])
	_bridge.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_pump([g])
	g.got.clear()
	_net.sent.clear()
	return g

func _verdict(g: Prog) -> Dictionary:
	var a := g.take(P.OP_ATTACHED)
	return P.decode_attached(a[0].data) if a.size() == 1 else {}

func _refusals(g: Prog) -> Array:
	var out: Array = []
	for p in g.take(P.OP_REFUSED):
		out.append(P.decode_refused(p.data))
	return out

# --- the messages and the token ---------------------------------------------------

func _test_proto() -> void:
	var token := ""
	for i in 32:
		token += "%02x" % i
	_check(P.proof(token).hex_encode() == "bef8992b646be958100c7de48167a1821e5199d816c73ea1aba0b8c97b9ab89a",
		"the proof is SHA-256 of the domain and the token's 64 characters (the doc's vector)")
	_check(P.same_proof(P.proof(token), P.proof(token)) and not P.same_proof(P.proof(token), P.proof("0".repeat(64)))
		and not P.same_proof(P.proof(token), PackedByteArray([1, 2])), "two proofs are the same only when every byte is")
	var a := P.encode_attach(token)
	_check(a.size() == 34 and a[0] == 1 and a[1] == 2 and a.slice(2) == P.proof(token), "ATTACH is version 1, kind 2 and the 32 bytes")
	_check(P.decode_attach(a) == {"version": 1, "kind": 2, "proof": P.proof(token)} and P.decode_attach(a.slice(1)).is_empty(), "ATTACH reads back; another size does not")
	_check(P.encode_attached(4, 2) == PackedByteArray([1, 4, 2]) and P.decode_attached(PackedByteArray([1, 4, 2])) == {"version": 1, "verdict": 4, "detail": 2},
		"ATTACHED is three bytes: version, verdict, detail")
	var arr := P.encode_arrival(NAME, 4242, "field", "97/168", Vector3(1.5, -2.5, 3.25), 1.25, 180, 200, true)
	var want := PackedByteArray([4, 0, 0x41, 0x73, 0x68, 0x61, 0x92, 0x10, 0, 0, 5, 0, 0x66, 0x69, 0x65, 0x6c, 0x64,
		6, 0, 0x39, 0x37, 0x2f, 0x31, 0x36, 0x38,
		0, 0, 0xc0, 0x3f, 0, 0, 0x20, 0xc0, 0, 0, 0x50, 0x40, 0, 0, 0xa0, 0x3f, 180, 0, 0, 0, 200, 0, 0, 0, 1])
	_check(arr == want, "ARRIVAL byte for byte: name, u32 id, zone, frame, f32 x y z, f32 heading, i32 hp, i32 max hp, u8 server knows")
	var back := P.decode_arrival(arr)
	_check(back.get("name") == NAME and back.get("character_id") == 4242 and back.get("zone") == "field" and back.get("frame") == "97/168"
		and back.get("x") == 1.5 and back.get("y") == -2.5 and back.get("z") == 3.25 and back.get("heading") == 1.25
		and back.get("hp") == 180 and back.get("max_hp") == 200 and back.get("server_knows") == true, "ARRIVAL reads back")
	_check(P.decode_arrival(arr.slice(0, arr.size() - 1)).is_empty(), "a cut ARRIVAL does not read")
	_check(P.encode_refused(0x7074, 1) == PackedByteArray([0x74, 0x70, 1]) and P.encode_refused(0x7021, 3, "no") == PackedByteArray([0x21, 0x70, 3, 2, 0, 0x6e, 0x6f]),
		"REFUSED is the opcode and the reason, and the words only for reason 3")
	_check(P.decode_refused(P.encode_refused(0x7021, 3, "too fast")) == {"opcode": 0x7021, "reason": 3, "detail": "too fast"}
		and P.decode_refused(P.encode_refused(0x60, 2)) == {"opcode": 0x60, "reason": 2, "detail": ""}, "REFUSED reads back")
	_check(P.encode_bot_hello(true) == PackedByteArray([1, 2, 1]) and P.encode_bot_hello(false) == PackedByteArray([1, 2, 0]), "the bot hello is version 1, kind 2 and the state")
	_check(P.decode_bot_answer(PackedByteArray([1, 2, 3])) == {"verdict": 2, "policy": 3} and P.decode_bot_answer(PackedByteArray([2, 1, 1])).is_empty(), "the server's answer reads; another version does not")
	# The token file.
	DirAccess.remove_absolute(ProjectSettings.globalize_path(TOKEN_FILE))
	_check(P.read_token(TOKEN_FILE) == "", "no file, no token")
	var made := P.ensure_token(TOKEN_FILE)
	_check(P.is_token(made) and FileAccess.get_file_as_string(TOKEN_FILE) == made + "\n", "the token is made as 64 lower-case hex characters and a newline")
	_check(P.ensure_token(TOKEN_FILE) == made, "a token that is there is kept")
	_check(not P.is_token(made.to_upper().substr(0, 63) + "G") and not P.is_token("abc"), "anything else is not a token")
	_check(P.OP_ATTACH == 0x0018 and P.OP_ATTACHED == 0x0019 and P.OP_ARRIVAL == 0x001A and P.OP_REFUSED == 0x001B and P.OP_DETACH == 0x001C, "the bridge's opcodes are the doc's")

# --- the decoders against the encoders ---------------------------------------------

func _test_decoders() -> void:
	var d := DestMoveNet.decode_request(DestMoveNet.encode_destination(0x61a8, 1002.0, -3.0, 1060.0))
	_check(d == {"kind": 1, "dungeon": false, "region": 0x61a8, "x": 1002, "y": -3, "z": 1060}, "0x7021's destination reads back")
	d = DestMoveNet.decode_request(DestMoveNet.encode_dungeon_destination(0x8001, 70000.0, -5.0, -90000.0))
	_check(d == {"kind": 1, "dungeon": true, "region": 1, "x": 70000, "y": -5, "z": -90000}, "0x7021's dungeon destination reads back")
	_check(DestMoveNet.decode_request(DestMoveNet.encode_heading(1, 0x4000)) == {"kind": 0, "command": 1, "angle": 0x4000}, "0x7021's heading form reads back")
	_check(DestMoveNet.decode_request(PackedByteArray([1, 0xa8, 0x61, 0, 0])).is_empty() and DestMoveNet.decode_request(PackedByteArray()).is_empty(), "a cut 0x7021 does not read")
	var m := WorldNet.decode_move(WorldNet.encode_move(1.0, 2.0, 3.0, false, -1, true))
	_check(m == {"x": 1.0, "y": 2.0, "z": 3.0, "flags": 4}, "OpMove's stop reads back")
	_check(WorldNet.decode_move(WorldNet.encode_move(1.0, 2.0, 3.0)).get("flags") == 0 and WorldNet.decode_move(WorldNet.encode_move(1.0, 2.0, 3.0, false, 0x1234)).get("heading_wire") == 0x1234
		and WorldNet.decode_move(PackedByteArray([1, 2, 3])).is_empty(), "OpMove's other forms read back; a cut one does not")
	_check(WorldNet.decode_revive(WorldNet.encode_revive(2)) == {"option": 2} and WorldNet.decode_revive(PackedByteArray()).is_empty(), "OpRevive reads back")
	_check(CombatNet.decode_attack(CombatNet.encode_attack(NAME, 77)) == {"name": NAME, "target": 77, "kind": -1}, "OpAttack reads back")
	var with_kind := CombatNet.encode_attack(NAME, 77)
	with_kind.append(1)
	_check(CombatNet.decode_attack(with_kind).get("kind") == 1 and CombatNet.decode_attack(with_kind.slice(0, 9)).is_empty(), "OpAttack with a kind byte reads as such; a cut one does not")
	_check(CombatNet.decode_monster_list(CombatNet.encode_monster_list()) == {"flags": 31} and CombatNet.decode_monster_list(PackedByteArray()) == {"flags": 0}
		and CombatNet.decode_monster_list(PackedByteArray([1, 2])).is_empty(), "OpMonsterList reads back")
	_check(SkillNet.decode_use(SkillNet.encode_use(NAME, 5, 77, SkillNet.TARGET_ENTITY)) == {"name": NAME, "skill": 5, "target": 77, "target_type": 1}, "OpUseSkill reads back")
	var ground := SkillNet.decode_use(SkillNet.encode_use(NAME, 5, 0, SkillNet.TARGET_GROUND, Vector3(1, 2, 3)))
	_check(ground.get("target_type") == 2 and ground.get("point") == Vector3(1, 2, 3), "OpUseSkill at a point reads back")
	_check(SkillNet.decode_use(SkillNet.encode_use(NAME, 5, 77).slice(0, 20)).is_empty(), "a cut OpUseSkill does not read")
	_check(SkillNet.decode_learn(SkillNet.encode_learn(NAME, 9)) == {"name": NAME, "skill": 9} and SkillNet.decode_list(SkillNet.encode_list(NAME)) == {"name": NAME}
		and SkillNet.decode_list(SkillNet.encode_state_request(NAME)) == {"name": NAME} and SkillNet.decode_list(PackedByteArray([9, 0, 1])).is_empty(), "the skill requests read back")
	_check(GroundItemsNet.decode_list(GroundItemsNet.encode_list()) == {"ok": true} and GroundItemsNet.decode_list(PackedByteArray([0])).is_empty()
		and GroundItemsNet.decode_pick_up(GroundItemsNet.encode_pick_up(NAME, 31)) == {"name": NAME, "ground_id": 31}, "the ground item requests read back")
	_check(UseItemNet.decode_use(UseItemNet.encode_use(NAME, 4)) == {"name": NAME, "slot": 4, "plain": true}
		and UseItemNet.decode_use(UseItemNet.encode_use(NAME, 4, UseItemNet.OPTION_MAP, 9)).get("plain") == false
		and UseItemNet.decode_use(UseItemNet.encode_use(NAME, 4).slice(0, 8)).is_empty(), "OpUseItem reads back, a use with an option as not plain")
	_check(UseItemNet.decode_use(UseItemNet.encode_use(NAME, 4, UseItemNet.OPTION_COS_TARGET, 70))
		== {"name": NAME, "slot": 4, "plain": false, "option": UseItemNet.OPTION_COS_TARGET, "target": 70}, "a use on a pet reads back with its option and target")
	_check(ShopNet.decode_buy(ShopNet.encode_buy(NAME, 3001, 50)) == {"name": NAME, "item_id": 3001, "quantity": 50}, "OpBuy reads back")
	_check(ItemOpNet.decode_move_request(ItemOpNet.encode_sell(3, 20, 555)) == {"type": 9, "src": 3, "count": 20, "npc": 555}
		and ItemOpNet.decode_move_request(ItemOpNet.encode_deposit(3, 7, 555)) == {"type": 2, "src": 3, "dst": 7, "npc": 555}
		and ItemOpNet.decode_move_request(ItemOpNet.encode_drop_item(3)).get("type") == ItemOpNet.TYPE_DROP_ITEM
		and ItemOpNet.decode_move_request(ItemOpNet.encode_sell(3, 20, 555).slice(0, 7)).is_empty(), "0x7034's sell and deposit read back; another form by its type only")
	_check(EquipmentNet.decode_list_request(EquipmentNet.encode_list_request(NAME)) == {"name": NAME}
		and EquipmentNet.decode_repair_request(EquipmentNet.encode_repair_request(NAME, -1)) == {"name": NAME, "slot": -1}, "the worn list and repair requests read back")
	_check(StorageNet.decode_move(StorageNet.encode_move(NAME, 6, 10)) == {"name": NAME, "slot": 6, "quantity": 10}, "the storage withdraw reads back")
	_check(ChatNet.decode_send(ChatNet.encode_send(2, 9, "Bram", "hello there")) == {"type": 2, "index": 9, "target": "Bram", "message": "hello there"}
		and ChatNet.decode_send(ChatNet.encode_send(1, 1, "", "x").slice(0, 5)).is_empty(), "OpChatSend reads back")
	_check(PartyNet.request_create(PartyNet.encode_create(900, 3)) == {"target": 900, "flags": 3} and PartyNet.request_u32(PartyNet.encode_invite(900)) == {"id": 900}
		and PartyNet.request_u32(PartyNet.encode_kick(12)) == {"id": 12} and PartyNet.request_leave(PartyNet.encode_leave()) == {"ok": true}
		and PartyNet.request_leave(PackedByteArray([1])).is_empty(), "the party requests read back")
	_check(PartyNet.request_answer(PartyNet.encode_answer(PartyNet.REQUEST_FORM, true)) == {"accept": true, "party_no": false}
		and PartyNet.request_answer(PartyNet.encode_answer(PartyNet.REQUEST_FORM, false)) == {"accept": false, "party_no": true}
		and PartyNet.request_answer(PackedByteArray([1, 0])) == {"accept": false, "party_no": false}
		and PartyNet.request_answer(PackedByteArray([3, 0])).is_empty(), "0x3080's answers read back")
	_check(CosNet.decode_command(CosNet.encode_command_target(50, CosNet.COMMAND_ATTACK, 77)) == {"uid": 50, "command": 2, "target": 77, "kind": -1}
		and CosNet.decode_command(CosNet.encode_command_target_kind(50, CosNet.COMMAND_ATTACK, 77, 1)).get("kind") == 1
		and CosNet.decode_command(CosNet.encode_command_follow(50)) == {"uid": 50, "command": 9}
		and CosNet.decode_command(PackedByteArray([1, 0, 0, 0])).is_empty() and CosNet.decode_uid(CosNet.encode_uid(50)) == {"uid": 50}, "the pet requests read back")
	_check(StatsNet.decode_request(StatsNet.encode_request(NAME)) == {"name": NAME} and InventoryNet.decode_list_request(InventoryNet.encode_list_request(NAME)) == {"name": NAME},
		"the stats and bag list requests read back")

func _test_chat_line() -> void:
	var why := []
	_check(BotActions.chat_line({"type": 1, "target": "", "message": "hello"}, why) == "hello", "all chat is typed as its text")
	_check(BotActions.chat_line({"type": 2, "target": "Bram", "message": "psst"}, why) == "$Bram psst", "a whisper is typed as $name text")
	_check(BotActions.chat_line({"type": 4, "target": "", "message": "pull"}, why) == "#pull", "party chat is typed as #text")
	_check(HudChat.parse_line("$Bram psst") == {"type": 2, "target": "Bram", "message": "psst"} and HudChat.parse_line("#pull").get("type") == 4
		and HudChat.parse_line("hello").get("type") == 1, "the client's chat input reads those lines as the request's type")
	for bad in [{"type": 1, "target": "", "message": "/gm kill"}, {"type": 1, "target": "", "message": "@guild"}, {"type": 1, "target": "", "message": ""},
			{"type": 2, "target": "", "message": "x"}, {"type": 2, "target": "A B", "message": "x"}, {"type": 3, "target": "", "message": "x"},
			{"type": 5, "target": "", "message": "x"}, {"type": 7, "target": "", "message": "x"}]:
		why = []
		_check(BotActions.chat_line(bad, why) == "" and why.size() == 1, "no line for chat type %d '%s' to '%s' (%s)" % [bad["type"], bad["message"], bad["target"], str(why)])

# --- the attach and its verdicts -----------------------------------------------------

func _test_attach() -> void:
	_setup()
	_check(_net.handlers.has(P.OP_BOT_ANSWER) and _net.handlers.has(P.OP_VIEW_AGAIN_ANSWER), "the server's two answers have a reader in NetClient")
	_check(P.is_token(_token()), "starting the bridge makes the token file")
	# 6: not an ATTACH, a wrong size, a version or a kind it does not know.
	for bad in [[P.OP_DETACH, PackedByteArray()], [P.OP_ATTACH, PackedByteArray([1, 2, 3])],
			[P.OP_ATTACH, P.encode_attach(_token(), 2)], [P.OP_ATTACH, P.encode_attach(_token(), 1, 1)]]:
		var b := _dial()
		b.send(int(bad[0]), bad[1])
		_pump([b])
		_check(_verdict(b).get("verdict") == P.VERDICT_UNREADABLE and b.closed() and _bridge.state == BotBridge.State.IDLE and _net.sent.is_empty(),
			"a first frame 0x%04X of %d bytes is refused 6, the connection closed and the server told nothing" % [bad[0], bad[1].size()])
	# 6 too when nothing is sent in time.
	var slow := _dial()
	_pump([slow])
	_check(_bridge.state == BotBridge.State.AWAIT_ATTACH and slow.got.is_empty(), "a connection is waited on for its ATTACH")
	_now += BotBridge.ATTACH_TIMEOUT_MS + 1
	_pump([slow])
	_check(_verdict(slow).get("verdict") == P.VERDICT_UNREADABLE and slow.closed(), "no ATTACH in 5 s: refused 6 and closed")
	# 2: the wrong token.
	var wrong := _dial()
	wrong.send(P.OP_ATTACH, P.encode_attach("0".repeat(64)))
	_pump([wrong])
	_check(_verdict(wrong).get("verdict") == P.VERDICT_WRONG_TOKEN and wrong.closed() and _net.sent.is_empty(), "the wrong token is refused 2 and the server told nothing")
	# 3: not in the world, or loading.
	for why in ["no world", "loading", "no id"]:
		_bridge.world_override = null if why == "no world" else _world
		_world._ready_report.armed = why == "loading"
		_net.own_character_id = -1 if why == "no id" else 4242
		var early := _dial()
		early.send(P.OP_ATTACH, P.encode_attach(_token()))
		_pump([early])
		_check(_verdict(early).get("verdict") == P.VERDICT_NOT_IN_WORLD and early.closed() and _net.sent.is_empty(), "the right token with %s is refused 3" % why)
	_bridge.world_override = _world
	_world._ready_report.armed = false
	_net.own_character_id = 4242
	# The right token: the server is asked first.
	var g := _dial()
	g.send(P.OP_ATTACH, P.encode_attach(_token()))
	_pump([g])
	_check(_net.sent.size() == 2 and _net.sent[0] == [P.OP_BOT_HELLO, PackedByteArray([1, 2, 1])] and int(_net.sent[1][0]) == ActionNet.OP_PING,
		"the right token: the client sends the bot hello (kind 2, state 1), then a ping")
	_check(g.got.is_empty() and _bridge.state == BotBridge.State.AWAIT_SERVER and not _bridge.label_shown(), "the program hears nothing until the server answers")
	# 5: a second program meanwhile.
	var second := _dial()
	_pump([g, second])
	_check(_verdict(second).get("verdict") == P.VERDICT_BUSY and second.closed() and g.got.is_empty(), "a second connection is refused 5 at once; the first is not disturbed")
	# A frame that is not the answer changes nothing and is not passed on.
	_bridge.tap(Packet.new(0x3015, PackedByteArray([1])))
	_pump([g])
	_check(g.got.is_empty(), "a game frame before the verdict is not passed on")
	_world.gait_speed = 120.0
	_bridge.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_pump([g])
	_check(g.got.size() == 3 and g.got[2].opcode == CosNet.OP_SPEED
		and CosNet.decode_speed(g.got[2].data) == {"uid": 4242, "walk": 16.0, "run": 120.0},
		"attach tells the program the speed already in effect exactly once")
	_check(g.got.size() == 3 and g.got[0].opcode == P.OP_ATTACHED and g.got[1].opcode == P.OP_ARRIVAL, "accepted: ATTACHED, then ARRIVAL, and the answer itself is not passed on")
	_check(P.decode_attached(g.got[0].data) == {"version": 1, "verdict": 1, "detail": 0}, "ATTACHED 1")
	var arr := P.decode_arrival(g.got[1].data)
	_check(arr.get("name") == NAME and arr.get("character_id") == 4242 and arr.get("zone") == "field" and arr.get("frame") == "97/168"
		and arr.get("x") == 10.0 and arr.get("y") == 103.0 and arr.get("z") == -20.0 and is_equal_approx(float(arr.get("heading")), 0.5)
		and arr.get("hp") == 180 and arr.get("max_hp") == 200 and arr.get("server_knows") == true,
		"ARRIVAL: the name, the id, the zone, the frame, where it stands (the wire's height), the heading, the HP (%s)" % str(arr))
	_check(_net.sent.size() == 3 and _net.sent[2] == [P.OP_VIEW_AGAIN, PackedByteArray([1])], "then the client asks the server for the view again")
	_check(_bridge.is_attached() and _bridge.label_shown(), "attached: the label is on the screen")
	var label = _bridge.get_node_or_null("BotAttachedLayer/BotAttachedLabel")
	_check(label != null and label.text == "Bot attached", "the label reads Bot attached")
	# The tap, and a new arrival.
	g.got.clear()
	_bridge.tap(Packet.new(0x3015, PackedByteArray([9, 8, 7])))
	_bridge.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_bridge.tap(Packet.new(0x00b9, PackedByteArray()))
	_world.player.position = Vector3(50.0, 0.0, 60.0)
	_bridge.arrived()
	_pump([g])
	_check(g.got.size() == 5 and g.got[4].opcode == CosNet.OP_SPEED and g.got[0].opcode == 0x3015 and g.got[0].data == PackedByteArray([9, 8, 7]) and g.got[1].opcode == P.OP_BOT_ANSWER
		and g.got[2].opcode == 0x00b9 and g.got[2].data.is_empty() and g.got[3].opcode == P.OP_ARRIVAL,
		"attached: every frame goes to the program as it came, in order, and an arrival is told")
	_check(P.decode_arrival(g.got[3].data).get("x") == 50.0, "the new ARRIVAL has the new place")
	# The view asked again too soon (a program that came back within 5 s):
	# the client asks once more, 5.5 s later, and only once.
	_net.sent.clear()
	_bridge.tap(Packet.new(P.OP_VIEW_AGAIN_ANSWER, PackedByteArray([1, 2])))
	_pump([g])
	_now += BotBridge.VIEW_RETRY_MS - 100
	_pump([g], 5)
	_check(_net.sent.is_empty(), "a view answered too soon is not asked again at once")
	_now += 101
	_pump([g], 5)
	_check(_net.sent == [[P.OP_VIEW_AGAIN, PackedByteArray([1])]], "5.5 s later the client asks for the view once more")
	_bridge.tap(Packet.new(P.OP_VIEW_AGAIN_ANSWER, PackedByteArray([1, 2])))
	_now += BotBridge.VIEW_RETRY_MS + 1
	_pump([g], 5)
	_check(_net.sent.size() == 1, "and not a third time")
	_world.player.rotation.y = -0.0000001
	_bridge.arrived()
	_pump([g])
	var turned := g.take(P.OP_ARRIVAL)
	var h := float(P.decode_arrival(turned[-1].data).get("heading", -1.0)) if not turned.is_empty() else -1.0
	_check(h >= 0.0 and h < 0.001, "a turn a hair short of a full one is a heading of 0, never 2 pi (%f)" % h)
	# DETACH from the program.
	_net.sent.clear()
	g.got.clear()
	g.send(P.OP_DETACH)
	_pump([g])
	_check(_net.sent == [[P.OP_BOT_HELLO, PackedByteArray([1, 2, 0])]] and _bridge.state == BotBridge.State.IDLE and not _bridge.label_shown() and g.closed(),
		"DETACH from the program: the server is told state 0, the label goes, the connection closes")
	_check(g.take(P.OP_DETACH).is_empty(), "the program's own DETACH is not answered with one")
	# 4: the server refuses.
	_net.sent.clear()
	var refused := _dial()
	refused.send(P.OP_ATTACH, P.encode_attach(_token()))
	_pump([refused])
	_bridge.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 2, 3])))
	_pump([refused])
	_check(_verdict(refused) == {"version": 1, "verdict": P.VERDICT_SERVER_REFUSED, "detail": 2} and refused.closed() and refused.got.is_empty() and not _bridge.label_shown(),
		"the server's refusal: ATTACHED 4 with the server's verdict, no ARRIVAL, closed")
	_check(_net.sent.size() == 2 and _bridge.is_listening(), "a refused bot is not withdrawn (the server holds none) and the listener stays")
	# A server that does not know the hello: the ping comes back first.
	_net.sent.clear()
	var old := _dial()
	old.send(P.OP_ATTACH, P.encode_attach(_token()))
	_pump([old])
	var ping_token := ActionNet.decode_ping_echo(_net.sent[1][1])
	_bridge.tap(Packet.new(ActionNet.OP_PING_ECHO, ActionNet.encode_ping(ping_token + 1)))
	_pump([old])
	_check(old.got.is_empty(), "another ping's echo decides nothing")
	_bridge.tap(Packet.new(ActionNet.OP_PING_ECHO, ActionNet.encode_ping(ping_token)))
	_pump([old])
	_check(_verdict(old).get("verdict") == 1 and old.got.size() == 2 and old.got[1].opcode == CosNet.OP_SPEED and P.decode_arrival(old.got[0].data).get("server_knows") == false,
		"the ping's echo with no answer before it: attached, and ARRIVAL says the server does not know")
	# The character leaves the world: the client ends the attach.
	_net.sent.clear()
	old.got.clear()
	_bridge.world_override = null
	_net.online = false
	_pump([old])
	_check(old.take(P.OP_DETACH).size() == 1 and old.closed() and not _bridge.is_attached(), "the character leaves the world: the program is sent DETACH and the connection closes")
	_check(_net.sent.is_empty(), "with the game connection gone there is no server to tell")
	_bridge.world_override = _world
	_net.online = true
	# The server never answers.
	var silent := _dial()
	silent.send(P.OP_ATTACH, P.encode_attach(_token()))
	_pump([silent])
	_now += BotBridge.SERVER_TIMEOUT_MS + 1
	_pump([silent])
	_check(_verdict(silent).get("verdict") == P.VERDICT_NOT_IN_WORLD and silent.closed(), "no answer and no echo in 5 s: refused 3")
	_check(_net.sent.size() == 3 and _net.sent[2] == [P.OP_BOT_HELLO, PackedByteArray([1, 2, 0])], "and the hello is taken back")
	# The program's connection drops.
	var drop := _attach()
	drop.peer.disconnect_from_host()
	_pump([], 40)
	_check(not _bridge.is_attached() and _net.sent == [[P.OP_BOT_HELLO, PackedByteArray([1, 2, 0])]] and not _bridge.label_shown(),
		"the program's connection drops: the server is told state 0 and the label goes")
	# The bridge is turned off while a program is attached.
	var last := _attach()
	var port := _bridge.port
	_bridge.shut_down("the setting went off")
	for i in 25:
		last.read()
		OS.delay_msec(1)
	_check(last.take(P.OP_DETACH).size() == 1 and _net.sent == [[P.OP_BOT_HELLO, PackedByteArray([1, 2, 0])]] and not _bridge.is_listening(),
		"turned off while attached: DETACH to the program, state 0 to the server, the listener closed")
	var none := StreamPeerTCP.new()
	none.connect_to_host(P.HOST, port)
	for i in 50:
		none.poll()
		OS.delay_msec(1)
	_check(none.get_status() != StreamPeerTCP.STATUS_CONNECTED, "nothing listens on the port after")
	_world.player.free()
	_world.free()
	_hud.free()
	_net.free()

# --- the request table -----------------------------------------------------------------

var _covered := {}

## Sends one request and returns [the world's calls, NetClient's calls, the
## hud's calls, the refusals].
func _ask(g: Prog, op: int, data: PackedByteArray) -> Array:
	_covered[op] = true
	_world.calls.clear()
	_net.calls.clear()
	_hud.calls.clear()
	g.send(op, data)
	_now += 100
	_pump([g], 12)
	return [_world.calls.duplicate(true), _net.calls.duplicate(true), _hud.calls.duplicate(true), _refusals(g)]

func _done(r: Array, world_calls: Array, net_calls: Array, msg: String) -> void:
	_check(r[0] == world_calls and r[1] == net_calls and r[3].is_empty(), "%s (world %s, net %s, refused %s)" % [msg, str(r[0]), str(r[1]), str(r[3])])

func _no(r: Array, op: int, reason: int, msg: String) -> void:
	var one: Dictionary = r[3][0] if r[3].size() == 1 else {}
	_check(r[0].is_empty() and r[1].is_empty() and r[2].is_empty() and one.get("opcode") == op and one.get("reason") == reason
		and (reason == 3) == (String(one.get("detail", "")) != ""), "%s: REFUSED %d, nothing done (%s)" % [msg, reason, str(r[3])])

## Round 1220: the bot's own select, open and end beside the player's.
func _test_npc_talk() -> void:
	var sent: Array = []
	var talk := NpcTalkNet.new()
	talk.send = func(op: int, payload: PackedByteArray) -> void: sent.append([op, payload])
	var bot := BotNpcTalk.new()
	talk.selected.connect(func(e: int, _ids: PackedByteArray) -> void: bot.on_selected(talk, e))
	talk.opened.connect(func(id: int) -> void: bot.on_opened(id))
	talk.select_refused.connect(func(_c: int) -> void: bot.on_refused(BotNpcTalk.Stage.SELECTING))
	talk.open_refused.connect(func(_c: int) -> void: bot.on_refused(BotNpcTalk.Stage.OPENING))
	talk.ended.connect(bot.on_ended)
	var selected := PackedByteArray([1, 70, 0, 0, 0, 0, 1, 1, 0])
	bot.start(talk, 70, 1)
	_check(sent == [[0x7045, NpcTalkNet.encode_entity(70)]] and bot.in_flight(), "the bot's store: the select goes out first")
	talk.handle(selected, NpcTalkNet.OP_SELECT_RESULT)
	_check(sent.size() == 2 and sent[1] == [0x7046, NpcTalkNet.encode_open(70, 1)] and bot.in_flight(), "its reply sends the open")
	talk.handle(PackedByteArray([1, 1]), NpcTalkNet.OP_OPEN_RESULT)
	_check(bot.active() and not bot.in_flight(), "the open's reply: the store is open")
	_check(not bot.on_selected(talk, 70) and not bot.on_opened(1), "a later reply is the player's")
	bot.stop(talk)
	_check(sent.size() == 3 and sent[2] == [0x704B, NpcTalkNet.encode_entity(70)] and not bot.active(), "the end goes out")
	bot.stop(talk)
	_check(sent.size() == 3, "and only once")
	var ended := PackedByteArray([1])
	talk.handle(ended, NpcTalkNet.OP_END_RESULT)
	bot.start(talk, 71, 3)
	talk.handle(PackedByteArray([2, 4, 0]), NpcTalkNet.OP_SELECT_RESULT)
	_check(not bot.active() and sent.size() == 4, "a refused select: nothing is open and no open goes out")
	bot.start(talk, 70, 3)
	talk.handle(selected, NpcTalkNet.OP_SELECT_RESULT)
	talk.handle(PackedByteArray([2, 5, 0]), NpcTalkNet.OP_OPEN_RESULT)
	_check(not bot.active() and not talk.open_in_flight, "a refused open: nothing is open")
	bot.start(talk, 70, 1)
	talk.handle(selected, NpcTalkNet.OP_SELECT_RESULT)
	bot.stop(talk)
	_check(sent[-1] == [0x704B, NpcTalkNet.encode_entity(70)], "a bot stopped with its open in flight still ends it")
	_check(bot.on_opened(1) and not bot.active(), "the late reply is still the bot's: no window for the player")
	_check(not bot.on_opened(1), "and the one after it is the player's")
	talk.handle(ended, NpcTalkNet.OP_END_RESULT)
	bot.start(talk, 70, 1)
	bot.stop(talk)
	var count := sent.size()
	talk.handle(selected, NpcTalkNet.OP_SELECT_RESULT)
	_check(sent.size() == count and not bot.active(), "a bot stopped with its select in flight opens nothing")
	talk.handle(ended, NpcTalkNet.OP_END_RESULT)
	_check(not bot.on_selected(talk, 70), "after the end's reply the next select is the player's")
	bot.start(talk, 70, 1)
	bot.stop(talk)
	talk.handle(ended, NpcTalkNet.OP_END_RESULT)
	_check(not bot.on_selected(talk, 70), "a select that was never answered is not owed after the end's reply")
	# Round 1230: another NPC asked before the first one's replies are in.
	var other := PackedByteArray([1, 71, 0, 0, 0, 0, 1, 3, 0])
	bot.start(talk, 70, 1)
	talk.handle(selected, NpcTalkNet.OP_SELECT_RESULT)
	bot.stop(talk)
	bot.start(talk, 71, 3)
	count = sent.size()
	talk.handle(PackedByteArray([1, 1]), NpcTalkNet.OP_OPEN_RESULT)
	_check(bot.in_flight() and sent.size() == count and bot._left[0][0] == BotNpcTalk.Stage.NONE, "the first one's late open is the bot's")
	talk.handle(ended, NpcTalkNet.OP_END_RESULT)
	_check(bot.in_flight(), "the first one's end leaves the second talk")
	talk.handle(other, NpcTalkNet.OP_SELECT_RESULT)
	_check(sent.size() == count + 1 and sent[-1] == [0x7046, NpcTalkNet.encode_open(71, 3)], "the second one's select sends its open")
	talk.handle(PackedByteArray([1, 3]), NpcTalkNet.OP_OPEN_RESULT)
	_check(bot.active() and not bot.in_flight(), "and it opens")
	talk.handle(ended, NpcTalkNet.OP_END_RESULT)
	_check(not bot.active(), "an end nobody asked for closes it")
	# Two stopped in a row, the first by a refusal.
	bot.start(talk, 70, 1)
	bot.stop(talk)
	bot.start(talk, 71, 3)
	bot.stop(talk)
	count = sent.size()
	talk.handle(PackedByteArray([2, 4, 0]), NpcTalkNet.OP_SELECT_RESULT)
	talk.handle(ended, NpcTalkNet.OP_END_RESULT)
	_check(bot.on_selected(talk, 71) and sent.size() == count, "two stopped in a row: the second one's reply is the bot's too")
	bot.start(talk, 70, 1)
	bot.forget()
	_check(not bot.active() and not bot.on_selected(talk, 70), "a zone change: nothing is open or owed")

func _test_requests() -> void:
	_setup()
	var g := _attach()
	var w := _world
	# walk
	var r := _ask(g, 0x7021, DestMoveNet.encode_destination(0x61a8, 1002.0, 55.0, 1060.0))
	_done(r, [["walk", Vector3(42.0, 7.0, -100.0)]], [], "walk: the client's own walk to the point in the frame, at the client's ground")
	# Round 948: under a roof the walk goes to the surface nearest the height
	# the request names, not to the highest.
	w.surfaces = PackedFloat32Array([50.0, 2000.0])
	r = _ask(g, 0x7021, DestMoveNet.encode_destination(0x61a8, 1002.0, 55.0, 1060.0))
	_done(r, [["walk", Vector3(42.0, 50.0, -100.0)]], [], "walk: of two surfaces at the point, the one nearest the height asked")
	r = _ask(g, 0x7021, DestMoveNet.encode_destination(0x61a8, 1002.0, 2100.0, 1060.0))
	_done(r, [["walk", Vector3(42.0, 2000.0, -100.0)]], [], "walk: asked at the roof's height, the roof")
	w.surfaces = PackedFloat32Array()
	_no(_ask(g, 0x7021, DestMoveNet.encode_heading(1, 0)), 0x7021, 3, "walk by heading")
	_no(_ask(g, 0x7021, DestMoveNet.encode_dungeon_destination(0x8001, 1.0, 2.0, 3.0)), 0x7021, 3, "a dungeon walk in the field")
	_no(_ask(g, 0x7021, PackedByteArray([1, 2])), 0x7021, 2, "a cut walk")
	w.walk_answer = "ignore"
	r = _ask(g, 0x7021, DestMoveNet.encode_destination(0x61a8, 1002.0, 55.0, 1060.0))
	_check(r[0].size() == 1 and r[3].size() == 1 and r[3][0].get("reason") == 3, "a walk the client's filter drops is refused 3")
	w.walk_answer = "walk"
	w._player_dead = true
	_no(_ask(g, 0x7021, DestMoveNet.encode_destination(0x61a8, 1002.0, 55.0, 1060.0)), 0x7021, 3, "a walk while dead")
	w._player_dead = false
	_net._spawn_dungeon = 0x8001
	r = _ask(g, 0x7021, DestMoveNet.encode_dungeon_destination(0x8001, 10.0, 20.0, 30.0))
	_done(r, [["walk", Vector3(10.0, 20.0, -30.0)]], [], "walk in a dungeon: the dungeon's own point, z mirrored")
	_no(_ask(g, 0x7021, DestMoveNet.encode_dungeon_destination(0x8002, 1.0, 2.0, 3.0)), 0x7021, 3, "a walk in another dungeon")
	_no(_ask(g, 0x7021, DestMoveNet.encode_destination(0x61a8, 1.0, 2.0, 3.0)), 0x7021, 3, "a field walk in a dungeon")
	_net._spawn_dungeon = -1
	# stop
	w._has_move_target = true
	r = _ask(g, 0x0022, WorldNet.encode_move(0.0, 0.0, 0.0, false, -1, true))
	_done(r, [["drop_attack"], ["send_stop"]], [], "stop: the walk ends and the client reports it")
	_check(not w._has_move_target, "the walk's target is dropped")
	r = _ask(g, 0x0022, WorldNet.encode_move(0.0, 0.0, 0.0, false, -1, true))
	_done(r, [["drop_attack"]], [], "stop while standing: nothing is sent")
	_no(_ask(g, 0x0022, WorldNet.encode_move(1.0, 2.0, 3.0)), 0x0022, 3, "a position report")
	_no(_ask(g, 0x0022, WorldNet.encode_move(1.0, 2.0, 3.0, true)), 0x0022, 3, "a relocation")
	# attack
	w._monster_snapshots[77] = true
	r = _ask(g, 0x0060, CombatNet.encode_attack(NAME, 77))
	_done(r, [["show_target", 77], ["ring", 77], ["attack", 77]], [], "attack: the monster is selected and attacked as a click does")
	w._pending_pickup_id = 31
	w._has_move_target = true
	_no(_ask(g, 0x0060, CombatNet.encode_attack(NAME, 78)), 0x0060, 3, "an attack on a monster not in view")
	_check(w._pending_pickup_id == 31 and w._has_move_target, "a refused attack leaves the pickup alone")
	r = _ask(g, 0x0060, CombatNet.encode_attack(NAME, 77))
	_done(r, [["stop_walk"], ["send_stop"], ["show_target", 77], ["ring", 77], ["attack", 77]], [], "stop a walk to loot before attacking")
	_check(w._pending_pickup_id == -1 and not w._has_move_target, "no arrival pickup after the attack")
	_no(_ask(g, 0x0060, CombatNet.encode_attack("Bram", 77)), 0x0060, 3, "an attack in another character's name")
	var pvp := CombatNet.encode_attack(NAME, 77)
	pvp.append(1)
	_no(_ask(g, 0x0060, pvp), 0x0060, 3, "an attack with a target kind")
	# skill
	_hud.known = {5: true, 6: true, 7: true}
	_hud.reach = {5: {"target_required": 0}, 6: {"target_required": 1}, 7: {"target_required": 1, "target_land": 1}}
	r = _ask(g, 0x0072, SkillNet.encode_use(NAME, 5, 0, SkillNet.TARGET_NONE))
	_check(r[0].size() == 1 and r[0][0][0] == "cast" and r[0][0][1] == 5 and r[3].is_empty(), "skill: a row with no target is cast on the character")
	w._pending_pickup_id = 31
	r = _ask(g, 0x0072, SkillNet.encode_use(NAME, 6, 77, SkillNet.TARGET_ENTITY))
	_check(w._pending_pickup_id == -1, "a monster skill supersedes pickup without stopping a stationary character")
	_done(r, [["show_target", 77], ["ring", 77], ["cast", 6, 77, -1]], [], "skill: a targeted row is cast at the monster, selected first")
	_no(_ask(g, 0x0072, SkillNet.encode_use(NAME, 6, 79, SkillNet.TARGET_ENTITY)), 0x0072, 3, "a skill at a monster not in view")
	_no(_ask(g, 0x0072, SkillNet.encode_use(NAME, 6, 0, SkillNet.TARGET_NONE)), 0x0072, 3, "a targeted skill with no target")
	_no(_ask(g, 0x0072, SkillNet.encode_use(NAME, 6, 4242, SkillNet.TARGET_CHARACTER)), 0x0072, 3, "a hostile skill at a player")
	_no(_ask(g, 0x0072, SkillNet.encode_use(NAME, 7, 0, SkillNet.TARGET_GROUND, Vector3(1, 2, 3))), 0x0072, 3, "a skill at a point on the ground")
	_no(_ask(g, 0x0072, SkillNet.encode_use(NAME, 8, 77, SkillNet.TARGET_ENTITY)), 0x0072, 3, "a skill not learned")
	w.cooldown = 1500
	_no(_ask(g, 0x0072, SkillNet.encode_use(NAME, 6, 77, SkillNet.TARGET_ENTITY)), 0x0072, 3, "a skill still re-using")
	w.cooldown = 0
	# pick up
	w._ground_items.at[31] = Vector3(1, 2, 3)
	_done(_ask(g, 0x006f, GroundItemsNet.encode_pick_up(NAME, 31)), [["pick_up", 31]], [], "pick up: the client's own pick-up")
	_no(_ask(g, 0x006f, GroundItemsNet.encode_pick_up(NAME, 32)), 0x006f, 3, "an item not on the ground in view")
	# use item
	r = _ask(g, UseItemNet.OP_USE_ITEM, UseItemNet.encode_use(NAME, 4))
	_check(r[2] == [["use", 4]] and r[3].is_empty(), "use item: the bag's own plain use of the slot")
	_no(_ask(g, UseItemNet.OP_USE_ITEM, UseItemNet.encode_use(NAME, 4, UseItemNet.OPTION_MAP, 3)), UseItemNet.OP_USE_ITEM, 3, "a use with another option")
	r = _ask(g, UseItemNet.OP_USE_ITEM, UseItemNet.encode_use(NAME, 4, UseItemNet.OPTION_COS_TARGET, 70))
	_check(r[2] == [["use_on_pet", 4, 70]] and r[3].is_empty(), "use item on a pet: the bag's use on that pet")
	_hud.use_answer = "the bag slot is empty"
	r = _ask(g, UseItemNet.OP_USE_ITEM, UseItemNet.encode_use(NAME, 5))
	_check(r[3].size() == 1 and r[3][0].get("detail") == "the bag slot is empty", "what the bag says no to is refused 3 in its words")
	_hud.use_answer = ""
	# the shop, the storage
	_done(_ask(g, 0x0050, ShopNet.encode_buy(NAME, 3001, 50)), [], [["shop_buy", NAME, 3001, 50]], "buy")
	_no(_ask(g, 0x0050, ShopNet.encode_buy("Bram", 3001, 50)), 0x0050, 3, "a buy in another character's name")
	_done(_ask(g, 0x7034, ItemOpNet.encode_sell(3, 20, 555)), [], [["sell", 3, 20, 555]], "sell")
	_done(_ask(g, 0x7034, ItemOpNet.encode_deposit(3, 7, 555)), [], [["deposit", 3, 7, 555]], "deposit")
	_no(_ask(g, 0x7034, ItemOpNet.encode_drop_item(3)), 0x7034, 3, "0x7034's drop")
	_no(_ask(g, 0x7034, ItemOpNet.encode_drop_gold(100)), 0x7034, 3, "0x7034's gold drop")
	_no(_ask(g, 0x7034, PackedByteArray()), 0x7034, 2, "an empty 0x7034")
	_done(_ask(g, 0x007a, EquipmentNet.encode_repair_request(NAME, -1)), [], [["repair", NAME, -1]], "repair all")
	# a teleport: one at a time, not while dead
	_done(_ask(g, 0x00F3, TeleportNet.encode_use(1, 2)), [], [["teleport", 1, 2]], "teleport")
	_no(_ask(g, 0x00F3, TeleportNet.encode_use(1, 2)), 0x00F3, 3, "a second teleport before the first is answered")
	w._teleport_request_pending = false
	w._player_dead = true
	_no(_ask(g, 0x00F3, TeleportNet.encode_use(1, 2)), 0x00F3, 3, "a teleport while dead")
	w._player_dead = false
	_no(_ask(g, 0x00F3, PackedByteArray([1, 0, 2])), 0x00F3, 2, "a short 0x00F3")
	_no(_ask(g, 0x007a, EquipmentNet.encode_repair_request(NAME, 3)), 0x007a, 3, "the repair of one slot")
	_done(_ask(g, 0x005A, StorageNet.encode_move(NAME, 6, 10)), [], [["withdraw", NAME, 6, 10]], "withdraw")
	# an NPC's store and storage (round 1220)
	_done(_ask(g, 0x7046, NpcTalkNet.encode_open(70, 1)), [["open_npc", 70, 1]], [], "an NPC's store")
	_done(_ask(g, 0x7046, NpcTalkNet.encode_open(70, 3)), [["open_npc", 70, 3]], [], "an NPC's storage")
	_no(_ask(g, 0x7046, NpcTalkNet.encode_open(70, 2)), 0x7046, 3, "an NPC's talk line")
	_no(_ask(g, 0x7046, NpcTalkNet.encode_entity(70)), 0x7046, 2, "an open with no id")
	w.npc_answer = "the player is at an NPC"
	r = _ask(g, 0x7046, NpcTalkNet.encode_open(70, 1))
	_check(r[3].size() == 1 and r[3][0].get("detail") == "the player is at an NPC", "a store while the player is at an NPC is refused in the client's words")
	w.npc_answer = ""
	w._player_dead = true
	_no(_ask(g, 0x7046, NpcTalkNet.encode_open(70, 1)), 0x7046, 3, "a store while dead")
	w._player_dead = false
	_done(_ask(g, 0x704B, NpcTalkNet.encode_entity(70)), [["leave_npc", 70]], [], "leaving an NPC")
	_test_npc_talk()
	# revive
	_no(_ask(g, 0x0028, WorldNet.encode_revive(1)), 0x0028, 3, "a revive while alive")
	w._player_dead = true
	_done(_ask(g, 0x0028, WorldNet.encode_revive(2)), [["revive", 2]], [], "revive: the dead window's own request")
	_no(_ask(g, 0x0028, WorldNet.encode_revive(3)), 0x0028, 3, "a revive option that is neither")
	w._player_dead = false
	# answer
	_no(_ask(g, 0x3080, PartyNet.encode_answer(PartyNet.REQUEST_FORM, true)), 0x3080, 3, "an answer with nothing asked")
	_net.party.pending_kind = PartyNet.REQUEST_FORM
	r = _ask(g, 0x3080, PartyNet.encode_answer(PartyNet.REQUEST_FORM, true))
	_check(r[0] == [["party_answer", true]] and r[2] == [["close_invitation"]] and r[3].is_empty(), "answer: a party invitation's yes, and its box closes")
	r = _ask(g, 0x3080, PartyNet.encode_answer(PartyNet.REQUEST_FORM, false))
	_check(r[0] == [["party_answer", false]] and r[3].is_empty(), "answer: a party invitation's no")
	_net.party.pending_kind = 0
	var offer := Control.new()
	offer.name = BotActions.RESURRECT_OFFER
	_hud.add_child(offer)
	r = _ask(g, 0x3080, PackedByteArray([1, 0]))
	_check(r[0] == [["resurrect_answer", false]] and _hud.get_node_or_null(BotActions.RESURRECT_OFFER) == null and r[3].is_empty(), "answer: a resurrection offer's no, and its box goes")
	# chat
	_done(_ask(g, 0x00A5, ChatNet.encode_send(1, 200, "", "hello all")), [["chat", "hello all"]], [], "chat: all chat goes through the client's chat line")
	_done(_ask(g, 0x00A5, ChatNet.encode_send(2, 1, "Bram", "psst")), [["chat", "$Bram psst"]], [], "chat: a whisper")
	_done(_ask(g, 0x00A5, ChatNet.encode_send(4, 1, "", "pull")), [["chat", "#pull"]], [], "chat: party chat")
	_no(_ask(g, 0x00A5, ChatNet.encode_send(5, 1, "", "guild")), 0x00A5, 3, "guild chat")
	_no(_ask(g, 0x00A5, ChatNet.encode_send(1, 1, "", "/gm kill")), 0x00A5, 3, "a command typed as chat")
	# party
	_done(_ask(g, 0x7060, PartyNet.encode_create(900, 7)), [["party_create", 900]], [], "party create")
	_done(_ask(g, 0x7062, PartyNet.encode_invite(900)), [], [["party_invite", 900]], "party invite")
	_done(_ask(g, 0x7061, PartyNet.encode_leave()), [], [["party_leave"]], "party leave")
	_done(_ask(g, 0x7063, PartyNet.encode_kick(12)), [], [["party_kick", 12]], "party kick")
	# pets
	_done(_ask(g, 0x70C5, CosNet.encode_command_target(50, CosNet.COMMAND_ATTACK, 77)), [], [["cos_attack", 50, 77]], "pet attack")
	_done(_ask(g, 0x70C5, CosNet.encode_command_target(50, CosNet.COMMAND_PICK, 31)), [], [["cos_pick", 50, 31]], "pet pick")
	_done(_ask(g, 0x70C5, CosNet.encode_command_follow(50)), [], [["cos_follow", 50]], "pet follow")
	_no(_ask(g, 0x70C5, CosNet.encode_command_target_kind(50, CosNet.COMMAND_ATTACK, 77, 1)), 0x70C5, 3, "a pet's attack on a player")
	_no(_ask(g, 0x70C5, CosNet.encode_command_move(50, DestMoveNet.encode_destination(0x61a8, 1.0, 2.0, 3.0))), 0x70C5, 3, "a pet's move")
	_done(_ask(g, 0x7116, CosNet.encode_uid(50)), [], [["cos_unsummon", 50]], "pet recall")
	# skills and lists
	_done(_ask(g, 0x0070, SkillNet.encode_learn(NAME, 9)), [], [["learn_skill", NAME, 9]], "learn skill")
	_done(_ask(g, 0x0065, PackedByteArray([0])), [], [["list_monsters"]], "monster list")
	_done(_ask(g, 0x0065, PackedByteArray()), [], [["list_monsters"]], "monster list, the empty form")
	_done(_ask(g, 0x006a, PackedByteArray()), [], [["list_ground"]], "ground list")
	# berserk: asked unless the orbs are known short of five
	_done(_ask(g, CombatNet.OP_BERSERK, CombatNet.encode_berserk(NAME)), [], [["berserk", NAME]], "berserk with the orbs not known")
	w._hud_player_info.orbs = 3
	r = _ask(g, CombatNet.OP_BERSERK, CombatNet.encode_berserk(NAME))
	_check(r[3].size() == 1 and r[3][0].get("detail") == "not asked: 3 of 5 orbs held" and r[1].is_empty(), "berserk with three orbs is refused in the client's words")
	w._hud_player_info.orbs = 5
	_done(_ask(g, CombatNet.OP_BERSERK, CombatNet.encode_berserk(NAME)), [], [["berserk", NAME]], "berserk with five orbs")
	w._hud_player_info.orbs = -1
	_no(_ask(g, CombatNet.OP_BERSERK, CombatNet.encode_berserk("Bram")), CombatNet.OP_BERSERK, 3, "berserk in another character's name")
	_done(_ask(g, 0x00EE, StatsNet.encode_request(NAME)), [], [["stats", NAME]], "own stats")
	_no(_ask(g, 0x00EE, StatsNet.encode_request("Bram")), 0x00EE, 3, "another character's stats")
	_done(_ask(g, 0x0030, InventoryNet.encode_list_request(NAME)), [], [["bag", NAME]], "bag list")
	_done(_ask(g, 0x0040, EquipmentNet.encode_list_request(NAME)), [], [["worn", NAME]], "worn list")
	_done(_ask(g, 0x0073, SkillNet.encode_list(NAME)), [], [["skills", NAME]], "skill list")
	_done(_ask(g, 0x0075, SkillNet.encode_state_request(NAME)), [], [["skill_state", NAME]], "skill state")
	# Every entry was asked, and the table is the doc's.
	var table := BotRequests.table()
	var missed: Array = []
	for op in table:
		if not _covered.has(op):
			missed.append("0x%04X" % op)
	_check(missed.is_empty() and table.size() == 31, "every one of the table's 31 entries was carried out here (missed: %s, %d entries)" % [str(missed), table.size()])
	for e in BotRequests.entries():
		_check((e[2] as Callable).is_valid() and (e[3] as Callable).is_valid() and String(e[1]) != "", "entry 0x%04X %s has a decoder and an action" % [e[0], e[1]])
	# No entry: refused, whatever it holds, and nothing reaches the server.
	_net.sent.clear()
	for op in [0x7074, 0x0001, 0x000C, 0x000E, 0x0032, 0x00FC, 0x3012, 0x7045, 0x0018, 0x001D, 0xFFFF]:
		_no(_ask(g, op, PackedByteArray([1, 2, 3])), op, 1, "opcode 0x%04X has no entry" % op)
	_check(_net.sent.is_empty(), "nothing was sent to the server for them")
	# Not in the world now: every request is refused 3.
	w._ready_report.armed = true
	_no(_ask(g, 0x0065, PackedByteArray()), 0x0065, 3, "a request while the client loads")
	w._ready_report.armed = false
	# The rate: 50 at once, then 50 a second.
	_now += 5000
	_pump([g], 3)
	_net.calls.clear()
	var burst := PackedByteArray()
	for i in 70:
		burst.append_array(Packet.new(0x006a, PackedByteArray()).encode())
	g.peer.put_data(burst)
	_pump([g], 30)
	var fast := _refusals(g)
	_check(_net.calls.size() == 50 and fast.size() == 20 and fast[0] == {"opcode": 0x006a, "reason": 3, "detail": "too fast"},
		"70 requests at once: 50 are carried out and 20 refused 3 'too fast' (%d, %d)" % [_net.calls.size(), fast.size()])
	_now += 200
	_net.calls.clear()
	burst = PackedByteArray()
	for i in 15:
		burst.append_array(Packet.new(0x006a, PackedByteArray()).encode())
	g.peer.put_data(burst)
	_pump([g], 30)
	_check(_net.calls.size() == 10 and _refusals(g).size() == 5, "200 ms later 10 more are taken (%d)" % _net.calls.size())
	_teardown()

# --- the tap on NetClient's dispatch -------------------------------------------------------

class Tap:
	extends Node
	var seen: Array = []
	var arrivals := 0
	func tap(p: Packet) -> void:
		seen.append(p.opcode)
	func arrived() -> void:
		arrivals += 1

func _test_tap() -> void:
	var nc = load("res://scripts/net/net_client.gd").new()
	_check(nc.bot_bridge == null, "NetClient has no bridge unless the setting makes one")
	var dispatched: Array = []
	nc.unstuck_result.connect(func(_ok, w): dispatched.append("unstuck %d" % w))
	nc.entity_move_stop.connect(func(s): dispatched.append("stop %d" % s.uid))
	var unstuck := func(wait: int) -> Packet:
		var d := PackedByteArray([1, 0, 0])
		d.encode_u16(1, wait)
		return Packet.new(0x00b9, d)
	var stop := func(uid: int) -> Packet:
		var d := PackedByteArray()
		d.resize(20)
		d.encode_u32(0, uid)
		d.encode_u16(4, 0x61a8)
		return Packet.new(DestMoveNet.OP_MOVEMENT_STOP, d)
	# With no bridge the dispatch is what it was.
	nc.qa_receive(0x00b9, unstuck.call(1).data)
	_check(dispatched == ["unstuck 1"], "with no bridge a frame is dispatched as before")
	var tap := Tap.new()
	nc.bot_bridge = tap
	nc.qa_receive(0x00b9, unstuck.call(2).data)
	_check(tap.seen == [0x00b9] and dispatched == ["unstuck 1", "unstuck 2"], "a frame given through qa_receive is tapped and still dispatched")
	# A group that is being read: an unknown player's move waits, and is
	# tapped when it is dispatched, not when it is read.
	tap.seen.clear()
	dispatched.clear()
	var uids: Array = []
	for i in range(400000):
		uids.append(1000000 + i)
	nc._group_job = {"uids": uids, "count": uids.size(), "i": 0, "users": 0, "npcs": 0, "bytes": 0, "t0": Time.get_ticks_usec(), "frames": 0}
	var queue: Array = [stop.call(9), unstuck.call(3), stop.call(9), unstuck.call(4)]
	var poll := func():
		return queue.pop_front() if not queue.is_empty() else null
	# A frame reads for a few milliseconds only: on a busy machine one is not enough.
	var read_all := func() -> void:
		for _i in 100:
			nc._net_frame(poll)
			if queue.is_empty():
				return
	read_all.call()
	_check(nc.held_count() == 2 and tap.seen == [0x00b9, 0x00b9] and dispatched == ["unstuck 3", "unstuck 4"],
		"while a group is read, held frames are not tapped; the ones dispatched are (%s)" % str(tap.seen))
	nc._group_job = null
	queue.append(unstuck.call(5))
	read_all.call()
	_check(nc.held_count() == 0 and tap.seen == [0x00b9, 0x00b9, DestMoveNet.OP_MOVEMENT_STOP, DestMoveNet.OP_MOVEMENT_STOP, 0x00b9]
		and dispatched == ["unstuck 3", "unstuck 4", "stop 9", "stop 9", "unstuck 5"],
		"the held frames are tapped when they are released, in the order the client reads them (%s)" % str(tap.seen))
	# An opcode the client has no reader for is tapped too.
	tap.seen.clear()
	nc.qa_receive(0x000F, PackedByteArray([1, 1]))
	_check(tap.seen == [0x000F], "a frame the client itself does not read is tapped all the same")
	nc.bot_bridge = null
	tap.free()
	nc.free()

# --- the view again: a spawn of a body the client already has ---------------------------------

## The group the server sends for one player in view (docs/protocol/
## view_again.md): 0x3017 {spawn, 1}, 0x3019 with the record, 0x3018. The
## record is user_spawn_test.gd's Aria (its SINGLE without the trailing
## spawn type), read by that test's item rows.
const GROUP_RECORD := "73070000220000006d023b0e000000300e00000705000001000000a86100807a440000604000007f44004000010000400100040100008041000048420000c8420004004172696100000000000000000000000000000000000000000000000000000000010000ff"

func _test_repeated_spawn() -> void:
	var nc = load("res://scripts/net/net_client.gd").new()
	nc._start_user_view("97/168")
	var rows := {}
	for e in [[3643, [3, 1, 1, 3]], [3632, [3, 1, 6, 2]]]:
		var it := ItemTableReader.Item.new()
		it.id = e[0]
		it.type_ids = PackedInt32Array(e[1])
		rows[e[0]] = it
	nc._spawn_types = UserSpawnNet.Types.new(rows)
	var entered: Array = []
	nc.entity_entered.connect(func(snap): entered.append(int(snap.character_id)))
	var record := GROUP_RECORD.hex_decode()
	var queue: Array = []
	var poll := func():
		return queue.pop_front() if not queue.is_empty() else null
	for round in 2:
		queue.append(Packet.new(NpcSpawnNet.OP_GROUP_BEGIN, PackedByteArray([1, 1, 0])))
		queue.append(Packet.new(NpcSpawnNet.OP_GROUP_DATA, record))
		queue.append(Packet.new(NpcSpawnNet.OP_GROUP_END, PackedByteArray()))
		for i in 50:
			nc._net_frame(poll)
			if queue.is_empty() and nc._group_job == null:
				break
		_check(nc.user_roster.size() == 1 and nc.user_roster.has(1), "group %d: the client knows one player, uid 1 (%s)" % [round + 1, str(nc.user_roster.keys())])
	_check(entered == [1, 1], "each group hands World3D the same player's record: its second is an update of the body it has, not another (%s)" % str(entered))
	nc.free()

# --- the setting ------------------------------------------------------------------------------

func _test_setting() -> void:
	var net := FakeNet.new()
	root.add_child(net)
	BotBridge.apply(net, {"on": false, "port": 25940, "token_path": TOKEN_FILE})
	_check(net.bot_bridge == null and net.get_child_count() == 0, "off: no bridge, no node")
	var nobody := StreamPeerTCP.new()
	nobody.connect_to_host(P.HOST, 25940)
	for i in 50:
		nobody.poll()
		OS.delay_msec(1)
	_check(nobody.get_status() != StreamPeerTCP.STATUS_CONNECTED, "off: nothing listens")
	var port := 0
	for p in range(25940, 25960):
		BotBridge.apply(net, {"on": true, "port": p, "token_path": TOKEN_FILE})
		if net.bot_bridge != null:
			port = p
			break
	_check(net.bot_bridge != null and net.bot_bridge.get_parent() == net and net.bot_bridge.is_listening(), "on: the bridge is NetClient's child and listens")
	var first = net.bot_bridge
	BotBridge.apply(net, {"on": true, "port": port, "token_path": TOKEN_FILE})
	_check(net.bot_bridge == first, "on again: the same bridge stays")
	BotBridge.apply(net, {"on": false, "port": port, "token_path": TOKEN_FILE})
	_check(net.bot_bridge == null and not first.is_listening(), "off: the bridge stops listening and NetClient forgets it")
	root.remove_child(net)
	net.free()
