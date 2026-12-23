extends HudWindow
class_name OpenMarketBox

## Round 1046: the consignment market's four boxes (docs/protocol/open_market.md),
## READ from sro_client.exe unless marked. Each is a file of its own and lives
## only while it is shown; Enter confirms, its X and Cancel close it.
##
## - PRICE, `res_ui\open_market_1_1.2dt` (window 194): an item put on the
##   registration page: its icon, name and count (not typed in), and the price,
##   1 at first, held to 1..9,999,999,999 (c:0x5df790).
## - CANCEL, `open_market_1_2.2dt` (195): the question before entries or
##   waiting items leave the page (c:0x5ded80).
## - CONFIRM, `open_market_1_3.2dt` (196): the fee and the warning before the
##   waiting items are sent, with a check box that starts checked (c:0x5ddff0).
## - BUY, `open_market_1_4.2dt` (199): the selected entry; OURS: its price is
##   not typed in (the server sells at the entry's).

enum Kind { PRICE, CANCEL, CONFIRM, BUY }

## OK or Enter: PRICE's price, CONFIRM's check box (0 / 1), else 0.
signal confirmed(value: int)

const FILES := {
	Kind.PRICE: "res_ui\\open_market_1_1.2dt",
	Kind.CANCEL: "res_ui\\open_market_1_2.2dt",
	Kind.CONFIRM: "res_ui\\open_market_1_3.2dt",
	Kind.BUY: "res_ui\\open_market_1_4.2dt",
}
## OK and Cancel by kind.
const BUTTONS := {Kind.PRICE: [3, 4], Kind.CANCEL: [23, 24], Kind.CONFIRM: [23, 24], Kind.BUY: [3, 4]}
const ICON := [7, 10]
const NAME := [11, 15]
const PRICE := [11, 16]
const COUNT := [11, 17]
const CANCEL_TEXT := [25]
const FEE_TEXT := [26]
const WARNING_TEXT := [28]
const AGREE := [30]

var kind: int
var _twodt: TwoDtBuilder
var _price: LineEdit

func _init(builder: UiBuilder = null, box_kind: int = Kind.PRICE) -> void:
	super._init()
	_builder = builder
	kind = box_kind

func build_box() -> bool:
	if _builder == null:
		return false
	var file := _builder.load_2dt(FILES[kind])
	if file == null or file.records.is_empty():
		return false
	_twodt = TwoDtBuilder.new(_builder)
	panel_root = _twodt.build(file, FILES[kind])
	size = Vector2(file.root().rect.size)
	custom_minimum_size = size
	mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(panel_root)
	for i in 2:
		var b := control([int(BUTTONS[kind][i])]) as BaseButton
		if b != null:
			b.pressed.connect(press_ok if i == 0 else close)
	_settle()
	return true

## PRICE and BUY.
func show_item(icon: Texture2D, item_name: String, count: int, price: int) -> void:
	_put(NAME, item_name)
	var host := control(ICON)
	if host != null:
		var tr := TextureRect.new()
		tr.name = "Icon"
		tr.texture = icon
		tr.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		tr.stretch_mode = TextureRect.STRETCH_SCALE
		tr.mouse_filter = Control.MOUSE_FILTER_IGNORE
		tr.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		host.add_child(tr)
	var c := control(COUNT) as LineEdit
	if c != null:
		c.text = str(count)
		_lock(c)
	_price = control(PRICE) as LineEdit
	if _price == null:
		return
	_price.text = str(price)
	_price.max_length = 10
	if kind == Kind.BUY:
		_lock(_price)
		return
	_price.text_changed.connect(_on_price_typed)
	_price.text_submitted.connect(func(_t: String) -> void: press_ok())
	_price.grab_focus.call_deferred()
	_price.select_all.call_deferred()

func show_question(text: String) -> void:
	_put_wrapped(CANCEL_TEXT, text, 2)

func show_fee(fee_text: String, warning: String) -> void:
	_put_wrapped(FEE_TEXT, fee_text, 2)
	_put_wrapped(WARNING_TEXT, warning, 2)
	var agree := control(AGREE) as BaseButton
	if agree != null:
		agree.button_pressed = true

func _lock(e: LineEdit) -> void:
	e.editable = false
	e.focus_mode = Control.FOCUS_NONE
	e.mouse_filter = Control.MOUSE_FILTER_IGNORE
	e.add_theme_color_override("font_uneditable_color", e.get_theme_color("font_color"))

func _on_price_typed(text: String) -> void:
	var digits := ""
	for ch in text:
		if ch >= "0" and ch <= "9":
			digits += ch
	if digits != "":
		digits = str(clampi(int(digits.substr(0, 10)), 1, OpenMarketNet.MAX_PRICE))
	if digits != text:
		_price.text = digits
		_price.caret_column = digits.length()

## The price typed; an empty edit is the least price.
func price() -> int:
	return clampi(int(_price.text), 1, OpenMarketNet.MAX_PRICE) if _price != null else 1

func press_ok() -> void:
	if is_queued_for_deletion():
		return
	var value := 0
	match kind:
		Kind.PRICE:
			value = price()
		Kind.CONFIRM:
			var agree := control(AGREE) as BaseButton
			value = 1 if agree == null or agree.button_pressed else 0
	close()
	confirmed.emit(value)

func close() -> void:
	hide()
	queue_free()

func _on_close_pressed() -> void:
	close()

func _unhandled_key_input(event: InputEvent) -> void:
	var k := event as InputEventKey
	if k != null and k.pressed and not k.echo and is_visible_in_tree() and k.keycode in [KEY_ENTER, KEY_KP_ENTER]:
		get_viewport().set_input_as_handled()
		press_ok()

func _put(path: Array, text: String) -> void:
	var c := control(path)
	if c != null and _twodt != null:
		_twodt.set_text(c, text)

## OURS: the English lines are longer than the one-line areas of the file, so
## they wrap over that area and the free ones under it.
func _put_wrapped(path: Array, text: String, lines: int) -> void:
	var c := control(path)
	if c == null or _twodt == null:
		return
	# Wrapped before it has its words: a label keeps the width its longest
	# line once needed.
	var label := _twodt.set_text(c, "")
	if label == null:
		return
	label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	label.vertical_alignment = VERTICAL_ALIGNMENT_TOP
	label.set_anchors_preset(Control.PRESET_TOP_LEFT)
	label.position = Vector2.ZERO
	label.size = Vector2(c.size.x, c.size.y * lines + 8.0)
	label.text = text

func text_at(path: Array) -> String:
	var c := control(path)
	return (c as LineEdit).text if c is LineEdit else TwoDtBuilder.text_of(c)

func control(path: Array) -> Control:
	return TwoDtBuilder.find_path(panel_root, path) if panel_root != null else null

func place_centred() -> void:
	position = ((get_viewport_rect().size - size) / 2.0).round()

## The top 30 pixels drag it (c:0x5df790's draggable area).
func in_drag_strip(local: Vector2) -> bool:
	return Rect2(0.0, 0.0, size.x, 30.0).has_point(local)
