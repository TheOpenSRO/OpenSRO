extends Node
class_name BotBuiltin

## Round 912 (OURS): the client's built-in bot -- oBot's library
## (OBotLibrary, the class OBotEmbedded) hosted in the client's own process
## exactly as BotBridge hosts a program beside it, with no socket
## (docs/protocol/bot_bridge.md, "The built-in bot").
##
## This node exists, as a child of NetClient, only when the library loaded.
## It is **never on by itself**: not at start, not after a loading screen it
## was not already on for, not from a settings file. It is on from the
## player's click (the Bot window, BotWindow) until the player's click, the
## character's leaving the world or the game's end.
##
## When the player starts it:
##  1. the server is asked -- the bot hello with kind 3 and the ping behind
##     it (BotHost). Accepted, or a server that does not know the hello: go
##     on. Refused: the window says why in words, and there is no bot;
##  2. the object is made and start()ed with the text of the character's own
##     profile (profile_path; read at every start; no file is the empty
##     profile), the ARRIVAL payload, the paths of the client's Media.pk2 and
##     Data.pk2, and what the client lays over them (set_packs);
##  3. the server is asked for the view again (0x000E);
##  4. every frame the frames tapped since the last one are fed, step() is
##     called, and what it returns is carried out through the bridge's own
##     request table; a request not carried out is fed back as REFUSED
##     (0x001B) with the bridge's reasons;
##  5. after every loading screen an ARRIVAL (0x001A) is fed;
##  6. stopped, or the character gone: stop(), and the server is told the
##     hello with state 0.
## One bot at a time: it does not start while a program is attached to the
## bridge, and the bridge answers ATTACHED 5 while it is on.
##
## Round 919 (OURS): the run's figures (time, kills, experience, gold,
## what was picked up and used, deaths) are read from the library's stats()
## at most once a second (STATS_EVERY_MS) and when the bot goes off, and kept
## (`stats`) until the next start, for the window's Status page. A library
## before round 919's has no stats(): there are none.
##
## Round 928 (OURS): going somewhere. go_to() sends the character to a
## place by the minimap's X and Y, or where a kind of monster lives, by its
## name; stop_going() stops it (the library's go_to, go_to_monster,
## stop_going, oBot 0.2.0); round 935: with a radius, to hunt there, or to
## one of the profile's hunting areas by its name (go_to_hunt, go_to_area,
## areas, oBot 0.2.2). How the last order went is read from the
## library's journey() with the figures, at once after an order, and when
## the bot goes off, kept in `journey` and told by `journey_changed`. A
## library without them cannot go anywhere (can_go_to()).
##
## Round 916 (OURS): the profile is written in the game (the Bot window's
## Profile page, BotWindow). This node reads and writes the file, asks the
## library for its example and its verdict on a text (example_profile() and
## check_profile(), which round 912's library does not have: has_example(),
## can_check()), and keeps the page's text for the session, so that a
## change not saved yet outlives the window and a new loading of the world.
##
## Round 1187 (OURS): every character has its own profile, by its account's
## name and its own (path_for). Until then one file, user://obot.toml, was
## read and written for every character of the PC, so one character's macro
## ran another's. That file is left where it is; a character without a
## profile is asked once whether to start from it (BotWindow).
##
## Round 1327 (OURS): what a server delivers with the game. `setting/bot/profile.toml`
## is the profile of a character without one of its own, in the window and at
## a start; the player's own comes first and is never written over. A plugin
## the profile names by a path that is not a whole one (`plugins/hello.wasm`)
## is looked for in the game's folder (the library's set_folder, oBot 0.2.18).

const NODE_NAME := "BotBuiltin"
## The on-screen label while the bot is on (the bridge's label mechanism).
const LABEL_TEXT := "bot.label_on"
## The folder of the profiles: oBot's docs/PROFILE.md, without [server] and
## [bridge].
const PROFILE_DIR := "user://bot"
## The server's profile, in the setting folder, and the most of it that is read.
const SERVER_PROFILE := "bot/profile.toml"
const SERVER_PROFILE_MAX := 256 * 1024
## The one profile every character shared before round 1187.
const OLD_PROFILE_PATH := "user://obot.toml"
## The lines kept for the window's log; the oldest go first.
const LOG_KEPT := 500
## Round 919: how often the run's figures are read from the library.
const STATS_EVERY_MS := 1000

enum State { OFF, ASKING, ON }
## What the window's status line says while the bot is off.
enum Rest {
	OFF,     ## never started, or stopped by the player
	REFUSED, ## stopped by the server's rule (rest_detail: the rule in words)
	ENDED,   ## the bot ended or could not start (rest_detail: last_error())
	BLOCKED, ## it could not be started now (rest_detail: why)
}

