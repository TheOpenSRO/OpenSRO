extends PartyMatchBox
class_name FortressClassWindow

## Round 1062: the battle aide's "Upgrade type": which class a guard tower
## becomes. CIFCheckConfirmWnd (resinfo\\ifcheckconfirmwnd.txt, filled by
## c:0x754840). The layout has two choices, 30 apart; READ four classes
## (c:0x75c990). INFERRED: the other two below them, and the window's size.

const LAYOUT := "resinfo\\ifcheckconfirmwnd.txt"
const PITCH := 30.0
const WIDTH := 226.0
const HEIGHT := 192.0
## A class's object -> its words.
static var WORDS := {"_LIGHTNING_": ["UIIT_STT_FORT_BATTLEAIDE_UPGRADE_LIGTHNING", "Lightning attack class"],
	"_BLAZE_": ["UIIT_STT_FORT_BATTLEAIDE_UPGRADE_BLAZE", "Flame class"],
	"_FREEZING_": ["UIIT_STT_FORT_BATTLEAIDE_UPGRADE_FREEZING", "Freezing class"],
	"_DARK_": ["UIIT_STT_FORT_BATTLEAIDE_UPGRADE_DARK", "Darkness class"]}

signal picked(kind: int)

func build_classes(builder: UiBuilder, codes: Array) -> bool:
	name = "FortressClass"
	var more := PITCH * (codes.size() - 2)
	if not build_shell(builder, Vector2(WIDTH, HEIGHT + more), "UIIT_PAG_FORT_BATTLEAIDE_UPGRADETYPE", "Upgrade type", LAYOUT):
		return false
	for part in ["GDR_CHECK_CONFIRM_BTN1", "GDR_CHECK_CONFIRM_BTN2", "GDR_CHECK_CONFIRM_STA1", "GDR_CHECK_CONFIRM_STA2"]:
		var n := node(part)
		if n != null:
			root.remove_child(n)
			n.free()
	# Built again at their size: a frame's pieces are laid when it is made.
	for part in ["TILE_1", "BLACKSQUARE", "BG"]:
		var n := node("GDR_GUILD_POSITION_GRANT_" + part)
		var def: UiLayoutParser.ControlDef = null
		for d: UiLayoutParser.ControlDef in builder.load_layout(LAYOUT).get_section("Create").controls:
			if d.name == "GDR_GUILD_POSITION_GRANT_" + part:
				def = d
		if n == null or def == null:
			continue
		var taller := UiLayoutParser.ControlDef.new()
		for field in def.get_property_list():
			if field["usage"] & PROPERTY_USAGE_SCRIPT_VARIABLE:
				taller.set(field["name"], def.get(field["name"]))
		taller.rect.size.y += int(more)
		var at := n.get_index()
		root.remove_child(n)
		n.free()
		var again := builder.build_control(taller)
		root.add_child(again)
		root.move_child(again, at)
		UiBuilder.settle_authored_rects(again)
	var words := []
	for code: String in codes:
		var w := [code, code]
		for part in WORDS:
			if code.contains(part):
				w = WORDS[part]
		words.append(text(w[0], w[1]))
	var group := Control.new()
	group.name = "Classes"
	root.add_child(group)
	build_radio(group, "class", words, Vector2(62, 66), PITCH, 20, 118, false, false)
	for spec in [["OK", true], ["CANCEL", false]]:
		var b := button("GDR_GUILD_POSITION_GRANT_BTN_" + spec[0])
		if b == null:
			return false
		b.position.y += more
		b.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(b.position, b.size))
		b.pressed.connect(func() -> void:
			if spec[1]:
				picked.emit(choice("class"))
			close())
	return true
