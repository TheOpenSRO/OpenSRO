extends Control
class_name StoreMessageBox

## The original's confirm boxes for the NPC store and the warehouse (round 726,
## lane B of the NPC GUI epic; docs/protocol/npc_gui.md §4 and
## docs/protocol/message_box.md). Each box is built from the client's own
## layouts in Media.pk2, not drawn by this client. READ from sro_client.exe
## unless a line says otherwise.
##
## **Buy** is `CItemMallConfirmBuy` (`ifinventory.txt` "ConfirmBuy", ID 400,
## frame `msgbox2_window_`, `Rect 95,111,327,155`), whose controls come from
## `resinfo\ifitemmallconfirmbuy.txt` "Create" (RENEWAL branch). Its price
## row is a `CIFItemMallConfirmSlot` (`resinfo\ifitemmallconfirmslot.txt`
## "Create", the path at 0xdc92f8, loaded by 0x7c1f30) that
## `FUN_007c3f70` adds for each price kind the good carries:
## - the row's rect starts at {0, 80, 327, 22}; the gold kind (flag 1) moves
##   it +20 (0x14) to y 100 and grows the window and its background (ID 4)
##   by 22 (0x16), so 327x177 with the background 295x128;
## - the row's label is `UIIT_CTL_WARENETWORK_RESULT_PRICE`, its unit
##   `UIIT_STT_GOLD`, its edit the count times the unit price as "%I64d"
##   (0x7c1a80 case 0 and its tail): no thousands separators;
## - Buy (61) and Cancel (62) are moved to (x+82, y+h-40) and (x+170, y+h-40)
##   (0x7c47ef..0x7c4871), so (82, 137) and (170, 137) in the box.
##
## **Sell, buy back, deposit, withdraw** are `CIFMessageBox` mode 6,
## `MsgBoxStoreConfirm` in `resinfo\ifmessagebox.txt` (RENEWAL only). The
## purpose (0x63ea80, jump table 0x63ff38 indexed by purpose - 1) sets:
## - the size 327x175 (`push 0xaf; push 0x147` before slot 0x54, 0x63eb94 and
##   its three twins) and the title `UIIT_STT_CONFIRM_BOX`;
## - OK's caption: `UIIT_STT_SELL` (2), `UIIT_STT_RE_BUY_OBJECT` (0x14),
##   `UIIT_STT_DEPOSIT` (5, 0x10 guild), `UIIT_STT_WITHDRAW` (6, 0x11);
##   Cancel's `UIIT_CTL_CANCEL` (0xd9b83c) in every purpose;
## - the spin buttons (IDs 81 / 82) hidden for buy back, deposit and withdraw
##   (`push 1; push 0x51 / 0x52` GetControl, then slot 0x5c with ebx = 0),
##   kept for sell;
## - for withdraw only, the "Price" label (ID 86, +0x898) and the item name
##   (ID 79, +0x818) hidden (0x63ee85..0x63ee9f). The member map is 0x640300
##   (73 +0x814 icon, 83 +0x800 OK, 84 +0x804 Cancel, 79 +0x818 name, 85 +0x880
##   price, 80 +0x888 count, 78 +0x88c "Quantity", 75 +0x890, 77 +0x894,
##   86 +0x898 "Price", 87 +0x89c "Gold"). That the original shows a withdraw
##   box without the item's name is what the code says; no screenshot of it
##   was available to confirm it.
##
## **Warehouse gold** is mode 3, `MsgBoxStoreMoney`, in the box the inventory
## creates at 308x148 (`FUN_006af530`: 0x134 x 0x94). Purpose 3 deposits
## (OK `UIIT_STT_DEPOSIT`), 4 withdraws (`UIIT_STT_WITHDRAW`); the purpose
## puts `interface\icon\moneyicon.ddj` on the icon, captions NAME1
## `UIIT_STT_DEPOSITMONEY` / `UIIT_STT_WITHDRAWMONEY`, strips the amount
## edit's art, moves it to (0x79, 0x42) in the box and sizes it 121x24, and
## hides IDs 8, 9 and 2 (0x63ef90..0x63f00a; message_box.md). The openers
## (deposit 0x6b2800, withdraw 0x6b29f0) then put `icon\mini_gold_icon.ddj`
## on the icon over the purpose's (which is not in Media.pk2), hide "Unit"
## (ID 4), prefill the amount "0", enforce no minimum, cap it at min(the
## balance, 1,000,000,000) and focus it (round 726 review).
##
## A CIFMessageBox also builds its file's "Create" first (GDR_MSGBOX_BG at
## 16,40), which its resize (0x63b420) sizes to (width - 32, height - 56);
## its title static sits at (10, 11), the width less 21 wide, 12 high
## (round 711's review, PartyInvitePopup).
##
## **Where a box appears** (READ). Every inventory box is a new one: each
## open destroys the last (`FUN_006aef20` -> 0xba0e40) and creates it again
## at 308x148 (`FUN_006af530`), which `FUN_00798b70` (0x6af59a) moves to (screen width
## / 2 - 308 / 2, screen height / 2 - 148 / 2) -- integer halves of the
## rect's (x, y, w, h) at +0x40, the size SetSize 0xb91a40 writes to
## +0x48/+0x4c. The purpose's resize to 327x175 (vslot 21 -> 0x652970)
## keeps that corner, so a store/warehouse box sits off-centre by the
## difference. CItemMallConfirmBuy's Create (0x7c5650) adds its rows
## (0x7c3f70) and then centres itself (0x798b70 at 0x7c5d3c, after 0x7c3f70 at 0x7c5c63) at its own
## final size. `screen_position` computes both.
##
## The deposit fee is the item reference's +0xcc times the count (0x6b1002,
## READ), which round 728 takes from itemdata's KeepingFee, column 30
## (INFERRED from the schema's name).
##
## OURS (not read): that a box is not modal; an item count typed below 1 is
## held to 1.
##
## **Every one of these boxes drags by its top band** (round 939). The
## CIFMessageBox modes (2 the exchange's item, 3 the gold and stall boxes, 5
## the split, 6 sell / buy back / deposit / withdraw) carry the
## CIFDragableArea every CIFMessageBox's Create adds (c:0x63e46e -> 0xba20b0
## at c:0x63e486, laid out by c:0x63b420 on each resize: (10, 0), the width
## less 21, 0x22 high; PartyMatchBox's drag strip has the reading), and
## CItemMallConfirmBuy's Create adds the same one itself (c:0x7c56a5..
## 0x7c56c3: class 0xeea6bc, ID 0x191, rect (0xa, 0, width - 0x15, 0x22) from
## the window's rect as created; its price rows only make it taller).

