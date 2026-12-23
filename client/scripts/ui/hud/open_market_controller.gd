extends RefCounted
class_name OpenMarketController

## Round 1046: the consignment market's client side (docs/protocol/open_market.md;
## c: sro_client.exe, READ unless marked): the player's own entries and ticket,
## the window's life, its boxes and the wire.
##
## - The keeper's line (0xB046 {1, 0x23}) opens the window on the search page
##   with nothing found; closing it sends 0x7507. Moving is left to the server.
## - The own entries are asked for once a world entry (0x750E) and kept: those
##   on sale and expired are the registration page's, the sold ones the
##   settlement page's. Each sold or expired one, and one with 10, 5, 2 or 1
##   days left, is told in the chat (c:0x8a38a0).
## - Registering (c:0x5de8f0, 0x5e34c0): a bag item put on a free row opens the
##   price box; it then waits on the page, its bag slot dimmed, until Register
##   sends all of them after the fee box. Any redraw of the page drops them.
## - Cancel (c:0x5dfad0): the selected row, else every waiting item, else every
##   expired entry, after a question.
## - Settlement (c:0x5d92e0) pays every sold entry at once.
## - A ticket (0x3530) gives pages of ten more places; its number is the item's
##   Param2, and 0x3532 ends it.

const TIP_SITE := "open_market"
const DAY := 86400
const WARN_DAYS := [10, 5, 2, 1]
const TICKET_PLACES := [20, 30, 50]
enum CancelMode { ONE_WAITING, ALL_WAITING, ONE_ENTRY, ALL_EXPIRED }

var panels
## NetClient, or a test's stand-in.
var net = null
var window: OpenMarketWindow = null
var alarm: OpenMarketAlarm = null
var guide: OpenMarketGuide = null
var box: OpenMarketBox = null
## The player's entries in the order the server gave them, and the waiting items.
var mine: Array = []
var waiting: Array = []
var register_page := 0
var settle_page := 0
## The running ticket's places (0 none), item and end.
var places := 0
var ticket_ref := -1
## The server's clock less this machine's, in seconds (OURS: 0).
var clock_offset := 0
var _buying: OpenMarketNet.Entry = null

## A ticket began, went on or ended: {ref, seconds}; seconds 0 at the end.
signal ticket_changed(ref: int, seconds: int)

func _init(hud_panels) -> void:
	panels = hud_panels

func _net():
	if net != null:
		return net
	var tree := Engine.get_main_loop() as SceneTree
	return tree.root.get_node_or_null("/root/NetClient") if tree != null else null

func _send(op: int, body: PackedByteArray = PackedByteArray()) -> void:
	var n = _net()
	if n != null:
		n.open_market_send(op, body)

func is_open() -> bool:
	return window != null and is_instance_valid(window)

func now() -> int:
	return int(Time.get_unix_time_from_system()) + clock_offset

## The archive's text, or for the four lines it has no English for, OURS.
const TEXTS := {
	"UIIT_MSG_OPEN_MARKET_ENTER": "The registration fee is [%d] gold in total.",
	"UIIT_MSG_OPEN_MARKET_WARNING": "(Note) Unsold items and unsettled gold are deleted 28 days after the sale ends.",
	"UIIT_STT_OPEN_MARKET_TEMP_ENTER_CANCEL": "Take [%s] off the registration pending list?",
	"UIIT_STT_OPEN_MARKET_ENTER_CANCEL": "Will you cancel the registration of [%s]?",
}

func _text(key: String) -> String:
	var text: String = panels._resolve_ui(key, "").strip_edges()
	return text if text != "" else String(TEXTS.get(key, ""))

func _say(key: String, args: Array = []) -> void:
	var line := OpenMarketNet.fill(_text(key), args)
	if line != "":
		panels.stall_system_line.emit(line, HudSystemMessage.TYPE_ALWAYS)

## A refusal's text (category 34); a code without one shows nothing.
func say_code(code: int) -> void:
	var line := _text(String(OpenMarketNet.CODE_TEXTS.get(code, "")))
	print("OpenMarket: refused 0x%x '%s'" % [code, line])
	if line != "":
		panels.stall_system_line.emit(line, HudSystemMessage.TYPE_GAME)

# --- the window -------------------------------------------------------------------------------

