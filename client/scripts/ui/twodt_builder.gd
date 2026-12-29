extends RefCounted
class_name TwoDtBuilder

## Builds a Godot Control tree from a parsed `.2dt` window file (TwoDtReader),
## the way the client's loader creates its windows. docs/protocol/2DT_FORMAT.md
## has the spec and every address; each rule below says whether it was read
## out of `sro_client.exe`, measured in the retail files, or inferred.
##
## - **Positions** (read, 0x48fa40..0x48fa93 and the factory 0xba223e): record
##   0 at its authored rect under the load parent, every other record at its
##   rect less record 0's. Linking a record to its real parent does not move
##   it, so each node sits at its root-relative position less its parent's
##   (TwoDtReader.TwoDtFile.local_rect). The caller places the root.
## - **Order** (measured, not read): children are added in file order, which
##   is back to front -- in 690 of 694 overlapping sibling pairs of a tile and
##   a content control the tile comes first (tools/check_2dt_files.gd). **This is the opposite of the
##   `resinfo\*.txt` layouts**, which UiBuilder.build_section adds reversed.
##   The render loop itself was not read.
## - **Art per type** (read, the factory 0x489b80 and each class's texture
##   setter; defaults are the strings each case pushes):
##     0, 1   8-slice frame from the base (0x4745a0), defaults
##            `interface\frame\mframe_wnd_` / `interface\inventory\int_window_`
##     3      six-piece stretch frame (0x49b040, no mid_up / mid_down),
##            default `interface\ifcommon\com_blacksquare_`
##     2      one tile, default `interface\ifcommon\bg_tile\com_bg_tile_b.ddj`
##     9      four-cell lattice (0x49d030),
##            default `interface\ifcommon\lattice_window\com_lattice_`
##     15     three-slice bar: the texture cut after its last `_`, plus
##            `left` / `mid` / `right` (0x4733a0, 0x472a40)
##     16     tab: the texture cut after its last `_`, plus `on` / `off` /
##            `disable` (0x47a4e0, strings 0xe17ec0 / c8 / d0); `on` is the
##            checked piece (the click handler puts +0x370, the `on` texture,
##            up when checked and +0x374, `off`, when not: 0x47a387 / 0x47a2f7)
##     4      button: the texture plus `_focus` / `_press` / `_disable`
##            (0x4717b0), default `interface\ifcommon\com_button.ddj`
##     11     check box: the texture cut after its last `_`, plus `off` for
##            the box (0x482ef2) and `on` for the mark, a child window drawn
##            over it (0x482f2c -> 0x482bd0);
##            default `interface\ifcommon\com_checkbutton02_on.ddj`
##     5, 8, 10, 18, 19   the texture as it is (only when set; 10 and 19 have
##            defaults `interface\playerminiinfo\pmi_hp.ddj` and
##            `interface\recovery\re_selectbar.ddj`)
##   Types 6, 7, 12, 13, 14, 17 and 20 take no art from the record; their
##   classes draw their own, which is not read, so they are built as empty
##   controls marked META_UNBUILT.
## - **Text** (read, 0x48af85..0x48afc6): the text id through the archive's
##   text table. The sample text at 0x300 is **never drawn** -- it is shown
##   only in the editor mode the retail install never enters (the reader's
##   Record.sample_bytes), and nor is the designer's comment.
## - **Colour** (destination read, meaning inferred): the record's colour
##   goes to the text object, so it is used as the text colour and never as
##   a tint -- it sits on tiles that draw no text.
## - **Alignment** (destination read, meaning inferred): 0x3cd / 0x3ce go to
##   the text object's slots 5 and 6, the slots a `.txt` layout's HAlign and
##   VAlign feed (round 586). The values are read as 0 = left / top,
##   1 = centre, 2 = right / bottom, the mapping the `.txt` path already uses
##   (UiBuilder._map_halign); the code that consumes them was not traced.
## - **Tabs** (read, 0x47a200 / 0x47a240): see set_tab_checked and click_tab.

const UiLayoutParser = preload("res://scripts/ui/ui_layout_parser.gd")

