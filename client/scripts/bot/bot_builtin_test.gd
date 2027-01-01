extends SceneTree

## Round 912 (OURS): the client's built-in bot (docs/protocol/bot_bridge.md,
## "The built-in bot") without the library: a GDScript stand-in with
## OBotEmbedded's methods drives BotBuiltin through a stand-in world and
## NetClient (bot_bridge_test.gd's). The hello with kind 3 and each verdict,
## a start the library refuses, the profile file, requests carried out and
## refused, the frames fed, the ARRIVAL after a loading screen, the stop on
## leaving, one bot at a time both ways (against a real BotBridge and a
## loopback connection), nothing at all with no library, and -- when the box
## has the archive -- the Bot window and the System menu's row.
##
##   godot --headless --path client --script res://scripts/bot/bot_builtin_test.gd

const T := preload("res://scripts/bot/bot_bridge_test.gd")
const P := preload("res://scripts/bot/bot_bridge_proto.gd")
const MEDIA := "/opt/sro-files/client/Media.pk2"
const PROFILE := "user://r912_builtin_test.toml"
const TOKEN_FILE := "user://r912_builtin_test.token"

var _failures := 0
var _now := 100000

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok   ", msg)
	else:
		_failures += 1
		print("FAIL ", msg)

var _ran := false

func _process(_delta: float) -> bool:
	if _ran:
		return false
	_ran = true
	_run()
	return false

func _run() -> void:
	_test_proto()
	_test_no_library()
	_test_verdicts()
	_test_start()
	_test_server_profile()
	_test_profile_of_each_character()
	_test_packs()
	_test_frames_and_requests()
	_test_arrival_and_leaving()
	_test_one_bot()
	_test_stats()
	_test_alerts()
	_test_going()
	_test_map_trip()
	_test_stand()
	await _test_window()
	OBotLibrary.override = null
	DirAccess.remove_absolute(ProjectSettings.globalize_path(PROFILE))
	DirAccess.remove_absolute(ProjectSettings.globalize_path(TOKEN_FILE))
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

# --- stand-ins ------------------------------------------------------------------

class Net:
	extends T.FakeNet
	var account_name := "ann"
	var bot_builtin: Node = null

## OBotEmbedded's methods as round 912's library has them: records what it
## is given, returns what the test scripted.
class FakeBot912:
	extends RefCounted
	var api_number := 1
	var start_ok := true
	var error := ""
	var started := false
	var running := false
	var start_args: Array = []
	var fed := PackedByteArray()
	var feeds := 0
	var replies: Array = []
	var steps: Array = []
	var said: Array = []
	var fail_next_step := false
	var stops := 0
	## The real library reads the game files after start() comes back.
	var ready := true
	func is_ready() -> bool:
		return started and ready
	func api() -> int:
		return api_number
	func version() -> String:
		return "oBot stand-in"
	func start(profile: String, arrival: PackedByteArray, media: String, data: String) -> bool:
		start_args = [profile, arrival, media, data]
		if not start_ok:
			return false
		started = true
		return true
	func last_error() -> String:
		return error
	func is_started() -> bool:
		return started
	func feed(frames: PackedByteArray) -> void:
		feeds += 1
		fed.append_array(frames)
	func step(now: int) -> PackedByteArray:
		steps.append(now)
		if fail_next_step:
			started = false
			error = "the stand-in broke"
			return PackedByteArray()
		return replies.pop_front() if not replies.is_empty() else PackedByteArray()
	func set_running(on: bool) -> void:
		running = on
	func is_running() -> bool:
		return running
	func behaviours() -> PackedStringArray:
		return PackedStringArray(["hunt", "loot"]) if is_ready() else PackedStringArray()
	func take_lines() -> PackedStringArray:
		var out := PackedStringArray(said)
		said.clear()
		return out
	func stop() -> void:
		started = false
		stops += 1

## Round 919: the library with stats() too.
class FakeBot919:
	extends FakeBot912
	var figures := PackedStringArray()
	var stats_calls := 0
	func stats() -> PackedStringArray:
		stats_calls += 1
		return figures

## Round 916: the library with example_profile() and check_profile() too
## (bot_profile_editor_test.gd drives them). A text that holds "[wrong" is
## refused, unless the test scripted a verdict for the text.
class FakeBot:
	extends FakeBot919
	var example := "# The stand-in's example.\n".repeat(40) + "[hunt]\nmonsters = \"any\"\n\n[loot]\n"
	var check_args: Array = []
	var folder := ""
	func set_folder(path: String) -> void:
		folder = path
	var verdict_for := {}
	func example_profile() -> String:
		return example
	func check_profile(text: String, media: String, data: String) -> String:
		check_args.append([text, media, data])
		if verdict_for.has(text):
			return String(verdict_for[text])
		return "the profile: the stand-in was told this is wrong" if text.contains("[wrong") else ""

## Round 928: a library that goes somewhere (oBot 0.2.0's calls).
class FakeGoer:
	extends FakeBot
	var asked: Array = []
	var words := "no order"
	func go_to_dungeon(region: int, x: float, z: float) -> String:
		asked.append(["dungeon", region, x, z])
		words = "on the way"
		return "going to dungeon"
	func go_to(x: float, y: float) -> String:
		asked.append(["place", x, y])
		words = "on the way"
		return "going to X %d, Y %d" % [int(x), int(y)]
	func go_to_monster(name: String) -> String:
		asked.append(["monster", name])
		if name == "nobody":
			return "error: no monster whose name holds \"nobody\" is put anywhere in your game files"
		words = "on the way"
		return "going where %s live: 3 place(s)" % name
	func stop_going() -> void:
		asked.append(["stop"])
		words = "stopped"
	func journey() -> String:
		return words

var _net: Net
var _world: T.FakeWorld
var _hud: T.FakeHud
var _b: BotBuiltin
## Every stand-in the host made, the newest last.
var _bots: Array = []
## What the next stand-in is made with.
var _next := {}

func _make() -> Object:
	var bot := FakeBot.new()
	for k in _next:
		bot.set(k, _next[k])
	_bots.append(bot)
	return bot

func _bot() -> FakeBot:
	return _bots.back() if not _bots.is_empty() else null

func _setup() -> void:
	_net = Net.new()
	_world = T.FakeWorld.new()
	_hud = T.FakeHud.new()
	_world._hud_panels = _hud
	_world._ground_items = T.FakeGround.new()
	_world._hud_player_info = T.FakeInfo.new()
	_world.player.position = Vector3(10.0, 3.0, -20.0)
	_world.player.rotation.y = 0.5
	_bots.clear()
	_next = {}
	root.add_child(_net)
	OBotLibrary.override = true
	BotBuiltin.apply(_net)
	_b = _net.bot_builtin
	_b.world_override = _world
	_b.make_bot = _make
	_b.profile_path = PROFILE
	_b.set_process(false)
	DirAccess.remove_absolute(ProjectSettings.globalize_path(PROFILE))

func _teardown() -> void:
	root.remove_child(_net)
	_world.player.free()
	_world.free()
	_hud.free()
	_net.free()
	OBotLibrary.override = null

## The bot on, accepted by the server; the handshake's frames taken off.
func _on() -> FakeBot:
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_net.sent.clear()
	_net.calls.clear()
	return _bot()

func _hellos() -> Array:
	var out: Array = []
	for s in _net.sent:
		if int(s[0]) == P.OP_BOT_HELLO:
			out.append(s[1])
	return out

## The frames in `bytes` as [[opcode, payload], ...].
func _frames(bytes: PackedByteArray) -> Array:
	var out: Array = []
	var at := 0
	while at + 6 <= bytes.size():
		var n := int(bytes.decode_u16(at))
		out.append([int(bytes.decode_u16(at + 2)), bytes.slice(at + 6, at + 6 + n)])
		at += 6 + n
	return out

func _refusals(bot: FakeBot) -> Array:
	var out: Array = []
	for f in _frames(bot.fed):
		if int(f[0]) == P.OP_REFUSED:
			out.append(P.decode_refused(f[1]))
	return out

# --- round 919: the run's figures ----------------------------------------------------

