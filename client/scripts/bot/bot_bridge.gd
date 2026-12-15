extends Node
class_name BotBridge

## Round 910 (OURS): the client's bot bridge (docs/protocol/bot_bridge.md).
##
## Off by default. When [bot] bridge is on in user://settings.cfg (the
## Option window's Extra tab), this node exists as a child of NetClient and
## listens on 127.0.0.1 only. One program at a time attaches by proving it
## can read user://bot_bridge.token. From then on it is handed every game
## frame the client dispatches, as it came, and it asks for actions by
## sending the requests a client sends the server -- which are never
## forwarded: each is decoded and carried out through the client's own
## function (BotRequests, BotActions), and an opcode with no entry is
## refused. The server is told (the bot hello, kind 2) before the program is
## answered, and told again when it leaves. While a program is attached a
## label says so on the screen, whatever else is drawn.
##
## With the setting off there is no node, no listener and no token file is
## read: NetClient.bot_bridge is null and its two hooks are a null test each.

## How long a connection may take to send its ATTACH, and the server to
## answer the bot hello or the ping behind it (OURS).
const ATTACH_TIMEOUT_MS := 5000
const SERVER_TIMEOUT_MS := 5000
## Requests a second: a bucket of this many, refilled at this many a second.
const RATE_PER_SECOND := 50
## The server sends the view again at most once in 5 s a session
## (session.ViewAgainInterval). Answered "too soon" -- a program that
## attached again within that time -- the client asks once more this long
## after.
const VIEW_RETRY_MS := 5500
## What may wait for a program that does not read before it is dropped.
const MAX_BACKLOG := 4 * 1024 * 1024
const NODE_NAME := "BotBridge"
const LABEL_TEXT := "Bot attached"
const SECTION := "bot"
const KEY_ON := "bridge"
const KEY_PORT := "bridge_port"
## QA only (the render box's lanes share one user folder): the listener on
## without the settings file -- "1" for the default port, else the port --
## and the token file's path.
const ENV_ON := "OPENSRO_QA_BOT_BRIDGE"
const ENV_TOKEN := "OPENSRO_QA_BOT_TOKEN"

enum State { IDLE, AWAIT_ATTACH, AWAIT_SERVER, ATTACHED }

## NetClient (or a test's stand-in).
var net: Node = null
var port := BotBridgeProto.DEFAULT_PORT
var token_path := BotBridgeProto.TOKEN_PATH
## Tests: the world to act on, in place of the tree's.
var world_override = null
var state: int = State.IDLE
## Whether the server answered the bot hello of this attach.
var server_knows := false

var _server: TCPServer = null
var _peer: StreamPeerTCP = null
var _reader: PacketReader = null
var _out := PackedByteArray()
var _deadline_ms := 0
var _ping_token := 0
var _bucket := float(RATE_PER_SECOND)
var _bucket_ms := 0
var _table := {}
var _label_layer: CanvasLayer = null
## The view asked for again after a "too soon": wanted, when, and done once.
var _view_retry_wanted := false
var _view_retry_ms := 0
var _view_retried := false

# --- the setting ----------------------------------------------------------------

static func setting_on() -> bool:
	return bool(ClientSettings.get_value(SECTION, KEY_ON, false))

## What is wanted now: {"on", "port", "token_path"}.
static func wanted() -> Dictionary:
	var out := {"on": setting_on(), "port": int(ClientSettings.get_value(SECTION, KEY_PORT, BotBridgeProto.DEFAULT_PORT)),
		"token_path": BotBridgeProto.TOKEN_PATH}
	var env := OS.get_environment(ENV_ON)
	if env != "":
		out["on"] = true
		if env.is_valid_int() and int(env) > 1:
			out["port"] = int(env)
	if OS.get_environment(ENV_TOKEN) != "":
		out["token_path"] = OS.get_environment(ENV_TOKEN)
	if int(out["port"]) < 1024 or int(out["port"]) > 65535:
		out["port"] = BotBridgeProto.DEFAULT_PORT
	return out

