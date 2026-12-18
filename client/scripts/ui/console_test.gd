extends SceneTree

## Tests for the chat-input slash console. Headless: the console talks to the
## world only through a host dictionary of Callables, so recording stubs stand
## in for World3D and every branch is checked without a window.

var _failures := 0
var _logged: PackedStringArray = []
var _calls: Dictionary = {}

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _joined() -> String:
	return "\n".join(_logged)

func _reset() -> void:
	_logged = []
	_calls = {}

## A host whose callables record what the console asked of them.
func _host() -> Dictionary:
	return {
		"log": func(t: String) -> void: _logged.append(t),
		"open_help": func() -> void: _calls["open_help"] = true,
		"where": func() -> PackedStringArray: return PackedStringArray(["zone: jangan", "region 97/168"]),
		"log_path": func() -> String: return "/home/x/.local/share/opensro/logs/opensro.log",
		"open_log_dir": func() -> bool: return false,
		"copy_payload": func() -> String: return "== build\nx",
		"set_clipboard": func(s: String) -> void: _calls["clipboard"] = s,
		"fps": func() -> float: return 59.5,
		"entities": func() -> String: return "monsters 3, npcs 2, players 1, ground items 0",
		"set_wire": func(on: bool) -> void: _calls["wire"] = on,
		"set_camera_mode": func(m: String) -> bool: _calls["cam"] = m; return m == "free" or m == "orbit",
		"recent_errors": func(_n: int) -> PackedStringArray: return PackedStringArray(["SCRIPT ERROR: boom"]),
		"whisper": func(n: String, m: String) -> void: _calls["whisper"] = [n, m],
		"unstuck": func() -> void: _calls["unstuck"] = true,
		"forward_gm": func(line: String) -> void: _calls["gm"] = line,
		"duel": func(verb: String, arg: String) -> void: _calls["duel"] = [verb, arg],
		"set_ui_scale": func(p: int) -> String: _calls["ui_scale"] = p; return "UI scale %d%%." % p,
		"set_name_range": func(v: float) -> float: _calls["names"] = v; return clampf(v, NamePlates.AUTO, 400.0),
	}

func _test_non_slash_is_not_handled() -> void:
	_reset()
	var c := Console.new(_host())
	_check(c.submit("hello world") == false, "a non-slash line is not a command")
	_check(_logged.is_empty(), "a non-slash line logs nothing")

func _test_help_opens_window_and_prints() -> void:
	_reset()
	var c := Console.new(_host())
	c.submit("/help")
	_check(_calls.get("open_help", false) == true, "/help opens the help window")
	_check(_joined().contains("/where"), "/help prints the one-line help")
	_check(not _joined().contains("GM tools"), "no GM line for a non-GM")
	# With an argument the window does not open, but help still prints.
	_reset()
	c.submit("/help playing")
	_check(_calls.get("open_help", false) == false, "/help <topic> does not open the window")
	_check(_joined().contains("/where"), "/help <topic> still prints help")

func _test_gm_help_line_when_gm() -> void:
	_reset()
	var c := Console.new(_host())
	c.is_gm = true
	c.submit("/help playing")
	_check(_joined().contains("GM tools: /tp"), "a GM sees the GM line in help")

func _test_client_commands() -> void:
	_reset()
	var c := Console.new(_host())
	c.submit("/where")
	_check(_joined().contains("region 97/168"), "/where prints the report")

	_reset()
	c.submit("/fps")
	_check(_joined().contains("59.5"), "/fps prints the frame rate")

	_reset()
	c.submit("/entities")
	_check(_joined().contains("monsters 3"), "/entities prints counts")

	# Round 789: /layer answers from the archive set (no archives in a test
	# run: the path is in no layer, and the answer says so).
	_reset()
	c.submit("/layer prim\\mtrl\\none.ddj")
	_check(_joined().contains("prim\\mtrl\\none.ddj -> "), "/layer names the path and its layer")
	_reset()
	c.submit("/layer")
	_check(_joined().contains("Usage: /layer"), "/layer alone prints its usage")

	_reset()
	c.submit("/log")
	_check(_joined().contains("opensro.log"), "/log prints the log path")

	_reset()
	c.submit("/copy")
	_check(_calls.has("clipboard") and String(_calls["clipboard"]).contains("== build"), "/copy sets the clipboard")
	_check(_joined().contains("Copied"), "/copy confirms")

	_reset()
	c.submit("/errors")
	_check(_joined().contains("SCRIPT ERROR: boom"), "/errors prints recent errors")

func _test_wire_and_cam_validate() -> void:
	var c := Console.new(_host())
	_reset()
	c.submit("/wire on")
	_check(_calls.get("wire") == true, "/wire on turns wire logging on")
	_reset()
	c.submit("/wire")
	_check(_joined().contains("Usage: /wire"), "/wire with no argument prints usage")
	_check(not _calls.has("wire"), "/wire with no argument does nothing")
	_reset()
	c.submit("/cam free")
	_check(_calls.get("cam") == "free", "/cam free sets the camera")
	_reset()
	c.submit("/cam sideways")
	_check(_joined().contains("Usage: /cam"), "an invalid camera mode prints usage")

