extends Control
class_name SkillRemovalBox

## The withdrawal's level box (round 895): retail's CIFSkillRemovalBox, built
## from `resinfo\ifskillremovalbox.txt` "Create". READ from sro_client.exe
## unless a line says otherwise (the class at c:0xd6e750, its event map at
## c:0xebadf0, Create c:0xd6e780).
##
## **Who opens it.** In the withdrawal window's skill board a learned skill
## (CIFSkillSlot c:0x6a0700, slot mode 5) opens it for that skill, the
## mastery header's level-up control (c:0x69bd14) for the mastery:
## vslot_051(0 skill / 1 mastery, id), then FUN_007073c0(current level, the
## dependency limit), which also counts the selected potion in the bag and
## keeps n_max = min(limit, potions) (c:0x7073c0).
##
## **What it shows** (c:0x706fb0): the title UIIT_STT_CIRCULATION_WITHDRAW_
## SKILL_WND "Skill Window" or _MASTERY_WND "Mastery Window" (c:0x707600);
## the icon (ID 18) and the name (ID 19); the current level (ID 14) and the
## level after (ID 15), each "%s %d" of UIIT_STT_LEVEL_LV; the levels taken
## (ID 16); the SP given back (ID 11) -- the removed levels' costs, 80 % in
## type 2 (`SP - SP*20/100`); in type 2 the gold needed (ID 12) and held
## (ID 13); the potion line (ID 17) "%s %d %s" (the potion's name, the count
## held, UIIT_STT_UNIT). The down arrow (ID 20) takes one more level while
## n < n_max (c:0x707380), the up arrow (ID 21) one fewer while n > 0
## (c:0x7073a0); each greys at its end.
##
## **OK** (ID 22, "Skill Edit", c:0x706e20): with n != 0 sends 0x7202 (skill)
## or 0x7203 (mastery) with the target cur - n and hides the box; no confirm
## box. **Cancel** (ID 23, c:0x706eb0) hides it.
##
## **Its frame, size and place** (round 914, READ): the popup getter
## c:0x782620 (case 1, ID 31) makes it a msgbox2_window_ 300x244 (0x12c x
## 0xf4). CIFSkillRemovalBox::Create (c:0x7077c0) first runs the class's base
## Create (c:0x705eb0: the caption, ID 1, at 10,11, the width less 21 by 12),
## then its type setter c:0x706bf0 with the withdrawal window's type
## (c:0x7bce60): type 2 sizes the box 300x244 (vslot 0x54) and the tile (ID 5,
## GDR_SKLRB_BGTILE, authored 16,40,268,188) 268x188, shows the six gold
## controls (IDs 12, 13, 32..35; vslot 0x5c) and puts OK and Cancel at 77,212
## and 158,212 (vslot 0x98, the box's corner plus those); type 3 sizes the box
## 300x208 and the tile 268x152, hides the six and puts the buttons at 77,167
## and 158,167. Either way the frame is 16 px under the tile's bottom and 16
## right of its right edge. Then the getter centres the box at that size
## (c:0x79ac50), as HudPanels does. Before round 914 the box was OURS 300x250
## in both types, its caption at 10,12.
##
## The type-2 potion line's "/ %d" (the item row's +0xf0) is OPEN and left
## out, so both types show "%s %d %s". n starts at 0 (INFERRED: FUN_007073c0
## sets the current level and n_max; the start value of n was not traced).

enum Kind { SKILL, MASTERY }