const META_ID := "twodt_id"
const META_INDEX := "twodt_index"
const META_TYPE := "twodt_type"
const META_CLASS := "twodt_class"
const META_FILE := "twodt_file"
const META_TAB_GROUP := "twodt_tab_group"
const META_TAB_PANE := "twodt_tab_pane"
const META_CHECKED := "twodt_checked"
const META_TAB_ON := "twodt_tab_on"
const META_TAB_OFF := "twodt_tab_off"
## The record's text colour, alignment and font index, kept on every node so
## text set later (a friend's name, say) is drawn the way the record says.
const META_TEXT_STYLE := "twodt_text_style"
## A control whose class draws art this builder does not know (see the header).
const META_UNBUILT := "twodt_unbuilt"
## The name of the Label a record's text goes on.
const TEXT_NODE := "Text"
## The name of a check box's mark (its `on` piece).
const MARK_NODE := "Mark"

const DEFAULT_MAINFRAME := "interface\\frame\\mframe_wnd_"
const DEFAULT_FRAME := "interface\\inventory\\int_window_"
const DEFAULT_TILE := "interface\\ifcommon\\bg_tile\\com_bg_tile_b.ddj"
const DEFAULT_STRETCH := "interface\\ifcommon\\com_blacksquare_"
const DEFAULT_BUTTON := "interface\\ifcommon\\com_button.ddj"
const DEFAULT_LATTICE := "interface\\ifcommon\\lattice_window\\com_lattice_"
const DEFAULT_GAUGE := "interface\\playerminiinfo\\pmi_hp.ddj"
const DEFAULT_CHECKBOX := "interface\\ifcommon\\com_checkbutton02_on.ddj"
const DEFAULT_SLIDER := "interface\\recovery\\re_selectbar.ddj"

const SHORT_NAMES := ["MainFrame", "Frame", "Tile", "Stretch", "Button", "Static", "Edit",
	"TextBox", "Slot", "Lattice", "Gauge", "Check", "Combo", "VScroll", "Pages", "Bar", "Tab",
	"BothGauge", "Wnd", "Slider", "Spin"]

var _ui: UiBuilder

func _init(ui_builder: UiBuilder) -> void:
	_ui = ui_builder

## Builds the whole file: the root record's node, with every other record
## under the record it links to, in file order. `label` names the file in
## the nodes' META_FILE (a lookup aid, not data). The root is left at (0, 0);
## the caller puts it where the loading class does.
func build(file: TwoDtReader.TwoDtFile, label: String = "") -> Control:
	if file == null or file.records.is_empty():
		return null
	var nodes: Array[Control] = []
	nodes.resize(file.records.size())
	for i in file.records.size():
		var node := build_record(file, i)
		node.set_meta(META_FILE, label)
		nodes[i] = node
		if i > 0:
			nodes[file.records[i].parent_index].add_child(node, true)
	return nodes[0]

## One record's node, at its rect relative to the record it hangs under.
func build_record(file: TwoDtReader.TwoDtFile, i: int) -> Control:
	var r := file.records[i]
	var local := file.local_rect(i)
	var node := _node_for(r, local.size)
	var short: String = SHORT_NAMES[r.type] if r.type >= 0 and r.type < SHORT_NAMES.size() else "Type%d" % r.type
	node.name = "%s%d" % [short, r.id]
	node.set_meta(META_ID, r.id)
	node.set_meta(META_INDEX, r.index)
	node.set_meta(META_TYPE, r.type)
	node.set_meta(META_CLASS, r.name)
	node.set_meta(META_TEXT_STYLE, [r.color, r.halign, r.valign, r.font_index])
	node.position = Vector2(local.position)
	node.size = Vector2(local.size)
	node.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(Vector2(local.position), Vector2(local.size)))
	if r.text_id != "":
		set_text(node, _ui.resolve_text(r.text_id), r)
	return node

