extends PartyMatchBox
class_name GuildPositionWindow

## Round 1065: "Position allocating", a fortress position for the chosen guild
## member (CIFGuildPositionGrant c:0x70c2a0, resinfo\\ifguildpositiongrant.txt):
## each position with how many hold it, the holder-only ones red without a
## fortress.

const LAYOUT := "resinfo\\ifguildpositiongrant.txt"
const SIZE := Vector2(286, 310) # c:0x5b63e0
const PART := "GDR_GUILD_POSITION_GRANT_"
## The rows top to bottom (READ c:0x70c0a5): position, name and help.
const ROWS := [[2, "SUBCOMMANDER"], [4, "BATTLEMANAGER"], [8, "PRODUCTMANAGER"], [0x10, "TRAINERMANAGER"], [0x20, "ENGINEER"], [0, "POSITION_NOT"]]
const HOLDERS_ONLY := [4, 8, 0x10]
const CLOSED_COLOR := Color8(0xff, 0x4a, 0x4a)

signal submitted(member_id: int, position: int)

var member_id := 0
## -1 until a row is picked; OK does nothing then.
var chosen := -1
var _dots: Array[TextureButton] = []

func build_positions(builder: UiBuilder, member: int, data: GuildData, holds_fortress: bool) -> bool:
	name = "GuildPosition"
	member_id = member
	if not build_shell(builder, SIZE, "UIIT_CTL_GUILD_POSITION_GRANT", "Position allocating", LAYOUT):
		return false
	for i in ROWS.size():
		var row: Array = ROWS[i]
		var holder := node(PART + "CHECK_%d" % (i + 1))
		var line := node(PART + "STA_%d" % (i + 1))
		if holder == null or line == null:
			return false
		var held := 0
		for m: GuildData.Member in data.members:
			if m.siege_authority == row[0]:
				held += 1
		var words := text("UIIT_STT_FORT_GUILD_" + row[1], row[1])
		var label := builder.set_static_text(line, words if row[0] == 0 else "%s (%d)" % [words, held])
		if row[0] != 0:
			HelpTips.set_tip(line, text("UIIT_MSG_TP_FORT_GUILD_" + row[1], ""))
		if row[0] in HOLDERS_ONLY and not holds_fortress:
			label.modulate = CLOSED_COLOR
		var dot := TextureButton.new()
		dot.name = "Dot"
		dot.size = holder.size
		dot.pressed.connect(pick.bind(row[0]))
		UiSounds.hook_cif_button(dot, dot.name)
		holder.mouse_filter = Control.MOUSE_FILTER_PASS
		holder.add_child(dot)
		_dots.append(dot)
	_fit_rows()
	pick(-1)
	var ok := button(PART + "BTN_OK")
	var cancel := button(PART + "BTN_CANCEL")
	if ok == null or cancel == null:
		return false
	ok.pressed.connect(press_ok)
	cancel.pressed.connect(close)
	return true

## OURS: rows whose words reach past the black field start further left.
func _fit_rows() -> void:
	var field := node(PART + "BLACKSQUARE")
	if field == null:
		return
	var over := 0.0
	for i in ROWS.size():
		var line := node(PART + "STA_%d" % (i + 1)) as Label
		if line != null:
			var font := line.get_theme_font("font")
			var wide := font.get_string_size(line.text, HORIZONTAL_ALIGNMENT_LEFT, -1, line.get_theme_font_size("font_size")).x
			over = maxf(over, line.position.x + wide + 6.0 - field.position.x - field.size.x)
	over = minf(over, node(PART + "CHECK_1").position.x - field.position.x - 6.0)
	if over <= 0.0:
		return
	for i in ROWS.size():
		for part in ["STA_", "CHECK_"]:
			var n := node(PART + part + str(i + 1))
			n.position.x -= ceilf(over)
			if n.has_meta(UiBuilder.AUTHORED_RECT_META):
				var rect: Rect2 = n.get_meta(UiBuilder.AUTHORED_RECT_META)
				rect.position.x -= ceilf(over)
				n.set_meta(UiBuilder.AUTHORED_RECT_META, rect)

func pick(position: int) -> void:
	chosen = position
	for i in _dots.size():
		_dots[i].texture_normal = _builder.load_texture(RADIO_ON if ROWS[i][0] == position else RADIO_OFF)

func press_ok() -> void:
	if chosen < 0 or member_id == 0:
		return
	submitted.emit(member_id, chosen)
	close()
