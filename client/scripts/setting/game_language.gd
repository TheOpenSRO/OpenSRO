extends RefCounted
class_name GameLanguage

## The language the game's texts are shown in (round 1272). The texts are the
## player's own archive's: its text tables carry a column for each language.
## MEASURED: rows of 16 fields, English at 8, Turkish 12, Spanish 13, Arabic
## 14, German 15; a text a language lacks is shown in English. An archive with
## other rows is read as before, in English, and offers no choice.
##
## The languages, their names and columns are those of the files in res://locale
## (Locale). OURS: which ones there are. Korean (round 1297) is the column at 2.
## Arabic (round 1298) runs from right to left: RtlText.

const KEY := "language" # in ClientSettings' [ui]
const ENGLISH := "en"
## The width of a row that has the languages' columns.
const ROW_WIDTH := 16
## The language window's title in the archive: its row also tells whether an
## archive has the languages.
const TITLE_KEY := "UILM_TEXT_MANY_LANGUAGES_SUPPORT"

static var _code := ""

## The language in use: the saved one, TRUESRO_LANGUAGE (QA) before it.
static func code() -> String:
	if _code == "":
		var env := OS.get_environment("TRUESRO_LANGUAGE")
		_code = known(env if env != "" else str(ClientSettings.get_value(ClientSettings.SECTION_UI, KEY, ENGLISH)))
	return _code

static func known(c: String) -> String:
	return c if Locale.languages().has(c) else ENGLISH

## A language's name in its own words.
static func name_of(c: String) -> String:
	return str((Locale.languages().get(c, {}) as Dictionary).get("name", c))

## The text tables' column of language `c`; 0 when they have none.
static func column_of(c: String) -> int:
	return int((Locale.languages().get(c, {}) as Dictionary).get("column", 0))

## The column the text tables are read by. English keeps the reader's own rule
## (UiTextTable._pick_language_column), which other archives need.
static func column() -> int:
	var c := code()
	var col := column_of(c)
	return UiTextTable.COL_ENGLISH if c == ENGLISH or col <= 0 or col >= ROW_WIDTH else col

## The languages `data`, a textuisystem table, has: always English first. One
## without a column of its own needs only its file, and is offered beside them.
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
	for c in Locale.languages():
		var col := column_of(c)
		if c != ENGLISH and (col <= 0 or (col < ROW_WIDTH and UiTextTable._is_usable(cols[col]))):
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
	LauncherOptions.tell()
	print("LANGUAGE: %s" % c)

## Falls back to English, unsaved, when the archive lacks the saved language.
static func keep_to(languages: PackedStringArray) -> void:
	if not languages.has(code()):
		_code = ENGLISH

## Sets the language without saving it (tests).
static func set_for_test(c: String) -> void:
	_code = c
