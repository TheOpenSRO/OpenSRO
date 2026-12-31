extends SceneTree
## Round 1316: an emoji is drawn by the font the client brings along, whatever
## the machine has.

var _fails := 0

func _initialize() -> void:
	_run.call_deferred()

func _check(ok: bool, what: String) -> void:
	print(("ok  " if ok else "FAIL ") + what)
	if not ok:
		_fails += 1

## The fonts of the glyphs of `s`, and how many there are.
func _drawn(font: Font, s: String) -> Array:
	var ts := TextServerManager.get_primary_interface()
	var line := TextLine.new()
	line.add_string(s, font, 12)
	var out := []
	for g: Dictionary in ts.shaped_text_get_glyphs(line.get_rid()):
		var rid: RID = g["font_rid"]
		out.append(ts.font_get_name(rid) if rid.is_valid() else "box")
	return out

func _run() -> void:
	var emoji := UiBuilder.emoji_font()
	_check(emoji != null and emoji.has_char(0x1FAEA), "the client has its emoji font, U+1FAEA in it")
	var font := UiBuilder.new().use_font_data((ThemeDB.fallback_font as FontFile).data)
	_check(font != null and font.fallbacks.size() == 1, "a face of the UI turns to it")
	if emoji == null or font == null:
		quit(1)
		return
	font.allow_system_fallback = false
	var name := emoji.get_font_name()
	for s: String in ["\U01FAEA", "\U01F600", "\U01F468\u200D\U01F469\u200D\U01F467", "\U01F44D\U01F3FD", "\U01F1E9\U01F1EA", "\u2764\uFE0F\u200D\U01F525"]:
		_check(_drawn(font, s) == [name], "%s is one picture (%s)" % [s, _drawn(font, s)])
	_check(not name in _drawn(font, "Dora: 12# (c) *"), "digits and letters stay the face's own")
	_check(UiBuilder.joined_emoji("a \U01F44D\U01F3FD") and not UiBuilder.joined_emoji("Tiger Girl \U01FAEA 12#"), "one of several signs is known")
	var line := TextLine.new()
	line.add_string("Dora: hello", font, 12)
	var plain := line.get_size().y
	line.clear()
	line.add_string("Dora: hello \U01FAEA", font, 12)
	_check(line.get_size().y <= plain + 1.0, "a line with one is no higher (%.1f, %.1f)" % [line.get_size().y, plain])
	print("emoji_test: %s" % ("ALL PASS" if _fails == 0 else "%d failed" % _fails))
	quit(1 if _fails > 0 else 0)
