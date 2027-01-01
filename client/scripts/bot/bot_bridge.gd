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
##
## Round 912: this file is the socket's half -- the listener, the token, the
## ATTACH / ATTACHED / DETACH messages and the program's connection. What a
## bot's host does whatever its transport (the server's verdict, the request
## table, the rate, the refusals, the ARRIVAL payload, the view asked again,
## the label) is BotHost, which the built-in bot (BotBuiltin) uses too. One
## bot at a time: while the built-in bot is on, a program is answered
## ATTACHED 5.

## How long a connection may take to send its ATTACH, and the server to
## answer the bot hello or the ping behind it (OURS).
const ATTACH_TIMEOUT_MS := 5000
const SERVER_TIMEOUT_MS := BotHost.SERVER_TIMEOUT_MS
## Requests a second: a bucket of this many, refilled at this many a second.
const RATE_PER_SECOND := BotHost.RATE_PER_SECOND
## The server sends the view again at most once in 5 s a session
## (session.ViewAgainInterval). Answered "too soon" -- a program that
## attached again within that time -- the client asks once more this long
## after.
const VIEW_RETRY_MS := BotHost.VIEW_RETRY_MS
## What may wait for a program that does not read before it is dropped.
const MAX_BACKLOG := 4 * 1024 * 1024
const NODE_NAME := "BotBridge"
const LABEL_TEXT := "bot.label_attached"
const SECTION := "bot"
const KEY_ON := "bridge"
const KEY_PORT := "bridge_port"
## QA only (the render box's lanes share one user folder): the listener on
## without the settings file -- "1" for the default port, else the port --
## and the token file's path.
const ENV_ON := "TRUESRO_QA_BOT_BRIDGE"
const ENV_TOKEN := "TRUESRO_QA_BOT_TOKEN"

enum State { IDLE, AWAIT_ATTACH, AWAIT_SERVER, ATTACHED }

## What every host of a bot does (round 912).
var host := BotHost.new()
## NetClient (or a test's stand-in).
var net: Node = null:
	set(v):
		net = v
		host.net = v
var port := BotBridgeProto.DEFAULT_PORT
var token_path := BotBridgeProto.TOKEN_PATH
## Tests: the world to act on, in place of the tree's.
var world_override = null:
	set(v):
		world_override = v
		host.world_override = v
var state: int = State.IDLE
## Whether the server answered the bot hello of this attach.
var server_knows: bool:
	get:
		return host.server_knows

var _server: TCPServer = null
var _peer: StreamPeerTCP = null
var _reader: PacketReader = null
var _out := PackedByteArray()
var _deadline_ms := 0

func _init() -> void:
	host.owner = self
	host.kind = BotBridgeProto.KIND_BESIDE_CLIENT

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
	# The request table, and the server's answers this client has no other
	# reader for.
	host.setup()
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

## A program is attached or being attached: the built-in bot does not start
## meanwhile (round 912).
func is_busy() -> bool:
	return state != State.IDLE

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
		host.saw(p)
	elif state == State.AWAIT_SERVER:
		match host.judge(p):
			BotHost.Verdict.ACCEPTED:
				_attached(true)
			BotHost.Verdict.UNKNOWN:
				_attached(false)
			BotHost.Verdict.REFUSED:
				print("BotBridge: the server refused the bot (verdict %d)" % host.refused_verdict)
				_refuse_attach(BotBridgeProto.VERDICT_SERVER_REFUSED, host.refused_verdict)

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
			if host.asked_too_long(now):
				# Neither an answer nor the ping's echo: the server is told
				# the bot is off, in case the hello is read after all.
				host.send_hello(false)
				_refuse_attach(BotBridgeProto.VERDICT_NOT_IN_WORLD, 0)
		State.ATTACHED:
			var w = host.world()
			if w == null or not host.connected():
				_end("the character left the world", true)
				return
			host.tick(now)
			var speed := host.speed_update(w)
			if speed != null:
				_queue(speed.opcode, speed.data)
			var stand := host.stand_update(w, now)
			if stand != null:
				_queue(stand.opcode, stand.data)
			while state == State.ATTACHED:
				var p := _reader.poll(_peer)
				if p == null:
					break
				_on_request(p)
	_flush()

## Whether the client's built-in bot holds the character (round 912).
func _builtin_busy() -> bool:
	var other = net.get("bot_builtin") if net != null else null
	return other != null and is_instance_valid(other) and bool(other.is_busy())

func _accept(now: int) -> void:
	while _server.is_connection_available():
		var c := _server.take_connection()
		if c == null:
			return
		if _peer != null or _builtin_busy():
			# One bot at a time: answered at once, its ATTACH unread.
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
	if host.world_block(host.world()) != "" or int(net.own_character_id) < 0:
		_refuse_attach(BotBridgeProto.VERDICT_NOT_IN_WORLD, 0)
		return
	# The server is asked first (BotHost.ask_server).
	host.ask_server(now)
	state = State.AWAIT_SERVER

func _attached(knows: bool) -> void:
	host.begin(knows)
	_queue(BotBridgeProto.OP_ATTACHED, BotBridgeProto.encode_attached(BotBridgeProto.VERDICT_ATTACHED))
	state = State.ATTACHED
	_send_arrival()
	host.ask_view()
	host.show_label(true, Locale.t(LABEL_TEXT))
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
		host.send_hello(false)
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
	host.reset()
	host.show_label(false)

# --- requests ---------------------------------------------------------------------

func _on_request(p: Packet) -> void:
	if p.opcode == BotBridgeProto.OP_DETACH:
		_end("the program said it stops", false)
		return
	var refusal := host.request(p)
	if not refusal.is_empty():
		_queue(BotBridgeProto.OP_REFUSED, refusal)

func _send_arrival() -> void:
	var payload := host.arrival()
	if not payload.is_empty():
		_queue(BotBridgeProto.OP_ARRIVAL, payload)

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

## QA and tests: whether the label is on the screen.
func label_shown() -> bool:
	return host.label_shown()
