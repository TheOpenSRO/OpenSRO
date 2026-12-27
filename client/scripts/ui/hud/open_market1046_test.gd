extends SceneTree

## Round 1046: the consignment market's window, boxes, notice window and icon
## against the real Media.pk2, driven through OpenMarketController with a
## stand-in for the wire.
##   godot4 --headless --path client --script res://scripts/ui/hud/open_market1046_test.gd

const MEDIA := "/opt/sro-files/client/Media.pk2"
const PANELS_PATH := "res://scripts/ui/hud/hud_panels.gd"
const TICKET_CODE := "ITEM_MALL_OPEN_MARKET_TICKET"

var _failures := 0

class FakeNet extends RefCounted:
	var sent: Array = []
	var own_character_id := 1
	var current_character_name := "Aria"
	func open_market_send(op: int, body: PackedByteArray = PackedByteArray()) -> void:
		sent.append([op, body])
	func take() -> Array:
		var s := sent
		sent = []
		return s

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _initialize() -> void:
	await _run()
	print("FAILURES: %d" % _failures if _failures > 0 else "ALL PASS")
	quit(1 if _failures > 0 else 0)

func _entry(pid: int, status: int, ref: int, price: int, ends: int, count: int = 1, seller: String = "") -> OpenMarketNet.Entry:
	var e := OpenMarketNet.Entry.new()
	e.pid = pid
	e.status = status
	e.ref = ref
	e.price = price
	e.count = count
	e.seller = seller
	e.deposit = OpenMarketNet.fee_of(price)
	e.fee = price / 50
	e.ends = ends
	return e

func _click(c: Control) -> void:
	var at := root.get_final_transform() * c.get_global_rect().get_center()
	root.notification(Node.NOTIFICATION_VP_MOUSE_ENTER)
	var mm := InputEventMouseMotion.new()
	mm.position = at
	mm.global_position = at
	root.push_input(mm)
	await process_frame
	if root.gui_get_hovered_control() != c:
		print("  (over %s, not %s at %s, visible %s, filter %d, disabled %s)" % [root.gui_get_hovered_control(), c, at, c.is_visible_in_tree(), c.mouse_filter, c.get("disabled")])
	for down in [true, false]:
		var mb := InputEventMouseButton.new()
		mb.button_index = MOUSE_BUTTON_LEFT
		mb.button_mask = MOUSE_BUTTON_MASK_LEFT if down else 0
		mb.pressed = down
		mb.position = at
		mb.global_position = at
		root.push_input(mb)
		await process_frame

