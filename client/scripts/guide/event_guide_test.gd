extends SceneTree

## Round 1157: the new player's guide (EventGuide, EventGuideWatch, the Help
## window's Guide tab, PmlText's pictures). Every row here is made up.

var _failures := 0
var _sent: Array = []

func _check(ok: bool, what: String) -> void:
	if not ok:
		_failures += 1
		printerr("  not ok: ", what)

const ROWS := "1\tx\tn\t1\t2\t0\t50008\n0\tx\tn\t1\t20\t0\t50013\n1\tx\tn\t2\tQ_ONE\t1\t50003\n" \
	+ "1\tx\tn\t4\t1\t0\t50003\n1\tx\tn\t6\t2\t0\t50007\n1\tx\tn\t6\t4\t0\t50024\n" \
	+ "1\tx\tn\t9\t1\t0\t50001\n1\tx\tn\t9\t2\t0\t50002\n1\tx\tn\t9\t3\t0\t50005\n1\tx\tn\t9\t4\t0\t50026\n"
const PAGES := "1\t50000\tEvent\t0\t0\tK0\tM0\txxx\n1\t50001\ta\t1\t50000\tSRO_GGW_EVE_WELCOME\tSRO_GGW_MENU_EVE_WELCOME\txxx\n" \
	+ "1\t50002\tb\t1\t50000\tSRO_GGW_EVE_B\tSRO_GGW_MENU_EVE_B\txxx\n1\t50008\tc\t1\t40000\tSRO_GGW_EVE_C\tSRO_GGW_MENU_EVE_C\txxx\n"
const TEXTS := "1\t1\tSRO_GGW_EVE_WELCOME\t<sml2>\nk</sml2>\t0\t0\t0\t0\t0\t<sml2>Hello\nthere<br>\nyou</sml2>\t0\r\n" \
	+ "1\t2\tSRO_GGW_MENU_EVE_WELCOME\tk\t0\t0\t0\t0\t0\tWelcome\t0\r\n1\t3\tSRO_MSGTIP_1\tk\t0\t0\t0\t0\t0\tTip\t0\r\n"

func _u64(v: int) -> PackedByteArray:
	var d := PackedByteArray()
	d.resize(8)
	d.encode_u64(0, v)
	return d

func _guide() -> EventGuide:
	var g := EventGuide.new()
	g.parse_rows(ROWS)
	g.parse_pages(PAGES)
	g.parse_texts(TEXTS)
	_sent.clear()
	g.send = func(op: int, data: PackedByteArray) -> void: _sent.append([op, data])
	return g

func _answer(g: EventGuide, bits: int) -> void:
	g.handle(PackedByteArray([1]) + _u64(bits), EventGuide.OP_SEEN_RESULT)

func _init() -> void:
	_tables()
	_asking()
	_state()
	_watching()
	_pictures()
	if _failures == 0:
		print("ALL PASS")
	else:
		print("%d FAILURES" % _failures)
	quit(1 if _failures > 0 else 0)

func _tables() -> void:
	var g := _guide()
	_check(EventGuideIcon.guardian_due(39, false) and not EventGuideIcon.guardian_due(40, false), "the guardian's icon below level 40")
	_check(not EventGuideIcon.guardian_due(20, true) and not EventGuideIcon.guardian_due(0, false), "not in an academy, nor before the level is known")
	_check(g.row_count() == 9, "a row out of service is left out: %d" % g.row_count())
	_check(g.text_key(50001, false) == "SRO_GGW_EVE_WELCOME" and g.text_key(50001, true) == "SRO_GGW_EVE_WELCOME_EUROPE",
		"a European has another welcome")
	_check(g.text_key(50002, true) == "SRO_GGW_EVE_B", "and the same other pages")
	_check(g.text_of("SRO_GGW_EVE_WELCOME") == "<sml2>Hello\nthere<br>\nyou</sml2>", "a text of several lines")
	g.parse_texts("1\tSRO_GGW_X\tk\t0\t0\t0\t0\t0\tShort\t0\r\n")
	_check(g.text_of("SRO_GGW_X") == "Short", "a table without the number")
	_check(g.text_of("SRO_GGW_MENU_EVE_WELCOME") == "Welcome" and g.text_of("SRO_MSGTIP_1") == "", "only the guide's keys")

