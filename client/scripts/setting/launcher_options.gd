class_name LauncherOptions
extends RefCounted

## What the player chose in the launcher's options (round 1325). The original's
## launcher sets resolution, brightness, the two graphics sets, sound and
## language before the game starts; ours (OpenLauncher) hands them over in
## setting/launcher.json beside the game:
##   {"resolution": [1280, 768], "brightness": 2, "graphic": [1, 2],
##    "used": 0, "sound": true, "language": "en",
##    "chosen": ["resolution", "sound"], "changed": 1798779736}
## Only what `chosen` names is taken over, and once for each `changed`: what the
## player sets in the game later stays. Afterwards the file says what the game
## uses, so the launcher shows that the next time. Without the file nothing
## happens, and none is made.

const FILE := "launcher.json"
const MAX_BYTES := 8192
const SECTION := "launcher"
const KEY_TAKEN := "options_taken"
## The launcher's fifth quality, "Do not change".
const KEEP := 4
const SIZE_MAX := 16384

static func path() -> String:
	return ClientConfig.setting_dir().path_join(FILE)

## The file's object, {} without one or with anything else in it.
static func read(from: String) -> Dictionary:
	if not FileAccess.file_exists(from):
		return {}
	var f := FileAccess.open(from, FileAccess.READ)
	if f == null or f.get_length() > MAX_BYTES:
		print("SETTING: %s cannot be read -- ignored" % from)
		return {}
	var json := JSON.new()
	if json.parse(f.get_buffer(f.get_length()).get_string_from_utf8()) != OK or not (json.data is Dictionary):
		print("SETTING: %s is not the launcher's options -- ignored" % from)
		return {}
	return json.data

static func _whole(v: Variant, low: int, high: int) -> int:
	return int(v) if (v is float or v is int) and v >= low and v <= high and v == floorf(v) else -1

static func _pair(v: Variant, low: int, high: int) -> Vector2i:
	if not (v is Array) or v.size() != 2:
		return Vector2i(-1, -1)
	return Vector2i(_whole(v[0], low, high), _whole(v[1], low, high))

## Takes over what is new; the names of what was. `settings` is the player's
## settings file. Runs before anything reads that file (UserDataMigration).
static func take(from: String = path(), settings: String = ClientSettings.PATH) -> PackedStringArray:
	var taken := PackedStringArray()
	var said := read(from)
	var chosen: Variant = said.get("chosen")
	var changed := _whole(said.get("changed"), 1, 1 << 52)
	if not (chosen is Array) or chosen.is_empty() or changed < 0:
		return taken
	var file := ConfigFile.new()
	var err := file.load(settings)
	if err != OK and err != ERR_FILE_NOT_FOUND:
		# As AudioOptions.save: a file that does not parse is left alone.
		print("SETTING: %s does not parse (error %d) -- the launcher's options wait" % [settings, err])
		return taken
	if str(file.get_value(SECTION, KEY_TAKEN, "")) == str(changed):
		return taken
	var video := VideoOptions.load_saved(settings)
	if chosen.has("resolution"):
		var size := _pair(said.get("resolution"), 1, SIZE_MAX)
		if size.x >= VideoOptions.MIN_VIEW.x and size.y >= VideoOptions.MIN_VIEW.y:
			video.resolution = size
			taken.append("resolution")
	if chosen.has("brightness"):
		var b := _whole(said.get("brightness"), 0, 4)
		if b >= 0:
			# The launcher has one brightness for both sets.
			for p: VideoOptions.Profile in video.profiles:
				p.brightness = b
			taken.append("brightness")
	var quality := _pair(said.get("graphic"), 0, KEEP)
	for i in 2:
		if chosen.has("graphic%d" % (i + 1)) and quality[i] >= 0 and quality[i] != KEEP:
			video.profiles[i].quality = quality[i]
			taken.append("graphic%d" % (i + 1))
	if chosen.has("used"):
		var used := _whole(said.get("used"), 0, 1)
		if used >= 0:
			video.active = used
			taken.append("used")
	if not taken.is_empty():
		video.save(settings)
	if chosen.has("sound") and said.get("sound") is bool:
		file.load(settings)
		var audio := AudioOptions.from_config(file)
		if said["sound"] != sound_on(audio):
			audio.bgm_muted = not said["sound"]
			audio.effect_muted = not said["sound"]
			audio.env_muted = not said["sound"]
			audio.save(settings)
		taken.append("sound")
	file.load(settings)
	if chosen.has("language") and said.get("language") is String and GameLanguage.known(said["language"]) == said["language"]:
		file.set_value(ClientSettings.SECTION_UI, GameLanguage.KEY, said["language"])
		taken.append("language")
	file.set_value(SECTION, KEY_TAKEN, str(changed))
	file.save(settings)
	print("SETTING: taken over from the launcher: %s" % (", ".join(taken) if not taken.is_empty() else "nothing"))
	tell(from, settings)
	return taken

static func sound_on(audio: AudioOptions) -> bool:
	return not (audio.bgm_muted and audio.effect_muted and audio.env_muted)

## Writes what the game uses into the launcher's file, if there is one.
static func tell(to: String = path(), settings: String = ClientSettings.PATH) -> bool:
	var said := read(to)
	if said.is_empty():
		return false
	var file := ConfigFile.new()
	file.load(settings)
	# Choices not taken over yet must not be lost.
	if said.get("chosen") is Array and not said["chosen"].is_empty() and str(file.get_value(SECTION, KEY_TAKEN, "")) != str(_whole(said.get("changed"), 1, 1 << 52)):
		return false
	var video := VideoOptions.load_saved(settings)
	var now := said.duplicate()
	if video.resolution != Vector2i.ZERO:
		now["resolution"] = [video.resolution.x, video.resolution.y]
	now["brightness"] = video.current().brightness
	# A set the player made row by row is none of the launcher's.
	now["graphic"] = video.profiles.map(func(p: VideoOptions.Profile) -> int: return mini(p.quality, KEEP))
	now["used"] = video.active
	now["sound"] = sound_on(AudioOptions.from_config(file))
	now["language"] = GameLanguage.known(str(file.get_value(ClientSettings.SECTION_UI, GameLanguage.KEY, GameLanguage.ENGLISH)))
	now["chosen"] = []
	now["changed"] = _whole(said.get("changed"), 0, 1 << 52)
	if now.hash() == said.hash():
		return true
	var text := JSON.stringify(now, "  ") + "\n"
	var fresh := to + ".new"
	var f := FileAccess.open(fresh, FileAccess.WRITE)
	if f == null:
		return false
	var whole := f.store_string(text)
	f.close()
	return whole and DirAccess.rename_absolute(fresh, to) == OK
