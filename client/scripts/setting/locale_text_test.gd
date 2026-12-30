extends SceneTree

## Round 1276: the client's own texts (Locale): the files hold the same names and
## {words}, the code asks for none they lack, and a file can bring a language or
## replace a text of the game.

const LanguageTest := preload("res://scripts/setting/game_language_test.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

static func words(text: String) -> PackedStringArray:
	var out := PackedStringArray()
	for m in RegEx.create_from_string("\\{(\\w+)\\}").search_all(text):
		out.append(m.get_string(1))
	out.sort()
	return out

static func scripts(dir: String, out: PackedStringArray) -> PackedStringArray:
	for f in DirAccess.get_files_at(dir):
		if f.ends_with(".gd") and not f.ends_with("_test.gd"):
			out.append(dir + "/" + f)
	for d in DirAccess.get_directories_at(dir):
		scripts(dir + "/" + d, out)
	return out

func _initialize() -> void:
	var all := Locale.languages()
	_check(all.has("en") and all.has("de") and all.has("es") and all.has("tr") and all.has("ko") and all.has("ar"), "the languages: %s" % [all.keys()])
	var en: Dictionary = all["en"]["texts"]
	for code in all:
		var texts: Dictionary = all[code]["texts"]
		var bad := PackedStringArray()
		for key in en:
			if str(texts.get(key, "")) == "":
				bad.append("%s is missing" % key)
			elif words(texts[key]) != words(en[key]) or str(texts[key]).count("\n") != str(en[key]).count("\n"):
				bad.append("%s has other {words} or lines" % key)
		for key in texts:
			if not en.has(key):
				bad.append("%s is not in en.json" % key)
		_check(bad.is_empty() and str(all[code]["name"]) != "", "%s: %d texts %s" % [code, texts.size(), bad])
		# A name written twice in a file: the parser would keep the last, unsaid.
		var raw := FileAccess.get_file_as_string(Locale.DIR + code + ".json")
		_check(RegEx.create_from_string("(?m)^\\t\\t\"").search_all(raw).size() == texts.size() + (all[code]["game_texts"] as Dictionary).size() + (all[code]["server_texts"] as Dictionary).size() + 1 + int(raw.contains("game_text_column")),
			"%s: no name twice" % code)

	# The server's sentences: the same ones in every language but English.
	var sentences: Dictionary = all["de"]["server_texts"]
	for code in all:
		var own: Dictionary = all[code]["server_texts"]
		var odd := PackedStringArray()
		for english in sentences if code != "en" else {}:
			if str(own.get(english, "")) == "" or words(own[english]) != words(english):
				odd.append(english)
		_check(odd.is_empty() and own.size() == (0 if code == "en" else sentences.size()), "%s: %d sentences of the server %s" % [code, own.size(), odd])
	GameLanguage.set_for_test("de")
	_check(Locale.server("you are dead") == "du bist tot" and Locale.server("That item has no model of degree 7.") == "Dieser Gegenstand hat kein Modell vom Grad 7."
		and Locale.server("something else") == "something else", "a sentence of the server, one with a word in it, one unknown")
	_check(Locale.t("shop.could_not_sell", {"reason": "sale failed"}) == "Verkauf nicht m\u00f6glich: Verkauf fehlgeschlagen", "a reason inside a text")
	GameLanguage.set_for_test("en")
	_check(Locale.server("you are dead") == "you are dead", "English is as the server wrote it")

	# The code: every name it asks for is there, and none is left unused.
	var asked := {}
	var source := ""
	for path in scripts("res://scripts", PackedStringArray()):
		var text := FileAccess.get_file_as_string(path)
		source += text
		for m in RegEx.create_from_string("Locale\\.t\\(\"([^\"]+)\"").search_all(text):
			asked[m.get_string(1)] = path
	var lost := PackedStringArray()
	for key in asked:
		if not en.has(key) and not (str(asked[key]).ends_with("locale_text.gd")):
			lost.append("%s (%s)" % [key, asked[key]])
	_check(lost.is_empty(), "every text the code names is there %s" % [lost])
	var idle := PackedStringArray()
	for key in en:
		if not source.contains("\"%s\"" % key):
			idle.append(key)
	_check(idle.is_empty(), "no text is unused %s" % [idle])

	# A constant that holds a name is shown through the lookup, in other scripts too.
	var held := {} # as written there -> [file or "", RegEx]
	var texts_of := {}
	for path in scripts("res://scripts", PackedStringArray()):
		texts_of[path] = FileAccess.get_file_as_string(path)
		var owner := RegEx.create_from_string("(?m)^class_name (\\w+)").search(texts_of[path])
		for m in RegEx.create_from_string("(?m)^const (\\w+) := \"([a-z_]+\\.[a-z_0-9]+)\"").search_all(texts_of[path]):
			if en.has(m.get_string(2)):
				held[path + m.get_string(1)] = [path, RegEx.create_from_string("(?<![\\w.])%s\\b" % m.get_string(1))]
				if owner != null:
					held[owner.get_string(1) + "." + m.get_string(1)] = ["", null]
	var plain := PackedStringArray()
	for path: String in texts_of:
		var mine := held.values().filter(func(h: Array) -> bool: return h[0] == path)
		for line: String in texts_of[path].split("\n"):
			if line.contains("Locale.t(") or line.strip_edges().begins_with("#") or line.begins_with("const "):
				continue
			for name: String in held:
				if not name.begins_with("res:") and line.contains(name):
					plain.append("%s: %s" % [path, line.strip_edges()])
			for h: Array in mine:
				if (h[1] as RegEx).search(line) != null:
					plain.append("%s: %s" % [path, line.strip_edges()])
	_check(held.size() > 40 and plain.is_empty(), "no name is shown for its text (%d constants) %s" % [held.size(), plain])

	# The lookup.
	var real := all
	Locale.set_for_test({
		"en": {"name": "English", "column": 8, "texts": {"a": "{n} of {what}", "b": "Only English"}, "game_texts": {}},
		"de": {"name": "Deutsch", "column": 15, "texts": {"a": "{what}: {n}", "b": ""}, "game_texts": {"K_ALL": "Sichern"}},
		"fr": {"name": "Fran\u00e7ais", "column": 0, "texts": {}, "game_texts": {"K_ALL": "Enregistrer"}}})
	GameLanguage.set_for_test("de")
	_check(Locale.t("a", {"n": 3, "what": "PIN"}) == "PIN: 3" and Locale.t("b") == "Only English" and Locale.t("c") == "c",
		"a text, one the language lacks, one nobody has")
	var data: PackedByteArray = LanguageTest.table([LanguageTest.row("K_ALL", {8: "Save", 15: "Speichern"}), LanguageTest.row("K_TWO", {8: "Two", 15: "Zwei"}),
		LanguageTest.row(GameLanguage.TITLE_KEY, {8: "Select Language", 15: "Sprache"})])
	var de := UiTextTable.parse(data)
	_check(de.get_text("K_ALL") == "Sichern" and de.get_text("K_TWO") == "Zwei", "a text of the game is replaced, the others stay")
	_check(GameLanguage.offered(data) == PackedStringArray(["en", "de", "fr"]), "a language of its own file is offered: %s" % [GameLanguage.offered(data)])
	GameLanguage.set_for_test("fr")
	var fr := UiTextTable.parse(data)
	_check(fr.get_text("K_ALL") == "Enregistrer" and fr.get_text("K_TWO") == "Two" and Locale.t("b") == "Only English", "the rest of it is English")
	Locale.set_for_test(real)
	GameLanguage.set_for_test("en")
	_check(Locale.parse("{").is_empty() and Locale.parse("[1]").is_empty(), "a broken file is none")
	print("locale_text_test: %d failures" % _failures if _failures > 0 else "locale_text_test: PASS")
	quit(1 if _failures > 0 else 0)
