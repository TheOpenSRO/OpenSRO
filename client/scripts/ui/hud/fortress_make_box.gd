extends PartyMatchBox
class_name FortressMakeBox

## Round 1063: how many pieces the fortress's blacksmith is to make (READ
## c:0x641f40 purpose 10, opened by c:0x75b910 at 286 x 160: resinfo\\
## ifmessagebox.txt "MsgBoxMakeItem"): the question, a count from 1 to 20.
## OURS: the line with what that many take.

const LAYOUT := "resinfo\\ifmessagebox.txt"
const SIZE := Vector2(286, 160)
const P := "GDR_MB_MAKEITEM_WND_SLOT_"
const MOST := 20

signal counted(count: int)

var edit: LineEdit
var price: Label
var _of := {}

## `of`: a piece's {gold, gp, seconds}.
func build_make(builder: UiBuilder, question: String, of: Dictionary) -> bool:
	name = "FortressMake"
	_of = of
	if not build_shell(builder, SIZE, "UIIT_STT_CONFIRM_BOX", "Confirmation window", LAYOUT, "MsgBoxMakeItem"):
		return false
	var base := builder.build_section(builder.load_layout(LAYOUT), "Create")
	if base != null:
		add_child(base)
		move_child(base, root.get_index())
		var tile := base.get_node_or_null("GDR_MSGBOX_BG") as Control
		if tile != null:
			tile.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(tile.position, SIZE - Vector2(32, 56)))
		UiBuilder.settle_authored_rects(base)
	set_static(P + "MAIN_TEXT", question)
	edit = setup_edit(P + "ITEM_COUNT_EDIT", 2, "1")
	if edit == null:
		return false
	edit.add_theme_constant_override("minimum_character_width", 0)
	edit.text_changed.connect(_on_typed)
	edit.text_submitted.connect(func(_t: String) -> void: accept_count())
	price = Label.new()
	price.name = "Price"
	price.position = Vector2(11, 99)
	price.size = Vector2(263, 15)
	price.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	price.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(price)
	button(P + "BTN_CONFIRM").pressed.connect(accept_count)
	button(P + "BTN_CANCLE").pressed.connect(close)
	add_drag_strip()
	_say_price()
	edit.ready.connect(func() -> void:
		edit.grab_focus()
		edit.select_all())
	return true

func count() -> int:
	return clampi(edit.text.to_int(), 0, MOST)

## Digits only, and no more than twenty.
func _on_typed(typed: String) -> void:
	var digits := ""
	for c in typed:
		if c >= "0" and c <= "9":
			digits += c
	if digits.to_int() > MOST:
		digits = str(MOST)
	if digits != typed:
		edit.text = digits
		edit.caret_column = digits.length()
	_say_price()

func _say_price() -> void:
	var n := count()
	var minutes := ceili(float(_of["seconds"]) * n / 60.0)
	var time := "%d%s" % [minutes % 60, text("UIIT_STT_MINUTE", "Minute")]
	if minutes >= 60:
		time = "%d%s %s" % [minutes / 60, text("UIIT_STT_HOUR", "Hour"), time]
	price.text = "%s %s, %d %s, %s" % [FortressMapWindow.commas(int(float(_of["gold"]) * n)), text("UIIT_STT_GOLD", "Gold"),
		int(float(_of["gp"]) * n), text("UIIT_STT_GUILD_POINT_GP", "GP"), time]

func accept_count() -> void:
	if count() < 1:
		return
	counted.emit(count())
	close()
