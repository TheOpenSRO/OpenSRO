class_name ReleaseInfo
extends RefCounted

## The server's own name and version (round 1324, OURS): a launcher, or an
## operator by hand, puts setting/release.json beside the game,
##   {"name": "My Server", "version": "1.4.2"}
## and the login screen's corner says "My Server Ver 1.4.2". Without the file,
## or with one that says something else, it is the game's own name and version.

const FILE := "release.json"
const MAX_BYTES := 4096
const MAX_NAME := 40

## {"name", "version"} of `text`, or {} when either is not usable.
static func parse(text: String) -> Dictionary:
	var json := JSON.new()
	if json.parse(text) != OK or not (json.data is Dictionary):
		return {}
	var name: Variant = json.data.get("name")
	var version: Variant = json.data.get("version")
	if not (name is String and version is String):
		return {}
	name = name.strip_edges()
	if name == "" or name.length() > MAX_NAME:
		return {}
	for i in range(name.length()):
		if name.unicode_at(i) < 32 or name.unicode_at(i) == 127:
			return {}
	var numbers: PackedStringArray = version.split(".")
	if numbers.size() != 3:
		return {}
	for n in numbers:
		if n == "" or n.length() > 6 or not n.is_valid_int() or n[0] in ["-", "+"]:
			return {}
	return {"name": name, "version": version}

static func read() -> Dictionary:
	var path := ClientConfig.setting_dir().path_join(FILE)
	if not FileAccess.file_exists(path):
		return {}
	var raw := FileAccess.get_file_as_bytes(path)
	var found := parse(raw.get_string_from_utf8()) if raw.size() <= MAX_BYTES else {}
	if found.is_empty():
		print("SETTING: %s is not {\"name\", \"version\": \"x.y.z\"} -- ignored" % path)
	return found

## The login screen's bottom left line.
static func line() -> String:
	var r := read()
	return Locale.t("login.release", {
		"name": r.get("name", "TrueSRO"),
		"version": r.get("version", UpdateChecker.CLIENT_VERSION.trim_prefix("v"))})
