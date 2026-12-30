extends SceneTree
## Round 1298: text from right to left (RtlText, PmlText's lines, the edit's
## arrows, the marks in the Arabic texts).
## Run: godot --headless --path . --script res://scripts/ui/rtl_text_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _initialize() -> void:
	_run.call_deferred()

func _run() -> void:
	_check(RtlText.any("HP \u0645") and not RtlText.any("HP 12 \ud55c") and not RtlText.any(""), "any: a letter that runs from right to left")
	_check(RtlText.runs_rtl("12 (\u0645) HP") and not RtlText.runs_rtl("HP \u0645") and not RtlText.runs_rtl("12"), "runs_rtl: the first letter tells")
	_check(RtlText.runs_rtl(RtlText.marked("HP \u0645")) and RtlText.marked("HP") == "HP" and RtlText.marked("\u0645 HP") == "\u0645 HP",
		"marked: only a text that needs it")

	var m := "\u0645"
	_check(RtlText.of_table(">%s<" % m) == "<%s>" % m and RtlText.of_table("%s )%s(" % [m, m]) == "%s (%s)" % [m, m]
		and RtlText.of_table("%s (%s)" % [m, m]) == "%s (%s)" % [m, m] and RtlText.of_table("a) b (c") == "a) b (c",
		"of_table: brackets typed as they look are turned round, the others and other languages' stay")
	_check(RtlText.marked("%s /unstuck %s" % [m, m]) == "%s \u200e/unstuck %s" % [m, m] and RtlText.marked("%s a/b" % m) == "%s a/b" % m
		and RtlText.plain(RtlText.marked("HP %s /r" % m)) == "HP %s /r" % m, "marked: a command keeps its slash in front")

	# The lines of a text with pieces: the first piece ends at the right edge.
	var p := PmlText.new()
	root.add_child(p)
	p.setup(ThemeDB.fallback_font, 12, Color.WHITE)
	var plain := [{"text": "one ", "color": Color.WHITE, "style": 0}, {"text": "two", "color": Color.RED, "style": 0}]
	var lines := p.layout(plain, 400)
	_check(int(lines[0]["runs"][0]["x"]) == 0 and int(lines[0]["runs"][1]["x"]) > 0, "from left to right nothing changes")
	var first := "\u0645\u0631\u062d\u0628\u0627 "
	var items := [{"text": first, "color": Color.WHITE, "style": 0}, {"text": "one ", "color": Color.RED, "style": 0},
		{"text": "two", "color": Color.WHITE, "style": 0}, {"br": true}, {"text": "\u0645", "color": Color.WHITE, "style": 0}]
	lines = p.layout(items, 400)
	var a: Dictionary = lines[0]["runs"][0]
	var b: Dictionary = lines[0]["runs"][1]
	var c: Dictionary = lines[0]["runs"][2]
	_check(int(a["x"]) > int(c["x"]) and int(c["x"]) > int(b["x"]) and int(b["x"]) == 0,
		"the first piece is on the right, two others keep their order: %s %s %s" % [a["x"], b["x"], c["x"]])
	var wide := int(a["x"]) + int(p.text_width(first, 0))
	var short: Dictionary = lines[1]["runs"][0]
	_check(absi(int(short["x"]) + int(p.text_width("\u0645", 0)) - wide) <= 1, "a shorter line ends at the same right edge")
	var long := (first.repeat(12)).strip_edges()
	# Just room for three words: the blank after them does not count.
	var room := ceili(p.text_width(first.repeat(3).strip_edges(), 0))
	lines = p.layout([{"text": long, "color": Color.WHITE, "style": 0}], room)
	var fits := lines.size() > 1
	for line: Dictionary in lines:
		for r: Dictionary in line["runs"]:
			fits = fits and int(r["x"]) >= 0 and int(r["x"]) + p.text_width(str(r["text"]), 0) <= room + 0.01
	_check(fits, "a long one wraps between words within its width (%d lines)" % lines.size())
	lines = p.layout([{"text": first.repeat(3) + "S " + first, "color": Color.WHITE, "style": 0}], room)
	_check(lines.size() == 2 and str(lines[1]["runs"][0]["text"]).contains("S") and RtlText.runs_rtl(lines[1]["runs"][0]["text"]),
		"a line that wraps before another letter still runs right to left")
	var pml := MdToPml.convert("- `skip = [4]`: \u0645")
	_check(pml.contains(RtlText.LEFT_MARK + "skip = [4]" + RtlText.LEFT_MARK) and not MdToPml.convert("- `skip = [4]`: a").contains(RtlText.LEFT_MARK),
		"code in a help page keeps its order")
	p.queue_free()

	# The arrows of an edit follow the letters.
	var e := CifEdit.new()
	root.add_child(e)
	for t: Array in [["abc", 2], ["\u0645\u0631\u062d", 0]]:
		e.text = t[0]
		e.caret_column = 1
		var k := InputEventKey.new()
		k.keycode = KEY_RIGHT
		k.pressed = true
		e._key(k)
		_check(e.caret_column == int(t[1]), "the right arrow in '%s' goes to %d" % [t[0], e.caret_column])
	e.queue_free()

	# A window is not mirrored on a computer that runs from right to left.
	_check(int(ProjectSettings.get_setting("internationalization/rendering/root_node_layout_direction")) == 1 and not Control.new().is_layout_rtl(),
		"windows stay from left to right")

	# The Arabic texts carry the mark; a markup text does not.
	GameLanguage.set_for_test("ar")
	var mixed := 0
	for key: String in Locale.languages()["ar"]["texts"]:
		var s := str(Locale.languages()["ar"]["texts"][key])
		if RtlText.any(s) and not RtlText.runs_rtl(s):
			mixed += 1
			print("  not marked: ", key)
	_check(mixed == 0, "every Arabic text runs from right to left")
	var label := Label.new()
	label.autowrap_mode = TextServer.AUTOWRAP_WORD
	var single := Label.new()
	for l: Label in [label, single]:
		root.add_child(l)
		UiBuilder._watch_node(l)
	_check(label.horizontal_alignment == HORIZONTAL_ALIGNMENT_RIGHT and single.horizontal_alignment == HORIZONTAL_ALIGNMENT_LEFT,
		"a longer text's lines end at the right, a single label keeps its place")
	GameLanguage.set_for_test("en")
	label.queue_free()
	single.queue_free()
	print("rtl_text_test: %d failures" % _failures if _failures > 0 else "rtl_text_test: PASS")
	quit(1 if _failures > 0 else 0)
