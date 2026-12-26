extends ArenaWindow
class_name TempleReputationWindow

## Round 1145: the temples' reputation (CNIFConfirmReputation, window 0xa6,
## `res_ui\reputation.2dt`; READ c:0x5905a0, c:0x590c70, c:0x591010,
## c:0x5909b0): for Anubis and for Haroeris the rooms, the side they last opened
## to, the next opening, the time the points count for, and the two sides'
## points on a gauge.

signal closed

const FILE := "res_ui\\reputation.2dt"
const SLOTS := [4, 20]
const TITLES := [["SN_ZONE_21837_2", "SN_ZONE_21836_2"], ["SN_ZONE_21836_4", "SN_ZONE_21836_5"]]
const ID_TITLE := 6
## The three captions, "[ ... ]" in weight 600, and the texts under them.
const CAPTIONS := {7: "UIIT_STT_EGYPT_SHRINE_ENTRANCE_UNION", 9: "UIIT_STT_EGYPT_SHRINE_ENTRANCE_TIME",
	11: "UIIT_STT_EGYPT_SHRINE_REPUTATION_PERIOD"}
const ID_SIDE := 8
const ID_NEXT := 10
const ID_PERIOD := 12
const ID_GAUGE := 14
const ID_MERCHANT_HUNTERS := 18
const ID_THIEVES := 19
const SCHEDULE_KEY := "UIIT_STT_SCHEDULE"
const NOBODY_KEY := "UIIT_STT_EGYPT_SHRINE_ENTRANCE_UNION_EMPTY"
const PERIOD_JOIN := " ~ "
const POINTS_UNIT := "pt"
const GREEN := "interface\\ifcommon\\com_green_grad_gage.ddj"
const ORANGE := "interface\\ifcommon\\com_orange_grad_gage.ddj"
## Each side keeps this much of the gauge (c:0x480130(10, 10)).
const GAUGE_MIN := 0.1

## Callable(key) -> String: a text key's words, zone names included.
var resolve: Callable

func build(b: UiBuilder) -> bool:
	return build_file(b, FILE)

func _ready_window() -> void:
	name = "TempleReputationWindow"
	for i in SLOTS.size():
		put(at([SLOTS[i], ID_TITLE]), " / ".join((TITLES[i] as Array).map(_words)))
		for id in CAPTIONS:
			var node := at([SLOTS[i], id])
			put(node, "[ %s ]" % _words(CAPTIONS[id]))
			if node != null:
				TwoDtBuilder._caption_weight(node, true)
	_add_close()
	wire_drag()

func _words(key: String) -> String:
	return String(resolve.call(key)) if resolve.is_valid() else words(key)

func set_board(temples: Array) -> void:
	for i in mini(temples.size(), SLOTS.size()):
		var t: Dictionary = temples[i]
		set_slot(i, int(t["side"]), t["last"], t["next"])
	set_points(temples.map(func(t: Dictionary) -> Array: return [t["merchant_hunters"], t["thieves"]]))

func set_slot(i: int, side: int, last: Array, next: Array) -> void:
	put(at([SLOTS[i], ID_SIDE]), side_text(side, _words))
	put(at([SLOTS[i], ID_NEXT]), time_text(next, _words))
	put(at([SLOTS[i], ID_PERIOD]), time_text(last, _words) + PERIOD_JOIN + time_text(next, _words))

func set_points(points: Array) -> void:
	for i in mini(points.size(), SLOTS.size()):
		put(at([SLOTS[i], ID_MERCHANT_HUNTERS]), "%d%s" % [points[i][0], POINTS_UNIT])
		put(at([SLOTS[i], ID_THIEVES]), "%d%s" % [points[i][1], POINTS_UNIT])
		_set_gauge(at([SLOTS[i], ID_GAUGE]), ratio(int(points[i][0]), int(points[i][1])))

## The green part of the gauge (c:0x4800f0, c:0x47fc50).
static func ratio(merchant_hunters: int, thieves: int) -> float:
	if merchant_hunters == thieves:
		return 0.5
	return clampf(float(merchant_hunters) / float(merchant_hunters + thieves), GAUGE_MIN, 1.0 - GAUGE_MIN)

static func side_text(side: int, say: Callable) -> String:
	return " / ".join((GameWorldNet.TEMPLE_SIDES.get(side, []) as Array).map(say))

static func time_text(at_time: Array, say: Callable) -> String:
	var s := String(say.call(SCHEDULE_KEY))
	return s % at_time if s.count("%") == at_time.size() else "%02d/%02d %02d:%02d" % at_time

func _set_gauge(node: Control, green: float) -> void:
	if node == null:
		return
	if node is TextureProgressBar: # the record's own fill; the two parts stand in its place
		(node as TextureProgressBar).texture_progress = null
	var x := roundf(node.size.x * green)
	for part in [["Orange", ORANGE, x, node.size.x - x], ["Green", GREEN, 0.0, x]]:
		var t := node.get_node_or_null(String(part[0])) as TextureRect
		if t == null:
			t = TextureRect.new()
			t.name = String(part[0])
			t.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			t.mouse_filter = Control.MOUSE_FILTER_IGNORE
			t.texture = builder.load_texture(String(part[1]))
			node.add_child(t)
		t.position = Vector2(float(part[2]), 0.0)
		t.size = Vector2(float(part[3]), node.size.y)

func _add_close() -> void:
	var b := TextureButton.new()
	b.name = "CloseButton"
	b.ignore_texture_size = true
	b.stretch_mode = TextureButton.STRETCH_SCALE
	b.position = Vector2(size.x - 26, 10)
	b.size = Vector2(16, 16)
	b.focus_mode = Control.FOCUS_NONE
	b.texture_normal = builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ)
	b.texture_hover = builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_focus.ddj"))
	b.texture_pressed = builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_press.ddj"))
	b.pressed.connect(func() -> void: closed.emit())
	UiSounds.hook_cif_button(b, "CloseButton")
	add_child(b)
