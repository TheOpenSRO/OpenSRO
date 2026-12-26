extends SceneTree

## Round 1154: the alchemy window's splitting, breaking and making tabs
## (AlchemyCompound), on synthetic items and a stand-in window file.
## Run: godot --headless --path client --script res://scripts/ui/hud/alchemy_compound_test.gd

const READER_PATH := "res://scripts/ui/twodt_reader.gd"
const RECORD := 0x3d0
var _failures := 0
var _lines: Array = []
var _starts: Array = []
var _cancels := 0
var _stock := {}

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("  ok: " + msg)
	else:
		_failures += 1
		printerr("  FAIL: " + msg)

func _initialize() -> void:
	_rules()
	_wire()
	_split()
	_break()
	_make()
	AlchemyWindow.reset_tab_mode()
	print("alchemy_compound_test: %s" % ("ok" if _failures == 0 else "%d failed" % _failures))
	quit(1 if _failures > 0 else 0)

func _item(bag: int, tids: Array, extra: Dictionary = {}) -> Dictionary:
	var it := {"bag": bag, "item_id": 100 + bag, "tids": tids, "code": "I%d" % bag, "quantity": 1, "price": 0}
	it.merge(extra, true)
	return it

func _material(bag: int, n: int) -> Dictionary: return _item(bag, [3, 3, 11, 4], {"quantity": n, "price": 1500})
func _element(bag: int, code: String, n: int) -> Dictionary: return _item(bag, [3, 3, 11, 5], {"code": code, "quantity": n})
func _tablet(bag: int) -> Dictionary:
	return _item(bag, [3, 3, 11, 3], {"desc1": "EARTH", "param1": 5, "desc2": "WATER", "param2": 6, "desc3": "xxx", "param3": 0, "desc4": "WIND", "param4": 8})
func _blade(bag: int) -> Dictionary: return _item(bag, [3, 1, 6, 2], {"price": 45000})

func _rules() -> void:
	print("the rules:")
	_check(AlchemyCompound.rondo_needed(AlchemyCompound.SPLIT, [_material(0, 3), null, _material(1, 2)]) == 10, "two Rondo a piece at 1,500 gold")
	_check(AlchemyCompound.rondo_needed(AlchemyCompound.BREAK, [_blade(0)]) == 3, "45,000 gold of equipment takes 3")
	_check(AlchemyCompound.parts_of(_tablet(0)) == {"EARTH": 5, "WATER": 6, "WIND": 8}, "a tablet's elements, the table's none left out")
	_check(AlchemyCompound.refusal(AlchemyCompound.BREAK, _item(0, [3, 1, 13, 1]), [null], 1) == AlchemyCompound.MSG_NOT_EQUIP, "an avatar is not broken")
	_check(AlchemyCompound.fill("%d of %s, %d", [2, "a", 3]) == "2 of a, 3", "the text's places fill in order")

func _wire() -> void:
	print("the wire:")
	_check(AlchemyNet.OP_COMPOUND_RESULT == 0x014B, "the reply's opcode")
	_check(AlchemyNet.encode_start(AlchemyNet.OP_SPLIT, [0, 4]) == PackedByteArray([2, 1, 2, 13, 17]), "a split's request")
	var r := AlchemyNet.decode_compound(PackedByteArray([1, 2, 17, 0x2c, 1, 0, 0]))
	_check(r.ok and r.compound and r.bag_slot == 4 and r.count == 300, "a finished stack")
	r = AlchemyNet.decode_compound(PackedByteArray([2, 0x07, 0x58]))
	_check(not r.ok and r.compound and r.code == 0x5807, "a refusal")
	r = AlchemyNet.decode_compound(PackedByteArray([1, 1]))
	_check(r.ok and r.cancelled and r.compound, "a cancel")
	_check(AlchemyNet.decode_compound(PackedByteArray([1, 2, 17])) == null, "a short reply")

func _rec(f: Dictionary) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(RECORD)
	b.fill(0)
	for pair in [[0x000, "name"], [0x040, "base"], [0x140, "tex"]]:
		var bytes: PackedByteArray = str(f.get(pair[1], "")).to_ascii_buffer()
		for i in bytes.size():
			b[pair[0] + i] = bytes[i]
	b.encode_u32(0x340, f.get("type", 5))
	b.encode_u32(0x344, f.get("id", 0))
	b.encode_u32(0x348, f.get("parent", 0))
	b.encode_u32(0x34c, f.get("gp", 0))
	b.encode_u32(0x358, 0xffffffff)
	var r: Rect2i = f.get("rect", Rect2i())
	b.encode_s32(0x35c, r.position.x)
	b.encode_s32(0x360, r.position.y)
	b.encode_s32(0x364, r.size.x)
	b.encode_s32(0x368, r.size.y)
	b.encode_u32(0x390, 0xffffffff)
	b.encode_u32(0x394, 1 if f.get("root", false) else 0)
	b[0x3cd] = 1
	b[0x3ce] = 1
	return b

func _file(recs: Array) -> PackedByteArray:
	var out := PackedByteArray()
	out.resize(4)
	out.encode_u32(0, recs.size())
	for r in recs:
		out.append_array(_rec(r))
	return out

