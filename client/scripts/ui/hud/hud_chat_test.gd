extends SceneTree

## The chat window against what round 634 read out of CIFChatViewer
## (docs/protocol/chat.md): the five tabs and their lamps, what each tab
## files, the per-type colours and captions, the channel marks the input line
## reads, the wrap indent, the scroll bar, the sender's echo and refusals, and
## the notice banner's life.
##
## Everything is reached by path and call(), so against a client without the
## round-634 chat this reports FAIL lines instead of failing to compile (the
## negative, run against dev b9bbf07). The layout is a synthetic fixture with
## the authored names and rects; no archive is read.

const CHAT_PATH := "res://scripts/ui/hud/hud_chat.gd"
const NOTICE_PATH := "res://scripts/ui/hud/hud_notice.gd"
const PANELS_PATH := "res://scripts/ui/hud/hud_panels.gd"

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _control(control_name: String, type: String, id: int, rect: String) -> String:
	return "\t%s:%s\n\t{\n\t\tDDJ=STRING,\"\"\n\t\tFontIndex=INTEGER,\"0\"\n\t\tID=INTEGER,\"%d\"\n\t\tRect=RECT,\"%s\"\n\t\tText=STRING,\"\"\n\t}\n" % [control_name, type, id, rect]

## ifchatviewer.txt's controls this test reads, at their authored rects.
func _chat_layout() -> String:
	var body := ""
	body += _control("GDR_CHAT_VSCROLL", "CIFVerticalScroll", 24, "0,36,16,308")
	body += _control("GDR_STATIC_APPRENTICE", "CIFStatic", 31, "254,6,4,8")
	body += _control("GDR_STATIC_ALLYLAMP", "CIFStatic", 23, "203,6,4,8")
	body += _control("GDR_STATIC_GUILDLAMP", "CIFStatic", 22, "152,6,4,8")
	body += _control("GDR_STATIC_PARTYLAMP", "CIFStatic", 21, "101,6,4,8")
	body += _control("GDR_STATIC_ALLLAMP", "CIFStatic", 20, "50,6,4,8")
	for pair in [["GDR_LIST_APPRENTICE", 30], ["GDR_LIST_CHATALLIACNE", 19], ["GDR_LIST_CHATGUILD", 18],
			["GDR_LIST_CHATPARTY", 17], ["GDR_LIST_CHATTING", 16]]:
		body += _control(pair[0], "CIFTextBox", pair[1], "27,28,365,343")
	body += _control("GDR_BUTTON_WHISPERLIST", "CIFButton", 14, "15,0,16,20")
	body += _control("GDR_BUTTON_CHATTABHIDE", "CIFButton", 12, "30,0,16,20")
	body += _control("GDR_WHISPERLIST", "CIFWhisperList", 51, "16,-152,141,153")
	body += _control("GDR_CHAT_INPUTBOX", "CIFEInputChatBox", 11, "38,378,360,20")
	body += _control("GDR_BTN_CHAT_SIZE", "CIFButton", 15, "0,378,16,20")
	body += _control("GDR_CHAT_STA_PENALTY", "CIFStatic", 52, "404,380,160,20")
	body += _control("GDR_CHAT_MODE_VIEW_WND", "CIFChatModeViewer", 42, "0,0,136,20")
	body += _control("GDR_CHAT_MODE_BTN", "CIFButton", 41, "18,378,20,20")
	body += _control("GDR_CHAT_BG_DOWN", "CIFStatic", 7, "18,373,381,4")
	var picker := _control("GDR_LIST_CHAT_MODE", "CIFTextBox", 20, "0,6,136,20") + _control("GDR_CHAT_MODE_BG_MID", "CIFStatic", 12, "0,0,136,20")
	return "Interface Text\n\nSection = Create,\"0,0,0,0\",\"0\"\n{\n" + body + "}\nSection = CreateChatMode,\"0,0,0,0\",\"0\"\n{\n" + picker + "}\n"

func _builder() -> UiBuilder:
	var builder := UiBuilder.new(null, null)
	var cache: Dictionary = builder.get("_layout_cache")
	var key := "%s%s%s" % ["resinfo\\ifchatviewer.txt", char(1), char(2).join(PackedStringArray(["UI_UPDATE_2009_FIRST"]))]
	cache[key] = UiLayoutParser.parse(_chat_layout(), true, PackedStringArray(["UI_UPDATE_2009_FIRST"]))
	cache["resinfo\\ifchatviewer.txt"] = UiLayoutParser.parse(_chat_layout())
	cache["resinfo\\ifwhisperlist.txt"] = UiLayoutParser.parse("Interface Text\n\nSection = Create,\"0,0,0,0\",\"0\"\n{\n"
		+ _control("GDR_CHAT_VSCROLL", "CIFVerticalScroll", 12, "121,38,16,79") + _control("GDR_LIST_WHISPERLIST", "CIFTextBox", 11, "5,23,112,126") + "}\n")
	return builder

func _has(script: Script, method: String) -> bool:
	if script == null:
		return false
	for d in script.get_script_method_list():
		if d["name"] == method:
			return true
	return false

func _initialize() -> void:
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the checks never reported (a script error stopped them)")
		quit(1))
	await process_frame
	var chat_script := load(CHAT_PATH) as Script
	_static_checks(chat_script)
	await _window_checks(chat_script)
	_notice_checks()
	_panels_checks()
	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)