func open() -> String:
	if is_open():
		window.move_to_front()
		return "already open"
	var w := OpenMarketWindow.new(panels._builder)
	w.name = "Window_openmarket"
	panels.add_child(w)
	if not w.build_window():
		panels.remove_child(w)
		w.queue_free()
		_send(OpenMarketNet.OP_CLOSE)
		return "no window"
	window = w
	w.item_icon = func(ref: int) -> Texture2D: return panels._item_icon(ref)
	w.item_name = func(ref: int) -> String: return panels.item_name(ref)
	w.item_level = func(ref: int) -> int: return panels.item_required_level(ref)
	w.repairable = func(it) -> bool: return panels.stall_network_repairable(it)
	w.now = now
	w.slot_shown.connect(_on_slot_shown)
	w.page_opened.connect(_on_page_opened)
	w.search_requested.connect(func(mode: int, page: int, group: int, degree: int) -> void:
		_send(OpenMarketNet.OP_SEARCH, OpenMarketNet.encode_search(mode, page, group, degree, "")))
	w.system_line.connect(_say)
	w.buy_pressed.connect(_on_buy_pressed)
	w.whisper_pressed.connect(func(seller: String) -> void: panels._party_match_whisper(seller))
	w.register_pressed.connect(press_register)
	w.cancel_pressed.connect(press_cancel)
	w.settle_pressed.connect(press_settle)
	w.detail_pressed.connect(func(p: int, e: OpenMarketNet.Entry) -> void:
		var kind := OpenMarketNet.KIND_SEARCH if p == OpenMarketWindow.Page.SEARCH else OpenMarketNet.KIND_MINE
		_send(OpenMarketNet.OP_DETAIL, OpenMarketNet.encode_detail(kind, e.seller if kind == OpenMarketNet.KIND_SEARCH else "", e.pid, e.ref)))
	w.closed.connect(close)
	w.pagers[OpenMarketWindow.Page.REGISTER].page_changed.connect(func(p: int) -> void:
		register_page = p
		draw_register())
	w.pagers[OpenMarketWindow.Page.SETTLE].page_changed.connect(func(p: int) -> void:
		settle_page = p
		draw_settle())
	register_page = 0
	settle_page = 0
	w.on_create(panels.stall_network_tree())
	w.set_gold(panels.carried_gold())
	w.show()
	w.place_centred()
	w.move_to_front()
	print("OpenMarket: window opened, %d own entries, %d places" % [mine.size(), total_places()])
	return "opened"

func close() -> void:
	if not is_open():
		return
	_send(OpenMarketNet.OP_CLOSE)
	drop()

## The window gone without a word to the server (a new world, a lost link).
func drop() -> void:
	_drop_waiting()
	_drop_box()
	if is_open():
		if window.get_parent() != null:
			window.get_parent().remove_child(window)
		window.queue_free()
	window = null
	_buying = null

func _drop_box() -> void:
	if box != null and is_instance_valid(box):
		box.close()
	box = null

func _drop_waiting() -> void:
	if waiting.is_empty():
		return
	waiting = []
	panels.redraw_bag()

## The first arrival of a character in the world: its own entries are asked
## for.
func world_entered() -> void:
	_send(OpenMarketNet.OP_MINE)

func _on_page_opened(p: int) -> void:
	_drop_waiting()
	match p:
		OpenMarketWindow.Page.SEARCH:
			window.draw_found()
		OpenMarketWindow.Page.REGISTER:
			draw_register()
		OpenMarketWindow.Page.SETTLE:
			draw_settle()
	window.set_gold(panels.carried_gold())

func gold_changed(gold: int) -> void:
	if is_open():
		window.set_gold(gold)

# --- the own entries ---------------------------------------------------------------------------

func total_places() -> int:
	return OpenMarketNet.ROWS + places

func entries(sold: bool) -> Array:
	return mine.filter(func(e) -> bool: return (e.status == OpenMarketNet.SOLD) == sold)

func _page_of(list: Array, page: int) -> Array:
	for i in list.size():
		list[i].number = i + 1
	return list.slice(page * OpenMarketNet.ROWS, (page + 1) * OpenMarketNet.ROWS)

