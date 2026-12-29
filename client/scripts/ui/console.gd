extends RefCounted
class_name Console

## The chat-input slash-command console. A tester types a command in the
## same chat line they already use; the console runs the client-side ones
## (reporting into chat and the log), forwards the GM ones to the server,
## and answers an unknown command with the help line -- never silence.
##
## It talks to the world through a `host` dictionary of Callables rather than
## reaching into World3D, so it is exercised headless (console_test.gd) with
## recording stubs. A missing host entry is a no-op, so a partial host (a
## test, or the world before everything is wired) never crashes.
##
## This is OpenSRO's own tooling. Everything here is disclosed, not read
## from the original client, which had no slash console.

## Client-side commands the console runs itself.
const CLIENT_COMMANDS := ["help", "where", "log", "copy", "fps", "entities", "wire", "cam", "errors", "w", "whisper", "unstuck", "stuck", "groundprobe", "layer", "grantname", "friend", "invite", "duel", "uiscale", "names"]

## GM commands the console forwards to the server, which gates and runs them.
## Listed so a typo gets the help line while a real GM word reaches the
## server (which refuses a non-GM). Mirrors server/internal/gm's dispatcher.
## server/internal/gm's TestConsoleListsEveryCommand keeps the two in step
## (round 837: /silk and eight older commands were missing here).
## Round 865 stage 3: /academytime (OURS, QA: moves the academy's clock) is
## run by session/gm.go ahead of the dispatcher, and forwarded like the other
## QA commands (/hour, /jobweek, /guildabsent).
const GM_COMMANDS := ["tp", "goto", "give", "item", "avatar", "gold", "level", "heal", "spawn", "spawnunique", "kill", "damage", "durability", "sp", "mastery", "hwan", "notice", "invsize", "speed", "hurt", "afflict", "hour", "ban", "block", "unblock", "blockinfo", "chatban", "unchatban", "tradeban", "untradeban", "questblock", "jobexp", "jobweek", "guildlevel", "guildperm", "guildabsent", "guildgp", "union", "guildwar", "silk", "lottery", "academytime",
	# Round 870: the instanced worlds' GM aids (OURS, the server's
	# gameworlds_gm.go and fgw_gm.go), until now reachable only from a bot.
	"instance", "fgw", "fgwtime", "fgwkill", "fgwpillar",
	# Round 905: a character's device id and the device bans (OURS, the
	# server's gm/devices.go).
	"device", "devban", "devunban", "devbans",
	# Round 907: the characters whose client declared a bot (OURS, the
	# server's gm/bots.go).
	"bots",
	# The account PIN's operator commands (OURS, the server's gm/charlock.go).
	"unpin", "unlock"]

## Set from the server's GM probe reply; decides whether help shows the GM
## line and its window shows the GM section.
var is_gm := false

## The original's chat commands that need a player's name (round 1170, READ
## c:0x7adf70), each word with what it does.
const NAMED := {"party": "party", "invitetoparty": "party", "kick": "kick", "banishfromparty": "kick",
	"trade": "trade", "exchange": "trade"}
## Those that need none. "leave" and "kick" are OURS, short for the original's
## /LeaveTheParty and /BanishFromParty.
const PLAIN := {"leave": "leave", "leavetheparty": "leave", "stall": "stall", "r": "reply", "re": "reply", "reply": "reply",
	"return": "fill_return", "reverse": "fill_reverse", "resurrection": "fill_resurrection",
	"attack": "pet_attack", "charm": "pet_charm", "unsummon": "pet_unsummon", "board": "pet_ride", "dismount": "pet_ride",
	"vanish": "pet_terminate", "follow": "pet_follow", "offensive": "pet_offensive", "defensive": "pet_defensive"}
const NAMED_USAGE := {"party": "command.party", "kick": "command.kick",
	"trade": "command.trade"}

var _host: Dictionary

func _init(host: Dictionary = {}) -> void:
	_host = host

