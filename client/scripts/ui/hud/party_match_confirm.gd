extends PartyMatchBox
class_name PartyMatchConfirm

## The "Delete this party?" question (round 714, lane C2). READ: Delete entry
## (0x738a30 -> 0x738940) asks through GInterface 0x788270, the generic
## question box (docs/protocol/message_box.md "MsgBoxSimple"): caption
## UIIT_STT_CONFIRM_BOX, text UIIT_STT_PARTYMATCH_DELETE_CONFIRM; the box is
## resized to 360x151 (0x643e50(0x168, 0x97)); with style 1, OK is
## UIIT_CTL_YES at centre - 81 and Cancel UIIT_CTL_NO at centre + 5; the text
## box goes to (30, 65), (w - 60, h - 122); the "Create" background tile is
## sized (w - 32, h - 56) (0x63b420). Yes sends the delete (0x732680).
## The style is READ: 0x738940 pushes 1 at 0x738986 as 0x788270's third
## argument, the byte 0x643e50 stores at +0x908 (style 1 = Yes / No).

const SIZE := Vector2(360, 151)
const LAYOUT := "resinfo\\ifmessagebox.txt"

## Shared MsgBoxSimple metrics for formatted questions (0x6413a0).
const LINE_PITCH := 23
const TEXT_MARGIN := Vector2(0x3c, 0x7a)
var sml: PmlText

signal confirmed
## No pressed (round 839: the avatar stall's question goes on either way).
signal declined

## `box` is 0x643e50's size (round 822: the guild window's ban question
## passes 280x144); the party match's is 360x151.
## `caption_key` is 0x788270's title (round 848: the quest give-up passes
## UIIT_STT_AGREEMENT_BOX).
func build(builder: UiBuilder, message: String, box: Vector2 = SIZE, caption_key: String = "UIIT_STT_CONFIRM_BOX") -> bool:
	name = "PartyMatchConfirm"
	if not build_shell(builder, box, caption_key, "Confirmation window" if caption_key == "UIIT_STT_CONFIRM_BOX" else caption_key,
			LAYOUT, "MsgBoxSimple"):
		return false
	var layout: UiLayoutParser.LayoutDef = builder.load_layout(LAYOUT)
	if layout != null and layout.sections.has("Create"):
		var base := builder.build_section(layout, "Create")
		if base != null:
			add_child(base)
			move_child(base, root.get_index())
			var tile := base.get_node_or_null("GDR_MSGBOX_BG") as Control
			if tile != null:
				var r := Rect2(tile.position, Vector2(box.x - 32, box.y - 56))
				tile.set_meta(UiBuilder.AUTHORED_RECT_META, r)
				tile.custom_minimum_size = Vector2.ZERO
				tile.size = r.size
			UiBuilder.settle_authored_rects(base)
	var lbl := Label.new()
	lbl.name = "Message"
	lbl.text = message
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	lbl.position = Vector2(30, 65)
	lbl.size = Vector2(box.x - 60, box.y - 122)
	lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(lbl)
	for n in root.get_children():
		if n is CanvasItem and not (n is BaseButton):
			(n as CanvasItem).visible = false
	var centre := box.x / 2.0
	# Both found before either moves (_find_button orders them by x): in a
	# box wider than the layout's, Yes moved to the new centre would pass No.
	var found := {true: _find_button(true), false: _find_button(false)}
	for spec in [["GDR_MBSIMPLE_BTN_OK", centre - 81, "UIIT_CTL_YES", "Yes", true],
			["GDR_MBSIMPLE_BTN_CANCEL", centre + 5, "UIIT_CTL_NO", "No", false]]:
		var b: BaseButton = found[spec[4]]
		if b == null:
			continue
		var at := Vector2(float(spec[1]), b.position.y)
		b.position = at
		b.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(at, b.size))
		builder.set_button_text(b, text(spec[2], spec[3]))
		if spec[4]:
			b.pressed.connect(func() -> void:
				confirmed.emit()
				close())
		else:
			b.pressed.connect(func() -> void:
				declined.emit()
				close())
	# Round 937: it drags by its top band. READ: 0x788270 creates the box
	# with CIFMessageBox's class (`push 0xee95a0` at c:0x7882dd, through
	# gwnd 0xba20b0) and then sets mode 9 (0x643c20(9)), so it is a
	# CIFMessageBox and carries the CIFDragableArea its Create adds
	# (PartyMatchBox.add_drag_strip has that READ). Every box built here
	# gets it: the generic question and notice (style 0), the guild's expel
	# question (280 x 144) and every caller's resized box.
	add_drag_strip()
	return true

## The section's OK (ID 252) / Cancel (ID 253) buttons, by their order.
func _find_button(ok: bool) -> BaseButton:
	var buttons: Array[BaseButton] = []
	for n in root.get_children():
		if n is BaseButton:
			buttons.append(n)
	buttons.sort_custom(func(a: BaseButton, b: BaseButton) -> bool: return a.position.x < b.position.x)
	if buttons.size() < 2:
		return buttons[0] if buttons.size() == 1 and ok else null
	return buttons[0] if ok else buttons[1]


## Measure the markup before building the frame so the buttons and
## background follow extra lines, including an alias change fee.
func build_formatted(builder: UiBuilder, markup: String, caption_key: String = "UIIT_STT_CONFIRM_BOX") -> bool:
	sml = PmlText.new()
	sml.name = "Sml"
	sml.mouse_filter = Control.MOUSE_FILTER_IGNORE
	sml.base_align = PmlText.TAG_CENTER
	sml.setup(builder.font_at(0) if builder != null else null, UiBuilder.FONT_SIZES[0], Color.WHITE)
	var lines := text_lines(markup)
	var widest := 0.0
	for l in lines:
		widest = maxf(widest, sml.text_width(plain(l), 0))
	var text_size := Vector2(ceilf(widest), LINE_PITCH * lines.size())
	var box := Vector2(maxf(SIZE.x - TEXT_MARGIN.x, text_size.x), maxf(SIZE.y - TEXT_MARGIN.y, text_size.y)) + TEXT_MARGIN
	# Round 895: the shell is built at the text's size, so its frame's edges
	# are laid out for it (a frame built small and stretched afterwards kept
	# its first height's edges: the rebirth question's seven lines).
	if not build(builder, "", box, caption_key):
		sml.free()
		sml = null
		return false
	var plain := get_node_or_null("Message") as Label
	if plain != null:
		plain.visible = false
	add_child(sml)
	# build() already centred the buttons. Preserve their bottom margin.
	for ok in [true, false]:
		var b := _find_button(ok)
		if b != null:
			b.position.y += box.y - SIZE.y
			b.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(b.position, b.size))
	sml.position = Vector2(30, 65)
	sml.size = Vector2(box.x - 60, box.y - 122)
	sml.set_markup(markup)
	# Round 909: a CIFMessageBox drags by its top band (PartyMatchBox's
	# add_drag_strip has the READ) -- the rebirth question among them.
	add_drag_strip()
	return true

## The text's lines as 0x643250 breaks them: at `<br>` (and a newline).
static func text_lines(markup: String) -> Array:
	var s := markup.replace("<sml2>", "").replace("</sml2>", "").replace("\n", "<br>")
	return Array(s.split("<br>"))

## A line without its tags.
static func plain(line: String) -> String:
	var re := RegEx.new()
	re.compile("<[^>]*>")
	return re.sub(line, "", true)