## Makes `client`'s bridge what the setting says, at once: started when it is
## on and there is none (or the port changed), stopped and freed when it is
## off. NetClient calls it once at start; the Option window's Apply calls it.
static func apply(client: Node, want: Dictionary = {}) -> void:
	if want.is_empty():
		want = wanted()
	var have = client.bot_bridge
	if have != null and (not bool(want["on"]) or int(have.port) != int(want["port"])):
		have.shut_down("the bridge was turned off")
		client.bot_bridge = null
		have = null
	if not bool(want["on"]) or have != null:
		return
	var bridge := BotBridge.new()
	bridge.name = NODE_NAME
	bridge.net = client
	bridge.port = int(want["port"])
	bridge.token_path = String(want["token_path"])
	if not bridge.start():
		bridge.free()
		return
	client.bot_bridge = bridge
	client.add_child(bridge)

## Starts listening. False (and nothing is left open) when the token cannot
## be made or the port cannot be bound.
func start() -> bool:
	if BotBridgeProto.ensure_token(token_path) == "":
		push_warning("BotBridge: the token file could not be written -- the bridge stays off")
		return false
	_server = TCPServer.new()
	var err := _server.listen(port, BotBridgeProto.HOST)
	if err != OK:
		push_warning("BotBridge: cannot listen on %s:%d (%s) -- the bridge stays off" % [BotBridgeProto.HOST, port, error_string(err)])
		_server = null
		return false
	_table = BotRequests.table()
	if net != null and net.has_method("register_handler"):
		# The server's answers this client has no other reader for.
		net.register_handler(BotBridgeProto.OP_BOT_ANSWER, func(_d: PackedByteArray) -> void: pass)
		net.register_handler(BotBridgeProto.OP_VIEW_AGAIN_ANSWER, func(_d: PackedByteArray) -> void: pass)
	print("BotBridge: listening on %s:%d" % [BotBridgeProto.HOST, port])
	return true

## The setting went off (or the client quits): the program is told, the
## server is told, the listener closes and the node goes.
func shut_down(why: String) -> void:
	_end(why, true)
	if _server != null:
		_server.stop()
		_server = null
	print("BotBridge: stopped (%s)" % why)
	if is_inside_tree():
		queue_free()

func _exit_tree() -> void:
	if _server != null:
		_end("the client is closing", true)
		_server.stop()
		_server = null

func is_attached() -> bool:
	return state == State.ATTACHED

func is_listening() -> bool:
	return _server != null and _server.is_listening()

# --- NetClient's two hooks -------------------------------------------------------

## Every frame NetClient dispatches, before the client reads it. Attached,
## it goes to the program as it came; while the server's answer to the bot
## hello is awaited, that answer (or the ping's echo behind it) decides the
## attach and is not passed on.
func tap(p: Packet) -> void:
	if state == State.ATTACHED:
		_queue(p.opcode, p.data)
		if p.opcode == BotBridgeProto.OP_VIEW_AGAIN_ANSWER and p.data.size() == 2 and p.data[1] == BotBridgeProto.VIEW_TOO_SOON and not _view_retried:
			_view_retried = true
			_view_retry_wanted = true
	elif state == State.AWAIT_SERVER:
		if p.opcode == BotBridgeProto.OP_BOT_ANSWER:
			var a := BotBridgeProto.decode_bot_answer(p.data)
			if a.is_empty():
				return
			if int(a["verdict"]) == BotBridgeProto.BOT_VERDICT_ACCEPTED:
				_attached(true)
			else:
				print("BotBridge: the server refused the bot (verdict %d)" % int(a["verdict"]))
				_refuse_attach(BotBridgeProto.VERDICT_SERVER_REFUSED, int(a["verdict"]))
		elif p.opcode == ActionNet.OP_PING_ECHO and ActionNet.decode_ping_echo(p.data) == _ping_token:
			# The ping sent behind the hello came back with no answer to the
			# hello before it: this server does not know of bots.
			_attached(false)

