extends PartyMatchBox
class_name FortressMapWindow

## Round 1062: CIFFortressMap, the battle aide's "Structure management"
## (ginterface id 301: 828 x 450 on mframe_wnd_; resinfo\\iffortressmap.txt):
## the fortress's map with an icon for each structure, and beside it the chosen
## one's name, condition, upgrade, defence and durability, with the buttons.
## READ: the map's view 608 x 386 at (3, 2) of its frame (c:0x75d840); the icons
## (c:0x6205b0): 24 x 24, the row's own picture, "_r" when damaged, "_d" when
## destroyed; the words c:0x75cb60; which button works c:0x75c130; the prices
## c:0x75c3b0 (build), c:0x75c530 (repair), c:0x75c750 (upgrade; a first level
## guard tower asks its class before).
## INFERRED: an icon's middle on the structure's place. OURS: the wait for the
## next upgrade is under the durability too, not only in the icon's help.
## OPEN: the player's arrow on this map.

const LAYOUT := "resinfo\\iffortressmap.txt"
const SIZE := Vector2(828, 450)
const P := "GDR_FORTRESS_MAP_"
const VIEW := Rect2(3, 2, 608, 386)
const ICON := Vector2(24, 24)
const NEEDS_CAMP := "_DEFENSIVE_POSITION_"

signal repair_asked(id: int, title: String, gold: int)
signal upgrade_asked(id: int, title: String, gold: int, gp: int, kind: int, build: bool)

var fortress := 0
## The chosen structure's id, 0 for none.
var chosen := 0
var class_window: FortressClassWindow
var _list: Array = []
var _waits := {}
var _waits_at := 0
var _map: WorldmapInfoReader.MapInfo
var _view: Control
var _canvas: Control
var _panning := false

func build_map(builder: UiBuilder, title: String, id: int, name_key: String) -> bool:
	name = "FortressMap"
	fortress = id
	frame_ddj = "interface\\frame\\mframe_wnd_"
	if not build_shell(builder, SIZE, "", title, LAYOUT):
		return false
	var side := builder.build_section(builder.load_layout(LAYOUT), "StructureInfo")
	if side == null:
		return false
	add_child(side)
	UiBuilder.settle_authored_rects(side)
	for c in side.get_children():
		side.remove_child(c)
		root.add_child(c)
	side.free()
	var table := WorldmapInfoReader.load_from(builder.media_archive())
	for m in table.maps:
		if m.name_key == name_key and not m.is_tiled():
			_map = m
	_view = Control.new()
	_view.name = "View"
	_view.clip_contents = true
	_view.position = Vector2(15, 45) + VIEW.position
	_view.size = VIEW.size
	_view.gui_input.connect(_on_view_input)
	root.add_child(_view)
	_canvas = Control.new()
	_canvas.name = "Canvas"
	_canvas.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_view.add_child(_canvas)
	if _map != null:
		_canvas.size = Vector2(_map.draw_size)
		var art := TextureRect.new()
		art.name = "Art"
		art.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		var tex := builder.load_texture(_map.addr)
		if tex != null:
			var cut := AtlasTexture.new()
			cut.atlas = tex
			cut.region = Rect2(Vector2.ZERO, Vector2(_map.pic_area))
			art.texture = cut
		art.size = _canvas.size
		art.mouse_filter = Control.MOUSE_FILTER_IGNORE
		_canvas.add_child(art)
	_canvas.position = HudWorldmap.clamp_scroll((_view.size - _canvas.size) / 2.0, _canvas.size, _view.size)
	for part in ["SPECIAL_STA_STR", "AREA_STA"]:
		var long := set_static(P + part, "")
		if long != null:
			long.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
			long.vertical_alignment = VERTICAL_ALIGNMENT_TOP
	# OURS: a value makes room for its word; the places are drawn for shorter ones.
	for part in ["STATE_STA", "UPGRADE_STA", "DEFENCE_STA", "DURA_STA"]:
		var word := node(P + part) as Label
		var value := node(P + part + "_STR")
		if word != null and value != null:
			var end := word.position.x + builder.font_at(0).get_string_size(word.text, HORIZONTAL_ALIGNMENT_LEFT, -1, word.get_theme_font_size("font_size")).x
			value.position.x = maxf(value.position.x, ceilf(end) + 4.0)
			value.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(value.position, value.size))
	button(P + "REPAIR_BTN").pressed.connect(press_repair)
	button(P + "UPGRADE_BTN").pressed.connect(press_upgrade)
	button(P + "BUILD_BTN").pressed.connect(press_upgrade)
	visibility_changed.connect(func() -> void:
		if not visible:
			_drop_class_window())
	_refresh()
	return true