func _test_stats() -> void:
	_setup()
	_next = {"figures": PackedStringArray(["Time\t0:01", "Kills\t2", "not a figure"])}
	var bot := _on()
	_check(_b.stats.is_empty(), "figures: none before the first step")
	_b.poll(_now)
	_check(_b.stats == [["Time", "0:01"], ["Kills", "2"]], "the first step reads them; a line without a tab is passed over (%s)" % str(_b.stats))
	bot.figures = PackedStringArray(["Time\t0:02", "Kills\t3"])
	var calls := bot.stats_calls
	_b.poll(_now + BotBuiltin.STATS_EVERY_MS - 1)
	_check(bot.stats_calls == calls and _b.stats[1][1] == "2", "not read again within a second")
	_b.poll(_now + BotBuiltin.STATS_EVERY_MS)
	_check(_b.stats[1][1] == "3", "read again after a second")
	bot.figures = PackedStringArray(["Time\t0:03", "Kills\t4"])
	_b.toggle()
	_check(_b.state == BotBuiltin.State.OFF and _b.stats == [["Time", "0:03"], ["Kills", "4"]], "stopping reads them a last time, and they are kept")
	_on()
	_check(_b.stats.is_empty(), "a new start begins with none")
	_teardown()
	# Round 918's library has no stats(): none, and nothing else changes.
	_setup()
	_b.make_bot = func() -> Object: return FakeBot912.new()
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_b.poll(_now)
	_check(_b.state == BotBuiltin.State.ON and _b.stats.is_empty(), "a library without stats(): on, with no figures")
	_teardown()

## Round 935: a library with alerts (oBot 0.2.2's take_alerts()).
class FakeAlerter:
	extends FakeBot
	var alerts: Array = []
	func take_alerts() -> PackedStringArray:
		var out := PackedStringArray(alerts)
		alerts.clear()
		return out

func _test_alerts() -> void:
	_setup()
	var alerter := FakeAlerter.new()
	_b.make_bot = func() -> Object: return alerter
	_on()
	alerter.alerts = ["whisper\tAnn whispers: are you there?", "died\tthe character died"]
	_b.poll(_now)
	_check(_b.lines.has("Alert: Ann whispers: are you there?") and _b.lines.has("Alert: the character died"), "alerts: each in the log (%s)" % str(_b.lines))
	_check(_world.banners == [["warning", "oBot: Ann whispers: are you there?"], ["warning", "oBot: the character died"]], "and each up as the warning banner (%s)" % str(_world.banners))
	_b.poll(_now + 20)
	_check(_world.banners.size() == 2, "an alert is shown once")
	_teardown()
	# An older library has no take_alerts(): nothing, and nothing breaks.
	_setup()
	_on()
	_b.poll(_now)
	_check(_b.state == BotBuiltin.State.ON and _world.banners.is_empty(), "a library without alerts: on, with no banner")
	_teardown()

# --- the hello's bytes --------------------------------------------------------------

## Round 935: a library that also hunts where it goes (oBot 0.2.2's calls).
class FakeHunter:
	extends FakeGoer
	func go_to_hunt(x: float, y: float, radius: float) -> String:
		asked.append(["hunt", x, y, radius])
		words = "on the way"
		return "going to X %d, Y %d to hunt within %d of it" % [int(x), int(y), int(radius)]
	func go_to_area(name: String) -> String:
		asked.append(["area", name])
		words = "on the way"
		return "going to the hunting area %s" % name
	func areas() -> PackedStringArray:
		return PackedStringArray(["Mangyangs\t6811\t1197\t40\t10\t20"])

## Round 1195: a walk a wall ends is told to the bot, from where it ended.
func _test_stand() -> void:
	_setup()
	_world.player.position = Vector3(10.0, 3.0, -20.0)
	var bot := _on()
	_b.poll(_now)
	_b.poll(_now + 1000)
	var stops := func() -> Array: return _frames(bot.fed).filter(func(f): return f[0] == DestMoveNet.OP_MOVEMENT_STOP)
	_check(stops.call().is_empty(), "nothing is told of a character that stays where it arrived")
	var echo := PackedByteArray()
	echo.resize(16)
	echo.encode_u32(0, 4243)
	_b.tap(Packet.new(DestMoveNet.OP_MOVEMENT_ECHO, echo))
	_b.poll(_now + 1010)
	_b.poll(_now + 1300)
	_check(stops.call().is_empty(), "nor when another character walks")
	echo.encode_u32(0, 4242)
	_world._has_move_target = true
	_b.tap(Packet.new(DestMoveNet.OP_MOVEMENT_ECHO, echo))
	_world.player.position = Vector3(1000.0, 3.0, -20.0)
	_b.poll(_now + 1400)
	_b.poll(_now + 1900)
	_check(stops.call().is_empty(), "nor on the way")
	_world._has_move_target = false
	_b.poll(_now + 2000)
	_b.poll(_now + 2100)
	_check(stops.call().is_empty(), "nor before it has come to rest")
	_b.poll(_now + 2150)
	_b.poll(_now + 2900)
	var got: Array = stops.call()
	_check(got.size() == 1, "at rest it is told once (%d)" % got.size())
	if not got.is_empty():
		var s := DestMoveNet.decode_stop(got[0][1])
		var at := DestMoveNet.world_of_local(s.region, s.local.x, s.local.z, _net._spawn_frame)
		_check(s.error == "" and s.uid == 4242 and at.is_equal_approx(Vector2(1000.0, -20.0)) and s.local.y == 103.0,
			"the place, over a region's edge, at the wire's height (%s)" % str(at))
	# The server's word of a walk that the wall ended at once comes after it.
	_b.tap(Packet.new(DestMoveNet.OP_MOVEMENT_ECHO, echo))
	_b.poll(_now + 3000)
	_b.poll(_now + 3100)
	_check(stops.call().size() == 1, "a late echo waits for the rest again")
	_b.poll(_now + 3150)
	_check(stops.call().size() == 2, "and is answered with the same place")
	_world.player.position = Vector3(1030.0, 3.0, -20.0)
	_b.poll(_now + 3200)
	_b.poll(_now + 3400)
	_check(stops.call().size() == 3, "moved with no walk heard of, it is told too")
	_teardown()

func _test_map_trip() -> void:
	_setup()
	_world.gait_speed = 120.0
	var goer := FakeGoer.new()
	goer.ready = false
	_b.make_bot = func() -> Object: return goer
	_b.save_profile("[hunt]\n")
	_b.map_go_to(Vector2i(40, 20))
	_check(_b.state == BotBuiltin.State.ASKING and goer.asked.is_empty(), "map travel asks the server first")
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_b.map_go_to(Vector2i(-42, 35))
	_check(goer.start_args[0] == "" and goer.asked.is_empty(), "travel-only ignores the saved hunt and waits for readiness")
	goer.ready = true
	_b.poll(_now)
	_b.poll(_now + 1)
	var frames := _frames(goer.fed)
	_check(frames.size() == 1 and frames[0][0] == CosNet.OP_SPEED
		and CosNet.decode_speed(frames[0][1]) == {"uid": 4242, "walk": 16.0, "run": 120.0},
		"map travel gets the existing buff speed once before the first walk")
	_world.gait_speed = 50.0
	_b.poll(_now + 2)
	_b.poll(_now + 3)
	frames = _frames(goer.fed)
	_check(frames.size() == 2 and frames[1][0] == CosNet.OP_SPEED
		and CosNet.decode_speed(frames[1][1]).run == 50.0, "a slower gait updates the bot just once")
	# Server messages already carrying the new pace do not need a second
	# copy. A foot buff while riding must not change the mount's pace.
	var buff := PackedByteArray()
	buff.resize(SkillNet.BUFF_START_SIZE)
	buff.encode_s64(0, _net.own_character_id)
	buff.encode_u32(36, 90)
	_b.tap(Packet.new(SkillNet.OP_BUFF_START, buff))
	_world.gait_speed = 90.0
	_b.poll(_now + 4)
	_check(_frames(goer.fed).size() == 3, "a matching speed from a buff is not repeated")
	_net._spawn_dungeon = 0x8005
	_b.map_go_to(Vector2i(-400, 810), 0x8005)
	_check(goer.asked.pop_back() == ["dungeon", 0x8005, -400.0, 810.0], "a floor pick sends the region and world X/Z")
	_net._spawn_dungeon = -1
	buff.encode_u32(36, 75)
	_b.tap(Packet.new(SkillNet.OP_BUFF_START, buff))
	_b.poll(_now + 5)
	frames = _frames(goer.fed)
	_check(frames.size() == 5 and frames[4][0] == CosNet.OP_SPEED
		and CosNet.decode_speed(frames[4][1]).run == 90.0, "the active mount speed wins over foot speed")
	_check(goer.asked == [["place", -42.0, 35.0]], "only the latest map order, exactly once")
	goer.words = "there"
	_b.poll(_now + BotBuiltin.STATS_EVERY_MS)
	_check(not _b.is_busy() and goer.stops == 1 and _b.read_profile() == "[hunt]\n", "temporary run ends with the saved profile untouched")
	_on()
	_b.map_go_to(Vector2i(31, -21))
	_check(goer.start_args[0] == "[hunt]\n" and goer.asked.back() == ["place", 31.0, -21.0], "on: existing macro takes the order")
	goer.words = "there"
	_b.poll(_now + 3000)
	_check(_b.is_on(), "map arrival keeps a running macro on")
	_b.turn_off()
	_b.map_go_to(Vector2i(10, 10))
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 2, 1])))
	_check(not _b.is_busy(), "server refusal cancels the map request")
	_b.turn_off()
	_teardown()