## The state or the status line changed.
signal changed
## The log grew (or lost its oldest lines).
signal log_changed
## Round 919: the run's figures were read again.
signal stats_changed
## Round 928: `journey` changed.
signal journey_changed
signal map_notice(text: String)

## The archive with the game's text tables, for MacroNames (HudPanels sets it).
var names_archive := Callable()
## The reasons of BotHost.world_block, which a bot program reads in English.
const BLOCKS := {"the character is not in the world": "bot.not_in_world", "the client is loading": "bot.client_loading"}

## OURS: a map click may precede the server answer or the library's desk.
## An empty embedded profile gives a temporary run only Travel.
var _map_only := false
var _map_pending := ""
var _map_region := 0
var _map_point := Vector2i.ZERO
var _map_sent := false

## server_profile()'s last text and whether the library would take it.
var _server_text := ""
var _server_good := false

## What every host of a bot does: the server's verdict, the requests, the
## ARRIVAL payload, the view asked again, the label.
var host := BotHost.new()
## NetClient (or a test's stand-in).
var net: Node = null:
	set(v):
		net = v
		host.net = v
## Tests: the world to act on, in place of the tree's.
var world_override = null:
	set(v):
		world_override = v
		host.world_override = v
## Makes the bot object; a test gives a stand-in with OBotEmbedded's methods.
var make_bot: Callable = OBotLibrary.make
## The character's profile, "" with no character. A test or a QA run sets
## its own, "" gives the character's again.
var profile_path: String:
	get:
		return _path_set if _path_set != "" else path_for(_net_text("account_name"), _net_text("current_character_name"))
	set(v):
		_path_set = v
var _path_set := ""
var state: int = State.OFF
var rest: int = Rest.OFF
var rest_detail := ""
## The bot object while there is one.
var bot: Object = null
## The log's lines, the newest last, and how many were ever said (the
## window keeps its place by it).
var lines: Array[String] = []
var lines_total := 0
## The behaviours' names of the bot that is on (or was last).
var behaviours := PackedStringArray()
## Round 919: the run's figures as [what, how much] pairs, in the library's
## order ("Kills", "15 (450/h)"), of the bot that is on (or was last).
var stats: Array = []
var _stats_at := -1
## Round 928: how the last order to go somewhere went, in the library's
## words ("on the way", "there", ...); "" while off.
var journey := ""

## Frames (in the game's framing) waiting for the next step.
var _fed := PackedByteArray()
## Measured: start()'s duration, and step()'s cost since the bot came on.
var start_usec := 0
var steps := 0
var step_usec_sum := 0
var step_usec_max := 0
## The library reads the player's game files after start() comes back, on a
## thread of its own: until is_ready() the bot is on with no behaviours yet.
## Measured for that stretch: the steps and their cost, the longest time
## between two frames, and how long after the Start click (turn_on) the bot
## was ready and sent its first request once ready.
var files_read := false
var reading_steps := 0
var reading_usec_sum := 0
var reading_usec_max := 0
var reading_gap_usec_max := 0
var ready_after_usec := 0
var first_request_after_usec := 0
var _clicked_usec := 0
var _started_usec := 0
var _last_poll_usec := 0

## Round 916: the Profile page's text, kept here for the session (BotWindow
## fills them): whether the page was filled yet, the text in its field, and
## the file's text as last read or written (null: there was no file).
var editor_loaded := false
var editor_text := ""
var editor_disk = null
## The profile those three are of, and what was kept for the others.
var _editor_of := ""
var _editors := {}
## The profiles whose characters were asked about the old shared one.
var old_profile_offered := {}
## An object of the library that is never started: it gives the example and
## the verdicts.
var _tool: Object = null
var _tool_asked := false
## Measured: check_profile()'s calls and their cost.
var checks := 0
var check_usec_last := 0
var check_usec_max := 0

## Round 948 (OURS): every line of the bot's log is also printed to the
## client's log ("BOT: ..."), so that a player's report of what the bot did
## can be read from the log file after the window is closed. Until then only
## a QA run had them, with TRUESRO_QA_BOT_LOG=1; TRUESRO_QA_BOT_LOG=0 now
## turns them off.
const ENV_QA_LOG := "TRUESRO_QA_BOT_LOG"
var _qa_log := true

func _init() -> void:
	host.owner = self
	host.kind = BotBridgeProto.KIND_BUILTIN
	_qa_log = OS.get_environment(ENV_QA_LOG) != "0"

## Gives `client` its built-in bot when the library is there and it has
## none: the node, off. With no library nothing is made. NetClient calls it
## once at start.
static func apply(client: Node) -> void:
	if client.bot_builtin != null or not OBotLibrary.available():
		return
	var b := BotBuiltin.new()
	b.name = NODE_NAME
	b.net = client
	b.host.setup()
	client.bot_builtin = b
	client.add_child(b)