enum Kind { BUY, SELL, BUY_BACK, DEPOSIT, WITHDRAW, GOLD_DEPOSIT, GOLD_WITHDRAW, DIVIDE, EXCHANGE_ITEM, EXCHANGE_GOLD,
	STALL_REGISTER, STALL_PRICE, STALL_BUY, DROP_GOLD }

const MSGBOX_LAYOUT := "resinfo\\ifmessagebox.txt"
const CONFIRM_BUY_LAYOUT := "resinfo\\ifitemmallconfirmbuy.txt"
const CONFIRM_SLOT_LAYOUT := "resinfo\\ifitemmallconfirmslot.txt"
const FRAME := "interface\\messagebox\\msgbox2_window_"
## The icon the gold purposes set (0x63eedd), which both gold openers then
## replace with the gold coin (0x6b299c..0x6b29d5 / 0x6b2b68, `push 0xda76f8`,
## the icon's vslot 0x34): only the second is ever seen (round 726 review).
const MONEY_ICON := "interface\\icon\\moneyicon.ddj"
const GOLD_ICON := "icon\\mini_gold_icon.ddj"
## The gold boxes' cap (0x3b9aca00): an amount is at most min(the balance,
## this), deposit 0x6b295b..0x6b298a, withdraw 0x6b2bb6..0x6b2bf5 (READ).
const GOLD_CAP := 1000000000
## The names `config\define.txt` defines that these layouts test (READ, the
## file in Media.pk2; npc_gui.md §0).
const DEFINES := ["RENEWAL_SHOP_SYSTEM", "RESTORE_SOLDITEM_INSHOP", "EUROPE_SYSTEM", "UI_UPDATE_2009_FIRST"]

## The size the inventory creates its message box at (0x134 x 0x94), which
## places it (see above).
const INVENTORY_BOX_CREATE_SIZE := Vector2i(308, 148)
const STORE_CONFIRM_SIZE := Vector2(327, 175)
const STORE_MONEY_SIZE := Vector2(308, 148)
## Mode 5's own size (0x6400c8: push 0xb7, push 0x12c, slot 0x54; READ).
const DIVIDE_SIZE := Vector2(300, 183)
const CONFIRM_BUY_BASE := Vector2(327, 155)
## The price row: {0, 80, 327, 22} moved +20 for the gold kind; the window
## and its background grow by 22.
const CONFIRM_ROW_Y := 100
const CONFIRM_ROW_GROWTH := 22
const CONFIRM_BUTTON_X := [82, 170]
const CONFIRM_BUTTON_FROM_BOTTOM := 40
## The gold box's amount edit, moved and sized by the purpose.
const MONEY_EDIT_RECT := Rect2(121, 66, 121, 24)

## OK pressed: the count (or the gold amount) the box held.
signal confirmed(count: int)
## Cancel pressed.
signal cancelled

var kind: int = Kind.BUY
var count := 1
## The least the count may be: 1, except the gold boxes', whose edit enforces
## no minimum (`0x634ff0(0)`, 0x6b2b31) and opens at "0" (READ).
var min_count := 1
var max_count := 1
## The store's tax rate the sell box's price takes off (0x63bd60:
## P - ftol(P * rate), rate = the tax line's short / 100.0, set by the sell
## fill at 0x6b0871..0x6b0896 when 0x703fc0() holds). 0 until the store's
## tax data reaches the client (OPEN, lane C: npc_gui.md OPEN 1).
var tax_rate := 0.0
## The unit price the price field multiplies (buy, sell); -1 shows no price.
var unit_price := -1
## A fixed price shown whatever the count (deposit, withdraw).
var fixed_price := -1

var _builder: UiBuilder
var _count_edit: LineEdit
var _price_edit: LineEdit
var _root: Control

## Builds the box. `opts`: "icon" (Texture2D), "name" (String), "count",
## "min", "max" (ints), "unit_price", "fixed_price" (ints), "stackable"
## (bool, deposit/withdraw), "tax_rate" (float, sell). False if a layout is
## missing.
func build(builder: UiBuilder, box_kind: int, opts: Dictionary = {}) -> bool:
	_builder = builder
	kind = box_kind
	min_count = int(opts.get("min", 1))
	max_count = maxi(min_count, int(opts.get("max", 1)))
	count = clampi(int(opts.get("count", 1)), min_count, max_count)
	# Round 834: the exchange's gold box writes "1" whatever its maximum
	# (c:0x6b2ce5); OK holds the amount to the maximum (_on_ok).
	if box_kind == Kind.EXCHANGE_GOLD:
		count = int(opts.get("count", 1))
	tax_rate = float(opts.get("tax_rate", 0.0))
	unit_price = int(opts.get("unit_price", -1))
	fixed_price = int(opts.get("fixed_price", -1))
	mouse_filter = Control.MOUSE_FILTER_STOP
	var ok := false
	match kind:
		Kind.BUY:
			ok = _build_confirm_buy(opts)
		Kind.SELL, Kind.BUY_BACK, Kind.DEPOSIT, Kind.WITHDRAW:
			ok = _build_store_confirm(opts)
		Kind.GOLD_DEPOSIT, Kind.GOLD_WITHDRAW, Kind.EXCHANGE_GOLD, Kind.DROP_GOLD:
			ok = _build_store_money(opts)
		Kind.EXCHANGE_ITEM:
			ok = _build_exchange_item(opts)
		Kind.DIVIDE:
			ok = _build_divide(opts)
		Kind.STALL_REGISTER, Kind.STALL_PRICE, Kind.STALL_BUY:
			ok = _build_stall(opts)
	if ok:
		add_drag_strip()
	if kind == Kind.STALL_REGISTER or kind == Kind.STALL_PRICE or kind == Kind.STALL_BUY:
		return ok
	_refresh_price()
	return ok

# --- CItemMallConfirmBuy ------------------------------------------------------

## Round 844 lane G part 2: a guild store good's GP cost and its row.
var gp_unit_price := 0
var _gp_edit: LineEdit
## Round 865 stage 3: an honor store good's honor-point cost and its row
## (c:0x7c43ed `test bl,0x20` -> 0x7c1a80 kind 5: UIIT_STT_TC_HONOR_POINT /
## UIIT_STT_SILKMALL_P_POINT, the package's cost +0x30; READ), after the GP
## row's place, one more CONFIRM_ROW_GROWTH.
var honor_unit_price := 0
var _honor_edit: LineEdit
## Round 1040: the arena coins a good of the arena's exchanger costs, the
## last row (c:0x7c4758 `test ebx,0x400` -> 0x7c1a80 kind 10:
## UIIT_MSG_ARENA_HONORMEDAL / UIIT_STT_UNIT).
var coin_unit_price := 0
var _coin_edit: LineEdit