func _static_checks(chat_script: Script) -> void:
	# The channel marks (0x7ad400).
	if not _has(chat_script, "parse_line"):
		_check(false, "HudChat.parse_line reads the channel from the line's first character")
	else:
		var p := func(t: String, gm := false) -> Dictionary: return chat_script.call("parse_line", t, gm)
		_check(p.call("#hi")["type"] == 4 and p.call("#hi")["message"] == "hi", "'#' is party (4), the mark not sent")
		_check(p.call("@hi")["type"] == 5, "'@' is guild (5)")
		_check(p.call("%hi")["type"] == 0x0b, "'%' is union (0x0b)")
		_check(p.call("&hi")["type"] == 0x10, "'&' is academy (0x10)")
		var w: Dictionary = p.call("$Bram hey there")
		_check(w["type"] == 2 and w["target"] == "Bram" and w["message"] == "hey there",
			"'$Bram hey there' whispers Bram 'hey there' (0x7ab230 splits at the first space; got %s)" % [w])
		_check(p.call("$Bram")["type"] == -1 and p.call("$Bram ")["type"] == -1 and p.call("#")["type"] == -1,
			"a lone mark or a whisper with no text is not sent")
		_check(p.call("/w a b")["type"] == -2, "'/' is a command")
		_check(p.call("hello")["type"] == 1 and p.call("hello", true)["type"] == 3,
			"an unmarked line is type 1, type 3 from a GM")
	var consts: Dictionary = chat_script.get_script_constant_map() if chat_script != null else {}
	_check(String(consts.get("LONE_MARKS", "")) == "#$%&/@^~", "the tab switch's lone marks are 0x7aa9dc's # $ %% & / @ ^ ~ (got '%s')" % consts.get("LONE_MARKS", ""))
	_check(consts.get("LINE_PITCH") == 14 and consts.get("MODE_DEFAULT") == 2, "pitch 14 (+0x39c) and mode 2 at start (+0x428)")
	if _has(chat_script, "mode_geometry"):
		var g2: Dictionary = chat_script.call("mode_geometry", 2)
		var g6: Dictionary = chat_script.call("mode_geometry", 6)
		_check(g2 == {"height": 175, "list_h": 119, "rows": 8, "scroll_len": 84, "mid_h": 124, "down_y": 149, "row_y": 154},
			"mode 2: window 175, lists 119 showing 8 rows, scroll 84 (got %s)" % [g2])
		_check(g6["list_h"] == 343 and g6["scroll_len"] == 308 and g6["row_y"] == 378 and g6["down_y"] == 373 and g6["mid_h"] == 348,
			"mode 6 is the layout's own geometry (got %s)" % [g6])
		_check(chat_script.call("mode_geometry", 0)["height"] == 21, "mode 0 is the 0x15-tall input row")
	else:
		_check(false, "HudChat.mode_geometry lays out the size modes (0x7aac20)")
	if _has(chat_script, "caption_for"):
		_check(chat_script.call("caption_for", "UIIT_CTL_CHATMENU_TRAININGCAMP", "&Team", "&Academy") == "&Academy",
			"the private archive's '&Team' gives way to the vanilla '&Academy'")
		_check(chat_script.call("caption_for", "UIIT_CTL_CHAT_ALL", "All", "All") == "All", "other captions are the table's")
	else:
		_check(false, "HudChat.caption_for keeps a private-server row off the Academy tab")
	# What each tab files (0x7aca30).
	if not _has(chat_script, "lists_for"):
		_check(false, "HudChat.lists_for routes a line to its tabs")
	else:
		var l := func(t: int) -> Array: return Array(chat_script.call("lists_for", t))
		_check(l.call(1) == [0] and l.call(6) == [0], "ordinary chat and a global go to All only")
		_check(l.call(4) == [0, 1] and l.call(5) == [0, 2] and l.call(0x0b) == [0, 3] and l.call(0x10) == [0, 4],
			"party, guild, union and academy go to All and their own tab")
		_check(l.call(2) == [0, 1, 2, 3, 4] and l.call(3) == [0, 1, 2, 3, 4],
			"a whisper and a GM line go to every tab")
		_check(l.call(7) == [] and l.call(9) == [], "0x7aca30 files no type 7 or 9 line itself")
	# The colours (0x876810).
	if not _has(chat_script, "color_for"):
		_check(false, "HudChat.color_for colours a line by type")
	else:
		var c := func(t: int) -> Color: return chat_script.call("color_for", t)
		_check(c.call(1) == Color8(255, 255, 255), "all: white")
		_check(c.call(6) == Color8(255, 255, 0), "global: 0xffffff00")
		_check(c.call(7) == Color8(255, 0xae, 0xc3) and c.call(3) == Color8(255, 0xae, 0xc3), "notice and GM: 0xffffaec3")
		_check(c.call(2) == Color8(0x9f, 0xff, 0xfe), "whisper: 0xff9ffffe")
		_check(c.call(4) == Color8(0x9a, 0xff, 0xd0), "party: 0xff9affd0")
		_check(c.call(5) == Color8(0xff, 0xb5, 0x41), "guild: 0xffffb541")
		_check(c.call(0x0b) == Color8(0xc2, 0xf5, 0x73), "union: 0xffc2f573")
		_check(c.call(0x10) == Color8(0x64, 0xc7, 0xff), "academy: 0xff64c7ff")
	# The line after a send (0x7add04..0x7ade70).
	if not _has(chat_script, "line_after_send"):
		_check(false, "HudChat.line_after_send resets the input line")
	else:
		var a := func(d: Dictionary, tab: int) -> String: return chat_script.call("line_after_send", d, tab)
		_check(a.call({"type": 1, "message": "x"}, 0) == "", "after ordinary chat on All: empty")
		_check(a.call({"type": 2, "target": "Bram", "message": "x"}, 0) == "$Bram ", "after a whisper: '$Bram '")
		_check(a.call({"type": 4, "message": "x"}, 0) == "#", "after a party line: '#'")
		_check(a.call({"type": 1, "message": "x"}, 2) == "@", "on the @Guild tab, always '@'")

