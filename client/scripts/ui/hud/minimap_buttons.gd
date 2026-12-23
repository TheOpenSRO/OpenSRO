extends RefCounted
class_name MinimapButtons

## One grid per HUD. Hidden and late-created actions keep their IDs.
## The array order is the wire order. Defaults count across each row from 1.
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
	refresh()

func register_extra(icon: Control) -> void:
	if not _extras.has(icon):
		_extras.append(icon)
	refresh()

func extra_slot(n: int) -> int:
	for id in range(1, LIMIT + 1):
		var used := id <= ACTIONS.size() if _ids.is_empty() else _ids.has(id)
		if not used:
			if n == 0:
				return id
			n -= 1
	return LIMIT

func refresh() -> void:
	for action in _icons:
		if not is_instance_valid(_icons[action]):
			continue
		var icon := _icons[action] as Control
		if not icon.is_inside_tree():
			continue
		var index := ACTIONS.find(action)
		var id := index + 1 if _ids.is_empty() else int(_ids[index])
		var target := slot_position(icon.get_viewport_rect().size, id)
		icon.set_anchors_preset(Control.PRESET_TOP_LEFT)
		icon.size = ICON_SIZE
		icon.global_position = target
	_extras = _extras.filter(func(c) -> bool: return is_instance_valid(c))
	for i in _extras.size():
		if _extras[i].is_inside_tree():
			_extras[i].size = ICON_SIZE
			_extras[i].global_position = slot_position(_extras[i].get_viewport_rect().size, extra_slot(i))