## Round 928: going somewhere through the library; the journey read and told.
func _test_going() -> void:
	_setup()
	_check(BotBuiltin.place_of("6437 1029") == [6437.0, 1029.0] and BotBuiltin.place_of(" 6437, -1029.5 ") == [6437.0, -1029.5]
		and BotBuiltin.place_of("Mangyang") == [] and BotBuiltin.place_of("1 2 3") == [1.0, 2.0, 3.0] and BotBuiltin.place_of("1 2 3 4") == []
		and BotBuiltin.place_of("1 x 3") == [] and BotBuiltin.place_of("Tiger Girl") == [],
		"a place is two numbers, three with a radius; anything else is a name")
	_check(_b.go_to("Mangyang") == "error: start the macro first" and not _b.can_go_to(), "off: it says to start the macro")
	var goer := FakeGoer.new()
	_b.make_bot = func() -> Object: return goer
	_on()
	var seen := [0]
	_b.journey_changed.connect(func() -> void: seen[0] += 1)
	_check(_b.can_go_to(), "on, with a library that goes: it can")
	_check(_b.go_to(" 6437, 1029 ") == "going to X 6437, Y 1029" and goer.asked.back() == ["place", 6437.0, 1029.0], "X and Y go to the place (%s)" % str(goer.asked))
	_check(_b.journey == "on the way" and seen[0] == 1, "and the journey is read at once and told (%s, %d)" % [_b.journey, seen[0]])
	_check(_b.go_to("Mangyang") == "going where Mangyang live: 3 place(s)" and goer.asked.back() == ["monster", "Mangyang"], "a name goes where that monster lives")
	_check(_b.go_to("nobody").begins_with("error: no monster") and seen[0] == 1, "a refusal comes back in the library's words")
	_check(_b.go_to("   ") == "error: write the X and Y, or a monster's name" and goer.asked.size() == 3, "nothing written: refused before the library")
	_b.stop_going()
	_check(goer.asked.back() == ["stop"] and _b.journey == "stopped" and seen[0] == 2, "stopped, and told at once (%s)" % _b.journey)
	goer.words = "there"
	_now += BotBuiltin.STATS_EVERY_MS + 1
	_b.poll(_now)
	_check(_b.journey == "there" and seen[0] == 3, "the poll reads the journey with the figures (%s)" % _b.journey)
	_b.turn_off()
	_check(_b.journey == "" and seen[0] == 4, "off: no journey")
	_teardown()
	# A library before 0.2.0 cannot.
	_setup()
	_on()
	_check(not _b.can_go_to() and _b.go_to("Mangyang") == "error: this oBot cannot go somewhere (0.2.0 or later can)" and _b.journey == "",
		"a library without go_to: it says so")
	_b.turn_off()
	_teardown()
	# Round 935: to hunt there, and to a hunting area by its name.
	_setup()
	var hunter := FakeHunter.new()
	_b.make_bot = func() -> Object: return hunter
	_on()
	_check(_b.go_to("6811 1197 40") == "going to X 6811, Y 1197 to hunt within 40 of it" and hunter.asked.back() == ["hunt", 6811.0, 1197.0, 40.0],
		"three numbers: go there and hunt within the radius (%s)" % str(hunter.asked))
	_check(_b.is_area(" mangyangs ") and not _b.is_area("Mangyang"), "an area is known by its name, in any case")
	_check(_b.go_to("MANGYANGS") == "going to the hunting area MANGYANGS" and hunter.asked.back() == ["area", "MANGYANGS"],
		"an area's name goes to the area")
	_check(_b.go_to("Mangyang") == "going where Mangyang live: 3 place(s)" and hunter.asked.back() == ["monster", "Mangyang"],
		"any other name is a monster's")
	_b.turn_off()
	_teardown()
	# A library before 0.2.2 takes no radius.
	_setup()
	var plain := FakeGoer.new()
	_b.make_bot = func() -> Object: return plain
	_on()
	_check(_b.go_to("6811 1197 40") == "error: this oBot cannot hunt where it goes (0.2.2 or later can)" and plain.asked.is_empty(),
		"a library without go_to_hunt: it says so")
	_b.turn_off()
	_teardown()

func _test_proto() -> void:
	_check(P.encode_bot_hello(true, P.KIND_BUILTIN) == PackedByteArray([1, 3, 1]) and P.encode_bot_hello(false, P.KIND_BUILTIN) == PackedByteArray([1, 3, 0]),
		"the built-in bot's hello is version 1, kind 3 and the state")
	_check(P.encode_bot_hello(true) == PackedByteArray([1, 2, 1]), "the bridge's hello is still kind 2")

# --- no library, nothing ---------------------------------------------------------------

func _test_no_library() -> void:
	var net := Net.new()
	root.add_child(net)
	OBotLibrary.override = false
	BotBuiltin.apply(net)
	_check(net.bot_builtin == null and net.get_child_count() == 0 and net.sent.is_empty() and net.handlers.is_empty(),
		"no library: no built-in bot, no node, nothing sent, no handler")
	var nc = load("res://scripts/net/net_client.gd").new()
	_check(nc.bot_builtin == null, "NetClient has no built-in bot unless the library makes one")
	nc.qa_receive(0x000F, PackedByteArray([1, 1]))
	nc.free()
	# NEGATIVE: the same call with a library makes the node, off.
	OBotLibrary.override = true
	BotBuiltin.apply(net)
	var b = net.bot_builtin
	_check(b != null and b.get_parent() == net and b.name == "BotBuiltin" and b.state == BotBuiltin.State.OFF and not b.is_busy() and net.sent.is_empty(),
		"with a library: the node is NetClient's child, and off")
	_check(b.status_text() == "Off" and not b.host.label_shown() and b.bot == null, "off: the status is Off, no label, no bot object")
	BotBuiltin.apply(net)
	_check(net.bot_builtin == b and net.get_child_count() == 1, "applied again: the same one stays")
	root.remove_child(net)
	net.free()
	OBotLibrary.override = null

# --- the server's verdict ---------------------------------------------------------------

