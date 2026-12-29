extends Control

## The quest helper, `CNIFMiniQuestWnd` (round 1166): up to three quests with
## their objectives on the screen, chosen by the check boxes of the quest
## window. Built from `res_ui\questminilist.2dt`. Read from sro_client.exe
## unless a line says otherwise:
##
## - The check box (c:0x6e55d0) loads the file when its window (0xad) is not
##   there and adds the quest at the end; a fourth is refused with
##   UIIT_CTL_QUEST_HELPER_FULL and the box unticked. The last box unticked
##   takes the window away (c:0x6e5705).
## - The window's OnCreate (c:0x5c4ef0) puts it at x = the screen's width less
##   0x144, keeping the file's y.
## - Three slots, `CNIFMiniQuestSlot`: the art, a button (56) and a title (57).
##   They fill in file order, as the quest window's rows do; each is put under
##   the one before by that one's height (c:0x5c89d0).
## - A slot (c:0x5c8320): the title is the quest's name, "[%s] %s" with
##   UIIT_STT_PARTY for a quest of divide type 1 and UIIT_STT_GUILDVIEW for 2.
##   Objective i (from 1) is a text of the title's size, i of its heights and
##   6 below it, left aligned: "[%s] %s" of UIIT_STT_QUEST_ING in 0xffefdaa4
##   or UIIT_STT_QUEST_END in 0xffff9c68, and the objective's own text. The
##   slot's height is the file's, the lines' and 10.
## - The button folds the slot to its title and back (c:0x5c8c60), its art
##   qst_list_close_button while open and qst_list_open_button while folded.
## - A changed quest redraws (c:0x5c8fb0), a removed one goes (c:0x5c8db0),
##   and the choice lives through a new world entry (c:0x787976 / c:0x787184).
##
## OURS: a fold belongs to the quest, not to the slot (the original's slot
## keeps its old title when another quest moves into a folded one); only the
## buttons take the mouse, so a click between the lines still reaches the
## world; the lines are centred on their height.

const TwoDtBuilder = preload("res://scripts/ui/twodt_builder.gd")

const LAYOUT := "res_ui\\questminilist.2dt"
const SLOT_CLASS := "CNIFMiniQuestSlot"
const ID_BUTTON := 56
const ID_TITLE := 57
const RIGHT := 0x144
const LINE_GAP := 6
const BOTTOM_GAP := 10
const PREFIX := {1: "UIIT_STT_PARTY", 2: "UIIT_STT_GUILDVIEW"}
const ART_OPEN := "interface\\quest\\qst_list_close_button"
const ART_FOLDED := "interface\\quest\\qst_list_open_button"
const LINES := "Lines"

var tables: QuestTables
var _builder: UiBuilder
var _twodt: TwoDtBuilder
var _root: Control
var _slots: Array[Control] = []
var _slot_height: Array[float] = []
var _top := 0.0
var _folded: Dictionary = {}
var _shown: Array = []

func build(builder: UiBuilder) -> bool:
	_builder = builder
	var file := builder.load_2dt(LAYOUT) if builder != null else null
	if file == null or file.records.is_empty():
		return false
	_twodt = TwoDtBuilder.new(builder)
	_root = _twodt.build(file, LAYOUT)
	if _root == null:
		return false
	_top = float(file.root().rect.position.y)
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	_root.position = Vector2.ZERO
	add_child(_root)
	_let_through(_root)
	for c in _root.get_children():
		if c is Control and str(c.get_meta(TwoDtBuilder.META_CLASS, "")) == SLOT_CLASS:
			var slot := c as Control
			_slots.append(slot)
			_slot_height.append(slot.size.y)
			slot.visible = false
			var button := TwoDtBuilder.child(slot, ID_BUTTON) as BaseButton
			if button != null:
				button.mouse_filter = Control.MOUSE_FILTER_STOP
				button.pressed.connect(_on_fold.bind(slot))
	visible = false
	return not _slots.is_empty()

func _let_through(node: Node) -> void:
	if node is Control:
		(node as Control).mouse_filter = Control.MOUSE_FILTER_IGNORE
	for c in node.get_children():
		_let_through(c)

func _ready() -> void:
	get_viewport().size_changed.connect(place)
	place()