func _asking() -> void:
	var g := _guide()
	var due: Array = []
	g.page_due.connect(func(p: int) -> void: due.append(p))
	_check(g.fire(EventGuide.FIRST, [1]) == 0 and _sent.is_empty(), "nothing before the server told the pages shown")
	g.handle(_u64(0), EventGuide.OP_STATE)
	_check(g.fire(EventGuide.ITEM, [1]) == 0, "no item page before the first page of all")
	_check(g.fire(EventGuide.FIRST, [1]) == 50001 and _sent == [[0x70EA, _u64(1)]], "the first login asks for page 1's bit")
	_check(g.busy() and g.fire(EventGuide.LEVEL, [2]) == 0 and _sent.size() == 1, "one page at a time")
	_answer(g, 1)
	_check(due == [50001] and _sent.size() == 2 and _sent[1][1] == _u64(1 << 7), "the level waited its turn")
	_answer(g, 1 << 7)
	_check(g.seen_pages() == [50001, 50008], "the pages shown, in order")
	_check(g.fire(EventGuide.LEVEL, [2]) == 0 and g.fire(EventGuide.LEVEL, [20]) == 0, "a page comes once; a row out of service never")
	_check(g.fire(EventGuide.ITEM, [1]) == 50003, "an item page")
	_answer(g, 1 << 2)
	_check(g.fire(EventGuide.QUEST, ["Q_ONE"]) == 50003, "a quest's page comes again")
	g.handle(PackedByteArray([2, 1, 0x5C]), EventGuide.OP_SEEN_RESULT)
	_check(due == [50001, 50008, 50003] and not g.busy(), "a refusal shows nothing")
	g.reset()
	_check(not g.known and g.seen_pages().is_empty(), "out of the world nothing is known")

func _state() -> void:
	_check(EventGuide.state_keys(5, 3, 99, 100, true) == [1, 4, 2, 3], "the order asked in")
	_check(EventGuide.state_keys(4, 0, 100, 100, false) == [], "nothing the matter")
	_check(EventGuide.state_keys(0, 0, 0, 0, false) == [], "no HP told yet")
	_check(not EventGuide.is_field(Vector2i(0xa8, 0x61)) and EventGuide.is_field(Vector2i(0xa6, 0x61)), "a town is no field")
	_check(EventGuide.item_key(PackedInt32Array([3, 1, 6, 2]), "ITEM_CH_SWORD_01_A") == 1, "equipment")
	_check(EventGuide.item_key(PackedInt32Array([3, 3, 3, 2]), "ITEM_COS_C_HORSE1_SCROLL") == 2, "a vehicle")
	_check(EventGuide.item_key(PackedInt32Array([3, 3, 1, 1]), "ITEM_ETC_HP_POTION_01") == 0, "a potion has no page")

func _watching() -> void:
	var g := _guide()
	var s := {"dead": false, "pos": Vector3.ZERO, "region": Vector2i(0xa8, 0x61), "orbs": 0, "skill_points": 0,
		"hp": 100, "max_hp": 100, "abnormal": false, "items": [[7, PackedInt32Array([3, 3, 1, 1]), "P"]]}
	var w := EventGuideWatch.new()
	w.guide = g
	w.state = func() -> Dictionary: return s
	w.look()
	w.look()
	_check(_sent == [[0x70EA, _u64(0)]], "it asks once which pages were shown: %s" % [_sent])
	_sent.clear()
	g.handle(_u64(0), EventGuide.OP_STATE)
	var asked := func(page: int, what: String) -> void:
		_check(_sent.size() == 1 and _sent[0][1] == _u64(EventGuide.bit_of(page)), "%s: %s" % [what, _sent])
		_sent.clear()
		_answer(g, EventGuide.bit_of(page))
	w.look()
	asked.call(50001, "the login")
	w.look()
	_check(_sent.is_empty(), "standing still")
	s["pos"] = Vector3(3, 0, 0)
	w.look()
	asked.call(50002, "the first step")
	w.look()
	_check(_sent.is_empty(), "a town")
	s["region"] = Vector2i(0xa6, 0x61)
	w.look()
	asked.call(50005, "a field")
	s["hp"] = 99
	w.look()
	asked.call(50007, "hurt")
	s["items"] = s["items"] + [[8, PackedInt32Array([3, 1, 6, 2]), "S"]]
	w.look()
	asked.call(50003, "a sword picked up")
	w.returned = true
	s["dead"] = true
	w.look()
	_check(_sent.is_empty() and w.returned, "still dead")
	s["dead"] = false
	w.look()
	asked.call(50026, "back in town")
	w.look()
	_check(_sent.is_empty(), "nothing twice")
	w.free()

func _pictures() -> void:
	var tex := ImageTexture.create_from_image(Image.create(60, 40, false, Image.FORMAT_RGBA8))
	var p := PmlText.new()
	p.size = Vector2(100, 100)
	p.picture = func(path: String) -> Texture2D: return tex if path == "a\\b.ddj" else null
	p.setup(ThemeDB.fallback_font, 12, Color.WHITE)
	p.set_markup("<sml2>\n<img src=\"a\\b.ddj\"><br>\none\ntwo<img src=\"none.ddj\">\n</sml2>")
	_check(p.lines.size() == 2 and int(p.lines[0]["h"]) == 40 and int(p.lines[1]["y"]) == 45, "a picture is as tall as it is: %s" % [p.lines])
	_check(p.plain_lines() == PackedStringArray(["", "one two"]), "line ends in a text: %s" % [p.plain_lines()])
	p.set_markup("<img src=\"a\\b.ddj\"><img src=\"a\\b.ddj\">")
	_check(p.lines.size() == 2, "a picture that does not fit starts a line")
	p.free()