func _exit_tree() -> void:
	if state != State.OFF:
		_off(Rest.OFF, "", "the client is closing")

func is_on() -> bool:
	return state == State.ON

## On, or asking the server: the bridge lets no program in meanwhile.
func is_busy() -> bool:
	return state != State.OFF

# --- the player's click ---------------------------------------------------------------

## The window's one button.
func toggle() -> void:
	if state == State.OFF:
		turn_on(Time.get_ticks_msec())
	else:
		turn_off()

## The player starts the bot: the server is asked first.
func turn_on(now: int) -> void:
	if state != State.OFF:
		return
	var bridge = net.get("bot_bridge") if net != null else null
	if bridge != null and is_instance_valid(bridge) and bool(bridge.is_busy()):
		_rest(Rest.BLOCKED, Locale.t("bot.bridge_attached"))
		return
	var block := host.world_block(host.world())
	if block == "" and int(net.own_character_id) < 0:
		block = "the character is not in the world"
	if block != "":
		_rest(Rest.BLOCKED, Locale.t(BLOCKS[block]) if BLOCKS.has(block) else block)
		return
	_clicked_usec = Time.get_ticks_usec()
	host.ask_server(now)
	state = State.ASKING
	rest = Rest.OFF
	rest_detail = ""
	changed.emit()

## The player stops the bot.
func turn_off() -> void:
	if state == State.OFF:
		return
	_off(Rest.OFF, "", "the player stopped it")

## The words of the window's status line.
func status_text() -> String:
	match state:
		State.ASKING:
			return Locale.t("bot.asking")
		State.ON:
			if _map_only:
				return Locale.t("bot.travel") if files_read else Locale.t("bot.travel_reading")
			return Locale.t("bot.on") if files_read else Locale.t("bot.on_reading")
	match rest:
		Rest.REFUSED:
			return Locale.t("bot.stopped_by_rule", {"reason": rest_detail})
		Rest.ENDED:
			return Locale.t("bot.ended", {"reason": rest_detail})
		Rest.BLOCKED:
			return Locale.t("bot.off_because", {"reason": rest_detail})
	return Locale.t("bot.off")

## The server's refusal in words (bot_hello.md's verdicts).
static func refusal_words(verdict: int) -> String:
	match verdict:
		2:
			return Locale.t("bot.refused_none")
		3:
			return Locale.t("bot.refused_builtin_only")
		4:
			return Locale.t("bot.refused_too_many")
	return Locale.t("bot.refused", {"code": verdict})

# --- NetClient's two hooks -------------------------------------------------------

## Every frame NetClient dispatches, before the client reads it. On, it
## waits for the next step as it came; while the server's answer to the bot
## hello is awaited, that answer (or the ping's echo behind it) decides and
## is not passed on.
func tap(p: Packet) -> void:
	if state == State.ON:
		_fed.append_array(Packet.new(p.opcode, p.data).encode())
		host.saw(p)
	elif state == State.ASKING:
		match host.judge(p):
			BotHost.Verdict.ACCEPTED:
				_start(true)
			BotHost.Verdict.UNKNOWN:
				_start(false)
			BotHost.Verdict.REFUSED:
				# The server holds no bot for the session: no state 0 is sent.
				print("BotBuiltin: the server refused the bot (verdict %d)" % host.refused_verdict)
				state = State.OFF
				host.reset()
				_rest(Rest.REFUSED, refusal_words(host.refused_verdict))

## The client has reported its load done (0x3012) after a world entry or a
## zone change: the bot is told where the character is now.
func arrived() -> void:
	if state != State.ON:
		return
	var payload := host.arrival()
	if not payload.is_empty():
		_fed.append_array(Packet.new(BotBridgeProto.OP_ARRIVAL, payload).encode())

# --- the frame loop ---------------------------------------------------------------

func _process(_delta: float) -> void:
	if state != State.OFF:
		poll(Time.get_ticks_msec())

