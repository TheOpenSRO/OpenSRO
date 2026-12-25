extends SceneTree
## Round 1095: the collection book's tables, what is filed, and the window's
## slots. Synthetic data.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

const MEDIA := "/opt/sro-files/client/Media.pk2"

func _test_window() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("skip the window: no game files")
		return
	var pk2 := Pk2Reader.open(MEDIA)
	var tables := CollectionBook.new()
	tables.load_tables(pk2)
	_check(tables.themes.size() == 4 and tables.items.size() >= 30, "the client's own tables: %d, %d" % [tables.themes.size(), tables.items.size()])
	var b := UiBuilder.new(pk2, null)
	var w := CollectionWindow.new()
	_check(w.build_book(b, tables), "the window builds")
	root.add_child(w)
	_check(w._theme_rows.size() == 7 and w._slots.size() == 8, "its rows and slots")
	var stories := []
	w.story_wanted.connect(func(t: Dictionary) -> void: stories.append(t["slot"]))
	var id: int = tables.themes[1]["id"]
	w.show_book({id: {0: 0b100}})
	w.reveal(id, 3)
	_check(w.picked == 1 and w._shown.keys() == [2] and w._effect.visible, "a talisman filed: its theme, its slot, the shine")
	w._process(0.05)
	_check((w._effect.texture as AtlasTexture).region.position.x == 0.0, "100 ms a picture")
	w._process(0.1)
	_check((w._effect.texture as AtlasTexture).region.position.x == 128.0, "the second")
	w._process(1.2)
	_check(not w._effect.visible, "thirteen, then gone")
	var click := InputEventMouseButton.new()
	click.button_index = MOUSE_BUTTON_LEFT
	click.pressed = true
	w._slots[2].gui_input.emit(click)
	w._slots[3].gui_input.emit(click)
	_check(stories == [3], "a filed one tells its story, an empty slot does not")
	for build in ["build_question", "build_story"]:
		var o := CollectionWindow.new()
		_check(o.call(build, b, tables.of_theme(id)[3]), build)
		o.free()
	w.free()

func _initialize() -> void:
	var b := CollectionBook.new()
	b.parse("1\t4\tTH_A\tn\tSN_A\tSN_A_D\t8\r\n1\t2\tTH_B\tn\tSN_B\tSN_B_D\t8\n0\t3\tTH_C\tn\tx\ty\t8\n",
		"1\tIT_1\tn\tTH_A\t9\t1\tST_1\tp1.ddj\r\n1\tIT_8\tn\tTH_A\t9\t8\tST_8\tp8.ddj\n1\tIT_X\tn\tTH_C\t9\t1\tST\tp\n")
	_check(b.themes.size() == 2 and b.themes[0]["id"] == 4 and b.themes[0]["desc"] == "SN_A_D", "the themes in service, in order")
	_check(b.items.size() == 2 and b.items["IT_8"]["slot"] == 8 and b.items["IT_1"]["picture"] == "p1.ddj", "the talismans of those")
	_check(b.of_theme(4).keys() == [1, 8] and b.of_theme(2).is_empty(), "by slot")
	var filed := CollectionBook.decode(PackedByteArray([1, 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0x80, 0, 0, 0]))
	_check(CollectionBook.filed(filed, 4, 8) and not CollectionBook.filed(filed, 4, 1) and not CollectionBook.filed(filed, 2, 8), "0x00E1")
	CollectionBook.file(filed, 4, 1)
	CollectionBook.file(filed, 2, 33)
	_check(CollectionBook.filed(filed, 4, 1) and CollectionBook.filed(filed, 4, 8) and CollectionBook.filed(filed, 2, 33)
		and not CollectionBook.filed(filed, 2, 1), "one filed here")
	_check(CollectionBook.decode(PackedByteArray([9, 0, 0, 0, 1])).is_empty(), "a cut body")
	_check(CollectionBook.is_talisman(PackedInt32Array([3, 3, 12, 5])) and not CollectionBook.is_talisman(PackedInt32Array([3, 3, 12, 7])), "the item's types")
	_test_window()
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)
