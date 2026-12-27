extends RefCounted
class_name BotHost

## Round 912 (OURS): what the client does for a bot that plays its character,
## whoever the bot is -- a program beside the client (BotBridge, over a
## loopback socket) or the client's built-in bot (BotBuiltin, oBot's library
## in the client's own process). Everything in docs/protocol/bot_bridge.md
## that is not the socket is here, once:
##
## - asking the server (the bot hello with the host's kind, and a ping behind
##   it whose echo tells a server that does not know the hello apart) and
##   reading its verdict;
## - the request table and its dispatch, with the refusals in their order
##   and the rate bucket;
## - the ARRIVAL payload, the character as the client has it;
## - the view asked again (0x000E), and once more after a "too soon";
## - the label that says a bot is on.
##
## A host owns one of these, gives it NetClient and its own node, and keeps
## its own state machine and transport.

## How long the server may take to answer the bot hello or the ping behind
## it (OURS).
const SERVER_TIMEOUT_MS := 5000
## Requests a second: a bucket of this many, refilled at this many a second.
const RATE_PER_SECOND := 50
## The server sends the view again at most once in 5 s a session
## (session.ViewAgainInterval). Answered "too soon", the client asks once
## more this long after.
const VIEW_RETRY_MS := 5500
## Round 1195: the character has come to rest when it was in one place this
## long with no walk to do (OURS).
const STAND_MS := 150
## Round 1195: as far as it may be from the place last told before it is told
## again with no walk heard of, in world units (OURS).
const STAND_OFF := 2.0
const LABEL_LAYER := "BotAttachedLayer"
const LABEL_NODE := "BotAttachedLabel"

## What a frame from the server says to a host that waits for the verdict.
enum Verdict {
	NONE,     ## not the answer
	ACCEPTED, ## 0x000D verdict 1
	UNKNOWN,  ## the ping's echo with no answer before it: an older server
	REFUSED,  ## 0x000D with another verdict (refused_verdict has it)
}

## NetClient (or a test's stand-in).
var net: Node = null
## The host's node: the tree is found through it and the label hangs on it.
var owner: Node = null
## Tests: the world to act on, in place of the tree's.
var world_override = null
## The bot hello's kind (bot_hello.md): 2 beside the client, 3 built in.
var kind := BotBridgeProto.KIND_BESIDE_CLIENT
## Whether the server answered the bot hello of this bot.
var server_knows := false
## The server's verdict byte of the last refusal (2, 3 or 4).
var refused_verdict := 0

var _ping_token := 0
var _deadline_ms := 0
var _bucket := float(RATE_PER_SECOND)
var _bucket_ms := 0
var _table := {}
var _label_layer: CanvasLayer = null
## The view asked for again after a "too soon": wanted, when, and done once.
var _view_retry_wanted := false
var _view_retry_ms := 0
var _view_retried := false
var _last_gait_speed := 0.0
## Round 1195 (stand_update): where the character was at the last look and
## since when, the place last told, and whether a walk was heard of since.
var _stand_at := Vector3.INF
var _stand_since_ms := 0
var _stand_told := Vector3.INF
var _walk_heard := false

## The request table, and NetClient told of the two answers it has no other
## reader for.
func setup() -> void:
	_table = BotRequests.table()
	if net != null and net.has_method("register_handler"):
		net.register_handler(BotBridgeProto.OP_BOT_ANSWER, func(_d: PackedByteArray) -> void: pass)
		net.register_handler(BotBridgeProto.OP_VIEW_AGAIN_ANSWER, func(_d: PackedByteArray) -> void: pass)

# --- the server's verdict --------------------------------------------------------

func connected() -> bool:
	return net != null and bool(net.is_connected_to_server())

## The bot hello with this host's kind: a bot plays (or is about to), or no
## longer does.
func send_hello(on: bool) -> void:
	if connected():
		net._send(BotBridgeProto.OP_BOT_HELLO, BotBridgeProto.encode_bot_hello(on, kind))

