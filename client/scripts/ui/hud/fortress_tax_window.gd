extends PartyMatchBox
class_name FortressTaxWindow

## Round 1055: CIFTaxManagement, the fortress manager's tax window
## (GDR_TAX_MANAGEMENT, ginterface id 300: 358 x 481 on mframe_wnd_;
## resinfo\iftaxmanagement.txt). READ (Create c:0x763f00, refresh c:0x764590,
## clicks c:0x763e40):
## - the fortress's name (27); seven check boxes 30..36 that show which trades
##   the fortress taxes, from siegefortress.txt's bits, and cannot be clicked;
## - the slider 80, 0..40 for -20%..20%, its number (52) and "%" (53), five
##   marks under it (54..58); Change (70) asks, an unchanged rate says
##   UIIT_MSG_FORT_MANAGER_TAX_ERROR_03 and sends nothing;
## - the tax there is (67); Collect (71). Both buttons live for the guild's
##   master only.
## INFERRED: the slider's thumb travel, by the auto-potion window's
## (334 wide, 276 of travel). OURS: Collect asks for all of it; a drag.

const LAYOUT := "resinfo\\iftaxmanagement.txt"
const SIZE := Vector2(358, 481)
const P := "GDR_TAX_MANAGEMENT_"
const TARGETS := ["SMITH", "ARMOR", "ETC", "POTION", "PORTAL", "SPECIAL", "WARP"]
const TRACK := "interface\\recovery\\re_selectbar.ddj"
const RATE_MAX := 20
const THUMB_AT := Vector2(20, 2)
const NOT_TRAVEL := 58

signal change_asked(rate: int)
signal collect_asked(gold: int)
signal unchanged

var fortress := 0
var rate := 0      # in force
var chosen := 0    # on the slider
var gold := 0
var _slots: Array[Control] = []
var _slider: Control
var _thumb: Control

func build_tax(builder: UiBuilder, title: String, fortress_name: String, taxed: int, master: bool) -> bool:
	name = "FortressTax"
	frame_ddj = "interface\\frame\\mframe_wnd_"
	if not build_shell(builder, SIZE, "", title, LAYOUT):
		return false
	var layout: UiLayoutParser.LayoutDef = builder.load_layout(LAYOUT)
	for section in ["TexListSlot", "TexChangeSlot", "TaxLevySlot"]:
		var s := builder.build_section(layout, section)
		if s == null:
			return false
		add_child(s)
		UiBuilder.settle_authored_rects(s)
		_slots.append(s)
	# The three headings' help (READ c:0x76428b..0x76436c).
	for h in [["TARGET", "TARGET"], ["CONTROL", "CHANGE"], ["GET", "LEVY"]]:
		HelpTips.set_tip(root.get_node_or_null("%sFRAME_%s_STA" % [P, h[0]]) as Control, text("UIIT_MSG_TP_FORT_TAX_" + h[1], ""))
	_say("TAXLIST_SLOT_REGION_DATA_STA", fortress_name)
	for i in TARGETS.size():
		var box := part("TAXLIST_SLOT_%s_CHECKBOX" % TARGETS[i])
		if box == null:
			continue
		# The record's rect is 0 x 0: the art gives the size.
		for art in [["Box", AutoPotionWindow.CHECK_OFF], ["Mark", AutoPotionWindow.CHECK_ON]]:
			var pic := _picture(art[0], art[1])
			if pic.texture != null:
				pic.size = pic.texture.get_size()
			box.add_child(pic)
		(box.get_node("Mark") as Control).visible = taxed & (1 << i) != 0
		box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_say("TAXCHANGE_SLOT_PERCENT_STA", "%")
	for mark in [["MIN", -20], ["SMIN", -10], ["CENTER", 0], ["SMAX", 10], ["MAX", 20]]:
		_say("TAXCHANGE_SLOT_%s_STA" % mark[0], "%d%%" % mark[1])
	_build_slider()
	var change := part("TAXCHANGE_SLOT_MODIFY_BTN") as BaseButton
	if change != null:
		change.disabled = not master
		change.pressed.connect(press_change)
	var collect := part("TAXLEVY_SLOT_COLLECT_BTN") as BaseButton
	if collect != null:
		collect.disabled = not master
		collect.pressed.connect(func() -> void:
			if gold > 0:
				collect_asked.emit(gold))
	add_drag_strip()
	_add_close()
	return true