## The client has reported its load done (0x3012) after a world entry or a
## zone change: the program is told where the character is now.
func arrived() -> void:
	if state == State.ATTACHED:
		_send_arrival()

# --- the frame loop ---------------------------------------------------------------

func _process(_delta: float) -> void:
	poll(Time.get_ticks_msec())

## One frame's work at `now` (msec); a test calls it with its own clock.
func poll(now: int) -> void:
	if _server == null:
		return
	_accept(now)
	if _peer == null:
		return
	_peer.poll()
	if _peer.get_status() != StreamPeerTCP.STATUS_CONNECTED:
		_end("the program's connection closed", false)
		return
	match state:
		State.AWAIT_ATTACH:
			var p := _reader.poll(_peer)
			if p != null:
				_on_attach(p, now)
			elif now >= _deadline_ms:
				_refuse_attach(BotBridgeProto.VERDICT_UNREADABLE, 0)
		State.AWAIT_SERVER:
			if now >= _deadline_ms:
				# Neither an answer nor the ping's echo: the server is told
				# the bot is off, in case the hello is read after all.
				_send_hello(false)
				_refuse_attach(BotBridgeProto.VERDICT_NOT_IN_WORLD, 0)
		State.ATTACHED:
			if _world() == null or not _connected():
				_end("the character left the world", true)
				return
			_refill(now)
			if _view_retry_wanted:
				_view_retry_wanted = false
				_view_retry_ms = now + VIEW_RETRY_MS
			elif _view_retry_ms > 0 and now >= _view_retry_ms:
				_view_retry_ms = 0
				net._send(BotBridgeProto.OP_VIEW_AGAIN, PackedByteArray([1]))
			while state == State.ATTACHED:
				var p := _reader.poll(_peer)
				if p == null:
					break
				_on_request(p)
	_flush()

func _accept(now: int) -> void:
	while _server.is_connection_available():
		var c := _server.take_connection()
		if c == null:
			return
		if _peer != null:
			# One program at a time: answered at once, its ATTACH unread.
			c.put_data(Packet.new(BotBridgeProto.OP_ATTACHED, BotBridgeProto.encode_attached(BotBridgeProto.VERDICT_BUSY)).encode())
			c.disconnect_from_host()
			continue
		c.set_no_delay(true)
		_peer = c
		_reader = PacketReader.new()
		_out = PackedByteArray()
		state = State.AWAIT_ATTACH
		_deadline_ms = now + ATTACH_TIMEOUT_MS

func _on_attach(p: Packet, now: int) -> void:
	var a := BotBridgeProto.decode_attach(p.data) if p.opcode == BotBridgeProto.OP_ATTACH else {}
	if a.is_empty() or int(a["version"]) != BotBridgeProto.VERSION or int(a["kind"]) != BotBridgeProto.KIND_BESIDE_CLIENT:
		_refuse_attach(BotBridgeProto.VERDICT_UNREADABLE, 0)
		return
	var token := BotBridgeProto.ensure_token(token_path)
	if token == "" or not BotBridgeProto.same_proof(a["proof"], BotBridgeProto.proof(token)):
		print("BotBridge: an attach with the wrong token was refused")
		_refuse_attach(BotBridgeProto.VERDICT_WRONG_TOKEN, 0)
		return
	if _world_block(_world()) != "" or int(net.own_character_id) < 0:
		_refuse_attach(BotBridgeProto.VERDICT_NOT_IN_WORLD, 0)
		return
	# The server is asked first: the hello, and a ping behind it whose echo
	# always comes, so a server that does not know the hello is told apart.
	_ping_token = (randi() & 0x3fffffff) | 0x40000000
	_send_hello(true)
	net.send_ping(_ping_token)
	state = State.AWAIT_SERVER
	_deadline_ms = now + SERVER_TIMEOUT_MS