func _window_checks(chat_script: Script) -> void:
	if chat_script == null or not chat_script.can_instantiate():
		_check(false, "HudChat compiles")
		return
	var ui := Control.new()
	ui.size = Vector2(1024, 768)
	root.add_child(ui)
	var chat: Control = chat_script.new(_builder())
	ui.add_child(chat)
	chat.call("setup")
	for i in 4:
		await process_frame

	# The tabs (0x7ab920).
	var tabs := []
	var built := 0
	for i in 5:
		var t := chat.find_child("ChatTab%d" % i, true, false)
		tabs.append(t)
		if t != null:
			built += 1
	_check(built == 5, "five tabs are built (%d)" % built)
	if built == 5:
		var at := []
		for t in tabs:
			at.append(Rect2((t as Control).position, (t as Control).size))
		_check(at == [Rect2(45, 0, 71, 20), Rect2(115, 0, 71, 20), Rect2(185, 0, 71, 20), Rect2(255, 0, 71, 20), Rect2(325, 0, 71, 20)],
			"the tabs are 71x20 at x = 45 + 70 i (got %s)" % [at])
		_check([tabs[0].caption, tabs[1].caption, tabs[2].caption, tabs[3].caption, tabs[4].caption]
			== ["All", "#Party", "@Guild", "%Union", "&Academy"],
			"the captions are All, #Party, @Guild, %Union, &Academy (no text table here: the fallbacks)")
	# The lamps and the lists.
	var lamps := ["GDR_STATIC_ALLLAMP", "GDR_STATIC_PARTYLAMP", "GDR_STATIC_GUILDLAMP", "GDR_STATIC_ALLYLAMP", "GDR_STATIC_APPRENTICE"]
	var lists := ["GDR_LIST_CHATTING", "GDR_LIST_CHATPARTY", "GDR_LIST_CHATGUILD", "GDR_LIST_CHATALLIACNE", "GDR_LIST_APPRENTICE"]
	var shown := func(names: Array) -> Array:
		var out := []
		for n in names:
			var c := chat.find_child(n, true, false) as Control
			if c != null and c.visible:
				out.append(n)
		return out
	var lamp_x := []
	for n in lamps:
		var c := chat.find_child(n, true, false) as Control
		lamp_x.append(c.position.x if c != null else -1.0)
	_check(lamp_x == [48.0, 118.0, 188.0, 258.0, 328.0], "the lamps sit at x = 48 + 70 i (got %s)" % [lamp_x])
	_check(shown.call(lamps) == ["GDR_STATIC_ALLLAMP"] and shown.call(lists) == ["GDR_LIST_CHATTING"],
		"All starts selected: its lamp and list only (lamps %s, lists %s)" % [shown.call(lamps), shown.call(lists)])
	# Mode 2 at start (+0x428 = 2).
	var box := chat.find_child("GDR_LIST_CHATTING", true, false) as Control
	var inbox := chat.find_child("GDR_CHAT_INPUTBOX", true, false) as Control
	_check(chat.size.y == 175.0 and box != null and box.size.y == 119.0 and inbox != null and inbox.position.y == 154.0,
		"the window opens in mode 2: 175 tall, lists 119, the input row at 154 (got %s, %s, %s)" % [chat.size.y,
		box.size.y if box != null else -1.0, inbox.position.y if inbox != null else -1.0])
	# The penalty line at the size button's y + 3 (0x7ab1cb `add ecx,0x3`),
	# its own x kept: 157 in mode 2, not the authored 2 below the row.
	var penalty := chat.find_child("GDR_CHAT_STA_PENALTY", true, false) as Control
	_check(penalty != null and penalty.position == Vector2(404, 157),
		"the penalty line sits at (404, row + 3 = 157) (got %s)" % [penalty.position if penalty != null else null])
	if not tabs.has(null) and not tabs[0].has_method("text_color"):
		_check(false, "the selected caption is white, the others grey 0xffb4b4b4 (ChatTab.text_color)")
	elif not tabs.has(null):
		_check(tabs[0].call("text_color") == Color8(255, 255, 255) and tabs[1].call("text_color") == Color8(0xb4, 0xb4, 0xb4),
			"the selected caption is white, the others grey 0xffb4b4b4")
	if not _has(chat_script, "select_tab"):
		_check(false, "HudChat.select_tab switches tabs")
		chat.free()
		ui.free()
		return
	var line := chat.find_child("Input", true, false) as LineEdit
	chat.call("select_tab", 1)
	_check(shown.call(lamps) == ["GDR_STATIC_PARTYLAMP"] and shown.call(lists) == ["GDR_LIST_CHATPARTY"],
		"#Party selected: its lamp and list only")
	_check(line != null and line.text == "#", "an empty input line takes the tab's mark '#' (got '%s')" % (line.text if line != null else ""))
	chat.call("select_tab", 0)
	_check(line != null and line.text == "", "back on All the lone mark goes")

	# Filing.
	chat.set("own_name", "Aria")
	chat.call("add_chat", 1, "Bram", "hello")
	chat.call("add_chat", 4, "Bram", "pull")
	chat.call("add_chat", 2, "Cato", "psst")
	chat.call("add_chat", 7, "", "Maintenance soon")
	chat.call("add_chat", 6, "Dax", "WTS blade")
	var texts := func(i: int) -> Array:
		var out := []
		for m in chat.call("list_messages", i):
			out.append(m["text"])
		return out
	_check(texts.call(0) == ["Bram:hello", "Bram(Party):pull", "Cato(FROM):psst", "(Notice):Maintenance soon", "Dax:WTS blade"],
		"All holds every line in 0x876810's format (got %s)" % [texts.call(0)])
	_check(texts.call(1) == ["Bram(Party):pull", "Cato(FROM):psst", "(Notice):Maintenance soon"],
		"#Party holds the party line, the whisper and the notice (got %s)" % [texts.call(1)])
	_check(texts.call(2) == ["Cato(FROM):psst", "(Notice):Maintenance soon"], "@Guild: the whisper and the notice only (got %s)" % [texts.call(2)])
	var global_color: Color = (chat.call("list_messages", 0) as Array)[4]["color"]
	_check(global_color == Color8(255, 255, 0), "the global line is yellow")

	# Bottom stacking and the hover bar (0x639ab0, 0x63ad10), on a fresh list.
	var list = chat.find_child("Messages", true, false)
	if list != null and not list.has_method("top_offset"):
		_check(false, "lines stack from the bottom and the hovered row is barred (ChatList.top_offset / line_at)")
	elif list != null:
		var n: int = (list.lines as Array).size()
		_check(list.line_height() == 14.0 and list.rows == 8, "the list draws 8 rows 14 apart in mode 2")
		_check(list.top_offset() == 14.0 * maxf(0, 8 - n), "%d lines stack from the bottom: the first is %s down" % [n, list.top_offset()])
		var ev := InputEventMouseMotion.new()
		ev.position = Vector2(20, list.top_offset() + 14.0 * 1 + 3)
		list._gui_input(ev)
		_check(list.hover == list.first + 1, "a mouse over the second drawn row hovers it (hover %d)" % list.hover)
		ev.position = Vector2(20, 1)
		list._gui_input(ev)
		_check(list.hover == -1 or n >= 8, "above the stacked lines nothing is hovered")
		_clipboard_checks(chat, line, list)

	# 0x7ad400's own refusal of a group line with no group.
	chat.set("group_check", func(_t: int) -> bool: return false)
	var sent_lines: Array = []
	chat.message_submitted.connect(func(t: String) -> void: sent_lines.append(t))
	if line != null:
		line.text = "#anyone"
		line.text_submitted.emit(line.text)
		_check(sent_lines.is_empty() and line.text == "", "a party line with no party is not sent and the box empties")
		_check(texts.call(0).back() == "Cannot find the corresponding party.", "and the refusal is shown (got %s)" % texts.call(0).back())
		line.text = "@anyone"
		line.text_submitted.emit(line.text)
		_check(texts.call(0).back() == "Cannot carry this function out because you do not belong to the guild.", "the guild's own refusal")
		line.text = "&anyone"
		line.text_submitted.emit(line.text)
		_check(texts.call(0).back() == "You do not belong to an Academy.", "the academy's own refusal")
	chat.set("group_check", func(_t: int) -> bool: return true)
	if line != null:
		# Round 1180: a blocked word (0x7ad92e).
		sent_lines.clear()
		chat.set("word_check", func(t: String) -> bool: return not t.contains("badword"))
		line.text = "#a badword"
		line.text_submitted.emit(line.text)
		_check(sent_lines.is_empty() and line.text == "", "a line with a blocked word is not sent and the box empties")
		line.text = "/help badword"
		line.text_submitted.emit(line.text)
		_check(sent_lines.size() == 1, "a command is not tested")
		chat.set("word_check", Callable())
		sent_lines.clear()
		_flood_checks(chat, line, sent_lines, texts)
		_whisper_checks(chat, line)
		_command_checks(chat, line)

	# The sender's echo and a refusal (0xB025).
	var req: Dictionary = chat.call("request_for", "#on my way")
	_check(req.get("type") == 4 and req.get("message") == "on my way", "request_for gives the party request")
	var aloud := []
	chat.connect("own_line", func(type: int, message: String) -> void: aloud.append([type, message]))
	chat.call("on_result", true, 4, int(req.get("index", 0)), 0, "")
	chat.set("spoken_name", func() -> String: return "*Nightcap")
	req = chat.call("request_for", "#in a suit")
	chat.call("on_result", true, 4, int(req.get("index", 0)), 0, "")
	_check(texts.call(1).back() == "*Nightcap(Party):in a suit", "in a job suit the own line shows the alias (round 1169)")
	chat.set("spoken_name", Callable())
	aloud.pop_back()
	req = chat.call("request_for", "#on my way")
	chat.call("on_result", true, 4, int(req.get("index", 0)), 0, "")
	aloud.pop_back()
	_check(aloud.size() == 1 and int(aloud[0][0]) == 4 and String(aloud[0][1]) != "", "an accepted line of one's own is told on (round 1169)")
	_check(texts.call(1).back() == "Aria(Party):on my way", "an OK answer shows the player's own party line (got %s)" % [texts.call(1).back()])
	# Round 865 stage 3: the server's copy of the sender's own party or
	# academy line is dropped (c:0x877810 cases 4 and 0x10); others are not.
	var drops: Callable = func(t: int, s: String) -> bool: return HudChat.drops_own_copy(t, s, "Aria")
	_check(drops.call(0x10, "Aria") and drops.call(4, "Aria"), "the own academy and party copies are dropped")
	_check(not drops.call(0x10, "Bram") and not drops.call(5, "Aria") and not drops.call(0x10, ""),
		"another member's academy line, an own guild line and a nameless line are kept")
	var wreq: Dictionary = chat.call("request_for", "$Ghost hello")
	chat.call("on_result", false, 2, int(wreq.get("index", 0)), 3, "Ghost")
	_check(texts.call(0).back() == "Cannot find [Ghost].", "code 3 shows 'Cannot find [Ghost].' (got %s)" % [texts.call(0).back()])
	var sreq: Dictionary = chat.call("request_for", "$Bram hi")
	chat.call("on_result", true, 2, int(sreq.get("index", 0)), 0, "Bram")
	_check(texts.call(0).back() == "Bram(TO):hi", "a sent whisper echoes as 'Bram(TO):hi'")

	# The input line.
	if line != null:
		line.text = "#hello"
		line.text_submitted.emit(line.text)
		_check(line.text == "#", "after a party line the input keeps '#' (got '%s')" % line.text)
		line.text = "$Bram hi"
		line.text_submitted.emit(line.text)
		_check(line.text == "$Bram ", "after a whisper it holds '$Bram ' (got '%s')" % line.text)

	# The wrap and its indent (0x64e930).
	var font: Font = ThemeDB.fallback_font
	var wrapped: PackedStringArray = chat_script.call("wrap", "word ".repeat(40).strip_edges(), font, 12, 200.0)
	var space_w := font.get_string_size(" ", HORIZONTAL_ALIGNMENT_LEFT, -1, 12).x
	var indent := " ".repeat(maxi(1, int(20.0 / space_w)))
	_check(wrapped.size() > 1, "a long line wraps (%d lines)" % wrapped.size())
	var ok_indent := wrapped.size() > 1
	for i in range(1, wrapped.size()):
		ok_indent = ok_indent and wrapped[i].begins_with(indent) and not wrapped[i].substr(indent.length()).begins_with(" ")
	_check(ok_indent, "every continuation line starts with floor(20 / space width) = %d spaces" % indent.length())
	_check(not wrapped[0].begins_with(" "), "the first line is not indented")

	# The scroll bar (0x65a390 / 0x659150), in mode 6, the layout's length.
	if chat.has_method("set_mode"):
		chat.call("set_mode", 6)
	for i in 120:
		chat.call("add_chat", 1, "Bram", "line %d" % i)
	await process_frame
	var mx: int = chat.call("scroll_max")
	_check(mx > 0 and chat.call("scroll_position") == mx, "a full list sits at the bottom (%d of %d)" % [chat.call("scroll_position"), mx])
	var kept: Array = chat.call("list_messages", 0)
	_check(kept.size() == 100 and kept[0]["text"] == "Bram:line 20", "a list keeps its last 100 lines (%d, first '%s')" % [kept.size(), kept[0]["text"] if not kept.is_empty() else ""])
	chat.call("scroll_by", -5)
	var bar = chat.call("scroll_bar")
	_check(chat.call("scroll_position") == mx - 5 and bar != null and bar.pos == mx - 5, "scrolling up five lines moves the list and the bar")
	if bar != null:
		_check(bar.position == Vector2(0, 20) and bar.size == Vector2(16, 356), "the bar spans the up arrow at y 20 to the down arrow's bottom at 376 (got %s %s)" % [bar.position, bar.size])
		_check(bar.thumb_y() == 16.0 + floor(float(mx - 5) * 308.0 / float(mx)), "the thumb is (pos * 308 / max) below the bar's top")
		_check(bar.down_y() == 16.0 + 308.0 + 16.0, "the down arrow is 308 + 16 below the bar's top")
	# The size button (0x7ac2a0): 6 wraps to 0, the input row alone.
	var size_btn := chat.find_child("GDR_BTN_CHAT_SIZE", true, false) as BaseButton
	var bottom: float = chat.position.y + chat.size.y
	if not chat.has_method("cycle_mode"):
		_check(false, "the size button steps the mode (0x7ac2a0)")
		chat.free()
		ui.free()
		return
	chat.call("cycle_mode")
	_check(chat.get("mode") == 0 and chat.size.y == 21.0 and not (tabs[0] as Control).visible,
		"mode 6 steps to 0: 21 tall, tabs hidden")
	_check(chat.position.y + chat.size.y == bottom, "the bottom edge stays put")
	chat.call("cycle_mode")
	_check(chat.get("mode") == 1 and chat.size.y == 399.0 - 5 * 56 and (tabs[0] as Control).visible, "and 0 to 1")
	_check(size_btn == null or size_btn.pressed.get_connections().size() > 0, "GDR_BTN_CHAT_SIZE runs the step")
	chat.free()
	ui.free()

