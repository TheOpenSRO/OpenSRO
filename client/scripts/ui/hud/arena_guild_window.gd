extends ArenaWindow
class_name ArenaGuildWindow

## Round 1040: who of the guild comes along (CNIFBattleArenaGuildWnd, window
## 0xa0, `res_ui\arena_guilduser_select.2dt`; READ c:0x582b40, c:0x582370,
## c:0x582600, c:0x580dd0): the guild's members on the left, the ones picked on
## the right, eight rows each with a scroll, an arrow each way, and the two
## counts above ("%d / %d", the picked ones of 16). OURS: a double click moves
## a member too, the master is left out of the left list (the server adds the
## sender), and members who are offline are not offered.

const FILE := "res_ui\\arena_guilduser_select.2dt"
const ROWS := 8
const ID_LEFT := 100
const ID_RIGHT := 200
const ID_ADD := 10
const ID_REMOVE := 11
const ID_OK := 12
const ID_CANCEL := 13
const ID_BAR := 10
const ID_LEVEL := 11
const ID_NAME := 12
const ID_GUILD_COUNT := 20
const ID_PICKED_COUNT := 21

signal chosen(ids: PackedInt64Array)
signal cancelled

## [id, level, name] each.
var left: Array = []
var right: Array = []
var _sel := [-1, -1]
var _top := [0, 0]

func build(b: UiBuilder) -> bool:
	return build_file(b, FILE)

func _ready_window() -> void:
	name = "ArenaGuildWindow"
	wire_drag()
	for id in [ID_ADD, ID_REMOVE, ID_OK, ID_CANCEL]:
		var b := at([id]) as BaseButton
		if b != null:
			b.pressed.connect(_on_button.bind(id))
	for side in 2:
		for i in ROWS:
			var slot := at([_first(side) + i])
			if slot == null:
				continue
			slot.mouse_filter = Control.MOUSE_FILTER_STOP
			for c in slot.get_children():
				(c as Control).mouse_filter = Control.MOUSE_FILTER_IGNORE
			slot.gui_input.connect(_on_row_input.bind(side, i))

func _first(side: int) -> int:
	return ID_LEFT if side == 0 else ID_RIGHT

func _list(side: int) -> Array:
	return left if side == 0 else right

func set_members(rows: Array) -> void:
	left = rows.duplicate()
	right = []
	_sel = [-1, -1]
	_top = [0, 0]
	refresh()

func refresh() -> void:
	for side in 2:
		var list := _list(side)
		_top[side] = clampi(_top[side], 0, maxi(0, list.size() - ROWS))
		for i in ROWS:
			var n: int = _top[side] + i
			var slot := _first(side) + i
			put(at([slot, ID_LEVEL]), str(list[n][1]) if n < list.size() else "")
			put(at([slot, ID_NAME]), str(list[n][2]) if n < list.size() else "")
			light(at([slot, ID_BAR]), n < list.size() and n == _sel[side])
	put(at([ID_GUILD_COUNT]), ArenaNet.fill(words("UIIT_STT_ARENA_CONSTITUTION_WINDOW_GUILDSMAN"),
		[left.size(), left.size() + right.size()]))
	put(at([ID_PICKED_COUNT]), ArenaNet.fill(words("UIIT_STT_ARENA_CONSTITUTION_WINDOW_ARENA_ENTRY"),
		[right.size(), ArenaNet.MAX_GUESTS]))

func select(side: int, index: int) -> void:
	_sel[side] = index if index < _list(side).size() else -1
	refresh()

## Moves the selected member of `side` to the other list.
func move(side: int) -> void:
	var from := _list(side)
	var i: int = _sel[side]
	if i < 0 or i >= from.size() or (side == 0 and right.size() >= ArenaNet.MAX_GUESTS):
		return
	_list(1 - side).append(from[i])
	from.remove_at(i)
	_sel[side] = mini(i, from.size() - 1)
	refresh()

func picked_ids() -> PackedInt64Array:
	var out := PackedInt64Array()
	for m in right:
		out.append(int(m[0]))
	return out

func _on_row_input(event: InputEvent, side: int, row: int) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	match mb.button_index:
		MOUSE_BUTTON_LEFT:
			select(side, _top[side] + row)
			if mb.double_click:
				move(side)
		MOUSE_BUTTON_WHEEL_UP:
			_top[side] -= 1
			refresh()
		MOUSE_BUTTON_WHEEL_DOWN:
			_top[side] += 1
			refresh()

func _on_button(id: int) -> void:
	match id:
		ID_ADD:
			move(0)
		ID_REMOVE:
			move(1)
		ID_OK:
			chosen.emit(picked_ids())
		ID_CANCEL:
			cancelled.emit()
