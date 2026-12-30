extends RefCounted
class_name MacroNames

## The macro and the language of the game (round 1295, OURS). The bot's library
## knows a skill and a monster by its English name alone; the player sees, picks
## and types the one of the language in use. A profile may hold either: what is
## handed to the library has the English ones, what is saved stays as written.

## As HudPanels has it, whose script needs the whole client.
const SKILL_TABLE := "server_dep\\silkroad\\textdata\\textdata_equip&skill.txt"
const SKILL := "SN_SKILL_"
const MONSTER := "SN_MOB_"

## A name in the language in use, in small letters -> its English names (several
## where two skills share one name), only where they differ.
static var skills := {}
static var monsters := {}
## The key of a skill whose name another shares -> its own English name (round
## 1298: 21 pairs in Arabic).
static var shared := {}
static var _language := GameLanguage.ENGLISH

## Reads the names of the language in use from `archive`, once for a language.
static func read(archive) -> void:
	var code := GameLanguage.code()
	if code == _language or (archive == null and code != GameLanguage.ENGLISH):
		return
	_language = code
	skills = {}
	monsters = {}
	shared = {}
	if code == GameLanguage.ENGLISH:
		return
	var t0 := Time.get_ticks_usec()
	var entry = ObjectLoader.find_file(archive, SKILL_TABLE)
	if entry != null:
		var table: PackedByteArray = archive.read_file(entry)
		add(table, SKILL, skills)
		shared = shared_names(table)
	for path in ItemTableReader.object_name_paths(archive):
		entry = ObjectLoader.find_file(archive, path)
		if entry != null:
			add(archive.read_file(entry), MONSTER, monsters)
	print("MacroNames: %s: %d skill and %d monster names differ from the English (%.0f ms)" % [
		code, skills.size(), monsters.size(), (Time.get_ticks_usec() - t0) / 1000.0])

## Adds a name table's rows whose key begins with `prefix` to `into`.
static func add(table: PackedByteArray, prefix: String, into: Dictionary) -> void:
	var shown := UiTextTable.parse(table)._strings
	var english := UiTextTable.parse(table, UiTextTable.COL_ENGLISH)._strings
	for key: String in shown:
		# A skill's own name, not its descriptions.
		if not key.begins_with(prefix) or key.contains("_TT_") or key.contains("_STUDY") or key.ends_with("_DESC"):
			continue
		var here := RtlText.plain(str(shown[key])).strip_edges().to_lower()
		var there := str(english.get(key, "")).strip_edges()
		if here == "" or there == "" or here == there.to_lower():
			continue
		var names: PackedStringArray = into.get(here, PackedStringArray())
		if not names.has(there):
			names.append(there)
			into[here] = names

## The own English names of the skills that share theirs with another.
static func shared_names(table: PackedByteArray) -> Dictionary:
	var out := {}
	var shown := UiTextTable.parse(table)._strings
	var own := UiTextTable.parse(table, UiTextTable.COL_ENGLISH)._strings
	for key: String in shown:
		if key.begins_with(SKILL) and own.has(key) and english(str(shown[key]), skills).size() > 1:
			out[key] = str(own[key]).strip_edges()
	return out

## The English names of `name`; itself where the languages do not differ.
static func english(name: String, of: Dictionary) -> PackedStringArray:
	name = RtlText.plain(name)
	return of.get(name.strip_edges().to_lower(), PackedStringArray([name]))

## Whether two names are one skill's, each in the language in use or in English.
static func same_skill(a: String, b: String) -> bool:
	if a.to_lower() == b.to_lower():
		return true
	for x in english(a, skills):
		for y in english(b, skills):
			if x.to_lower() == y.to_lower():
				return true
	return false

## Puts the English names into a profile's keys ({table: {key: value}});
## whether any changed.
static func to_english(fields: Dictionary) -> bool:
	var before := fields.hash()
	var hunt: Variant = fields.get("hunt")
	if hunt is Dictionary:
		if hunt.get("monsters") is String:
			hunt["monsters"] = ", ".join(_names(str(hunt["monsters"]).split(",", false), monsters))
		for key in ["skip", "prefer"]:
			if hunt.get(key) is Array:
				hunt[key] = _names(hunt[key], monsters)
		if hunt.get("skills") is Array:
			hunt["skills"] = _names(hunt["skills"], skills)
	var buffs: Variant = fields.get("buffs")
	if buffs is Dictionary and buffs.get("skills") is Array:
		buffs["skills"] = _names(buffs["skills"], skills)
	return fields.hash() != before

## A list of names, of tables with a "name", and of ids, which stay.
static func _names(list: Variant, of: Dictionary) -> Array:
	var out := []
	for entry: Variant in list:
		var name: Variant = entry.get("name") if entry is Dictionary else entry
		if not name is String:
			out.append(entry)
			continue
		for one in english(str(name).strip_edges(), of):
			if entry is Dictionary:
				var copy: Dictionary = entry.duplicate()
				copy["name"] = one
				out.append(copy)
			else:
				out.append(one)
	return out