## Round 1167: too many plain lines at once shut the box (0x7ad400, 0x7a9f70).
## Round 1168: the command list, a click on a line, the client's own words.
func _command_checks(chat: Control, line: LineEdit) -> void:
	var list: RefCounted = chat.get("command_list")
	var button := chat.find_child("GDR_CHAT_MODE_BTN", true, false) as BaseButton
	_check(not list.shown(), "the command list starts hidden")
	button.pressed.emit()
	var box := chat.find_child("GDR_CHAT_MODE_VIEW_WND", true, false) as Control
	var edge := chat.find_child("GDR_CHAT_BG_DOWN", true, false) as Control
	_check(list.shown() and box.size.y == 120.0 and box.position == edge.position + Vector2(4, -124), "its button opens it over the chat's lower edge")
	var rows := box.find_child("Commands", true, false) as Control
	_check(rows.entries.size() == 7, "seven commands")
	chat.set("selected_name", func() -> String: return "Cato")
	rows.row_pressed.emit(1)
	_check(line.text == "/join Cato" and not list.shown(), "a row writes its command and the selected player's name (got %s)" % [line.text])
	chat.set("selected_name", func() -> String: return "")
	rows.row_pressed.emit(6)
	_check(line.text == "$", "the last one a whisper's mark")
	var en := func(_key: String, fallback: String) -> String: return fallback
	var who := func(l: String) -> String: return HudChat.speaker_of(l, en)
	_check(who.call("Bram:hi") == "Bram" and who.call("Bram(Party):a: b") == "Bram" and who.call("Bram(TO):hi") == "Bram"
		and who.call("Bram(Union-Lions): hi") == "Bram", "a line's speaker")
	_check(who.call("(Notice):hi") == "" and who.call("Bram(Boss):hi") == "" and who.call("no speaker") == "" and who.call("A:hi") == ""
		and who.call("ALongNameOf13:hi") == "", "no speaker for a notice, an unknown bracket, no colon or a name no one can have")
	line.text = ""
	chat.call("_on_line_pressed", "Bram(Guild):hi")
	_check(line.text == "$Bram ", "a click on a line starts a whisper to its speaker")
	line.text = "kept"
	chat.call("_on_line_pressed", "%s:hi" % chat.get("own_name"))
	_check(line.text == "kept", "but not to oneself")
	line.text = ""
	var german := func(key: String, fallback: String) -> String: return "/Einladen" if key.ends_with("FRIEND_INVITE1") else fallback
	var commands: Script = load("res://scripts/ui/hud/chat_command_list.gd")
	_check(commands.canonical("/Einladen Bram", german) == "/invite Bram" and commands.canonical("/where", german) == "/where", "the client's own words work")

