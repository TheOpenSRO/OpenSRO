extends RefCounted
class_name Locale

## The client's own texts by name, in the language in use (GameLanguage), and
## the texts of the game that are replaced (round 1276, OURS). One file for each
## language in res://locale; the README there tells what is in them.

const DIR := "res://locale/"

## Language code -> {"name", "column", "texts", "game_texts", "server_texts",
## "patterns"}; never changed once read.
static var _languages := {}
static var _lock := Mutex.new()

static func languages() -> Dictionary:
	_lock.lock()
	if _languages.is_empty():
		_languages = _read_all(DIR)
	var all := _languages
	_lock.unlock()
	return all

static func _read_all(dir: String) -> Dictionary:
	var out := {}
	var files := DirAccess.get_files_at(dir)
	files.sort()
	for f in files:
		if f.get_extension() == "json":
			var language := parse(FileAccess.get_file_as_string(dir + f))
			if language.is_empty():
				push_warning("Locale: %s cannot be read" % f)
			else:
				out[f.get_basename()] = language
	return out

## One file's language; {} when it is not one.
static func parse(json: String) -> Dictionary:
	var reader := JSON.new()
	var data: Variant = reader.data if reader.parse(json) == OK else null
	if not data is Dictionary or not data.get("language") is Dictionary or not data.get("texts") is Dictionary:
		return {}
	var about: Dictionary = data["language"]
	if RtlText.any(str(about.get("name", ""))):
		for part in ["texts", "server_texts"]:
			var texts: Dictionary = data.get(part, {})
			for key in texts:
				texts[key] = RtlText.marked(str(texts[key]))
	return {"name": str(about.get("name", "")), "column": int(about.get("game_text_column", 0)),
		"texts": data["texts"], "game_texts": data.get("game_texts", {}),
		"server_texts": data.get("server_texts", {}), "patterns": _patterns(data.get("server_texts", {}))}

## The server's sentences with a {word} in them: [RegEx, the translation].
static func _patterns(sentences: Dictionary) -> Array:
	var word := RegEx.create_from_string("\\\\\\{(\\w+)\\\\\\}")
	var special := RegEx.create_from_string("([.*+?^${}()|\\[\\]\\\\])")
	var out := []
	for english: String in sentences:
		if english.contains("{"):
			var pattern := word.sub(special.sub(english, "\\$1", true), "(?<$1>.+)", true)
			out.append([RegEx.create_from_string("^" + pattern + "$"), str(sentences[english])])
	return out

## A sentence the server sent (it writes English), in the language in use;
## as it came when the language has none for it.
static func server(sentence: String) -> String:
	var language: Dictionary = languages().get(GameLanguage.code(), {})
	var known: Dictionary = language.get("server_texts", {})
	if known.is_empty() or sentence == "":
		return sentence
	if known.has(sentence):
		return str(known[sentence])
	for pattern: Array in language.get("patterns", []):
		var found := (pattern[0] as RegEx).search(sentence)
		if found != null:
			var words := {}
			for w: String in found.names:
				words[w] = found.get_string(w)
			return str(pattern[1]).format(words)
	return sentence

## The text named `key`, with each {word} of `vars` filled in; {reason} is
## the server's sentence where it is one.
static func t(key: String, vars: Dictionary = {}) -> String:
	var all := languages()
	for code in [GameLanguage.code(), GameLanguage.ENGLISH]:
		var text: Variant = (all.get(code, {}) as Dictionary).get("texts", {}).get(key)
		if text is String and text != "":
			if vars.has("reason"):
				vars = vars.merged({"reason": server(str(vars["reason"]))}, true)
			return text if vars.is_empty() else (text as String).format(vars)
	return key

## The game's texts that are replaced in the language in use, by their keys.
static func game_texts() -> Dictionary:
	return (languages().get(GameLanguage.code(), {}) as Dictionary).get("game_texts", {})

static func set_for_test(all: Dictionary) -> void:
	_lock.lock()
	_languages = all
	_lock.unlock()