## Each {id, code, title, level, hp, max_hp, defence, repair, gold, gp, icon,
## at (map units), next}.
func show_structs(list: Array) -> void:
	_list = list
	for c in _canvas.get_children():
		if c is TextureButton:
			_canvas.remove_child(c)
			c.queue_free()
	for s: Dictionary in list:
		if _map == null:
			break
		var b := TextureButton.new()
		b.name = "Struct%d" % s["id"]
		b.texture_normal = _builder.load_texture(icon_path(s))
		b.ignore_texture_size = true
		b.stretch_mode = TextureButton.STRETCH_SCALE
		b.size = ICON
		b.position = (_map.pixel_for_world(s["at"]) - ICON / 2.0).round()
		b.pressed.connect(choose_struct.bind(int(s["id"])))
		HelpTips.set_tip(b, tip.bind(int(s["id"])))
		_canvas.add_child(b)
	_refresh()

## Structure id -> seconds to its next upgrade.
func show_waits(waits: Dictionary) -> void:
	_waits = waits
	_waits_at = Time.get_ticks_msec()
	_refresh()

func icon(id: int) -> TextureButton:
	return _canvas.get_node_or_null("Struct%d" % id) as TextureButton

static func icon_path(s: Dictionary) -> String:
	var tail := "" if s["hp"] == s["max_hp"] else "_d" if s["hp"] < 1 else "_r"
	return "icon\\" + String(s["icon"]).get_basename() + tail + ".ddj"

func choose_struct(id: int) -> void:
	chosen = id
	_drop_class_window()
	_refresh()

func _struct() -> Dictionary:
	for s in _list:
		if s["id"] == chosen:
			return s
	return {}

## [build, repair, upgrade]: which button works.
static func allowed(s: Dictionary) -> Array:
	if s.is_empty():
		return [false, false, false]
	var whole: bool = s["hp"] == s["max_hp"]
	if String(s["code"]).contains(NEEDS_CAMP) and s["level"] == 0:
		return [true, false, false]
	return [false, not whole, whole and not (s["next"] as Array).is_empty()]

## The help over an icon (READ c:0x6137d0..0x614096): the structure as it is,
## then what its next level asks.
func tip(id: int) -> String:
	var s := {}
	for o in _list:
		if o["id"] == id:
			s = o
	if s.is_empty():
		return ""
	var out := state_lines(s, text)
	if (s["next"] as Array).is_empty():
		return "\n".join(out)
	out.append_array(["", text("PARAM_CONDITION_OF_NEXT_LEVEL", "Condition of the next level"),
		"%s %d" % [text("PARAM_REQ_LV", "Required level"), int(s.get("next_level", 0))]])
	if s["gold"] != 0:
		out.append("%s %d %s" % [text("UIIT_STT_FORT_BATTLEAIDE_UPGRADE_GOLD", "Upgrade cost"), s["gold"], text("UIIT_STT_GOLD", "Gold")])
	if s["gp"] != 0:
		out.append("%s %d %s" % [text("UIIT_STT_FORT_BATTLEAIDE_UPGRADE_GP", "Upgrading GP"), s["gp"], text("UIIT_STT_GUILD_POINT_GP", "GP")])
	if _wait_words(id) != "":
		out.append(_wait_words(id))
	return "\n".join(out)

## The structure as it is: the part of the help the world map has too.
static func state_lines(s: Dictionary, text_: Callable) -> PackedStringArray:
	var top := "" if not (s["next"] as Array).is_empty() else String(text_.call("UIIT_STT_FORT_BATTLEAIDE_UPGRADE_MAX", "(MAX)"))
	return PackedStringArray([s["title"] + top, "",
		"%s : %s" % [text_.call("UIIT_MSG_GUILD_CONDITION", "Condition"), condition_of(s, text_)],
		"%s : %s" % [text_.call("UIIT_STT_FORT_BATTLEAIDE_UPGRADE", "Upgrade"), ArenaNet.fill(text_.call("UIIT_STT_RANK", "%d"), [s["level"]])],
		"%s : %d/%d" % [text_.call("PARAM_DUR", "Durability"), s["hp"], s["max_hp"]],
		"%s : %d" % [text_.call("UIIT_STT_FORT_BATTLEAIDE_DEFENSE", "Defense power"), s["defence"]]])

