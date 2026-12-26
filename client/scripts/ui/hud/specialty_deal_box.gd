extends PartyMatchBox
class_name SpecialtyDealBox

## Round 1159: the trade calculator -- CIFSpecialtyDeal (GDR_SPECIALTY_DEAL,
## registry id 67, ginterface "SpecialtyDeal", 241 x 298 on
## `interface\messagebox\msgbox2_window_`, caption UIIT_PAG_TRADE_CALCULATOR;
## resinfo\ifspecialtydeal.txt). READ in sro_client.exe
## (docs/protocol/jobs.md, "The trade calculator"):
## - a good of the specialty store put down on the transport's bag opens it to
##   buy (c:0x7a7780 -> 0x7a6ee0 -> 0x74ee30), goods of the transport put down
##   on the store open it to sell (c:0x7a6e00 -> 0x74f430), in the middle of
##   the screen (c:0x79ac50);
## - to buy, the quantity starts at the good's stack, "Profit" and "Selling"
##   are grey and empty, and the quantity's most is what the gold pays;
## - to sell, the quantity starts at the stack, "Trade scale" is grey, and the
##   sums are the good's price, the quoted price and their difference, each
##   times the quantity;
## - the trade scale follows the quantity (c:0x74e230), and choosing one writes
##   the most goods it holds (c:0x74fce0);
## - OK deals at most a stack at a time, each after the last one's answer
##   (c:0x74fbf0, 0x74f960). For more than a stack a box with Cancel alone says
##   so (c:0x74e900). A refusal, Cancel, or five seconds without an answer end
##   it and close the window (c:0x74e1d0, the timer 1 of 5000 ms);
## - its close button (a main frame's, 16 x 16 at (width - 26, 10), c:0x816f80)
##   does nothing while a deal runs (c:0x74e110). OURS: Escape presses it.

const SIZE := Vector2(241, 298)
const LAYOUT := "resinfo\\ifspecialtydeal.txt"
const GREY := Color8(0x99, 0x99, 0x99)
const TIMEOUT := 5.0
const STARS := 5
## The quantity a good that does not stack starts at (c:0x74ee30).
const SINGLE_START := 5

## One deal of at most a stack goes out.
signal deal_requested(count: int)
## More than a stack was asked for: the progress box is due.
signal progress_due
## The window is closing, whatever the reason.
signal ended

## What the window counts with: buying, stack, unit (the good's Price, taxed to
## buy), sell_unit, most, start, den; and for the trade scale limits, gold_min,
## rarity, capacity (the transport's slots).
var deal := {}
var count := 0
var dealing := false
var done := 0
var _edit: LineEdit
var _combo: OptionButton
var _timer: Timer

# --- the trade scale ----------------------------------------------------------

## maxtradescaledata.txt: one amount a line.
static func parse_limits(data: PackedByteArray) -> PackedInt64Array:
	var out := PackedInt64Array()
	for line in LevelDataReader._lines(data):
		var t := line.strip_edges()
		if t.is_valid_int():
			out.append(int(t))
	return out

## 40.0 / the transport's class: 40 for rarity 1, 30 for 2, 1 for another.
static func _class_factor(rarity: int) -> float:
	return 40.0 / (40.0 if rarity == 1 else 30.0 if rarity == 2 else 1.0)

static func _unit(gold_min: int) -> int:
	return (gold_min * 10) >> 3

## The trade scale of `goods` (c:0x74e230), 0 for none.
static func scale_of(goods: int, d: Dictionary) -> int:
	var unit := _unit(int(d.get("gold_min", 0)))
	var limits: PackedInt64Array = d.get("limits", PackedInt64Array())
	if unit <= 0 or limits.is_empty():
		return 0
	@warning_ignore("integer_division")
	var amount := int(float((goods * 348) / unit) / _class_factor(int(d.get("rarity", 0))))
	if amount == 0:
		return 0
	for i in limits.size() - 1:
		if amount <= limits[i]:
			return i
	return limits.size() - 1

## The goods that reach the scale `star`, 1 to 5 (c:0x74fce0): the most under
## its limit, or for five stars all the transport holds.
static func goods_for(star: int, d: Dictionary) -> int:
	var room := int(d.get("stack", 1)) * int(d.get("capacity", 0))
	if star >= STARS:
		return room
	var limits: PackedInt64Array = d.get("limits", PackedInt64Array())
	var price := int(d.get("unit", 0))
	if star >= limits.size() or price <= 0:
		return 0
	var money := int(float(limits[star] + 1) / 348.0 * float(price) * float(_unit(int(d.get("gold_min", 0))))
		* _class_factor(int(d.get("rarity", 0))))
	@warning_ignore("integer_division")
	return clampi((money - 1) / price, 0, room)

# --- the window ---------------------------------------------------------------