## Round 1168: the whisper list.
func _whisper_checks(chat: Control, line: LineEdit) -> void:
	var list: RefCounted = chat.get("whisper_list")
	var button := chat.find_child("GDR_BUTTON_WHISPERLIST", true, false) as BaseButton
	list.names.clear()
	_check(not list.shown(), "the whisper list starts hidden")
	button.pressed.emit()
	_check(list.shown(), "its button shows it")
	chat.call("add_chat", 2, "Cato", "hello")
	chat.call("add_chat", 2, "Cato", "again")
	chat.call("add_chat", 2, String(chat.get("own_name")), "me")
	chat.call("add_chat", 4, "Dora", "party")
	_check(list.names == PackedStringArray(["Cato"]), "a whisperer is listed once, the player and others not (got %s)" % [list.names])
	line.text = "$Bram hi"
	line.text_submitted.emit("$Bram hi")
	_check(list.names == PackedStringArray(["Cato", "Bram"]), "and whoever the player whispers to")
	var view := chat.find_child("Names", true, false) as Control
	var press := InputEventMouseButton.new()
	press.button_index = MOUSE_BUTTON_LEFT
	press.pressed = true
	press.position = Vector2(20, 5)
	view.call("_gui_input", press)
	_check(line.text == "$Cato " and list.shown(), "a click on a name starts a whisper (got %s)" % [line.text])
	press.position = Vector2(20, 60)
	line.text = ""
	view.call("_gui_input", press)
	_check(line.text == "", "a click under the names does nothing")
	for i in 40:
		list.add("N%d" % i, "")
	_check(list.names.size() == 30 and list.names[0] == "N10" and view.get("first") == 23, "30 are kept, the last seven in view")
	button.pressed.emit()
	_check(not list.shown(), "the button hides it")

func _flood_checks(chat: Control, line: LineEdit, sent: Array, texts: Callable) -> void:
	var f: Callable = func(times: Array) -> Array:
		(chat.get("_line_times") as Array).clear()
		return times.map(func(t: int) -> bool: return chat.call("flood", t))
	_check(f.call([0, 1000, 2000, 3999]) == [false, false, false, true], "the fourth line within 4 s is one too many")
	_check(f.call([0, 1000, 2000, 4000]) == [false, false, false, false], "but not at 4 s")
	_check(f.call([0, 1500, 4000, 5500, 8000, 9999]) == [false, false, false, false, false, true], "nor the sixth within 10 s")
	_check(f.call([0, 1500, 4000, 5500, 8000, 10000]) == [false, false, false, false, false, false], "but at 10 s")
	(chat.get("_line_times") as Array).clear()
	sent.clear()
	for t in ["one", "two", "#p", "$Bram hi", "#q", "three", "four"]:
		line.text = t
		line.text_submitted.emit(t)
	_check(sent == ["one", "two", "#p", "$Bram hi", "#q", "three"] and line.text == "four",
		"party lines and whispers do not count, and the fourth plain line stays in the box (got %s, '%s')" % [sent, line.text])
	_check(bool(chat.get("blocked")), "the box is shut")
	var note := chat.find_child("GDR_CHAT_STA_PENALTY", true, false) as Control
	var note_text: Callable = func() -> String:
		return (note as Label).text if note is Label else (note.get_node("Text") as Label).text
	chat.call("block_tick")
	_check(note_text.call() == "Chat Restricted: 10 seconds", "the seconds stand beside it (got '%s')" % note_text.call())
	line.text = "#more"
	line.text_submitted.emit(line.text)
	_check(line.text == "" and sent.size() == 6 and texts.call(0).back() == "Chat is Restricted.", "a line meanwhile is dropped with a notice (got %s)" % texts.call(0).back())
	for i in 10:
		chat.call("block_tick")
	_check(note_text.call() == "Chat Restricted: 0 seconds" and bool(chat.get("blocked")), "down to 0 (got '%s')" % note_text.call())
	line.text = "typed"
	chat.call("block_tick")
	_check(not bool(chat.get("blocked")) and note_text.call() == "" and line.text == "" and not line.has_focus(), "then the box opens, empty")
	line.text = "#again"
	line.text_submitted.emit(line.text)
	_check(sent.back() == "#again", "and lines go out again")
	(chat.get("_line_times") as Array).clear()
	line.text = ""