func _test_verdicts() -> void:
	_setup()
	# Never on by itself.
	_b.poll(_now)
	_b.arrived()
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_check(_b.state == BotBuiltin.State.OFF and _net.sent.is_empty() and _bots.is_empty(),
		"never on by itself: frames, an arrival and even an accepting answer start nothing")
	# The player's click: the server is asked first.
	_b.turn_on(_now)
	_check(_b.state == BotBuiltin.State.ASKING and _b.is_busy() and _b.status_text() == "Asking the server",
		"the player's click: the server is asked, the status says so")
	_check(_net.sent.size() == 2 and _net.sent[0] == [P.OP_BOT_HELLO, PackedByteArray([1, 3, 1])] and int(_net.sent[1][0]) == ActionNet.OP_PING,
		"asked with the bot hello 01 03 01 (kind 3) and a ping behind it")
	_check(_bots.is_empty() and not _b.host.label_shown(), "no bot object and no label until the server answers")
	var ping_token := ActionNet.decode_ping_echo(_net.sent[1][1])
	_b.tap(Packet.new(0x3015, PackedByteArray([1])))
	_b.tap(Packet.new(ActionNet.OP_PING_ECHO, ActionNet.encode_ping(ping_token + 1)))
	_check(_b.state == BotBuiltin.State.ASKING, "another frame, or another ping's echo, decides nothing")
	_b.turn_on(_now)
	_check(_net.sent.size() == 2, "a second click while asking asks nothing more")
	# Accepted.
	_net.sent.clear()
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	var bot := _bot()
	_check(_b.state == BotBuiltin.State.ON and _b.is_on() and bot != null and bot.started and bot.running and _b.status_text() == "On",
		"accepted: the bot is made, started and let run; the status is On")
	var arr := P.decode_arrival(bot.start_args[1])
	_check(arr.get("name") == "Asha" and arr.get("character_id") == 4242 and arr.get("zone") == "field" and arr.get("frame") == "97/168"
		and arr.get("x") == 10.0 and arr.get("y") == 103.0 and arr.get("z") == -20.0 and arr.get("hp") == 180 and arr.get("server_knows") == true,
		"start() is given the ARRIVAL payload: the character as the client has it, server knows 1")
	_check(bot.start_args[0] == "" and _net.sent == [[P.OP_VIEW_AGAIN, PackedByteArray([1])]],
		"then the server is asked for the view again (0x000E), and nothing else")
	var label = _b.get_node_or_null("BotAttachedLayer/BotAttachedLabel")
	_check(_b.host.label_shown() and label != null and label.text == "Bot on", "on: the label says Bot on")
	_check(bot.fed.is_empty(), "the frames before the verdict, and the verdict, are not the bot's")
	_b.turn_off()
	_check(_b.state == BotBuiltin.State.OFF and bot.stops == 1 and _hellos() == [PackedByteArray([1, 3, 0])] and not _b.host.label_shown() and _b.status_text() == "Off",
		"the player's click again: stop(), the hello 01 03 00, the label gone, the status Off")
	# Refused, each verdict.
	for row in [[2, "no bots here"], [3, "only the game's built-in bot is allowed here"], [4, "too many bots from this address"]]:
		_net.sent.clear()
		var before := _bots.size()
		_b.turn_on(_now)
		_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, row[0], 3])))
		_check(_b.state == BotBuiltin.State.OFF and _b.rest == BotBuiltin.Rest.REFUSED and _b.status_text() == "Stopped by the server's rule: %s" % row[1],
			"refused with verdict %d: the status says '%s'" % [row[0], _b.status_text()])
		_check(_bots.size() == before and not _b.host.label_shown() and _hellos() == [PackedByteArray([1, 3, 1])],
			"refused %d: no bot object, no label, and no state 0 (the server holds none)" % row[0])
	_check(_b.lines.back() == "Stopped by the server's rule: too many bots from this address", "the refusal is in the log too")
	# A server that does not know the hello: the ping's echo.
	_net.sent.clear()
	_b.turn_on(_now)
	ping_token = ActionNet.decode_ping_echo(_net.sent[1][1])
	_b.tap(Packet.new(ActionNet.OP_PING_ECHO, ActionNet.encode_ping(ping_token)))
	_check(_b.state == BotBuiltin.State.ON and P.decode_arrival(_bot().start_args[1]).get("server_knows") == false,
		"no answer but the ping's echo: the bot starts, server knows 0")
	_b.turn_off()
	# Neither in 5 s.
	_net.sent.clear()
	var made := _bots.size()
	_b.turn_on(_now)
	_now += BotHost.SERVER_TIMEOUT_MS - 1
	_b.poll(_now)
	_check(_b.state == BotBuiltin.State.ASKING, "the server is waited on for 5 s")
	_now += 2
	_b.poll(_now)
	_check(_b.state == BotBuiltin.State.OFF and _b.rest == BotBuiltin.Rest.BLOCKED and _b.status_text().contains("did not answer")
		and _hellos() == [PackedByteArray([1, 3, 1]), PackedByteArray([1, 3, 0])] and _bots.size() == made,
		"neither in 5 s: no bot, the status says so, and the server is told state 0 in case it read the hello")
	# Not in the world, or loading: nothing is asked.
	_net.sent.clear()
	_world._loading_screen = Node.new()
	_b.turn_on(_now)
	_check(_b.state == BotBuiltin.State.OFF and _net.sent.is_empty() and _b.status_text() == "Off: the client is loading", "while loading the bot does not start, and says why")
	_world._loading_screen.free()
	_world._loading_screen = null
	_net.own_character_id = -1
	_b.turn_on(_now)
	_check(_b.state == BotBuiltin.State.OFF and _net.sent.is_empty() and _b.status_text() == "Off: the character is not in the world", "with no character in the world it does not start")
	_net.own_character_id = 4242
	_teardown()

# --- the library's start, and the profile ---------------------------------------------------

func _test_start() -> void:
	_setup()
	# No file: the empty profile, and the log says where the file goes.
	var bot := _on()
	_check(bot.start_args[0] == "" and _b.lines.size() >= 1 and _b.lines[0].begins_with("No profile is saved: the bot has nothing to do.")
		and _b.lines[0].contains(ProjectSettings.globalize_path(PROFILE)), "no profile file: the empty profile, and the log says where the file goes")
	_check(bot.start_args[2] == BotBuiltin.archive_path(Pk2Config.media_path()) and bot.start_args[3] == BotBuiltin.archive_path(Pk2Config.data_path()),
		"start() is given the client's own Media.pk2 and Data.pk2 paths")
	_check(BotBuiltin.archive_path("") == "" and BotBuiltin.archive_path("/x/Media.pk3") == "" and BotBuiltin.archive_path("/x/Media.pk2") == "/x/Media.pk2"
		and BotBuiltin.archive_path("pk2/Data.pk2").is_absolute_path(), "an archive's path is absolute, and only a .pk2 is named")
	_check(Array(_b.behaviours) == ["hunt", "loot"] and _b.files_read and _b.status_text() == "On", "the behaviours' names are kept for the window")
	_b.turn_off()
	# A library still reading the game files: on, fed and stepped, the
	# behaviours' names taken when it is ready.
	_next = {"ready": false}
	bot = _on()
	_next = {}
	_check(_b.state == BotBuiltin.State.ON and not _b.files_read and _b.behaviours.is_empty() and _b.status_text() == "On, reading your game files"
		and bot.running, "start() back before the game files are read: on, no behaviours yet, the status says it reads")
	_b.tap(Packet.new(0x3122, PackedByteArray([7])))
	_b.poll(_now + 16)
	_check(bot.steps.size() == 1 and bot.feeds == 1 and not _b.files_read and _b.reading_steps == 1 and _b.steps == 0, "while it reads it is fed and stepped all the same")
	bot.ready = true
	_b.poll(_now + 32)
	_check(_b.files_read and Array(_b.behaviours) == ["hunt", "loot"] and _b.status_text() == "On" and _b.steps == 0 and _b.reading_steps == 2,
		"ready: the behaviours' names appear and the status is On")
	_b.poll(_now + 48)
	_check(_b.steps == 1 and _b.reading_steps == 2, "steps after that are counted apart from those while reading")
	_b.turn_off()
	# Game files that cannot be read end the bot at a later step.
	_next = {"ready": false}
	bot = _on()
	_next = {}
	_net.sent.clear()
	bot.fail_next_step = true
	_b.poll(_now + 16)
	_check(_b.state == BotBuiltin.State.OFF and _b.rest == BotBuiltin.Rest.ENDED and _b.status_text() == "Ended: the stand-in broke"
		and _b.bot == null and bot.stops == 1 and _hellos() == [PackedByteArray([1, 3, 0])], "a bot that ends while it reads: the status has the library's reason, stop() is called, the server is told state 0")
	# The file's text, read at every start.
	var f := FileAccess.open(PROFILE, FileAccess.WRITE)
	f.store_string("[hunt]\n")
	f.close()
	bot = _on()
	_check(bot.start_args[0] == "[hunt]\n", "the profile file's text is given to start()")
	_b.turn_off()
	f = FileAccess.open(PROFILE, FileAccess.WRITE)
	f.store_string("[hunt]\n\n[loot]\n")
	f.close()
	bot = _on()
	_check(bot.start_args[0] == "[hunt]\n\n[loot]\n", "an edit takes effect at the next start")
	_b.turn_off()
	# The library refuses: its words, no bot, and the server is told.
	_next = {"start_ok": false, "error": "the profile has [server]: the game's bot is told who plays by the game"}
	_net.sent.clear()
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_check(_b.state == BotBuiltin.State.OFF and _b.rest == BotBuiltin.Rest.ENDED and _b.bot == null
		and _b.status_text() == "Ended: the profile has [server]: the game's bot is told who plays by the game",
		"a start the library refuses: no bot, and the status shows the library's words")
	_check(_hellos() == [PackedByteArray([1, 3, 1]), PackedByteArray([1, 3, 0])] and not _b.host.label_shown() and not _b.is_busy(),
		"the server, which accepted, is told state 0; no label")
	# NEGATIVE: the same click with a library that starts is on.
	_next = {}
	_on()
	_check(_b.state == BotBuiltin.State.ON, "the same click with a bot that starts is on")
	_b.turn_off()
	# Another interface number.
	_next = {"api_number": 2}
	_net.sent.clear()
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_check(_b.state == BotBuiltin.State.OFF and _b.rest == BotBuiltin.Rest.ENDED and _bot().start_args.is_empty() and _hellos().back() == PackedByteArray([1, 3, 0]),
		"a library with another interface number is not started")
	_teardown()

