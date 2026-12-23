extends Control
class_name ArenaWindow

## Round 1040: what the battle arena's `.2dt` windows share: the layout built,
## its records found by id, texts put on them, and the drag by the title.

## The title bar of msgbox2_window_, whose middle HudWindow's titles stand on.
const TITLE_HEIGHT := 30.0

var builder: UiBuilder
var layout: TwoDtBuilder
var root: Control
var _box := Rect2()
var _grab := Vector2.INF

func build_file(b: UiBuilder, path: String) -> bool:
	if b == null:
		return false
	var file := b.load_2dt(path)
	return file != null and not file.records.is_empty() and build_from(b, file, path)

## build_file() on a parsed file (the tests give a synthetic one).
func build_from(b: UiBuilder, file: TwoDtReader.TwoDtFile, path: String = "") -> bool:
	builder = b
	layout = TwoDtBuilder.new(b)
	root = layout.build(file, path)
	if root == null:
		return false
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(root)
	_show_headings(root)
	var title := root.get_node_or_null(TwoDtBuilder.TEXT_NODE) as Label
	if title != null: # the frame's own text stands in its title bar
		title.set_anchors_and_offsets_preset(Control.PRESET_TOP_WIDE)
		title.offset_bottom = TITLE_HEIGHT
		title.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_box = Rect2(file.rect_in_root(0))
	size = _box.size
	_ready_window()
	return true

## The titles and column headings are records of the frame and bar types with
## the colour 0, which read as ARGB is invisible. INFERRED: those classes write
## in white, as every other window's title and list heading does.
func _show_headings(node: Node) -> void:
	for c in node.get_children():
		var l := c as Label
		if l != null and l.get_theme_color("font_color").a == 0.0:
			l.add_theme_color_override("font_color", Color.WHITE)
		_show_headings(c)

## A window's own set-up, once its records are there.
func _ready_window() -> void:
	pass

func place(at: Vector2) -> void:
	position = at.floor()

func centre_on(view: Vector2) -> void:
	place((view - _box.size) * 0.5)

func at(ids: Array) -> Control:
	return TwoDtBuilder.find_path(root, ids)

func put(node: Control, text: String) -> void:
	if node != null:
		layout.set_text(node, text)

func words(key: String) -> String:
	return builder.resolve_text(key) if builder != null else key

## A picture over a record (the original gives a CNIFStatic its texture at run
## time), at the picture's own size.
func picture(node: Control, ddj: String) -> void:
	if node == null:
		return
	var t := node.get_node_or_null("Picture") as TextureRect
	if t == null:
		t = TextureRect.new()
		t.name = "Picture"
		t.mouse_filter = Control.MOUSE_FILTER_IGNORE
		node.add_child(t)
	t.set_meta("ddj", ddj)
	t.texture = builder.load_texture(ddj) if ddj != "" else null
	t.size = node.size

static func picture_of(node: Control) -> String:
	var t := node.get_node_or_null("Picture") if node != null else null
	return String(t.get_meta("ddj", "")) if t != null else ""

## A number drawn from digit pictures (c:0x55d5b0, places c:0x55c500): from the
## record's left edge on, or ending there.
func number(node: Control, base: String, value: int, cell: Vector2, from_left: bool) -> void:
	if node == null:
		return
	var old := node.get_node_or_null("Number")
	if old != null:
		node.remove_child(old)
		old.queue_free()
	var holder := Control.new()
	holder.name = "Number"
	holder.mouse_filter = Control.MOUSE_FILTER_IGNORE
	holder.set_meta("value", value)
	node.add_child(holder)
	var digits := str(maxi(value, 0))
	var x := 0.0 if from_left else -cell.x * digits.length()
	for c in digits:
		var t := TextureRect.new()
		t.mouse_filter = Control.MOUSE_FILTER_IGNORE
		t.texture = builder.load_texture(base + c + ".ddj")
		t.position = Vector2(x, 0.0)
		t.size = cell
		holder.add_child(t)
		x += cell.x

static func number_of(node: Control) -> int:
	var n := node.get_node_or_null("Number") if node != null else null
	return int(n.get_meta("value", -1)) if n != null else -1

## Drags the window by its frame.
func wire_drag() -> void:
	root.mouse_filter = Control.MOUSE_FILTER_STOP
	root.gui_input.connect(_on_frame_input)

func _on_frame_input(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb != null and mb.button_index == MOUSE_BUTTON_LEFT:
		_grab = mb.global_position - global_position if mb.pressed else Vector2.INF
		return
	var mm := event as InputEventMouseMotion
	if mm != null and _grab != Vector2.INF:
		global_position = mm.global_position - _grab

## A list row's bar, picked (com_bar01select_) or plain (READ c:0x581b00).
func light(bar: Control, on: bool) -> void:
	if bar == null:
		return
	var glow := bar.get_node_or_null("Lit") as Control
	if glow == null:
		if not on:
			return
		glow = layout._bar("interface\\ifcommon\\com_bar01select_mid.ddj", Vector2i(bar.size))
		glow.name = "Lit"
		bar.add_child(glow)
	glow.visible = on

static func is_lit(bar: Control) -> bool:
	var g := bar.get_node_or_null("Lit") as Control if bar != null else null
	return g != null and g.visible
