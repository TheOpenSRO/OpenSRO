extends RefCounted
class_name SpecialtyFlow

const ErrorText = preload("res://scripts/net/error_text.gd")

## Round 801: the specialty trade on the client -- the specialty store's
## buy into the transport, the sale of the transport's goods, the quotation
## list, the trade scale's stars, the leash's and the town's lines and the
## trade-info window. World3D owns one. READ in sro_client.exe unless a line
## says otherwise (docs/protocol/jobs.md, "Specialty trade"):
## - the store line at an NPC whose set holds 0xc opens 0xc, not 1
##   (CIF_NPCTalk::FUN_007020c0 case 1, c:0x7022d6..0x702330: FUN_00534e70
##   on 0xc, then 0x7046 {npc, 0xc});
## - the buy of a good sends 0x7034 type 0x13 {own transport, tab, slot,
##   count, npc} (c:0x7923a0); its 0xB034 names the transport slots the
##   goods went into and the client places them from its own store data
##   (c:0x87eb50, the server sends no item record);
## - the sale sends type 0x14 {transport, slot, count, npc};
## - every refusal goes to the error dispatcher (TradeNet / ErrorText.trade_line);
## - 0x30E7 kind 1: UIIT_MSG_COSERR_TOO_FAR_FROM_TRADECART with 100
##   (c:0x883b10);
## - 0x300C 0x0c01: UIIT_MSG_JSERR_ROBBER_CANT_ENTER_TOWN_WITH_CART (the
##   0x300C handler's default, c:0x874ea0 -> the dispatcher).
## - round 1159: the trade calculator (SpecialtyDealBox) for a good put down on
##   the transport's bag and for the transport's goods put down on the store;
## - round 1159: Sell All asks UIIT_MSG_SPECIALTY_ALLSELL_WINDOW (c:0x7a79f0),
##   and Yes sells the first slot, then the next after each answer, with a box
##   that says so and can cancel (c:0x7a7600, 0x7a70e0; the 0xB034 of type 0x14
##   at c:0x87dd5d). Five seconds without an answer end it (timer 1).

const LIMITS_PATH := "server_dep\\silkroad\\textdata\\maxtradescaledata.txt"
const DEN_ID := 0x0d
const DEN_RATE := 0.75

var world: Node
var hud: HudPanels
var hud_cos: HudCos
## The open specialty store: its NPC's unique id and code, 0 / "" when none.
var store_npc := 0
var store_code := ""
var trade_info_box: TradeInfoBox

## Round 866 (lane AX): the connections to NetClient (an autoload, it
## outlives the world); World3D cuts them as it leaves the tree (detach).
var _links := SignalLinks.new()

func _init(w: Node, h: HudPanels, c: HudCos) -> void:
	world = w
	hud = h
	hud_cos = c
	h.specialty_buy_hook = buy
	# Round 841: the store's companion -- the transport's window, not the bag --
	# while the 0xc lock holds (store_opened .. store_closed; c:0x79dbd0).
	h.specialty_lock = func() -> bool: return store_npc != 0
	_links.link(NetClient.trade_result, _on_result)
	_links.link(NetClient.trade_scale_changed, func(_s: int) -> void: _refresh_cos())
	_links.link(NetClient.trade_prices, func(_p: Dictionary) -> void: _refresh_cos())
	_links.link(NetClient.trade_leash, _on_leash)
	_links.link(NetClient.trade_info, _on_info)

## Round 866 (lane AX): the world is leaving the tree; nothing here is
## called again (SignalLinks).
func detach() -> void:
	_links.cut()

func _text(key: String, fallback: String) -> String:
	return String(world.call("_resolve_any_text", key, fallback))

func _syslog(text: String, type: int = HudSystemMessage.TYPE_ALWAYS) -> void:
	world.call("_log_system", text, type)

## The 0xB046 of 0xc: the store is the specialty store.
func store_opened(npc_uid: int, code: String) -> void:
	store_npc = npc_uid
	store_code = code
	_refresh_cos()

func store_closed() -> void:
	store_npc = 0
	store_code = ""
	if _ask_box != null and is_instance_valid(_ask_box):
		_ask_box.close()
	_ask_box = null
	if deal_box != null:
		deal_box.finish()
	if _selling != 0:
		end_sell_all()
	_refresh_cos()

## A right click on a slot of the transport's bag while the store is open
## (CIFSlotWithHelp::vslot_033 -> c:0x7a6e00). True when taken.
func slot_used(uid: int, slot: int) -> bool:
	var d: CosNet.Data = NetClient.cos_own.get(uid)
	if store_npc == 0 or d == null or not d.items.has(slot):
		return false
	var it: ItemInstance = d.items[slot]
	sell_from(uid, slot, it.ref_item_id, maxi(1, it.count))
	return true

## The player's own transport: its uid and data, or [0, null].
func own_transport() -> Array:
	for uid in NetClient.cos_own:
		var d: CosNet.Data = NetClient.cos_own[uid]
		if d.kind == CosNet.KIND_TRANSPORT:
			return [int(uid), d]
	return [0, null]

