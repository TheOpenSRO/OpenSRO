extends Node
class_name ArenaUi

## Round 1040: the battle arena in the client (docs/protocol/battle_arena.md):
## the manager's lines, the sign-up windows, the news' texts, and the match's
## clock, score, ranking and result. World3D makes one (_wire_arena) and gives
## it itself; the bytes are ArenaNet's. READ c:0x89f860 and c:0x89c940 unless a
## line says otherwise.

const KEY_KIND := "arena_kind:"
const KEY_JOIN := "arena_join:"
const KEY_CANCEL := "arena_cancel"
## The manager's words for each kind (c:0x70380b).
static var TALK_KEYS := ["SN_NPC_BATTLE_ARENA_MANAGER_RANDOMMATCH_BS", "SN_NPC_BATTLE_ARENA_MANAGER_PARTY_BS",
	"SN_NPC_BATTLE_ARENA_MANAGER_GUILD_BS", "SN_NPC_BATTLE_ARENA_MANAGER_JOB_BS"]
## The codenames of the arena's flags and flagpoles begin with this (s:0x6644c0).
const FLAG_OBJECT := "NPC_BATTLE_ARENA_FLAGWAR_"
## The five seconds at a flag or pole (c:0x9dafe0(5)).
const PLACE_SECONDS := 5
const REVIVE_SECONDS := 10
## CIFTimerWnd's width in ginterface.txt, when the archive names none.
const CLOCK_WIDTH := 120.0

var world: Node
var word := 0
var rule: ArenaRuleWindow
var guild: ArenaGuildWindow
var score: ArenaScoreWindow
var rank: ArenaRankWindow
var result: ArenaResultWindow
var clock: ArenaClock
## The kind being signed up for and the guild members picked for it.
var kind := -1
var guests := PackedInt64Array()
## The match's kind and goal, -1 outside one.
var match_kind := -1
var match_goal := -1
## The last lines shown (the QA log and the tests).
var lines: PackedStringArray = []
## Callable(op, payload); unset, NetClient's.
var send: Callable

func setup(w: Node) -> void:
	world = w
	NetClient.register_handler(ArenaNet.OP_NEWS, on_news)
	NetClient.change_zone_result.connect(_on_change_zone)
	NetClient.enter_world_result.connect(_on_enter_world)

func _exit_tree() -> void:
	# The table outlives this node: later news goes nowhere.
	NetClient.register_handler(ArenaNet.OP_NEWS, func(_d: PackedByteArray) -> void: pass)
	if NetClient.change_zone_result.is_connected(_on_change_zone):
		NetClient.change_zone_result.disconnect(_on_change_zone)
	if NetClient.enter_world_result.is_connected(_on_enter_world):
		NetClient.enter_world_result.disconnect(_on_enter_world)
	world = null

func _text(key: String) -> String:
	return String(world.call("_resolve_any_text", key, key)) if world != null else key

func _line(key: String, values: Array = []) -> void:
	_say(ArenaNet.fill(_text(key), values))

func _say(text: String) -> void:
	lines.append(text)
	if lines.size() > 40:
		lines = lines.slice(lines.size() - 40)
	print("ARENA line %s" % text)
	if world != null:
		world.call("_log_system", text, HudSystemMessage.TYPE_ALWAYS)

func _send(payload: PackedByteArray) -> void:
	print("ARENA sent 0x74D3 %s" % payload.hex_encode())
	if send.is_valid():
		send.call(ArenaNet.OP_REQUEST, payload)
	else:
		NetClient.call("_send", ArenaNet.OP_REQUEST, payload)

# --- The manager --------------------------------------------------------------

## The manager's lines for his menu word (c:0x6f87b0), before the end line.
static func services(menu: int) -> Array:
	if menu & ArenaNet.MENU_SIGNED_UP:
		return [NpcServiceReader.Service.new(KEY_CANCEL, "Cancel the registration", "UIIT_STT_ARENA_NPC_CANCEL")]
	var k := ArenaNet.kind_key(menu & ArenaNet.MENU_KIND)
	if k == "" or menu & ArenaNet.MENU_GOALS == 0:
		return []
	return [NpcServiceReader.Service.new(KEY_KIND + str(menu & ArenaNet.MENU_KIND), "Battle Arena", k)]