## Copy and paste (OURS): the chat line's keys and a right press on a message.
func _clipboard_checks(chat: Control, line: LineEdit, list: Control) -> void:
	var edit := line as CifEdit
	_check(CifEdit.one_line("a\r\nb\n\nc\td\n") == "a b c d", "a pasted text is one line (got '%s')" % CifEdit.one_line("a\r\nb\n\nc\td\n"))
	_check(CifEdit.one_line("a" + char(7) + char(0x202e) + "b" + char(0x7f)) == "ab", "without control and turning marks")
	var world := "h\u00e9 \ud55c\uae00 \u4f60\u597d \u041f\u0440 \u0645"
	_check(CifEdit.one_line(world) == world, "letters of any language stay (got '%s')" % CifEdit.one_line(world))
	_check(CifEdit.fitting("ab\ud55c\uae00", 5, true) == "ab\ud55c" and CifEdit.fitting("ab\ud55c\uae00", 4, false) == "ab\ud55c\uae00",
		"cut before the letter that is over the limit, two bytes a letter in a double-byte code page")
	_check(edit != null and edit.clipboard, "the chat line has the clipboard, as every edit")
	if edit == null:
		return
	edit.text = "say friend"
	edit.caret_column = 4
	edit.paste_text("hello ")
	_check(edit.text == "say hello friend" and edit.caret_column == 10, "pasted at the caret (got '%s', %d)" % [edit.text, edit.caret_column])
	edit.caret_column = 0
	edit.paste_text("x".repeat(200))
	_check(edit.text.length() == 100 and edit.text.ends_with("say hello friend"), "a long one is cut, not what was typed (%d long)" % edit.text.length())
	edit.select_all()
	edit.paste_text("new")
	_check(edit.text == "new" and not edit.has_selection(), "a paste replaces the marked text (got '%s')" % edit.text)
	# A right press copies the whole message, on whichever of its rows.
	var taken: Array = []
	var take := func(t: String) -> void: taken.append(t)
	list.connect("message_copied", take)
	var long := "one two three ".repeat(12).strip_edges()
	chat.call("add_chat", 4, "Bram", long)
	var rows: Array = list.get("lines")
	var press := InputEventMouseButton.new()
	press.button_index = MOUSE_BUTTON_RIGHT
	press.pressed = true
	press.position = Vector2(30, 14.0 * (int(list.get("rows")) - 1) + 3)
	edit.text = ""
	list.call("_gui_input", press)
	_check(taken == ["Bram(Party):" + long] and edit.text == "", "a right press on a wrapped row takes the whole message and whispers to nobody (got %s)" % [taken])
	_check(list.call("is_copied", rows.back()) and not list.call("is_copied", rows.front()), "its rows are barred")
	list.call("_process", 1.0)
	_check(not list.call("is_copied", rows.back()), "for a moment only")
	list.disconnect("message_copied", take)
	_mark_checks(chat, edit, list, long)
	# The keys, where there is a clipboard (none under the headless display).
	DisplayServer.clipboard_set("PASTED\n")
	if DisplayServer.clipboard_get() != "PASTED\n":
		print("SKIP the clipboard keys (no clipboard here)")
		return
	var key := func(code: Key, shift := false) -> void:
		var k := InputEventKey.new()
		k.keycode = code
		k.ctrl_pressed = not shift
		k.shift_pressed = shift
		k.pressed = true
		edit.call("_gui_input", k)
	key.call(KEY_V)
	key.call(KEY_INSERT, true)
	_check(edit.text == "PASTEDPASTED", "Ctrl+V and Shift+Insert paste (got '%s')" % edit.text)
	key.call(KEY_A)
	_check(edit.get_selected_text() == "PASTEDPASTED", "Ctrl+A marks the text")
	key.call(KEY_X)
	_check(edit.text == "" and DisplayServer.clipboard_get() == "PASTEDPASTED", "Ctrl+X cuts it")
	key.call(KEY_C)
	_check(DisplayServer.clipboard_get() == "PASTEDPASTED", "Ctrl+C on an empty line leaves the clipboard")
	edit.text = "mine"
	key.call(KEY_C)
	_check(edit.text == "mine" and DisplayServer.clipboard_get() == "mine", "Ctrl+C copies the line")
	edit.select(1, 3)
	key.call(KEY_C)
	_check(DisplayServer.clipboard_get() == "in", "or the marked part of it (got '%s')" % DisplayServer.clipboard_get())
	key.call(KEY_X)
	_check(edit.text == "me" and edit.caret_column == 1, "Ctrl+X cuts the part (got '%s')" % edit.text)
	edit.text = ""

func _button(at: Vector2, down: bool, button := MOUSE_BUTTON_LEFT) -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = button
	e.pressed = down
	e.position = at
	return e

func _moved(at: Vector2, held := true) -> InputEventMouseMotion:
	var e := InputEventMouseMotion.new()
	e.position = at
	e.button_mask = MOUSE_BUTTON_MASK_LEFT if held else 0
	return e

## Where the row's letter `col` begins, in the list.
func _letter_at(list: Control, row: int, col: int) -> Vector2:
	var l: Dictionary = (list.get("lines") as Array)[row]
	var x := (list.get("font") as Font).get_string_size(String(l["text"]).left(col), HORIZONTAL_ALIGNMENT_LEFT, -1, int(list.get("font_size"))).x
	return Vector2(float(l["x"]) + x + 0.5, float(list.call("top_offset")) + 14.0 * (row - int(list.get("first"))) + 6.0)

## Where the letter `at` of `s` is drawn, whichever way it runs.
func _glyph_x(font: Font, px: int, s: String, at: int) -> float:
	var line := TextLine.new()
	line.add_string(s, font, px)
	var x := 0.0
	for g: Dictionary in TextServerManager.get_primary_interface().shaped_text_get_glyphs(line.get_rid()):
		if int(g["start"]) == at:
			return x
		x += float(g["advance"]) * int(g["repeat"])
	return -1.0

func _drag_over(list: Control, from: Vector2, to: Vector2) -> void:
	list.call("_gui_input", _button(from, true))
	list.call("_gui_input", _moved(to))
	list.call("_gui_input", _button(to, false))