const LAYOUT := "resinfo\\ifskillremovalbox.txt"
const FRAME := "interface\\messagebox\\msgbox2_window_"
## The getter's rect and type 2's size (READ, see the header).
const SIZE := Vector2(300, 244)
## Type 3's size (READ, c:0x706bf0: push 0xd0, push 0x12c, vslot 0x54).
const SIZE_POTION := Vector2(300, 208)
## The caption's rect (READ, the base Create c:0x705eb0); the width is the
## box's less 21.
const TITLE_RECT := Rect2i(10, 11, 0, 12)
## The tile and the two buttons as the type setter places them (READ,
## c:0x706bf0), by type: the tile's size, the buttons' top.
const TILE := "GDR_SKLRB_BGTILE"
const TILE_SIZE := {SkillWithdrawNet.TYPE_HERBALIST: Vector2(268, 188), SkillWithdrawNet.TYPE_POTION: Vector2(268, 152)}
const BUTTON_Y := {SkillWithdrawNet.TYPE_HERBALIST: 212, SkillWithdrawNet.TYPE_POTION: 167}
const BUTTON_X := {"GDR_SKLRB_BTN_OK": 77, "GDR_SKLRB_BTN_CANCEL": 158}
const GOLD_CONTROLS := ["GDR_SKLRB_NEEDMONEY", "GDR_SKLRB_CURRENTMONEY", "GDR_SKLRB_TEXT_NEEDMONEY",
	"GDR_SKLRB_TEXT_CURRENTMONEY", "GDR_SKLRB_TEXT_NEEDMONEY_GOLD", "GDR_SKLRB_TEXT_CURRENTMONEY_GOLD"]

## OK with n > 0: HudPanels sends the request.
signal confirmed(kind: int, id: int, target: int)
signal cancelled

var kind: int = Kind.SKILL
var id := 0
## The window's type (SkillWithdrawNet.TYPE_HERBALIST / TYPE_POTION).
var type := SkillWithdrawNet.TYPE_POTION
var cur_level := 0
var nmax := 0
## The levels picked.
var n := 0
## The removed levels' SP costs, top level first.
var sp_costs: Array = []
## Each removed level's m for the gold (SkillWithdrawNet.gold_needed), top first.
var gold_ms: Array = []
var gold_min := 0
var gold_held := 0
var potions := 0
var potion_name := ""
var item_name := ""
var lv_word := "Lv"
var unit_word := "Unit"

var _builder: UiBuilder
var _root: Control

## The state, without building anything (tests use it alone). `opts`: kind,
## id, type, level, limit (the dependency limit), potions, sp_costs, gold_ms,
## gold_min, gold, potion_name, name.
func setup(opts: Dictionary) -> void:
	kind = int(opts.get("kind", Kind.SKILL))
	id = int(opts.get("id", 0))
	type = int(opts.get("type", SkillWithdrawNet.TYPE_POTION))
	cur_level = int(opts.get("level", 0))
	potions = int(opts.get("potions", 0))
	nmax = SkillWithdrawNet.n_max(int(opts.get("limit", 0)), potions)
	n = 0
	sp_costs = opts.get("sp_costs", [])
	gold_ms = opts.get("gold_ms", [])
	gold_min = int(opts.get("gold_min", 0))
	gold_held = int(opts.get("gold", 0))
	potion_name = String(opts.get("potion_name", ""))
	item_name = String(opts.get("name", ""))

func target_level() -> int:
	return cur_level - n

func sp_back() -> int:
	return SkillWithdrawNet.sp_shown(sp_costs, n, type)

func gold_needed() -> int:
	if type != SkillWithdrawNet.TYPE_HERBALIST:
		return 0
	return SkillWithdrawNet.gold_needed(gold_min, gold_ms, n)

## The down arrow (c:0x707380).
func down() -> void:
	if n < nmax:
		n += 1
	refresh()

## The up arrow (c:0x7073a0).
func up() -> void:
	if n > 0:
		n -= 1
	refresh()

## OK (c:0x706e20): nothing with n 0; else the request's target, then hide.
func confirm() -> void:
	if n == 0:
		return
	confirmed.emit(kind, id, target_level())
	close()

func cancel_box() -> void:
	cancelled.emit()
	close()