func _set_pager(p: int, page: int) -> int:
	# READ: the pages are the ticket's places / 10, and no page control is
	# drawn without a ticket. OURS: the ticket's ten free places count too, and
	# pages stay while entries fill them, so none is out of reach.
	var list := entries(p == OpenMarketWindow.Page.SETTLE)
	var pages := maxi(ceili(total_places() / float(OpenMarketNet.ROWS)) if places > 0 else 1,
		ceili(list.size() / float(OpenMarketNet.ROWS)))
	page = clampi(page, 0, pages - 1)
	window.pagers[p].visible = pages > 1
	window.pagers[p].set_page(page, pages)
	return page

## The registration page anew; the waiting items are dropped first unless
## `keep` (c:0x5dda80).
func draw_register(keep: bool = false) -> void:
	if not keep:
		_drop_waiting()
	if not is_open():
		return
	register_page = _set_pager(OpenMarketWindow.Page.REGISTER, register_page)
	var list := entries(false)
	window.draw_rows(OpenMarketWindow.Page.REGISTER, _page_of(list, register_page) + waiting)
	var total := 0
	for e in list:
		total += e.deposit
	window.set_deposit_total(total)

func draw_settle() -> void:
	if not is_open():
		return
	settle_page = _set_pager(OpenMarketWindow.Page.SETTLE, settle_page)
	var list := entries(true)
	window.draw_rows(OpenMarketWindow.Page.SETTLE, _page_of(list, settle_page))
	var sales := 0
	var fees := 0
	var deposits := 0
	for e in list:
		sales += e.price
		fees += e.fee
		deposits += e.deposit
	window.set_totals(sales, fees, deposits)

func _changed() -> void:
	draw_register()
	draw_settle()
	_fill_alarm()

func _own(pid: int) -> OpenMarketNet.Entry:
	for e in mine:
		if e.pid == pid:
			return e
	return null

## 0xB50E.
func on_mine(d: Dictionary) -> void:
	if int(d.get("code", 0)) != 1:
		say_code(int(d.get("code", 0)))
		return
	mine = []
	for e in d["entries"]:
		if e.status > OpenMarketNet.EXPIRED:
			continue
		mine.append(e)
		if e.status == OpenMarketNet.ON_SALE:
			continue
		var item: String = panels.item_name(e.ref)
		_say("UIIT_STT_OPEN_MARKET_SELL" if e.status == OpenMarketNet.SOLD else "UIIT_STT_OPEN_MARKET_SELL_TIME_OVER", [item])
		_blink()
		var days := int((e.ends - now()) / DAY)
		if days in WARN_DAYS:
			_say("UIIT_STT_OPEN_MARKET_DELETE_WARNING", [item, days])
	print("OpenMarket: %d own entries" % mine.size())
	_changed()

## 0x350D.
func on_notice(list: Array) -> void:
	for n in list:
		var e := _own(int(n["pid"]))
		var item: String = panels.item_name(int(n["ref"]))
		print("OpenMarket: entry %d is now %d" % [int(n["pid"]), int(n["status"])])
		match int(n["status"]):
			OpenMarketNet.SOLD, OpenMarketNet.EXPIRED:
				_say("UIIT_STT_OPEN_MARKET_SELL" if n["status"] == OpenMarketNet.SOLD else "UIIT_STT_OPEN_MARKET_SELL_TIME_OVER", [item])
				_blink()
				if e != null:
					e.status = int(n["status"])
					e.ends = int(n["ends"])
			OpenMarketNet.GONE:
				_say("UIIT_STT_OPEN_MARKET_ITEM_DELETE", [item])
				mine.erase(e)
	_changed()

# --- registering --------------------------------------------------------------------------------

## A bag slot whose item waits on the page (dimmed there).
func holds_bag_slot(slot: int) -> bool:
	for w in waiting:
		if w.bag_slot == slot:
			return true
	return false