## A line chosen in the talk box; true when it was one of the arena's.
func handle_service(key: String) -> bool:
	if key == KEY_CANCEL:
		_close_talk()
		_send(ArenaNet.encode_cancel())
		_end_talk()
		return true
	if key.begins_with(KEY_KIND):
		var k := int(key.trim_prefix(KEY_KIND))
		if int(world.get("_player_level")) < ArenaNet.MIN_LEVEL:
			_line("UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR")
			return true
		if k >= 0 and k < TALK_KEYS.size():
			world.call("_replace_talk", _text(String(TALK_KEYS[k])),
				[NpcServiceReader.Service.new(KEY_JOIN + str(k), "Register", "UIIT_STT_ARENA_NPC_JOIN")])
		return true
	if key.begins_with(KEY_JOIN):
		kind = int(key.trim_prefix(KEY_JOIN))
		guests = PackedInt64Array()
		_close_talk()
		if kind == ArenaNet.KIND_GUILD:
			open_guild()
		else:
			open_rule()
		return true
	return false

## The talk box goes; the talk itself stays until the sign-up is sent or left,
## since the server takes it only in front of the manager.
func _close_talk() -> void:
	world.call("hide_npc_talk_silently")

func _end_talk() -> void:
	world.call("end_npc_talk")

func _add(w: Control) -> void:
	(world.get("ui_control") as Control).add_child(w)

func _view() -> Vector2:
	return (world.get("ui_control") as Control).size

func _builder() -> UiBuilder:
	return world.get("_ui_builder") as UiBuilder if world != null else null

func _drop(w: Control) -> void:
	if w != null and is_instance_valid(w):
		w.queue_free()

func open_guild() -> void:
	_drop(guild)
	guild = ArenaGuildWindow.new()
	if not guild.build(_builder()):
		guild.free()
		guild = null
		return
	_add(guild)
	guild.centre_on(_view())
	var rows := []
	for m in NetClient.guild_data.members:
		if m.online and m.member_name != NetClient.guild_data.own_name:
			rows.append([m.character_id, m.level, m.member_name])
	guild.set_members(rows)
	guild.chosen.connect(func(ids: PackedInt64Array) -> void:
		guests = ids
		open_rule())
	guild.cancelled.connect(close_sign_up)

func open_rule() -> void:
	_drop(rule)
	rule = ArenaRuleWindow.new()
	if not rule.build(_builder()):
		rule.free()
		rule = null
		_end_talk()
		return
	_add(rule)
	rule.centre_on(_view())
	rule.set_goals(word)
	rule.registered.connect(ask)
	rule.cancelled.connect(close_sign_up)

## "Do you want to enter [kind-goal]?" (c:0x584030), then the request.
func ask(goal: int) -> void:
	var panels = world.get("_hud_panels")
	if panels == null:
		return
	var text := ArenaNet.fill(_text("UIIT_MSG_ARENA_JOIN_WINDOW_CONFIRMATION"),
		[_text(ArenaNet.kind_key(kind)), _text(ArenaNet.goal_key(goal))])
	var box = panels.call("open_academy_box", text, "UIIT_STT_CONFIRM_BOX", "arena")
	if box == null:
		return
	box.yes.connect(func() -> void:
		box.queue_free()
		_send(ArenaNet.encode_join(kind, goal, guests))
		close_sign_up())
	box.no.connect(func() -> void: box.queue_free())

func close_sign_up() -> void:
	_drop(rule)
	_drop(guild)
	rule = null
	guild = null
	_end_talk()