func build(builder: UiBuilder, opts: Dictionary) -> bool:
	setup(opts)
	_builder = builder
	name = "SkillRemovalBox"
	var box_size := size_for(type)
	size = box_size
	custom_minimum_size = box_size
	mouse_filter = Control.MOUSE_FILTER_STOP
	if _builder == null:
		return false
	lv_word = _text("UIIT_STT_LEVEL_LV", "Lv")
	unit_word = _text("UIIT_STT_UNIT", "Unit")
	var def := UiLayoutParser.ControlDef.new()
	def.name = "Frame"
	def.type = "CIFFrame"
	def.ddj = FRAME
	def.rect = Rect2i(Vector2i.ZERO, Vector2i(box_size))
	var frame := _builder.build_control(def)
	if frame != null:
		frame.mouse_filter = Control.MOUSE_FILTER_PASS
		add_child(frame)
	var layout := _builder.load_layout(LAYOUT)
	if layout == null:
		return false
	_root = _builder.build_section(layout, "Create")
	if _root == null:
		return false
	add_child(_root)
	_title(_text("UIIT_STT_CIRCULATION_WITHDRAW_SKILL_WND", "Skill Window") if kind == Kind.SKILL
		else _text("UIIT_STT_CIRCULATION_WITHDRAW_MASTERY_WND", "Mastery Window"))
	_icon(_root.get_node_or_null("GDR_SKLRB_SKILLICON"), opts.get("icon"))
	_static("GDR_SKLRB_SKILLNAME", item_name)
	for c in GOLD_CONTROLS:
		var node := _root.get_node_or_null(c) as CanvasItem
		if node != null:
			node.visible = type == SkillWithdrawNet.TYPE_HERBALIST
	_lay_out_type()
	_wire("GDR_SKLRB_BTN_DOWNGRADE", down)
	_wire("GDR_SKLRB_BTN_RECOVER", up)
	_wire("GDR_SKLRB_BTN_OK", confirm)
	_wire("GDR_SKLRB_BTN_CANCEL", cancel_box)
	UiBuilder.settle_authored_rects(_root)
	refresh()
	return true

## The box's size for a window type (READ, c:0x782620 and c:0x706bf0): type 3
## 300x208, otherwise the getter's 300x244.
static func size_for(window_type: int) -> Vector2:
	return SIZE_POTION if window_type == SkillWithdrawNet.TYPE_POTION else SIZE

## The type setter's tile and buttons (READ, c:0x706bf0). The authored-rect
## meta moves with them, so the settling pass keeps them there. Another type
## keeps the layout's rects, as the setter returns without a change.
func _lay_out_type() -> void:
	if not TILE_SIZE.has(type):
		return
	var tile := _root.get_node_or_null(TILE) as Control
	if tile != null:
		_set_rect(tile, Rect2(tile.position, TILE_SIZE[type]))
	for b in BUTTON_X:
		var c := _root.get_node_or_null(b) as Control
		if c != null:
			_set_rect(c, Rect2(Vector2(BUTTON_X[b], BUTTON_Y[type]), c.size))

static func _set_rect(c: Control, r: Rect2) -> void:
	c.set_meta(UiBuilder.AUTHORED_RECT_META, r)
	c.custom_minimum_size = Vector2.ZERO
	c.position = r.position
	c.size = r.size

## The union of the shown authored controls' rects (the Create section's
## children), in the box's own pixels: what the frame has to enclose. Empty
## before build.
func content_rect() -> Rect2:
	var out := Rect2()
	if _root == null:
		return out
	var first := true
	for c in _root.get_children():
		var ctl := c as Control
		if ctl == null or not ctl.visible or ctl.size.x <= 0.0 or ctl.size.y <= 0.0:
			continue
		var r := Rect2(_root.position + ctl.position, ctl.size)
		out = r if first else out.merge(r)
		first = false
	return out