## A bag item put down on the window at `at`.
func drop_from_bag(slot: int, item_id: int, count: int, at: Vector2) -> String:
	if not is_open() or window.page != OpenMarketWindow.Page.REGISTER:
		return "not the registration page"
	var row := window.row_at(at)
	if row < 0:
		return "not a row"
	if holds_bag_slot(slot):
		return "waits already"
	if entries(false).slice(register_page * OpenMarketNet.ROWS).size() + waiting.size() >= OpenMarketNet.ROWS:
		_say("UIIT_STT_OPEN_MARKET_ADD_ENTERD_ERROR")
		return "the page is full"
	if row < window.shown[OpenMarketWindow.Page.REGISTER].size():
		return "not an empty row"
	var refusal: int = panels.exchange_item_refusal(slot, item_id)
	if refusal != 0:
		panels.exchange_code_message(refusal)
		return "refused 0x%x" % refusal
	var types: Array = panels.item_type_ids(item_id)
	var group: int = panels._stall().tid_group(item_id)
	# OURS: an item the search's table has no line for is refused here, not
	# only by the server.
	if group == 0 or (types.size() >= 3 and types[0] == 3 and types[1] == 3 and types[2] == 8):
		say_code(OpenMarketNet.CODE_ITEM_KIND)
		return "not a kind the market takes"
	var w := OpenMarketNet.Waiting.new()
	w.bag_slot = slot
	w.ref = item_id
	w.count = count
	w.group = group
	w.item = panels._item_instance("bag", slot) as ItemInstance
	var b := _show_box(OpenMarketBox.Kind.PRICE)
	if b == null:
		return "no box"
	b.show_item(panels._item_icon(item_id), panels.item_name(item_id), count, 1)
	b.confirmed.connect(func(price: int) -> void:
		w.price = price
		_add_waiting(w))
	return "price box"

func _add_waiting(w: OpenMarketNet.Waiting) -> void:
	if not is_open() or window.page != OpenMarketWindow.Page.REGISTER or holds_bag_slot(w.bag_slot):
		return
	waiting.append(w)
	draw_register(true)
	panels.redraw_bag()

func press_register() -> void:
	if panels.alchemy_window() != null:
		_say("UIIT_STT_OPEN_MARKET_SELL_IMPOSSIBLE")
		return
	if waiting.is_empty():
		return
	var fee := 0
	for w in waiting:
		fee += OpenMarketNet.fee_of(w.price)
	var b := _show_box(OpenMarketBox.Kind.CONFIRM)
	if b == null:
		return
	b.show_fee(OpenMarketNet.fill(_text("UIIT_MSG_OPEN_MARKET_ENTER"), [fee]), _text("UIIT_MSG_OPEN_MARKET_WARNING"))
	b.confirmed.connect(func(agreed: int) -> void:
		if agreed == 0:
			_say("UIIT_STT_OPEN_MARKET_CHECKBOX_ERROR")
		elif not waiting.is_empty():
			_send(OpenMarketNet.OP_REGISTER, OpenMarketNet.encode_register(waiting)))

## 0xB508.
func on_registered(d: Dictionary) -> void:
	if int(d.get("code", 0)) != 1:
		say_code(int(d.get("code", 0)))
		return
	for e in d["entries"]:
		for w in waiting:
			if w.bag_slot == e.bag_slot:
				e.price = w.price
				e.count = w.count
		mine.append(e)
	print("OpenMarket: %d put up, %d own entries" % [(d["entries"] as Array).size(), mine.size()])
	_changed()
	panels.refresh_bag_after_exchange()

# --- taking back ----------------------------------------------------------------------------------

func cancel_mode() -> int:
	var what = window.selected_what(OpenMarketWindow.Page.REGISTER) if is_open() else null
	if what is OpenMarketNet.Entry:
		return CancelMode.ONE_ENTRY
	if what is OpenMarketNet.Waiting:
		return CancelMode.ONE_WAITING
	return CancelMode.ALL_WAITING if not waiting.is_empty() else CancelMode.ALL_EXPIRED

func press_cancel() -> void:
	var mode := cancel_mode()
	var what = window.selected_what(OpenMarketWindow.Page.REGISTER)
	var b := _show_box(OpenMarketBox.Kind.CANCEL)
	if b == null:
		return
	const KEYS := {
		CancelMode.ONE_WAITING: "UIIT_STT_OPEN_MARKET_TEMP_ENTER_CANCEL",
		CancelMode.ALL_WAITING: "UIIT_STT_OPEN_MARKET_TEMP_ENTER_CANCEL_ALL",
		CancelMode.ONE_ENTRY: "UIIT_STT_OPEN_MARKET_ENTER_CANCEL",
		CancelMode.ALL_EXPIRED: "UIIT_STT_OPEN_MARKET_ENTER_CANCEL_ALL",
	}
	b.show_question(OpenMarketNet.fill(_text(KEYS[mode]), [panels.item_name(what.ref)] if what != null else []))
	b.confirmed.connect(func(_v: int) -> void: _cancel(mode, what))