func _attached(knows: bool) -> void:
	server_knows = knows
	_queue(BotBridgeProto.OP_ATTACHED, BotBridgeProto.encode_attached(BotBridgeProto.VERDICT_ATTACHED))
	state = State.ATTACHED
	_bucket = float(RATE_PER_SECOND)
	_bucket_ms = Time.get_ticks_msec()
	_send_arrival()
	# The players, NPCs and COS already in view (docs/protocol/view_again.md):
	# the server sends their spawns again, to this session only.
	net._send(BotBridgeProto.OP_VIEW_AGAIN, PackedByteArray([1]))
	_show_label(true)
	print("BotBridge: a program is attached (the server %s)" % ("accepted the bot" if knows else "does not know of bots"))
	_flush()

## ATTACHED with a verdict other than 1, then the connection closes; the
## listener stays for another try.
func _refuse_attach(verdict: int, detail: int) -> void:
	_queue(BotBridgeProto.OP_ATTACHED, BotBridgeProto.encode_attached(verdict, detail))
	_close_peer()

## The attach, or the attempt, is over: the program is sent DETACH when
## `tell` and it was attached, the server the hello with state 0 when it was
## told state 1, and the connection closes.
func _end(why: String, tell: bool) -> void:
	if _peer == null:
		return
	var was := state
	if was == State.ATTACHED and tell:
		_queue(BotBridgeProto.OP_DETACH, PackedByteArray())
	if was == State.ATTACHED or was == State.AWAIT_SERVER:
		_send_hello(false)
	if was == State.ATTACHED:
		print("BotBridge: the program is detached (%s)" % why)
	_close_peer()

func _close_peer() -> void:
	if _peer != null:
		_flush()
		_peer.disconnect_from_host()
	_peer = null
	_reader = null
	_out = PackedByteArray()
	state = State.IDLE
	server_knows = false
	_view_retry_wanted = false
	_view_retry_ms = 0
	_view_retried = false
	_show_label(false)

func _send_hello(on: bool) -> void:
	if _connected():
		net._send(BotBridgeProto.OP_BOT_HELLO, BotBridgeProto.encode_bot_hello(on))

func _connected() -> bool:
	return net != null and bool(net.is_connected_to_server())

# --- requests ---------------------------------------------------------------------

func _refill(now: int) -> void:
	_bucket = minf(float(RATE_PER_SECOND), _bucket + float(now - _bucket_ms) * float(RATE_PER_SECOND) / 1000.0)
	_bucket_ms = now

func _on_request(p: Packet) -> void:
	if p.opcode == BotBridgeProto.OP_DETACH:
		_end("the program said it stops", false)
		return
	if _bucket < 1.0:
		_refused(p.opcode, BotBridgeProto.REASON_NOT_NOW, "too fast")
		return
	_bucket -= 1.0
	if not _table.has(p.opcode):
		_refused(p.opcode, BotBridgeProto.REASON_NO_ENTRY)
		return
	var w = _world()
	var block := _world_block(w)
	if block != "":
		_refused(p.opcode, BotBridgeProto.REASON_NOT_NOW, block)
		return
	var entry: Array = _table[p.opcode]
	var r: Dictionary = (entry[1] as Callable).call(p.data)
	if r.is_empty():
		_refused(p.opcode, BotBridgeProto.REASON_UNREADABLE)
		return
	var no := String((entry[2] as Callable).call(w, net, r))
	if no != "":
		_refused(p.opcode, BotBridgeProto.REASON_NOT_NOW, no)

func _refused(opcode: int, reason: int, detail: String = "") -> void:
	_queue(BotBridgeProto.OP_REFUSED, BotBridgeProto.encode_refused(opcode, reason, detail))

# --- the world ----------------------------------------------------------------------

