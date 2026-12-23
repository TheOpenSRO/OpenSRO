extends Node
class_name FlagwarUi

## Round 1041: Capture the Flag in the client
## (docs/protocol/capture_the_flag.md): Event So-Ok's line, the news' texts,
## the match's clock and the two locked doors. World3D makes one
## (_wire_flagwar); the bytes are FlagwarNet's. READ c:0x4f8890 unless a line
## says otherwise.

const KEY_REQUEST := "flagwar_request"
const MANAGER := "NPC_CH_EVENT_KISAENG1"
## The codenames of the key, the flag and the poles begin with this.
const OBJECT := "NPC_EVENT_FLAGWAR_"
const WORK_SECONDS := 5
const REVIVE_SECONDS := 30
## The doors by their event zone's id: where they stand in the dungeon (world
## x, z). MEASURED: the passage is 96 wide; the line across it is a little
## wider, as the server's (session/capflag_match.go).
static var DOORS := {232: Vector2(619.77, 101.99), 233: Vector2(1299.85, 102.54)}
const DOOR_HALF := 60.0
## The camps' doors (MEASURED on the map's floors): x, and the x direction that
## leads out. They are left and never entered (round 1043).
static var CAMP_DOORS := [Vector2(1921.3, -1.0), Vector2(-2.0, 1.0)]

var world: Node
## So-Ok's byte of the last select, and whether the last request signed up.
var menu := 0
var team := FlagwarNet.TEAM_NONE
var clock: ArenaClock
## Whether the map has the doors, and those that are open.
var doors := false
var opened := {}
var lines: PackedStringArray = []
var send: Callable

func setup(w: Node) -> void:
	world = w
	NetClient.register_handler(FlagwarNet.OP_NEWS, on_news)

func _exit_tree() -> void:
	NetClient.register_handler(FlagwarNet.OP_NEWS, func(_d: PackedByteArray) -> void: pass)
	set_team(FlagwarNet.TEAM_NONE)
	world = null

## So-Ok's line for its byte (c:0x6f8560).
static func services(m: int) -> Array:
	match m:
		FlagwarNet.MENU_JOIN:
			return [NpcServiceReader.Service.new(KEY_REQUEST, "\"Capture the Flag\" Match Registration", "UIIT_MSG_FLAGWAR_GAME_JOIN_REQ")]
		FlagwarNet.MENU_CANCEL:
			return [NpcServiceReader.Service.new(KEY_REQUEST, "Cancel \"Capture the Flag\" Match Registration", "UIIT_MSG_FLAGWAR_GAME_JOIN_REQ_CANCEL")]
	return []

## A line chosen in the talk box; true when it was the event's (c:0x703767).
func handle_service(key: String) -> bool:
	if key != KEY_REQUEST:
		return false
	if menu == FlagwarNet.MENU_JOIN and int(world.get("_player_level")) < FlagwarNet.MIN_LEVEL:
		_line("UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR")
		return true
	world.call("hide_npc_talk_silently")
	print("FLAGWAR sent 0x74B2")
	if send.is_valid():
		send.call(FlagwarNet.OP_REQUEST, PackedByteArray())
	else:
		NetClient.call("_send", FlagwarNet.OP_REQUEST, PackedByteArray())
	world.call("end_npc_talk")
	return true

func _text(key: String) -> String:
	return String(world.call("_resolve_any_text", key, key)) if world != null else key

func _line(key: String, values: Array = []) -> void:
	var text := ArenaNet.fill(_text(key), values)
	lines.append(text)
	if lines.size() > 40:
		lines = lines.slice(lines.size() - 40)
	print("FLAGWAR line %s" % text)
	if world != null:
		world.call("_log_system", text, HudSystemMessage.TYPE_ALWAYS)

## A news' text. READ c:0x4f8a4a: the large notice in the middle of the screen
## (c:0x77b5b0), the match's result too; the two "you cannot enter now" codes
## alone are a system line (c:0x4f9017). The system line under every notice is
## OURS, to read again later.
func _say(key: String, values: Array = []) -> void:
	_line(key, values)
	if world != null:
		world.call("_show_banner", "gm_notice", ArenaNet.fill(_text(key), values))

func on_news(payload: PackedByteArray) -> void:
	var n := FlagwarNet.decode(payload)
	if n.is_empty():
		print("FLAGWAR news not read: %s" % payload.hex_encode())
		return
	var what := int(n["what"])
	if FlagwarNet.NEWS_KEYS.has(what):
		_say(String(FlagwarNet.NEWS_KEYS[what]))
	match what:
		FlagwarNet.BEGIN:
			_start_clock(FlagwarNet.LENGTH_MS)
		FlagwarNet.ENDED, FlagwarNet.CLOSED:
			_stop_clock()
		FlagwarNet.WORKING:
			_bar(int(n["uid"]), WORK_SECONDS)
		FlagwarNet.PERSONAL:
			_on_personal(n)