func _node_for(r: TwoDtReader.Record, size: Vector2i) -> Control:
	match r.type:
		TwoDtReader.TYPE_MAINFRAME:
			return _frame(r.base if r.base != "" else DEFAULT_MAINFRAME, size)
		TwoDtReader.TYPE_FRAME:
			return _frame(r.base if r.base != "" else DEFAULT_FRAME, size)
		TwoDtReader.TYPE_STRETCH:
			return _frame(r.base if r.base != "" else DEFAULT_STRETCH, size)
		TwoDtReader.TYPE_NORMAL_TILE:
			return _ui._build_tile(_def(r.base if r.base != "" else DEFAULT_TILE, size))
		TwoDtReader.TYPE_LATTICE:
			var ldef := _def(r.base if r.base != "" else DEFAULT_LATTICE, size)
			ldef.type = "CIFLattice"
			return _ui._build_lattice(ldef)
		TwoDtReader.TYPE_BUTTON:
			return _button(r.texture if r.texture != "" else DEFAULT_BUTTON)
		TwoDtReader.TYPE_BAR:
			return _bar(r.texture, size)
		TwoDtReader.TYPE_TAB:
			return _tab(r)
		TwoDtReader.TYPE_CHECKBOX:
			return _checkbox(r.texture if r.texture != "" else DEFAULT_CHECKBOX)
		TwoDtReader.TYPE_GAUGE:
			return _gauge(r.texture if r.texture != "" else DEFAULT_GAUGE)
		TwoDtReader.TYPE_SLIDER:
			return _picture(r.texture if r.texture != "" else DEFAULT_SLIDER, Control.MOUSE_FILTER_PASS)
		TwoDtReader.TYPE_STATIC:
			return _picture(r.texture, Control.MOUSE_FILTER_IGNORE)
		TwoDtReader.TYPE_SLOT, TwoDtReader.TYPE_WND:
			return _picture(r.texture, Control.MOUSE_FILTER_PASS)
		TwoDtReader.TYPE_EDIT:
			return _edit(r)
	var other := Control.new()
	other.mouse_filter = Control.MOUSE_FILTER_PASS
	other.set_meta(META_UNBUILT, true)
	return other

static func _def(ddj: String, size: Vector2i) -> UiLayoutParser.ControlDef:
	var def := UiLayoutParser.ControlDef.new()
	def.ddj = ddj
	def.rect = Rect2i(Vector2i.ZERO, size)
	return def

## An 8-slice or six-piece frame. UiBuilder._build_frame is the round-584
## code: every piece at its own size, and for a set with no mid_up / mid_down
## the vertical pieces reused for the top and bottom (round 126's reading of
## the stretch loader). Its children go on top of the pieces.
func _frame(base: String, size: Vector2i) -> Control:
	var frame := _ui._build_frame(_def(base, size))
	frame.mouse_filter = Control.MOUSE_FILTER_PASS
	return frame

## A picture as it is, or an empty control when the record names none.
func _picture(texture: String, filter: Control.MouseFilter) -> Control:
	if texture == "":
		var plain := Control.new()
		plain.mouse_filter = filter
		return plain
	var rect := TextureRect.new()
	rect.texture = _ui.load_texture(texture)
	rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	rect.stretch_mode = TextureRect.STRETCH_SCALE
	rect.mouse_filter = filter
	return rect

func _button(texture: String) -> TextureButton:
	var btn := TextureButton.new()
	btn.ignore_texture_size = true
	btn.stretch_mode = TextureButton.STRETCH_SCALE
	btn.focus_mode = Control.FOCUS_NONE
	btn.texture_normal = _ui.load_texture(texture)
	btn.texture_hover = _ui.load_texture(_ui._insert_suffix(texture, "_focus"))
	btn.texture_pressed = _ui.load_texture(_ui._insert_suffix(texture, "_press"))
	btn.texture_disabled = _ui.load_texture(_ui._insert_suffix(texture, "_disable"))
	return btn

## The base a bar, tab or check box texture names: cut after its last `_`
## (the client's rfind `'_'`, 0x4733a0).
static func slice_base(texture: String) -> String:
	var cut := texture.rfind("_")
	return texture.substr(0, cut + 1) if cut >= 0 else texture

func _bar(texture: String, size: Vector2i) -> Control:
	var bar := Control.new()
	bar.mouse_filter = Control.MOUSE_FILTER_PASS
	if texture != "":
		# Only a name ending in `.ddj` is cut (0x472b05); none of the retail
		# bars names anything else.
		var base := slice_base(texture) if texture.to_lower().ends_with(".ddj") else texture
		_ui._add_row_bar_from(bar, base, Vector2(size))
	return bar

