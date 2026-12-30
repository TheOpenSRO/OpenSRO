extends SceneTree

## Round 1272: the language the game's texts are read in (GameLanguage,
## UiTextTable) and the login screen's choice of it. The rows are synthetic,
## in the 16-field shape the archive's tables have.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## A row with `words` by language column.
static func row(key: String, words: Dictionary, width: int = 16) -> String:
	var cols := PackedStringArray()
	for i in width:
		cols.append("0")
	cols[0] = "1"
	cols[1] = key
	for c in words:
		cols[c] = words[c]
	return "\t".join(cols)

static func table(rows: Array) -> PackedByteArray:
	return ("\r\n".join(PackedStringArray(rows)) + "\r\n").to_utf16_buffer()

func _initialize() -> void:
	var full := {2: "저장", 8: "Save", 12: "Kaydet", 13: "Guardar", 14: "حفظ", 15: "Speichern"}
	var data := table([
		row("K_ALL", full),
		row("K_PART", {2: "부분", 8: "Only English"}),
		row("K_LOST", {2: "?? ??? ??", 8: "Readable"}),
		row("K_BLANK", {8: "Blank there", 12: "  ", 15: ""}),
		row("K_OLD", {8: "Old row", 15: "Other"}, 19),
		row("K_FILLED", {8: "%d of %s", 12: "%s: %d", 13: "%d de %s", 15: "Nichts"}),
		row("K_HWAN", {8: "Hwan mode", 15: "Hwan Modus"}),
		row(GameLanguage.TITLE_KEY, {2: "언어 선택", 8: "Select Language", 12: "Dil seçimi", 13: "Seleccionar idioma", 14: "اختر اللغة", 15: "Sprache wählen"})])
	var want := {
		"en": ["Save", "Select Language"], "de": ["Speichern", "Sprache wählen"],
		"es": ["Guardar", "Seleccionar idioma"], "tr": ["Kaydet", "Dil seçimi"],
		"ko": ["저장", "언어 선택"], "ar": ["حفظ", "اختر اللغة"]}
	for c in want:
		GameLanguage.set_for_test(c)
		var t := UiTextTable.parse(data)
		_check(t.get_text("K_ALL") == want[c][0], "%s: its own word (%s)" % [c, t.get_text("K_ALL")])
		_check(t.get_text(GameLanguage.TITLE_KEY) == want[c][1], "%s: the window's title" % c)
		_check(t.get_text("K_PART") == ("부분" if c == "ko" else "Only English") and t.get_text("K_BLANK") == "Blank there",
			"%s: a text it lacks is the English one" % c)
		_check(t.get_text("K_LOST") == "Readable", "%s: a text whose letters are lost is the English one" % c)
		_check(t.get_text("K_OLD") == "Old row", "%s: a row without the languages reads as before" % c)
		_check(t.get_text("K_FILLED") == ("%d de %s" if c == "es" else "%d of %s"), "%s: only a text with the English one's placeholders (%s)" % [c, t.get_text("K_FILLED").c_escape()])
		_check(t.get_text("K_HWAN").begins_with("Berserk"), "%s: Berserk (%s)" % [c, t.get_text("K_HWAN")])
	_check(GameLanguage.offered(data) == PackedStringArray(["en", "ar", "de", "es", "ko", "tr"]), "all six are offered: %s" % [GameLanguage.offered(data)])
	_check(GameLanguage.offered(table([row(GameLanguage.TITLE_KEY, {8: "Select Language", 15: "Sprache wählen"})])) == PackedStringArray(["en", "de"]),
		"a language without texts is not offered")
	_check(GameLanguage.offered(table([row(GameLanguage.TITLE_KEY, {8: "Select Language", 15: "Sprache wählen"}, 19)])) == PackedStringArray(["en"])
		and GameLanguage.offered(table([row("K_ALL", full)])) == PackedStringArray(["en"]) and GameLanguage.offered(PackedByteArray()) == PackedStringArray(["en"]),
		"another archive offers English alone")
	_check(GameLanguage.known("xx") == "en" and GameLanguage.known("de") == "de", "an unknown code is English")

	_check(UiTextTable._placeholders("%d of %02d, 5% off, 100%% %s%lu %") == "ddsd" and UiTextTable._placeholders("%%d % d %S 50%iger") == "", "placeholders are read")

	# Both readers agree (the native one when it is there).
	GameLanguage.set_for_test("de")
	var native := NativeAssets.table_rows("ui_text_rows", [data, GameLanguage.column()])
	if native.is_empty():
		print("no native reader here")
	else:
		var values: PackedStringArray = native["values"]
		var here := UiTextTable.parse(data)
		var want_rows := {"K_ALL": "Speichern", "K_PART": "Only English", "K_LOST": "Readable", "K_BLANK": "Blank there", "K_OLD": "Old row"}
		var same := values.size() == here._strings.size()
		for key: String in want_rows:
			var at := (native["keys"] as PackedStringArray).find(key)
			same = same and at >= 0 and values[at] == want_rows[key]
		_check(same, "the native reader reads the same: %s" % [values])

	# The window: a click on a language takes it, and closes.
	var w := LanguageWindow.new()
	root.add_child(w)
	var got: Array = []
	w.chosen.connect(func(c: String) -> void: got.append(c))
	w.closed.connect(func() -> void: got.append("closed"))
	w.open(null, null, UiTextTable.parse(data), PackedStringArray(["en", "de", "es", "tr"]), "de", Vector2(400, 300))
	_check(w.rows.size() == 4 and w.rows[1].in_use and not w.rows[0].in_use, "four rows, the one in use marked")
	_check((w.window.get_node("Title") as Label).text == "Sprache wählen", "its title in the language in use")
	var last := w.rows[3]
	_check(last.position.y + last.size.y <= LanguageWindow.FIELD.end.y, "the rows stay in the field")
	var click := InputEventMouseButton.new()
	click.button_index = MOUSE_BUTTON_LEFT
	click.pressed = true
	last._gui_input(click)
	last._gui_input(click)
	_check(got == ["closed", "tr"], "a click takes the language once: %s" % [got])
	var b := LanguageButton.new()
	root.add_child(b)
	b.show_language("tr")
	_check(b.caption.text == "Türkçe", "the button names the language in use")
	b.queue_free()
	GameLanguage.set_for_test("es")
	GameLanguage.keep_to(PackedStringArray(["en", "de"]))
	_check(GameLanguage.code() == "en", "a saved language the archive lacks falls back to English")
	GameLanguage.set_for_test("en")
	print("game_language_test: %d failures" % _failures if _failures > 0 else "game_language_test: PASS")
	quit(1 if _failures > 0 else 0)
