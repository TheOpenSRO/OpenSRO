extends RefCounted
class_name MinimapButtons

## One grid per HUD. Hidden and late-created actions keep their IDs.
## The array order is the wire order. Defaults count across each row from 1.
##
## Round 1187 (OURS, the user: "should auto move to have no empty slots"): an
## ID gives the order, not a fixed place. The shown icons fill the slots from 1
## without a gap, and close up or make room as one hides or shows.
const ACTIONS := ["macro", "chest", "server_menu", "quests", "letters"]
const LIMIT := 12
const FRAME_INSET := 129.0
## MEASURED mm_window.ddj: the S occupies columns 62..66. A three-pixel
## gap puts the midpoint on the middle pixel without fractional icon edges.
const SOUTH_X := 64.5
const ICON_SIZE := Vector2(40, 40)
const GAP := 3.0
const META := &"_minimap_buttons"

var _ids := PackedByteArray()
var _icons := {}
## Round 1046: icons with no wire action, each in the first slot no action
## has.
var _extras: Array[Control] = []

static func for_host(host: Control) -> MinimapButtons:
	if host.has_meta(META):
		return host.get_meta(META) as MinimapButtons
	var grid := MinimapButtons.new()
	host.set_meta(META, grid)
	if host.is_inside_tree():
		grid._watch(host)
	else:
		host.ready.connect(grid._watch.bind(host), CONNECT_ONE_SHOT)
	return grid

func _watch(host: Control) -> void:
	host.get_viewport().size_changed.connect(refresh)
	host.resized.connect(refresh)
	refresh()

static func valid(ids: PackedByteArray) -> bool:
	if ids.size() != ACTIONS.size():
		return false
	for id in ids:
		if id < 1 or id > LIMIT or ids.count(id) != 1:
			return false
	return true

func configure(ids: PackedByteArray) -> void:
	if valid(ids):
		_ids = ids.duplicate()
		refresh()

static func slot_position(view: Vector2, id: int) -> Vector2:
	var center := view.x - FRAME_INSET + SOUTH_X
	var x := center + GAP / 2.0 if id % 2 == 0 else center - GAP / 2.0 - ICON_SIZE.x
	return Vector2(x, 180.0 + floorf((id - 1) / 2.0) * 44.0)

func register(action: String, icon: Control) -> void:
	assert(action in ACTIONS)
	_icons[action] = icon
	_follow(icon)
	refresh()

func register_extra(icon: Control) -> void:
	if not _extras.has(icon):
		_extras.append(icon)
		_follow(icon)
	refresh()

func _follow(icon: Control) -> void:
	for change in [icon.visibility_changed, icon.tree_entered, icon.tree_exited]:
		if not change.is_connected(refresh):
			change.connect(refresh)

func extra_slot(n: int) -> int:
	for id in range(1, LIMIT + 1):
		var used := id <= ACTIONS.size() if _ids.is_empty() else _ids.has(id)
		if not used:
			if n == 0:
				return id
			n -= 1
	return LIMIT

## The icons on the HUD, in the order of their IDs: hidden ones are left out.
func shown() -> Array[Control]:
	var rows: Array = []
	for action in _icons:
		var index := ACTIONS.find(action)
		rows.append([index + 1 if _ids.is_empty() else int(_ids[index]), rows.size(), _icons[action]])
	_extras = _extras.filter(func(c) -> bool: return is_instance_valid(c))
	for i in _extras.size():
		rows.append([extra_slot(i), rows.size(), _extras[i]])
	rows.sort_custom(func(a: Array, b: Array) -> bool: return a[0] < b[0] or (a[0] == b[0] and a[1] < b[1]))
	var out: Array[Control] = []
	for row in rows:
		if is_instance_valid(row[2]) and row[2].is_inside_tree() and row[2].visible:
			out.append(row[2])
	return out

func refresh() -> void:
	var icons := shown()
	for i in icons.size():
		var icon := icons[i]
		icon.set_anchors_preset(Control.PRESET_TOP_LEFT)
		icon.size = ICON_SIZE
		icon.global_position = slot_position(icon.get_viewport_rect().size, i + 1)
