extends PartyMatchBox
class_name FortressRequestWindow

## Round 1055: CIFFortressWarApplyWnd, the fortress official's sign-up window
## (ginterface id 303: 451 x 474 on mframe_wnd_; resinfo\
## iffortresswarapplywnd.txt and ...slot.txt). READ (Create c:0x760480, dates
## c:0x75fb30, rows c:0x761d40, c:0x763030):
## - the war's dates (505) and the sign-up's (504), "%s : %s" with
##   UIIT_STT_SCHEDULE_PERIOD;
## - a row of 397 x 33 for each fortress the official serves, on
##   gil_bar02_deselect.ddj, and empty ones up to eight: its name (600), the
##   guild that holds it (601), a button (602);
## - the button says what it does: apply to attack, or to defend when the
##   holder is in the player's union, or take that back.
## INFERRED: only the rows' place in the list, at the scroll manager's rect.

const LAYOUT := "resinfo\\iffortresswarapplywnd.txt"
const ROW_LAYOUT := "resinfo\\iffortresswarapplywndslot.txt"
const SIZE := Vector2(451, 474)
const ROW := Vector2(397, 33)
const ROWS := 8
const ROW_ART := "interface\\guild\\gil_bar02_deselect.ddj"
const P := "GDR_FORTRESS_WAR_APPLY_"
## A row's button: its state is also the question asked.
enum {ATTACK, CANCEL_ATTACK, DEFEND, CANCEL_DEFEND}
static var BUTTON := ["UIIT_CTL_FORT_OFFICAL_OCCUPYAPPLY", "UIIT_CTL_FORT_OFFICAL_OCCUPYAPPLY_CANCEL",
	"UIIT_CTL_FORT_OFFICAL_UNIONAPPLY", "UIIT_CTL_FORT_OFFICAL_UNIONAPPLY_CANCEL"]

signal asked(fortress: int, state: int)

## Fortress id -> its row.
var rows := {}
var _list: Control

func build_request(builder: UiBuilder, title: String) -> bool:
	name = "FortressRequest"
	frame_ddj = "interface\\frame\\mframe_wnd_"
	if not build_shell(builder, SIZE, "", title, LAYOUT):
		return false
	var head := builder.build_section(builder.load_layout(LAYOUT), "FortressInfoSolt")
	if head == null:
		return false
	add_child(head)
	UiBuilder.settle_authored_rects(head)
	# The help of the heads and the dates (READ c:0x760544..0x7606f7).
	for h in [["FORTRESSNAME", "FORTRESS"], ["OCCUPYGUILD", "GUILD"], ["APPLY", "APPLICATION"]]:
		HelpTips.set_tip(head.get_node_or_null("%sFORTRESS_INFO_SLOT_%s_BUTTON" % [P, h[0]]) as Control, text("UIIT_MSG_TP_FORT_WARAPPLY_" + h[1], ""))
	for d in ["BLACKSQUARE_01", "WARDATE_STA", "APPLYDATE_STA"]:
		HelpTips.set_tip(root.get_node_or_null(P + d) as Control, text("UIIT_MSG_TP_FORT_WARAPPLY_INFO", ""))
	# The layout writes "0" on the header's end piece; not drawn (OURS).
	_builder.set_static_text(head.get_node_or_null(P + "FORTRESS_INFO_SLOT_SLOT_STATIC"), "")
	_list = head.get_node_or_null(P + "FORTRESS_INFO_SLOT_SCROLLMGR") as Control
	return _list != null

## The dates as the server gave them, each [month, day, hour, minute].
func show_dates(war_start: Array, war_end: Array, request_start: Array, request_end: Array) -> void:
	_say_dates("WARDATE_STA", "UIIT_STT_FORT_OFFICAL_TEXT1", war_start + war_end)
	_say_dates("APPLYDATE_STA", "UIIT_STT_FORT_OFFICAL_TEXT2", request_start + request_end)

func _say_dates(part_name: String, key: String, dates: Array) -> void:
	var n := root.get_node_or_null(P + part_name) as Control
	if n != null:
		_builder.set_static_text(n, "%s : %s" % [text(key, key),
			text("UIIT_STT_SCHEDULE_PERIOD", "%02d-%02d %02d:%02d ~ %02d-%02d  %02d:%02d") % dates])

## What the button of a fortress does (READ c:0x763030): `request` is the
## guild's sign-up {fortress, union}, empty for none.
static func state_of(fortress: int, request: Dictionary, holder_allied: bool) -> int:
	if int(request.get("fortress", 0)) == fortress:
		return CANCEL_DEFEND if request["union"] else CANCEL_ATTACK
	return DEFEND if holder_allied else ATTACK

## `fortresses`: [{id, name, guild, state}].
func show_rows(fortresses: Array) -> void:
	for c in _list.get_children():
		_list.remove_child(c)
		c.queue_free()
	rows = {}
	for i in maxi(ROWS, fortresses.size()):
		var row := TextureRect.new()
		row.name = "Row%d" % i
		row.texture = _builder.load_texture(ROW_ART)
		row.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		row.mouse_filter = Control.MOUSE_FILTER_IGNORE
		row.position = Vector2(0, i * ROW.y)
		row.size = ROW
		_list.add_child(row)
		if i >= fortresses.size():
			continue
		var f: Dictionary = fortresses[i]
		var s := _builder.build_section(_builder.load_layout(ROW_LAYOUT), "Create")
		if s == null:
			continue
		row.add_child(s)
		UiBuilder.settle_authored_rects(s)
		_builder.set_static_text(s.get_node(P + "SLOT_FORTRESS_NAME_DATA_STA"), String(f["name"]))
		_builder.set_static_text(s.get_node(P + "SLOT_GUILD_NAME_DATA_STA"), String(f["guild"]))
		var b := s.get_node(P + "SLOT_OCCUPYAPPLY_BUTTON") as BaseButton
		_builder.set_button_text(b, text(BUTTON[f["state"]], "Apply"))
		b.pressed.connect(func() -> void: asked.emit(int(f["id"]), int(f["state"])))
		rows[int(f["id"])] = s

func row_button(fortress: int) -> BaseButton:
	return (rows[fortress] as Control).get_node(P + "SLOT_OCCUPYAPPLY_BUTTON") as BaseButton if rows.has(fortress) else null