## HudPanels._do_buy's hook: a good bought at the specialty store goes into
## the transport. True when taken.
func buy(item_id: int, count: int) -> bool:
	if store_npc == 0:
		return false
	var row := hud.item_row(item_id)
	if row == null or not SpecialtyNet.is_good(Array(row.type_ids)):
		return false
	var at := hud.shop_good_position(item_id)
	if at.x < 0:
		return false
	var t := own_transport()
	print("TRADE: buy item %d x%d at tab %d slot %d (transport %d)" % [item_id, count, at.x, at.y, t[0]])
	NetClient.send_specialty_buy(int(t[0]), at.x, at.y, count, store_npc)
	return true

var deal_box: SpecialtyDealBox
var _limits: Variant = null

## A good of the store put down on the transport's bag. True when taken.
func buy_dialog(item_id: int) -> bool:
	var row := hud.item_row(item_id)
	if store_npc == 0 or row == null or not SpecialtyNet.is_good(Array(row.type_ids)):
		return false
	if _busy():
		return true
	var unit := hud.shop_unit_price(item_id)
	if unit <= 0:
		return true
	var d := {"buying": true, "unit": unit, "stack": maxi(1, row.max_stack), "start": maxi(1, row.max_stack)
		if row.max_stack > 1 else SpecialtyDealBox.SINGLE_START}
	@warning_ignore("integer_division")
	d["most"] = hud.carried_gold() / unit
	var t := own_transport()
	d["limits"] = trade_limits()
	d["gold_min"] = hud.gold_min_at(int(world.get("_player_level")))
	if t[1] != null:
		d["capacity"] = (t[1] as CosNet.Data).inv_size
		d["rarity"] = int(world.call("_cos_rarity", (t[1] as CosNet.Data).ref_id))
	_open_deal(row, d, func(q: int) -> void: buy(item_id, q))
	return true

## Goods put down on the store from the transport's bag.
func sell_from(uid: int, slot: int, item_id: int, qty: int) -> void:
	var row := hud.item_row(item_id)
	if store_npc == 0 or row == null or _busy():
		return
	var ids: PackedByteArray = world.get("_talk_ids")
	var den := ids.has(DEN_ID)
	var price := hud.goods_price(item_id)
	var d := {"buying": false, "unit": price, "stack": maxi(1, row.max_stack), "start": qty,
		"most": mini(qty, maxi(1, row.max_stack)), "den": den,
		"sell_unit": int(price * DEN_RATE) if den else int(NetClient.trade_prices_now.get(item_id, price))}
	var npc := store_npc
	_open_deal(row, d, func(q: int) -> void:
		print("TRADE: sell transport slot %d x%d to npc %d" % [slot, q, npc])
		NetClient.send_specialty_sell(uid, slot, q, npc))

func _open_deal(row: ItemTableReader.Item, d: Dictionary, send: Callable) -> void:
	deal_box = SpecialtyDealBox.new()
	if not deal_box.build_deal(hud.job_builder(), hud.item_display_name(row), d):
		deal_box.free()
		deal_box = null
		return
	deal_box.deal_requested.connect(send)
	deal_box.progress_due.connect(func() -> void:
		_open_progress("UIIT_MSG_SPECIALTY_ALLBUY_PROGRESS_WINDOW", "You are currently purchasing special goods.",
			func() -> void:
				if deal_box != null:
					deal_box.finish()))
	deal_box.ended.connect(func() -> void:
		deal_box = null
		_close_progress())
	hud.add_child(deal_box)
	deal_box.centre_on(hud.get_viewport_rect().size)

func trade_limits() -> PackedInt64Array:
	if _limits == null:
		var bytes: PackedByteArray = world.call("_media_bytes", LIMITS_PATH)
		_limits = SpecialtyDealBox.parse_limits(bytes)
	return _limits

# --- Sell All -----------------------------------------------------------------

var _ask_box: PartyMatchConfirm
var _progress_box: PartyMatchConfirm
var _selling := 0
## Changed by every sale sent and every end, so that a timer that is late does
## nothing.
var _sale_serial := 0

func _busy() -> bool:
	return deal_box != null or _selling != 0

## The transport window's Sell All.
func sell_all(uid: int) -> void:
	if store_npc == 0 or _busy() or (_ask_box != null and is_instance_valid(_ask_box)):
		return
	_ask_box = PartyMatchConfirm.new()
	if not _ask_box.build(hud.job_builder(), _text("UIIT_MSG_SPECIALTY_ALLSELL_WINDOW",
			"Sell all special goods in the inventory of transportation?")):
		_ask_box.free()
		_ask_box = null
		return
	_ask_box.name = "SellAllQuestion"
	_ask_box.confirmed.connect(func() -> void:
		_ask_box = null
		start_sell_all(uid))
	_ask_box.declined.connect(func() -> void: _ask_box = null)
	hud.add_child(_ask_box)
	_ask_box.centre_on(hud.get_viewport_rect().size)

func start_sell_all(uid: int) -> void:
	if store_npc == 0 or _busy():
		return
	_selling = uid
	if _sell_next():
		_open_progress("UIIT_MSG_SPECIALTY_ALLSELL_PROGRESS_WINDOW", "You are currently selling special goods.",
			end_sell_all)