## The server is asked: the hello, and a ping behind it whose echo always
## comes, so a server that does not know the hello is told apart.
func ask_server(now: int) -> void:
	_ping_token = (randi() & 0x3fffffff) | 0x40000000
	refused_verdict = 0
	send_hello(true)
	net.send_ping(_ping_token)
	_deadline_ms = now + SERVER_TIMEOUT_MS

## Neither an answer nor the ping's echo in SERVER_TIMEOUT_MS.
func asked_too_long(now: int) -> bool:
	return now >= _deadline_ms

## What `p` says to a host that asked: the answer, the ping's echo, or
## nothing.
func judge(p: Packet) -> int:
	if p.opcode == BotBridgeProto.OP_BOT_ANSWER:
		var a := BotBridgeProto.decode_bot_answer(p.data)
		if a.is_empty():
			return Verdict.NONE
		if int(a["verdict"]) == BotBridgeProto.BOT_VERDICT_ACCEPTED:
			return Verdict.ACCEPTED
		refused_verdict = int(a["verdict"])
		return Verdict.REFUSED
	if p.opcode == ActionNet.OP_PING_ECHO and ActionNet.decode_ping_echo(p.data) == _ping_token:
		# The ping sent behind the hello came back with no answer to the
		# hello before it: this server does not know of bots.
		return Verdict.UNKNOWN
	return Verdict.NONE

# --- a bot plays -----------------------------------------------------------------

## A bot plays from now: the bucket is full.
func begin(knows: bool) -> void:
	server_knows = knows
	_bucket = float(RATE_PER_SECOND)
	_bucket_ms = Time.get_ticks_msec()

## The players, NPCs and COS already in view (docs/protocol/view_again.md):
## the server sends their spawns again, to this session only.
func ask_view() -> void:
	net._send(BotBridgeProto.OP_VIEW_AGAIN, PackedByteArray([1]))

## A frame the bot is handed: a view answered "too soon" is asked for once
## more, later (tick).
func saw(p: Packet) -> void:
	if p.opcode == BotBridgeProto.OP_VIEW_AGAIN_ANSWER and p.data.size() == 2 and p.data[1] == BotBridgeProto.VIEW_TOO_SOON and not _view_retried:
		_view_retried = true
		_view_retry_wanted = true
	# Remember the speed already handed to the bot. Avoid repeating the
	# server's update, but correct a foot speed received while riding.
	elif p.opcode == CosNet.OP_SPEED and p.data.size() >= 12:
		var change := CosNet.decode_speed(p.data)
		if change.uid == (int(net.own_character_id) & 0xffffffff) and change.run > 0.0:
			_last_gait_speed = change.run
	elif p.opcode == DestMoveNet.OP_MOVEMENT_ECHO and p.data.size() >= 4:
		if p.data.decode_u32(0) == (int(net.own_character_id) & 0xffffffff):
			_walk_heard = true
			_stand_since_ms = -1
	elif p.opcode == SkillNet.OP_BUFF_START or p.opcode == SkillNet.OP_BUFF_END:
		var buff = SkillNet.decode_buff_start(p.data) if p.opcode == SkillNet.OP_BUFF_START else SkillNet.decode_buff_end(p.data)
		if buff != null and buff.owner_kind == SkillNet.OWNER_CHARACTER and buff.owner_id == int(net.own_character_id) and buff.run_speed > 0:
			_last_gait_speed = float(buff.run_speed)

## One frame's work while a bot plays: the bucket refills, and the view is
## asked again when its time has come.
func tick(now: int) -> void:
	_bucket = minf(float(RATE_PER_SECOND), _bucket + float(now - _bucket_ms) * float(RATE_PER_SECOND) / 1000.0)
	_bucket_ms = now
	if _view_retry_wanted:
		_view_retry_wanted = false
		_view_retry_ms = now + VIEW_RETRY_MS
	elif _view_retry_ms > 0 and now >= _view_retry_ms:
		_view_retry_ms = 0
		ask_view()