## One frame's work at `now` (msec); a test calls it with its own clock.
func poll(now: int) -> void:
	if state == State.ASKING:
		if host.world() == null or not host.connected():
			_off(Rest.BLOCKED, Locale.t("bot.left_world"), "the character left the world")
		elif host.asked_too_long(now):
			# Neither an answer nor the ping's echo: the server is told the
			# bot is off, in case the hello is read after all.
			_off(Rest.BLOCKED, Locale.t("bot.no_answer", {"seconds": BotHost.SERVER_TIMEOUT_MS / 1000}), "the server did not answer")
		return
	if state != State.ON:
		return
	var w = host.world()
	if w == null or not host.connected():
		_off(Rest.BLOCKED, Locale.t("bot.left_world"), "the character left the world")
		return
	host.tick(now)
	var speed := host.speed_update(w)
	if speed != null:
		_fed.append_array(speed.encode())
	var stand := host.stand_update(w, now)
	if stand != null:
		_fed.append_array(stand.encode())
	if not _fed.is_empty():
		var f0 := Time.get_ticks_usec()
		var fed_bytes := _fed.size()
		bot.feed(_fed)
		_fed = PackedByteArray()
		_slow("feed() of %d byte(s)" % fed_bytes, f0)
	var t0 := Time.get_ticks_usec()
	var out: PackedByteArray = bot.step(now)
	var took := Time.get_ticks_usec() - t0
	if files_read:
		steps += 1
		step_usec_sum += took
		step_usec_max = maxi(step_usec_max, took)
	else:
		reading_steps += 1
		reading_usec_sum += took
		reading_usec_max = maxi(reading_usec_max, took)
		if _last_poll_usec != 0:
			reading_gap_usec_max = maxi(reading_gap_usec_max, t0 - _last_poll_usec)
		_last_poll_usec = t0
	var l0 := Time.get_ticks_usec()
	_take_lines()
	_take_alerts()
	_slow("take_lines() and the window's log", l0)
	if not bool(bot.is_started()):
		var why := String(bot.last_error())
		_off(Rest.ENDED, why if why != "" else "the bot ended", "the bot ended: %s" % why)
		return
	_check_ready()
	if state != State.ON:
		return
	# Round 919: after _check_ready(), so that a request in the very step
	# the bot became ready counts (round 918's measure took the next one).
	if files_read and first_request_after_usec == 0 and not out.is_empty():
		first_request_after_usec = t0 - _clicked_usec
	if _stats_at < 0 or now - _stats_at >= STATS_EVERY_MS:
		_stats_at = now
		_take_stats()
		_take_journey()
	_carry_out(out)
	if _map_only and _map_sent and journey != JOURNEY_GOING:
		map_notice.emit(Locale.t("bot.travel_result", {"result": journey}))
		turn_off()

## Round 919: the run's figures from the library ("what<TAB>how much" a
## line), when it has stats().
func _take_stats() -> void:
	if bot == null or not bot.has_method("stats"):
		return
	var got: Array = []
	for line in PackedStringArray(bot.stats()):
		var cut := line.find("\t")
		if cut > 0:
			got.append([line.substr(0, cut), line.substr(cut + 1)])
	stats = got
	stats_changed.emit()

# --- going somewhere (round 928) -------------------------------------------------

## The library's words while an order is under way.
const JOURNEY_GOING := "on the way"

## The normal handshake and server policy apply even to a single trip.
## While loading, the most recent click replaces the earlier one.
func map_go_to(point: Vector2i, region: int = 0) -> void:
	_map_region = region
	_map_point = point
	_map_pending = "%d %d" % [point.x, point.y]
	if state == State.OFF:
		_map_only = true
		turn_on(Time.get_ticks_msec())
	if state == State.ON and files_read:
		_send_map_order()
	elif state != State.OFF:
		var label := "X %d, Z %d" if region else "X %d, Y %d"
		map_notice.emit(Locale.t("bot.preparing", {"place": label % [point.x, point.y]}))

func _send_map_order() -> void:
	if _map_pending == "":
		return
	var target := _map_pending
	_map_pending = ""
	var result: String
	if _map_region == 0:
		result = go_to(target)
	elif int(net._spawn_dungeon) != _map_region:
		result = "error: " + Locale.t("bot.left_dungeon")
	elif not bot.has_method("go_to_dungeon"):
		result = "error: dungeon travel needs oBot 0.2.8 or later"
	else:
		result = String(bot.go_to_dungeon(_map_region, _map_point.x, _map_point.y))
		_take_journey()
	_map_sent = not result.begins_with("error:")
	map_notice.emit(result)
	if _map_only and not _map_sent:
		turn_off()

## Whether the bot is on and its library can go somewhere.
func can_go_to() -> bool:
	return state == State.ON and bot != null and bot.has_method("go_to") and bot.has_method("go_to_monster")

## A place written as the minimap's X and Y ("6437 1029", "6437, 1029"):
## [x, y]; with a third number, the radius to hunt within there (round 935):
## [x, y, radius]; [] for anything else, which is a hunting area's name or a
## monster's.
static func place_of(text: String) -> Array:
	var words := text.replace(",", " ").split(" ", false)
	if words.size() < 2 or words.size() > 3:
		return []
	var out := []
	for w in words:
		if not w.is_valid_float():
			return []
		out.append(float(w))
	return out

