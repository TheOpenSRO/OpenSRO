extends SceneTree

## Round 1295: the Help window's pages in the language of the game. A page is
## read as <name>.<code>.md where there is one, else in English; and every
## translated page has what the English one has: its headings, table rows, list
## items and code (commands, keys of a profile, file names).
##   godot4 --headless --path client --script res://scripts/ui/help_pages_test.gd

const PAGES := ["HELP_PLAYING", "HELP_BOT"]
const LANGUAGES := ["ar", "de", "es", "ko", "tr"]

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	_failures += 0 if cond else 1

## The counts of a page's parts, and its code but the example sentences.
static func shape(text: String) -> Dictionary:
	var out := {"headings": 0, "rows": 0, "items": 0, "fences": 0, "code": {}}
	var fenced := false
	var body := PackedStringArray()
	for line in text.split("\n"):
		if line.begins_with("```"):
			fenced = not fenced
			out["fences"] += 1
		elif fenced:
			out["code"][line] = true
		else:
			body.append(line)
			if line.begins_with("#"):
				out["headings"] += 1
			elif line.begins_with("|"):
				out["rows"] += 1
			elif line.begins_with("- "):
				out["items"] += 1
	var parts := " ".join(body).split("`")
	for i in range(1, parts.size(), 2):
		var code := parts[i]
		# "hello", the example word, and "<last whisperer>" are translated.
		if not code.contains("hello") and not code.contains("<last"):
			out["code"][code] = true
	return out

func _initialize() -> void:
	for page: String in PAGES:
		var english := shape(FileAccess.get_file_as_string("res://docs/%s.md" % page))
		_check(english["headings"] > 5 and english["code"].size() > 20, "%s: the English page is read (%d headings, %d code)" % [page, english["headings"], english["code"].size()])
		for code: String in LANGUAGES:
			GameLanguage.set_for_test(code)
			var path := HelpWindow.page_path("res://docs/%s.md" % page)
			_check(path == "res://docs/%s.%s.md" % [page, code], "%s in %s: %s" % [page, code, path])
			var text := FileAccess.get_file_as_string(path)
			var here := shape(text)
			for part in ["headings", "rows", "items", "fences"]:
				_check(here[part] == english[part], "%s in %s: %d %s of %d" % [page, code, here[part], part, english[part]])
			var missing: Array = english["code"].keys().filter(func(c: String) -> bool: return not here["code"].has(c))
			_check(missing.is_empty(), "%s in %s: no code is missing %s" % [page, code, missing])
			_check(text.count("**") % 2 == 0 and text.count("`") % 2 == 0, "%s in %s: bold and code close" % [page, code])
	GameLanguage.set_for_test("de")
	_check(HelpWindow.page_path("res://docs/RELEASE_NOTES.md") == "res://docs/RELEASE_NOTES.md", "a page without a translation is the English one")
	GameLanguage.set_for_test("en")
	_check(HelpWindow.page_path("res://docs/HELP_BOT.md") == "res://docs/HELP_BOT.md", "in English the page itself")
	print("help_pages_test: %s" % ("ALL PASS" if _failures == 0 else "%d FAILED" % _failures))
	quit(1 if _failures > 0 else 0)
