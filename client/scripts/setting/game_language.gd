extends RefCounted
class_name GameLanguage

## The language the game's texts are shown in (round 1272). The texts are the
## player's own archive's: its text tables carry a column for each language.
## MEASURED: rows of 16 fields, English at 8, Turkish 12, Spanish 13, Arabic
## 14, German 15; a text a language lacks is shown in English. An archive with
## other rows is read as before, in English, and offers no choice.
##
## OURS: which languages are offered. Arabic waits for windows that run from
## right to left, Korean for a face with its letters.

const KEY := "language" # in ClientSettings' [ui]
const ENGLISH := "en"
## The width of a row that has the languages' columns.
const ROW_WIDTH := 16
const COLUMNS := {"en": 8, "de": 15, "es": 13, "tr": 12}
## Each in its own language, as they are listed.
const NAMES := {"en": "English", "de": "Deutsch", "es": "Espa\u00f1ol", "tr": "T\u00fcrk\u00e7e"}
## The language window's title in the archive: its row also tells whether an
## archive has the languages.
const TITLE_KEY := "UILM_TEXT_MANY_LANGUAGES_SUPPORT"

static var _code := ""

## The language in use: the saved one, OPENSRO_LANGUAGE (QA) before it.
static func code() -> String:
	if _code == "":
		var env := OS.get_environment("OPENSRO_LANGUAGE")
		_code = known(env if env != "" else str(ClientSettings.get_value(ClientSettings.SECTION_UI, KEY, ENGLISH)))
	return _code

static func known(c: String) -> String:
	return c if COLUMNS.has(c) else ENGLISH

## The column the text tables are read by. English keeps the reader's own rule
## (UiTextTable._pick_language_column), which other archives need.
static func column() -> int:
	var c := code()
	return UiTextTable.COL_ENGLISH if c == ENGLISH else int(COLUMNS[c])

## The languages `data`, a textuisystem table, has: always English first.
static func offered(data: PackedByteArray) -> PackedStringArray:
	var out := PackedStringArray([ENGLISH])
	var text := TextDecode.utf16(data)
	var at := text.find("\t" + TITLE_KEY + "\t")
	if at < 0:
		return out
	var start := text.rfind("\n", at) + 1
	var end := text.find("\n", at)
	var cols := text.substr(start, (end if end >= 0 else text.length()) - start).split("\t")
	if cols.size() != ROW_WIDTH:
		return out
	for c in COLUMNS:
		if c != ENGLISH and UiTextTable._is_usable(cols[COLUMNS[c]]):
			out.append(c)
	return out

## Changes the language and saves it. The caller drops what was read in the old
## one first (Login._on_language_chosen).
static func choose(c: String) -> void:
	c = known(c)
	if c == code():
		return
	_code = c
	ClientSettings.set_value(ClientSettings.SECTION_UI, KEY, c)
	print("LANGUAGE: %s" % c)

## Falls back to English, unsaved, when the archive lacks the saved language.
static func keep_to(languages: PackedStringArray) -> void:
	if not languages.has(code()):
		_code = ENGLISH

## Sets the language without saving it (tests).
static func set_for_test(c: String) -> void:
	_code = c