func _cancel(mode: int, what) -> void:
	match mode:
		CancelMode.ONE_WAITING:
			waiting.erase(what)
			draw_register(true)
			panels.redraw_bag()
		CancelMode.ALL_WAITING:
			draw_register()
		CancelMode.ONE_ENTRY:
			_send(OpenMarketNet.OP_TAKE_BACK, OpenMarketNet.encode_take_back(what.pid))
		CancelMode.ALL_EXPIRED:
			_send(OpenMarketNet.OP_TAKE_BACK, OpenMarketNet.encode_take_back())

## 0xB509.
func on_taken_back(d: Dictionary) -> void:
	if int(d.get("code", 0)) != 1:
		say_code(int(d.get("code", 0)))
		return
	for i in d["items"]:
		mine.erase(_own(int(i["pid"])))
	_changed()
	panels.refresh_bag_after_exchange()

# --- buying ----------------------------------------------------------------------------------------

func _on_buy_pressed(e: OpenMarketNet.Entry) -> void:
	var b := _show_box(OpenMarketBox.Kind.BUY)
	if b == null:
		return
	b.show_item(panels._item_icon(e.ref), panels.item_name(e.ref), e.count, e.price)
	b.confirmed.connect(func(_v: int) -> void:
		_buying = e
		_send(OpenMarketNet.OP_BUY, OpenMarketNet.encode_buy(e)))

## 0xB50A.
func on_bought(d: Dictionary) -> void:
	var e := _buying
	_buying = null
	if int(d.get("code", 0)) != 1:
		say_code(int(d.get("code", 0)))
		return
	_say("UIIT_STT_OPEN_MARKET_SELL_COMMODITY", [panels.item_name((d["item"] as ItemInstance).ref_item_id)])
	if is_open() and e != null:
		window.remove_found(e)
	panels.refresh_bag_after_exchange()

# --- settling ---------------------------------------------------------------------------------------

func press_settle() -> void:
	var pids: Array = entries(true).map(func(e) -> int: return e.pid)
	if pids.is_empty():
		return
	window.settle_sent()
	_send(OpenMarketNet.OP_SETTLE, OpenMarketNet.encode_settle(pids.slice(0, 255)))

## 0xB50B.
func on_settled(d: Dictionary) -> void:
	if int(d.get("code", 0)) != 1:
		say_code(int(d.get("code", 0)))
		return
	for pid in d["pids"]:
		mine.erase(_own(int(pid)))
	_changed()
	panels.refresh_bag_after_exchange()

# --- searching and an entry's item -------------------------------------------------------------------

## 0xB50C.
func on_searched(d: Dictionary) -> void:
	if int(d.get("code", 0)) != 1:
		say_code(int(d.get("code", 0)))
		if is_open():
			window.awaiting = false
		return
	print("OpenMarket: found %d on this page of %d" % [(d["entries"] as Array).size(), int(d["pages"])])
	if is_open():
		window.on_found(d)

## 0xB506.
func on_detail(d: Dictionary) -> void:
	if int(d.get("code", 0)) != 1:
		say_code(int(d.get("code", 0)))
		return
	if not is_open():
		return
	var search := int(d["kind"]) == OpenMarketNet.KIND_SEARCH
	var e := window.find_found(String(d["seller"]), int(d["pid"])) if search else _own(int(d["pid"]))
	if e != null:
		e.item = d["item"]
		window.refresh_entry(OpenMarketWindow.Page.SEARCH if search else OpenMarketWindow.Page.REGISTER, e)

## A row's icon: the item help and the item's own effects.
func _on_slot_shown(p: int, i: int, host: Control, ref: int, item: ItemInstance) -> void:
	var icon := host.get_node_or_null("Icon") as Control
	if ref < 0:
		panels._set_item_tip(host, -1)
		panels._set_item_slot_fx(icon, -1)
		return
	panels._set_item_tip(host, ref, TIP_SITE, p * OpenMarketNet.ROWS + i)
	panels._set_item_slot_fx(icon, ref, item)
	var vp := host.get_viewport() if host.is_inside_tree() else null
	if vp != null and host.is_visible_in_tree() and vp.gui_get_hovered_control() == host:
		panels._show_item_tip(host)