func _tab(r: TwoDtReader.Record) -> TextureButton:
	var btn := TextureButton.new()
	btn.ignore_texture_size = true
	btn.stretch_mode = TextureButton.STRETCH_SCALE
	btn.focus_mode = Control.FOCUS_NONE
	btn.set_meta(META_TAB_GROUP, r.tab_group)
	btn.set_meta(META_TAB_PANE, r.tab_pane)
	btn.set_meta(META_CHECKED, false)
	if r.texture != "":
		var base := slice_base(r.texture)
		# (A null meta value would remove the key, so only textures found
		# are kept.)
		var on := _ui.load_texture(base + "on.ddj")
		var off := _ui.load_texture(base + "off.ddj")
		if on != null:
			btn.set_meta(META_TAB_ON, on)
		if off != null:
			btn.set_meta(META_TAB_OFF, off)
		btn.texture_disabled = _ui.load_texture(base + "disable.ddj")
		btn.texture_normal = off
	# Through the class, not this builder: a builder is a RefCounted the
	# caller may drop once the tree is built, and the tab outlives it.
	btn.pressed.connect(func() -> void: TwoDtBuilder.click_tab(btn))
	return btn

## A check box: the `off` piece is the box, and the `on` piece the mark, a
## child window drawn over it (read, see the header): here a TextureRect
## named MARK_NODE over the box, shown while the box is pressed. Its
## initial state is not read; every check box in the guild and community
## files sits in a pane hidden when it is created. That a click toggles it
## is Godot's toggle button, not read.
func _checkbox(texture: String) -> TextureButton:
	var base := slice_base(texture)
	var box := TextureButton.new()
	box.ignore_texture_size = true
	box.stretch_mode = TextureButton.STRETCH_SCALE
	box.focus_mode = Control.FOCUS_NONE
	box.toggle_mode = true
	box.texture_normal = _ui.load_texture(base + "off.ddj")
	var mark := TextureRect.new()
	mark.name = MARK_NODE
	mark.texture = _ui.load_texture(base + "on.ddj")
	mark.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	mark.stretch_mode = TextureRect.STRETCH_SCALE
	mark.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	mark.mouse_filter = Control.MOUSE_FILTER_IGNORE
	mark.visible = false
	box.add_child(mark)
	box.toggled.connect(func(on: bool) -> void: mark.visible = on)
	return box

## A gauge's fill is data; with none it is drawn empty. The class's own
## starting ratio is not read.
func _gauge(texture: String) -> TextureProgressBar:
	var gauge := TextureProgressBar.new()
	gauge.min_value = 0
	gauge.max_value = 100
	gauge.value = 0
	gauge.nine_patch_stretch = true
	gauge.mouse_filter = Control.MOUSE_FILTER_IGNORE
	gauge.texture_progress = _ui.load_texture(texture)
	return gauge

## Round 848: a CifEdit (CIFEdit's caret, keys and mouse; its header).
func _edit(r: TwoDtReader.Record) -> LineEdit:
	var edit := CifEdit.new()
	# The class draws no box of its own that is read here, so Godot's is
	# removed rather than shown in its place.
	for style in ["normal", "focus", "read_only"]:
		edit.add_theme_stylebox_override(style, StyleBoxEmpty.new())
	edit.set_colour(argb(r.color))
	var font := _ui.font_at(r.font_index)
	if font != null:
		edit.add_theme_font_override("font", font)
	edit.add_theme_font_size_override("font_size", _font_size(r.font_index))
	# Round 859: CNIFEdit's draw (c:0x47b5b0) lays its text as CIFEdit's does
	# (READ: the same HAlign / VAlign arms, HAlign 2's 2.0, the caret quad);
	# its insets (+0x194..+0x1a0) are not in a .2dt record (zero, INFERRED).
	edit.lay_out(Rect2i(), r.halign, r.valign)
	return edit

static func _font_size(index: int) -> int:
	return UiBuilder.FONT_SIZES[index] if index >= 0 and index < UiBuilder.FONT_SIZES.size() \
		else UiBuilder.FONT_SIZE_FALLBACK

## An ARGB colour as the record stores it.
static func argb(value: int) -> Color:
	return Color8((value >> 16) & 0xff, (value >> 8) & 0xff, value & 0xff, (value >> 24) & 0xff)

