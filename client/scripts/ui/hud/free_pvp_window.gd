extends Control
class_name FreePvpWindow

## Round 898: the Free PvP Status window (CNIFFreeBattlePvp, window 0xbb,
## `res_ui\frpvp.2dt`; docs/protocol/pvp.md 1.1). READ in sro_client.exe
## unless a line says otherwise:
## - placed at (screen width - 207, 77) (FUN_00799a20: SetPos(width - 0xcf,
##   0x4d)), left of the minimap; MEASURED the same place at 1280 wide;
## - the file's records: 187 the window, 5 frpvp_frame01 (the top), 8 the
##   collapse bar (frpvp_button.ddj), 2 the slot (CNIFFreeBattlePvpSlot) with
##   6 frpvp_frame02, the five check boxes 9..13 (com_radiobutton) beside the
##   crossed swords 14 red, 16 gray, 15 blue, 17 white, 18 yellow, and Cancel
##   7 (UIIT_STT_FRPVP_BUTTON_OFF) -- MEASURED, the rows from the top are red,
##   gray, blue, white, yellow;
## - MEASURED: the collapse bar folds the rows and Cancel away and shows its
##   down arrow (frpvp_button2.ddj), and unfolds them; it has no tooltip;
## - MEASURED: a row's tooltip is its team's text (UIIT_STT_FRPVP_RED..),
##   Cancel's is UIIT_STT_FRPVP_CANCEL; one row is ticked at most.
## What a click does is FreePvpNet.Model's; this file only draws.

signal row_clicked(team: int)
signal cancel_clicked

const FILE := "res_ui\\frpvp.2dt"
const ID_TOP := 5
const ID_COLLAPSE := 8
const ID_CANCEL := 7
## Check box id -> team, and the team's crossed swords.
const ROW_IDS := {9: FreePvpNet.CAPE_RED, 10: FreePvpNet.CAPE_GRAY, 11: FreePvpNet.CAPE_BLUE,
	12: FreePvpNet.CAPE_WHITE, 13: FreePvpNet.CAPE_YELLOW}
const ICON_IDS := {14: FreePvpNet.CAPE_RED, 16: FreePvpNet.CAPE_GRAY, 15: FreePvpNet.CAPE_BLUE,
	17: FreePvpNet.CAPE_WHITE, 18: FreePvpNet.CAPE_YELLOW}
const BAR_UP := "interface\\frpvp\\frpvp_button.ddj"
const BAR_DOWN := "interface\\frpvp\\frpvp_button2.ddj"
## FUN_00799a20's place, from the screen's right edge and top.
const RIGHT_OFFSET := 207
const TOP := 77

var _builder: UiBuilder
var root: Control
var collapse: TextureButton
var cancel: TextureButton
## team -> its check box.
var boxes := {}
## What the bar folds away: every record but the window, its top and the bar.
var _folding: Array[Control] = []
var collapsed := false

func build(builder: UiBuilder) -> bool:
	_builder = builder
	if builder == null:
		return false
	var file := builder.load_2dt(FILE)
	if file == null or file.records.is_empty():
		return false
	return build_from(builder, file)

## build() on a parsed file (the tests give a synthetic one).
func build_from(builder: UiBuilder, file: TwoDtReader.TwoDtFile) -> bool:
	_builder = builder
	root = TwoDtBuilder.new(builder).build(file, FILE)
	if root == null:
		return false
	name = "FreePvpWindow"
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(root)
	var box := file.rect_in_root(0)
	for i in range(1, file.records.size()):
		box = box.merge(file.rect_in_root(i))
	anchor_left = 1.0
	anchor_right = 1.0
	offset_left = -RIGHT_OFFSET
	offset_top = TOP
	offset_right = -RIGHT_OFFSET + box.end.x
	offset_bottom = TOP + box.end.y
	collapse = find(ID_COLLAPSE) as TextureButton
	cancel = find(ID_CANCEL) as TextureButton
	if collapse != null:
		collapse.pressed.connect(toggle_collapsed)
	if cancel != null:
		cancel.tooltip_text = _text(FreePvpNet.CANCEL_TOOLTIP_KEY)
		cancel.pressed.connect(func() -> void: cancel_clicked.emit())
	for id in ROW_IDS:
		var team := int(ROW_IDS[id])
		var b := find(int(id)) as TextureButton
		if b == null:
			continue
		boxes[team] = b
		b.tooltip_text = _text(String(FreePvpNet.ROW_TOOLTIP_KEYS[team]))
		b.pressed.connect(func() -> void: row_clicked.emit(team))
	for id in ICON_IDS:
		var icon := find(int(id))
		if icon != null:
			icon.tooltip_text = _text(String(FreePvpNet.ROW_TOOLTIP_KEYS[int(ICON_IDS[id])]))
			icon.mouse_filter = Control.MOUSE_FILTER_PASS
	for c in root.get_children():
		if c is Control and c.has_meta(TwoDtBuilder.META_ID):
			var cid := int(c.get_meta(TwoDtBuilder.META_ID))
			if cid != ID_TOP and cid != ID_COLLAPSE:
				_folding.append(c)
	set_checked(FreePvpNet.CAPE_NONE)
	return true

## The record with this id anywhere under the window.
func find(id: int) -> Control:
	return _find_under(root, id)

static func _find_under(at: Node, id: int) -> Control:
	if at == null:
		return null
	for c in at.get_children():
		if c is Control and c.has_meta(TwoDtBuilder.META_ID) and int(c.get_meta(TwoDtBuilder.META_ID)) == id:
			return c
		var deeper := _find_under(c, id)
		if deeper != null:
			return deeper
	return null

func _text(key: String) -> String:
	var t := _builder.resolve_text(key) if _builder != null else ""
	if t == "" or t == key:
		t = String(FreePvpNet.FALLBACK_TEXT.get(key, key))
	return t

## Ticks `team`'s box alone (0: none).
func set_checked(team: int) -> void:
	for t in boxes:
		var b: TextureButton = boxes[t]
		var on := int(t) == team
		b.set_pressed_no_signal(on)
		var mark := b.get_node_or_null(TwoDtBuilder.MARK_NODE) as CanvasItem
		if mark != null:
			mark.visible = on

## The ticked team, 0 for none (tests and QA).
func checked() -> int:
	for t in boxes:
		if (boxes[t] as TextureButton).button_pressed:
			return int(t)
	return FreePvpNet.CAPE_NONE

## The rows take clicks or not (FUN_005a54e0 during a change); Cancel always
## does.
func set_rows_enabled(on: bool) -> void:
	for t in boxes:
		(boxes[t] as TextureButton).disabled = not on

## The collapse bar (MEASURED): the rows fold away and the arrow turns.
func toggle_collapsed() -> void:
	collapsed = not collapsed
	for c in _folding:
		c.visible = not collapsed
	if collapse != null and _builder != null:
		var base := BAR_DOWN if collapsed else BAR_UP
		var normal := _builder.load_texture(base)
		if normal != null:
			collapse.texture_normal = normal
			collapse.texture_hover = _builder.load_texture(_builder._insert_suffix(base, "_focus"))
			collapse.texture_pressed = _builder.load_texture(_builder._insert_suffix(base, "_press"))