func place() -> void:
	if is_inside_tree():
		position = Vector2(get_viewport_rect().size.x - RIGHT, _top)

## Draws `quests`, [quest id, QuestNet.View] pairs in the order chosen.
func show_quests(quests: Array) -> void:
	_shown = quests.slice(0, _slots.size())
	var ids := _shown.map(func(pair: Array) -> int: return int(pair[0]))
	for id in _folded.keys():
		if not ids.has(id):
			_folded.erase(id)
	var y := _slots[0].position.y if not _slots.is_empty() else 0.0
	for i in _slots.size():
		var slot := _slots[i]
		slot.visible = i < _shown.size()
		if not slot.visible:
			slot.set_meta("quest_id", 0)
			continue
		_fill(slot, _slot_height[i], int(_shown[i][0]), _shown[i][1] as QuestNet.View)
		slot.position.y = y
		y += slot.size.y
	visible = not _shown.is_empty()

func title_of(quest_id: int, v: QuestNet.View) -> String:
	var title := tables.title_of(quest_id) if tables != null else Locale.t("quest.number", {"number": quest_id})
	if PREFIX.has(v.state):
		return "[%s] %s" % [_builder.resolve_text(PREFIX[v.state]), title]
	return title

func _fill(slot: Control, height: float, quest_id: int, v: QuestNet.View) -> void:
	slot.set_meta("quest_id", quest_id)
	var title := TwoDtBuilder.child(slot, ID_TITLE)
	if title != null:
		_twodt.set_text(title, title_of(quest_id, v))
	var lines := slot.get_node_or_null(LINES) as Control
	if lines == null:
		lines = Control.new()
		lines.name = LINES
		lines.mouse_filter = Control.MOUSE_FILTER_IGNORE
		slot.add_child(lines)
	for old in lines.get_children():
		lines.remove_child(old)
		old.queue_free()
	var folded := _folded.has(quest_id)
	_set_art(slot, ART_FOLDED if folded else ART_OPEN)
	if not folded and title != null:
		for i in v.missions.size():
			_add_line(lines, title, i + 1, v.missions[i] as QuestNet.Mission)
			height += title.size.y
		height += BOTTOM_GAP
	slot.size.y = height

func _add_line(lines: Control, title: Control, n: int, m: QuestNet.Mission) -> void:
	var line := Control.new()
	line.mouse_filter = Control.MOUSE_FILTER_IGNORE
	line.position = title.position + Vector2(0, title.size.y * n + LINE_GAP)
	line.size = title.size
	var colour := QuestWindow.COLOUR_ING if m.open else QuestWindow.COLOUR_END
	line.set_meta(TwoDtBuilder.META_TEXT_STYLE, [colour, 0, 1, 0])
	lines.add_child(line)
	var status := _builder.resolve_text(QuestWindow.STATUS_ING if m.open else QuestWindow.STATUS_END)
	var fmt := tables.resolve(m.text, m.text) if tables != null else m.text
	_twodt.set_text(line, "[%s] %s" % [status, QuestNet.format_objective(fmt, m.values)])

func _set_art(slot: Control, base: String) -> void:
	var button := TwoDtBuilder.child(slot, ID_BUTTON) as TextureButton
	if button == null or str(button.get_meta("art", "")) == base:
		return
	button.set_meta("art", base)
	button.texture_normal = _builder.load_texture(base + ".ddj")
	button.texture_hover = _builder.load_texture(base + "_focus.ddj")
	button.texture_pressed = _builder.load_texture(base + "_press.ddj")

func _on_fold(slot: Control) -> void:
	var id := int(slot.get_meta("quest_id", 0))
	if id == 0:
		return
	if not _folded.erase(id):
		_folded[id] = true
	show_quests(_shown)

## The slots on the screen as [title, height, y, lines], for the tests.
func drawn() -> Array:
	var out: Array = []
	for slot in _slots:
		if slot.visible:
			var lines := slot.get_node(LINES).get_children().map(func(l: Node) -> String: return TwoDtBuilder.text_of(l))
			out.append([TwoDtBuilder.text_of(TwoDtBuilder.child(slot, ID_TITLE)), slot.size.y, slot.position.y, lines])
	return out