## Escape: the result, then the sign-up windows. True when one closed.
func escape_close() -> bool:
	if result != null:
		_drop(result)
		result = null
		return true
	if rule != null or guild != null:
		close_sign_up()
		return true
	return false

# --- The news -----------------------------------------------------------------

func on_news(payload: PackedByteArray) -> void:
	var n := ArenaNet.decode(payload)
	if n.is_empty():
		print("ARENA news not read: %s" % payload.hex_encode())
		return
	var kind_name := _text(ArenaNet.kind_key(int(n.get("kind", -1))))
	match int(n["what"]):
		ArenaNet.SIGN_UP:
			_goal_lines("UIIT_MGS_ARENA_JOIN_GUIDANCE_DISPLAY", kind_name, int(n["goals"]))
			if world != null:
				world.call("_show_banner", "gm_notice", _text("UIIT_MGS_ARENA_JOIN_GUIDANCE_DISPLAY_NOTIFY"))
			_line("UIIT_MGS_ARENA_JOIN_GUIDANCE")
		ArenaNet.REMINDER:
			_goal_lines("UIIT_MGS_ARENA_JOIN_ING2", kind_name, int(n["goals"]))
			_line("UIIT_MGS_ARENA_JOIN_GUIDANCE")
		ArenaNet.CLOSED:
			_line("UIIT_MGS_ARENA_JOIN_WINDOW_COMPLETION")
		ArenaNet.GOING_ON, ArenaNet.GOING_ON_2:
			_line("UIIT_MGS_ARENA_JOIN_ING")
		ArenaNet.FIVE_MINUTES, ArenaNet.ONE_MINUTE:
			_line("UIIT_MGS_ARENA_START_ALARM", [5 if int(n["what"]) == ArenaNet.FIVE_MINUTES else 1])
			_line("UIIT_MSG_ARENA_GAME_ENTERD_ERORR")
		ArenaNet.START:
			start_match(int(n["kind"]), int(n["goal"]))
		ArenaNet.BEGIN:
			_show_match(true)
			_start_clock(int(n["left"]))
			_line("UIIT_MGS_ARENA_START")
		ArenaNet.ENDED:
			end_match()
			_line("UIIT_MGS_ARENA_END")
		ArenaNet.RESULT:
			_show_result(n)
		ArenaNet.PERSONAL:
			_on_personal(n, kind_name)

func _goal_lines(key: String, kind_name: String, goals: int) -> void:
	for g in [ArenaNet.GOAL_SCORE, ArenaNet.GOAL_FLAG]:
		if goals & ArenaNet.goal_bit(g):
			_line(key, [kind_name, _text(ArenaNet.goal_key(g))])

func _on_personal(n: Dictionary, kind_name: String) -> void:
	var sub := int(n["sub"])
	if ArenaNet.LINE_KEYS.has(sub):
		_line(String(ArenaNet.LINE_KEYS[sub]))
		return
	match sub:
		ArenaNet.SUB_DONE:
			_line("UIIT_MGS_ARENA_CANCEL_DISPLAY" if int(n["action"]) == ArenaNet.ACTION_CANCEL
				else "UIIT_MGS_ARENA_JOIN_WINDOW_COMPLETION_DISPLAY", [kind_name])
		ArenaNet.SUB_POINTS:
			_line("UIIT_MGS_ARENA_SCORE_ACQUISITION", [int(n["points"])])
			if world != null:
				world.call("arena_points_text", int(n["points"]))
		ArenaNet.SUB_BOARD:
			_set_scores(n["scores"])
			if rank != null:
				rank.set_rows(n["rows"])
				rank.visible = true
		ArenaNet.SUB_FLAG_SCORE:
			_set_scores(n["scores"])
		ArenaNet.SUB_FLAG_OURS:
			_line("UIIT_MSG_FLAGWAR_PICKUP_FLAG_OURTEAM", [String(n["name"])])
		ArenaNet.SUB_INSTALLED:
			_line("UIIT_MGS_ARENA_FLAGWAR_INSTALLED_DISPLAY",
				[_text(String(ArenaNet.TEAM_KEYS[0 if int(n["team"]) == 0 else 1])), String(n["name"])])
		ArenaNet.SUB_PLACING:
			var bars = world.get("_strip_bars") if world != null else null
			if bars != null:
				bars.start(NetClient.own_character_id & 0xffffffff, PLACE_SECONDS, Time.get_ticks_msec())
		ArenaNet.SUB_CLOCK:
			if match_kind < 0:
				start_match(int(n["kind"]), int(n["goal"]))
			_show_match(true)
			_start_clock(int(n["total"]) - int(n["elapsed"]))
		ArenaNet.SUB_REVIVE:
			_line("UIIT_MGS_ARENA_END_GUIDANCE", [REVIVE_SECONDS])