## Handles one chat line that begins with "/". Returns true if it was a
## slash command (always, for such a line) -- the caller sends everything
## else as ordinary chat.
func submit(line: String) -> bool:
	var trimmed := line.strip_edges()
	if not trimmed.begins_with("/"):
		return false
	var body := trimmed.substr(1)
	var parts := body.split(" ", false)
	if parts.is_empty():
		_log(help_line())
		return true
	var cmd := String(parts[0]).to_lower()
	var args: PackedStringArray = parts.slice(1)

	match cmd:
		"berserk":
			# Keep the established wire command and existing GM filter rules.
			_call("forward_gm", ["hwan" if args.is_empty() else "hwan " + " ".join(args)])
		"help":
			_log(help_line())
			if args.is_empty():
				_call("open_help")
		"where":
			for l in _call("where", [], PackedStringArray()):
				_log(l)
		"log":
			var path := String(_call("log_path", [], ""))
			_log("Log file: %s" % path if path != "" else "Log path unknown.")
			if bool(_call("open_log_dir", [], false)):
				_log("Opened the log folder.")
		"copy":
			var payload := String(_call("copy_payload", [], ""))
			if payload == "":
				_log("Nothing to copy yet.")
			else:
				_call("set_clipboard", [payload])
				_log("Copied the debug report (%d chars) to the clipboard." % payload.length())
		"fps":
			_log("FPS: %.1f" % float(_call("fps", [], 0.0)))
		"entities":
			_log(String(_call("entities", [], "no entity counts available")))
		"wire":
			if args.size() != 1 or (String(args[0]) != "on" and String(args[0]) != "off"):
				_log("Usage: /wire on|off (logs every packet's opcode and size)")
			else:
				var on := String(args[0]) == "on"
				_call("set_wire", [on])
				_log("Packet wire logging %s." % ("on" if on else "off"))
		"cam":
			if args.size() != 1:
				_log("Usage: /cam free|orbit")
			elif bool(_call("set_camera_mode", [String(args[0]).to_lower()], false)):
				_log("Camera: %s." % String(args[0]).to_lower())
			else:
				_log("Usage: /cam free|orbit")
		"errors":
			var errs: PackedStringArray = _call("recent_errors", [20], PackedStringArray())
			if errs.is_empty():
				_log("No script errors logged this session.")
			else:
				_log("Last %d script error(s):" % errs.size())
				for e in errs:
					_log(e)
		"w", "whisper":
			_whisper(args)
		"unstuck", "stuck":
			_call("unstuck")
		"groundprobe":
			# Round 579: records the ground's rendering state for a report of
			# white ground (GroundProbe); "quick" skips its A/B checks.
			var mode := String(args[0]).to_lower() if args.size() == 1 else "full"
			if args.size() > 1 or (mode != "full" and mode != "quick"):
				_log("Usage: /groundprobe [quick] (records the ground's rendering state to a file to send us)")
			else:
				for l in _call("ground_probe", [mode], PackedStringArray(["Ground probe unavailable here."])):
					_log(l)
		"layer":
			# Round 789 (OURS): which layer of the archive set serves a path --
			# custom/, a pack, or a base archive (AssetArchives.which).
			if args.is_empty():
				_log("Usage: /layer <archive path> (which pack or archive serves it)")
			else:
				_log(AssetArchives.describe_which(AssetArchives.current().which(" ".join(args))))
		"grantname":
			# Round 814: the own grant name -- the guild line's "[guild * name]"
			# (GuildPlateNet; a member names only themselves, OURS). Nothing
			# after it clears the name. At most 12 bytes (READ, the server's
			# `< 0xd`); the server also runs the name filter.
			var nick := " ".join(args)
			if nick.to_utf8_buffer().size() > GuildPlateNet.MAX_NICKNAME_BYTES:
				_log("Usage: /grantname <name> (at most %d letters; nothing clears it)" % GuildPlateNet.MAX_NICKNAME_BYTES)
			else:
				_call("grant_name", [nick])
		"duel":
			# Round 848 (OURS): the prototype duel (DuelNet), whose only way in
			# was the native Duel tab. /duel <name> challenges; accept,
			# decline and hit answer and strike.
			var verb := String(args[0]).to_lower() if args.size() == 1 else ""
			if args.is_empty():
				_log(Locale.t("command.usage", {"command": "/duel <%s> | /duel accept | /duel decline | /duel hit" % Locale.t("command.name")}))
			elif args.size() == 1 and verb in ["accept", "decline", "hit"]:
				_call("duel", [verb, ""])
			else:
				_call("duel", ["challenge", " ".join(args)])
		"uiscale":
			# Round 848 (OURS): the debug panel's UI scale, for everyone. Round
			# 854: snapped to the Option window's list (UiScaleChoices: 100 % to
			# 500 % in Windows' steps); "150", "150%" and "1.5" all mean 150 %.
			var pct := uiscale_percent(args)
			if pct <= 0:
				_log(Locale.t("command.usage_scale", {"steps": ", ".join(UiScaleChoices.PERCENTS.map(func(p: int) -> String: return UiScaleChoices.label(p)))}))
			else:
				var said := String(_call("set_ui_scale", [pct], ""))
				if said != "":
					_log(said)
		"names":
			# Round 848 (OURS): the debug panel's name range, for everyone.
			if args.size() == 1 and String(args[0]).to_lower() == "auto":
				_call("set_name_range", [NamePlates.AUTO], null)
				_log(Locale.t("command.names_auto"))
			elif args.size() != 1 or not String(args[0]).is_valid_float() or float(args[0]) < 0.0:
				_log(Locale.t("command.usage_names"))
			else:
				var range_set := float(_call("set_name_range", [float(args[0])], -1.0))
				if range_set >= 0.0:
					_log(Locale.t("command.names_range", {"range": int(range_set)}))
		"mute", "unmute":
			# Round 895: retail's whisper block commands (UIIT_STT_CHAT_COMMAND_
			# WHISPER_BLOCK / _ADMISSION, c:0x7af1b5 / 0x7af210): 0x730D {1|2,
			# name}; /mute checks the name first (c:0x8c3cb0), /unmute does not.
			var who := String(args[0]) if args.size() >= 1 else ""
			if who == "":
				_log(Locale.t("command.usage", {"command": "/%s <%s>" % [cmd, Locale.t("command.name")]}))
			elif cmd == "mute" and not bool(_call("name_ok", [who], true)):
				_log(String(_call("name_refusal", [], "Invalid character name.")))
			else:
				_call("whisper_block", [1 if cmd == "mute" else 2, who])
		"unban":
			# Round 895: retail's chat block commands (UIIT_STT_CHAT_COMMAND_
			# BLOCK / _ADMISSION, c:0x7af081 / 0x7af0f9): the PC list.
			if args.size() >= 1:
				_call("chat_block", [false, String(args[0])])
			else:
				_log(Locale.t("command.usage", {"command": "/unban <%s>" % Locale.t("command.name")}))
		"ban" when not is_gm:
			if args.size() >= 1:
				_call("chat_block", [true, String(args[0])])
			else:
				_log(Locale.t("command.usage", {"command": "/ban <%s>" % Locale.t("command.name")}))
		"join", "guild":
			# Round 1168: retail's guild invitation (UIIT_STT_CHAT_COMMAND_
			# GUILD_INVITE1 / 2, c:0x7af4cf), to a player in sight.
			var who := " ".join(args).strip_edges()
			if who == "":
				_log(Locale.t("command.usage", {"command": "/join <%s> (%s)" % [Locale.t("command.name"), Locale.t("command.join")]}))
			else:
				_call("guild_ask", [who])
		"friend", "invite":
			# Round 834: retail's own chat commands (UIIT_STT_CHAT_COMMAND_
			# FRIEND_INVITE1 / 2, c:0x7af513): ask the named player to be
			# friends (0x7302).
			var who := " ".join(args).strip_edges()
			if who == "":
				_log(Locale.t("command.usage", {"command": "/friend <%s> (%s)" % [Locale.t("command.name"), Locale.t("command.friend")]}))
			else:
				_call("friend_ask", [who])
		_:
			if NAMED.has(cmd):
				var who := " ".join(args).strip_edges()
				if who == "":
					_log(Locale.t("command.usage", {"command": "/%s <%s> (%s)" % [cmd, Locale.t("command.name"), Locale.t(NAMED_USAGE[NAMED[cmd]])]}))
				else:
					_call("player_command", [NAMED[cmd], who])
			elif PLAIN.has(cmd):
				_call("player_command", [PLAIN[cmd], ""])
			elif GM_COMMANDS.has(cmd):
				_call("forward_gm", [body])
			else:
				_log(Locale.t("command.unknown", {"command": cmd, "help": help_line()}))
	return true