## Marking a part of the text with the mouse (round 1309, OURS), in the log and
## in the chat line.
func _mark_checks(chat: Control, edit: CifEdit, list: Control, long: String) -> void:
	var taken: Array = []
	var take := func(t: String) -> void: taken.append(t)
	list.connect("message_copied", take)
	edit.text = ""
	# The last message is "Bram(Party):" + long, over several rows.
	var lines: Array = list.get("lines")
	var n := lines.size()
	var last: Dictionary = lines[n - 1]
	_check(int(last["pre"]) > 0 and int(last["from"]) > 0, "the last row is a wrapped one")
	var whole := "Bram(Party):" + long
	var joined := true
	for l: Dictionary in lines:
		var src := String(HudChat.unbroken(String(l["message"]["text"])))
		joined = joined and src.substr(int(l["from"]), String(l["row"]).length() - int(l["pre"])) == String(l["row"]).substr(int(l["pre"]))
	_check(joined, "every row knows where its letters are in its message")
	var at := _letter_at(list, n - 1, int(last["pre"]) + 2)
	list.call("_gui_input", _button(at, true))
	_check(edit.text == "", "a press alone whispers to nobody yet")
	list.call("_gui_input", _moved(at + Vector2(2, 0)))
	list.call("_gui_input", _button(at + Vector2(2, 0), false))
	_check(list.call("marked_text") == "", "a click by an unsteady hand marks nothing")
	var first_row := n - 1
	while int(lines[first_row]["from"]) > 0:
		first_row -= 1
	list.call("_gui_input", _button(_letter_at(list, first_row, 3), true))
	list.call("_gui_input", _button(_letter_at(list, first_row, 3), false))
	_check(edit.text == "$Bram ", "a click whispers when the button is let go (got '%s')" % edit.text)
	edit.text = "typed"
	edit.grab_focus()
	edit.select_all()
	_drag_over(list, _letter_at(list, first_row, 5), _letter_at(list, first_row, 10))
	_check(list.call("marked_text") == "Party" and HudChat.ChatList.marked_anywhere() == "Party" and edit.text == "typed" and not edit.has_selection(),
		"a drag marks the letters it goes over, whispers to nobody and takes the line's mark away (got '%s')" % list.call("marked_text"))
	_drag_over(list, _letter_at(list, first_row, 10), _letter_at(list, first_row, 5))
	_check(list.call("marked_text") == "Party", "backwards too")
	_drag_over(list, _letter_at(list, first_row, 5), _letter_at(list, n - 1, int(last["pre"]) + 3))
	var want := whole.substr(5, int(last["from"]) + 3 - 5)
	_check(list.call("marked_text") == want, "over wrapped rows without their indent (got '%s')" % list.call("marked_text"))
	var before: String = String(HudChat.unbroken(String(lines[first_row - 1]["message"]["text"])))
	var prev: Dictionary = lines[first_row - 1]
	_drag_over(list, _letter_at(list, first_row - 1, int(prev["pre"]) + 1), _letter_at(list, first_row, 4))
	want = before.substr(int(prev["from"]) + 1) + "\nBram"
	_check(list.call("marked_text") == want, "over two messages, a line each (got '%s')" % list.call("marked_text"))
	for i in 3:
		chat.call("add_chat", 4, "Cato", "more %d" % i)
	_check(list.call("marked_text") == want, "new messages leave the mark on its text")
	var old := list.size
	list.size = Vector2(old.x * 0.6, old.y)
	_check(list.call("marked_text") == want, "and so does another width")
	list.size = old
	lines = list.get("lines")
	var row := lines.size() - 1
	while (list.call("marked_columns", lines[row]) as Vector2i) == Vector2i.ZERO:
		row -= 1
	list.call("_gui_input", _button(_letter_at(list, row, 2), true, MOUSE_BUTTON_RIGHT))
	_check(taken == [want] and list.call("marked_text") == "", "a right press on the mark copies it and it goes (got %s)" % [taken])
	# Past the edge the list moves on.
	list.call("scroll_to_bottom")
	var top := int(list.get("first"))
	_check(top > 0, "there is something above the rows")
	list.call("_gui_input", _button(Vector2(30, 6), true))
	list.call("_gui_input", _moved(Vector2(30, -20)))
	list.call("_process", 0.1)
	list.call("_process", 0.1)
	_check(int(list.get("first")) == maxi(0, top - 2) and list.call("marked_text") != "", "held above the rows it scrolls up (got %d of %d)" % [list.get("first"), top])
	list.call("_gui_input", _moved(Vector2(30, -20), false))
	list.call("_process", 0.1)
	_check(int(list.get("first")) == maxi(0, top - 2), "and no more once the button is up")
	list.call("scroll_to_bottom")
	# A text from right to left with the marks our drawing puts in.
	var arabic := "\u0645\u0631\u062d\u0628\u0627 /help \u0628\u0643"
	list.call("add_line", arabic, Color.WHITE)
	lines = list.get("lines")
	var r: Dictionary = lines.back()
	_check(String(r["text"]) != arabic and float(r["x"]) > 0.0, "an Arabic line is drawn with marks, at the right")
	var y := _letter_at(list, lines.size() - 1, 0).y
	_drag_over(list, Vector2(list.size.x - 0.5, y), Vector2(0, y))
	_check(list.call("marked_text") == arabic, "all of it is marked without them (got '%s')" % list.call("marked_text"))
	list.set("_mark_from", Vector2i(int(r["n"]), 7))
	list.set("_mark_to", Vector2i(int(r["n"]), 11))
	var cols: Vector2i = list.call("marked_columns", r)
	_check(list.call("marked_text") == "help" and String(r["text"]).substr(cols.x, cols.y - cols.x) == "help",
		"the marked letters are the ones drawn as marked (got '%s')" % String(r["text"]).substr(cols.x, cols.y - cols.x))
	var mixed := "Dora:\u0645\u0631\u062d\u0628\u0627"
	list.call("add_line", mixed, Color.WHITE)
	_drag_over(list, Vector2(0, y), Vector2(list.size.x - 0.5, y))
	_check(list.call("marked_text") == mixed, "a drag past the end takes the line's last letters, whichever way they run (got '%s')" % list.call("marked_text"))
	# Round 1314: behind a speaker the words run their own way.
	var said := "\u0645\u0631\u062d\u0628\u0627 HP \u0628\u0643!"
	list.call("add_line", "Dora:" + said, Color.WHITE, 5)
	r = (list.get("lines") as Array).back()
	_check(String(r["text"]) == "Dora:" + RtlText.TURN + said + RtlText.TURN_END and float(r["x"]) == 0.0, "the words are turned, the speaker stays (got '%s')" % r["text"])
	var font: Font = list.get("font")
	var px := int(list.get("font_size"))
	_check(absf(RtlText.width(font, String(r["text"]), px) - RtlText.width(font, "Dora:" + said, px)) < 2.0, "the turning signs take no room")
	# The '!' ends the words: it is the first thing behind the speaker.
	var head := RtlText.width(font, "Dora:", px)
	var sign := _glyph_x(font, px, String(r["text"]), String(r["text"]).find("!"))
	_check(absf(sign - head) < 6.0 and _glyph_x(font, px, "Dora:" + said, 5 + said.find("!")) > head + 20.0,
		"the words' last sign is at their left, not at the line's end (%.1f, the speaker ends at %.1f)" % [sign, head])
	_drag_over(list, Vector2(0, y), Vector2(list.size.x - 0.5, y))
	_check(list.call("marked_text") == "Dora:" + said, "and it is copied as it was sent (got '%s')" % list.call("marked_text"))
	list.call("add_line", "Dora:hello", Color.WHITE, 5)
	_check(String((list.get("lines") as Array).back()["text"]) == "Dora:hello", "other words are left alone")
	var had := (list.get("lines") as Array).size()
	list.call("add_line", "Dora:" + (said + " ").repeat(9).strip_edges(), Color.WHITE, 5)
	var added := (list.get("lines") as Array).slice(had)
	var ends := {}
	for l: Dictionary in added.slice(1):
		ends[roundi(float(l["x"]) + RtlText.width(font, String(l["text"]), px))] = true
	_check(added.size() > 2 and ends.size() == 1, "a long one's further lines end at one edge (%d lines, %s)" % [added.size(), ends.keys()])
	# Messages that are no longer kept leave the mark.
	for i in int(list.get("max_lines")):
		list.call("add_line", "filler %d" % i, Color.WHITE)
	_check(list.call("marked_text") == "", "a mark goes with its message")
	list.disconnect("message_copied", take)
	# The chat line.
	_check(CifEdit.word_at("Bram(Party):yes, go", 7) == Vector2i(5, 10) and CifEdit.word_at("Bram(Party):yes, go", 15) == Vector2i(12, 15)
		and CifEdit.word_at("a  b", 2) == Vector2i.ZERO and CifEdit.word_at("", 0) == Vector2i.ZERO, "a word, at its end too, and none between two spaces")
	edit.text = "kept"
	edit.caret_column = 2
	edit.release_focus()
	chat.call("add_chat", 4, "Bram", "meet at Hotan")
	lines = list.get("lines")
	var here := _letter_at(list, lines.size() - 1, 22)
	list.call("_gui_input", _button(here, true))
	list.call("_gui_input", _button(here, false))
	_check(edit.text == "$Bram " and edit.has_focus(), "the first click of two whispers")
	var twice := _button(here, true)
	twice.double_click = true
	list.call("_gui_input", twice)
	list.call("_gui_input", _button(here, false))
	_check(list.call("marked_text") == "Hotan", "a double click marks the word (got '%s')" % list.call("marked_text"))
	_check(edit.text == "kept" and edit.caret_column == 2 and not edit.has_focus(), "and the chat line has back what it had (got '%s')" % edit.text)
	edit.text = "say hello friend"
	var x_of := func(col: int) -> float:
		edit.caret_column = col
		return edit.text_left() + float(edit.placement()["advance"]) + 0.5
	var from: float = x_of.call(4)
	var to: float = x_of.call(9)
	_drag_over(list, _letter_at(list, 99, 0), _letter_at(list, 99, 3))
	edit.call("_gui_input", _button(Vector2(from, 5), true))
	edit.call("_gui_input", _moved(Vector2(to, 5)))
	edit.call("_gui_input", _button(Vector2(to, 5), false))
	_check(edit.get_selected_text() == "hello" and edit.caret_column == 9, "a drag marks a part of the chat line (got '%s')" % edit.get_selected_text())
	_check(list.call("marked_text") == "", "and the log's mark goes")
	edit.call("_gui_input", _moved(Vector2(0, 5)))
	_check(edit.get_selected_text() == "hello", "a move after the button is up marks nothing")
	twice.position = Vector2(to + 20, 5)
	edit.call("_gui_input", twice)
	edit.call("_gui_input", _button(twice.position, false))
	_check(edit.get_selected_text() == "friend", "a double click marks a word of the line (got '%s')" % edit.get_selected_text())
	edit.select(4, 9)
	edit.paste_text("my")
	_check(edit.text == "say my friend" and edit.caret_column == 6, "a paste replaces the part (got '%s')" % edit.text)
	edit.select(3, 6)
	var back := InputEventKey.new()
	back.keycode = KEY_BACKSPACE
	back.pressed = true
	edit.call("_gui_input", back)
	_check(edit.text == "say friend" and edit.caret_column == 3, "Backspace takes the part out (got '%s')" % edit.text)
	edit.text = ""

