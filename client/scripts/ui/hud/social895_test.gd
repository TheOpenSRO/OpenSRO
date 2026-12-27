extends SceneTree

## Round 895: letters and the block list on the client against the real
## Media.pk2 -- LetterNet's wire, the community view's letter pane
## (CommunityLetters: the rows, the order, the unread weight, frame 800's
## two views, Send's refusals, the delete question, the guild list), the
## letter alarm, the block pane (CommunityBlock: both lists, the lines, the
## two boxes) and the chat commands. READ addresses are in the scripts.
##   client/tools/remote_godot.sh script '--script res://scripts/ui/hud/social895_test.gd'

const MEDIA := "/opt/sro-files/client/Media.pk2"
const PANELS_PATH := "res://scripts/ui/hud/hud_panels.gd"

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var watchdog := create_timer(120.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	_test_wire()
	_test_console()
	await _run()
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

func _str(t: String) -> PackedByteArray:
	var raw := t.to_utf8_buffer()
	var b := PackedByteArray([raw.size() & 0xff, raw.size() >> 8])
	b.append_array(raw)
	return b

func _u32(v: int) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(4)
	b.encode_u32(0, v)
	return b

## The packed date (year - 2000, month, day, hour, minute, second).
func _date(y: int, mo: int, d: int, h: int, mi: int, s: int = 0) -> int:
	return y | (mo << 6) | (d << 10) | (h << 15) | (mi << 20) | (s << 26)

func _letter(sender: String, date: int, status: int) -> LetterNet.Letter:
	var l := LetterNet.Letter.new()
	l.sender = sender
	l.ref_obj_id = 1907
	l.date = date
	l.status = status
	return l

func _test_wire() -> void:
	var send := LetterNet.encode_send("Bob", "hi")
	_check(send == _str("Bob") + _str("hi"), "0x7309 {str to, str text}")
	_check(LetterNet.encode_index(3) == PackedByteArray([3]) and LetterNet.encode_list().is_empty(), "0x7308 / 0x730A {u8 index}; 0x730B empty")
	var multi := PackedByteArray([1, 2]) + _str("A") + _str("B") + _str("x")
	_check(LetterNet.encode_multi(1, ["A", "B"], "x") == multi, "0x730C {kind, n, names, text}")
	_check(LetterNet.encode_block(2, "Eve") == PackedByteArray([2]) + _str("Eve"), "0x730D {op, name}")
	var list := PackedByteArray([1, 2]) + _str("Ann") + _u32(1907) + _u32(_date(26, 3, 4, 13, 5)) + PackedByteArray([0]) \
		+ _str("Bob") + _u32(14875) + _u32(_date(26, 3, 4, 9, 7)) + PackedByteArray([1])
	var got: Variant = LetterNet.decode_list(list)
	_check(got is Array and (got as Array).size() == 2 and (got[0] as LetterNet.Letter).sender == "Ann"
		and (got[1] as LetterNet.Letter).status == 1 and (got[1] as LetterNet.Letter).ref_obj_id == 14875, "0xB30B: two letters")
	_check(LetterNet.decode_list(PackedByteArray([2, 0x10, 0x64])) == null, "0xB30B {2, code}: no list")
	var rd := LetterNet.decode_read(PackedByteArray([1, 1]) + _str("hello"))
	_check(rd == {"ok": true, "index": 1, "text": "hello"}, "0xB308 {1, index, text}")
	_check(LetterNet.decode_simple(PackedByteArray([2, 0x0d, 0x64])) == {"ok": false, "code": 0x640d}, "0xB309 {2, code}")
	_check(LetterNet.decode_simple(PackedByteArray([1, 4]))["index"] == 4, "0xB30A {1, index}")
	var mr := LetterNet.decode_multi(PackedByteArray([1, 1]) + _str("Gil") + PackedByteArray([0x0d, 0x64]))
	_check(mr["ok"] and mr["failed"] == [["Gil", 0x640d]], "0xB30C {1, n, {name, code}}")
	_check(LetterNet.decode_block(PackedByteArray([1, 0]) + _str("Eve")) == {"op": 1, "result": 0, "name": "Eve"}
		and LetterNet.decode_block(PackedByteArray([1, 3]))["result"] == 3, "0xB30D {op, result[, name]}")
	_check(LetterNet.decode_block_list(PackedByteArray([2]) + _str("A") + _str("B")) == ["A", "B"], "0x00E0 {n, names}")
	var nl := LetterNet.decode_new_letter(PackedByteArray([8]) + _str("Cid") + _u32(1907) + _u32(_date(26, 1, 2, 3, 4)))
	_check(nl != null and nl.sender == "Cid" and nl.status == 0, "0x3B07 kind 8: a new unread letter")
	_check(LetterNet.date_text(_date(25, 3, 7, 9, 2), "Forenoon", "Afternoon") == "25-03-07 Forenoon 09:02", "a morning date")
	_check(LetterNet.date_text(_date(26, 1, 5, 12, 30), "Forenoon", "Afternoon") == "26-01-05 Forenoon 12:30", "12:xx stays forenoon 12")
	_check(LetterNet.date_text(_date(26, 1, 5, 13, 0), "Forenoon", "Afternoon") == "26-01-05 Afternoon 01:00", "13:00 is afternoon 01")
	_check(LetterNet.date_key(_date(26, 1, 5, 13, 0, 10)) == LetterNet.date_key(_date(26, 1, 5, 13, 0, 50)), "the sort key ends at the minute")
	_check(not LetterNet.CODE_TEXTS.has(0x640d) and LetterNet.CODE_TEXTS.has(0x6414), "0x640d shows nothing, a full box has its line")
	_check(CommunityLetters.outgoing_text("it's") == "it s", "an apostrophe goes out as a space")
	_check(CommunityBlock.name_ok("Abc_1") and not CommunityBlock.name_ok("a b") and not CommunityBlock.name_ok(""), "the block box's name check")

func _test_console() -> void:
	var calls: Array = []
	var c := Console.new({
		"log": func(t: String) -> void: calls.append(["log", t]),
		"whisper_block": func(op: int, who: String) -> void: calls.append(["wb", op, who]),
		"chat_block": func(add: bool, who: String) -> void: calls.append(["cb", add, who]),
		"name_ok": func(who: String) -> bool: return CommunityBlock.name_ok(who),
		"forward_gm": func(body: String) -> void: calls.append(["gm", body]),
		"guild_ask": func(who: String) -> void: calls.append(["guild", who]),
	})
	c.submit("/mute Eve")
	c.submit("/unmute Eve")
	_check(calls == [["wb", 1, "Eve"], ["wb", 2, "Eve"]], "/mute and /unmute: 0x730D {1|2, name}")
	calls.clear()
	c.submit("/join Eve")
	_check(calls == [["guild", "Eve"]], "/join asks a player into the guild")
	# Round 1170: the original's other chat commands.
	var told := []
	var logged := []
	var more := Console.new({"player_command": func(what: String, who: String) -> void: told.append([what, who]),
		"log": func(t: String) -> void: logged.append(t)})
	for typed in ["/party Eve", "/InviteToParty Eve", "/BanishFromParty Eve", "/trade Eve", "/LeaveTheParty", "/stall", "/r", "/Follow", "/charm", "/defensive", "/Return", "/Reverse Return", "/Resurrection"]:
		more.submit(typed)
	_check(told == [["party", "Eve"], ["party", "Eve"], ["kick", "Eve"], ["trade", "Eve"], ["leave", ""], ["stall", ""], ["reply", ""],
		["pet_follow", ""], ["pet_charm", ""], ["pet_defensive", ""],
		["fill_return", ""], ["fill_reverse", ""], ["fill_resurrection", ""]], "the party, trade, stall, reply and pet commands (got %s)" % [told])
	_check(logged.is_empty(), "none of them is unknown")
	more.submit("/party")
	_check(logged.size() == 1 and String(logged[0]).begins_with("Usage: /party <name>"), "a missing name is asked for")
	calls.clear()
	c.submit("/mute a$b")
	_check(calls.size() == 1 and calls[0][0] == "log", "/mute with a bad name sends nothing")
	calls.clear()
	c.submit("/ban Eve")
	c.submit("/unban Eve")
	_check(calls == [["cb", true, "Eve"], ["cb", false, "Eve"]], "/ban and /unban: the PC list")
	calls.clear()
	c.is_gm = true
	c.submit("/ban Eve")
	_check(calls.size() == 1 and calls[0][0] == "gm", "a GM's /ban stays the GM command")

func _text(node: Node) -> String:
	if node is Label:
		return (node as Label).text
	if node is LineEdit:
		return (node as LineEdit).text
	var l := node.get_node_or_null(TwoDtBuilder.TEXT_NODE) as Label if node != null else null
	return l.text if l != null else "<none>"

func _press(row: Control, double: bool = false) -> void:
	var e := InputEventMouseButton.new()
	e.button_index = MOUSE_BUTTON_LEFT
	e.pressed = true
	e.double_click = double
	row.gui_input.emit(e)

func _member(id: int, n: String) -> GuildData.Member:
	var m := GuildData.Member.new()
	m.character_id = id
	m.member_name = n
	m.ref_obj_id = 1907
	return m

func _run() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	var entry := ObjectLoader.find_file(pk2, "server_dep\\silkroad\\textdata\\textuisystem.txt") if pk2 != null else null
	var table := UiTextTable.parse(pk2.read_file(entry)) if entry != null else null
	_check(table != null, "textuisystem.txt reads")
	if table == null:
		return
	root.size = Vector2i(1280, 720)
	await process_frame
	var builder := UiBuilder.new(pk2, table)
	var nc: Node = root.get_node_or_null("NetClient")
	if nc == null:
		_check(false, "the NetClient autoload")
		return
	var d: GuildData = nc.get("guild_data")
	d.in_guild = false
	d.level = 0
	var panels: Control = (load(PANELS_PATH) as GDScript).new(builder)
	root.add_child(panels)
	await process_frame
	var banners: Array = []
	var lines: Array = []
	panels.connect("community_banner", func(t: String) -> void: banners.append(t))
	panels.connect("community_system_line", func(t: String) -> void: lines.append(t))
	panels.call("toggle", "community")
	await process_frame
	var window := panels.get("_windows").get("guild") as GuildWindow
	_check(window != null and window.letters != null and window.block != null, "the community view has its letter and block panes")
	if window == null or window.letters == null or window.block == null:
		return
	var lp := window.letters
	var asked: Array = []
	lp.list_requested.connect(func() -> void: asked.append(1))
	var tab := TwoDtBuilder.child(window.community_root, 74)
	TwoDtBuilder.click_tab(tab)
	(tab as BaseButton).pressed.emit()
	await process_frame
	_check(lp.pane().is_visible_in_tree() and asked == [1], "the Letter tab shows 700 and asks for the list once (%s %s)" % [lp.pane().is_visible_in_tree(), asked])
	_check((TwoDtBuilder.child(lp.pane(), CommunityLetters.BTN_GUILD) as BaseButton).disabled
		and (TwoDtBuilder.child(lp.pane(), CommunityLetters.BTN_UNION) as BaseButton).disabled, "no guild: Guild msg and Union msg greyed")
	# Three letters in the server's order: Ann (old, read), Bob (newest,
	# unread), Cid (middle, unread).
	lp.set_list([_letter("Ann", _date(26, 1, 1, 9, 0), 1), _letter("Bob", _date(26, 1, 3, 15, 4), 0), _letter("Cid", _date(26, 1, 2, 10, 0), 0)])
	var rows := lp.rows()
	_check(rows.size() >= 5, "the letter rows (%d)" % rows.size())
	_check(_text(TwoDtBuilder.child(rows[0], CommunityLetters.ROW_SENDER)) == "Bob" and _text(TwoDtBuilder.child(rows[1], CommunityLetters.ROW_SENDER)) == "Cid"
		and _text(TwoDtBuilder.child(rows[2], CommunityLetters.ROW_SENDER)) == "Ann", "newest first: Bob, Cid, Ann")
	_check(_text(TwoDtBuilder.child(rows[0], CommunityLetters.ROW_DATE)) == "26-01-03 Afternoon 03:04", "the date column: '%s'" % _text(TwoDtBuilder.child(rows[0], CommunityLetters.ROW_DATE)))
	_check(_text(TwoDtBuilder.child(lp.pane(), CommunityLetters.COUNT)) == ": 3 / 20", "the count ': 3 / 20'")
	_check(CommunityLetters.row_bold(rows[0]) and not CommunityLetters.row_bold(rows[2]), "unread rows are weight 600, read ones not")
	_check(not TwoDtBuilder.child(rows[3], CommunityLetters.ROW_SENDER).visible, "an empty row shows nothing")
	lp.press_sort(CommunityLetters.SORT_DATE)
	_check(_text(TwoDtBuilder.child(rows[0], CommunityLetters.ROW_SENDER)) == "Ann", "Received time flips to oldest first")
	lp.press_sort(CommunityLetters.SORT_NAME)
	_check(_text(TwoDtBuilder.child(rows[0], CommunityLetters.ROW_SENDER)) == "Ann" and _text(TwoDtBuilder.child(rows[2], CommunityLetters.ROW_SENDER)) == "Cid", "From sorts by sender")
	lp.press_sort(CommunityLetters.SORT_DATE)
	# Select Cid (the list's index 2) and read it with a double-click.
	var reads: Array = []
	lp.read_requested.connect(func(i: int) -> void: reads.append(i))
	_press(rows[1])
	_check(lp.selected == 2 and GuildWindow.row_selected(rows[1]), "a click selects Cid (list index 2)")
	_press(rows[1], true)
	_check(reads == [2] and lp.frame_shown() and lp.reading, "a double-click reads it (0x7308 index 2)")
	lp.show_read(2, "hello there")
	await process_frame
	var f := lp.frame()
	_check(_text(TwoDtBuilder.child(f, CommunityLetters.F_CAPTION)) == "Read msg" and _text(TwoDtBuilder.child(f, CommunityLetters.F_TO)) == "Cid"
		and lp.text_edit.text == "hello there" and not lp.text_edit.editable, "the read view: 'Read msg', the sender, the text, read-only")
	_check(TwoDtBuilder.child(f, CommunityLetters.F_REPLY).visible and not TwoDtBuilder.child(f, CommunityLetters.F_SEND).visible, "Reply / Delete / Close shown, Send hidden")
	var view := panels.get_viewport_rect().size
	var centre := f.global_position + f.size / 2.0
	_check(absf(centre.x - view.x / 2.0) <= 1.0 and absf(centre.y - view.y / 2.0) <= 1.0, "the frame centred on the screen (%s of %s)" % [centre, view])
	lp.close_frame()
	_check(not lp.frame_shown() and not CommunityLetters.row_bold(rows[1]), "Close: the frame hidden, Cid no longer bold")
	# A letter arriving keeps the mark on Cid.
	lp.add_letter(_letter("Dan", _date(26, 1, 4, 8, 0), 0))
	_check(_text(TwoDtBuilder.child(rows[0], CommunityLetters.ROW_SENDER)) == "Dan" and GuildWindow.row_selected(rows[2]) and lp.selected == 2,
		"a new letter on top; the mark stays on Cid")
	# Reply keeps the sender and empties the text.
	lp.press_read()
	lp.press_reply()
	_check(_text(TwoDtBuilder.child(f, CommunityLetters.F_CAPTION)) == "Write message" and _text(TwoDtBuilder.child(f, CommunityLetters.F_TO)) == "Cid"
		and lp.text_edit.text == "" and lp.text_edit.editable, "Reply: 'Write message' to Cid, the text empty")
	lp.close_frame()
	# Send msg and its refusals.
	var sent: Array = []
	lp.send_requested.connect(func(to: String, t: String) -> void: sent.append([to, t]))
	var keys: Array = []
	lp.banner_requested.connect(func(k: String) -> void: keys.append(k))
	var sys_keys: Array = []
	lp.system_line_requested.connect(func(k: String) -> void: sys_keys.append(k))
	(TwoDtBuilder.child(lp.pane(), CommunityLetters.BTN_WRITE) as BaseButton).pressed.emit()
	_check(lp.frame_shown() and not lp.reading and (TwoDtBuilder.child(f, CommunityLetters.F_TO) as LineEdit).editable
		and (TwoDtBuilder.child(f, CommunityLetters.F_TO) as LineEdit).max_length == 12, "Send msg: the write view, a 12-character recipient")
	lp.press_send()
	_check(keys == ["UIIT_MSG_LETTERERR_IDWRITE"] and lp.frame_shown(), "no recipient: 'Enter the ID', the frame stays")
	(TwoDtBuilder.child(f, CommunityLetters.F_TO) as LineEdit).text = "Eve"
	lp.press_send()
	_check(keys[-1] == "UIIT_MSG_LETTERERR_MESSAGEWRITE" and sent.is_empty(), "no text: 'Write the note'")
	lp.text_edit.text = "it's me"
	lp.press_send()
	_check(sent == [["Eve", "it s me"]] and not lp.frame_shown() and lp.send_locked(), "Send: 0x7309 to Eve, the frame closed, Send locked")
	_check((TwoDtBuilder.child(f, CommunityLetters.F_SEND) as BaseButton).disabled, "Send greyed for five seconds")
	lp.unlock_send()
	lp.press_write()
	(TwoDtBuilder.child(f, CommunityLetters.F_TO) as LineEdit).text = "*Job"
	lp.text_edit.text = "x"
	lp.press_send()
	_check(sys_keys == ["UIIT_MSG_MEMO_NOTUSE_JOB"] and sent.size() == 1, "an alias name: the system line, nothing sent")
	lp.unlock_send()
	var long := "a".repeat(1100)
	lp.press_write()
	lp.text_edit.text = long
	lp.text_edit.text_changed.emit()
	_check(lp.text_edit.text.length() == 1000, "the text holds 1000 characters")
	lp.close_frame()
	# The reply lines.
	banners.clear()
	nc.emit_signal("letter_send_result", {"ok": true})
	_check(banners.size() == 1 and banners[0] == "The note has been sent successfully.", "0xB309 {1}: the banner '%s'" % str(banners))
	lines.clear()
	nc.emit_signal("letter_send_result", {"ok": false, "code": 0x640d})
	_check(lines.is_empty(), "0xB309 0x640d: nothing shown")
	nc.emit_signal("letter_send_result", {"ok": false, "code": 0x6414})
	_check(lines.size() == 1, "0xB309 0x6414: the full-box line")
	# Delete: the question, Yes sends the selected letter's index.
	var deleted: Array = []
	lp.delete_requested.connect(func(i: int) -> void: deleted.append(i))
	(TwoDtBuilder.child(lp.pane(), CommunityLetters.BTN_DELETE) as BaseButton).pressed.emit()
	await process_frame
	var q := panels.get_node_or_null("LetterDeleteConfirm") as PartyMatchConfirm
	_check(q != null, "Delete msg opens its question")
	if q != null:
		var msg := q.get_node_or_null("Message") as Label
		_check(msg != null and msg.text == "Will you delete the note?", "'Will you delete the note?'")
		q._find_button(true).pressed.emit()
		_check(deleted == [2], "Yes: 0x730A index 2")
	nc.emit_signal("letter_delete_result", {"ok": true, "index": 2})
	_check(lp.letters.size() == 3 and _text(TwoDtBuilder.child(lp.pane(), CommunityLetters.COUNT)) == ": 3 / 20", "0xB30A: the letter gone")
	# Guild msg: a guild of level 4 with two members.
	d.in_guild = true
	d.guild_name = "Alpha"
	d.level = 4
	d.members = [_member(1, "Aria"), _member(2, "Bram")] as Array[GuildData.Member]
	lp.enable_multi_buttons()
	_check(not (TwoDtBuilder.child(lp.pane(), CommunityLetters.BTN_GUILD) as BaseButton).disabled
		and not (TwoDtBuilder.child(lp.pane(), CommunityLetters.BTN_UNION) as BaseButton).disabled, "a level-4 guild: both on")
	lp.press_multi(CommunityLetters.MODE_GUILD)
	_check(lp.multi().visible and lp.multi_entries.size() == 2 and lp.checked_names().is_empty(), "Guild msg: the members, none checked")
	_check(_text(TwoDtBuilder.child(lp.multi(), CommunityLetters.M_HEADER)) == "Guild member", "its header 'Guild member'")
	lp.press_select_all()
	_check(lp.checked_names() == ["Aria", "Bram"], "Select checks them all")
	var multis: Array = []
	lp.multi_requested.connect(func(k: int, n: Array, t: String) -> void: multis.append([k, n, t]))
	lp.press_write()
	_check(_text(TwoDtBuilder.child(f, CommunityLetters.F_TO)) == "Guild member" and not (TwoDtBuilder.child(f, CommunityLetters.F_TO) as LineEdit).editable,
		"the write view to 'Guild member', read-only")
	lp.text_edit.text = "meet"
	lp.press_send()
	_check(multis == [[1, ["Aria", "Bram"], "meet"]], "Send: 0x730C kind 1 with both names")
	lp.unlock_send()
	# The alarm: a letter while the letter pane is down.
	window.visible = false
	nc.emit_signal("letter_arrived", _letter("Eli", _date(26, 1, 5, 8, 0), 0))
	_check(bool(panels.call("letter_alarm_shown")), "a letter with the pane down: the alarm")
	var alarm := panels.get("letter_alarm") as LetterAlarmGuide
	_check(alarm != null and alarm.size == Vector2(40, 40) and alarm.global_position == MinimapButtons.slot_position(panels.get_viewport_rect().size, MinimapButtons.for_host(panels).shown().size()),
		"the alarm: 40 x 40, the last of the shown icons (%s %s)" % [alarm.size if alarm else Vector2(), alarm.global_position if alarm else Vector2()])
	panels.call("open_letters_from_alarm")
	await process_frame
	_check(window.visible and window.is_community_view() and lp.pane().is_visible_in_tree() and not bool(panels.call("letter_alarm_shown")),
		"its click: the community view on the letter pane, the alarm gone")
	nc.emit_signal("letter_arrived", _letter("Fay", _date(26, 1, 5, 9, 0), 0))
	_check(not bool(panels.call("letter_alarm_shown")), "a letter with the pane up: no alarm")
	banners.clear()
	nc.emit_signal("letter_unread", 1)
	_check(banners == ["You have a new message."], "kind 9: 'You have a new message.'")
	# The block pane.
	var bp := window.block
	bp.persist = false
	bp.pc_names = []
	var btab: Control = null
	for c in window.community_root.get_children():
		if TwoDtBuilder.is_tab(c) and int(c.get_meta(TwoDtBuilder.META_TAB_PANE, -1)) == GuildWindow.ID_BLOCK:
			btab = c
	_check(btab != null, "the Block tab")
	if btab != null:
		TwoDtBuilder.click_tab(btab)
	await process_frame
	var blocks: Array = []
	bp.block_requested.connect(func(op: int, who: String) -> void: blocks.append([op, who]))
	nc.emit_signal("whisper_block_list", ["Ann"])
	var brows := bp.rows()
	_check(brows.size() >= 5 and _text(TwoDtBuilder.child(brows[0], CommunityBlock.ROW_NAME)) == "Ann", "the server list's first row 'Ann'")
	_check(_text(TwoDtBuilder.child(bp.pane(), CommunityBlock.COUNT)) == ": 1 / 20", "the count ': 1 / 20'")
	_check(_text(TwoDtBuilder.child(bp.pane(), CommunityBlock.HEADER)) == "Block whisper (Stored on server)", "the server tab's header")
	lines.clear()
	bp.add_name("Bob", false)
	_check(blocks == [[1, "Bob"]], "Add Block on the server tab: 0x730D {1, Bob}")
	nc.emit_signal("whisper_block_result", {"op": 1, "result": 0, "name": "Bob"})
	_check(bp.server_names == ["Ann", "Bob"] and lines[-1] == "Blocked whisper from [Bob].", "0xB30D add: the row and '%s'" % lines[-1])
	nc.emit_signal("whisper_block_result", {"op": 1, "result": 1, "name": ""})
	nc.emit_signal("whisper_block_result", {"op": 1, "result": 2, "name": ""})
	nc.emit_signal("whisper_block_result", {"op": 1, "result": 3, "name": ""})
	_check(lines.slice(-3) == ["Name already exists.", "User does not exist.", "Cannot register any more users to block list."], "the refusals' lines")
	var n := lines.size()
	nc.emit_signal("whisper_block_result", {"op": 1, "result": 4, "name": ""})
	_check(lines.size() == n, "result 4: nothing shown")
	bp.add_name("a b", false)
	_check(lines[-1] == builder.resolve_text("UIO_MSG_ERROR_CHARACTER_WRONGSTRING").replace("\\n", "\n") and blocks.size() == 1, "a bad name: the system line, nothing sent (%s / %s)" % [lines[-1], blocks])
	_press(brows[1])
	_check(bp.selected == "Bob" and GuildWindow.row_selected(brows[1]), "a click selects Bob")
	(TwoDtBuilder.child(bp.pane(), CommunityBlock.BTN_REMOVE) as BaseButton).pressed.emit()
	await process_frame
	var rq := panels.get_node_or_null("BlockRemoveConfirm") as PartyMatchConfirm
	_check(rq != null, "Remove Block opens its question")
	if rq != null:
		var msg := rq.get_node_or_null("Message") as Label
		_check(msg != null and msg.text == "Delete [Bob] from the block list?", "'Delete [Bob] from the block list?'")
		rq._find_button(true).pressed.emit()
		_check(blocks[-1] == [2, "Bob"], "Yes: 0x730D {2, Bob}")
	await process_frame
	nc.emit_signal("whisper_block_result", {"op": 2, "result": 0, "name": "Bob"})
	_check(bp.server_names == ["Ann"] and lines[-1] == "Removed whisper block from [Bob].", "0xB30D remove: '%s'" % lines[-1])
	(TwoDtBuilder.child(bp.pane(), CommunityBlock.BTN_ADD) as BaseButton).pressed.emit()
	await process_frame
	var ib := panels.get_node_or_null("BlockAddInput") as HudCosBox
	_check(ib != null and ib.edit != null and ib.edit.max_length == 13, "Add Block: the input box, 13 characters")
	if ib != null:
		var title := ib.node("GDR_MB_INSERT_MSG_TITLE")
		_check(_text(title) == "Enter the character name you wish to block.", "its line: '%s'" % _text(title))
		ib.press_cancel()
	await process_frame
	# The PC tab.
	bp.set_pc_tab(true)
	_check(_text(TwoDtBuilder.child(bp.pane(), CommunityBlock.HEADER)) == "Block all chat (Stored on PC)"
		and _text(TwoDtBuilder.child(bp.pane(), CommunityBlock.COUNT)) == ": 0", "the PC tab: its header, ': 0'")
	bp.add_name("Eve", true)
	_check(bp.pc_names == ["Eve"] and lines[-1] == "Blocked message from [Eve].", "a PC add: '%s'" % lines[-1])
	bp.add_name("Eve", true)
	_check(bp.pc_names == ["Eve"] and lines[-1] == "Name already exists.", "the same name again")
	_check(bool(panels.call("chat_blocked", "Eve")) and not bool(panels.call("chat_blocked", "eve")), "chat from Eve is dropped (case-sensitive)")
	bp.pc_remove("Eve", false)
	_check(bp.pc_names.is_empty(), "a PC remove")
	# The resurrection skill's offer (round 874's box) and kind 8's box.
	var answers: Array = []
	panels.connect("resurrect_answered", func(yes: bool) -> void: answers.append(yes))
	panels.call("show_resurrect_offer", 4)
	await process_frame
	var offer := panels.get_node_or_null("ResurrectOffer")
	_check(offer is ReviveBox and (offer as Control).size == Vector2(400, 210), "kind 4: the 400 x 210 agreement box")
	if offer is ReviveBox:
		(offer as ReviveBox).chosen.emit(1)
	await process_frame
	_check(answers == [true] and panels.get_node_or_null("ResurrectOffer") == null and panels.get_node_or_null("RevivePrompt") == null,
		"its OK: yes, the box gone, no dead window back")
	panels.call("show_resurrect_offer", 8)
	await process_frame
	var rm := panels.get_node_or_null("ResurrectOffer")
	_check(rm is AcademyMsgBox and (rm as AcademyMsgBox).kind == "rmut", "kind 8: the generic agreement box")
	if rm is AcademyMsgBox:
		var cap := rm.get_node_or_null("Caption") as Label
		_check(cap != null and cap.text == builder.resolve_text("UIIT_STT_AGREEMENT_BOX"), "its caption '%s'" % (cap.text if cap != null else ""))
		(rm as AcademyMsgBox)._find_button(false).pressed.emit()
	await process_frame
	_check(answers == [true, false] and panels.get_node_or_null("ResurrectOffer") == null, "its No: no, the box gone")
	panels.queue_free()
	await process_frame