## The one-line help. The client commands always; the GM line only for a GM.
func help_line() -> String:
	var base := Locale.t("command.list", {"list": "/help /where /log /copy /fps /entities /wire on|off /cam free|orbit /errors /unstuck /groundprobe /layer <path> /w <name> <msg> /grantname <name> /uiscale <%> /names <auto|n> /duel <name> /friend <name> /join <name> /party <name> /kick <name> /leave /trade <name> /stall /r -- pets: /attack /follow /charm /board /dismount /unsummon /offensive /defensive"})
	if is_gm:
		return base + "\n" + gm_help_line()
	return base

## The GM one-liner, shown to a GM in chat on enter-world and in the tooltip.
func gm_help_line() -> String:
	return Locale.t("command.gm_list", {"list": "/tp /give /item /avatar /level /spawn /spawnunique /heal /gold /silk /durability /sp /kill /damage /goto /berserk /notice /invsize /speed /hurt /afflict /hour /ban /block /unblock /blockinfo /chatban /tradeban /jobexp /jobweek /guildlevel -- type /help"})

func _whisper(args: PackedStringArray) -> void:
	if args.size() < 2:
		_log(Locale.t("command.usage", {"command": "/w <%s> <%s>" % [Locale.t("command.name"), Locale.t("command.message")]}))
		return
	var name := String(args[0])
	var message := " ".join(args.slice(1))
	_call("whisper", [name, message])

func _log(text: String) -> void:
	if text == "":
		return
	# A multi-line help string prints as separate system lines.
	for l in text.split("\n"):
		if _host.has("log"):
			(_host["log"] as Callable).call(String(l))

## Calls a host callable if present, returning its result or `default`.
## /uiscale's argument as a listed percentage, or 0 when it is not a number:
## above 5 it is a percentage ("150", "150%"), else a factor ("1.5"); either
## way snapped to the list (UiScaleChoices.snap: below 100 % is 100 %).
static func uiscale_percent(args: Array) -> int:
	if args.size() != 1:
		return 0
	var a := String(args[0]).strip_edges().trim_suffix("%")
	if not a.is_valid_float():
		return 0
	var v := a.to_float()
	if v <= 0.0:
		return 0
	return UiScaleChoices.snap(v / 100.0 if v > 5.0 else v)

func _call(name: String, args: Array = [], default: Variant = null) -> Variant:
	if not _host.has(name):
		return default
	return (_host[name] as Callable).callv(args)