## Puts `text` on `node`'s text label, creating it the first time: a Label
## over the whole control, in the record's colour, font and alignment (from
## `r`, or else the style the node was built with). The same call fills a
## control at runtime (a friend's name, say).
func set_text(node: Control, text: String, r: TwoDtReader.Record = null) -> Label:
	if node is LineEdit:
		(node as LineEdit).text = text
		return null
	var label := node.get_node_or_null(TEXT_NODE) as Label
	if label == null:
		var style: Array = [0xffffffff, 0, 0, 0]
		if r != null:
			style = [r.color, r.halign, r.valign, r.font_index]
		elif node.has_meta(META_TEXT_STYLE):
			style = node.get_meta(META_TEXT_STYLE)
		label = Label.new()
		label.name = TEXT_NODE
		label.set_anchors_preset(Control.PRESET_FULL_RECT)
		label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		label.clip_text = false
		var font := _ui.font_at(int(style[3]))
		if font != null:
			label.add_theme_font_override("font", font)
		label.add_theme_font_size_override("font_size", _font_size(int(style[3])))
		label.add_theme_color_override("font_color", argb(int(style[0])))
		label.horizontal_alignment = _ui._map_halign(int(style[1]))
		label.vertical_alignment = _ui._map_valign(int(style[2]))
		# A Label is never smaller than its text (Godot's minimum size), and
		# the client draws text unclipped (round 584), so text larger than
		# its rect overruns it. Which way is the alignment's: centred text
		# overruns both sides evenly and stays centred on the rect, right- or
		# bottom-aligned text overruns to the left or top. Growing only right
		# and down (Godot's default) drew the underbar's centred text on its
		# 4-pixel rows 5 pixels low, and right-aligned numbers from the rect's
		# left edge.
		label.grow_horizontal = _grow_for(int(style[1]))
		label.grow_vertical = _grow_for(int(style[2]))
		node.add_child(label)
		if int(style[1]) == 1:
			var hold := _hold_centred_overrun.bind(label)
			label.minimum_size_changed.connect(hold)
			node.resized.connect(hold)
		var type := int(node.get_meta(META_TYPE, -1))
		if type in [TwoDtReader.TYPE_STATIC, TwoDtReader.TYPE_TAB, TwoDtReader.TYPE_BUTTON]:
			var slack: float = {TwoDtReader.TYPE_TAB: 0.0, TwoDtReader.TYPE_BUTTON: LabelPeek.SLACK}.get(type, LabelPeek.SLACK_ROW)
			var cut := _cut.bind(label, slack)
			label.minimum_size_changed.connect(cut)
			node.resized.connect(cut)
	label.text = text
	if int(label.horizontal_alignment) == HORIZONTAL_ALIGNMENT_CENTER:
		_hold_centred_overrun(label)
	return label

## A centred text wider than its control starts where the original draws it
## (round 860, READ): CNIFStatic's text left is `left + (w - text w) * 0.5`
## (0x4820b0, the double 0.5 at 0xe1b7d0) and its draw puts the text board at
## `_ftol` of that screen x (0x482020: cvttsd2si of `+0x354`), a truncation
## of a positive screen coordinate: the floor. Growing both ways, Godot puts
## an overrun of an odd number of pixels at a half pixel and draws it on the
## pixel to its right ("Silk Charge History", 1 px right, round 859). So the
## label's left offset takes the half pixel: left = -ceil(overrun / 2). Only
## the horizontal overrun of a centred text; a text that fits is centred by
## Label's own `int(w - text w) / 2`, already the floor.
static func _hold_centred_overrun(label: Label) -> void:
	var parent := label.get_parent() as Control
	if parent == null or not is_instance_valid(label):
		return
	var over := label.get_combined_minimum_size().x - parent.size.x
	var d := 0.0
	if over > 0.0:
		d = 2.0 * ceilf(over / 2.0) - over
	if label.offset_left != -d:
		label.offset_left = -d

## A CNIFStatic's text too long for it is cut as a CIFStatic's (LabelPeek;
## MEASURED on the bar at the bottom).
static func _cut(label: Label, slack: float) -> void:
	var parent := label.get_parent() as Control
	if parent != null:
		LabelPeek.cut(label, parent.size.x, slack)

## The grow direction that keeps an overrunning text aligned the way its
## record says (0 left / top, 1 centre, 2 right / bottom -- the inferred
## mapping in the header).
static func _grow_for(align: int) -> Control.GrowDirection:
	match align:
		1: return Control.GROW_DIRECTION_BOTH
		2: return Control.GROW_DIRECTION_BEGIN
		_: return Control.GROW_DIRECTION_END

## The text a control shows, or "".
static func text_of(node: Node) -> String:
	if node is LineEdit:
		return (node as LineEdit).text
	var label := node.get_node_or_null(TEXT_NODE) as Label if node != null else null
	return label.text if label != null else ""