## A control of any of the window's sections, by its name after the prefix.
func part(suffix: String) -> Control:
	for s in _slots:
		var n := s.get_node_or_null(P + suffix) as Control
		if n != null:
			return n
	return null

func _say(suffix: String, value: String) -> void:
	var n := part(suffix)
	if n != null:
		_builder.set_static_text(n, value)

func shown(suffix: String) -> String:
	var n := part(suffix)
	if n is Label:
		return (n as Label).text
	var l := n.get_node_or_null("Text") as Label if n != null else null
	return l.text if l != null else ""

## What the server says: the rate in force and the gold there is.
func show_state(id: int, in_force: int, tax: int) -> void:
	fortress = id
	set_gold(tax)
	set_rate(in_force)

func set_rate(in_force: int) -> void:
	rate = in_force
	set_chosen(in_force)

func set_gold(tax: int) -> void:
	gold = maxi(tax, 0)
	_say("TAXLEVY_SLOT_TEX_DATA_STA", str(gold))

func set_chosen(v: int) -> void:
	chosen = clampi(v, -RATE_MAX, RATE_MAX)
	_say("TAXCHANGE_SLOT_REGION_DATA_STA", str(chosen))
	if _thumb != null:
		_thumb.position = Vector2(THUMB_AT.x + (chosen + RATE_MAX) * _travel() / (2 * RATE_MAX), THUMB_AT.y)
		if _thumb.has_meta(UiBuilder.AUTHORED_RECT_META):
			_thumb.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(_thumb.position, _thumb.size))

func _picture(part_name: String, art: String) -> TextureRect:
	var pic := TextureRect.new()
	pic.name = part_name
	pic.texture = _builder.load_texture(art)
	pic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	pic.mouse_filter = Control.MOUSE_FILTER_IGNORE
	return pic

func press_change() -> void:
	if chosen == rate:
		unchanged.emit()
	else:
		change_asked.emit(chosen)

func _travel() -> int:
	return int(_slider.size.x) - NOT_TRAVEL

func _build_slider() -> void:
	_slider = part("TAXCHANGE_SLOT_SLIDERCTRL")
	if _slider == null:
		return
	var track := _picture("Track", TRACK)
	track.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	_slider.add_child(track)
	for d in [["Prev", AutoPotionWindow.SLIDER_PREV, Vector2.ZERO], ["Next", AutoPotionWindow.SLIDER_NEXT, Vector2(_slider.size.x - 22, 0)],
			["Thumb", AutoPotionWindow.SLIDER_THUMB, THUMB_AT]]:
		var def := UiLayoutParser.ControlDef.new()
		def.name = d[0]
		def.type = "CIFButton"
		def.ddj = d[1]
		def.rect = Rect2i(Vector2i(d[2]), Vector2i.ZERO)
		var b := _builder.build_control(def)
		if b != null:
			_slider.add_child(b)
	var prev := _slider.get_node_or_null("Prev") as BaseButton
	if prev != null:
		prev.pressed.connect(func() -> void: set_chosen(chosen - 1))
	var next := _slider.get_node_or_null("Next") as BaseButton
	if next != null:
		next.pressed.connect(func() -> void: set_chosen(chosen + 1))
	_thumb = _slider.get_node_or_null("Thumb") as Control
	if _thumb != null:
		_thumb.gui_input.connect(func(e: InputEvent) -> void:
			var mm := e as InputEventMouseMotion
			if mm != null and mm.button_mask & MOUSE_BUTTON_MASK_LEFT:
				var x := _thumb.position.x + mm.position.x - _thumb.size.x / 2.0 - THUMB_AT.x
				set_chosen(roundi(x * 2 * RATE_MAX / _travel()) - RATE_MAX))

## The close button of an mframe window (HudWindow draws the same).
func _add_close() -> void:
	var b := TextureButton.new()
	b.name = "CloseButton"
	b.ignore_texture_size = true
	b.stretch_mode = TextureButton.STRETCH_SCALE
	b.position = Vector2(SIZE.x - 26, 10)
	b.size = Vector2(16, 16)
	b.focus_mode = Control.FOCUS_NONE
	b.texture_normal = _builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ)
	b.texture_hover = _builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_focus.ddj"))
	b.texture_pressed = _builder.load_texture(UiBuilder.CLOSE_BUTTON_DDJ.replace(".ddj", "_press.ddj"))
	b.pressed.connect(close)
	UiSounds.hook_cif_button(b, "CloseButton")
	add_child(b)