## Sells the first slot that holds goods; false when none is left.
func _sell_next() -> bool:
	var d: CosNet.Data = NetClient.cos_own.get(_selling)
	var slots: Array = d.items.keys() if d != null and store_npc != 0 else []
	if slots.is_empty():
		end_sell_all()
		return false
	slots.sort()
	var it: ItemInstance = d.items[slots[0]]
	_sale_serial += 1
	var serial := _sale_serial
	world.get_tree().create_timer(SpecialtyDealBox.TIMEOUT).timeout.connect(func() -> void:
		if serial == _sale_serial:
			end_sell_all())
	print("TRADE: sell all, slot %d x%d" % [int(slots[0]), it.count])
	NetClient.send_specialty_sell(_selling, int(slots[0]), maxi(1, it.count), store_npc)
	return true

func end_sell_all() -> void:
	_selling = 0
	_sale_serial += 1
	_close_progress()

## The box that says what goes on: MsgBoxSimple with Cancel alone (style 2).
func _open_progress(key: String, fallback: String, on_cancel: Callable) -> void:
	_close_progress()
	_progress_box = hud.open_cancel_box(_text(key, fallback), "TradeProgress")
	if _progress_box != null:
		_progress_box.declined.connect(on_cancel)

func _close_progress() -> void:
	if _progress_box != null and is_instance_valid(_progress_box) and not _progress_box.is_queued_for_deletion():
		_progress_box.close()
	_progress_box = null

func _on_result(d: Dictionary) -> void:
	if d.is_empty():
		return
	if not bool(d.get("ok", false)):
		var code := int(d.get("code", 0))
		var line := ErrorText.trade_line(code, world.get("_ui_text_table"))
		print("TRADE: refused, code 0x%x (%s)" % [code, line if line != "" else "no message in the client"])
		if line != "":
			_syslog(line)
		if deal_box != null and deal_box.dealing:
			deal_box.finish()   # READ: the reply's 2 closes it (c:0x74e1d0)
		return
	var uid := int(d["cos"])
	var data: CosNet.Data = NetClient.cos_own.get(uid)
	if data == null:
		return
	match int(d["type"]):
		SpecialtyNet.TYPE_BUY:
			var item_id := hud.shop_item_at(int(d["tab"]), int(d["slot"]))
			for dest in d.get("dests", []):
				var it := ItemInstance.new()
				it.ref_item_id = item_id
				it.is_equipment = false
				it.count = int(d["count"])
				it.creator = NetClient.job_alias
				it.slot = int(dest)
				data.items[int(dest)] = it
			if deal_box != null and bool(deal_box.deal.get("buying", false)):
				deal_box.answered(int(d["count"]))
		SpecialtyNet.TYPE_SELL:
			var slot := int(d["slot"])
			var it: ItemInstance = data.items.get(slot)
			if it != null:
				it.count -= int(d["count"])
				if it.count <= 0:
					data.items.erase(slot)
			if deal_box != null and not bool(deal_box.deal.get("buying", false)):
				deal_box.answered(int(d["count"]))
			elif _selling == uid:
				_sell_next()
	_refresh_cos()

func _refresh_cos() -> void:
	if hud_cos != null:
		hud_cos.refresh_trade()

func _on_leash(kind: int) -> void:
	if kind != 1:
		return
	var fmt := _text("UIIT_MSG_COSERR_TOO_FAR_FROM_TRADECART", "A character cannot move if he is %d m away from his transport.")
	_syslog(fmt.replace("%d", str(SpecialtyNet.LEASH_METRES)))

## 0x300C's words the trade sends (0x0c01).
func on_notice_word(word: int) -> bool:
	if word != SpecialtyNet.NOTICE_ROBBER_CART_TOWN:
		return false
	_syslog(_text("UIIT_MSG_JSERR_ROBBER_CANT_ENTER_TOWN_WITH_CART",
		"Thieves are not permitted to enter Safe Zones with transports active!"))
	return true

# --- The trade-info window ---------------------------------------------------------

## The talk line 0x39 (UIIT_PAG_SPECIAL_PRICE_CONDITION_INFO) opens it with no
## request (c:0x79e510).
func open_trade_info() -> void:
	if trade_info_box != null and is_instance_valid(trade_info_box):
		trade_info_box.close()
	trade_info_box = TradeInfoBox.new()
	var npcs: Array = world.call("_special_npc_ids")
	if not trade_info_box.build_info(hud.job_builder(), npcs, func(ref: int) -> String:
			return String(world.call("_special_npc_store_name", ref)),
			func(item: int) -> String: return String(world.call("_trade_item_name", item)),
			func(item: int) -> String: return String(world.call("_trade_item_origin", item))):
		trade_info_box.queue_free()
		trade_info_box = null
		return
	trade_info_box.refresh_requested.connect(func(ref: int) -> void: NetClient.send_trade_info(ref))
	hud.open_job_box(trade_info_box)

func _on_info(rows: Array) -> void:
	if trade_info_box != null and is_instance_valid(trade_info_box):
		trade_info_box.set_rows(rows)