func _test_whisper_and_unstuck() -> void:
	var c := Console.new(_host())
	_reset()
	c.submit("/w Aria hello there")
	_check(_calls.get("whisper") == ["Aria", "hello there"], "/w forwards name and message")
	_reset()
	c.submit("/w Aria")
	_check(_joined().contains("Usage: /w"), "/w with no message prints usage")
	_reset()
	c.submit("/unstuck")
	_check(_calls.get("unstuck", false) == true, "/unstuck calls the host")

func _test_gm_forwarding_and_unknown() -> void:
	var c := Console.new(_host())
	_reset()
	c.submit("/tp -300 -880")
	_check(_calls.get("gm") == "tp -300 -880", "a GM command is forwarded to the server verbatim (no slash)")
	_check(_logged.is_empty(), "forwarding a GM command prints nothing locally (the server replies)")
	for alias in ["/berserk", "/hwan"]:
		_reset()
		c.submit(alias + " 5")
		_check(_calls.get("gm") == "hwan 5", alias + " uses the existing orb command")
	_check(c.gm_help_line().contains("/berserk") and not c.gm_help_line().contains("/hwan"),
		"GM help uses the player-facing command")
	# Every GM word the server's help line names is forwarded -- /heal was
	# missing from the list once and silently became "unknown command".
	for word in ["tp", "goto", "give", "item", "gold", "level", "heal", "spawn", "kill", "durability", "sp"]:
		_reset()
		c.submit("/" + word)
		_check(_calls.get("gm") == word, "/%s is forwarded to the server" % word)
	_reset()
	c.submit("/frobnicate 1 2")
	_check(_joined().contains("Unknown command /frobnicate"), "an unknown command gets the help line")
	_check(_joined().contains("/where"), "the unknown-command reply carries the help")

## Round 848: the commands that replaced the native Duel tab and the debug
## panel's two player settings.
func _test_round848_commands() -> void:
	_reset()
	var c := Console.new(_host())
	c.submit("/duel Aria Lee")
	_check(_calls.get("duel") == ["challenge", "Aria Lee"], "/duel <name> challenges that name (got %s)" % [_calls.get("duel")])
	for verb in ["accept", "decline", "hit"]:
		_reset()
		c.submit("/duel " + verb.to_upper())
		_check(_calls.get("duel") == [verb, ""], "/duel %s answers or strikes (got %s)" % [verb, _calls.get("duel")])
	_reset()
	c.submit("/duel")
	_check(not _calls.has("duel") and _joined().contains("Usage: /duel"), "/duel alone prints its usage and sends nothing")
	_reset()
	c.submit("/uiscale 1.5")
	_check(_calls.get("ui_scale") == 150 and _joined().contains("UI scale 150%."), "/uiscale 1.5 sets 150 %% and says so (%s)" % _joined())
	# Round 854: snapped to the Option window's list (UiScaleChoices).
	for case in [["150%", 150], ["125", 125], ["1.3", 125], ["0.5", 100], ["275", 250], ["2.8", 300], ["900", 500]]:
		_reset()
		c.submit("/uiscale " + String(case[0]))
		_check(_calls.get("ui_scale") == case[1], "/uiscale %s snaps to %d%% (got %s)" % [case[0], case[1], _calls.get("ui_scale")])
	_reset()
	c.submit("/uiscale 0")
	_check(not _calls.has("ui_scale") and _joined().contains("Usage: /uiscale") and _joined().contains("500%"), "/uiscale 0 prints its usage with the list")
	_reset()
	c.submit("/uiscale big")
	_check(not _calls.has("ui_scale") and _joined().contains("Usage: /uiscale"), "/uiscale with no number prints its usage")
	_reset()
	c.submit("/names 150")
	_check(_calls.get("names") == 150.0 and _joined().contains("Names shown within 150."), "/names 150 sets the name range (%s)" % _joined())
	_reset()
	c.submit("/names auto")
	_check(_calls.get("names") == NamePlates.AUTO, "/names auto follows the visible model")
	_reset()
	c.submit("/names")
	_check(not _calls.has("names") and _joined().contains("Usage: /names"), "/names alone prints its usage")
	_check(c.help_line().contains("/uiscale") and c.help_line().contains("/names") and c.help_line().contains("/duel"),
		"the help line lists /uiscale, /names and /duel")

func _test_partial_host_is_safe() -> void:
	# A host missing most callables must not crash: a missing entry is a no-op.
	var c := Console.new({"log": func(t: String) -> void: _logged.append(t)})
	_reset()
	c.submit("/where")   # no "where" callable
	c.submit("/copy")    # no "copy_payload"/"set_clipboard"
	c.submit("/fps")
	_check(true, "a partial host does not crash the console")

func _init() -> void:
	_test_non_slash_is_not_handled()
	_test_help_opens_window_and_prints()
	_test_gm_help_line_when_gm()
	_test_client_commands()
	_test_wire_and_cam_validate()
	_test_whisper_and_unstuck()
	_test_gm_forwarding_and_unknown()
	_test_round848_commands()
	_test_partial_host_is_safe()

	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)