## Round 935: whether `text` is the name of one of the profile's hunting
## areas (the library's areas(), oBot 0.2.2: a line each, the name first,
## tab-separated), in any case.
func is_area(text: String) -> bool:
	if bot == null or not bot.has_method("areas"):
		return false
	var name := text.strip_edges().to_lower()
	for line in bot.areas():
		if String(line).get_slice("\t", 0).to_lower() == name:
			return true
	return false

## Sends the character to `where`: a place (place_of) or a monster's name.
## The library's words for the order, or "error: " and why not.
func go_to(where: String) -> String:
	if state != State.ON or bot == null:
		return "error: " + Locale.t("bot.start_first")
	if not can_go_to():
		return "error: this oBot cannot go somewhere (0.2.0 or later can)"
	var text := where.strip_edges()
	if text == "":
		return "error: " + Locale.t("bot.go_what")
	var xy := place_of(text)
	var said: String
	if xy.size() == 3:
		if not bot.has_method("go_to_hunt"):
			return "error: this oBot cannot hunt where it goes (0.2.2 or later can)"
		said = String(bot.go_to_hunt(xy[0], xy[1], xy[2]))
	elif xy.size() == 2:
		said = String(bot.go_to(xy[0], xy[1]))
	elif is_area(text) and bot.has_method("go_to_area"):
		said = String(bot.go_to_area(text))
	else:
		_read_names()
		said = String(bot.go_to_monster(MacroNames.english(text, MacroNames.monsters)[0]))
	_take_journey()
	return said

## Stops going somewhere.
func stop_going() -> void:
	_map_pending = ""
	if _map_only:
		turn_off()
		return
	if bot != null and bot.has_method("stop_going"):
		bot.stop_going()
		_take_journey()

func _take_journey() -> void:
	var words := String(bot.journey()) if bot != null and bot.has_method("journey") else ""
	if words != journey:
		journey = words
		journey_changed.emit()

## The requests of one step, in the game's framing: each is carried out
## through the request table, or fed back as REFUSED.
func _carry_out(out: PackedByteArray) -> void:
	var at := 0
	while at + Packet.HEADER_SIZE <= out.size():
		var size := int(out.decode_u16(at)) & Packet.MAX_PAYLOAD
		var opcode := int(out.decode_u16(at + 2))
		var end := at + Packet.HEADER_SIZE + size
		if end > out.size():
			break
		var c0 := Time.get_ticks_usec()
		var refusal := host.request(Packet.new(opcode, out.slice(at + Packet.HEADER_SIZE, end)))
		_slow("carrying out 0x%04X" % opcode, c0)
		if not refusal.is_empty():
			_fed.append_array(Packet.new(BotBridgeProto.OP_REFUSED, refusal).encode())
		at = end
	if at != out.size():
		_say(Locale.t("bot.bytes_dropped", {"count": out.size() - at}))

## A part of a frame's work that took SLOW_USEC or more since `t0` is one
## log line of the client's (not of the bot's window): a hitch the player
## feels has a name. step() has its own measures.
const SLOW_USEC := 20000
var slow_parts := 0

func _slow(what: String, t0: int) -> void:
	var took := Time.get_ticks_usec() - t0
	if took >= SLOW_USEC:
		slow_parts += 1
		print("BotBuiltin: slow -- %s took %.1f ms" % [what, took / 1000.0])

# --- starting and stopping ----------------------------------------------------------

## The server accepted (or does not know of bots): the bot is made and
## started.
func _start(knows: bool) -> void:
	# Before the payload is made: it carries "server knows".
	host.server_knows = knows
	var payload := host.arrival()
	if payload.is_empty():
		_off(Rest.BLOCKED, Locale.t("bot.not_in_world"), "the character is not in the world")
		return
	follow_character()
	var profile := ""
	var where := ProjectSettings.globalize_path(profile_path)
	if _map_only:
		_say(Locale.t("bot.travel_only"))
	elif FileAccess.file_exists(profile_path):
		profile = FileAccess.get_file_as_string(profile_path)
		if editor_unsaved():
			_say(Locale.t("bot.starts_with_saved"))
	else:
		profile = server_profile()
		where = server_profile_path()
		if profile == "":
			where = ProjectSettings.globalize_path(profile_path)
			_say(Locale.t("bot.nothing_to_do", {"file": where}))
		else:
			_say(Locale.t("bot.starts_with_servers"))
	var made: Object = make_bot.call() if make_bot.is_valid() else null
	if made == null or not made.has_method("api") or int(made.api()) != OBotLibrary.API:
		_off(Rest.ENDED, Locale.t("bot.wrong_library"), "no usable library")
		return
	var t0 := Time.get_ticks_usec()
	if made.has_method("set_packs"):
		made.set_packs(packs_over(AssetArchives.current()))
	if made.has_method("set_folder"):
		made.set_folder(GameFolder.dir())
	var ok: bool = made.start(in_english(profile), payload, _archive_for(made, Pk2Config.media_path()), _archive_for(made, Pk2Config.data_path()))
	start_usec = Time.get_ticks_usec() - t0
	if not ok:
		var why := String(made.last_error())
		_off(Rest.ENDED, why if why != "" else Locale.t("bot.not_started"), "the library refused: %s" % why)
		return
	bot = made
	host.begin(knows)
	state = State.ON
	rest = Rest.OFF
	rest_detail = ""
	steps = 0
	step_usec_sum = 0
	step_usec_max = 0
	files_read = false
	reading_steps = 0
	reading_usec_sum = 0
	reading_usec_max = 0
	reading_gap_usec_max = 0
	ready_after_usec = 0
	first_request_after_usec = 0
	_started_usec = Time.get_ticks_usec()
	_last_poll_usec = 0
	_fed = PackedByteArray()
	behaviours = PackedStringArray()
	stats = []
	_stats_at = -1
	stats_changed.emit()
	bot.set_running(true)
	host.ask_view()
	host.show_label(true, Locale.t("bot.travel" if _map_only else LABEL_TEXT))
	print("BotBuiltin: the bot is on (%s; the server %s; start() took %.1f ms; profile %s)" % [
		String(bot.version()), "accepted it" if knows else "does not know of bots", start_usec / 1000.0,
		where if profile != "" else "none"])
	_say(Locale.t("bot.is_on", {"version": String(bot.version())}))
	_take_lines()
	_check_ready()
	changed.emit()

