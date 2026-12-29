extends SceneTree

## Round 916 (OURS): the built-in bot's profile written in the game -- the
## Bot window's Profile page (BotWindow) and BotBuiltin's profile calls --
## without the library: bot_builtin_test.gd's stand-in, which has
## example_profile() and check_profile() (FakeBot), and its round 912 shape,
## which has neither (FakeBot912).
##
## Without an archive: the file read and written, the example, the verdict
## and what check_profile() is given, a library without the two methods, the
## words at a Start with no file and with unsaved changes. With the box's
## archive: the page with and without a file, Save and its verdict lines,
## Check, Example with and without the question, Revert, the mark, the text
## kept over a closed window and a new one, the file changed by hand, a
## library without the two methods, and the keys -- real key and mouse
## events through the viewport, with the same keys fired when the field does
## not have the keyboard.
##
##   godot --headless --path client --script res://scripts/bot/bot_profile_editor_test.gd

const T := preload("res://scripts/bot/bot_bridge_test.gd")
const B := preload("res://scripts/bot/bot_builtin_test.gd")
const P := preload("res://scripts/bot/bot_bridge_proto.gd")
const MEDIA := "/opt/sro-files/client/Media.pk2"
const PROFILE := "user://r916_editor_test.toml"
const WRONG := "[wrong\n"
const WRONG_WORDS := "the profile: the stand-in was told this is wrong"

var _failures := 0
var _now := 100000

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok   ", msg)
	else:
		_failures += 1
		print("FAIL ", msg)

func _initialize() -> void:
	await _run()
	OBotLibrary.override = null
	_rm()
	if _failures == 0:
		print("ALL PASS")
	else:
		print("%d FAILURES" % _failures)
	quit(1 if _failures > 0 else 0)