## The bot is gone.
func reset() -> void:
	# A store the bot had open does not stay open for the player.
	var w = world()
	if w != null and w.has_method("bot_leave_npc"):
		w.bot_leave_npc()
	server_knows = false
	_view_retry_wanted = false
	_view_retry_ms = 0
	_view_retried = false
	_stand_at = Vector3.INF
	_stand_told = Vector3.INF
	_walk_heard = false

# --- requests ---------------------------------------------------------------------

## One request of the bot's, carried out through the client's own function
## -- or not: the REFUSED payload (0x001B) to give the bot, empty when the
## request was carried out. The order of the refusals is the page's.
func request(p: Packet) -> PackedByteArray:
	if _bucket < 1.0:
		return BotBridgeProto.encode_refused(p.opcode, BotBridgeProto.REASON_NOT_NOW, "too fast")
	_bucket -= 1.0
	if not _table.has(p.opcode):
		return BotBridgeProto.encode_refused(p.opcode, BotBridgeProto.REASON_NO_ENTRY)
	var w = world()
	var block := world_block(w)
	if block != "":
		return BotBridgeProto.encode_refused(p.opcode, BotBridgeProto.REASON_NOT_NOW, block)
	var entry: Array = _table[p.opcode]
	var r: Dictionary = (entry[1] as Callable).call(p.data)
	if r.is_empty():
		return BotBridgeProto.encode_refused(p.opcode, BotBridgeProto.REASON_UNREADABLE)
	var no := String((entry[2] as Callable).call(w, net, r))
	if no != "":
		return BotBridgeProto.encode_refused(p.opcode, BotBridgeProto.REASON_NOT_NOW, no)
	return PackedByteArray()

# --- the world ----------------------------------------------------------------------

## The world scene (World3D), null when the client is not in it.
func world():
	if world_override != null:
		return world_override
	if owner == null or not owner.is_inside_tree():
		return null
	var tree := owner.get_tree()
	var scene := tree.current_scene
	if scene != null and scene.has_method("_issue_walk"):
		return scene
	for n in tree.root.get_children():
		if n.has_method("_issue_walk"):
			return n
	return null

## Why nothing can be asked of the world now, "" when it can.
func world_block(w) -> String:
	if w == null or not connected() or String(net.current_character_name) == "":
		return "the character is not in the world"
	if w.player == null:
		return "the character is not in the world"
	if w._loading_screen != null or bool(w._ready_report.armed):
		return "the client is loading"
	return ""

## ARRIVAL's payload (0x001A): the character as the client has it now.
## Empty when the client is not in the world.
func arrival() -> PackedByteArray:
	var w = world()
	if w == null or w.player == null:
		return PackedByteArray()
	var at: Vector3 = w.player.position
	var hp := 0
	var max_hp := 0
	if w._hud_player_info != null:
		hp = int(w._hud_player_info.hp_now)
		max_hp = int(w._hud_player_info.hp_max)
	if max_hp <= 0:
		hp = int(w._last_enter_world_hp)
		max_hp = int(w._last_enter_world_max_hp)
	# A new arrival needs its own speed, even after a teleport at the same pace.
	_last_gait_speed = 0.0
	_stand_told = at
	_walk_heard = false
	# [0, 2 pi): a turn that is 2 pi as an f32 is 0.
	var heading := RemoteFacing.heading_of_yaw(w.player.rotation.y, 0.0)
	if heading >= 6.283185:
		heading = 0.0
	return BotBridgeProto.encode_arrival(String(net.current_character_name),
		int(net.own_character_id), String(net.current_zone), String(net.view_frame),
		Vector3(at.x, float(net.wire_y(at.y)), at.z), heading,
		hp, max_hp, server_knows)