func build_deal(builder: UiBuilder, item_name: String, d: Dictionary) -> bool:
	name = "SpecialtyDeal"
	deal = d
	if not build_shell(builder, SIZE, "UIIT_PAG_TRADE_CALCULATOR", "Special goods trade window", LAYOUT):
		return false
	set_static("GDR_SPECIALTY_DEAL_ITEM_NAME", item_name)
	var buying := bool(d.get("buying", false))
	for grey in ["GDR_SPECIALTY_DEAL_STA_PROFITSUM", "GDR_SPECIALTY_DEAL_STA_SELLSUM"] if buying \
			else ["GDR_SPECIALTY_DEAL_STA_TRADEGRADE"]:
		var n := node(grey)
		if n != null:
			n.modulate = GREY
	count = int(d.get("start", 1))
	_edit = setup_edit("GDR_SPECIALTY_DEAL_COUNT_EDIT", 9, str(count))
	if _edit != null:
		_edit.text_changed.connect(_on_typed)
	var host := node("GDR_SPECIALTY_DEAL_TRADEGRADE_COMBOBOX")
	if host != null:
		var r: Rect2 = host.get_meta(UiBuilder.AUTHORED_RECT_META, Rect2(host.position, host.size))
		host.size = r.size
		_combo = OptionVideoPage.make_combo(builder, host)
	if _combo != null:
		if buying:
			for i in STARS:
				_combo.add_item(text("UIIT_STT_TRADE_TRADESCALE%d" % (i + 1), "%d Star%s" % [i + 1, "" if i == 0 else "s"]))
			_combo.item_selected.connect(choose_star)
		_combo.disabled = not buying
	var ok := button("GDR_SPECIALTY_DEAL_BTN_OK")
	if ok != null:
		ok.pressed.connect(press_ok)
	_timer = Timer.new()
	_timer.one_shot = true
	_timer.wait_time = TIMEOUT
	_timer.timeout.connect(finish)
	add_child(_timer)
	add_drag_strip()
	_add_close()
	_paint()
	return true

func _ready() -> void:
	if _edit != null:
		_edit.grab_focus()
		_edit.select_all()

func _add_close() -> void:
	var b := TextureButton.new()
	b.name = "CloseButton"
	b.ignore_texture_size = true
	b.stretch_mode = TextureButton.STRETCH_SCALE
	b.position = Vector2(SIZE.x - 26, 10)
	b.size = Vector2(16, 16)
	b.focus_mode = Control.FOCUS_NONE
	b.texture_normal = _builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ)
	b.texture_hover = _builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_focus.ddj"))
	b.texture_pressed = _builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_press.ddj"))
	b.pressed.connect(press_close)
	UiSounds.hook_cif_button(b, "CloseButton")
	add_child(b)

func press_close() -> void:
	if not dealing:
		finish()

func _input(event: InputEvent) -> void:
	var key := event as InputEventKey
	if key != null and key.pressed and not key.echo and key.keycode == KEY_ESCAPE:
		press_close()
		get_viewport().set_input_as_handled()

func _on_typed(value: String) -> void:
	var digits := ""
	for c in value:
		if c >= "0" and c <= "9":
			digits += c
	var n := mini(int(digits), int(deal.get("most", 0))) if digits != "" else -1
	var shown := str(n) if n >= 0 else ""
	if shown != value and _edit != null:
		_edit.text = shown
		_edit.caret_column = shown.length()
	if n < 0:
		return
	count = n
	_paint()

## A trade scale chosen: the goods it holds, no more than the gold pays.
func choose_star(index: int) -> void:
	count = mini(goods_for(index + 1, deal), int(deal.get("most", 0)))
	if _edit != null:
		_edit.text = str(count)
	_paint()

func _paint() -> void:
	var bought := int(deal.get("unit", 0)) * count
	if bool(deal.get("buying", false)):
		set_static("GDR_SPECIALTY_DEAL_BUYSUM", JobText.grouped(bought))
		if _combo != null and _combo.item_count > 0:
			_combo.select(clampi(scale_of(count, deal), 1, STARS) - 1)
		return
	if bool(deal.get("den", false)):
		bought = 0
	var sold := int(deal.get("sell_unit", 0)) * count
	set_static("GDR_SPECIALTY_DEAL_BUYSUM", JobText.grouped(bought))
	set_static("GDR_SPECIALTY_DEAL_SELLSUM", JobText.grouped(sold))
	set_static("GDR_SPECIALTY_DEAL_PROFITSUM", JobText.grouped(sold - bought))

# --- the deal -----------------------------------------------------------------

func press_ok() -> void:
	if dealing:
		return
	if count <= 0:
		# READ c:0x74fbf0: nothing to buy leaves the window up, nothing to
		# sell closes it.
		if not bool(deal.get("buying", false)):
			finish()
		return
	dealing = true
	done = 0
	for n in ["GDR_SPECIALTY_DEAL_BTN_OK"]:
		var b := button(n)
		if b != null:
			b.disabled = true
	if _edit != null:
		_edit.editable = false
	if _combo != null:
		_combo.disabled = true
	if count > int(deal.get("stack", 1)):
		progress_due.emit()
	_next()

func _next() -> void:
	if done >= count:
		finish()
		return
	_timer.start()
	deal_requested.emit(mini(count - done, maxi(1, int(deal.get("stack", 1)))))

## An 0xB034 of this window's kind for `n` goods.
func answered(n: int) -> void:
	if not dealing:
		return
	done += n
	_next()

func finish() -> void:
	if is_queued_for_deletion():
		return
	dealing = false
	ended.emit()
	close()