func _notice_checks() -> void:
	var s := load(NOTICE_PATH) as Script
	if s == null or not _has(s, "alpha_for"):
		_check(false, "HudNotice fades out over its last 2000 ms of 7000")
		return
	_check(s.call("alpha_for", 7000) == 1.0 and s.call("alpha_for", 2001) == 1.0, "full alpha until the last 2000 ms")
	_check(is_equal_approx(s.call("alpha_for", 1000), float(1000 * 255 / 2000) / 255.0) and s.call("alpha_for", 0) == 0.0,
		"then remaining * 255 / 2000")
	var n: Control = s.new()
	root.add_child(n)
	n.call("setup", null)
	n.call("show_notice", "Server maintenance")
	_check(n.visible and n.call("remaining_ms") == 7000 and n.position.y == 100.0,
		"a notice shows for 7000 ms at GDR_NOTICE's y, 100 (0x78cbbe; round 657)")
	# Measured in the text's own face, the weight-600 variant (text flag 2,
	# round 703).
	var want: float = ceilf(n.call("text_width", "Server maintenance")) if n.has_method("text_width") \
		else ThemeDB.fallback_font.get_string_size("Server maintenance", HORIZONTAL_ALIGNMENT_LEFT, -1, 12).x
	_check(n.size.x == want, "the banner is the text's extent (0x7b3eb0) (got %s)" % n.size)
	n.call("advance", 7000)
	_check(not n.visible, "and is gone after 7000 ms")
	n.free()

func _panels_checks() -> void:
	var s := load(PANELS_PATH) as Script
	if s == null or not _has(s, "is_global_chat_item"):
		_check(false, "HudPanels knows the global chatting item (TypeID 3/3/3/5)")
		return
	_check(s.call("is_global_chat_item", PackedInt32Array([3, 3, 3, 5])), "3/3/3/5 is the global chatting item")
	_check(not s.call("is_global_chat_item", PackedInt32Array([3, 3, 3, 1])), "3/3/3/1 is not")
