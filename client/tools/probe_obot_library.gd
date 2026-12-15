extends SceneTree

## Round 912 (OURS): what the engine does with oBot's library, measured.
##   remote_godot.sh script res://tools/probe_obot_library.gd [-- --force --media=<Media.pk2> --data=<Data.pk2> --profile=<file> --check]
## Prints whether the library's file is there, what load_extension answers
## (--force: asked even with no file, to see the engine's own error), the
## class, its interface number and version, and how long start() takes
## with and without the archives.
## --check (round 916): whether the library has example_profile() and
## check_profile(), the example's text, and what check_profile() answers and
## how long it takes for the example and for some wrong texts, with and
## without the archives; then nothing is started.

const CONFIG := "res://scripts/bot/obot_godot.gdextension.cfg"

func _initialize() -> void:
	var args := {}
	for a in OS.get_cmdline_user_args():
		var kv := a.trim_prefix("--").split("=", true, 1)
		args[kv[0]] = kv[1] if kv.size() > 1 else "1"
	var file := "res://native_bin/libobot_godot.so"
	print("PROBE engine %s" % Engine.get_version_info()["string"])
	print("PROBE class before: %s" % ClassDB.class_exists("OBotEmbedded"))
	print("PROBE loaded extensions before: %s" % [GDExtensionManager.get_loaded_extensions()])
	print("PROBE library file %s exists: %s" % [file, FileAccess.file_exists(file)])
	if FileAccess.file_exists(file) or args.has("force"):
		var t0 := Time.get_ticks_usec()
		var status := GDExtensionManager.load_extension(CONFIG)
		print("PROBE load_extension -> %d in %d us" % [status, Time.get_ticks_usec() - t0])
	print("PROBE class after: %s" % ClassDB.class_exists("OBotEmbedded"))
	print("PROBE loaded extensions after: %s" % [GDExtensionManager.get_loaded_extensions()])
	if ClassDB.class_exists("OBotEmbedded"):
		var bot = ClassDB.instantiate("OBotEmbedded")
		print("PROBE api %d version %s" % [int(bot.api()), String(bot.version())])
		if args.has("check"):
			_probe_check(bot, String(args.get("media", "")), String(args.get("data", "")), String(args.get("profile", "")))
			quit(0)
			return
		var arrival := BotBridgeProto.encode_arrival("Probe", 4242, "jangan", "97/168", Vector3(10, 0, 20), 0.0, 100, 100, true)
		var profile := ""
		if args.has("profile"):
			profile = FileAccess.get_file_as_string(String(args["profile"]))
		for round in 3:
			for with in [false, true]:
				var media := String(args.get("media", "")) if with else ""
				var data := String(args.get("data", "")) if with else ""
				if with and media == "" and data == "":
					continue
				var b = ClassDB.instantiate("OBotEmbedded")
				var t1 := Time.get_ticks_usec()
				var ok: bool = b.start(profile, arrival, media, data)
				var took := Time.get_ticks_usec() - t1
				print("PROBE start(%s) -> %s in %d us; error '%s'; behaviours %s" % ["archives" if with else "no archives", ok, took, String(b.last_error()), b.behaviours()])
				if ok:
					var t2 := Time.get_ticks_usec()
					var req: PackedByteArray = b.step(Time.get_ticks_msec())
					print("PROBE first step -> %d bytes in %d us" % [req.size(), Time.get_ticks_usec() - t2])
					# The game files are read after start() comes back: step
					# until is_ready(), 30 s at most.
					var t3 := Time.get_ticks_usec()
					var n := 0
					var worst := 0
					while bool(b.is_started()) and not bool(b.is_ready()) and Time.get_ticks_usec() - t3 < 30000000:
						var t4 := Time.get_ticks_usec()
						b.step(Time.get_ticks_msec())
						worst = maxi(worst, Time.get_ticks_usec() - t4)
						n += 1
						OS.delay_msec(5)
					print("PROBE ready %s after %d ms (%d steps meanwhile, worst %d us); started %s; error '%s'; behaviours %s" % [
						bool(b.is_ready()), (Time.get_ticks_usec() - t3) / 1000, n, worst, bool(b.is_started()), String(b.last_error()), b.behaviours()])
					for l in b.take_lines():
						print("PROBE line: %s" % l)
				b.stop()
	quit(0)

## Round 916: the two methods the profile editor uses.
func _probe_check(bot: Object, media: String, data: String, profile_file: String) -> void:
	var has := bot.has_method("example_profile") and bot.has_method("check_profile")
	print("PROBE has example_profile %s, check_profile %s" % [bot.has_method("example_profile"), bot.has_method("check_profile")])
	if not has:
		return
	var t0 := Time.get_ticks_usec()
	var example := String(bot.example_profile())
	print("PROBE example_profile() -> %d characters, %d lines, in %d us" % [example.length(), example.split("\n").size(), Time.get_ticks_usec() - t0])
	for l in example.split("\n"):
		print("PROBE example| %s" % l)
	var texts := [
		["the example", example],
		["empty", ""],
		["a header not closed", "[hunt\n"],
		["[server]", "[server]\nuser = \"a\"\n"],
		["[bridge]", "[bridge]\ntoken = \"t\"\n"],
		["an unknown key", "[hunt]\nfoo = 1\n"],
		["an unknown section", "[nosuch]\n"],
		["a wrong type", "[potions]\nhealth_below = \"many\"\n"],
		["[potions] alone", "[potions]\nhealth_below = 60\nmana_below = 30\n"],
		["[game] media not there", "[game]\nmedia = \"/nonexistent/Media.pk2\"\n"],
		["a skill id not in the table", "[hunt]\nskills = [{ id = 999999 }]\n"],
	]
	if profile_file != "":
		texts.append(["the file %s" % profile_file, FileAccess.get_file_as_string(profile_file)])
	for with in [false, true]:
		if with and media == "" and data == "":
			continue
		var m := media if with else ""
		var d := data if with else ""
		for t in texts:
			var took: Array = []
			var verdict := ""
			for i in 5:
				var t1 := Time.get_ticks_usec()
				verdict = String(bot.check_profile(String(t[1]), m, d))
				took.append(Time.get_ticks_usec() - t1)
			print("PROBE check_profile(%s, %s) -> '%s' in %s us" % [t[0], "archives" if with else "no archives", verdict.c_escape(), took])
	# A new object each time, as a first click after the game's start.
	for i in 3:
		var fresh = ClassDB.instantiate("OBotEmbedded")
		var t2 := Time.get_ticks_usec()
		var v := String(fresh.check_profile(example, media, data))
		print("PROBE a new object's first check_profile(the example, %s) -> '%s' in %d us" % ["archives" if media != "" or data != "" else "no archives", v.c_escape(), Time.get_ticks_usec() - t2])
