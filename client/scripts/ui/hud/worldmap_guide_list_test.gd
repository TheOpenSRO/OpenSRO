extends SceneTree

## Round 1097: the world map's guide list (WorldmapGuideList) and the box
## "level". The rule checks run everywhere; the map's SKIP without the box's
## Media.pk2 (no game data in the repo, docs/LEGAL.md).

const MEDIA := "/opt/sro-files/client/Media.pk2"
var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	_failures += 0 if cond else 1

func _initialize() -> void:
	_rules()
	if FileAccess.file_exists(MEDIA):
		await _map()
	else:
		print("SKIP the map's checks: no Media.pk2")
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

func _row(cols: Array) -> String:
	return "\t".join(cols.map(func(c): return str(c))) + "\n"

func _rules() -> void:
	var text := "#section\tAREA\t1\n" \
		+ _row([1, "a", "HEAD", "KEY_HEAD", "field", "main", 20, 10, 20, 1, "", ""]) \
		+ _row([1, "b", "ONE", "KEY_ONE", "field", "sub", 21, 12, 21, 1, 77, "xxx"]) \
		+ _row([1, "c", "TWO", "KEY_TWO", "field", "sub", 22, 11, 22, 0, 2001, "xxx"]) \
		+ _row([0, "d", "OFF", "KEY_OFF", "field", "sub", 23, 13, 23, 0, 5, "xxx"]) \
		+ "#section\tMONSTER\t1\n" \
		+ _row([1, "m", "GROUP", "field", "main", 1, 1, 1, 0, 0, 0, 0, 0, 0, "xxx"]) \
		+ _row([1, "n", "MOB_A", "field", "sub", 2, 2, 2, 0, 0, 1, 2, 3, 4, "0x80000001"])
	var g := WorldmapGuideReader.parse(text.to_utf16_buffer())
	var codes := func(eu: bool) -> Array: return WorldmapGuideList.ordered(g.areas, eu).map(func(r): return r.code)
	_check(codes.call(false) == ["HEAD", "ONE", "TWO"], "the Chinese order, a row out of service left out")
	_check(codes.call(true) == ["HEAD", "TWO", "ONE"], "the European order")
	_check(g.areas[1].link_kind == 1 and g.areas[1].link == 77 and g.areas[1].text_key == "KEY_ONE", "an area's link and words")
	_check(g.monsters[0].main and not g.monsters[1].main and g.monsters[1].region == Vector2i(1, 2), "a monster under its heading")
	var own := 20
	var c := func(l: int) -> Color: return WorldmapGuideList.level_color(l, own)
	_check(c.call(27) == WorldmapGuideList.RED and c.call(26) == WorldmapGuideList.PINK and c.call(24) == WorldmapGuideList.PINK
		and c.call(23) == Color.WHITE and c.call(20) == Color.WHITE and c.call(19) == WorldmapGuideList.BLUE, "the level's colours at each edge")
	var list := WorldmapGuideList.new()
	list.rows = WorldmapGuideList.ordered(g.areas, false)
	_check(list.shown() == PackedInt32Array([0]), "folded at first")
	list.open_head = 0
	_check(list.shown() == PackedInt32Array([0, 1, 2]), "open: its rows under it")
	list.free()

func _map() -> void:
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	var entry := ObjectLoader.find_file(pk2, "server_dep\\silkroad\\textdata\\textuisystem.txt")
	var builder := UiBuilder.new(pk2, UiTextTable.parse(pk2.read_file(entry)))
	root.size = Vector2i(1280, 720)
	await process_frame
	var wm := HudWorldmap.new(builder)
	wm.guide_reader = func() -> Array: return [20, false]
	root.add_child(wm)
	_check(wm.build_worldmap(), "the world map builds")
	await process_frame
	wm.open()
	wm.toggle_guide()
	var list := wm.guide_list
	_check(list != null and list.is_visible_in_tree() and list.rows.size() > 10, "the guide opens with its areas")
	for t in 2:
		list.show_tab(t)
		var empty := []
		for r in list.rows:
			if list.row_text(r).strip_edges() == "" or (t == 1 and not r.main and list.row_text(r).ends_with(" ")):
				empty.append(r.code)
		_check(empty.is_empty(), "tab %d: %d rows, every one has words (without: %s)" % [t, list.rows.size(), empty])
	list.show_tab(0)
	list.press(0)
	_check(list.shown().size() > list.rows.filter(func(r): return r.main).size(), "a heading unfolds")
	var bad := []
	for i in list.rows.size():
		var r = list.rows[i]
		if r.main:
			continue
		list.press(i)
		var want := int(r.link)
		if r.link_kind == 1:
			for s in wm.local_table.signs:
				if s.id == r.link:
					want = s.parent
		var at := wm._dungeon_map.id if wm._mode == HudWorldmap.MODE_DUNGEON else wm._current.id
		if at != want:
			bad.append([r.code, want, at])
	_check(bad.is_empty() and not wm.is_auto_move(), "every area shows its map (wrong: %s)" % [bad])
	list.show_tab(1)
	var at := -1
	for i in list.rows.size():
		if list.rows[i].code == "MOB_CH_TIGER":
			at = i
	var t0 := Time.get_ticks_msec()
	list.press(at)
	_check(wm.quest_marks_on and wm.quest_layer_counts()["signs_shown"] == 1 and wm.quest_layer_counts()["areas_shown"] > 0,
		"a monster's ground is marked: %s in %d ms" % [wm.quest_report(), Time.get_ticks_msec() - t0])
	var box := wm._at(HudWorldmap.ID_LEVEL_CHECK) as BaseButton
	t0 = Time.get_ticks_msec()
	box.button_pressed = true
	var n: Dictionary = wm.quest_layer_counts()
	_check(n["signs"] > 1 and n["areas"] > 1, "the level box marks several: %s in %d ms" % [n, Time.get_ticks_msec() - t0])
	list.show_tab(1)
	list.press(at)
	_check(not box.button_pressed and wm.quest_layer_counts()["signs"] == 1, "a monster picked unchecks the box")
	wm.hide()
	_check(not wm.quest_marks_on, "closed: the marks are gone")
	wm.queue_free()
