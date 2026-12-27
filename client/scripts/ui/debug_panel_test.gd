extends SceneTree

## The debug panel's refresh (round 1201): the log's end is read without the
## rest of it, and gives the same lines as reading it whole.
##   godot4 --headless --path client --script res://scripts/ui/debug_panel_test.gd

const PATH := "user://debug_panel_test.log"
const CHECKS := 24
var _failures := 0
var _checks := 0
## Loaded once the autoloads stand: the panel names NetClient, which a
## SceneTree script cannot compile against at its own start.
var _panel: Variant

func _init() -> void:
	_run()

func _run() -> void:
	await process_frame
	_panel = load("res://scripts/ui/debug_panel.gd")
	_test_tail()
	_test_adapter()
	# A script error ends a test early without failing it.
	if _checks != CHECKS:
		print("FAIL  %d checks ran, not %d" % [_checks, CHECKS])
		_failures += 1
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)

func _check(ok: bool, what: String) -> void:
	print("%s  %s" % ["ok" if ok else "FAIL", what])
	_checks += 1
	if not ok:
		_failures += 1

func _write(text: String) -> void:
	var f := FileAccess.open(PATH, FileAccess.WRITE)
	f.store_string(text)
	f.close()

## What reading the whole file gives.
func _whole(text: String, n: int) -> PackedStringArray:
	var all := text.split("\n", false)
	return all.slice(maxi(0, all.size() - n))

func _test_tail() -> void:
	_check(_panel.tail_lines("user://no_such_file.log", 20).is_empty(), "no file gives no lines")
	var many := PackedStringArray()
	for i in 6000:
		many.append("line %d %s" % [i, "\u00e9\u4e2d".repeat(i % 23)])
	var longs := PackedStringArray()
	for i in 30:
		longs.append("%d " % i + "x".repeat(20000))
	var cases := {
		"an empty file": "",
		"one line without an end": "only",
		"a short file": "a\nb\n\nc\n",
		"a long file of accented lines": "\n".join(many) + "\n",
		"a long file whose last line is unfinished": "\n".join(many),
		"lines longer than the first read": "\n".join(longs) + "\n",
		"one line longer than the first read": "y".repeat(_panel.TAIL_BYTES * 3),
	}
	for what in cases:
		_write(cases[what])
		for n in [1, 20, 400]:
			_check(_panel.tail_lines(PATH, n) == _whole(cases[what], n), "%s, last %d: as reading it whole" % [what, n])
	# Every place in a character the read can start at.
	var same := true
	for pad in 8:
		var text := "z".repeat(pad) + "\n".join(many)
		_write(text)
		same = same and _panel.tail_lines(PATH, 400) == _whole(text, 400)
	_check(same, "the read may start inside a character")
	DirAccess.remove_absolute(ProjectSettings.globalize_path(PATH))

func _test_adapter() -> void:
	_panel._adapter = "gpu asked before | api 1"
	_check(_panel.adapter_line() == "gpu asked before | api 1", "the graphics card is asked for once")
	_panel._adapter = ""