## A bot joining after a speed buff missed its start. Give it the client's
## current pace before it estimates the first walk, and again when that pace
## changes. This 0x30D0 is local to the bot. oBot times its walks by the run
## field, so use the active gait there, including walking and riding.
func speed_update(w) -> Packet:
	if not w.has_method("_gait_speed"):
		return null
	var speed := float(w._gait_speed())
	if speed == _last_gait_speed or speed <= 0.0 or not is_finite(speed) or int(net.own_character_id) < 0:
		return null
	_last_gait_speed = speed
	var data := PackedByteArray()
	data.resize(12)
	data.encode_u32(0, int(net.own_character_id) & 0xffffffff)
	data.encode_float(4, float(w._own_walk_speed()))
	data.encode_float(8, speed)
	return Packet.new(CosNet.OP_SPEED, data)

## Round 1195: where the character stands, when it has come to rest. A bot
## works out its place from each walk's end and the pace, and the server says
## nothing when a walk ends. A walk that ends early (at a wall, at a click, at
## the reach of a blow) left the bot thinking it was at the walk's end: inside
## the rock, where no way starts, so that every monster was out of reach. This
## 0xB023 is local to the bot, in the server's own form. It goes once for each
## walk heard of, and again whenever the character rests somewhere else.
func stand_update(w, now: int) -> Packet:
	if w.player == null or int(net.own_character_id) < 0 or bool(w._has_move_target) or bool(w._move_heading_run):
		_stand_at = Vector3.INF
		return null
	var at: Vector3 = w.player.position
	if _stand_since_ms < 0 or not at.is_equal_approx(_stand_at):
		_stand_at = at
		_stand_since_ms = now
		return null
	if now - _stand_since_ms < STAND_MS:
		return null
	if not _walk_heard and (_stand_told == Vector3.INF or Vector2(at.x - _stand_told.x, at.z - _stand_told.z).length() <= STAND_OFF):
		return null
	var region := 0
	var local := at
	if int(net._spawn_dungeon) >= 0:
		region = int(net._spawn_dungeon) | DestMoveNet.REGION_DUNGEON_BIT
		local = DungeonWorld.to_dungeon(at)
	elif net._spawn_frame.x >= 0:
		var l := DestMoveNet.local_of_world(at.x, at.z, net._spawn_frame)
		region = int(l["region"])
		local = Vector3(float(l["lx"]), float(net.wire_y(at.y)), float(l["lz"]))
	else:
		return null
	_stand_told = at
	_walk_heard = false
	return Packet.new(DestMoveNet.OP_MOVEMENT_STOP, DestMoveNet.encode_stop(int(net.own_character_id), region, local,
		SkyRun.wire_angle(RemoteFacing.heading_of_yaw(w.player.rotation.y, 0.0))))

# --- the label ------------------------------------------------------------------------

## `text`, top centre, on its own layer over everything the client draws,
## for as long as a bot plays.
func show_label(on: bool, text: String = "") -> void:
	if not on:
		if _label_layer != null and is_instance_valid(_label_layer):
			_label_layer.queue_free()
		_label_layer = null
		return
	if _label_layer != null or owner == null or not owner.is_inside_tree():
		return
	_label_layer = CanvasLayer.new()
	_label_layer.name = LABEL_LAYER
	_label_layer.layer = 120
	var label := Label.new()
	label.name = LABEL_NODE
	label.text = text
	label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	label.add_theme_color_override("font_color", Color(1.0, 0.85, 0.2))
	label.add_theme_color_override("font_outline_color", Color.BLACK)
	label.add_theme_constant_override("outline_size", 4)
	label.set_anchors_preset(Control.PRESET_CENTER_TOP)
	label.grow_horizontal = Control.GROW_DIRECTION_BOTH
	# Under the target window, which has the top centre.
	label.position.y = 90.0
	_label_layer.add_child(label)
	owner.add_child(_label_layer)

## QA and tests: whether the label is on the screen.
func label_shown() -> bool:
	return _label_layer != null and is_instance_valid(_label_layer)