## The direct child of `parent` with this id -- the client's GetChild
## (0x46e060) searches direct children only.
static func child(parent: Node, id: int) -> Control:
	if parent == null:
		return null
	for c in parent.get_children():
		if c is Control and c.has_meta(META_ID) and int(c.get_meta(META_ID)) == id:
			return c
	return null

## Follows `ids` down from `root` one direct child at a time, the way the
## client chains GetChild (`0x2f` then `0x4b0` is 47 -> 1200).
static func find_path(root: Node, ids: Array) -> Control:
	var at: Node = root
	for id in ids:
		at = child(at, int(id))
		if at == null:
			return null
	return at as Control

static func is_tab(node: Node) -> bool:
	return node is Control and node.has_meta(META_TAB_GROUP)

static func is_checked(tab: Node) -> bool:
	return tab != null and bool(tab.get_meta(META_CHECKED, false))

## A tab's SetCheck (0x47a200): its checked look (`on` or `off`, 0x47a950),
## then `parent.GetChild(pane).ShowWindow(checked)`. A tab whose pane is
## NO_PANE, or names no direct sibling, changes only its look.
static func set_tab_checked(tab: Control, checked: bool) -> void:
	if tab == null:
		return
	tab.set_meta(META_CHECKED, checked)
	var btn := tab as TextureButton
	var art_key := META_TAB_ON if checked else META_TAB_OFF
	if btn != null and tab.has_meta(art_key):
		btn.texture_normal = tab.get_meta(art_key)
	_caption_weight(tab, checked)
	var pane_id := int(tab.get_meta(META_TAB_PANE, TwoDtReader.NO_PANE))
	if pane_id == TwoDtReader.NO_PANE:
		return
	var pane := child(tab.get_parent(), pane_id)
	if pane != null:
		pane.visible = checked

## Round 833: a checked tab's caption is semi-bold (READ: the look 0x47a950
## ORs flag 2 into the caption's state-0 flags, 0x4774f0(0, 2), and clears it
## unchecked, 0x477690(0, 2); flag 2 picks the font's style 2 (0x476350),
## which 0xbaa110 builds with lfWeight 600; the colour stays the record's).
## Drawn as the notice banner draws weight 600 (HudNotice): the face's own
## weight-600 file when the system has one, else each glyph again one pixel
## to the right with its advance one pixel wider.
const META_CAPTION_FONT := "twodt_caption_font"

static func _caption_weight(tab: Control, checked: bool) -> void:
	var label := tab.get_node_or_null(TEXT_NODE) as Label
	if label == null:
		return
	if not label.has_meta(META_CAPTION_FONT):
		label.set_meta(META_CAPTION_FONT, label.get_theme_font("font"))
	var base := label.get_meta(META_CAPTION_FONT) as Font
	if not checked:
		label.add_theme_font_override("font", base)
		label.remove_theme_constant_override("shadow_offset_x")
		label.remove_theme_constant_override("shadow_offset_y")
		label.remove_theme_color_override("font_shadow_color")
		return
	var bold := HudNotice.bold_file(base)
	if bold != null:
		label.add_theme_font_override("font", bold)
		return
	var wide := FontVariation.new()
	wide.base_font = base
	wide.spacing_glyph = 1
	label.add_theme_font_override("font", wide)
	label.add_theme_color_override("font_shadow_color", label.get_theme_color("font_color"))
	label.add_theme_constant_override("shadow_offset_x", 1)
	label.add_theme_constant_override("shadow_offset_y", 0)
	label.add_theme_constant_override("shadow_outline_size", 0)

## A tab click (0x47a240, on the button's release, message 0x202): every tab
## of the same group under the same parent is unchecked and its pane hidden,
## then this one is checked and its pane shown. The parent is then told
## (0xb8f150); a window that acts on that connects to the button's
## `pressed` after this.
static func click_tab(tab: Control) -> void:
	var parent := tab.get_parent()
	if parent == null:
		return
	var group := int(tab.get_meta(META_TAB_GROUP, 0))
	for sibling in parent.get_children():
		if is_tab(sibling) and int(sibling.get_meta(META_TAB_GROUP)) == group:
			set_tab_checked(sibling as Control, false)
	set_tab_checked(tab, true)