func _build_confirm_buy(opts: Dictionary) -> bool:
	# Round 844 lane G part 2: a second row for a GP price (c:0x7c4276 `test
	# bl,0x8`, 0x7c1a80 kind 3: UIIT_STT_GUILD_POINT / UIIT_STT_GUILD_POINT_GP,
	# the count times the cost, one more CONFIRM_ROW_GROWTH).
	gp_unit_price = int(opts.get("gp_unit_price", 0))
	honor_unit_price = int(opts.get("honor_unit_price", 0))
	coin_unit_price = int(opts.get("coin_unit_price", 0))
	var rows := 1 + (1 if gp_unit_price > 0 else 0) + (1 if honor_unit_price > 0 else 0) + (1 if coin_unit_price > 0 else 0)
	var box_size := CONFIRM_BUY_BASE + Vector2(0, CONFIRM_ROW_GROWTH * rows)
	_set_box_size(box_size)
	_add_frame(box_size)
	var layout := _builder.load_layout(CONFIRM_BUY_LAYOUT, PackedStringArray(DEFINES), true) if _builder != null else null
	if layout == null:
		return false
	_root = _builder.build_section(layout, "Create")
	if _root == null:
		return false
	add_child(_root)
	var bg := _root.get_node_or_null("GDR_ITEMMALL_CONFIRM_BUY_BG") as Control
	if bg != null:
		var r := _authored(bg)
		_place(bg, Rect2(r.position, r.size + Vector2(0, CONFIRM_ROW_GROWTH * rows)))
	var slot_layout := _builder.load_layout(CONFIRM_SLOT_LAYOUT, PackedStringArray(DEFINES), true)
	if slot_layout != null:
		var row := _builder.build_section(slot_layout, "Create")
		if row != null:
			row.name = "PriceRow"
			row.position = Vector2(0, CONFIRM_ROW_Y)
			row.size = Vector2(box_size.x, CONFIRM_ROW_GROWTH)
			add_child(row)
			_static_text(row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_1"), _text("UIIT_CTL_WARENETWORK_RESULT_PRICE", "Price"))
			_static_text(row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_2"), _text("UIIT_STT_GOLD", "Gold"))
			_price_edit = _readonly(row.get_node_or_null("GDR_ITEMMALL_CONFIRM_EDIT"))
			UiBuilder.settle_authored_rects(row)
		if gp_unit_price > 0:
			var gp_row := _builder.build_section(slot_layout, "Create")
			if gp_row != null:
				gp_row.name = "GPRow"
				gp_row.position = Vector2(0, CONFIRM_ROW_Y + CONFIRM_ROW_GROWTH)
				gp_row.size = Vector2(box_size.x, CONFIRM_ROW_GROWTH)
				add_child(gp_row)
				_static_text(gp_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_1"), _text("UIIT_STT_GUILD_POINT", "Guild point (GP)"))
				_static_text(gp_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_2"), _text("UIIT_STT_GUILD_POINT_GP", "GP"))
				_gp_edit = _readonly(gp_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_EDIT"))
				UiBuilder.settle_authored_rects(gp_row)
		if honor_unit_price > 0:
			var honor_row := _builder.build_section(slot_layout, "Create")
			if honor_row != null:
				honor_row.name = "HonorRow"
				honor_row.position = Vector2(0, CONFIRM_ROW_Y + CONFIRM_ROW_GROWTH * (rows - 1 - (1 if coin_unit_price > 0 else 0)))
				honor_row.size = Vector2(box_size.x, CONFIRM_ROW_GROWTH)
				add_child(honor_row)
				_static_text(honor_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_1"), _text("UIIT_STT_TC_HONOR_POINT", "Honor Point"))
				_static_text(honor_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_2"), _text("UIIT_STT_SILKMALL_P_POINT", "P"))
				_honor_edit = _readonly(honor_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_EDIT"))
				UiBuilder.settle_authored_rects(honor_row)
		if coin_unit_price > 0:
			var coin_row := _builder.build_section(slot_layout, "Create")
			if coin_row != null:
				coin_row.name = "CoinRow"
				coin_row.position = Vector2(0, CONFIRM_ROW_Y + CONFIRM_ROW_GROWTH * (rows - 1))
				coin_row.size = Vector2(box_size.x, CONFIRM_ROW_GROWTH)
				add_child(coin_row)
				_static_text(coin_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_1"), _text("UIIT_MSG_ARENA_HONORMEDAL", "Arena Coin"))
				_static_text(coin_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_STA_2"), _text("UIIT_STT_UNIT", "Unit"))
				_coin_edit = _readonly(coin_row.get_node_or_null("GDR_ITEMMALL_CONFIRM_EDIT"))
				UiBuilder.settle_authored_rects(coin_row)
	_icon(_root.get_node_or_null("GDR_ITEMMALL_CONFIRM_BUY_ITEM_ICON"), opts.get("icon"))
	var name_edit := _readonly(_root.get_node_or_null("GDR_ITEMMALL_CONFIRM_EDIT_ITEM_NAME"))
	if name_edit != null:
		name_edit.text = String(opts.get("name", ""))
	_count_edit = _root.get_node_or_null("GDR_ITEMMALL_CONFIRM_EDIT_COUNT") as LineEdit
	_wire_count(_count_edit)
	var stackable := max_count > 1
	_wire_spin(_root.get_node_or_null("GDR_ITEMMALL_CONFIRM_SPINBTN_UP"), 1, stackable)
	_wire_spin(_root.get_node_or_null("GDR_ITEMMALL_CONFIRM_SPINBTN_DOWN"), -1, stackable)
	var y := box_size.y - CONFIRM_BUTTON_FROM_BOTTOM
	_wire_ok(_root.get_node_or_null("GDR_ITEMMALL_CONFIRM_BTN_BUY"), Vector2(CONFIRM_BUTTON_X[0], y), _text("UIIT_STT_BUY", "Buy"))
	_wire_cancel(_root.get_node_or_null("GDR_ITEMMALL_CONFIRM_BTN_CANCEL"), Vector2(CONFIRM_BUTTON_X[1], y), _text("UIIS_CTL_CANCEL", "Cancel"))
	UiBuilder.settle_authored_rects(_root)
	return true

# --- CIFMessageBox mode 6, MsgBoxStoreConfirm ---------------------------------

func _build_store_confirm(opts: Dictionary) -> bool:
	_set_box_size(STORE_CONFIRM_SIZE)
	_add_frame(STORE_CONFIRM_SIZE)
	var layout := _message_box_base(STORE_CONFIRM_SIZE)
	if layout == null:
		return false
	_root = _builder.build_section(layout, "MsgBoxStoreConfirm")
	if _root == null:
		return false
	add_child(_root)
	_icon(_root.get_node_or_null("GDR_MBS_CONFIRM_BUY_ITEM_ICON"), opts.get("icon"))
	var name_edit := _readonly(_root.get_node_or_null("GDR_MBS_CONFIRM_EDIT_ITEM_NAME"))
	if name_edit != null:
		name_edit.text = String(opts.get("name", ""))
	_price_edit = _readonly(_root.get_node_or_null("GDR_MBS_CONFIRM_EDIT_PRICE"))
	_count_edit = _root.get_node_or_null("GDR_MBS_CONFIRM_EDIT_COUNT") as LineEdit
	_wire_count(_count_edit)
	var spins := kind == Kind.SELL
	_wire_spin(_root.get_node_or_null("GDR_MBS_CONFIRM_SPINBTN_UP"), 1, spins)
	_wire_spin(_root.get_node_or_null("GDR_MBS_CONFIRM_SPINBTN_DOWN"), -1, spins)
	# An item that does not stack: the deposit and withdraw fills (0x6b0e90,
	# 0x6b15b0) call 0x63bc80(3), which hides the count (80, +0x888), its
	# "Quantity" (78, +0x88c), its black square (75, +0x890) and tile (77,
	# +0x894) -- map 0x640300. The sell fill does not (READ, round 726 review).
	if (kind == Kind.DEPOSIT or kind == Kind.WITHDRAW) and not bool(opts.get("stackable", true)):
		for hidden in ["GDR_MBS_CONFIRM_EDIT_COUNT", "GDR_MBS_CONFIRM_STA_COUNT",
				"GDR_MBS_CONFIRM_BUY_BLACKSQUARE_6", "GDR_MBS_CONFIRM_EDIT_BG6"]:
			var g := _root.get_node_or_null(hidden) as CanvasItem
			if g != null:
				g.visible = false
	# Buy back, deposit and withdraw OR style 0x81 into the count edit
	# (0x635150(0x81): 0x63ed10, 0x63ed90, 0x63ee1b): 0x01 lets only the
	# digits through, 0x80 drops Backspace (CIFEdit WM_CHAR 0x637290,
	# 0x63748c). Sell and withdraw focus it (0x635030(1)); deposit leaves it
	# unfocused (0x635030(0)). READ; whether the deposit count can be changed
	# at all is not settled.
	if kind == Kind.BUY_BACK or kind == Kind.DEPOSIT or kind == Kind.WITHDRAW:
		_drop_backspace(_count_edit)
	if kind == Kind.SELL or kind == Kind.WITHDRAW:
		_focus_later(_count_edit)
	if kind == Kind.WITHDRAW:
		for hidden in ["GDR_MBS_CONFIRM_STA_PRICE", "GDR_MBS_CONFIRM_EDIT_ITEM_NAME"]:
			var n := _root.get_node_or_null(hidden) as CanvasItem
			if n != null:
				n.visible = false
	var ok_key := "UIIT_STT_SELL"
	var ok_fallback := "Sell"
	match kind:
		Kind.BUY_BACK:
			ok_key = "UIIT_STT_RE_BUY_OBJECT"
			ok_fallback = "Buy back"
		Kind.DEPOSIT:
			ok_key = "UIIT_STT_DEPOSIT"
			ok_fallback = "Deposit"
		Kind.WITHDRAW:
			ok_key = "UIIT_STT_WITHDRAW"
			ok_fallback = "Take"
	_wire_ok(_root.get_node_or_null("GDR_MBS_CONFIRM_BTN_SELL"), Vector2(-1, -1), _text(ok_key, ok_fallback))
	_wire_cancel(_root.get_node_or_null("GDR_MBS_CONFIRM_BTN_CANCEL"), Vector2(-1, -1), _text("UIIT_CTL_CANCEL", "Cancel"))
	UiBuilder.settle_authored_rects(_root)
	return true

# --- CIFMessageBox mode 3, MsgBoxStoreMoney -----------------------------------

func _build_store_money(opts: Dictionary) -> bool:
	_set_box_size(STORE_MONEY_SIZE)
	_add_frame(STORE_MONEY_SIZE)
	var layout := _message_box_base(STORE_MONEY_SIZE)
	if layout == null:
		return false
	_root = _builder.build_section(layout, "MsgBoxStoreMoney")
	if _root == null:
		return false
	add_child(_root)
	var deposit := kind == Kind.GOLD_DEPOSIT
	# Round 893: the drop's box (purpose 9, c:0x6b2620) is the exchange's
	# (purpose 8) but for its "0" (as the deposit's) and ID 2 hidden too:
	# purpose 9 (c:0x63f239) captions as 8 does and then runs purpose 3's
	# path (exchange_boxes.md C).
	var drop := kind == Kind.DROP_GOLD
	var exchange := kind == Kind.EXCHANGE_GOLD or drop
	var icon_tex: Texture2D = _builder.load_texture(GOLD_ICON) if _builder != null else null
	_icon(_root.get_node_or_null("GDR_MBS_STATIC_ICON"), icon_tex)
	var name1 := _text("UIIT_STT_DEPOSITMONEY", "Deposit") if deposit else _text("UIIT_STT_WITHDRAWMONEY", "Taken")
	if exchange:
		name1 = _text("UIIT_STT_AMOUNT_MONEY", "Amount")
	_money_caption(name1)
	# 8, 9 and 2 by the purpose; 4, "Unit" (+0x88c), by both openers right
	# after 0x63bc80(2) (0x6b28a8..0x6b28b3, READ round 726 review). Round
	# 834, purpose 8 (exchange_boxes.md C): 8 and 9 by the purpose, 11 (the
	# price edit) by the shared prologue, 4 by the opener; 2 stays, empty.
	var hide_list := ["GDR_MBS_STATIC_PRICET1", "GDR_MBS_STATIC_NAME2", "GDR_MBS_STATIC_PRICE", "GDR_MBS_STATIC_AMOUNT"]
	if exchange:
		hide_list = ["GDR_MBS_STATIC_PRICET1", "GDR_MBS_STATIC_NAME2", "GDR_MBS_EDIT_PRICE", "GDR_MBS_STATIC_AMOUNT"]
	if drop:
		hide_list.append("GDR_MBS_STATIC_PRICE")
	for hidden in hide_list:
		var n := _root.get_node_or_null(hidden) as CanvasItem
		if n != null:
			n.visible = false
	_count_edit = _root.get_node_or_null("GDR_MBS_EDIT_AMOUNT") as LineEdit
	_fit_amount_unit()
	if _count_edit != null:
		# The purpose strips the edit's own art (message_box.md): the ClientRect
		# insets stay, the picture goes.
		for style in ["normal", "focus", "read_only"]:
			var old := _count_edit.get_theme_stylebox(style)
			var sb := StyleBoxEmpty.new()
			if old != null:
				sb.content_margin_left = old.content_margin_left
				sb.content_margin_right = old.content_margin_right
			# The ClientRect's 5 + 5 vertical insets plus Godot's line height
			# would hold the edit above the 24 the purpose sizes it to; with
			# them dropped Godot centres the line in the 24, where the
			# insets put it (INFERRED: CIFEdit draws at the inset's top).
			_count_edit.add_theme_stylebox_override(style, sb)
		_place(_count_edit, MONEY_EDIT_RECT)
	_wire_count(_count_edit)
	# Both openers focus the amount (0x635030(1), 0x6b2afa).
	_focus_later(_count_edit)
	var ok_caption := _text("UIIT_STT_DEPOSIT", "Deposit") if deposit else _text("UIIT_STT_WITHDRAW", "Take")
	if exchange:
		ok_caption = _text("UIIT_CTL_CONFIRM", "Confirm")
	_wire_ok(_root.get_node_or_null("GDR_MBS_BTN_OK"), Vector2(-1, -1), ok_caption)
	_wire_cancel(_root.get_node_or_null("GDR_MBS_BTN_CANCEL"), Vector2(-1, -1), _text("UIIT_CTL_CANCEL", "Cancel"))
	UiBuilder.settle_authored_rects(_root)
	return true

# --- CIFMessageBox mode 2, MsgBoxStore: the exchange's item (round 834) -------
## The item a bag slot offers to the exchange (c:0x6b1980, purpose 7;
## docs/protocol/exchange_boxes.md B, READ): mode 2 MsgBoxStore at 308x148,
## the title UIIT_STT_CONFIRM_BOX; the RENEWAL mileage controls (50, 51, 52)
## hidden by the mode's binder; purpose 7: OK UIIT_CTL_CONFIRM, Cancel
## UIIT_CTL_CANCEL, NAME2 hidden, nothing moved; the icon and the name
## (NAME1); the price field empty between "Price" and "Gold" (vslot 12 writes
## "" for purpose 7, c:0x63d69a). The count: a stacking item opens at its
## stack, held to it, "Unit" shown and focused; anything else at 1, no
## maximum, not focused (INFERRED: "Unit" hidden then). OK sends only a
## count above 0; the count gates and is not sent (c:0x6b504e -> 0x7034
## {4, slot}). `opts`: "icon", "name", "stack" (0 when it does not stack).
func _build_exchange_item(opts: Dictionary) -> bool:
	_set_box_size(STORE_MONEY_SIZE)
	_add_frame(STORE_MONEY_SIZE)
	var layout := _message_box_base(STORE_MONEY_SIZE)
	if layout == null:
		return false
	_root = _builder.build_section(layout, "MsgBoxStore")
	if _root == null:
		return false
	add_child(_root)
	_icon(_root.get_node_or_null("GDR_MBS_STATIC_ICON"), opts.get("icon"))
	_money_caption(String(opts.get("name", "")))
	_static_text(_root.get_node_or_null("GDR_MBS_STATIC_PRICE"), "")
	var stack := int(opts.get("stack", 0))
	var hide_list := ["GDR_MBS_BTN_MILEAGEINPUT", "GDR_MBS_EDIT_MILEAGE", "GDR_MBS_STATIC_MILEAGE", "GDR_MBS_STATIC_NAME2"]
	if stack <= 0:
		hide_list.append("GDR_MBS_STATIC_AMOUNT")
	for hidden in hide_list:
		var n := _root.get_node_or_null(hidden) as CanvasItem
		if n != null:
			n.visible = false
	_count_edit = _root.get_node_or_null("GDR_MBS_EDIT_AMOUNT") as LineEdit
	_fit_amount_unit()
	min_count = 0
	if stack > 0:
		max_count = stack
		count = stack
	else:
		max_count = 0x7fffffff
		count = 1
	if _count_edit != null:
		_count_edit.text = str(count)
	_wire_count(_count_edit)
	if stack > 0:
		_focus_later(_count_edit)
	_wire_ok(_root.get_node_or_null("GDR_MBS_BTN_OK"), Vector2(-1, -1), _text("UIIT_CTL_CONFIRM", "Confirm"))
	_wire_cancel(_root.get_node_or_null("GDR_MBS_BTN_CANCEL"), Vector2(-1, -1), _text("UIIT_CTL_CANCEL", "Cancel"))
	UiBuilder.settle_authored_rects(_root)
	return true

# --- CIFMessageBox mode 3, MsgBoxStoreMoney: the stall's boxes (round 839) ---
## The stall's register, price and buy boxes (READ, docs/protocol/stall.md
## "The windows"): mode 3 MsgBoxStoreMoney in the inventory's 308x148 box.
## - Register (c:0x6b1ce0, purpose 10): title UIIT_STT_CONFIRM_BOX, OK
##   UIIT_CTL_STALL_REGISTER, Cancel; NAME2 (+0x81c) and the price static
##   (ID 9) hidden, the price edit (11) shown; the icon and the name; the
##   count "%d" of the stack, held to it (1 for one that does not stack);
##   the price "1", at least 1, at most 9,999,999,999 (c:0x634f20
##   (0x2540BE3FF)), focused. OK sends 0x70BA type 2.
## - Price (c:0x6ba440, purpose 10 on the stall window): the same, the count
##   and the price prefilled with the slot's (plain digits, 0x64db50(p, 0)).
##   OK sends 0x70BA type 1.
## - Buy (c:0x6b2070, purpose 11): title UIIT_STT_AGREEMENT_BOX, OK
##   UIIT_STT_BUY; the count the stack, the price the slot's, shown and
##   focused. OK sends 0x70B4. OURS: the buy box's price edit is not typed in
##   (the price is the seller's; what the original does with an edited one
##   is not read).
## `opts`: "icon", "name", "stack", "price".
## The price the box holds when OK is pressed (the stall's boxes).
var price_value := 1
const STALL_MAX_PRICE := 9999999999

func _build_stall(opts: Dictionary) -> bool:
	_set_box_size(STORE_MONEY_SIZE)
	_add_frame(STORE_MONEY_SIZE)
	var buy := kind == Kind.STALL_BUY
	var layout := _message_box_base(STORE_MONEY_SIZE, "UIIT_STT_AGREEMENT_BOX" if buy else "UIIT_STT_CONFIRM_BOX",
		"Agreement window" if buy else "Confirmation window")
	if layout == null:
		return false
	_root = _builder.build_section(layout, "MsgBoxStoreMoney")
	if _root == null:
		return false
	add_child(_root)
	_icon(_root.get_node_or_null("GDR_MBS_STATIC_ICON"), opts.get("icon"))
	_money_caption(String(opts.get("name", "")))
	for hidden in ["GDR_MBS_STATIC_NAME2", "GDR_MBS_STATIC_PRICE"]:
		var n := _root.get_node_or_null(hidden) as CanvasItem
		if n != null:
			n.visible = false
	var stack := maxi(1, int(opts.get("stack", 1)))
	min_count = 1
	max_count = stack
	count = stack
	_count_edit = _root.get_node_or_null("GDR_MBS_EDIT_AMOUNT") as LineEdit
	_fit_amount_unit()
	_wire_count(_count_edit)
	if buy and _count_edit != null:
		_readonly(_count_edit)
	_price_edit = _root.get_node_or_null("GDR_MBS_EDIT_PRICE") as LineEdit
	price_value = clampi(int(opts.get("price", 1)), 0 if buy else 1, STALL_MAX_PRICE)
	if _price_edit != null:
		_price_edit.visible = true
		_price_edit.text = str(price_value)
		if buy:
			_price_edit.editable = false
			_price_edit.add_theme_color_override("font_uneditable_color", _price_edit.get_theme_color("font_color"))
		else:
			_price_edit.text_changed.connect(_on_price_typed)
		if not buy:
			_focus_later(_price_edit)
	var ok_caption := _text("UIIT_STT_BUY", "Buy") if buy else _text("UIIT_CTL_STALL_REGISTER", "Register")
	_wire_ok(_root.get_node_or_null("GDR_MBS_BTN_OK"), Vector2(-1, -1), ok_caption)
	_wire_cancel(_root.get_node_or_null("GDR_MBS_BTN_CANCEL"), Vector2(-1, -1), _text("UIIT_CTL_CANCEL", "Cancel"))
	UiBuilder.settle_authored_rects(_root)
	return true

## The price edit: digits only, held to 1..9,999,999,999 (the original's
## edit clamps with its bounds, c:0x634f20 / 0x634ff0).
func _on_price_typed(text: String) -> void:
	var digits := ""
	for ch in text:
		if ch >= "0" and ch <= "9":
			digits += ch
	if digits.length() > 10:
		digits = digits.substr(0, 10)
	if digits != text:
		_price_edit.text = digits
		_price_edit.caret_column = digits.length()
	if digits == "":
		return
	price_value = clampi(int(digits), 1, STALL_MAX_PRICE)
	if str(price_value) != digits:
		_price_edit.text = str(price_value)
		_price_edit.caret_column = _price_edit.text.length()

# --- CIFMessageBox mode 5, MsgBoxDivideCount (round 728) ---------------------
## Splitting a stack, opened by Shift+click on a bag stack (0x681903 ->
## 0x6b3fa0, READ). Mode 5 (0x640020) builds the section at 300x183, titles
## the box `UIIT_STT_INPUT_BOX` ("Input window") and maps 11 +0x814 the icon,
## 12 +0x818 the name board, 15 +0x904 the retained count, 17 +0x900 the
## edit, 220 +0x800 OK, 221 +0x804 Cancel. The fill (0x6b3fa0), only for a
## stackable item (0x538410) of more than one: the icon, the retained count
## (+0x904, the slot's whole stack), the edit's style 3 (0x635150), its text
## "1" (0xd87bdc), focus (0x635030(1)), no minimum (0x634ff0(0)), its maximum
## the stack - 1 (0x634f20), the name on the board. OK (0x63d920) reads the
## edit as a 64-bit number and posts 0x8076 flagged 0 when it is empty or 0
## (READ); the owner then sends nothing (c:0x6b62d0 sends only on 1, READ).
## `opts`: "icon", "name", "stack" (the slot's count).
func _build_divide(opts: Dictionary) -> bool:
	_set_box_size(DIVIDE_SIZE)
	_add_frame(DIVIDE_SIZE)
	var layout := _message_box_base(DIVIDE_SIZE, "UIIT_STT_INPUT_BOX", "Input window")
	if layout == null:
		return false
	_root = _builder.build_section(layout, "MsgBoxDivideCount")
	if _root == null:
		return false
	add_child(_root)
	_icon(_root.get_node_or_null("GDR_MBDC_STATIC_ICON"), opts.get("icon"))
	_static_text(_root.get_node_or_null("GDR_MBDC_STATIC_NAMEBOARD"), String(opts.get("name", "")))
	_static_text(_root.get_node_or_null("GDR_MBDC_STATIC_CURRENT_AMOUNT"), str(int(opts.get("stack", 0))))
	_count_edit = _root.get_node_or_null("GDR_MBDC_STATIC_DIVIDE_AMOUNT_EDIT") as LineEdit
	if _count_edit != null:
		# Held to its authored 42 px (223,102,42,24): Godot's LineEdit grows to
		# its theme's minimum_character_width, which drew it ~53 wide against
		# split_z4uFWIL.png's 38 between borders (round 728 review F8).
		_count_edit.add_theme_constant_override("minimum_character_width", 0)
		_place(_count_edit, _authored(_count_edit))
		_count_edit.custom_minimum_size = _authored(_count_edit).size
	_wire_count(_count_edit)
	_focus_later(_count_edit)
	_wire_ok(_root.get_node_or_null("GDR_MBDC_BTN_OK"), Vector2(-1, -1), "")
	_wire_cancel(_root.get_node_or_null("GDR_MBDC_BTN_CANCEL"), Vector2(-1, -1), "")
	UiBuilder.settle_authored_rects(_root)
	return true

# --- Shared parts -------------------------------------------------------------

func _set_box_size(s: Vector2) -> void:
	size = s
	custom_minimum_size = s

func _add_frame(s: Vector2) -> void:
	if _builder == null:
		return
	var def := UiLayoutParser.ControlDef.new()
	def.name = "Frame"
	def.type = "CIFFrame"
	def.ddj = FRAME
	def.rect = Rect2i(Vector2i.ZERO, Vector2i(s))
	var frame := _builder.build_control(def)
	if frame != null:
		frame.mouse_filter = Control.MOUSE_FILTER_PASS
		add_child(frame)

## ifmessagebox's "Create" (the background tile, sized by the resize) and the
## title static; the parsed layout, or null.
func _message_box_base(s: Vector2, title_key: String = "UIIT_STT_CONFIRM_BOX",
		title_fallback: String = "Confirmation window") -> UiLayoutParser.LayoutDef:
	if _builder == null:
		return null
	var layout := _builder.load_layout(MSGBOX_LAYOUT, PackedStringArray(DEFINES), true)
	if layout == null:
		return null
	if layout.sections.has("Create"):
		var base := _builder.build_section(layout, "Create")
		if base != null:
			base.name = "MsgBoxBase"
			add_child(base)
			var tile := base.get_node_or_null("GDR_MSGBOX_BG") as Control
			if tile != null:
				_place(tile, Rect2(_authored(tile).position, Vector2(s.x - 32, s.y - 56)))
			UiBuilder.settle_authored_rects(base)
	var def := UiLayoutParser.ControlDef.new()
	def.name = "Title"
	def.type = "CIFStatic"
	def.halign = 1
	def.rect = Rect2i(10, 11, int(s.x) - 21, 12)
	def.text = title_key
	var title := _builder.build_control(def)
	if title != null:
		title.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(title)
		_builder.set_static_text(title, _text(title_key, title_fallback))
	return layout

func _authored(n: Control) -> Rect2:
	return n.get_meta(UiBuilder.AUTHORED_RECT_META, Rect2(n.position, n.size))

## Moves and sizes a built control, keeping the settling pass's record in step.
func _place(n: Control, r: Rect2) -> void:
	n.set_meta(UiBuilder.AUTHORED_RECT_META, r)
	n.custom_minimum_size = Vector2.ZERO
	n.position = r.position
	n.size = r.size

## The iSRO money dialog uses NAME for the field called NAME1 in the older layout.
func _money_caption(text: String) -> void:
	var field := _root.get_node_or_null("GDR_MBS_STATIC_NAME1") as Control
	if field == null:
		field = _root.get_node_or_null("GDR_MBS_STATIC_NAME") as Control
	if field == null:
		return
	var caption := _builder.set_static_text(field, text)
	if caption != null:
		caption.clip_text = true
		caption.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS

func _fit_amount_unit() -> void:
	var unit := _root.get_node_or_null("GDR_MBS_STATIC_AMOUNT") as Control
	var ok := _root.get_node_or_null("GDR_MBS_BTN_OK") as Control
	if _count_edit == null or unit == null or ok == null or not unit.visible:
		return
	var left := _count_edit.position.x + _count_edit.size.x + 2.0
	if unit.position.x < left and ok.position.x > left:
		var rect := Rect2(left, unit.position.y, ok.position.x - left, unit.size.y)
		unit.set_meta(UiBuilder.AUTHORED_RECT_META, rect)
		unit.position = rect.position
		unit.size = rect.size

func _static_text(n: Node, text: String) -> void:
	if n is Control and _builder != null:
		_builder.set_static_text(n as Control, text)

## An edit the box fills itself: shown, not typed in.
func _readonly(n: Node) -> LineEdit:
	var e := n as LineEdit
	if e != null:
		e.editable = false
		# An uneditable LineEdit draws in Godot's grey; the box's fields keep
		# their layout colour.
		e.add_theme_color_override("font_uneditable_color", e.get_theme_color("font_color"))
		e.focus_mode = Control.FOCUS_NONE
		e.mouse_filter = Control.MOUSE_FILTER_IGNORE
	return e

## The item's (or the gold's) icon drawn in the icon static's rect.
func _icon(holder: Node, tex) -> void:
	var c := holder as Control
	if c == null or not (tex is Texture2D):
		return
	var rect := TextureRect.new()
	rect.name = "Icon"
	rect.texture = tex
	rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	rect.stretch_mode = TextureRect.STRETCH_SCALE
	rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	rect.set_anchors_preset(Control.PRESET_FULL_RECT)
	c.add_child(rect)

func _wire_count(edit: LineEdit) -> void:
	if edit == null:
		return
	edit.text = str(count)
	edit.text_changed.connect(_on_count_typed)

## CIFEdit style 0x80: Backspace does nothing in this edit.
func _drop_backspace(edit: LineEdit) -> void:
	if edit == null:
		return
	edit.gui_input.connect(func(ev: InputEvent) -> void:
		if ev is InputEventKey and (ev as InputEventKey).keycode == KEY_BACKSPACE:
			edit.accept_event())

## Focus on the edit once the box is in the tree and shown (0x635030(1)),
## the caret after the text (OURS: where CIFEdit puts it is not read; Godot's
## would put typed digits in front of the "0" prefill -- live run 4 typed
## 1000 and got 10000).
func _focus_later(edit: LineEdit) -> void:
	if edit == null:
		return
	var grab := func() -> void:
		if is_instance_valid(edit) and edit.is_visible_in_tree() and edit.editable:
			edit.grab_focus()
			edit.caret_column = edit.text.length()
	edit.ready.connect(func() -> void: grab.call_deferred(), CONNECT_ONE_SHOT)

func _wire_spin(n: Node, step: int, shown: bool) -> void:
	var b := n as BaseButton
	if b == null:
		return
	b.visible = shown
	b.pressed.connect(func() -> void: set_count(count + step))

func _wire_ok(n: Node, at: Vector2, caption: String) -> void:
	var b := n as BaseButton
	if b == null:
		return
	if at.x >= 0:
		_place(b, Rect2(at, _authored(b).size))
	if caption != "" and _builder != null:
		_builder.set_button_text(b, caption)
	b.pressed.connect(_on_ok)

func _wire_cancel(n: Node, at: Vector2, caption: String) -> void:
	var b := n as BaseButton
	if b == null:
		return
	if at.x >= 0:
		_place(b, Rect2(at, _authored(b).size))
	if caption != "" and _builder != null:
		_builder.set_button_text(b, caption)
	b.pressed.connect(_on_cancel)

## Sets the count, held to min..max, and redraws the count and the price.
func set_count(n: int) -> void:
	count = clampi(n, min_count, max_count)
	if _count_edit != null and _count_edit.text != str(count):
		_count_edit.text = str(count)
		_count_edit.caret_column = _count_edit.text.length()
	_refresh_price()

func _on_count_typed(text: String) -> void:
	var digits := ""
	for ch in text:
		if ch >= "0" and ch <= "9":
			digits += ch
	if digits != text:
		_count_edit.text = digits
		_count_edit.caret_column = digits.length()
	if digits == "":
		return
	set_count(int(digits))

## The price the box shows, as plain digits (no grouping: 0x64db50 groups
## only on a non-zero fourth argument, and every store caller pushes 0):
## - buy: count x unit ("%I64d", CIFItemMallConfirmSlot 0x7c1a80);
## - sell: P = count x unit, less ftol(P x the tax rate) (CIFMessageBox
##   vslot_012 0x63d340 -> 0x63bd60 for purposes 1 and 2);
## - deposit: max(1, the fee x the count) (vslot_012 for purpose 5,
##   0x63d676..0x63d698; the fee a unit is +0xcc, 0x6b1002);
## - buy back: count x unit, the sell price (the fill's +0xb8, READ);
## - withdraw: the fill's "%d" 0.
func price_text() -> String:
	if fixed_price >= 0:
		return str(maxi(1, fixed_price)) if kind == Kind.DEPOSIT else str(fixed_price)
	if unit_price >= 0:
		var p := unit_price * count
		if kind == Kind.SELL:
			p -= int(p * tax_rate)
		elif kind == Kind.DEPOSIT:
			p = maxi(1, p)
		return str(p)
	return ""

func _refresh_price() -> void:
	if _price_edit != null:
		_price_edit.text = price_text()
	if _gp_edit != null:
		_gp_edit.text = str(gp_unit_price * count)
	if _honor_edit != null:
		_honor_edit.text = str(honor_unit_price * count)
	if _coin_edit != null:
		_coin_edit.text = str(coin_unit_price * count)

func _on_ok() -> void:
	# The count as typed when it is still being edited.
	if _count_edit != null and _count_edit.text.is_valid_int():
		count = clampi(int(_count_edit.text), min_count, max_count)
	elif kind == Kind.DIVIDE and _count_edit != null:
		count = 0  # an empty edit posts the 0 flag (0x63d920, READ)
	if (kind == Kind.STALL_REGISTER or kind == Kind.STALL_PRICE) and _price_edit != null and _price_edit.text.is_valid_int():
		price_value = clampi(int(_price_edit.text), 1, STALL_MAX_PRICE)
	confirmed.emit(count)
	close()

func _on_cancel() -> void:
	cancelled.emit()
	close()

## Where the original puts this box on a `screen`-sized display (READ, see
## the top): ConfirmBuy centred at its own size, every other box at the
## corner the inventory's 308x148 creation was centred to. C's integer
## halves, as 0x798b70 computes them.
func screen_position(screen: Vector2) -> Vector2:
	var sw := int(screen.x)
	var sh := int(screen.y)
	var placed := Vector2i(int(size.x), int(size.y)) if kind == Kind.BUY else INVENTORY_BOX_CREATE_SIZE
	return Vector2(sw / 2 - placed.x / 2, sh / 2 - placed.y / 2)

## Hidden now, freed at the end of the frame: the box is an ancestor of the
## pressed button (round 631).
func close() -> void:
	if is_queued_for_deletion():
		return
	# Out of the name lookups at once, so a box opened again at once keeps
	# its plain name (HudPanels._close_confirm_box does the same).
	name = "%s_closing" % name
	visible = false
	queue_free()

# --- The drag strip (round 939) ----------------------------------------------
# PartyMatchBox's, on this box (see the header): a bare STOP control at (10, 0),
# the width less 21 by 0x22, the box's last child. A press grabs the box and
# raises it (MsgBoxOrder.raise, c:0x6a1980), each motion moves it to the
# pointer less the grab, unclamped, the release lets it go.

## The strip, once add_drag_strip has made it.
var drag_strip: Control
## A drag is held, and the grab point (the pointer less the box's corner).
var dragging := false
var _drag_grab := Vector2.ZERO

## Emitted when a drag lets go, with the box's corner.
signal dragged(at: Vector2)

func add_drag_strip() -> Control:
	if drag_strip != null and is_instance_valid(drag_strip):
		move_child(drag_strip, get_child_count() - 1)
		_lay_drag_strip()
		return drag_strip
	drag_strip = Control.new()
	drag_strip.name = "DragStrip"
	drag_strip.mouse_filter = Control.MOUSE_FILTER_STOP
	drag_strip.gui_input.connect(_on_drag_strip_input)
	add_child(drag_strip)
	_lay_drag_strip()
	resized.connect(_lay_drag_strip)
	MsgBoxOrder.raise_on_open(self)
	return drag_strip

func drag_strip_rect() -> Rect2:
	return Rect2(PartyMatchBox.DRAG_STRIP_X, 0.0, maxf(size.x - PartyMatchBox.DRAG_STRIP_WIDTH_LESS, 0.0),
		PartyMatchBox.DRAG_STRIP_HEIGHT)

func _lay_drag_strip() -> void:
	if drag_strip == null or not is_instance_valid(drag_strip):
		return
	var r := drag_strip_rect()
	drag_strip.position = r.position
	drag_strip.size = r.size

func _on_drag_strip_input(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb != null and mb.button_index == MOUSE_BUTTON_LEFT:
		if mb.pressed:
			MsgBoxOrder.raise(self)
			dragging = true
			_drag_grab = mb.global_position - global_position
		elif dragging:
			dragging = false
			print("%s: dragged to %s" % [name, position])
			dragged.emit(position)
		drag_strip.accept_event()
		return
	var mm := event as InputEventMouseMotion
	if mm != null and dragging:
		global_position = mm.global_position - _drag_grab
		drag_strip.accept_event()

## The button carrying `caption` (its ButtonLabel), for the QA hooks and tests.
func button(caption: String) -> BaseButton:
	for b in find_children("*", "BaseButton", true, false):
		var l := (b as Node).get_node_or_null("ButtonLabel") as Label
		if l != null and l.text == caption and (b as CanvasItem).is_visible_in_tree():
			return b as BaseButton
	return null

func _text(key: String, fallback: String) -> String:
	if _builder == null:
		return fallback
	var t := _builder.resolve_text(key)
	return fallback if t == "" or t == key else t