func _window(mode: int) -> AlchemyWindow:
	var recs := [
		{"type": 0, "id": 168, "name": "CNIFEnchantWnd", "root": true, "rect": Rect2i(413, 82, 389, 421)},
		{"type": 1, "id": 5, "name": "CNIFAlchemyWnd", "parent": 168, "rect": Rect2i(425, 146, 366, 343)},
		{"type": 4, "id": 22, "parent": 5, "gp": 168, "rect": Rect2i(552, 446, 112, 24)},
	]
	for pane in [[12, [17, 26, 27, 28, 29]], [28, [62, 63, 64, 65, 66, 67, 68, 69, 70]]]:
		recs.append({"type": 18, "id": pane[0], "name": "Pane%d" % pane[0], "parent": 5, "gp": 168, "rect": Rect2i(435, 161, 343, 312)})
		recs.append({"type": 10, "id": 21, "parent": pane[0], "gp": 5, "rect": Rect2i(442, 413, 333, 12)})
		recs.append({"type": 18, "id": 18, "name": "CIFPMLEx", "parent": pane[0], "gp": 5, "rect": Rect2i(445, 171, 322, 93)})
		var x := 440
		for id in pane[1]:
			recs.append({"type": 18, "id": id, "name": "CIFSlotWithHelpEx", "parent": pane[0], "gp": 5, "rect": Rect2i(x, 343, 32, 32)})
			x += 34
	var ask := [
		{"type": 0, "id": 172, "name": "CNIFMiniConfirm", "root": true, "rect": Rect2i(471, 243, 454, 212)},
		{"type": 7, "id": 8, "parent": 172, "rect": Rect2i(579, 308, 303, 39)},
		{"type": 4, "id": 3, "parent": 172, "rect": Rect2i(618, 409, 76, 24)},
		{"type": 4, "id": 4, "parent": 172, "rect": Rect2i(706, 409, 76, 24)},
		{"type": 18, "id": 9, "name": "CIFSlotWithHelpEx", "parent": 172, "rect": Rect2i(524, 312, 32, 32)},
	]
	var rows := PackedStringArray()
	for pair in [["UIIT_STT_ALCHEMYBOX_HELP_DISJOINTING_1", "tt %d needs %d"], ["UIIT_STT_ALCHEMYBOX_HELP_DISJOINTING_2", "tt empty"],
			["UIIT_STT_ALCHEMYBOX_HELP_DISJOINTING_3", "tt no rondo"], ["UIIT_STT_ALCHEMYBOX_HELP_MANUFACTURING_1", "tt no tablet"],
			["UIIT_STT_ALCHEMYBOX_HELP_MANUFACTURING_2", "tt %s %d %s %d %s %d"], ["UIIT_MSG_ENCHANT_LOAD_RONDO1_FIRST_2", "tt rondo first"],
			["UIIT_MSG_ENCHANT_NOT_LOAD_MATERIAL", "tt no material"], ["UIIT_MSG_ENCHANT_LOAD_TABLET_FIRST", "tt tablet first"],
			["UIIT_MSG_ENCHANT_LOAD_ELEMENT_FIRST", "tt wrong element"], ["UIIT_MSG_ENCHANT_NOT_ENOUGH_ITEM", "tt not enough"],
			["UIIT_MSG_ENCHANT_FAILED", "tt failed"], ["UIO_COMMON_CTL_CANCEL", "tt cancel"], ["UIIT_MSG_ALCHEMY_CANCELED_COMPOUND", "tt cancelled"],
			["UIIT_CTL_ALCHEMYBOX_BUTTON_DISJOINTING_ALLSLOT", "tt split"], ["UIIT_STT_ALCHEMYBOX_NOTICE_DISMANTLING", "tt sure?"]]:
		rows.append("1\t%s\t\t\t\t\t\t\t%s" % pair)
	var builder := UiBuilder.new(null, UiTextTable.parse(("\n".join(rows)).to_utf16_buffer()))
	var cache = builder.get("_twodt_cache")
	cache["res_ui\\nifenchantwnd.2dt"] = load(READER_PATH).parse(_file(recs))
	cache["res_ui\\nifenchantalchemymsgbox.2dt"] = load(READER_PATH).parse(_file(ask))
	AlchemyWindow.tab_mode = mode
	var w := AlchemyWindow.new(builder)
	root.add_child(w)
	_check(w.build_alchemy(), "the window builds")
	w.compound.stock_of = func(code: String) -> int: return _stock.get(code, 0)
	w.compound.refresh()
	_lines = []
	_starts = []
	_cancels = 0
	w.message.connect(func(t: String) -> void: _lines.append(t))
	w.start_requested.connect(func(op: int, s: Array) -> void: _starts.append([op, s]))
	w.cancel_requested.connect(func() -> void: _cancels += 1)
	return w

func _done(bag: int) -> AlchemyNet.Result:
	return AlchemyNet.decode_compound(PackedByteArray([1, 2, bag + 13, 1, 0, 0, 0]))