func _run() -> void:
	if not FileAccess.file_exists(MEDIA):
		print("SKIP (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	var entry := ObjectLoader.find_file(pk2, "server_dep\\silkroad\\textdata\\textuisystem.txt")
	var table := UiTextTable.parse(pk2.read_file(entry)) if entry != null else null
	root.size = Vector2i(1280, 720)
	await process_frame
	var panels: Control = (load(PANELS_PATH) as GDScript).new(UiBuilder.new(pk2, table))
	root.add_child(panels)
	await process_frame
	var t := func(key: String) -> String: return String(panels.call("_resolve_ui", key, key))
	var lines: Array = []
	panels.stall_system_line.connect(func(text: String, _ty: int) -> void: lines.append(text))
	var c: OpenMarketController = panels.call("open_market_controller")
	var net := FakeNet.new()
	c.net = net
	var P := OpenMarketWindow.Page
	var N := OpenMarketNet

	# Two goods the market takes: one the search has a line for, tradable.
	panels.call("_load_items")
	var items: Dictionary = panels.get("_items")
	var goods: Array = []
	var ticket := -1
	for id in items:
		if items[id].code_name == TICKET_CODE:
			ticket = int(id)
		if goods.size() < 2 and items[id].can_trade and panels.call("_stall").tid_group(id) != 0 and panels.call("item_required_level", id) > 0:
			goods.append(int(id))
	_check(goods.size() == 2, "two goods from the item table (%s)" % str(goods))
	if goods.size() < 2:
		return

	c.world_entered()
	_check(net.take() == [[N.OP_MINE, PackedByteArray()]], "a world entry asks for the own entries")
	var day := 86400
	var now := c.now()
	c.on_packet(N.OP_MINE_RESULT, {"code": 1, "entries": [
		_entry(1, N.ON_SALE, goods[0], 5000000, now + 3 * day),
		_entry(2, N.SOLD, goods[1], 2000000, now + 5 * day + 60),
		_entry(3, N.EXPIRED, goods[0], 700, now + 20 * day)]})
	_check(lines.size() == 3 and lines[0] == N.fill(t.call("UIIT_STT_OPEN_MARKET_SELL"), [panels.call("item_name", goods[1])])
		and lines[1] == N.fill(t.call("UIIT_STT_OPEN_MARKET_DELETE_WARNING"), [panels.call("item_name", goods[1]), 5]),
		"the sold and expired ones are told, and the five days left (%s)" % str(lines))

	root.size = Vector2i(1280, 720)
	await process_frame
	# The search page.
	_check(c.open() == "opened", "the window opens")
	await process_frame
	var w := c.window
	_check(w.size == Vector2(662, 476) and w.text_at(w.CAPTION) == t.call("UIIT_STT_OPEN_MARKET_ITEM_SEARCH"), "662 x 476, the search caption")
	_check(w.control([191]).visible and not w.control([192]).visible and not w.control([193]).visible, "the search page alone")
	for p in 3:
		for i in N.ROWS:
			if w.row(p, i) == null or w.control(w._row_path(p, i) + [w.ROW_PRICE]) == null:
				_check(false, "page %d row %d is built" % [p, i])
	_check(not w.is_enabled(w.WHISPER) and w.combo(0).item_count == 16 and not w.control(w.NAME_GROUP).visible, "Whisper off, 15 classes, no name edit")
	lines.clear()
	w.press_search()
	_check(net.take().is_empty() and lines == [t.call("UIIT_STT_OPEN_MARKET_FIND_ERROR")], "a search needs a type")
	w.choose(0, 1)
	w.choose(1, 1)
	w.choose(2, 3)
	await _click(w.control(w.SEARCH))
	_check(net.take() == [[N.OP_SEARCH, N.encode_search(1, 0, 1, 3, "")]] and not w.is_enabled(w.SEARCH), "Search clicked: the first page, then off")
	var found: Array = []
	for i in 10:
		found.append(_entry(20 + i, N.ON_SALE, goods[i % 2], 1000 * (10 - i), now + day, i + 1, "Seller%d" % i))
	c.on_packet(N.OP_SEARCH_RESULT, {"code": 1, "pages": 2, "entries": found})
	_check(w.row_text(P.SEARCH, 0, w.ROW_NUMBER) == "1" and w.row_text(P.SEARCH, 9, w.ROW_NUMBER) == "10"
		and w.row_text(P.SEARCH, 0, w.ROW_PRICE) == "10,000" and w.row_text(P.SEARCH, 1, w.ROW_COUNT) == "2"
		and w.row_text(P.SEARCH, 0, w.ROW_NAME) == panels.call("item_name", goods[0])
		and w.row_text(P.SEARCH, 0, w.ROW_LEVEL) == str(panels.call("item_required_level", goods[0])), "ten rows")
	w.press_sort(P.SEARCH, w.SORT_PRICE)
	_check(w.row_text(P.SEARCH, 0, w.ROW_PRICE) == "1,000", "by price")
	w.press_sort(P.SEARCH, w.SORT_PRICE)
	_check(w.row_text(P.SEARCH, 0, w.ROW_PRICE) == "10,000", "by price again: turned")
	w.pagers[P.SEARCH].press_index(1)
	_check(net.take() == [[N.OP_SEARCH, N.encode_search(3, 1, 1, 3, "")]], "page 2 is asked for")
	c.on_packet(N.OP_SEARCH_RESULT, {"code": 1, "pages": 2, "entries": [_entry(40, N.ON_SALE, goods[0], 77, now, 1, "Bram")]})
	_check(w.row_text(P.SEARCH, 0, w.ROW_NUMBER) == "11" and w.row_text(P.SEARCH, 1, w.ROW_NUMBER) == "", "its one row is number 11")
	await _click(w.row(P.SEARCH, 0))
	_check(w.is_enabled(w.WHISPER) and w.text_at(w.SELLER_NAME) == "Bram", "a row clicked: its seller, Whisper on")
	w._press_detail(P.SEARCH, 0)
	_check(net.take() == [[N.OP_DETAIL, N.encode_detail(0, "Bram", 40, goods[0])]], "its details are asked for")
	var it := ItemInstance.new()
	it.ref_item_id = goods[0]
	c.on_packet(N.OP_DETAIL_RESULT, {"code": 1, "kind": 0, "seller": "Bram", "pid": 40, "item": it})
	_check(c.instance_at(0) == it and panels.call("_item_instance", c.TIP_SITE, 0) == it, "and the row's help has them")
	await _click(w.control(w.BUY))
	_check(c.box != null and c.box.text_at(c.box.PRICE) == "77" and c.box.text_at(c.box.NAME) == panels.call("item_name", goods[0]), "Buy: the box with its price")
	await _click(c.box.control([3]))
	_check(net.take() == [[N.OP_BUY, N.encode_buy(w.shown[P.SEARCH][0])]], "OK buys it")
	c.on_packet(N.OP_BUY_RESULT, {"code": 1, "pid": 40, "slot": 3, "item": it})
	_check(w.row_text(P.SEARCH, 0, w.ROW_NUMBER) == "", "bought: gone from the page")

	# The registration page.
	await _click(w.control([95]))
	_check(w.page == P.REGISTER and w.text_at(w.CAPTION) == t.call("UIIT_STT_OPEN_MARKET_ITEM_ENTER"), "the registration tab")
	_check(w.row_text(P.REGISTER, 0, w.ROW_STATE).begins_with("43") and w.row_text(P.REGISTER, 1, w.ROW_STATE) == t.call("UIIT_STT_OPEN_MARKET_TIME_OVER")
		and w.row_text(P.REGISTER, 2, w.ROW_NAME) == "", "on sale with its minutes, expired (%s)" % w.row_text(P.REGISTER, 0, w.ROW_STATE))
	_check(w.text_at(w.DEPOSIT_TOTAL).begins_with("50,000 "), "the deposits paid (%s)" % w.text_at(w.DEPOSIT_TOTAL))
	_check(not w.pagers[P.REGISTER].visible, "no page control without a ticket")
	var at := w.row(P.REGISTER, 2).get_global_rect().get_center()
	_check(c.drop_from_bag(4, goods[1], 3, w.row(P.REGISTER, 0).get_global_rect().get_center()) == "not an empty row", "not onto an entry")
	_check(c.drop_from_bag(4, goods[1], 3, at) == "price box", "a bag item on a free row: the price box")
	var b := c.box
	_check(b.text_at(b.COUNT) == "3" and b.text_at(b.PRICE) == "1", "its count, price 1")
	b._on_price_typed("99999999999a")
	_check(b.price() == N.MAX_PRICE, "the price is held to 9,999,999,999")
	b._price.text = "3000000"
	b.press_ok()
	await process_frame
	_check(w.row_text(P.REGISTER, 2, w.ROW_PRICE) == "3,000,000" and w.row_text(P.REGISTER, 2, w.ROW_STATE) == t.call("UIIT_STT_OPEN_MARKET_WAITING")
		and panels.call("exchange_offered", 4), "it waits, its bag slot dimmed")
	_check(c.drop_from_bag(4, goods[1], 3, w.row(P.REGISTER, 3).get_global_rect().get_center()) == "waits already", "not twice")
	await _click(w.control(w.REGISTER))
	_check(c.box != null and "30000" in c.box.text_at(c.box.FEE_TEXT) and (c.box.control(c.box.AGREE) as BaseButton).button_pressed,
		"Register: the fee box, checked (%s)" % (c.box.text_at(c.box.FEE_TEXT) if c.box != null else "none"))
	c.box.show_fee("The deposit comes to [10000] Gold.  The deposit for unsold items are not refundable. Will you register the item(s)?", "(Caution) Unsold items or unsettled Gold amounts will be deleted in 28 days from the date registered.")
	await process_frame
	await process_frame
	var fee_label := c.box.control(c.box.FEE_TEXT).get_node(TwoDtBuilder.TEXT_NODE) as Label
	_check(fee_label.size.x <= c.box.control(c.box.FEE_TEXT).size.x + 1.0 and fee_label.get_line_count() == 2, "a long line wraps in its area (%s, %d lines)" % [fee_label.size, fee_label.get_line_count()])
	lines.clear()
	(c.box.control(c.box.AGREE) as BaseButton).button_pressed = false
	c.box.press_ok()
	_check(net.take().is_empty() and lines == [t.call("UIIT_STT_OPEN_MARKET_CHECKBOX_ERROR")], "unchecked: nothing goes out")
	c.press_register()
	var want := N.encode_register(c.waiting)
	c.box.press_ok()
	_check(net.take() == [[N.OP_REGISTER, want]], "checked: sent")
	var fresh := _entry(5, N.ON_SALE, goods[1], 0, now + 3 * day)
	fresh.deposit = 30000
	fresh.bag_slot = 4
	c.on_packet(N.OP_REGISTER_RESULT, {"code": 1, "entries": [fresh]})
	_check(c.waiting.is_empty() and fresh.price == 3000000 and fresh.count == 3 and not panels.call("exchange_offered", 4)
		and w.row_text(P.REGISTER, 2, w.ROW_NUMBER) == "3" and w.text_at(w.DEPOSIT_TOTAL).begins_with("80,000 "), "put up: an entry now")

	# Taking back.
	await _click(w.row(P.REGISTER, 0))
	_check(c.cancel_mode() == c.CancelMode.ONE_ENTRY, "a selected entry")
	await _click(w.row(P.REGISTER, 0))
	_check(w.selected[P.REGISTER] == -1 and c.cancel_mode() == c.CancelMode.ALL_EXPIRED, "clicked again: let go")
	await _click(w.row(P.REGISTER, 0))
	c.press_cancel()
	_check(panels.call("item_name", goods[0]) in c.box.text_at(c.box.CANCEL_TEXT), "the question names it (%s)" % c.box.text_at(c.box.CANCEL_TEXT))
	c.box.press_ok()
	_check(net.take() == [[N.OP_TAKE_BACK, N.encode_take_back(1)]], "that one is asked back")
	c.on_packet(N.OP_TAKE_BACK_RESULT, {"code": 1, "items": [{"pid": 1, "slot": 0, "item": it}]})
	_check(c.mine.size() == 3 and w.row_text(P.REGISTER, 0, w.ROW_STATE) == t.call("UIIT_STT_OPEN_MARKET_TIME_OVER"), "and leaves the page")
	c.drop_from_bag(6, goods[0], 1, w.row(P.REGISTER, 5).get_global_rect().get_center())
	c.box.press_ok()
	_check(c.waiting.size() == 1 and c.cancel_mode() == c.CancelMode.ALL_WAITING, "one waits")
	await _click(w.control([96]))
	_check(c.waiting.is_empty() and w.page == P.SETTLE, "another tab drops it")

	# Settling.
	_check(w.row_text(P.SETTLE, 0, w.ROW_STATE) == t.call("UIIT_STT_FORT_SMITH_COMPLETE") and w.text_at(w.SALES_TOTAL).begins_with("2,000,000 ")
		and w.text_at(w.FEE_TOTAL).begins_with("40,000 ") and w.text_at(w.DEPOSIT_BACK).begins_with("20,000 ")
		and w.text_at(w.NET_TOTAL).begins_with("1,980,000 "), "the sold one and its figures (%s)" % w.text_at(w.NET_TOTAL))
	c.on_packet(N.OP_NOTICE, {"entries": [{"pid": 5, "ref": goods[1], "status": N.SOLD, "ends": now + 28 * day}]})
	_check(c.entries(true).size() == 2 and w.row_text(P.SETTLE, 1, w.ROW_NUMBER) == "2", "a sale told: it moves here")
	await _click(w.control(w.SETTLE))
	_check(net.take() == [[N.OP_SETTLE, N.encode_settle([2, 5])]] and not w.is_enabled(w.SETTLE), "Settle: both")
	c.on_packet(N.OP_SETTLE_RESULT, {"code": 1, "pids": [2, 5]})
	_check(c.mine.size() == 1 and w.row_text(P.SETTLE, 0, w.ROW_NUMBER) == "" and w.text_at(w.NET_TOTAL).begins_with("0 "), "paid: gone")
	lines.clear()
	c.on_packet(N.OP_SETTLE_RESULT, {"code": 0x701e})
	_check(lines == [t.call("UIIT_STT_OPEN_MARKET_RECEIPTED_ITEM_ERROR")], "a refusal's line")

	# The ticket and the notice window.
	var told: Array = []
	c.ticket_changed.connect(func(ref: int, s: int) -> void: told.append([ref, s]))
	c.on_packet(N.OP_TICKET_BEGIN, {"ref": ticket, "seconds": 1000})
	_check(told == [[ticket, 1000]] and c.guide != null and c.guide.visible, "a ticket: the icon")
	_check(c.places == panels.call("item_param2", ticket) and c.places > 0 and w.pagers[P.SETTLE].visible, "and its %d places as pages" % c.places)
	_check(c.guide.global_position == MinimapButtons.slot_position(panels.get_viewport_rect().size, MinimapButtons.for_host(panels).shown().size()), "after the shown icons")
	c.guide.advance(600)
	_check(c.guide.frame == 0, "still until something happens")
	c.on_packet(N.OP_NOTICE, {"entries": [{"pid": 3, "ref": goods[0], "status": N.EXPIRED, "ends": now + 28 * day}]})
	c.guide.advance(500)
	_check(c.guide.frame == 1, "then it blinks")
	for i in 9:
		c.mine.append(_entry(60 + i, N.ON_SALE, goods[0], 100, now + 120, 1))
	await _click(c.guide)
	var a := c.alarm
	_check(a != null and a.line_text(0).ends_with("(9/%d)" % c.total_places()) and a.line_text(1).ends_with("(0/%d)" % c.total_places())
		and a.line_text(2).ends_with("(1/%d)" % c.total_places()) and a.line_text(3) == "", "clicked: three headers (%s)" % (a.line_text(0) if a != null else ""))
	await _click(a.control([a.FIRST_LINE, a.TOGGLE]))
	_check(a.section == 0 and a.line_text(1).begins_with("- ") and a.line_text(7).begins_with("- ") and a.line_text(8).ends_with("(0/%d)" % c.total_places())
		and a.scroll.max_line == 2 and a.line_text(1, a.MINUTES).begins_with("1 ") or a.line_text(1, a.MINUTES).begins_with("2 "), "a section opened: seven of its nine")
	await _click(a.control([a.FIRST_LINE, a.TOGGLE]))
	_check(a.section == -1 and a.line_text(3) == "", "and closed")
	c.close_alarm()
	_check(not c.guide.blinking, "closed: the blinking stops")
	c.on_packet(N.OP_TICKET_END, {"ref": ticket, "seconds": -1})
	_check(told.back() == [ticket, 0] and not c.guide.visible and c.places == 0, "the ticket's end")

	# Closing.
	net.take()
	_check(c.escape_close() and not c.is_open() and net.take() == [[N.OP_CLOSE, PackedByteArray()]], "Escape closes it: 0x7507")
	c.open()
	var was_open: bool = c.is_open()
	net.take()
	c.drop()
	_check(was_open and not c.is_open() and net.take().is_empty(), "a zone change drops it without a word to the server")