## The item a row's help shows, null until its details came.
func instance_at(slot: int) -> Object:
	if not is_open() or slot < 0:
		return null
	var list: Array = window.shown[slot / OpenMarketNet.ROWS]
	var i := slot % OpenMarketNet.ROWS
	return list[i].item if i < list.size() else null

# --- the ticket and the notice window ------------------------------------------------------------------

## 0x3530 and 0x3531.
func on_ticket(d: Dictionary, began: bool) -> void:
	if d.is_empty():
		return
	ticket_ref = int(d["ref"])
	ticket_changed.emit(ticket_ref, int(d["seconds"]))
	if not began:
		return
	var n: int = panels.item_param2(ticket_ref)
	places = n if n in TICKET_PLACES else 0
	if guide == null or not is_instance_valid(guide):
		guide = OpenMarketGuide.new(panels._builder)
		guide.clicked.connect(open_alarm)
		panels.add_child(guide)
	panels.place_open_market_guide(guide)
	guide.visible = true
	print("OpenMarket: ticket %d, %d more places, %d s" % [ticket_ref, places, int(d["seconds"])])
	_changed()

## 0x3532.
func end_ticket() -> void:
	if ticket_ref < 0:
		return
	ticket_changed.emit(ticket_ref, 0)
	ticket_ref = -1
	places = 0
	register_page = 0
	settle_page = 0
	if guide != null and is_instance_valid(guide):
		guide.visible = false
		guide.set_blinking(false)
	close_alarm()
	_changed()

func _blink() -> void:
	if guide != null and is_instance_valid(guide) and guide.visible:
		guide.set_blinking(true)

func open_alarm() -> void:
	if alarm != null and is_instance_valid(alarm):
		close_alarm()
		return
	var a := OpenMarketAlarm.new(panels._builder)
	a.name = "Window_openmarketalarm"
	panels.add_child(a)
	if not a.build_window():
		a.queue_free()
		return
	alarm = a
	a.item_name = func(ref: int) -> String: return panels.item_name(ref)
	a.now = now
	a.closed.connect(close_alarm)
	a.show()
	a.place_centred()
	a.move_to_front()
	_fill_alarm()

func close_alarm() -> void:
	if alarm != null and is_instance_valid(alarm):
		alarm.hide()
		alarm.queue_free()
		if guide != null and is_instance_valid(guide):
			guide.set_blinking(false)
	alarm = null

func _fill_alarm() -> void:
	if alarm != null and is_instance_valid(alarm):
		alarm.set_entries(mine, total_places())

func _show_box(kind: int) -> OpenMarketBox:
	_drop_box()
	var b := OpenMarketBox.new(panels._builder, kind)
	b.name = "OpenMarketBox"
	if not b.build_box():
		b.free()
		return null
	panels.add_child(b)
	b.show()
	b.place_centred()
	b.move_to_front()
	box = b
	return b

## Escape: the box first, then the notice window, then the market.
func escape_close() -> bool:
	if box != null and is_instance_valid(box) and not box.is_queued_for_deletion():
		_drop_box()
		return true
	if alarm != null and is_instance_valid(alarm):
		close_alarm()
		return true
	if is_open():
		close()
		return true
	return false

# --- the wire -------------------------------------------------------------------------------------------

## Every market packet, decoded (NetClient.open_market).
func on_packet(op: int, d: Dictionary) -> void:
	match op:
		OpenMarketNet.OP_MINE_RESULT:
			on_mine(d)
		OpenMarketNet.OP_REGISTER_RESULT:
			on_registered(d)
		OpenMarketNet.OP_TAKE_BACK_RESULT:
			on_taken_back(d)
		OpenMarketNet.OP_BUY_RESULT:
			on_bought(d)
		OpenMarketNet.OP_SETTLE_RESULT:
			on_settled(d)
		OpenMarketNet.OP_SEARCH_RESULT:
			on_searched(d)
		OpenMarketNet.OP_DETAIL_RESULT:
			on_detail(d)
		OpenMarketNet.OP_CLOSE_RESULT:
			if int(d.get("code", 0)) != 1:
				say_code(int(d.get("code", 0)))
		OpenMarketNet.OP_NOTICE:
			on_notice(d["entries"])
		OpenMarketNet.OP_TICKET_BEGIN, OpenMarketNet.OP_TICKET_TIME:
			on_ticket(d, op == OpenMarketNet.OP_TICKET_BEGIN)
		OpenMarketNet.OP_TICKET_END:
			end_ticket()
