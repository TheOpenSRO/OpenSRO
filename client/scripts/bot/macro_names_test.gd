extends SceneTree

## Round 1295: a macro profile's skill and monster names in the language of the
## game reach the library in English (MacroNames, BotBuiltin.in_english), and a
## skill picked in the Macro window is written by its English name.

const B := preload("res://scripts/bot/bot_builtin_test.gd")
const M := preload("res://scripts/bot/bot_macro_test.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	_failures += 0 if cond else 1

## A name table: rows of 16 fields, English at 8 and German at 15.
static func table(rows: Array) -> PackedByteArray:
	var text := ""
	for r in rows:
		var cols := PackedStringArray()
		cols.resize(16)
		cols.fill("0")
		cols[0] = "1"
		cols[1] = r[0]
		cols[8] = r[1]
		cols[15] = r[2]
		text += "\t".join(cols) + "\r\n"
	return PackedByteArray([0xFF, 0xFE]) + text.to_utf16_buffer()

func _initialize() -> void:
	GameLanguage.set_for_test("de")
	var skills := table([["SN_SKILL_A", "Strike Smash", "Schlag zu"], ["SN_SKILL_B", "Force", "Force"],
		["SN_SKILL_C", "Soul Art", "Seelenkunst"], ["SN_SKILL_D", "Spirit Art", "Seelenkunst"], ["SN_ITEM_A", "Sword", "Schwert"]])
	MacroNames.add(skills, MacroNames.SKILL, MacroNames.skills)
	MacroNames.add(table([["SN_MOB_A", "Old Wolf", "Alter Wolf"], ["SN_NPC_A", "Smith", "Schmied"]]), MacroNames.MONSTER, MacroNames.monsters)
	MacroNames._language = "de"
	_check(MacroNames.skills.keys() == ["schlag zu", "seelenkunst"] and MacroNames.monsters.keys() == ["alter wolf"],
		"only the skills and monsters whose names differ (%s, %s)" % [MacroNames.skills, MacroNames.monsters])
	_check(MacroNames.same_skill("Schlag zu", "strike smash") and MacroNames.same_skill("Force", "force") and not MacroNames.same_skill("Schlag zu", "Force"),
		"one skill in two languages")

	var written := {"hunt": {"monsters": "Mangyang, alter Wolf", "skip": ["Alter Wolf"], "prefer": ["Old Wolf"],
		"skills": [{"name": "Schlag zu", "reuse_seconds": 4}, {"id": 41}, {"name": "Seelenkunst"}]},
		"buffs": {"skills": ["Schlag zu", 113, "Force"]}, "loot": {"gold_only": true}}
	var want := {"hunt": {"monsters": "Mangyang, Old Wolf", "skip": ["Old Wolf"], "prefer": ["Old Wolf"],
		"skills": [{"name": "Strike Smash", "reuse_seconds": 4}, {"id": 41}, {"name": "Soul Art"}, {"name": "Spirit Art"}]},
		"buffs": {"skills": ["Strike Smash", 113, "Force"]}, "loot": {"gold_only": true}}
	var b := BotBuiltin.new()
	var lib := M.MacroBot.new()
	b.make_bot = func() -> Object: return lib
	var text := JSON.stringify(written)
	_check(JSON.parse_string(b.in_english(text)) == JSON.parse_string(JSON.stringify(want)), "what the library gets (%s)" % b.in_english(text))
	_check(b.in_english(JSON.stringify(want)) == JSON.stringify(want), "English names stay, and so does the text")
	_check(b.in_english("no toml [") == "no toml [", "what cannot be read goes on as it is")
	GameLanguage.set_for_test("en")
	_check(b.in_english(text) == text, "in English nothing is touched")
	GameLanguage.set_for_test("de")

	var page := MacroSkills.new()
	page.known = [{"id": 7, "ids": PackedInt64Array([5, 7]), "name": "Schlag zu"}, {"id": 9, "ids": PackedInt64Array([9]), "name": "Seelenkunst"}]
	_check(page._known_of({"name": "Strike Smash"}).get("id") == 7 and page._known_of("Schlag zu").get("id") == 7 and page._known_of("Force").is_empty(),
		"the page finds an acquired skill by either name")
	_check(MacroSkills.written_name("Schlag zu") == "Strike Smash" and MacroSkills.written_name("Seelenkunst") == "Seelenkunst",
		"a picked skill is written in English, a shared name as it is")

	# Two skills of one name: each is written and found by its own English one.
	var own := MacroNames.shared_names(skills)
	_check(own == {"SN_SKILL_C": "Soul Art", "SN_SKILL_D": "Spirit Art"}, "the skills that share a name: %s" % own)
	page.known = [{"id": 9, "ids": PackedInt64Array([9]), "name": "Seelenkunst", "english": "Soul Art"},
		{"id": 11, "ids": PackedInt64Array([11]), "name": "Seelenkunst", "english": "Spirit Art"}]
	_check(MacroSkills.written_name("Seelenkunst", "Spirit Art") == "Spirit Art" and page._known_of("spirit art").get("id") == 11
		and page._known_of({"name": "Soul Art"}).get("id") == 9 and page._known_of("Seelenkunst").get("id") == 9,
		"a picked skill of a shared name is that one alone")

	MacroNames.read(null)
	_check(not MacroNames.skills.is_empty(), "without an archive what was read stays")
	GameLanguage.set_for_test("en")
	MacroNames.read(null)
	_check(MacroNames.skills.is_empty() and MacroNames.monsters.is_empty(), "back in English there is nothing to translate")
	b.free()
	if page is Object and not page is RefCounted:
		page.free()
	print("macro_names_test: %s" % ("ALL PASS" if _failures == 0 else "%d FAILED" % _failures))
	quit(1 if _failures > 0 else 0)