# --- frames in, requests out -------------------------------------------------------------------

## Round 1187: a profile is one account's and one character's.
## Round 1327: the profile a server delivers, and the folder its plugins are in.
func _test_server_profile() -> void:
	_setup()
	var dir := OS.get_user_data_dir().path_join("server_setting_test")
	OS.set_environment("TRUESRO_SETTING_DIR", dir)
	DirAccess.make_dir_recursive_absolute(dir.path_join("bot"))
	var write := func(path: String, text: String) -> void:
		var f := FileAccess.open(path, FileAccess.WRITE)
		f.store_string(text)
		f.close()
	_check(_b.server_profile() == "" and _b.example_profile() == FakeBot.new().example, "no server's profile: the library's example")
	write.call(BotBuiltin.server_profile_path(), "[loot]
")
	_check(_b.example_profile() == "[loot]
", "the window begins with the server's")
	var bot := _on()
	_check(bot.start_args[0] == "[loot]
" and _b.lines[0] == Locale.t("bot.starts_with_servers"), "the bot of a character without one starts with it, and says so")
	_check(bot.folder == GameFolder.dir(), "the library is told the game's folder")
	_check(not FileAccess.file_exists(PROFILE), "nothing is saved for the character by that")
	_b.turn_off()
	write.call(PROFILE, "[hunt]
")
	_check(_on().start_args[0] == "[hunt]
", "the player's own comes first")
	_b.turn_off()
	DirAccess.remove_absolute(ProjectSettings.globalize_path(PROFILE))
	write.call(BotBuiltin.server_profile_path(), "[wrong
")
	_check(_b.server_profile() == "" and _on().start_args[0] == "", "one the library would refuse is left out")
	_b.turn_off()
	write.call(BotBuiltin.server_profile_path(), "#".repeat(BotBuiltin.SERVER_PROFILE_MAX + 1))
	_check(_b.server_profile() == "", "and one too long to be a profile")
	DirAccess.remove_absolute(BotBuiltin.server_profile_path())
	DirAccess.remove_absolute(dir.path_join("bot"))
	DirAccess.remove_absolute(dir)
	OS.set_environment("TRUESRO_SETTING_DIR", "")
	_teardown()

func _test_profile_of_each_character() -> void:
	_check(BotBuiltin.path_for("Ann", "Asha") == "user://bot/ann@asha.toml" and BotBuiltin.path_for("ann", "") == "",
		"a character's profile is named by its account and itself, whatever the case; none without a character")
	var paths := {}
	for who in [["a@b", "c"], ["a", "b@c"], ["a", "c"], ["b", "c"], ["a.b", "../c"], ["a", "\u30a2/\\:*?"]]:
		var path := BotBuiltin.path_for(who[0], who[1])
		paths[path] = true
		_check(path.get_base_dir() == BotBuiltin.PROFILE_DIR and not RegEx.create_from_string("[/\\\\:*?\"<>|]").search(path.get_file()), "a file of the folder for any name (%s)" % path)
	_check(paths.size() == 6, "no two characters share a file")
	_setup()
	var mine := [["ann", "R1187 One"], ["ann", "R1187 Two"], ["bob", "R1187 One"]]
	var be := func(i: int) -> void:
		_net.account_name = mine[i][0]
		_net.current_character_name = mine[i][1]
		_b.follow_character()
	_b.profile_path = ""
	for i in 3:
		be.call(i)
		DirAccess.remove_absolute(_b.profile_path)
	be.call(0)
	_check(_b.save_profile("[hunt]\n") == "" and _b.profile_exists(), "the first character saves its profile")
	_b.editor_loaded = true
	_b.editor_disk = "[hunt]\n"
	_b.editor_text = "[hunt]\n# not saved\n"
	be.call(1)
	_check(not _b.profile_exists() and _b.read_profile() == "" and not _b.editor_loaded and _b.editor_text == "",
		"another of the same account has none, and an empty editor")
	be.call(2)
	_check(not _b.profile_exists(), "nor has the character of that name on another account")
	_b.save_profile("[loot]\n")
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_check(_bot().start_args[0] == "[loot]\n", "a start uses the character's own")
	_b.turn_off()
	be.call(0)
	_check(_b.read_profile() == "[hunt]\n" and _b.editor_unsaved() and _b.editor_text == "[hunt]\n# not saved\n",
		"back at the first: its profile and its unsaved text")
	# The old shared file is offered to a character without a profile only.
	var had := FileAccess.file_exists(BotBuiltin.OLD_PROFILE_PATH)
	if not had:
		var f := FileAccess.open(BotBuiltin.OLD_PROFILE_PATH, FileAccess.WRITE)
		f.store_string("[potions]\r\n")
		f.close()
		_check(_b.old_profile() == "", "no offer to a character with a profile")
		be.call(1)
		_check(_b.old_profile() == "[potions]\n" and not _b.profile_exists(), "the shared profile of before is offered, not taken")
		_net.current_character_name = ""
		_check(_b.old_profile() == "" and _b.save_profile("x") != "", "NEGATIVE: with no character nothing is offered or saved")
		DirAccess.remove_absolute(BotBuiltin.OLD_PROFILE_PATH)
	for i in 3:
		be.call(i)
		DirAccess.remove_absolute(_b.profile_path)
	_teardown()

class PackBot:
	extends FakeBot
	var packs: Variant = null
	func set_packs(p: PackedStringArray) -> void:
		packs = p

## Round 1187: the library is told what lies over the base archives.
func _test_packs() -> void:
	var dir := ProjectSettings.globalize_path("user://r1187_packs")
	DirAccess.make_dir_recursive_absolute(dir.path_join("custom"))
	var f := FileAccess.open(dir.path_join("custom/x.txt"), FileAccess.WRITE)
	f.store_string("x")
	f.close()
	var archives := AssetArchives.new()
	archives.pack_paths = PackedStringArray([dir.path_join("a.pk3"), dir.path_join("b.pk3")])
	archives.custom_dir = dir.path_join("custom")
	_check(BotBuiltin.packs_over(archives) == archives.pack_paths, "the packs in the set's order; an empty custom/ is left out")
	archives._index_custom()
	_check(BotBuiltin.packs_over(archives) == PackedStringArray([dir.path_join("a.pk3"), dir.path_join("b.pk3"), dir.path_join("custom")]),
		"custom/ goes over the packs")
	_check(BotBuiltin.packs_over(null).is_empty(), "NEGATIVE: no set, no packs")
	_check(BotBuiltin._archive_for(FakeBot.new(), "/x/Media.pk3") == "" and BotBuiltin._archive_for(PackBot.new(), "/x/Media.pk3") == "/x/Media.pk3"
		and BotBuiltin._archive_for(FakeBot.new(), "/x/Media.pk2") == "/x/Media.pk2", "a .pk3 base only for a library that takes packs")
	DirAccess.remove_absolute(dir.path_join("custom/x.txt"))
	DirAccess.remove_absolute(dir.path_join("custom"))
	DirAccess.remove_absolute(dir)
	_setup()
	var made := PackBot.new()
	_b.make_bot = func() -> Object: return made
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_check(made.started and made.packs == BotBuiltin.packs_over(AssetArchives.current()), "they are told before the start")
	_teardown()

func _test_frames_and_requests() -> void:
	_setup()
	var bot := _on()
	# Every frame the client dispatches, as it came, at the next step.
	_b.tap(Packet.new(0x3015, PackedByteArray([9, 8, 7])))
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	_b.tap(Packet.new(0x00b9, PackedByteArray()))
	_check(bot.fed.is_empty() and bot.steps.is_empty(), "a tapped frame waits for the frame's step")
	_b.poll(_now)
	_check(_frames(bot.fed) == [[0x3015, PackedByteArray([9, 8, 7])], [P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])], [0x00b9, PackedByteArray()]],
		"the bot is fed every frame the client dispatched, opcode and payload unchanged, in order")
	_check(bot.steps == [_now] and bot.feeds == 1, "one feed and one step a frame, with the frame's time")
	_b.poll(_now + 16)
	_check(bot.steps == [_now, _now + 16] and bot.feeds == 1, "a frame with nothing tapped steps without a feed")
	# Requests: carried out through the client's own functions.
	bot.fed = PackedByteArray()
	_world._monster_snapshots[77] = true
	var out := PackedByteArray()
	out.append_array(Packet.new(0x7021, DestMoveNet.encode_destination(0x61a8, 1002.0, 55.0, 1060.0)).encode())
	out.append_array(Packet.new(0x0060, CombatNet.encode_attack("Asha", 77)).encode())
	out.append_array(Packet.new(0x0065, PackedByteArray()).encode())
	bot.replies.append(out)
	_b.poll(_now + 32)
	_check(_world.calls == [["walk", Vector3(42.0, 7.0, -100.0)], ["show_target", 77], ["ring", 77], ["attack", 77]] and _net.calls == [["list_monsters"]],
		"a step's requests are carried out by the client's own walk, attack and list (%s %s)" % [str(_world.calls), str(_net.calls)])
	_b.poll(_now + 48)
	_check(_refusals(bot).is_empty() and _net.sent.is_empty(), "a request carried out gets no answer, and nothing is forwarded to the server as it came")
	# Refused: the bridge's reasons, fed back as REFUSED.
	_world.calls.clear()
	_net.calls.clear()
	out = PackedByteArray()
	out.append_array(Packet.new(0x7074, PackedByteArray([1, 2])).encode())
	out.append_array(Packet.new(0x0060, PackedByteArray([1])).encode())
	out.append_array(Packet.new(0x0060, CombatNet.encode_attack("Asha", 78)).encode())
	out.append_array(Packet.new(P.OP_BOT_HELLO, PackedByteArray([1, 3, 1])).encode())
	out.append_array(Packet.new(P.OP_DETACH, PackedByteArray()).encode())
	bot.replies.append(out)
	_b.poll(_now + 64)
	_check(_refusals(bot).is_empty(), "a refusal waits for the next frame's feed")
	_b.poll(_now + 80)
	_check(_refusals(bot) == [{"opcode": 0x7074, "reason": 1, "detail": ""}, {"opcode": 0x0060, "reason": 2, "detail": ""},
		{"opcode": 0x0060, "reason": 3, "detail": "no such monster in view"}, {"opcode": P.OP_BOT_HELLO, "reason": 1, "detail": ""},
		{"opcode": P.OP_DETACH, "reason": 1, "detail": ""}],
		"no entry is REFUSED 1, an unreadable payload 2, not possible now 3 with the bridge's words (%s)" % str(_refusals(bot)))
	_check(_world.calls.is_empty() and _net.calls.is_empty() and _net.sent.is_empty() and _b.state == BotBuiltin.State.ON,
		"a refused request does nothing and reaches nobody; the bot stays on")
	# Loading: refused 3.
	bot.fed = PackedByteArray()
	_world._ready_report.armed = true
	bot.replies.append(Packet.new(0x0065, PackedByteArray()).encode())
	_b.poll(_now + 96)
	_b.poll(_now + 112)
	_world._ready_report.armed = false
	_check(_refusals(bot) == [{"opcode": 0x0065, "reason": 3, "detail": "the client is loading"}] and _net.calls.is_empty(), "while the client loads a request is REFUSED 3")
	# The rate: the bridge's bucket.
	bot.fed = PackedByteArray()
	_now += 5000
	_b.poll(_now)
	var burst := PackedByteArray()
	for i in 70:
		burst.append_array(Packet.new(0x006a, PackedByteArray()).encode())
	bot.replies.append(burst)
	_b.poll(_now)
	_b.poll(_now)
	var fast := _refusals(bot)
	_check(_net.calls.size() == 50 and fast.size() == 20 and fast[0] == {"opcode": 0x006a, "reason": 3, "detail": "too fast"},
		"70 requests in one step: 50 are carried out and 20 refused 3 'too fast' (%d, %d)" % [_net.calls.size(), fast.size()])
	# Bytes that are not a whole request.
	_net.calls.clear()
	var cut := Packet.new(0x006a, PackedByteArray()).encode()
	cut.append_array(PackedByteArray([9, 0, 0x65]))
	bot.replies.append(cut)
	_now += 5000
	_b.poll(_now)
	_check(_net.calls == [["list_ground"]] and _b.lines.back().contains("not a whole request"), "the whole requests of a step are carried out; a cut tail is dropped and said")
	# The log: what the bot says, the newest last, 500 kept.
	var before := _b.lines_total
	bot.said = ["hunt: attacks the Mangyang", "loot: picks up the gold"]
	_b.poll(_now + 16)
	_check(_b.lines.slice(_b.lines.size() - 2) == ["hunt: attacks the Mangyang", "loot: picks up the gold"] and _b.lines_total == before + 2, "the bot's lines go to the log, the newest last")
	for i in 600:
		bot.said.append("line %d" % i)
	_b.poll(_now + 32)
	_check(_b.lines.size() == BotBuiltin.LOG_KEPT and BotBuiltin.LOG_KEPT == 500 and _b.lines.back() == "line 599" and _b.lines[0] == "line 100" and _b.lines_total == before + 602,
		"500 lines are kept, the oldest dropped")
	# The view asked again after a "too soon", once (the bridge's rule).
	_net.sent.clear()
	_b.tap(Packet.new(P.OP_VIEW_AGAIN_ANSWER, PackedByteArray([1, 2])))
	_b.poll(_now + 48)
	_now += 48 + BotHost.VIEW_RETRY_MS + 1
	_b.poll(_now)
	_check(_net.sent == [[P.OP_VIEW_AGAIN, PackedByteArray([1])]], "a view answered too soon is asked for once more 5.5 s later")
	# The measurements exist.
	_check(_b.steps == bot.steps.size() and _b.step_usec_sum >= 0 and _b.step_usec_max >= 0, "the steps are counted and timed")
	# The bot ends by itself: the library's words.
	_net.sent.clear()
	bot.fail_next_step = true
	_b.poll(_now + 16)
	_check(_b.state == BotBuiltin.State.OFF and _b.rest == BotBuiltin.Rest.ENDED and _b.status_text() == "Ended: the stand-in broke" and _b.bot == null
		and _hellos() == [PackedByteArray([1, 3, 0])] and not _b.host.label_shown(),
		"a step that fails ends the bot: the status has last_error(), the server is told, the label goes")
	var n := bot.steps.size()
	_b.poll(_now + 32)
	_check(bot.steps.size() == n, "an ended bot is not stepped")
	_teardown()

# --- the arrival, and leaving ---------------------------------------------------------------------

func _test_arrival_and_leaving() -> void:
	_setup()
	# NEGATIVE: off, an arrival is nobody's.
	_b.arrived()
	_check(_bots.is_empty() and _net.sent.is_empty(), "off: a loading screen's end tells nobody")
	var bot := _on()
	_world.player.position = Vector3(50.0, 1.0, 60.0)
	_b.arrived()
	_b.poll(_now)
	var got := _frames(bot.fed)
	_check(got.size() == 1 and got[0][0] == P.OP_ARRIVAL and P.decode_arrival(got[0][1]).get("x") == 50.0 and P.decode_arrival(got[0][1]).get("z") == 60.0
		and P.decode_arrival(got[0][1]).get("server_knows") == true, "after a loading screen the bot is fed an ARRIVAL (0x001A) with where the character is now")
	_check(_b.state == BotBuiltin.State.ON and _net.sent.is_empty(), "a loading screen does not stop the bot or send a hello again")
	# The character leaves the world.
	_b.world_override = null
	_b.poll(_now + 16)
	_check(_b.state == BotBuiltin.State.OFF and bot.stops == 1 and _hellos() == [PackedByteArray([1, 3, 0])] and not _b.host.label_shown()
		and _b.status_text() == "Off: the character left the world", "the character leaves the world: stop(), the server is told, the label goes")
	_b.world_override = _world
	_b.poll(_now + 32)
	_b.arrived()
	_check(_b.state == BotBuiltin.State.OFF and _bots.size() == 1, "back in the world the bot is not on by itself")
	# The connection ends.
	bot = _on()
	_net.online = false
	_b.poll(_now + 48)
	_check(_b.state == BotBuiltin.State.OFF and bot.stops == 1 and _net.sent.is_empty(), "the connection ends: stop(), and nothing is sent on a dead connection")
	_net.online = true
	# The game ends.
	bot = _on()
	_net.remove_child(_b)
	_check(bot.stops == 1 and _hellos() == [PackedByteArray([1, 3, 0])], "the game closes: stop(), and the server is told")
	_net.add_child(_b)
	_teardown()

# --- one bot at a time ------------------------------------------------------------------------------

func _test_one_bot() -> void:
	_setup()
	var bridge := BotBridge.new()
	bridge.net = _net
	bridge.world_override = _world
	bridge.token_path = TOKEN_FILE
	var listening := false
	for port in range(25961, 25981):
		bridge.port = port
		if bridge.start():
			listening = true
			break
	_check(listening, "a bridge listens beside the built-in bot")
	_net.bot_bridge = bridge
	_net.add_child(bridge)
	bridge.set_process(false)
	var pump := func(progs: Array) -> void:
		for i in 25:
			bridge.poll(_now)
			for g in progs:
				g.read()
			OS.delay_msec(1)
	var dial := func() -> T.Prog:
		var g := T.Prog.new()
		g.peer.connect_to_host(P.HOST, bridge.port)
		for i in 200:
			g.peer.poll()
			if g.peer.get_status() == StreamPeerTCP.STATUS_CONNECTED:
				break
			OS.delay_msec(1)
		g.peer.set_no_delay(true)
		return g
	# The built-in bot is on: a program is answered ATTACHED 5.
	_on()
	var late: T.Prog = dial.call()
	pump.call([late])
	var v := late.take(P.OP_ATTACHED)
	_check(v.size() == 1 and P.decode_attached(v[0].data) == {"version": 1, "verdict": P.VERDICT_BUSY, "detail": 0} and late.closed() and bridge.state == BotBridge.State.IDLE,
		"the built-in bot is on: a program that connects is answered ATTACHED 5 and closed (%d, %s, %d)" % [v.size(), late.closed(), bridge.state])
	_check(_hellos().is_empty(), "and the server hears nothing of it")
	# Asking counts too.
	_b.turn_off()
	_b.turn_on(_now)
	var early: T.Prog = dial.call()
	pump.call([early])
	v = early.take(P.OP_ATTACHED)
	_check(v.size() == 1 and P.decode_attached(v[0].data).get("verdict") == P.VERDICT_BUSY, "while the built-in bot asks the server a program is answered 5 as well")
	_now += BotHost.SERVER_TIMEOUT_MS + 1
	_b.poll(_now)
	# NEGATIVE: the built-in bot off, the same program is let in.
	_net.sent.clear()
	var g: T.Prog = dial.call()
	g.send(P.OP_ATTACH, P.encode_attach(P.read_token(TOKEN_FILE)))
	pump.call([g])
	_check(bridge.state == BotBridge.State.AWAIT_SERVER and _hellos() == [PackedByteArray([1, 2, 1])], "with the built-in bot off the program's attach goes on (the hello with kind 2)")
	# A program is being attached: the built-in bot does not start.
	var made := _bots.size()
	_net.sent.clear()
	_b.turn_on(_now)
	_check(_b.state == BotBuiltin.State.OFF and _b.rest == BotBuiltin.Rest.BLOCKED and _b.status_text().contains("a bot program is attached") and _net.sent.is_empty() and _bots.size() == made,
		"while a program is being attached the built-in bot does not start, and says why (%s)" % _b.status_text())
	bridge.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	pump.call([g])
	_net.sent.clear()
	_b.turn_on(_now)
	_check(bridge.is_attached() and _b.state == BotBuiltin.State.OFF and _net.sent.is_empty() and _bots.size() == made, "nor while one is attached")
	_check(bridge.label_shown() and not _b.host.label_shown(), "the label on the screen is the bridge's")
	# NEGATIVE: the program gone, the same click asks the server.
	g.send(P.OP_DETACH)
	pump.call([g])
	_net.sent.clear()
	_b.turn_on(_now)
	_check(not bridge.is_busy() and _b.state == BotBuiltin.State.ASKING and _hellos() == [PackedByteArray([1, 3, 1])], "the program gone, the built-in bot's click asks the server")
	_b.turn_off()
	_net.bot_bridge = null
	bridge.shut_down("the test is over")
	_teardown()

# --- the window and the System menu's row (needs the archive) -------------------------------------------

func _test_window() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the window checks (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	root.size = Vector2i(1280, 720)
	var builder := UiBuilder.new(pk2, null)
	var panels_script: GDScript = load("res://scripts/ui/hud/hud_panels.gd")
	# No built-in bot: the System menu is the four rows it was.
	var plain: Node = panels_script.new(builder)
	root.add_child(plain)
	var sys := plain.call("open", "system") as HudWindow
	_check(sys != null, "the System window builds from ifsystemwnd.txt")
	if sys != null:
		await process_frame
		_check(sys.size == Vector2(214, 212) and sys.node("OURS_SYSTEM_BTN_BOT") == null and plain.call("open_bot_window") == null,
			"no built-in bot: the System menu is 214x212 with no Bot row, and there is no Bot window (%s)" % sys.size)
	root.remove_child(plain)
	plain.free()
	# With one: a fifth row, third, and the window behind it.
	_setup()
	var panels: Node = panels_script.new(builder)
	panels.set("bot_builtin", _b)
	root.add_child(panels)
	sys = panels.call("open", "system") as HudWindow
	if sys != null:
		await process_frame
		var at := {}
		for n in ["GDR_SYSTEM_BTN_OPTION", "GDR_SYSTEM_BTN_HELP", "OURS_SYSTEM_BTN_BOT", "GDR_SYSTEM_BTN_RESTART", "GDR_SYSTEM_BTN_QUIT"]:
			var c := sys.node(n) as Control
			at[n] = c.position if c != null and c.visible else Vector2(-1, -1)
		_check(at["GDR_SYSTEM_BTN_OPTION"] == Vector2(31, 58) and at["GDR_SYSTEM_BTN_HELP"] == Vector2(31, 92) and at["OURS_SYSTEM_BTN_BOT"] == Vector2(31, 126)
			and at["GDR_SYSTEM_BTN_RESTART"] == Vector2(31, 160) and at["GDR_SYSTEM_BTN_QUIT"] == Vector2(31, 194),
			"with the built-in bot the menu's rows are Option, Help, Bot, Restart, Quit, 34 apart (%s)" % str(at))
		_check(sys.size == Vector2(214, 250), "and the window is sized by its own rule for five buttons, 214x250 (%s)" % sys.size)
		var row := sys.node("OURS_SYSTEM_BTN_BOT") as BaseButton
		var help := sys.node("GDR_SYSTEM_BTN_HELP") as TextureButton
		_check(row is TextureButton and (row as TextureButton).texture_normal == help.texture_normal and (row.get_node("ButtonLabel") as Label).text == "Macro",
			"the row is the menu's own button with the caption Macro (round 922)")
		row.pressed.emit()
		await process_frame
	var win := panels.call("bot_window") as BotWindow
	_check(win != null and win.visible and (sys == null or not sys.visible), "the Bot row opens the Bot window and closes the menu")
	if win != null:
		for i in 4:
			await process_frame
		var status := win.find_child(BotWindow.STATUS_NODE, true, false) as Label
		var button := win.find_child(BotWindow.BUTTON_NODE, true, false) as BaseButton
		var caption := button.get_node("ButtonLabel") as Label
		var file := win.find_child(BotWindow.FILE_NODE, true, false) as Label
		var profile := win.find_child(BotWindow.PROFILE_NODE, true, false) as Label
		var title := win.get_node_or_null("TitleBar") as Label
		_check(win.size == BotWindow.SIZE and win.registry_frame != null and title != null and title.text == BotWindow.macro_title(builder) and win.get_node_or_null("CloseButton") != null,
			"the window has the main frame's frame, its caption (%s) and close button" % (title.text if title != null else "none"))
		_check(win.in_drag_strip(Vector2(200, 10)) and not win.in_drag_strip(Vector2(200, 60)), "it drags by the main frame's strip")
		_check(status.text == "Status: Off" and caption.text == "Start", "off: the status line and the button say so")
		_check(win.shown_stats() == PackedStringArray([Locale.t(BotWindow.STATS_NONE), "", "", ""]), "off, never started: no figures (%s)" % str(win.shown_stats()))
		_check(profile.text == "Profile: %s" % ProjectSettings.globalize_path(PROFILE) and file.text.begins_with("No profile is saved yet"), "the profile's path, and that there is no file")
		var f := FileAccess.open(PROFILE, FileAccess.WRITE)
		f.store_string("[hunt]\n")
		f.close()
		win.refresh()
		_check(file.text.begins_with("Saved; it is read at every start."), "with the file there the window says so")
		# The one button starts and stops.
		_net.sent.clear()
		button.pressed.emit()
		_check(_b.state == BotBuiltin.State.ASKING and status.text == "Status: Asking the server" and caption.text == "Stop", "the button starts the bot: asking the server")
		_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
		_check(status.text == "Status: On" and caption.text == "Stop" and (win.find_child(BotWindow.BEHAVIOURS_NODE, true, false) as Label).text == "Behaviours: hunt, loot",
			"on: the status, the button and the behaviours' names")
		_bot().figures = PackedStringArray(["Time\t2:00", "Kills\t1 (30/h)", "Experience\t1,500 (45,000/h)", "Gold\t+300 (9,000/h)",
			"Picked up\t1 item(s), 300 gold", "Items used\t1", "Deaths\t0", "Level\t32 (+2)", "Durability\tlowest 64%"])
		_b.poll(_now)
		var gap := BotWindow.STATS_GAP
		_check(win.shown_stats() == PackedStringArray(["Time 2:00" + gap + "Kills 1 (30/h)", "Experience 1,500 (45,000/h)" + gap + "Gold +300 (9,000/h)",
			"Picked up 1 item(s), 300 gold" + gap + "Items used 1" + gap + "Deaths 0", "Level 32 (+2)" + gap + "Durability lowest 64%"]), "the figures in their four rows (%s)" % str(win.shown_stats()))
		# An older library gives no level or durability: the fourth row is empty.
		_bot().figures = PackedStringArray(["Time\t2:00", "Kills\t1 (30/h)"])
		_b.poll(_now + BotBuiltin.STATS_EVERY_MS)
		_check(win.shown_stats()[3] == "" and win.shown_stats()[0] == "Time 2:00" + gap + "Kills 1 (30/h)", "without the new figures their row is empty")
		var row0 := win.find_child(BotWindow.STATS_NODE + "0", true, false) as Label
		var log0 := win.find_child("Line0", true, false) as Label
		_check(row0 != null and row0.position.y == BotWindow.STATS_Y and log0 != null and log0.get_parent().position.y == BotWindow.LOG_Y
			and BotWindow.STATS_Y + BotWindow.LINE_H * BotWindow.STATS_ROWS.size() <= BotWindow.LOG_Y and BotWindow.LOG_Y + BotWindow.LINE_H * BotWindow.LOG_ROWS <= BotWindow.SIZE.y - BotWindow.FRAME_BOTTOM - 16.0,
			"the rows sit under the behaviours and above the log, which ends inside the frame")
		# The log: the newest at the bottom, scrolled by the bar.
		var bot := _bot()
		for i in 30:
			bot.said.append("said %d" % i)
		_b.poll(_now)
		var shown := win.shown_lines()
		_check(shown[BotWindow.LOG_ROWS - 1] == "said 29" and shown[0] == _b.lines[_b.lines.size() - BotWindow.LOG_ROWS], "the log shows the newest line at the bottom")
		var scroll := win.find_child(BotWindow.SCROLL_NODE, true, false) as HudChat.ChatScroll
		_check(scroll != null and scroll.maximum == _b.lines.size() - BotWindow.LOG_ROWS and scroll.pos == scroll.maximum, "its scroll bar spans the lines and stands at the end")
		scroll.moved.emit(0)
		_check(win.shown_lines()[0] == _b.lines[0] and win.first_line() == 0, "scrolled to the top it shows the oldest line")
		bot.said.append("said later")
		_b.poll(_now + 16)
		_check(win.shown_lines()[0] == _b.lines[0], "scrolled up, new lines do not move the view")
		scroll.moved.emit(_b.lines.size() - BotWindow.LOG_ROWS)
		_check(win.shown_lines()[BotWindow.LOG_ROWS - 1] == "said later", "scrolled back down it follows the newest again")
		# A line wider than the log goes on in the next rows.
		var long := "many words in a row ".repeat(12).strip_edges()
		var max_before := scroll.maximum
		bot.said.append(long)
		_b.poll(_now + 32)
		var rows := win.shown_lines()
		_check(scroll.maximum >= max_before + 2 and long.ends_with(rows[BotWindow.LOG_ROWS - 2] + " " + rows[BotWindow.LOG_ROWS - 1]) and rows[BotWindow.LOG_ROWS - 1] != long,
			"a line wider than the log is wrapped at its spaces into the next rows (%d rows more)" % (scroll.maximum - max_before))
		# Closing the window does not stop the bot.
		(win.get_node("CloseButton") as BaseButton).pressed.emit()
		_check(not win.visible and _b.state == BotBuiltin.State.ON and bot.stops == 0 and _b.host.label_shown(), "closing the window does not stop the bot: the label stays")
		panels.call("open_bot_window")
		_check(win.visible and status.text == "Status: On", "opened again it shows the bot as it is")
		_check(bool(panels.call("_escape_close")) and not win.visible and _b.state == BotBuiltin.State.ON, "Escape closes the window, not the bot")
		panels.call("open_bot_window")
		button.pressed.emit()
		_check(_b.state == BotBuiltin.State.OFF and status.text == "Status: Off" and caption.text == "Start" and bot.stops == 1, "the button stops the bot")
		# A refusal in words.
		button.pressed.emit()
		_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 2, 3])))
		_check(status.text == "Status: Stopped by the server's rule: no bots here" and caption.text == "Start", "refused by the server: the status line says why in words")
	root.remove_child(panels)
	panels.free()
	_teardown()