func _split() -> void:
	print("splitting:")
	_stock = {}
	var w := _window(AlchemyCompound.SPLIT)
	var c := w.compound
	var action := w.control([5, 22]) as BaseButton
	_check(c.help_text(0) == "tt no rondo" and not w.offer_item(_material(0, 3), null) and _lines == ["tt rondo first"], "no Rondo, no material")
	_stock = {AlchemyCompound.RONDO[0]: 9}
	_check(not w.offer_item(_blade(5), null) and _lines.back() == "tt no material", "a blade is no material")
	_check(w.offer_item(_material(0, 3), null) and not action.disabled, "three pieces, nine Rondo: the action lights")
	_check(not w.offer_item(_material(0, 3), null) and _lines.size() == 2, "the same stack twice, silently")
	_check(w.offer_item(_material(1, 2), null) and action.disabled and c.help_text(9) == "tt 9 needs 10", "ten needed: it goes out")
	w.press_action()
	_check(_starts.is_empty(), "and does nothing")
	_stock = {AlchemyCompound.RONDO[0]: 10}
	c.refresh()
	w.press_action()
	_check(_starts == [[AlchemyNet.OP_SPLIT, [0, 1]]] and not action.disabled, "both stacks go out, and it can be cancelled")
	_check(not w.offer_item(_material(2, 1), null), "nothing goes in meanwhile")
	w.apply_result(_done(0))
	w.tick(900.0)
	_check(c.loaded(0) == null and c.loaded(1) != null and c.busy(), "the first stack is gone, the second is worked on")
	w.press_action()
	_check(_cancels == 1 and action.disabled, "cancel asks the server")
	w.apply_result(AlchemyNet.decode_compound(PackedByteArray([1, 1])))
	_check(not c.busy() and c.loaded(1) != null and _lines.back() == "tt cancelled", "the second stays")
	w.press_action()
	w.apply_result(AlchemyNet.decode_compound(PackedByteArray([2, 0x07, 0x58])))
	_check(_lines.back() == "tt not enough", "a refusal says why")
	w.tick(900.0)
	_check(not c.busy() and c.loaded(1) == null, "and the slots are empty")
	w.offer_item(_material(3, 1), null)
	w.press_action()
	w.tick(10001.0)
	_check(not c.busy() and c.loaded(0) != null, "a reply that never comes frees the tab")
	c.bag_changed(func(_bag: int) -> Dictionary: return {})
	_check(c.loaded(0) == null, "an item that left the bag leaves its slot")
	w.queue_free()

func _break() -> void:
	print("breaking:")
	_stock = {AlchemyCompound.RONDO[1]: 3}
	var w := _window(AlchemyCompound.BREAK)
	var c := w.compound
	_check(w.offer_item(_blade(4), null) and w.offer_item(_blade(6), null) and c.loaded(0)["bag"] == 6, "one piece at a time")
	w.press_action()
	_check(c.asking() and _starts.is_empty(), "it asks first")
	(w.control([5, 172, 4]) as BaseButton).pressed.emit()
	_check(not c.asking() and _starts.is_empty() and c.loaded(0) != null, "no keeps the piece")
	w.press_action()
	(w.control([5, 172, 3]) as BaseButton).pressed.emit()
	_check(_starts == [[AlchemyNet.OP_BREAK, [6]]] and (w.control([5, 22]) as BaseButton).disabled, "yes sends it, with no cancel")
	w.apply_result(_done(6))
	w.tick(900.0)
	_check(not c.busy() and c.loaded(0) == null, "and the slot is empty")
	w.queue_free()

func _make() -> void:
	print("making a stone:")
	var w := _window(AlchemyCompound.MAKE)
	var c := w.compound
	var action := w.control([5, 22]) as BaseButton
	_check(not w.offer_item(_element(1, "EARTH", 5), null) and _lines.back() == "tt tablet first", "the tablet goes first")
	_check(w.offer_item(_tablet(0), null) and c.help_text(0) == "tt EARTH 5 WATER 6 WIND 8", "the tablet names its elements")
	_check(not w.offer_item(_element(2, "FIRE", 9), null) and _lines.back() == "tt wrong element", "one it does not name")
	w.offer_item(_element(1, "EARTH", 4), null)
	w.offer_item(_element(3, "WATER", 6), null)
	w.offer_item(_element(4, "WIND", 9), null)
	_check(action.disabled, "four of five earth is short")
	_check(w.offer_item(_element(5, "EARTH", 5), null) and c.loaded(1)["bag"] == 5 and not action.disabled, "a fuller stack takes its place")
	w.press_action()
	_check(_starts == [[AlchemyNet.OP_MAKE_STONE, [0, 5, 3, 4]]], "the tablet first, then the elements")
	w.apply_result(_done(0))
	w.tick(900.0)
	_check(not c.busy() and c.loaded(0) == null and c.loaded(4) == null, "and the slots are empty")
	w.offer_item(_tablet(0), null)
	w.offer_item(_element(5, "EARTH", 5), null)
	c.take_out(0)
	_check(c.loaded(1) == null, "taking the tablet out takes the elements with it")
	w.select_mode(3)
	_check(not c.offer(_tablet(0), null), "the strengthening tab is not this one's")
	w.queue_free()
