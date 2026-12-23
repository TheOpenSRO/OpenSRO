extends ArenaWindow
class_name ArenaRuleWindow

## Round 1040: the arena's rule window (CNIFBattleArenaRuleWnd, window 0xa2,
## `res_ui\arena_rule_select.2dt`; READ c:0x584c60, c:0x584030, c:0x583a70):
## the goals that are on (score, flag) in the seven rows on the left, the
## picked one's description on the right, Register and Cancel. The original
## picks the first goal when the window opens (INFERRED: Register does nothing
## without one).

const FILE := "res_ui\\arena_rule_select.2dt"
const ID_TEXT := 30
const ID_REGISTER := 8
const ID_CANCEL := 9
const ID_FIRST_ROW := 10
const ROWS := 7
const ID_BAR := 27
const ID_NAME := 29

static var DESCRIPTIONS := {
	ArenaNet.GOAL_SCORE: "UIIT_MSG_ARENA_JOIN_WINDOW_DESCRIPTION_SCORE",
	ArenaNet.GOAL_FLAG: "UIIT_MSG_ARENA_JOIN_WINDOW_DESCRIPTION_FLAG",
}

signal registered(goal: int)
signal cancelled

var goals: Array[int] = []
var picked := -1

func build(b: UiBuilder) -> bool:
	return build_file(b, FILE)

func _ready_window() -> void:
	name = "ArenaRuleWindow"
	wire_drag()
	for id in [ID_REGISTER, ID_CANCEL]:
		var b := at([id]) as BaseButton
		if b != null:
			b.pressed.connect(_on_button.bind(id))
	for i in ROWS:
		var slot := at([ID_FIRST_ROW + i])
		if slot != null:
			slot.mouse_filter = Control.MOUSE_FILTER_STOP
			for c in slot.get_children():
				(c as Control).mouse_filter = Control.MOUSE_FILTER_IGNORE
			slot.gui_input.connect(_on_row_input.bind(i))

func set_goals(bits: int) -> void:
	goals.clear()
	for g in [ArenaNet.GOAL_SCORE, ArenaNet.GOAL_FLAG]:
		if bits & ArenaNet.goal_bit(g):
			goals.append(g)
	for i in ROWS:
		put(at([ID_FIRST_ROW + i, ID_NAME]), words(ArenaNet.goal_key(goals[i])) if i < goals.size() else "")
	pick(0)

func pick(i: int) -> void:
	if i >= goals.size():
		return
	picked = goals[i]
	for n in ROWS:
		light(at([ID_FIRST_ROW + n, ID_BAR]), n == i)
	var box := at([ID_TEXT])
	if box == null:
		return
	var l := box.get_node_or_null("Description") as Label
	if l == null:
		l = Label.new()
		l.name = "Description"
		l.set_anchors_preset(Control.PRESET_FULL_RECT)
		l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		l.mouse_filter = Control.MOUSE_FILTER_IGNORE
		l.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZE_FALLBACK)
		var font := builder.font_at(0)
		if font != null:
			l.add_theme_font_override("font", font)
		box.add_child(l)
	l.text = words(String(DESCRIPTIONS[picked])).replace("\\n", "\n")

func _on_row_input(event: InputEvent, i: int) -> void:
	var mb := event as InputEventMouseButton
	if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
		pick(i)

func _on_button(id: int) -> void:
	if id == ID_CANCEL:
		cancelled.emit()
	elif picked >= 0:
		registered.emit(picked)