# --- The match ----------------------------------------------------------------

## The windows of a match, hidden until play begins (c:0x4de5c0: a flag match
## has no ranking).
func start_match(k: int, goal: int) -> void:
	end_match()
	match_kind = k
	match_goal = goal
	var b := _builder()
	if b == null:
		return
	score = ArenaScoreWindow.new()
	if score.build(b):
		_add(score)
		score.place_on(_view())
	else:
		score.free()
		score = null
	if goal != ArenaNet.GOAL_FLAG:
		rank = ArenaRankWindow.new()
		if rank.build(b):
			_add(rank)
			rank.place_on(_view())
		else:
			rank.free()
			rank = null
	clock = ArenaClock.new()
	clock.build(b)
	clock.sounded.connect(func() -> void: SoundTable.play_file(ArenaClock.SOUND, _own_place()))
	_add(clock)
	place_clock(clock, b)
	_show_match(false)

## Puts the clock against the minimap's left edge, 68 down (READ c:0x79f030:
## the screen's width - the clock's - 0x81, 0x44; its width is
## ginterface.txt's). It hangs from the right edge, as the minimap does, so it
## stays there when the window changes size.
static func place_clock(c: ArenaClock, b: UiBuilder) -> void:
	var reg := b.window_def(ArenaClock.REGISTRY) if b != null else null
	var w := float(reg.rect.size.x) if reg != null else CLOCK_WIDTH
	c.anchor_left = 1.0
	c.anchor_right = 1.0
	c.offset_left = -w - 129.0
	c.offset_right = -129.0
	c.offset_top = 68.0
	c.offset_bottom = 68.0

func _own_place() -> Vector3:
	var p = world.get("player") if world != null else null
	return (p as Node3D).global_position if p != null and is_instance_valid(p) else Vector3.ZERO

func _show_match(on: bool) -> void:
	for w in [score, rank]:
		if w != null:
			w.visible = on
			w.place_on(_view())

func _start_clock(left_ms: int) -> void:
	if clock != null:
		clock.start(left_ms, Time.get_ticks_msec())

func _set_scores(s: Array) -> void:
	if score != null:
		score.set_scores(int(s[0]), int(s[1]))
		score.visible = true

func _show_result(n: Dictionary) -> void:
	_drop(result)
	result = ArenaResultWindow.new()
	if not result.build(_builder()):
		result.free()
		result = null
		return
	_add(result)
	result.centre_on(_view())
	result.set_result(int(n["outcome"]), score.scores if score != null else [0, 0], int(n["coins"]), int(n["skill_exp"]))
	result.closed.connect(func() -> void: escape_close())
	if clock != null:
		clock.stop()

## Everything of the match but the result window.
func end_match() -> void:
	match_kind = -1
	match_goal = -1
	for w in [score, rank, clock]:
		_drop(w)
	score = null
	rank = null
	clock = null

func _on_change_zone(r: WorldNet.ChangeZoneResult) -> void:
	if r != null and r.ok and (rule != null or guild != null):
		close_sign_up()

## A new entry outside a match (the server says the clock again inside one).
func _on_enter_world(r: WorldNet.EnterWorldResult) -> void:
	if r != null and r.ok:
		end_match()
