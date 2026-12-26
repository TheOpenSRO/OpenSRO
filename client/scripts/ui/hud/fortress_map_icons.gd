extends Control
class_name FortressMapIcons

## Round 1161: the structures on a fortress's own page of the world map
## (READ c:0x6205b0 builds them, c:0x624a50 brings them up to date every half
## second): each with its row's picture, "_r" damaged and "_d" destroyed, and a
## fence for each barricade's place. One that lost health since the server's
## last list goes back and forth between the two (READ c:0x619277); a standing
## barricade's fence blinks for the holder's side. INFERRED: a picture's middle
## on the structure's place.

const EVERY := 0.5
const ICON := Vector2(24, 24)
const GATE := "interface\\worldmap\\map\\gate.ddj"
const GATE_ANI := "interface\\worldmap\\map\\gate_ani.ddj"
const GATE_SIZE := Vector2(17, 15)
## Where the sheet's second fence starts.
const GATE_STEP := 17

var builder: UiBuilder
## () -> the fortress page shown, null for another one.
var page := Callable()
## (map id) -> rows {id, at, tip, icon, hp, max_hp, hurt} or {id, at, tip, fence}.
var rows_of := Callable()
var _frame := 0
var _wait := 0.0

func _init() -> void:
	name = "FortressIcons"
	mouse_filter = Control.MOUSE_FILTER_IGNORE

func _process(delta: float) -> void:
	_wait += delta
	if _wait >= EVERY:
		_wait = 0.0
		_frame = 1 - _frame
		if is_visible_in_tree():
			refresh()

func refresh() -> void:
	var map: WorldmapInfoReader.MapInfo = page.call() if page.is_valid() else null
	var rows: Array = rows_of.call(map.id) if map != null and rows_of.is_valid() else []
	var kept := {}
	for r: Dictionary in rows:
		var key := "Struct%d" % int(r["id"])
		var pic := get_node_or_null(key) as TextureRect
		if pic == null:
			pic = TextureRect.new()
			pic.name = key
			pic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			pic.stretch_mode = TextureRect.STRETCH_SCALE
			pic.mouse_filter = Control.MOUSE_FILTER_PASS
			add_child(pic)
		kept[key] = true
		pic.texture = _picture(r)
		pic.size = GATE_SIZE if r.has("fence") else ICON
		pic.position = (map.pixel_for_world(r["at"]) - pic.size / 2.0).round()
		pic.set_meta(HelpTips.SOURCE_META, r["tip"])
	for c in get_children():
		if not kept.has(String(c.name)):
			remove_child(c)
			c.queue_free()

func _picture(r: Dictionary) -> Texture2D:
	if not r.has("fence"):
		return builder.load_texture(path_of(r, _frame))
	var a := AtlasTexture.new()
	a.atlas = builder.load_texture(GATE_ANI if r["fence"] else GATE)
	a.region = Rect2(Vector2(GATE_STEP * _frame if r["fence"] else 0, 0), GATE_SIZE)
	return a if a.atlas != null else null

## A structure's picture in frame `f`.
static func path_of(r: Dictionary, f: int) -> String:
	if r["hurt"]:
		return "icon\\%s%s.ddj" % [String(r["icon"]).get_basename(), "_d" if f == 0 else "_r"]
	return FortressMapWindow.icon_path(r)