## The world scene (World3D), null when the client is not in it.
func _world():
	if world_override != null:
		return world_override
	if not is_inside_tree():
		return null
	var scene := get_tree().current_scene
	if scene != null and scene.has_method("_issue_walk"):
		return scene
	for n in get_tree().root.get_children():
		if n.has_method("_issue_walk"):
			return n
	return null

## Why nothing can be asked of the world now, "" when it can.
func _world_block(w) -> String:
	if w == null or not _connected() or String(net.current_character_name) == "":
		return "the character is not in the world"
	if w.player == null:
		return "the character is not in the world"
	if w._loading_screen != null or bool(w._ready_report.armed):
		return "the client is loading"
	return ""

func _send_arrival() -> void:
	var w = _world()
	if w == null or w.player == null:
		return
	var at: Vector3 = w.player.position
	var hp := 0
	var max_hp := 0
	if w._hud_player_info != null:
		hp = int(w._hud_player_info.hp_now)
		max_hp = int(w._hud_player_info.hp_max)
	if max_hp <= 0:
		hp = int(w._last_enter_world_hp)
		max_hp = int(w._last_enter_world_max_hp)
	# [0, 2 pi): a turn that is 2 pi as an f32 is 0.
	var heading := RemoteFacing.heading_of_yaw(w.player.rotation.y, 0.0)
	if heading >= 6.283185:
		heading = 0.0
	_queue(BotBridgeProto.OP_ARRIVAL, BotBridgeProto.encode_arrival(String(net.current_character_name),
		int(net.own_character_id), String(net.current_zone), String(net.view_frame),
		Vector3(at.x, float(net.wire_y(at.y)), at.z), heading,
		hp, max_hp, server_knows))

# --- the wire to the program ----------------------------------------------------------

func _queue(opcode: int, data: PackedByteArray) -> void:
	if _peer == null:
		return
	_out.append_array(Packet.new(opcode, data).encode())
	if _out.size() > MAX_BACKLOG:
		push_warning("BotBridge: the program does not read (%d bytes wait) -- dropped" % _out.size())
		_out = PackedByteArray()
		_end("the program does not read", false)

## Sends what waits, as much as the socket takes now; never blocks the frame.
func _flush() -> void:
	if _peer == null or _out.is_empty():
		return
	_peer.poll()
	if _peer.get_status() != StreamPeerTCP.STATUS_CONNECTED:
		return
	var res := _peer.put_partial_data(_out)
	if int(res[0]) != OK:
		return
	var sent := int(res[1])
	if sent >= _out.size():
		_out = PackedByteArray()
	elif sent > 0:
		_out = _out.slice(sent)

# --- the label ------------------------------------------------------------------------

## "Bot attached", top centre, on its own layer over everything the client
## draws, for as long as a program is attached.
func _show_label(on: bool) -> void:
	if not on:
		if _label_layer != null and is_instance_valid(_label_layer):
			_label_layer.queue_free()
		_label_layer = null
		return
	if _label_layer != null or not is_inside_tree():
		return
	_label_layer = CanvasLayer.new()
	_label_layer.name = "BotAttachedLayer"
	_label_layer.layer = 120
	var label := Label.new()
	label.name = "BotAttachedLabel"
	label.text = LABEL_TEXT
	label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	label.add_theme_color_override("font_color", Color(1.0, 0.85, 0.2))
	label.add_theme_color_override("font_outline_color", Color.BLACK)
	label.add_theme_constant_override("outline_size", 4)
	label.set_anchors_preset(Control.PRESET_CENTER_TOP)
	label.grow_horizontal = Control.GROW_DIRECTION_BOTH
	# Under the target window, which has the top centre.
	label.position.y = 90.0
	_label_layer.add_child(label)
	add_child(_label_layer)

## QA and tests: whether the label is on the screen.
func label_shown() -> bool:
	return _label_layer != null and is_instance_valid(_label_layer)