func condition(s: Dictionary) -> String:
	return condition_of(s, text)

## The words for its condition, "" for a place with nothing on it.
static func condition_of(s: Dictionary, text_: Callable) -> String:
	if s["hp"] >= 1 and s["hp"] == s["max_hp"]:
		return text_.call("UIIT_STT_FORT_BATTLEAIDE_STRUCTSTATUS_01", "Normal")
	if s["level"] == 0 or s["defence"] == 0:
		return ""
	return text_.call("UIIT_STT_FORT_BATTLEAIDE_STRUCTSTATUS_03", "Destroyed") if s["hp"] < 1 \
		else text_.call("UIIT_STT_FORT_BATTLEAIDE_STRUCTSTATUS_02", "Repair required")

func shown(part_name: String) -> String:
	var n := node(P + part_name)
	var l := n as Label if n is Label else n.get_node_or_null("Text") as Label if n != null else null
	return l.text if l != null else ""

func _refresh() -> void:
	var s := _struct()
	var words := ["", "", "", "", "", ""]
	if not s.is_empty():
		var end := "" if not (s["next"] as Array).is_empty() else text("UIIT_STT_FORT_BATTLEAIDE_UPGRADE_MAX", "(MAX)")
		words = [s["title"] + end, condition(s), ArenaNet.fill(text("UIIT_STT_RANK", "%d"), [s["level"]]),
			str(s["defence"]), "%d/%d" % [s["hp"], s["max_hp"]], _wait_words(chosen)]
	for i in 6:
		set_static(P + ["AREA_STA", "STATE_STA_STR", "UPGRADE_STA_STR", "DEFENCE_STA_STR", "DURA_STA_STR", "SPECIAL_STA_STR"][i], words[i])
	# No structure's row names a skill, the features' source.
	node(P + "SPECIAL_STA").visible = false
	var may := allowed(s)
	for i in 3:
		button(P + ["BUILD_BTN", "REPAIR_BTN", "UPGRADE_BTN"][i]).disabled = not may[i]

func _wait_words(id: int) -> String:
	var left := int(_waits.get(id, 0)) - (Time.get_ticks_msec() - _waits_at) / 1000
	if left <= 0:
		return ""
	var minutes := ceili(left / 60.0)
	return ArenaNet.fill(text("UIIT_STT_FORT_BATTLEAIDE_UPGRADE_TIME", "Allowed after %d hours and %d minutes"), [minutes / 60, minutes % 60])

## The server's price (its siege.RepairPrice): a missing point costs the row's
## price over all its health, at least 1; a broken one's first point is free.
static func repair_price(full: int, hp: int, max_hp: int) -> int:
	var missing := max_hp - maxi(hp, 1)
	return mini(roundi(maxf(float(full) / max_hp, 1.0) * missing), 100000000) if missing > 0 else 0

func press_repair() -> void:
	var s := _struct()
	if allowed(s)[1]:
		repair_asked.emit(chosen, s["title"], repair_price(s["repair"], s["hp"], s["max_hp"]))

func press_upgrade() -> void:
	var s := _struct()
	var may := allowed(s)
	if not may[0] and not may[2]:
		return
	if (s["next"] as Array).size() < 2:
		_ask_upgrade(s, 0, may[0])
		return
	_drop_class_window()
	var w := FortressClassWindow.new()
	if not w.build_classes(_builder, s["next"]):
		w.free()
		return
	class_window = w
	w.picked.connect(func(kind: int) -> void: _ask_upgrade(s, kind, false))
	get_parent().add_child(w)
	w.centre_on(get_viewport_rect().size)

func _ask_upgrade(s: Dictionary, kind: int, build: bool) -> void:
	upgrade_asked.emit(int(s["id"]), s["title"], s["gold"], s["gp"], kind, build)

func _drop_class_window() -> void:
	if class_window != null and is_instance_valid(class_window):
		class_window.queue_free()
	class_window = null

func _on_view_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		_panning = event.pressed
		_view.accept_event()
	elif event is InputEventMouseMotion and _panning:
		_canvas.position = HudWorldmap.clamp_scroll(_canvas.position + event.relative, _canvas.size, _view.size)
		_view.accept_event()

## 1234567 -> "1,234,567".
static func commas(n: int) -> String:
	var s := str(n)
	for i in range(s.length() - 3, 0, -3):
		s = s.insert(i, ",")
	return s
