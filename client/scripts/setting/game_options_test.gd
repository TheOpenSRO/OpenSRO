extends SceneTree

## Round 1094: the Option window's Game tab -- the rows' rules (GameOptions)
## and, with the game's files, the page itself.

const MEDIA := "/opt/sro-files/client/Media.pk2"
var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	await process_frame
	var had := FileAccess.file_exists(ClientSettings.PATH)
	var before := FileAccess.get_file_as_bytes(ClientSettings.PATH) if had else PackedByteArray()
	_test_rules()
	_test_low_warning()
	await _test_page()
	if had:
		FileAccess.open(ClientSettings.PATH, FileAccess.WRITE).store_buffer(before)
	else:
		DirAccess.remove_absolute(ClientSettings.PATH)
	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILED %d" % _failures)
	quit(1 if _failures > 0 else 0)

func _test_rules() -> void:
	var v := GameOptions.defaults()
	_check(v.size() == 25, "25 rows")
	_check(v["camera_drag"] and not v["camera_hold"] and v["name_guild"] and not v["caution_hp"], "0x7776c0's defaults")
	v["camera_hold"] = true
	GameOptions.settle(v, "camera_hold")
	_check(v["camera_hold"] and not v["camera_drag"], "the second way to turn the camera clears the first")
	v["camera_hold"] = false
	GameOptions.settle(v, "camera_hold")
	_check(v["camera_hold"] and not v["camera_drag"], "one of the two is always on")
	v["caution_hp"] = true
	v["caution_sound"] = true
	GameOptions.settle(v, "caution_sound")
	_check(v["caution_sound"], "the warning's sound with a warning on")
	v["caution_hp"] = false
	GameOptions.settle(v, "caution_hp")
	_check(not v["caution_sound"], "and off with the last warning")
	var P := GameOptions.Plate
	GameOptions.store(GameOptions.defaults())
	_check(not GameOptions.hides_names(), "no name is hidden by default")
	v = GameOptions.defaults()
	v["name_others"] = false
	v["name_npcs"] = false
	GameOptions.store(v)
	GameOptions._values = {}
	_check(not GameOptions.on("name_others") and GameOptions.on("name_monsters"), "stored and read again")
	_check(GameOptions.hides_names(), "some names are hidden")
	_check(not GameOptions.name_shown(P.OTHER, false, false) and GameOptions.name_shown(P.OTHER, false, true),
		"other players' names off: the own guild's stay")
	v["name_guild"] = false
	GameOptions.store(v)
	_check(not GameOptions.name_shown(P.OTHER, false, true), "until that row is off too")
	_check(GameOptions.name_shown(P.NPC, true, false) and not GameOptions.name_shown(P.NPC, false, false), "the selected one's always shows")
	# The sweep asks.
	var sweep := NamePlates.Sweep.new(100.0)
	var body := Node3D.new()
	var label := Label3D.new()
	root.add_child(body)
	body.add_child(label)
	sweep.add(label)
	sweep.step(Vector3.ZERO)
	_check(label.visible, "a plate near the player shows")
	sweep.hides = func(_l: Node3D, _o: Node) -> bool: return true
	sweep.retest_all()
	sweep.step(Vector3.ZERO)
	_check(not label.visible, "and is hidden when the tab hides it")
	body.queue_free()

func _test_low_warning() -> void:
	var info := HudPlayerInfo.new(null)
	info._hp_gauge = TextureProgressBar.new()
	info._mp_gauge = TextureProgressBar.new()
	info.add_child(info._hp_gauge)
	info.add_child(info._mp_gauge)
	var v := GameOptions.defaults()
	v["caution_hp"] = true
	v["caution_sound"] = true
	GameOptions.store(v)
	UiSounds.fired.clear()
	info.set_hp(31, 100)
	info._step_low()
	_check(UiSounds.count("alarm_sound") == 0, "31 % HP: no alarm")
	info.set_hp(29, 100)
	info._step_low()
	info._step_low()
	info.set_mp(5, 100)
	info._step_low()
	_check(UiSounds.count("alarm_sound") == 1, "29 %: once, and none for the MP with its row off")
	info.set_hp(0, 100)
	info._step_low()
	info.set_hp(10, 100)
	info._step_low()
	_check(UiSounds.count("alarm_sound") == 2, "again when it falls again")
	info.free()
	_check(StateBars.corner(Vector2(100, 100), true) == Vector2(63, 75), "a bar is centred 25 px above the name")

func _test_page() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("skip the page: no game files")
		return
	GameOptions.store(GameOptions.defaults())
	var win := OptionWindow.new(UiBuilder.new(Pk2Reader.open(MEDIA), null))
	root.add_child(win)
	_check(win.build_option(), "the window builds")
	await process_frame
	(win.control([OptionWindow.ID_TAB_GAME]) as BaseButton).pressed.emit()
	_check(win.current_tab() == OptionWindow.ID_TAB_GAME, "the Game tab is up")
	_check(win.game._slots.size() == 20, "twenty slots")
	for tab in GameOptions.TABS:
		(win.control([OptionGamePage.ID_PANE, tab]) as BaseButton).pressed.emit()
		var shown := 0
		for s in win.game._slots:
			if (s as Control).is_visible_in_tree():
				shown += 1
		_check(shown == (GameOptions.rows[tab] as Array).size() and win.game.tab == tab, "sub-tab %d shows its %d rows" % [tab, shown])
	(win.control([OptionGamePage.ID_PANE, GameOptions.TAB_COMMUNITY]) as BaseButton).pressed.emit()
	var box := win.game.box_of("whispers")
	_check(box.button_pressed, "whispers are on")
	box.button_pressed = false
	_check(GameOptions.on("whispers"), "a click alone changes nothing in force")
	win.press_apply()
	_check(not GameOptions.on("whispers"), "Apply does")
	win.game.show_tab(GameOptions.TAB_DISPLAY)
	_check(not win.game.box_of("quick_party_guide").disabled, "the guide's row can be changed (round 1157)")
	_check(win.game.box_of("beginner_mark").disabled, "the beginner's mark is not for this character")
	GameOptions.beginner_state = func() -> Array: return [false, true]
	win.game.refresh()
	_check(not win.game.box_of("beginner_mark").disabled, "and is for one below level 20")
	win.press_default()
	win.game.show_tab(GameOptions.TAB_COMMUNITY)
	_check(win.game.box_of("whispers").button_pressed and not GameOptions.on("whispers"), "Default sets the rows, not what is in force")
	win.queue_free()