## The library has read the game files and made the behaviours: their names
## are taken for the window, once.
func _check_ready() -> void:
	if files_read or bot == null or not bool(bot.is_ready()):
		return
	files_read = true
	ready_after_usec = Time.get_ticks_usec() - _clicked_usec
	behaviours = bot.behaviours()
	print("BotBuiltin: the bot is ready %.1f ms after start() came back, %.1f ms after the click; behaviours %s; while reading: %d steps, mean %.1f us, worst %d us, longest time between two frames %.1f ms" % [
		(Time.get_ticks_usec() - _started_usec) / 1000.0, ready_after_usec / 1000.0, ", ".join(behaviours), reading_steps,
		float(reading_usec_sum) / float(maxi(reading_steps, 1)), reading_usec_max, reading_gap_usec_max / 1000.0])
	_send_map_order()
	changed.emit()

## The bot, or the attempt, is over: the object is stopped, the server is
## told the hello with state 0 (it was told state 1), the label goes.
func _off(why: int, detail: String, log_why: String) -> void:
	var was := state
	if bot != null:
		_take_lines()
		_take_stats()
		bot.stop()
	bot = null
	_take_journey()
	_fed = PackedByteArray()
	host.send_hello(false)
	host.reset()
	host.show_label(false)
	state = State.OFF
	if was == State.ON:
		print("BotBuiltin: the bot is off (%s); %d steps, mean %.1f us, worst %d us; first request %.1f ms after the click" % [
			log_why.replace("\n", " "), steps, float(step_usec_sum) / float(maxi(steps, 1)), step_usec_max, first_request_after_usec / 1000.0])
		if why == Rest.OFF:
			_say(Locale.t("bot.is_off"))
	else:
		print("BotBuiltin: the bot did not start (%s)" % log_why.replace("\r", "").replace("\n", " "))
	_rest(why, detail)

## Off, with what the status line says; a reason goes to the log too.
func _rest(why: int, detail: String) -> void:
	var from_map := _map_only or _map_pending != ""
	_map_only = false
	_map_pending = ""
	_map_sent = false
	rest = why
	# The library's reason can be several lines (a profile's parse error):
	# the status line and the log's row are one line each.
	rest_detail = detail.replace("\r", "").replace("\n", " ")
	if why != Rest.OFF:
		_say(status_text())
		if from_map:
			map_notice.emit(status_text())
	changed.emit()

## Round 1187: what `set` lays over the base archives, for the library: the
## packs, a later one over an earlier one, then the custom/ folder when it
## holds anything. Without them the bot read tables the game does not show:
## with the skills' names in a pack, no skill of a profile was found.
static func packs_over(set: AssetArchives) -> PackedStringArray:
	var out := PackedStringArray()
	if set == null:
		return out
	for path in set.pack_paths:
		out.append(_absolute(path))
	if not set.overlay.custom.is_empty():
		out.append(_absolute(set.custom_dir))
	return out

## An archive's path as `made` takes it: one that takes packs reads a .pk3 too.
static func _archive_for(made: Object, path: String) -> String:
	if path.get_extension().to_lower() in ["pk3", "zip"]:
		return _absolute(path) if made.has_method("set_packs") else ""
	return archive_path(path)