func _run() -> void:
	# The tree runs from the first frame on (a window centres by its viewport).
	await process_frame
	_test_calls()
	_test_old_library_calls()
	_test_start_words()
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the window checks (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	root.size = Vector2i(1280, 720)
	_builder = UiBuilder.new(pk2, null)
	await _test_page_no_file()
	await _test_page_with_file()
	await _test_old_library_page()
	await _test_keys()

# --- stand-ins ------------------------------------------------------------------

var _net: B.Net
var _world: T.FakeWorld
var _hud: T.FakeHud
var _b: BotBuiltin
var _bots: Array = []
## Whether the next stand-ins are round 912's library (no profile methods).
var _old := false
var _builder: UiBuilder
var _panels: Node
var _win: BotWindow

func _make() -> Object:
	var bot: Object = B.FakeBot912.new() if _old else B.FakeBot.new()
	_bots.append(bot)
	return bot

func _rm() -> void:
	DirAccess.remove_absolute(ProjectSettings.globalize_path(PROFILE))

func _write(text: String) -> void:
	var f := FileAccess.open(PROFILE, FileAccess.WRITE)
	f.store_string(text)
	f.close()

## The file's text, or "<none>".
func _disk() -> String:
	return FileAccess.get_file_as_string(PROFILE) if FileAccess.file_exists(PROFILE) else "<none>"

func _setup(old: bool = false) -> void:
	_old = old
	_net = B.Net.new()
	_world = T.FakeWorld.new()
	_hud = T.FakeHud.new()
	_world._hud_panels = _hud
	_world._ground_items = T.FakeGround.new()
	_world._hud_player_info = T.FakeInfo.new()
	_bots.clear()
	root.add_child(_net)
	OBotLibrary.override = true
	BotBuiltin.apply(_net)
	_b = _net.bot_builtin
	_b.world_override = _world
	_b.make_bot = _make
	_b.profile_path = PROFILE
	_b.set_process(false)
	_rm()

func _teardown() -> void:
	if _panels != null:
		root.remove_child(_panels)
		_panels.free()
		_panels = null
		_win = null
	root.remove_child(_net)
	_world.player.free()
	_world.free()
	_hud.free()
	_net.free()
	OBotLibrary.override = null
	_rm()

## The bot on, accepted by the server. Returns the stand-in that was started.
func _on() -> Object:
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	return _b.bot

## The library's object that gives the example and the verdicts.
func _tool() -> Object:
	return _b._profile_tool()

# --- the calls, with no window ----------------------------------------------------

func _test_calls() -> void:
	_setup()
	_check(_b.has_example() and _b.can_check(), "a library with the two methods: an example and a verdict are offered")
	var tool := _tool() as B.FakeBot
	_check(_bots.size() == 1 and not tool.started and tool.start_args.is_empty(), "one object of the library gives them, and it is never started")
	_check(_b.example_profile() == tool.example and tool.example.contains("[hunt]"), "example_profile() is the library's text")
	_check(_b.check_profile("[hunt]\n") == "" and tool.check_args.size() == 1 and tool.check_args[0][0] == "[hunt]\n"
		and tool.check_args[0][1] == BotBuiltin.archive_path(Pk2Config.media_path()) and tool.check_args[0][2] == BotBuiltin.archive_path(Pk2Config.data_path()),
		"check_profile() is given the text and the same two paths start() is given")
	_check(_b.check_profile(WRONG) == WRONG_WORDS and _b.checks == 2 and _b.check_usec_max >= _b.check_usec_last, "a wrong text: the library's words, and the calls are counted and timed")
	tool.verdict_for[WRONG] = "the profile:\r\n  two lines\n"
	_check(_b.check_profile(WRONG) == "the profile:   two lines", "a verdict of several lines is one line for the window")
	# The file.
	_check(not _b.profile_exists() and _b.read_profile() == "", "no file: profile_exists() is false")
	_check(_b.save_profile("[loot]\n") == "" and _disk() == "[loot]\n" and _b.profile_exists() and _b.read_profile() == "[loot]\n", "save_profile() writes the file and read_profile() reads it")
	_check(_b.save_profile(WRONG) == "" and _disk() == WRONG, "a wrong text is written all the same")
	_check(_b.save_profile("") == "" and _disk() == "" and _b.profile_exists(), "an empty text is an empty file, not no file")
	# NEGATIVE: a place that cannot be written says why and writes nothing.
	_b.profile_path = "user://r916_no_such_folder/obot.toml"
	var why := _b.save_profile("[hunt]\n")
	_check(why != "" and why.contains("cannot be written") and not _b.profile_exists(), "a file that cannot be written: the reason, and no file (%s)" % why)
	_b.profile_path = PROFILE
	# Unsaved: nothing before the page was filled, then the text against the file.
	_b.editor_text = "x"
	_check(not _b.editor_unsaved(), "before the Profile page was ever shown nothing is unsaved")
	_b.editor_loaded = true
	_b.editor_disk = null
	_check(_b.editor_unsaved(), "no file and text in the field: unsaved")
	_b.editor_text = ""
	_check(not _b.editor_unsaved(), "no file and an empty field: nothing to lose")
	_b.editor_disk = "a"
	_check(_b.editor_unsaved(), "a file and another text in the field: unsaved")
	_b.editor_text = "a"
	_check(not _b.editor_unsaved(), "the field holds the file's text: saved")
	_teardown()

func _test_old_library_calls() -> void:
	_setup(true)
	_check(not _b.has_example() and not _b.can_check(), "round 912's library (no such methods): no example and no verdict are offered")
	_check(_b.example_profile() == "" and _b.check_profile(WRONG) == "" and _b.checks == 0, "asked all the same, the client calls nothing and says nothing")
	_check(_b.save_profile("[hunt]\n") == "" and _disk() == "[hunt]\n", "it saves all the same")
	var bot = _on()
	_check(_b.state == BotBuiltin.State.ON and bot.start_args[0] == "[hunt]\n", "and the bot starts with the saved text")
	_b.turn_off()
	_teardown()

func _test_start_words() -> void:
	_setup()
	# No file: the words point to the Profile page.
	var bot = _on()
	_check(bot.start_args[0] == "" and _b.lines[0].begins_with("No profile is saved: the bot has nothing to do. Press Profile in this window, Save the profile there")
		and _b.lines[0].contains(ProjectSettings.globalize_path(PROFILE)), "a Start with no file: the log points to the Profile page (%s)" % _b.lines[0])
	_b.turn_off()
	# A file and unsaved changes on the page: the log says which one plays.
	_write("[hunt]\n")
	_b.editor_loaded = true
	_b.editor_disk = "[hunt]\n"
	_b.editor_text = "[hunt]\n[loot]\n"
	_b.lines.clear()
	bot = _on()
	_check(bot.start_args[0] == "[hunt]\n" and _b.lines.has("The Profile page has changes that are not saved: the bot starts with the saved profile."),
		"a Start with unsaved changes: the saved file plays, and the log says so")
	_b.turn_off()
	# NEGATIVE: nothing unsaved, no such line.
	_b.editor_text = "[hunt]\n"
	_b.lines.clear()
	_on()
	var said := false
	for l in _b.lines:
		said = said or String(l).contains("not saved")
	_check(not said, "a Start with nothing unsaved says nothing about it")
	_b.turn_off()
	_teardown()

# --- the page --------------------------------------------------------------------------

func _open_window() -> void:
	var panels_script: GDScript = load("res://scripts/ui/hud/hud_panels.gd")
	_panels = panels_script.new(_builder)
	_panels.set("bot_builtin", _b)
	root.add_child(_panels)
	_win = _panels.call("open_bot_window") as BotWindow
	for i in 3:
		await process_frame
	# Round 922: the window opens on its Macro page; these checks are the
	# Status and Profile pages'.
	_opened_on = _win.current_tab() if _win != null else ""
	if _win != null:
		_win.show_tab("status")

## The page the window opened on (round 922: "macro").
var _opened_on := ""

## Round 922: Status and Profile in turn, by their tabs (round 916's one
## page button).
func _toggle() -> void:
	_press(BotWindow.TAB_NODES["status"] if _win.is_profile_page() else BotWindow.TAB_NODES["profile"])

func _node(n: String) -> Control:
	return _win.find_child(n, true, false) as Control if _win != null else null

func _edit() -> TextEdit:
	return _node(BotWindow.EDIT_NODE) as TextEdit

func _verdict() -> String:
	return (_node(BotWindow.EDIT_STATUS_NODE) as Label).text

func _mark() -> String:
	return (_node(BotWindow.MARK_NODE) as Label).text

func _press(n: String) -> void:
	(_node(n) as BaseButton).pressed.emit()

func _shown(n: String) -> bool:
	var c := _node(n)
	return c != null and c.is_visible_in_tree()

## The text typed into the field as the field's own change (the keys are
## tested apart, with real events).
func _typed(text: String) -> void:
	_edit().text = text
	_edit().text_changed.emit()

func _answer(yes: bool) -> void:
	var box := _win.ask_box()
	if yes:
		box.confirmed.emit()
	else:
		box.declined.emit()
	box.close()

func _test_page_no_file() -> void:
	_setup()
	await _open_window()
	_check(_win != null and _opened_on == "macro", "round 922: the window opens on its Macro page (%s)" % _opened_on)
	_check(_win != null and _shown(BotWindow.TAB_NODES["profile"]) and _shown(BotWindow.STATUS_NODE) and not _shown(BotWindow.EDIT_NODE),
		"its Status tab shows the Status page, with a Profile tab beside it")
	if _win == null:
		_teardown()
		return
	var page := _node(BotWindow.TAB_NODES["profile"]) as BaseButton
	var start := _node(BotWindow.BUTTON_NODE) as BaseButton
	_check((page.get_node("Title") as Label).text == "Profile" and page.size == BotWindow.TAB_SIZE and page.focus_mode == Control.FOCUS_NONE
		and page.position.y + page.size.y <= start.position.y and page.position.x + page.size.x <= BotWindow.SIZE.x - BotWindow.TEXT_X,
		"the Profile tab is the skill window's 60x24 tab, above Start, inside the frame (%s)" % page.position)
	_check((_node(BotWindow.FILE_NODE) as Label).text == "No profile is saved yet: Macro or Profile makes one.", "with no file the Status page points to the Macro and Profile pages")
	_check(not _b.editor_loaded and not _b.editor_unsaved(), "the page is not filled before it is shown")
	page.pressed.emit()
	await process_frame
	var tool := _tool() as B.FakeBot
	var edit := _edit()
	_check(_win.is_profile_page() and _shown(BotWindow.EDIT_NODE) and not _shown(BotWindow.STATUS_NODE) and not _shown(BotWindow.LOG_NODE) and _shown(BotWindow.BUTTON_NODE)
		and bool(page.get_meta("selected")) and not bool(_node(BotWindow.TAB_NODES["status"]).get_meta("selected")) and _win.size == BotWindow.SIZE,
		"the Profile page takes the Status page's place in the same window; Start stays, and the Profile tab is lit")
	_check(edit.text == tool.example and _mark() == "Not saved" and _b.editor_unsaved() and _disk() == "<none>",
		"no file: the field starts with the library's example, marked not saved, and nothing is written")
	_check(_verdict() == "No profile is saved yet: this is an example. Save it, then Start.", "the status line says so (%s)" % _verdict())
	var st := _win.profile_state()
	_check(st["buttons"] == ["BotProfileSave@41", "BotProfileCheck@135", "BotProfileExample@229", "BotProfileRevert@323"],
		"Save, Check, Example and Revert in a row (%s)" % str(st["buttons"]))
	var inside := true
	for n in [BotWindow.EDIT_NODE, BotWindow.EDIT_STATUS_NODE, BotWindow.HINT_NODE, BotWindow.SAVE_NODE, BotWindow.REVERT_NODE, BotWindow.MARK_NODE, "BotProfileScroll"]:
		var r := _node(n).get_global_rect()
		var frame := Rect2(_win.global_position + BotWindow.FRAME_INSET, BotWindow.SIZE - BotWindow.FRAME_INSET - Vector2(BotWindow.FRAME_INSET.x, BotWindow.FRAME_BOTTOM))
		inside = inside and frame.encloses(r)
	_check(inside, "the page's parts all lie inside the window's inner frame")
	_check(edit.wrap_mode == TextEdit.LINE_WRAPPING_BOUNDARY and not edit.context_menu_enabled and edit.shortcut_keys_enabled and edit.selecting_enabled
		and edit.get_theme_font("font") == _builder.font_at(0) and edit.get_theme_font_size("font_size") == UiBuilder.FONT_SIZES[0],
		"the field is in the client's face, wraps, keeps its selection and editing keys, and has no menu")
	_check((_node(BotWindow.HINT_NODE) as Label).text.contains("used from the next Start") and (_node(BotWindow.HINT_NODE) as Label).text.contains("Help"),
		"a line says when a saved profile is used and where the keys are explained")
	var hint := _node(BotWindow.HINT_NODE) as Label
	var hint_w := _builder.font_at(0).get_string_size(hint.text, HORIZONTAL_ALIGNMENT_LEFT, -1, UiBuilder.FONT_SIZES[0]).x
	_check(hint_w <= hint.size.x, "and it fits its one row (%d of %d px)" % [int(hint_w), int(hint.size.x)])
	var field_rect := edit.get_global_rect()
	var verdict_rect := _node(BotWindow.EDIT_STATUS_NODE).get_global_rect()
	_check(verdict_rect.position.y >= field_rect.end.y and hint.get_global_rect().position.y >= verdict_rect.end.y
		and _node(BotWindow.SAVE_NODE).get_global_rect().position.y >= hint.get_global_rect().position.y + _builder.font_at(0).get_height(UiBuilder.FONT_SIZES[0]),
		"top to bottom: the field, the status line, the help line's text, the buttons, none over another (%s, %s, %s + %d, %s)" % [field_rect, verdict_rect, hint.get_global_rect().position, int(_builder.font_at(0).get_height(UiBuilder.FONT_SIZES[0])), _node(BotWindow.SAVE_NODE).get_global_rect()])
	_check(_node("OriginalScroll") != null and edit.get_v_scroll_bar().max_value > edit.get_v_scroll_bar().page, "the example is longer than the field: the chat's scroll bar is on it")
	# Check without saving.
	tool.check_args.clear()
	_press(BotWindow.CHECK_NODE)
	_check(_verdict() == "The profile is good. It is not saved." and tool.check_args.size() == 1 and tool.check_args[0][0] == tool.example and _disk() == "<none>",
		"Check: the verdict on the field's text, and no file is written (%s)" % _verdict())
	# Save, then Start: a bot that plays.
	_press(BotWindow.SAVE_NODE)
	_check(_disk() == tool.example and _mark() == "Saved" and not _b.editor_unsaved() and _verdict() == "Saved, and the profile is good. It is used from the next Start.",
		"Save: the file holds the field's text, the mark says Saved, the verdict is the library's (%s)" % _verdict())
	_toggle()
	_check(not _win.is_profile_page() and (_node(BotWindow.FILE_NODE) as Label).text == "Saved; it is read at every start. Macro and Profile change it.", "back on the Status page the file line says it is saved")
	start.pressed.emit()
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	var bot = _b.bot
	_check(_b.state == BotBuiltin.State.ON and bot != tool and bot.start_args[0] == tool.example, "Save then Start: the bot starts with the example")
	# While the bot is on: editing and saving are allowed.
	_toggle()
	_check(edit.text == tool.example and edit.editable, "with the bot on the page still edits")
	_typed(tool.example + "[buffs]\nskills = [113]\n")
	_check(_mark() == "Not saved" and _b.editor_unsaved() and _disk() == tool.example, "a change: marked not saved, the file as it was")
	_press(BotWindow.SAVE_NODE)
	_check(_disk() == edit.text and _verdict() == "Saved, and the profile is good. The bot that is on keeps the profile it started with; this one is used from the next Start."
		and bot.start_args[0] == tool.example and bot.stops == 0, "saved while the bot is on: the status line says the running bot keeps its own (%s)" % _verdict())
	# A wrong text: saved either way, with the library's words.
	_typed(WRONG)
	_press(BotWindow.CHECK_NODE)
	_check(_verdict() == "Not right: %s. It is not saved." % WRONG_WORDS and _disk() != WRONG, "Check on a wrong text: the library's words, nothing written (%s)" % _verdict())
	_press(BotWindow.SAVE_NODE)
	_check(_disk() == WRONG and _mark() == "Saved" and _verdict() == "Saved, but the bot will not start with it: %s. The bot that is on keeps the profile it started with." % WRONG_WORDS,
		"Save on a wrong text: written all the same, and the status line has the library's words (%s)" % _verdict())
	_check((_node(BotWindow.EDIT_STATUS_NODE) as Label).tooltip_text == _verdict(), "the whole sentence is the line's help too")
	# NEGATIVE: the same clicks on a good text say good.
	_typed("[hunt]\n")
	_press(BotWindow.SAVE_NODE)
	_check(_verdict().begins_with("Saved, and the profile is good."), "the same Save on a good text says good")
	_typed("")
	_press(BotWindow.SAVE_NODE)
	_check(_disk() == "" and _verdict() == "Saved. The profile is empty: the bot will have nothing to do.", "an empty profile is saved, and the line says what it means")
	_b.turn_off()
	_teardown()

func _test_page_with_file() -> void:
	_setup()
	var mine := "# mine\n[hunt]\nmonsters = \"any\"\n"
	_write(mine)
	await _open_window()
	if _win == null:
		_check(false, "the window builds")
		_teardown()
		return
	_check((_node(BotWindow.FILE_NODE) as Label).text.begins_with("Saved; it is read at every start."), "with a file the Status page says it is saved")
	_toggle()
	var tool := _tool() as B.FakeBot
	var edit := _edit()
	_check(edit.text == mine and _mark() == "Saved" and not _b.editor_unsaved() and _verdict() == "This is the saved profile.", "with a file the field holds it, marked Saved")
	# Example over the player's text asks first.
	_press(BotWindow.EXAMPLE_NODE)
	await process_frame
	var box := _win.ask_box()
	_check(box != null and box.get_parent() == _panels and (box.get_node("Message") as Label).text == Locale.t(BotWindow.ASK_EXAMPLE) and edit.text == mine,
		"Example over the player's text: the client's question box, and the field is not touched yet")
	if box != null:
		var view := Rect2(Vector2.ZERO, Vector2(root.size))
		_check(view.encloses(box.get_global_rect()) and box.get_global_rect().get_center().distance_to(view.get_center()) < 2.0, "the box is in the middle of the screen (%s)" % box.get_global_rect())
		_answer(false)
	await process_frame
	_check(edit.text == mine and _win.ask_box() == null and _mark() == "Saved", "No: the text stays")
	_press(BotWindow.EXAMPLE_NODE)
	await process_frame
	_check(_win.ask_box() != null, "asked again")
	_answer(true)
	await process_frame
	_check(edit.text == tool.example and _mark() == "Not saved" and _disk() == mine and _verdict() == "The example is in the field. It is not saved.",
		"Yes: the example is in the field, not saved, the file untouched (%s)" % _verdict())
	# NEGATIVE: the example over itself, and over an empty field, asks nothing.
	_press(BotWindow.EXAMPLE_NODE)
	await process_frame
	_check(_win.ask_box() == null and edit.text == tool.example, "Example when the field already holds the example asks nothing")
	_typed("  \n")
	_press(BotWindow.EXAMPLE_NODE)
	await process_frame
	_check(_win.ask_box() == null and edit.text == tool.example, "Example into a blank field asks nothing")
	# Revert over changes asks first.
	_typed(mine + "[loot]\n")
	_press(BotWindow.REVERT_NODE)
	await process_frame
	box = _win.ask_box()
	_check(box != null and (box.get_node("Message") as Label).text == Locale.t(BotWindow.ASK_REVERT) and edit.text == mine + "[loot]\n", "Revert over changes: the question box first")
	_answer(false)
	await process_frame
	_check(edit.text == mine + "[loot]\n" and _mark() == "Not saved", "No: the changes stay")
	_press(BotWindow.REVERT_NODE)
	await process_frame
	_answer(true)
	await process_frame
	_check(edit.text == mine and _mark() == "Saved" and _verdict() == "This is the saved profile, read again.", "Yes: the file is read again (%s)" % _verdict())
	# NEGATIVE: Revert with nothing changed asks nothing, and reads the file as it is now.
	_write(mine + "# by hand\n")
	_press(BotWindow.REVERT_NODE)
	await process_frame
	_check(_win.ask_box() == null and edit.text == mine + "# by hand\n" and _mark() == "Saved", "Revert with nothing to lose asks nothing and reads the file again")
	# One question at a time.
	_typed("mine alone\n")
	_press(BotWindow.EXAMPLE_NODE)
	_press(BotWindow.REVERT_NODE)
	await process_frame
	await process_frame
	var boxes := 0
	for c in _panels.get_children():
		if c is PartyMatchConfirm and not c.is_queued_for_deletion():
			boxes += 1
	_check(boxes == 1 and (_win.ask_box().get_node("Message") as Label).text == Locale.t(BotWindow.ASK_REVERT), "a second question takes the first one's place (%d box)" % boxes)
	_answer(false)
	await process_frame
	# Unsaved text is kept: over the other page, a closed window, a new window.
	var kept := "kept over everything\n[hunt]\n"
	_typed(kept)
	_toggle()
	_check(not _win.is_profile_page() and (_node(BotWindow.FILE_NODE) as Label).text == "Saved; the Profile page has changes that are not saved.",
		"leaving the page with changes: the Status page says they are not saved")
	_toggle()
	_check(edit.text == kept and _mark() == "Not saved", "back on the page the text is there, still marked")
	(_win.get_node("CloseButton") as BaseButton).pressed.emit()
	_check(not _win.visible and _b.editor_text == kept and _b.editor_unsaved() and _disk() == mine + "# by hand\n", "closing the window keeps the text and writes nothing")
	_panels.call("open_bot_window")
	await process_frame
	_check(_win.visible and _win.is_profile_page() and edit.text == kept and _mark() == "Not saved", "opened again: the same page, the same text, the mark")
	# The world loaded again: a new HUD and a new window, the same bot node.
	root.remove_child(_panels)
	_panels.free()
	await _open_window()
	_toggle()
	_check(_edit().text == kept and _mark() == "Not saved" and _b.editor_unsaved(), "a new window (the world loaded again) has the unsaved text too")
	# The file written by hand meanwhile: unsaved text wins, a clean field follows the file.
	_write("# outside\n")
	_toggle()
	_toggle()
	_check(_edit().text == kept and _mark() == "Not saved", "the file changed by hand while the field has changes: the field's text stays")
	_press(BotWindow.SAVE_NODE)
	_check(_disk() == kept and _mark() == "Saved", "and Save writes the field over it")
	_write("# outside again\n")
	_toggle()
	_toggle()
	_check(_edit().text == "# outside again\n" and _mark() == "Saved" and _verdict() == "The file has changed: this is the saved profile.",
		"the file changed by hand while the field was the saved text: the field shows the new file (%s)" % _verdict())
	# The file gone: Revert brings the example back, unsaved.
	_rm()
	_press(BotWindow.REVERT_NODE)
	await process_frame
	if _win.ask_box() != null:
		_answer(true)
		await process_frame
	_check(_edit().text == tool.example and _mark() == "Not saved" and _verdict() == "No profile is saved yet: this is the example again.", "Revert with no file: the example again, not saved (%s)" % _verdict())
	_teardown()

func _test_old_library_page() -> void:
	_setup(true)
	await _open_window()
	if _win == null:
		_check(false, "the window builds")
		_teardown()
		return
	_toggle()
	await process_frame
	var st := _win.profile_state()
	_check(st["buttons"] == ["BotProfileSave@41", "BotProfileRevert@135"] and _node(BotWindow.CHECK_NODE) == null and _node(BotWindow.EXAMPLE_NODE) == null,
		"round 912's library: Save and Revert only, no Check and no Example (%s)" % str(st["buttons"]))
	_check(_edit().text == "" and _mark() == "" and not _b.editor_unsaved() and _verdict() == "No profile is saved yet. Write one here and Save it.",
		"no file and no example: an empty field, and the line says to write one (%s)" % _verdict())
	_typed(WRONG)
	_check(_mark() == "Not saved", "typed text is marked not saved")
	_press(BotWindow.SAVE_NODE)
	_check(_disk() == WRONG and _mark() == "Saved" and _verdict() == "Saved. It is used from the next Start.", "Save writes and says nothing about right or wrong (%s)" % _verdict())
	_typed("changed\n")
	_press(BotWindow.REVERT_NODE)
	await process_frame
	_check(_win.ask_box() != null, "Revert still asks over changes")
	_answer(true)
	await process_frame
	_check(_edit().text == WRONG and _mark() == "Saved", "and reads the file again")
	_teardown()

# --- the keys ---------------------------------------------------------------------------

func _mouse(at: Vector2, button: MouseButton, pressed: bool) -> void:
	var motion := InputEventMouseMotion.new()
	motion.position = at
	motion.global_position = at
	root.push_input(motion)
	var ev := InputEventMouseButton.new()
	ev.button_index = button
	ev.pressed = pressed
	ev.position = at
	ev.global_position = at
	ev.button_mask = MOUSE_BUTTON_MASK_LEFT if pressed and button == MOUSE_BUTTON_LEFT else 0
	root.push_input(ev)

func _click(at: Vector2) -> void:
	_mouse(at, MOUSE_BUTTON_LEFT, true)
	_mouse(at, MOUSE_BUTTON_LEFT, false)

## A key as the OS delivers it.
func _key(code: Key, unicode: int = 0, ctrl: bool = false) -> void:
	for pressed in [true, false]:
		var ev := InputEventKey.new()
		ev.keycode = code
		ev.physical_keycode = code
		ev.key_label = code
		ev.unicode = unicode if pressed and not ctrl else 0
		ev.ctrl_pressed = ctrl
		ev.pressed = pressed
		root.push_input(ev)

class KeySink extends Node:
	var seen: Array = []
	func _unhandled_key_input(event: InputEvent) -> void:
		var k := event as InputEventKey
		if k != null and k.pressed:
			seen.append(k.keycode)

func _test_keys() -> void:
	_setup()
	_write("")
	await _open_window()
	if _win == null:
		_check(false, "the window builds")
		_teardown()
		return
	# The game's key table, read before the GUI as in the world (KeyInput),
	# with what it would run recorded; and what reaches the unhandled stage.
	var ran: Array = []
	var keys := KeyInput.new({
		"is_typing": Callable(_panels, "is_typing"),
		"run": func(action: String, arg: int) -> String:
			ran.append("%s %d" % [action, arg])
			return "ran",
		"panel": func(action: String) -> String:
			ran.append(action)
			return "asked",
		"arrow": func(keycode: int, _down: bool, _echo: bool) -> String:
			ran.append("arrow %d" % keycode)
			return "arrow",
	})
	root.add_child(keys)
	var sink := KeySink.new()
	root.add_child(sink)
	_toggle()
	await process_frame
	var edit := _edit()
	_check(edit.text == "" and not edit.has_focus() and not bool(_panels.call("is_typing")), "the page shown: the field does not take the keyboard by itself")
	# NEGATIVE first: without the keyboard in the field the keys are the game's.
	_key(KEY_I, 0x69)
	_key(KEY_1, 0x31)
	_key(KEY_UP)
	_check(ran.has("panel:inventory") and ran.has("quickslot_key 1") and ran.has("arrow %d" % KEY_UP) and edit.text == "",
		"without the keyboard in the field I, 1 and Up are the game's (%s)" % str(ran))
	ran.clear()
	sink.seen.clear()
	# A click in the field gives it the keyboard.
	_click(edit.get_global_rect().get_center())
	await process_frame
	_check(edit.has_focus() and bool(_panels.call("is_typing")), "a click in the field gives it the keyboard: the client is typing")
	# Every class of key goes to the field and nowhere else.
	_key(KEY_I, 0x69)       # a window's key
	_key(KEY_1, 0x31)       # the skill bar
	_key(KEY_SPACE, 0x20)
	_key(KEY_W, 0x77)       # the old movement keys
	_key(KEY_M, 0x6d)       # the map
	_key(KEY_ENTER)         # the chat's key
	_key(KEY_TAB)
	_key(KEY_C, 0x63)
	_check(edit.text == "i1 wm\n\tc" and ran.is_empty() and sink.seen.is_empty() and _win.visible,
		"typed keys (a window's, the skill bar's, Space, W, M, Enter, Tab) go into the field; the game runs nothing and none reaches the world ('%s', ran %s, unhandled %s)"
		% [edit.text.c_escape(), str(ran), str(sink.seen)])
	_key(KEY_UP)
	_key(KEY_LEFT)
	_check(ran.is_empty() and edit.get_caret_line() == 0, "the arrows move the caret, not the camera (caret line %d)" % edit.get_caret_line())
	# The editing keys: select all, copy, paste, undo.
	_key(KEY_A, 0, true)
	_check(edit.get_selected_text() == edit.text and ran.is_empty(), "Ctrl+A selects the text")
	DisplayServer.clipboard_set("")
	_key(KEY_C, 0, true)
	var copied := DisplayServer.clipboard_get()
	_key(KEY_BACKSPACE)
	await process_frame
	_check(edit.text == "" and _mark() == "Saved", "Backspace over the selection empties the field (the file is empty too)")
	if copied == "i1 wm\n\tc":
		_key(KEY_V, 0, true)
		_check(edit.text == "i1 wm\n\tc", "Ctrl+C and Ctrl+V copy and paste")
	else:
		print("SKIP copy and paste (no clipboard here: '%s')" % copied.c_escape())
		_key(KEY_Z, 0, true)
		_check(edit.text == "i1 wm\n\tc", "Ctrl+Z takes the Backspace back")
	_check(ran.is_empty() and sink.seen.is_empty(), "none of the editing keys reached the game")
	# A click on Save leaves the keyboard in the field; a key typed in the
	# same frame as the click is saved and not marked.
	_key(KEY_X, 0x78)
	_click(_node(BotWindow.SAVE_NODE).get_global_rect().get_center())
	await process_frame
	_check(_disk() == edit.text and edit.has_focus() and _mark() == "Saved", "a real click on Save saves, and the field keeps the keyboard (disk '%s' focus %s mark %s hovered %s)" % [_disk().c_escape(), root.gui_get_focus_owner(), _mark(), root.gui_get_hovered_control()])
	_key(KEY_K, 0x6b)
	# TextEdit tells of a typed change at the frame's end.
	await process_frame
	_check(edit.text.contains("k") and ran.is_empty() and _mark() == "Not saved", "so the next key is still text ('%s' ran %s mark %s)" % [edit.text.c_escape(), str(ran), _mark()])
	# A click on the window's own body keeps it; a click on the world gives it back.
	var body := _win.global_position + Vector2(220, 60)
	var press := InputEventMouseButton.new()
	press.button_index = MOUSE_BUTTON_LEFT
	press.pressed = true
	press.position = body
	_check(not bool(_panels.call("release_text_focus_on_press", press)) and edit.has_focus(), "a press on the window itself leaves the keyboard in the field")
	# Escape: the field gives the keyboard back, and nothing closes.
	_key(KEY_ESCAPE)
	await process_frame
	_check(not edit.has_focus() and not bool(_panels.call("is_typing")) and _win.visible and _win.is_profile_page() and not sink.seen.has(KEY_ESCAPE),
		"Escape in the field gives the keyboard back to the game and closes nothing")
	var before := edit.text
	_key(KEY_I, 0x69)
	_key(KEY_1, 0x31)
	_check(edit.text == before and ran.has("panel:inventory") and ran.has("quickslot_key 1"), "NEGATIVE: the same keys now run the game's actions and add nothing to the field (%s)" % str(ran))
	# NEGATIVE: the same Escape without the field's focus closes the window.
	_key(KEY_ESCAPE)
	await process_frame
	_check(not _win.visible and _b.editor_text == before, "the next Escape closes the window, as it does without the field; the text is kept")
	# A press on the world (outside the window) takes the keyboard from the field.
	_panels.call("open_bot_window")
	await process_frame
	_click(edit.get_global_rect().get_center())
	await process_frame
	press.position = Vector2(20, 20)
	_check(edit.has_focus() and bool(_panels.call("release_text_focus_on_press", press)) and not edit.has_focus(), "a press on the world takes the keyboard from the field")
	# Leaving the page with the keyboard in the field gives it back too.
	_click(edit.get_global_rect().get_center())
	await process_frame
	_check(edit.has_focus(), "the field has the keyboard again")
	_click(_node(BotWindow.TAB_NODES["status"]).get_global_rect().get_center())
	await process_frame
	_check(not _win.is_profile_page() and not bool(_panels.call("is_typing")), "a real click on Status leaves the page, and nothing is typing any more (page %s focus %s hovered %s)" % [_win.is_profile_page(), root.gui_get_focus_owner(), root.gui_get_hovered_control()])
	root.remove_child(keys)
	keys.free()
	root.remove_child(sink)
	sink.free()
	_teardown()
