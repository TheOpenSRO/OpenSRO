extends RefCounted
class_name OptionGamePage

## The Option window's Game tab (round 1094), pane 149 of optionwnd.2dt: four
## sub-tabs (103 checked first, READ 0x600817) over the frame 104's twenty
## CNIFGameOptionSlots (label 200, check box 201), filled with the checked
## sub-tab's rows in order; the slots left over are hidden (READ 0x5fc690).
## No sub-tab has more rows than slots, so the scroll bar 546 has nothing to
## do. The rows and their values are GameOptions'.

const ID_PANE := 149
const ID_FRAME := 104
const ID_LABEL := 200
const ID_BOX := 201
## OURS: how faint a row is that nothing answers to yet.
const FAINT := 0.45

var edit := {}
var tab := GameOptions.TAB_DISPLAY
var _slots: Array = []
var _labels: Array = []
var _boxes: Array = []
var _records: Array = []
var _twodt: TwoDtBuilder
var _builder: UiBuilder
var _pane: Control

func _init(builder: UiBuilder, twodt: TwoDtBuilder, panel_root: Control, file: TwoDtReader.TwoDtFile) -> void:
	_builder = builder
	_twodt = twodt
	_pane = TwoDtBuilder.find_path(panel_root, [ID_PANE])
	var frame := TwoDtBuilder.find_path(panel_root, [ID_PANE, ID_FRAME])
	edit = GameOptions.values().duplicate()
	edit["beginner_mark"] = GameOptions.beginner_now()[0]
	if frame == null:
		return
	for r in file.records:
		if r.parent_id != ID_FRAME or r.name != OptionWindow.GAME_SLOT_CLASS:
			continue
		var slot := TwoDtBuilder.find_path(frame, [r.id])
		if slot == null:
			continue
		var n := _slots.size()
		_slots.append(slot)
		_labels.append(TwoDtBuilder.find_path(slot, [ID_LABEL]))
		var box := TwoDtBuilder.find_path(slot, [ID_BOX]) as BaseButton
		_boxes.append(box)
		_records.append(file.records[r.children[0]] if not r.children.is_empty() else null)
		if box != null:
			box.toggled.connect(func(on: bool) -> void: _toggled(n, on))
	for id in GameOptions.TABS:
		var b := TwoDtBuilder.find_path(_pane, [id]) as BaseButton
		if b != null:
			var which: int = id
			b.pressed.connect(func() -> void: show_tab(which))
	show_tab(GameOptions.TAB_DISPLAY)

func show_tab(id: int) -> void:
	tab = id
	# The checked one last: the four may name one pane.
	for other in GameOptions.TABS:
		if other != id:
			TwoDtBuilder.set_tab_checked(TwoDtBuilder.find_path(_pane, [other]), false)
	TwoDtBuilder.set_tab_checked(TwoDtBuilder.find_path(_pane, [id]), true)
	var rows: Array = GameOptions.rows[id]
	for i in _slots.size():
		var used := i < rows.size()
		(_slots[i] as CanvasItem).visible = used
		if used and _labels[i] != null:
			_twodt.set_text(_labels[i], _builder.resolve_text(String(rows[i][1])), _records[i])
	refresh()

## The check boxes from the edited values.
func refresh() -> void:
	var rows: Array = GameOptions.rows[tab]
	for i in mini(rows.size(), _slots.size()):
		var key := String(rows[i][0])
		var usable := not GameOptions.not_built.has(key)
		if key == "beginner_mark":
			usable = bool(edit[key]) or GameOptions.beginner_now()[1]
		if key == "caution_sound":
			usable = usable and GameOptions.sound_allowed(edit)
		(_slots[i] as CanvasItem).modulate.a = 1.0 if usable else FAINT
		var box := _boxes[i] as BaseButton
		if box == null:
			continue
		box.disabled = not usable
		box.set_pressed_no_signal(bool(edit[key]))
		var mark := box.get_node_or_null(TwoDtBuilder.MARK_NODE) as CanvasItem
		if mark != null:
			mark.visible = bool(edit[key])

func _toggled(slot: int, on: bool) -> void:
	var rows: Array = GameOptions.rows[tab]
	if slot >= rows.size():
		return
	var key := String(rows[slot][0])
	edit[key] = on
	GameOptions.settle(edit, key)
	refresh()

## Default, on this tab: every row of every sub-tab.
func press_default() -> void:
	edit = GameOptions.defaults()
	edit["beginner_mark"] = GameOptions.beginner_now()[0]
	refresh()

func store() -> void:
	GameOptions.beginner_wanted = bool(edit["beginner_mark"])
	GameOptions.beginner_asked = true
	GameOptions.store(edit)

## The box of a row of the sub-tab shown (tests).
func box_of(key: String) -> BaseButton:
	var rows: Array = GameOptions.rows[tab]
	for i in rows.size():
		if rows[i][0] == key:
			return _boxes[i]
	return null
