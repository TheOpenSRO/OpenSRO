extends SceneTree

## Round 1169: SpeechLine, what is said over the speaker's head.
## Run: godot --headless --path client --script res://scripts/world/speech1169_test.gd

const SpeechLine := preload("res://scripts/world/speech_line.gd")

var _failures := 0
var _checks := 0

func _check(cond: bool, msg: String) -> void:
	_checks += 1
	if not cond:
		_failures += 1
		printerr("FAIL: " + msg)

func _initialize() -> void:
	_test_rows()
	_test_lay()
	_test_time()
	print("speech1169_test: %d checks, %s" % [_checks, "ALL PASS" if _failures == 0 else "%d FAILED" % _failures])
	quit(1 if _failures > 0 else 0)

func _test_rows() -> void:
	var ten := func(_c: String) -> float: return 10.0
	_check(SpeechLine.rows("hello", 200.0, ten) == PackedStringArray(["hello"]), "a short line is one row")
	_check(SpeechLine.rows("a".repeat(20), 200.0, ten).size() == 1, "exactly 200 px still fits")
	var r := SpeechLine.rows("b".repeat(45), 200.0, ten)
	_check(r.size() == 3 and r[0].length() == 20 and r[1].length() == 20 and r[2].length() == 5, "it breaks at the letter past 200 px")
	_check(SpeechLine.rows("one\ntwo", 200.0, ten) == PackedStringArray(["one", "two"]), "a line break starts a row")
	_check(SpeechLine.rows("w", 5.0, ten) == PackedStringArray(["w"]), "a letter wider than the row still gets one")
	_check(is_equal_approx(SpeechLine.raise_px(1, true), 37.0), "one row stands where a stall's title does")
	_check(is_equal_approx(SpeechLine.raise_px(1, false), 17.0), "without the guild line's place it is 20 px lower")
	_check(is_equal_approx(SpeechLine.raise_px(3, true), 51.0), "three rows: half their 42 px, 10 and 20")
	_check(str(SpeechLine.TYPES) == "[1, 3, 6, 13]", "said aloud: all, GM, global and an NPC's words")

func _test_lay() -> void:
	var label := Label3D.new()
	label.font_size = 12
	_check(SpeechLine.lay(label, "hi", 1.0) == 1 and label.offset.x == 0.0 and not label.has_meta(NamePlates.BOX_ROWS_META), "one row is centred as a name")
	var one := NamePlates.box_rect(label)
	var n := SpeechLine.lay(label, "A long line that will not fit into two hundred pixels at all, whatever the font is", 1.0)
	_check(n >= 2 and label.text.count("\n") == n - 1, "a long line has several rows")
	_check(label.horizontal_alignment == HORIZONTAL_ALIGNMENT_LEFT and label.offset.x < 0.0, "whose left edges are in line")
	var font: Font = ThemeDB.fallback_font
	_check(is_equal_approx(font.get_ascent(12) + font.get_descent(12) + label.line_spacing, 14.0), "14 px a row")
	var box := NamePlates.box_rect(label)
	_check(is_equal_approx(box.size.y, one.size.y + 14.0 * (n - 1)), "one box is behind them all")
	_check(box.size.x <= 206.0 and absf(box.position.x) < 0.01, "centred, and no wider than the 200 px and its edge")
	SpeechLine.lay(label, "hi", 1.0)
	_check(NamePlates.box_rect(label) == one, "and a short text after it is one row again")
	label.free()

	var body := Node3D.new()
	_check(SpeechLine.lift_of(body, true) == 20.0 and SpeechLine.lift_of(body, false) == 0.0, "the state bars stand over the guild line's place")
	var said := Label3D.new()
	said.name = SpeechLine.NODE
	body.add_child(said)
	SpeechLine.place(said, null, 1, true, 2.0)
	_check(said.offset.y == 74.0 and SpeechLine.lift_of(body, true) == 37.0, "and over what is said")
	body.free()

func _test_time() -> void:
	var s := SpeechLine.new()
	var never := func(_h) -> bool: return false
	var holder := Node3D.new()
	root.add_child(holder)
	var plate := Label3D.new()
	plate.name = "Name"
	plate.position.y = 3.0
	holder.add_child(plate)
	s.put(holder, Label3D.new(), 1000)
	_check(s.any() and s.label_of(holder) != null, "a line is up")
	s.step(1500, never)
	_check(is_equal_approx(s.label_of(holder).position.y, 3.0), "at its name's height")
	plate.position.y = 7.0
	s.step(1600, never)
	_check(is_equal_approx(s.label_of(holder).position.y, 7.0), "and follows it onto a mount")
	var second := Label3D.new()
	s.put(holder, second, 9000)
	_check(s.label_of(holder) == second and holder.get_child_count() == 2, "a new line takes the old one's place")
	s.step(11500, never)
	_check(s.label_of(holder) == second, "and its ten seconds start anew")
	s.step(18999, never)
	_check(s.any(), "still up just before")
	s.step(19000, never)
	_check(not s.any() and s.label_of(holder) == null, "gone after ten seconds")
	s.put(holder, Label3D.new(), 20000)
	s.step(20001, func(_h) -> bool: return true)
	_check(not s.any(), "a stall opened takes it down")
	s.put(holder, Label3D.new(), 30000)
	holder.free()
	s.step(30001, never)
	_check(not s.any(), "a speaker who left is forgotten")