func _on_personal(n: Dictionary) -> void:
	var sub := int(n["sub"])
	if FlagwarNet.LINE_KEYS.has(sub):
		if sub == 0x14 or sub == 0x15:
			_line(String(FlagwarNet.LINE_KEYS[sub]))
		else:
			_say(String(FlagwarNet.LINE_KEYS[sub]))
		return
	match sub:
		FlagwarNet.SUB_DONE:
			_say("UIIT_MSG_FLAGWAR_GAME_JOIN_CANCEL" if menu == FlagwarNet.MENU_CANCEL else "UIIT_MSG_FLAGWAR_GAME_JOIN_SUCCES")
		FlagwarNet.SUB_FLAG_OURS:
			_say("UIIT_MSG_FLAGWAR_PICKUP_FLAG_OURTEAM", [String(n["name"])])
		FlagwarNet.SUB_KEY:
			opened[int(n["door"])] = true
			if int(n["team"]) == team:
				_say("UIIT_MSG_FLAGWAR_PICKUP_MASTERKEY", [String(n["name"])])
		FlagwarNet.SUB_PLANTED:
			if int(n["team"]) == team:
				_say("UIIT_MSG_FLAGWAR_FLAG_MISSION_CLEAR", [String(n["name"])])
			else:
				_say("UIIT_MSG_FLAGWAR_FLAG_MISSION_FAIL")
		FlagwarNet.SUB_CLOCK:
			_start_clock(FlagwarNet.LENGTH_MS - int(n["played"]))
		FlagwarNet.SUB_REVIVE:
			# The original counts it down in a small window of its own
			# (c:0x63b6e0); here it is the line and the bar over the body.
			_say("UIIT_MSG_FLAGWAR_GO_TO_ZONE")
			_bar(NetClient.own_character_id & 0xffffffff, REVIVE_SECONDS)
		FlagwarNet.SUB_TEAM:
			set_team(int(n["team"]), bool(n["doors"]))

func _bar(uid: int, seconds: int) -> void:
	var bars = world.get("_strip_bars") if world != null else null
	if bars != null:
		bars.start(uid, seconds, Time.get_ticks_msec())

## The own team, known to the net layer for the hostility rule and the marks.
func set_team(t: int, on_map: bool = false) -> void:
	NetClient.own_team = t
	doors = on_map and t != FlagwarNet.TEAM_NONE
	if t == team:
		return
	team = t
	opened.clear()
	if t == FlagwarNet.TEAM_NONE:
		_stop_clock()
	var marks = world.get("_free_pvp_ui") if world != null else null
	if marks != null and is_instance_valid(marks):
		marks.update_marks()

func _start_clock(left_ms: int) -> void:
	if clock == null:
		var b := world.get("_ui_builder") as UiBuilder if world != null else null
		if b == null:
			return
		var c := ArenaClock.new()
		if not c.build(b):
			c.free()
			return
		clock = c
		clock.sounded.connect(func() -> void: SoundTable.play_file(ArenaClock.SOUND, _own_place()))
		var hud := world.get("ui_control") as Control
		hud.add_child(clock)
		ArenaUi.place_clock(clock, b)
	clock.start(left_ms, Time.get_ticks_msec())

func _stop_clock() -> void:
	if clock != null and is_instance_valid(clock):
		clock.queue_free()
	clock = null

func _own_place() -> Vector3:
	var p = world.get("player") if world != null else null
	return (p as Node3D).global_position if p != null and is_instance_valid(p) else Vector3.ZERO

## Where a step from `from` to `to` (dungeon points) ends at a locked door: {}
## when it crosses none, else {"at"} as DoorBlock.stop gives it.
func door_stop(from: Vector3, to: Vector3) -> Dictionary:
	if not doors:
		return {}
	var a := Vector2(from.x, from.z)
	var b := Vector2(to.x, to.z)
	if a == b:
		return {}
	for id in DOORS:
		if opened.has(id):
			continue
		var c: Vector2 = DOORS[id]
		var t := DoorBlock.crossing(a, b, c - Vector2(DOOR_HALF, 0), c + Vector2(DOOR_HALF, 0))
		if t >= 0.0:
			return {"at": from.lerp(to, t - minf(t, DoorBlock.NUDGE / a.distance_to(b)))}
	for d: Vector2 in CAMP_DOORS:
		if (b.x - a.x) * d.y > 0.0:
			continue
		var t := DoorBlock.crossing(a, b, Vector2(d.x, -DOOR_HALF), Vector2(d.x, DOOR_HALF))
		if t >= 0.0:
			return {"at": from.lerp(to, t - minf(t, DoorBlock.NUDGE / a.distance_to(b)))}
	return {}