## The client's archive for the library: an absolute path of a .pk2, "" for
## none (the library then plays without the tables and says so).
static func archive_path(path: String) -> String:
	return _absolute(path) if path.get_extension().to_lower() == "pk2" else ""

static func _absolute(path: String) -> String:
	if path.begins_with("res://") or path.begins_with("user://"):
		path = ProjectSettings.globalize_path(path)
	if path.is_relative_path():
		var here := DirAccess.open(".")
		if here != null:
			path = here.get_current_dir().path_join(path)
	return path

# --- the profile (round 916) ----------------------------------------------------------

## The library's object for the example and the verdicts, null when there is
## no usable library.
func _profile_tool() -> Object:
	if not _tool_asked:
		_tool_asked = true
		var made: Object = make_bot.call() if make_bot.is_valid() else null
		if made != null and made.has_method("api") and int(made.api()) == OBotLibrary.API:
			_tool = made
	return _tool

## Whether the library can give a profile to start from (round 912's cannot).
func has_example() -> bool:
	var t := _profile_tool()
	return t != null and t.has_method("example_profile")

## Whether the library can say what is wrong with a profile's text.
func can_check() -> bool:
	var t := _profile_tool()
	return t != null and t.has_method("check_profile")

## The profile the server delivered with the game; "" when there is none, and
## when the library would not take it: a player can do nothing about that,
## and the bot is theirs all the same.
func server_profile() -> String:
	var path := server_profile_path()
	var f := FileAccess.open(path, FileAccess.READ) if FileAccess.file_exists(path) else null
	if f == null or f.get_length() > SERVER_PROFILE_MAX:
		return ""
	var text := f.get_as_text().replace("\r\n", "\n")
	if text == _server_text:
		return text if _server_good else ""
	_server_text = text
	var why := check_profile(text)
	_server_good = why == ""
	if why != "":
		push_warning("BotBuiltin: %s is not used: %s" % [path, why])
	return text if _server_good else ""

static func server_profile_path() -> String:
	return ClientConfig.setting_dir().path_join(SERVER_PROFILE)

## What a character without a profile begins with: the server's, else the
## library's example, "" when there is neither.
func example_profile() -> String:
	var servers := server_profile()
	if servers != "":
		return servers
	return String(_profile_tool().example_profile()).replace("\r\n", "\n") if has_example() else ""

## What is wrong with `text` as a profile, in the library's words on one
## line; "" when start() would take it (or when the library cannot say:
## can_check()). It is given what start() is given.
func check_profile(text: String) -> String:
	if not can_check():
		return ""
	var t0 := Time.get_ticks_usec()
	var verdict := String(_profile_tool().check_profile(in_english(text), _archive_for(_profile_tool(), Pk2Config.media_path()), _archive_for(_profile_tool(), Pk2Config.data_path())))
	check_usec_last = Time.get_ticks_usec() - t0
	check_usec_max = maxi(check_usec_max, check_usec_last)
	checks += 1
	_slow("check_profile() of %d character(s)" % text.length(), t0)
	return verdict.replace("\r", "").replace("\n", " ").strip_edges()

## Round 922: whether the library can give a profile's keys and make its
## text from them (the Macro page; oBot 89360c5 and later).
func can_edit_fields() -> bool:
	var t := _profile_tool()
	return t != null and t.has_method("profile_fields") and t.has_method("profile_text")

## A profile's keys: {"fields": {table: {key: value}}} with only what the
## text holds, or {"error": why} (the text is not TOML).
func profile_fields(text: String) -> Dictionary:
	if not can_edit_fields():
		return {"error": "this bot library cannot give a profile's keys"}
	return _json_reply(String(_profile_tool().profile_fields(text)))

## A profile's text from its keys as profile_fields gives them: {"text":
## ...}, or {"error": why}. The library writes no comment.
func profile_text(fields: Dictionary) -> Dictionary:
	if not can_edit_fields():
		return {"error": "this bot library cannot write a profile from its keys"}
	return _json_reply(String(_profile_tool().profile_text(JSON.stringify(fields))))

## Round 1295: a profile's text as the library reads it: with the English names
## of its skills and monsters (MacroNames). As it is in English, without the
## calls above, and when it is no TOML, so that the library says what is wrong.
func in_english(text: String) -> String:
	if text == "" or GameLanguage.code() == GameLanguage.ENGLISH or not can_edit_fields():
		return text
	_read_names()
	var fields: Variant = profile_fields(text).get("fields")
	if not fields is Dictionary or not MacroNames.to_english(fields):
		return text
	return str(profile_text(MacroSpecs.wholes(fields)).get("text", text))

func _read_names() -> void:
	MacroNames.read(names_archive.call() if names_archive.is_valid() else null)

