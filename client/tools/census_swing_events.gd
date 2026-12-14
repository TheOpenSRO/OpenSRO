extends SceneTree

## Dev tool (round 894): the key events and lengths of a body's swing clips.
##
## For every `.bsr` under --prefix in Data.pk2, every animation group and every
## entry whose action type is in --types (default: the plain swings' 2, 5, 16,
## 17), prints one line:
##
##   SWING<TAB>bsr<TAB>group<TAB>type<TAB>ban<TAB>clip ms<TAB>type:key,...
##
## so when each swing's blow lands (its type-1 events) can be compared with
## the clip's length.
##
##   godot4 --headless --path client --script res://tools/census_swing_events.gd -- \
##     --pk2=/path/Data.pk2 [--prefix=res\char\] [--types=2,5,16,17] [--match=chinaman]

func _arg(flag: String, fallback: String = "") -> String:
	for a in OS.get_cmdline_user_args():
		if a.begins_with(flag + "="):
			return a.substr(flag.length() + 1)
		if a == flag:
			return "1"
	return fallback

func _initialize() -> void:
	var archive := Pk2Reader.open(_arg("--pk2"))
	if archive == null:
		printerr("usage: --pk2=<Data.pk2> [--prefix=res\\char\\] [--types=2,5,16,17] [--match=text]")
		quit(2)
		return
	var prefix := _arg("--prefix", "res\\char\\").to_lower()
	var match_text := _arg("--match", "").to_lower()
	var types := {}
	for t in _arg("--types", "2,5,16,17").split(","):
		types[int(t)] = true
	var ban_ms := {}
	for p in archive.file_paths():
		var path := String(p).to_lower().replace("/", "\\")
		if not path.ends_with(".bsr") or not path.begins_with(prefix):
			continue
		if match_text != "" and path.find(match_text) < 0:
			continue
		var data := SkinnedBsrAssembler._read(archive, path)
		if data.is_empty():
			continue
		var parsed := BsrReader.parse(data)
		if parsed == null:
			continue
		for group in parsed.animation_groups:
			for entry in parsed.animation_groups[group]:
				var e := entry as BsrReader.AnimationEntry
				if not types.has(e.action_type):
					continue
				var ban := String(e.path).to_lower().replace("/", "\\")
				if not ban_ms.has(ban):
					var bdata := SkinnedBsrAssembler._read(archive, ban)
					var ms := -1
					if not bdata.is_empty():
						var anim := BanReader.parse(bdata)
						if anim != null:
							ms = anim.duration_ms
					ban_ms[ban] = ms
				var cells: PackedStringArray = []
				for ev in e.events:
					var w := ev as PackedInt32Array
					if w.size() >= 2:
						cells.append("%d:%d" % [w[1], w[0]])
				print("SWING\t%s\t%s\t%d\t%s\t%d\t%s" % [path, group, e.action_type, ban, int(ban_ms[ban]), ",".join(cells)])
	quit(0)
