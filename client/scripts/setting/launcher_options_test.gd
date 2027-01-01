extends SceneTree

## Round 1325: what the launcher's options hand to the game (LauncherOptions).

var failed := 0

func check(ok: bool, what: String) -> void:
	if not ok:
		failed += 1
		print("  not so: %s" % what)

func _init() -> void:
	var dir := OS.get_user_data_dir().path_join("launcher_options_test_%d" % OS.get_process_id())
	DirAccess.make_dir_recursive_absolute(dir)
	var said := dir.path_join("launcher.json")
	var settings := dir.path_join("settings.cfg")
	var put := func(d: Dictionary) -> void:
		var f := FileAccess.open(said, FileAccess.WRITE)
		f.store_string(JSON.stringify(d))
		f.close()
	var all := ["resolution", "brightness", "graphic1", "graphic2", "used", "sound", "language"]

	check(LauncherOptions.take(said, settings).is_empty() and not FileAccess.file_exists(settings), "no file, nothing changes")
	check(not LauncherOptions.tell(said, settings) and not FileAccess.file_exists(said), "and none is made")

	var first := {"resolution": [1280, 768], "brightness": 4, "graphic": [0, 2], "used": 1, "sound": false, "language": "de", "chosen": all, "changed": 100}
	put.call(first)
	check(not LauncherOptions.tell(said, settings) and LauncherOptions.read(said)["chosen"].size() == all.size(), "choices not taken yet are kept")
	check(LauncherOptions.take(said, settings) == PackedStringArray(all), "everything chosen is taken")
	var v := VideoOptions.load_saved(settings)
	check(v.resolution == Vector2i(1280, 768) and v.active == 1, "size and set")
	check(v.profiles[0].quality == 0 and v.profiles[1].quality == 2, "the qualities")
	check(v.profiles[0].brightness == 4 and v.profiles[1].brightness == 4, "brightness of both sets")
	var file := ConfigFile.new()
	file.load(settings)
	var a := AudioOptions.from_config(file)
	check(a.bgm_muted and a.effect_muted and a.env_muted and a.bgm == AudioOptions.DEFAULT_BGM, "silent, volumes kept")
	check(file.get_value("ui", GameLanguage.KEY) == "de", "the language")
	check(LauncherOptions.read(said)["chosen"] == [], "the file says it was taken")

	# What the player does in the game afterwards stays, and the launcher is told.
	v.resolution = Vector2i(1600, 900)
	v.profiles[1].quality = VideoOptions.QUALITY_USER
	v.save(settings)
	put.call(first)
	check(LauncherOptions.take(said, settings).is_empty() and VideoOptions.load_saved(settings).resolution == Vector2i(1600, 900), "taken once only")
	check(LauncherOptions.tell(said, settings), "told")
	var back := LauncherOptions.read(said)
	check(back["resolution"] == [1600.0, 900.0] and back["graphic"] == [0.0, 4.0] and back["sound"] == false and back["language"] == "de", "the launcher sees the game's: %s" % back)

	# Only what was chosen; "do not change" changes nothing.
	put.call({"resolution": [800, 600], "brightness": 0, "graphic": [4, 1], "used": 0, "sound": true, "language": "en", "chosen": ["graphic1", "sound"], "changed": 200})
	check(LauncherOptions.take(said, settings) == PackedStringArray(["sound"]), "one of two")
	v = VideoOptions.load_saved(settings)
	file.load(settings)
	a = AudioOptions.from_config(file)
	check(v.resolution == Vector2i(1600, 900) and v.profiles[0].quality == 0 and v.active == 1 and not a.bgm_muted and not a.env_muted, "the rest as before")

	# One muted slider is the player's own choice, not the launcher's "off".
	a.env_muted = true
	a.save(settings)
	put.call({"sound": true, "chosen": ["sound"], "changed": 300})
	LauncherOptions.take(said, settings)
	file.load(settings)
	check(AudioOptions.from_config(file).env_muted, "one silent slider stays")

	# Nonsense.
	for bad: Dictionary in [
		{"resolution": [10, 10], "chosen": ["resolution"], "changed": 400}, {"resolution": "1280x768", "chosen": ["resolution"], "changed": 401},
		{"resolution": [1e9, 768], "chosen": ["resolution"], "changed": 402}, {"brightness": 9, "chosen": ["brightness"], "changed": 403},
		{"graphic": [1.5, -1], "chosen": ["graphic1", "graphic2"], "changed": 404}, {"language": "../x", "chosen": ["language"], "changed": 405},
		{"used": 7, "sound": "no", "chosen": ["used", "sound"], "changed": 406}, {"sound": false, "chosen": "sound", "changed": 407}, {"sound": false, "chosen": ["sound"]},
	]:
		put.call(bad)
		check(LauncherOptions.take(said, settings).is_empty(), "refused: %s" % bad)
	for text in ["", "[]", "{", "x".repeat(9000)]:
		var f := FileAccess.open(said, FileAccess.WRITE)
		f.store_string(text)
		f.close()
		check(LauncherOptions.take(said, settings).is_empty() and not LauncherOptions.tell(said, settings), "not options: %s" % text.left(5))
	check(VideoOptions.load_saved(settings).resolution == Vector2i(1600, 900), "and nothing changed")

	# A settings file that does not parse is left as it is.
	var broken := FileAccess.open(settings, FileAccess.WRITE)
	broken.store_string("[a]\nb=\"c\nd")
	broken.close()
	put.call({"sound": false, "chosen": ["sound"], "changed": 500})
	check(LauncherOptions.take(said, settings).is_empty() and FileAccess.get_file_as_string(settings) == "[a]\nb=\"c\nd", "a broken file is not written over")

	for name in DirAccess.get_files_at(dir):
		DirAccess.remove_absolute(dir.path_join(name))
	DirAccess.remove_absolute(dir)
	print("LAUNCHER_OPTIONS_TEST: %s" % ("PASS" if failed == 0 else "%d FAILED" % failed))
	quit(mini(failed, 1))