## QA (round 914): the box as laid out, in its own pixels -- its rect on
## screen, the frame's, the content's (content_rect), the caption's, the
## tile's and each button's (World3D's `removalbox` input step).
func layout_report() -> String:
	var parts := PackedStringArray()
	parts.append("box %s size %s type %d" % [str(get_global_rect()), str(size), type])
	var frame := get_node_or_null("Frame") as Control
	if frame != null:
		parts.append("frame %s" % str(Rect2(frame.position, frame.size)))
	parts.append("content %s" % str(content_rect()))
	var title := get_node_or_null("Title") as Label
	if title != null:
		parts.append("title %s '%s'" % [str(Rect2(title.position, title.size)), title.text])
	for n in [TILE, "GDR_SKLRB_BTN_OK", "GDR_SKLRB_BTN_CANCEL", "GDR_SKLRB_NEEDMONEY"]:
		var c := _root.get_node_or_null(n) as Control if _root != null else null
		if c != null:
			parts.append("%s %s%s" % [n, str(Rect2(c.position, c.size)), "" if c.visible else " hidden"])
	return "; ".join(parts)

## The statics and the arrows for the current n (c:0x706fb0).
func refresh() -> void:
	if _root == null:
		return
	_static("GDR_SKLRB_CURRENTLEVEL", "%s %d" % [lv_word, cur_level])
	_static("GDR_SKLRB_TARGETLEVEL", "%s %d" % [lv_word, target_level()])
	_static("GDR_SKLRB_WITHDRAWED_LEVEL", "%d" % n)
	_static("GDR_SKLRB_TOTALPOINT", "%d" % sp_back())
	if type == SkillWithdrawNet.TYPE_HERBALIST:
		_static("GDR_SKLRB_NEEDMONEY", "%d" % gold_needed())
		_static("GDR_SKLRB_CURRENTMONEY", "%d" % gold_held)
	_static("GDR_SKLRB_WITHDRAW_POTION", "%s %d %s" % [potion_name, potions, unit_word])
	var dn := _root.get_node_or_null("GDR_SKLRB_BTN_DOWNGRADE") as BaseButton
	if dn != null:
		dn.disabled = n >= nmax
	var upb := _root.get_node_or_null("GDR_SKLRB_BTN_RECOVER") as BaseButton
	if upb != null:
		upb.disabled = n <= 0

## Hidden now and freed at the end of the frame (the practice box's rule: the
## box is an ancestor of the pressed button).
func close() -> void:
	if is_queued_for_deletion():
		return
	name = "%s_closing" % name
	visible = false
	queue_free()

func _unhandled_key_input(event: InputEvent) -> void:
	var k := event as InputEventKey
	if k == null or not k.pressed or not visible:
		return
	if k.keycode == KEY_ESCAPE:
		get_viewport().set_input_as_handled()
		cancel_box()

func _wire(node_name: String, f: Callable) -> void:
	var b := _root.get_node_or_null(node_name) as BaseButton
	if b != null:
		b.focus_mode = Control.FOCUS_NONE
		b.pressed.connect(f)

func _static(node_name: String, text: String) -> void:
	var c := _root.get_node_or_null(node_name) as Control
	if c != null:
		_builder.set_static_text(c, text)

func _title(text: String) -> void:
	var def := UiLayoutParser.ControlDef.new()
	def.name = "Title"
	def.type = "CIFStatic"
	def.halign = 1
	def.rect = Rect2i(TITLE_RECT.position.x, TITLE_RECT.position.y, int(size.x) - 21, TITLE_RECT.size.y)
	var title := _builder.build_control(def)
	if title != null:
		title.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(title)
		_builder.set_static_text(title, text)

func _icon(holder: Node, tex) -> void:
	var c := holder as Control
	if c == null or not (tex is Texture2D):
		return
	var it := TextureRect.new()
	it.name = "ItemIcon"
	it.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	it.mouse_filter = Control.MOUSE_FILTER_IGNORE
	it.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	it.texture = tex
	c.add_child(it)

func _text(key: String, fallback: String) -> String:
	if _builder == null:
		return fallback
	var t := _builder.resolve_text(key)
	return fallback if t == "" or t == key else t

## The button carrying `caption` (its ButtonLabel), for tests and QA.
func button(caption: String) -> BaseButton:
	for b in find_children("*", "BaseButton", true, false):
		var lbl := (b as Node).get_node_or_null("ButtonLabel") as Label
		if lbl != null and lbl.text == caption:
			return b as BaseButton
	return null
