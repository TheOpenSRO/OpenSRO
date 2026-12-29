extends SceneTree

## Round 910 (OURS): the bot bridge's row on the Option window's Extra tab,
## built from the real optionwnd.2dt when the box has the archive: the row is
## there, off unless the setting says on, and Apply stores [bot] bridge and
## hands it on (World3D then starts or stops the bridge, BotBridge.apply).
##   godot4 --headless --path client --script res://scripts/bot/bot_bridge_option_test.gd

const MEDIA := "/opt/sro-files/client/Media.pk2"

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var rows := {}
	for row in OptionWindow.EXTRA_ROWS:
		rows[String(row[0])] = String(row[1])
	_check(rows.has("bot_bridge") and rows["bot_bridge"].to_lower().contains("bot"), "the Extra tab has a bot bridge row (%s)" % rows.get("bot_bridge", ""))
	_check(not bool(OptionWindow.EXTRA_DEFAULTS.get("bot_bridge", false)), "its default is off")
	await _archive()
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

func _archive() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the archive checks (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	root.size = Vector2i(1280, 720)
	var saved := BotBridge.setting_on()
	var win := OptionWindow.new(UiBuilder.new(pk2, null))
	root.add_child(win)
	_check(win.build_option(), "the Option window builds from optionwnd.2dt")
	await process_frame
	await process_frame
	var box := win.extra_box("bot_bridge")
	_check(box != null, "the bot bridge row is built: the Extra tab has a slot for it")
	var zoom := win.extra_box("infinite_zoom")
	_check(zoom != null and not bool(OptionWindow.EXTRA_DEFAULTS.get("infinite_zoom", false)), "the infinite zoom has a row, off by default")
	if box != null:
		_check(box.button_pressed == BotBridge.setting_on() and win.extra_value("bot_bridge") == BotBridge.setting_on(), "the box shows the stored setting")
		var got := {}
		win.extra_applied.connect(func(v: Dictionary) -> void: got.merge(v, true))
		box.button_pressed = true
		_check(win.extra_value("bot_bridge"), "ticking the box edits the value")
		win.store_extra()
		var stored := BotBridge.setting_on()
		ClientSettings.set_value(BotBridge.SECTION, BotBridge.KEY_ON, false)
		_check(stored and bool(got.get("bot_bridge", false)), "Apply stores [bot] bridge on and hands it on")
		box.button_pressed = false
		win.store_extra()
		_check(not BotBridge.setting_on() and not bool(got.get("bot_bridge", true)), "unticked, Apply stores it off")
		box.button_pressed = true
		win.control([OptionWindow.ID_TAB_EXTRA]).pressed.emit()
		win.press_default()
		_check(not win.extra_value("bot_bridge") and not box.button_pressed, "Default on the Extra tab turns the row off")
	win.queue_free()
	ClientSettings.set_value(BotBridge.SECTION, BotBridge.KEY_ON, saved)