static func _json_reply(reply: String) -> Dictionary:
	var v: Variant = JSON.parse_string(reply)
	if v is Dictionary:
		return v
	return {"error": "the library's answer is not JSON"}

## Round 922: whether the bot drinks the potions now: it is on and runs its
## "protect" behaviour, which a profile's [potions] section makes. The
## game's Auto Potion steps aside meanwhile (World3D._auto_potion_can_act).
func drinks_potions() -> bool:
	return state == State.ON and behaviours.has("protect")

func _net_text(what: String) -> String:
	var v: Variant = net.get(what) if net != null else null
	return String(v) if v is String else ""

## Round 1187: the profile's file of a character: its account's name and its
## own, each percent-encoded, so that any name makes a file name and the "@"
## between them is in neither. The server takes both names whatever their
## case, so they are written in lower case. "" with no character.
static func path_for(account: String, character: String) -> String:
	if character == "":
		return ""
	return PROFILE_DIR.path_join("%s@%s.toml" % [account.to_lower().uri_encode(), character.to_lower().uri_encode()])

## Round 1187: the editor's text goes with the character: another one's is
## put aside, unsaved changes and all, and this one's taken up again. Called
## wherever the editor or a start is about to use it.
func follow_character() -> void:
	var path := profile_path
	if path == _editor_of or _editor_of == "":
		_editor_of = path
		return
	if _editor_of != "" and editor_loaded:
		_editors[_editor_of] = [editor_text, editor_disk]
	var kept: Array = _editors.get(path, [])
	editor_loaded = not kept.is_empty()
	editor_text = String(kept[0]) if editor_loaded else ""
	editor_disk = kept[1] if editor_loaded else null
	_editor_of = path

## The text of the profile every character shared before round 1187, for a
## character without one of its own; "" when there is none to offer.
func old_profile() -> String:
	if _path_set != "" or profile_path == "" or profile_exists() or not FileAccess.file_exists(OLD_PROFILE_PATH):
		return ""
	return FileAccess.get_file_as_string(OLD_PROFILE_PATH).replace("\r\n", "\n")

func profile_exists() -> bool:
	return FileAccess.file_exists(profile_path)

## The file's text ("" when there is none: ask profile_exists()).
func read_profile() -> String:
	return FileAccess.get_file_as_string(profile_path) if profile_exists() else ""

## Writes the file. "" when written, else why not.
func save_profile(text: String) -> String:
	if profile_path == "":
		return Locale.t("bot.no_character")
	DirAccess.make_dir_recursive_absolute(PROFILE_DIR)
	var f := FileAccess.open(profile_path, FileAccess.WRITE)
	if f == null:
		return Locale.t("bot.cannot_write", {"file": ProjectSettings.globalize_path(profile_path), "error": error_string(FileAccess.get_open_error())})
	f.store_string(text)
	var err := f.get_error()
	f.close()
	if err != OK:
		return Locale.t("bot.not_whole", {"file": ProjectSettings.globalize_path(profile_path), "error": error_string(err)})
	print("BotBuiltin: the profile was saved (%d characters) to %s" % [text.length(), ProjectSettings.globalize_path(profile_path)])
	return ""

## Whether the Profile page holds text that is not in the file.
func editor_unsaved() -> bool:
	if not editor_loaded:
		return false
	if editor_disk == null:
		return editor_text != ""
	return editor_text != String(editor_disk)

# --- the log --------------------------------------------------------------------------

func _take_lines() -> void:
	if bot == null:
		return
	var said: PackedStringArray = bot.take_lines()
	if said.is_empty():
		return
	for l in said:
		_keep(l)
	log_changed.emit()

## Round 935: the library's alerts (oBot 0.2.2's take_alerts(): "kind\ttext"
## lines -- the character died, a whisper, a game master, a unique in view,
## the game lost). Each goes into the log as "Alert: ..." and up on the
## screen as the warning banner, the one the game raises for its own
## warnings (World3D._show_banner). An older library has none.
func _take_alerts() -> void:
	if bot == null or not bot.has_method("take_alerts"):
		return
	var got: PackedStringArray = bot.take_alerts()
	if got.is_empty():
		return
	var w = host.world()
	for line in got:
		var cut := line.find("\t")
		var text := line.substr(cut + 1) if cut >= 0 else line
		_keep("Alert: " + text)
		if w != null and w.has_method("_show_banner"):
			w._show_banner("warning", "oBot: " + text)
	log_changed.emit()

## A line of the client's own in the bot's log.
func _say(line: String) -> void:
	_keep(line)
	log_changed.emit()

func _keep(line: String) -> void:
	if _qa_log:
		print("BOT: " + line)
	lines.append(line)
	lines_total += 1
	if lines.size() > LOG_KEPT:
		lines = lines.slice(lines.size() - LOG_KEPT)
