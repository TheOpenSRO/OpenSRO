extends Control
class_name HudPlayerInfo

## The top-left block: portrait, name, level, and the HP and MP bars.
##
## Unlike the panel windows, this one *is* in the client's window registry:
## `GDR_PLAYER_MINI_INFO` in resinfo\ginterface.txt gives it
## `interface\ifcommon\window_all.ddj` and the rect `4,7,212,70`. Its 53
## child controls come from resinfo\ifplayerminiinfo.txt, of which the ones
## that matter here are GDR_PMI_PICTURE, GDR_PMI_TXT_ID, GDR_PMI_TXT_LEVEL,
## and the HP/MP gauge and text pairs. Since round 629 it also drives the
## berserk orbs with their ready circle and flames, the expandable stat
## panel (GDR_PMI_BTN_CINFO toggling GDR_PMI_STA_CINFOBG and the
## GDR_PMI_TXT_* rows), the race emblem and the stat-point "+" -- each from
## the client's own code; see the sections at the end of this file.
##
## **window_all.ddj is a 1024x512 atlas**, and the registry entry's own
## `UV_LT`/`UV_RB` name this window's slice of it: `0.723633,0` to
## `0.930664,0.136719`, which is atlas pixels (741,0)-(953,70) -- exactly
## the 212x70 the rect declares. That slice is the SRO player block: a
## circular portrait socket on the left and two horizontal bar slots for HP
## and MP on the right.
##
## An earlier version of this file said those UV fields were always
## `0,0`-`1,1` and so the background could not be placed. That was read off
## three layout files; across the 229 real `resinfo` layouts there are 18
## distinct `UV_LT` values.

const UiBuilder = preload("res://scripts/ui/ui_builder.gd")
const UiLayoutParser = preload("res://scripts/ui/ui_layout_parser.gd")

const LAYOUT_PATH := "resinfo\\ifplayerminiinfo.txt"
const REGISTRY_NAME := "GDR_PLAYER_MINI_INFO"

## Fallback size, used only if the registry can't be read. From
## GDR_PLAYER_MINI_INFO's own rect.
const SIZE_WIDTH := 212
const SIZE_HEIGHT := 70

## The only controls from ifplayerminiinfo.txt drawn as part of the
## always-on block. Everything else in that layout belongs to the character
## panel or to decorations this project does not drive yet.
const SHOWN_CONTROLS := [
	"GDR_PMI_PICTURE",
	"GDR_PMI_TXT_ID",
	"GDR_PMI_TXT_LEVEL",
	"GDR_PMI_GAUGE_HP",
	"GDR_PMI_GAUGE_MP",
	"GDR_PMI_TXT_HP",
	"GDR_PMI_TXT_MP",
]

## The five berserk orbs, GDR_PMI_CIRCLE0..4 in layout order (CIRCLE0 is the
## top one at 7,13, CIRCLE4 the bottom one at 31,60). Kept for the QA log.
var _berserk_orbs: Array = []

## A click on the ready circle, GDR_PMI_BTN_JAHWAN (id 13). READ: the
## mini-info message map (initialised at 0x00d71d40, entries 0x28 bytes from
## 0x00ebf1e8) routes message 1 for control ids 13..13 to 0x007b4f00, which
## jumps to 0x00778ac0: `if (player+0x886 >= 5) FUN_0081e690(1)` -- the
## same activation the berserk key runs. World3D sends it through that path.
signal berserk_pressed
## A click on GDR_PMI_BTN_STATUP (id 34, com_plus_button.ddj). READ: the
## same map sends id 34 to 0x007b4c10, which shows the main popup and selects
## its character page (FUN_006a1f70(0x4b)). World3D opens the character
## window.
signal stat_up_pressed
## The stat panel was opened or closed by its button (GDR_PMI_BTN_CINFO).
## World3D asks the server for fresh stats when it opens.
signal stat_panel_toggled(open: bool)

## A left press on the block (round 622's review): retail's
## CIFPlayerMiniInfo::vslot_030 -- the WM_LBUTTONDOWN slot of the window
## dispatcher (0x46c8e0, message 0x201 -> vtable +0x78) -- calls
## FUN_00780ee0(own id), which selects the player itself. World3D selects
## this player on it.
signal self_pressed

var _builder: UiBuilder
var _name_label: Label
var _level_label: Label
var _hp_gauge: TextureProgressBar
var _mp_gauge: TextureProgressBar
var _hp_text: Label
var _mp_text: Label

func _init(builder: UiBuilder = null) -> void:
	_builder = builder

func _gui_input(event: InputEvent) -> void:
	var mb := event as InputEventMouseButton
	if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
		self_pressed.emit()

func setup() -> void:
	var panel_size := Vector2(SIZE_WIDTH, SIZE_HEIGHT)
	if _builder != null:
		var reg := _builder.window_def(REGISTRY_NAME)
		if reg != null and reg.rect.size.x > 0:
			panel_size = Vector2(reg.rect.size)
	custom_minimum_size = panel_size
	size = panel_size
	# The block consumes the clicks on it (round 529). Its rect is the frame's
	# own (the Frame below is placed at 0,0 with this size), so STOP here
	# blocks exactly the drawn block. It was IGNORE, as are its frame and the
	# layout root, and GDR_PMI_PICTURE -- a CIFStaticWithPictureClip with no
	# art (ifplayerminiinfo.txt as dumped in round 529, docs/RE_COMPLETION.md)
	# -- is built PASS, which bubbles up through IGNORE ancestors. So a click
	# on the block reached World3D._unhandled_input (measured by round 522's
	# re-review), which treats it as a click on the world: it walks the
	# character and takes the keyboard back from a focused text line. STOP, as
	# HudWindow uses (its comment has the reasoning): Godot 4.2 hit-tests the
	# deepest control first, so a child that wants a click still gets it, and
	# a PASS child's click stops here instead of reaching the world. A middle
	# press on it fires the first quickslot through the hotbar's relay
	# (HudUnderbar.relay_middle_button, which World3D connects; round 531).
	mouse_filter = Control.MOUSE_FILTER_STOP

	if _builder == null:
		return

	# The frame, from the registry's own atlas slice, behind everything.
	var reg_def := _builder.window_def(REGISTRY_NAME)
	if reg_def != null and reg_def.ddj != "":
		var frame := TextureRect.new()
		frame.name = "Frame"
		frame.texture = _builder.load_texture_region(reg_def.ddj, reg_def.uv_lt, reg_def.uv_rb)
		frame.position = Vector2.ZERO
		frame.size = panel_size
		frame.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		frame.stretch_mode = TextureRect.STRETCH_SCALE
		frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(frame)

	var layout := _builder.load_layout(LAYOUT_PATH)
	if layout == null:
		return
	var root := _builder.build_section(layout, "Create")
	if root == null:
		return
	add_child(root)
	UiBuilder.settle_authored_rects(root)

	# Show only the always-on block, and hide everything else the layout
	# carries. That file is 53 controls: the expandable character panel
	# (GDR_PMI_STA_CINFOBG plus every GDR_PMI_TXT_*DAT stat row), the
	# Hwan/jahwan level decorations and their glow, the pet strip, the
	# selection highlight and the PK/fortress status icons. Rendered
	# together they are a pile of overlapping artwork sitting on top of the
	# world -- which is exactly what the first render of this panel showed.
	#
	# An allow-list rather than a deny-list, so a control nobody has
	# accounted for stays hidden instead of appearing unannounced.
	#
	# The pet strip's own control (GDR_PMI_PET_MINI_INFO, id 100) stays a
	# hidden placeholder: HudPetMiniInfo.attach_to puts the real strip right
	# above it, in control 100's place in the draw order (round 855).
	for child in root.get_children():
		if child is CanvasItem:
			(child as CanvasItem).visible = child.name in SHOWN_CONTROLS

	_name_label = root.find_child("GDR_PMI_TXT_ID", true, false) as Label
	_level_label = root.find_child("GDR_PMI_TXT_LEVEL", true, false) as Label
	_hp_text = root.find_child("GDR_PMI_TXT_HP", true, false) as Label
	_mp_text = root.find_child("GDR_PMI_TXT_MP", true, false) as Label
	_hp_gauge = root.find_child("GDR_PMI_GAUGE_HP", true, false) as TextureProgressBar
	_mp_gauge = root.find_child("GDR_PMI_GAUGE_MP", true, false) as TextureProgressBar
	# The client's own bar fills, not a colour of ours. See GAUGE_FILL_HP.
	_set_gauge_fill(_hp_gauge, GAUGE_FILL_HP)
	_set_gauge_fill(_mp_gauge, GAUGE_FILL_MP)

	_low_fx = [root.find_child("GDR_PMI_EFFECT_HP", true, false) as TextureRect,
		root.find_child("GDR_PMI_EFFECT_MP", true, false) as TextureRect]
	_setup_hwan(root)
	_setup_cinfo(root)
	_setup_race_and_statup(root)
	_setup_portrait(root)
	_select_glow = root.find_child("GDR_PMI_SELECT", true, false) as CanvasItem
	_leader_flag = root.find_child("GDR_PMI_PARTY_LEADER", true, false) as CanvasItem
	_pk_icon = root.find_child("GDR_PMI_PK", true, false) as Control
	set_selected(_selected)
	set_party_leader(_party_leader)
	set_pk(_pk_shown, _pk_tip)
	_rank_icon = root.find_child("GDR_PMI_BATTLE_GRADE", true, false) as Control
	_fort_icon = root.find_child("GDR_PMI_FORTRESS_INFO", true, false) as Control

## Fills a gauge with the client's own bar artwork.
##
## `GDR_PMI_GAUGE_HP` and `_MP` name no `DDJ`; the client sets their art
## itself. READ (round 629): CIFPlayerMiniInfo::Create (0x007b5600) takes
## control 0 (GDR_PMI_GAUGE_HP) into +0x394 and control 1 (_MP) into +0x398,
## then hands each a path through the control's set-texture slot (+0x34 of
## the interface at +0x84, the slot 0x007b5f40 also uses to swap the orbs'
## art): `interface\playerminiinfo\pmi_hp.ddj` at 0x007b589a and
## `interface\playerminiinfo\pmi_mp.ddj` at 0x007b58d1. Both are 124x12,
## the gauges' own authored size. An earlier version loaded
## `ifcommon\quick_hp.ddj` / `quick_mp.ddj`, 4x4 swatches found by
## searching the archive, not by reading this code.
const GAUGE_FILL_HP := "interface\\playerminiinfo\\pmi_hp.ddj"
const GAUGE_FILL_MP := "interface\\playerminiinfo\\pmi_mp.ddj"

func _set_gauge_fill(gauge: TextureProgressBar, texture_path: String) -> void:
	if gauge == null:
		return
	gauge.min_value = 0
	gauge.max_value = 100
	gauge.value = 100
	gauge.nine_patch_stretch = true
	if _builder != null:
		var fill := _builder.load_texture(texture_path)
		if fill != null:
			gauge.texture_progress = fill
			gauge.tint_progress = Color.WHITE

func set_character(character_name: String, level: int) -> void:
	if _name_label != null:
		_name_label.text = character_name
	if _level_label != null:
		_level_label.text = "Lv %d" % level

## A pool told to the bars (round 786): kind 0 HP, 1 MP, with the value and
## maximum as given. The auto potion's checks read the player's pools here --
## every message that moves this player's HP or MP sets its bar.
signal pool_set(kind: int, current: int, maximum: int)

## Round 910: the HP and maximum the bar was last told (the bot bridge's
## ARRIVAL carries them); 0 until the first.
var hp_now := 0
var hp_max := 0

func set_hp(current: int, maximum: int) -> void:
	hp_now = current
	hp_max = maximum
	_set_bar(_hp_gauge, _hp_text, current, maximum)
	if maximum > 0:
		pool_set.emit(0, current, maximum)

## Draws the MP bar full with no readout.
##
## Nothing on the server tracks MP yet, so there is no number to show. An
## empty bar reads as a real state ("you are out of mana") and a made-up
## number reads as live data -- this used to print "1 / 1" over the bar,
## which looked exactly like a real value. Full and silent is the honest
## shape until the server has one. See docs/UI_TODO.md.
func set_mp_unknown() -> void:
	if _mp_gauge != null:
		_mp_gauge.value = _mp_gauge.max_value
	if _mp_text != null:
		_mp_text.text = ""

func set_mp(current: int, maximum: int) -> void:
	_set_bar(_mp_gauge, _mp_text, current, maximum)
	if maximum > 0:
		pool_set.emit(1, current, maximum)

## The two bars as drawn, [hp, hp_max, mp, mp_max] in the gauges' own units
## (round 711): the party window's own row draws the player's live values,
## which are these (CIFParty reads the player's +0x458/+0x454/+0x45c).
func bar_values() -> Array:
	var out := [0.0, 0.0, 0.0, 0.0]
	if _hp_gauge != null:
		out[0] = _hp_gauge.value - _hp_gauge.min_value
		out[1] = _hp_gauge.max_value - _hp_gauge.min_value
	if _mp_gauge != null:
		out[2] = _mp_gauge.value - _mp_gauge.min_value
		out[3] = _mp_gauge.max_value - _mp_gauge.min_value
	return out

## A bar changed (round 711): the party window draws the player's own rows
## from these values.
signal bars_changed

func _set_bar(gauge: TextureProgressBar, label: Label, current: int, maximum: int) -> void:
	if maximum <= 0:
		return
	if gauge != null:
		gauge.value = clampf(float(current) / float(maximum) * 100.0, 0.0, 100.0)
	if label != null:
		label.text = "%d / %d" % [current, maximum]
	bars_changed.emit()

# ---------------------------------------------------------------------------
# The berserk (Hwan) gauge, round 629.
#
# READ from CIFPlayerMiniInfo (docs/protocol/player_mini_info.md has the full
# account with addresses):
#
#   * The gauge is a COUNT, player+0x886 (_CHAR.RemainHwanCount), 0..5. The
#     refresh FUN_007b4f40(0) walks the circles from +0x3b0 (CIRCLE4, the
#     BOTTOM one) up to +0x3a0 (CIRCLE0, the top), showing one per charge
#     and HIDING the rest -- so the orbs fill from the bottom up, and an
#     empty socket shows the frame's own dark socket, not a dimmed orb.
#   * GDR_PMI_BTN_JAHWAN (the big circle above the orbs, pmi_jahwan_button
#     .ddj) is shown exactly when the count is 5 -- "ready".
#   * Activation, FUN_007b4f40(1): the ready circle hides; the five
#     GDR_PMI_DECO_HWAN_SLOT0..4 show pmi_jahwan_burn.ddj -- 16x28 frames,
#     12 of them (FUN_00633b90(16,28), FUN_00633970(12)), each started on a
#     random frame (rand() % 12) and faded in 0 -> 255 over 1.0 s; timer 1
#     advances every flame one frame each 50 ms (0x32, vslot_005 case 1);
#     GDR_PMI_HWAN_EFF_FACE and _GLOW show and fade in over 3.0 s (the float
#     at 0x00d8adc4).
#   * While berserk, timer 2 fires every duration/5 and fades one orb and
#     its flame out over 1.0 s, CIRCLE0/SLOT0 (the top) first. After the
#     fifth everything hides, the face and glow fade out over 3.0 s, and
#     both timers stop. The period is fixed when the display starts:
#     ROUND((stones + player+0x20f8 + 60.0) * 1000.0 / 5.0) ms (0x007b4f40;
#     60.0 the double at 0x00d880d8, 1000.0 at 0x00d83268, 5.0 at
#     0x00d81950). player+0x20f8 is the Energy of life scroll's duration
#     bonus: FUN_0089a0d0 stores the value of a timed job whose FourCC is
#     0x706874 there (FUN_009d4e00) while the job has time left, and
#     FUN_0089a1a0 clears it when that job ends. OpenSRO's server sends the
#     same bonus in its composite state (CompositeNet.State.bonus_seconds,
#     set_hwan_time_bonus), the seconds its own berserk adds to param 60.
#     "stones" is FUN_006ac0a0: +0x19c of each worn item's
#     SKILL_ITEM_ETC_SOCKET_STONE_HWAN_E_01..03 socket (stone_seconds,
#     which World3D sums from the worn stones' 'hwit'; round 1036).
#   * The refresh FUN_007b4f40(0) (the count arriving without a start)
#     leaves both timers, the face and the glow alone: a running drain
#     goes on and fades orb k on its next step whatever the refresh lit.
#   * FUN_007b5300 stops the drain (timer 2, not the flames' timer 1): while
#     the drain runs, every SHOWN orb fades 255 -> 0 over 1.0 s with its
#     flame, and the face and the glow fade over 3.0 s -- each only if its
#     alpha is exactly 255 (`+0x12d == -1`). Retail runs it on the player's
#     death and on a zone reset (reset_hwan_display). The server's
#     body-mode end (0x30BF kind 4 value 0) does not touch it.
#
# The base 60 s agrees with the server's own berserk.Duration (60 s,
# recovered from the server binary independently).
# FUN_007b5f40 selects the blue pmi_jahwan_02 family for a nonzero
# title byte. TitleNet provides that byte at entry and on later updates.
# ---------------------------------------------------------------------------

const BERSERK_ORBS := 5
## The wire scale of the server's gauge (internal/berserk: Gauge = charges *
## Max/Orbs). set_berserk takes that scale; the display works in charges.
const BERSERK_MAX := 100

const BERSERK_ART := "interface\\playerminiinfo\\pmi_jahwan"
const HWAN_BURN_DDJ := BERSERK_ART + "_burn.ddj"
const HWAN_BURN_FRAME := Vector2i(16, 28)
const HWAN_BURN_FRAMES := 12
const HWAN_BURN_FRAME_SEC := 0.05
const HWAN_ORB_FADE_SEC := 1.0
const HWAN_FACE_FADE_SEC := 3.0
## READ base of the client's display duration (0x007b4f40: `+ 60.0`, the
## double at 0x00d880d8); the header has the whole period.
const HWAN_DISPLAY_BASE_SEC := 60.0
## The worn Hwan socket stones' bonus (FUN_006ac0a0).
var stone_seconds := 0

var _circles: Array = []   # CIRCLE0..4 (top..bottom)
var _burns: Array = []     # DECO_HWAN_SLOT0..4, each a TextureRect over an AtlasTexture
var _burn_frame: Array = []
var _btn_jahwan: BaseButton
var _hwan_face: CanvasItem
var _hwan_glow: CanvasItem
var _hwan_charges := 0
var _hwan_known := false
var _hwan_active := false
var _hwan_drained := 0
var _burn_clock := 0.0
var _drain_clock := 0.0
## Timer 1 (the flames' frames) runs apart from timer 2 (_hwan_active, the
## drain): FUN_007b5300 stops only the drain, the fifth drain step both.
var _burn_running := false
## player+0x20f8, the scroll's duration bonus in seconds, and the tick it
## stops counting at (the job's end; set_hwan_time_bonus).
var _hwan_time_bonus := 0
var _hwan_time_bonus_until_ms := 0
## Timer 2's period, fixed when the display starts (drain_period_seconds).
var _drain_period := HWAN_DISPLAY_BASE_SEC / float(BERSERK_ORBS)

var _blue_berserk := false

## Swap artwork in place. Changing a title must never refill the gauge,
## restart its timer, or replace the ready button and its input handler.
func set_berserk_title(level: int) -> void:
	var blue := level > 0
	if _builder == null or _blue_berserk == blue:
		return
	var base := BERSERK_ART + ("_02" if blue else "")
	var art := {}
	for suffix in ["", "_burn", "_face", "_glow", "_button", "_button_focus", "_button_press"]:
		var tex := _builder.load_texture(base + suffix + ".ddj")
		if tex == null:
			# Keep the complete red set on archives without the blue art.
			return
		art[suffix] = tex
	_blue_berserk = blue
	for orb in _circles:
		if orb is TextureRect:
			orb.texture = art[""]
	for slot in _burns:
		var rect := _burn_rect(slot)
		if rect != null and rect.texture is AtlasTexture:
			(rect.texture as AtlasTexture).atlas = art["_burn"]
	_swap_berserk_overlay(_hwan_face, art["_face"])
	_swap_berserk_overlay(_hwan_glow, art["_glow"])
	if _btn_jahwan is TextureButton:
		var button := _btn_jahwan as TextureButton
		button.texture_normal = art["_button"]
		button.texture_hover = art["_button_focus"]
		button.texture_pressed = art["_button_press"]

# UiBuilder makes a separate AtlasTexture for each cropped control. Keep
# its layout UVs when swapping families. The glow uses only 220x80 of
# its 256x128 sheet, while the face uses the whole texture.
static func _swap_berserk_overlay(overlay: CanvasItem, art: Texture2D) -> void:
	var rect := overlay as TextureRect
	if rect == null:
		return
	if rect.texture is AtlasTexture:
		(rect.texture as AtlasTexture).atlas = art
	else:
		rect.texture = art

func _setup_hwan(root: Control) -> void:
	_blue_berserk = false
	_circles.clear()
	_burns.clear()
	_burn_frame.clear()
	for i in range(BERSERK_ORBS):
		var orb := root.find_child("GDR_PMI_CIRCLE%d" % i, true, false) as CanvasItem
		if orb != null:
			_circles.append(orb)
	_berserk_orbs = _circles
	var burn_tex := _builder.load_texture(HWAN_BURN_DDJ) if _builder != null else null
	for i in range(BERSERK_ORBS):
		var slot := root.find_child("GDR_PMI_DECO_HWAN_SLOT%d" % i, true, false) as Control
		if slot == null:
			continue
		var rect := slot as TextureRect
		if rect == null:
			rect = TextureRect.new()
			rect.name = "Flame"
			rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
			rect.set_anchors_preset(Control.PRESET_FULL_RECT)
			slot.add_child(rect)
		rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		rect.stretch_mode = TextureRect.STRETCH_SCALE
		if burn_tex != null:
			var atlas := AtlasTexture.new()
			atlas.atlas = burn_tex
			rect.texture = atlas
		_burns.append(slot)
		_burn_frame.append(0)
		slot.visible = false
	_btn_jahwan = root.find_child("GDR_PMI_BTN_JAHWAN", true, false) as BaseButton
	if _btn_jahwan != null:
		_btn_jahwan.mouse_filter = Control.MOUSE_FILTER_STOP
		_btn_jahwan.pressed.connect(func() -> void: berserk_pressed.emit())
	_hwan_face = root.find_child("GDR_PMI_HWAN_EFF_FACE", true, false) as CanvasItem
	_hwan_glow = root.find_child("GDR_PMI_HWAN_EFF_GLOW", true, false) as CanvasItem
	for fx in [_hwan_face, _hwan_glow]:
		if fx != null:
			fx.visible = false
			(fx as Control).mouse_filter = Control.MOUSE_FILTER_IGNORE
	_hwan_active = false
	_refresh_hwan()

## Which circles (by CIRCLE index, 0 = top) show for `charges`: READ from
## FUN_007b4f40(0), which lights from CIRCLE4 upwards.
static func lit_circles(charges: int) -> Array:
	var out := []
	var left := clampi(charges, 0, BERSERK_ORBS)
	var i := BERSERK_ORBS - 1
	while i >= 0 and left > 0:
		out.append(i)
		left -= 1
		i -= 1
	out.sort()
	return out

## The server's gauge (0..BERSERK_MAX, a multiple of Max/Orbs) as a count.
static func charges_for_gauge(gauge: int) -> int:
	@warning_ignore("integer_division")
	var per: int = BERSERK_MAX / BERSERK_ORBS
	@warning_ignore("integer_division")
	return clampi(gauge / per, 0, BERSERK_ORBS)

## The berserk state from the server: the gauge on its wire scale, and
## whether this message STARTS a berserk (the activation reply, or the body
## mode going to 1). An AttackResult's "active" flag is not a start: it is
## passed as false, since retail's attack packets carry no such flag and the
## display runs on its own timers once started.
func set_berserk(gauge: int, starts: bool) -> void:
	set_hwan(charges_for_gauge(gauge), starts)

## The orb count the stats packet carries (_CHAR.RemainHwanCount).
func set_hwan_count(charges: int) -> void:
	set_hwan(charges, false)

## FUN_00778ae0(count, flag), READ (0x00778ae0): stores the count; with the
## flag set runs the activation FUN_007b4f40(1) -- which itself does nothing
## while timer 2 (the drain) is running -- else, with a count that is not 0,
## the refresh FUN_007b4f40(0); a count of 0 without the flag refreshes
## NOTHING (round 629's review). So a berserk display, once started, is ended
## only by its own drain or by reset_hwan_display (death, zone reset).
func set_hwan(charges: int, starts: bool) -> void:
	# Round 860 (HwanGauge has the READ): while violet orbs are on their way
	# the display moves only as they arrive -- a count told another way (an
	# attack result, the stats) is kept as the real count and shown later.
	if not starts and not hwan_gauge.told(charges):
		return
	if starts:
		hwan_gauge.told(charges)
		hwan_gauge.reset()
	_set_hwan_display(charges, starts)

## Round 860: the original's count while violet orbs fly (HwanGauge).
var hwan_gauge := HwanGauge.new()

## 0x304E kind 4 (c:0x8a70d0): the new count and whether its source is a
## body in view. Returns HwanGauge.on_count's answer (the orbs to fly).
func hwan_count_told(count: int, source_in_view: bool) -> Dictionary:
	var r := hwan_gauge.on_count(count, source_in_view)
	if bool(r["show"]):
		_set_hwan_display(hwan_gauge.display, false)
	return r

## A violet orb arrived (FUN_009d4ad0(1)).
func hwan_orb_arrived() -> void:
	_set_hwan_display(hwan_gauge.arrive(1), false)

func _set_hwan_display(charges: int, starts: bool) -> void:
	_hwan_known = true
	_hwan_charges = clampi(charges, 0, BERSERK_ORBS)
	if starts:
		if not _hwan_active:
			_start_hwan()
	elif _hwan_charges != 0:
		_refresh_hwan()

## player+0x20f8 from the server's composite state: the Energy of life job's
## duration bonus in seconds and how long the job still runs. A bonus of 0,
## or a job with no time left, clears it (FUN_0089a0d0 stores only while the
## job has time left; FUN_0089a1a0 clears it at the job's end).
func set_hwan_time_bonus(seconds: int, seconds_left: int) -> void:
	if seconds <= 0 or seconds_left <= 0:
		_hwan_time_bonus = 0
		_hwan_time_bonus_until_ms = 0
		return
	_hwan_time_bonus = seconds
	_hwan_time_bonus_until_ms = Time.get_ticks_msec() + seconds_left * 1000

## The bonus in force now: 0 once the job's time has run out.
func hwan_time_bonus() -> int:
	if _hwan_time_bonus <= 0 or Time.get_ticks_msec() >= _hwan_time_bonus_until_ms:
		return 0
	return _hwan_time_bonus

## Timer 2's period in seconds for a display started now: READ, 0x007b4f40,
## ROUND((stones + player+0x20f8 + 60.0) * 1000.0 / 5.0) milliseconds.
func drain_period_seconds() -> float:
	var ms := roundi((float(stone_seconds) + float(hwan_time_bonus()) + HWAN_DISPLAY_BASE_SEC) * 1000.0 / float(BERSERK_ORBS))
	return float(ms) / 1000.0

func drain_period() -> float:
	return _drain_period

## Whether the client would ask for berserk: 0x00778ac0 tests the count only
## (player+0x886 >= 5), not whether a display is running.
func hwan_ready() -> bool:
	return _hwan_charges >= BERSERK_ORBS

func hwan_known() -> bool:
	return _hwan_known

func hwan_charges() -> int:
	return _hwan_charges

func hwan_display_active() -> bool:
	return _hwan_active

## FUN_007b4f40(0), READ: the five flames hide (vslot 0x5c ShowWindow(0));
## the ready circle shows exactly at a count of 5; from CIRCLE4 up, each orb
## is set steady at 255 (FUN_006552b0(0xff, 0xff, 0, 0) and the +0x84 alpha
## call with 0xff -- its fade is over) and shown for a charge or hidden. Both
## timers, the face and the glow are left as they are: a running display
## keeps draining (round 629-632 integration; this used to stop it).
func _refresh_hwan() -> void:
	for b in _burns:
		(b as CanvasItem).visible = false
	if _btn_jahwan != null:
		_btn_jahwan.visible = _hwan_charges >= BERSERK_ORBS
	var lit := lit_circles(_hwan_charges)
	for i in range(_circles.size()):
		var orb := _circles[i] as CanvasItem
		_kill_fade(orb)
		orb.modulate = Color.WHITE
		orb.visible = i in lit

## FUN_007b4f40(1).
func _start_hwan() -> void:
	_kill_fades()
	_hwan_active = true
	_burn_running = true
	_drain_period = drain_period_seconds()
	_hwan_drained = 0
	_drain_clock = 0.0
	_burn_clock = 0.0
	if _btn_jahwan != null:
		_btn_jahwan.visible = false
	for orb in _circles:
		(orb as CanvasItem).visible = true
		(orb as CanvasItem).modulate = Color.WHITE
	for i in range(_burns.size()):
		_burn_frame[i] = randi() % HWAN_BURN_FRAMES
		_show_burn_frame(i)
		var b := _burns[i] as CanvasItem
		b.visible = true
		_fade(b, 0.0, 1.0, HWAN_ORB_FADE_SEC)
	for fx in [_hwan_face, _hwan_glow]:
		if fx != null:
			fx.visible = true
			_fade(fx, 0.0, 1.0, HWAN_FACE_FADE_SEC)

## FUN_007b5300, READ: the reset retail runs on the player's death
## (0x8a80a0 kind 0 value 2 -> FUN_0077b000) and on a zone reset
## (FUN_00787860). Only while timer 2 (the drain) runs: for each of the five,
## top to bottom, when the ORB is shown (FUN_00b8f530), the orb and its flame
## fade 255 -> 0 over 1.0 s -- from 255, whatever alpha the orb had; the face
## and the glow each fade 255 -> 0 over 3.0 s only when their alpha is exactly
## 255 (`*(char *)(+0x12d) == -1`), so one still fading in carries on; then
## timer 2 stops. Timer 1 (the flames' frames) keeps running. The count is
## left as it is.
func reset_hwan_display() -> void:
	if not _hwan_active:
		return
	_hwan_active = false
	for i in range(_circles.size()):
		var orb := _circles[i] as CanvasItem
		if orb == null or not orb.visible:
			continue
		_fade(orb, 1.0, 0.0, HWAN_ORB_FADE_SEC, true)
		if i < _burns.size():
			_fade(_burns[i] as CanvasItem, 1.0, 0.0, HWAN_ORB_FADE_SEC, true)
	for fx in [_hwan_face, _hwan_glow]:
		if fx != null and fx.visible and fx.modulate.a >= 1.0 and not _fades.has(fx):
			_fade(fx, 1.0, 0.0, HWAN_FACE_FADE_SEC, true)

static func _burn_rect(slot: Control) -> TextureRect:
	if slot is TextureRect:
		return slot as TextureRect
	return slot.get_node_or_null("Flame") as TextureRect

func _show_burn_frame(i: int) -> void:
	var rect := _burn_rect(_burns[i])
	if rect == null or not (rect.texture is AtlasTexture):
		return
	var atlas := rect.texture as AtlasTexture
	var tex_w: int = atlas.atlas.get_width() if atlas.atlas != null else HWAN_BURN_FRAME.x * 8
	@warning_ignore("integer_division")
	var cols: int = maxi(1, tex_w / HWAN_BURN_FRAME.x)
	var f: int = int(_burn_frame[i])
	@warning_ignore("integer_division")
	atlas.region = Rect2(Vector2((f % cols) * HWAN_BURN_FRAME.x, (f / cols) * HWAN_BURN_FRAME.y), Vector2(HWAN_BURN_FRAME))

## The running fade of each item, so a new fade, a refresh or a new start
## kills the old one first (round 629's review): an old fade-out's hide
## callback must not land on an orb a new berserk has just shown.
var _fades: Dictionary = {}

func _kill_fade(item: CanvasItem) -> void:
	var old = _fades.get(item)
	if old != null and (old as Tween).is_valid():
		(old as Tween).kill()
	_fades.erase(item)

func _kill_fades() -> void:
	for tw in _fades.values():
		if tw != null and (tw as Tween).is_valid():
			(tw as Tween).kill()
	_fades.clear()

func _fade(item: CanvasItem, from: float, to: float, seconds: float, hide_after: bool = false) -> void:
	var old = _fades.get(item)
	if old != null and (old as Tween).is_valid():
		(old as Tween).kill()
	_fades.erase(item)
	item.modulate.a = from
	if not is_inside_tree():
		item.modulate.a = to
		if hide_after:
			item.visible = false
			item.modulate.a = 1.0
		return
	var tw := create_tween()
	_fades[item] = tw
	tw.tween_property(item, "modulate:a", to, seconds)
	tw.tween_callback(func() -> void:
		_fades.erase(item)
		if hide_after:
			item.visible = false
			item.modulate.a = 1.0)

## The warnings under 30 % HP and MP (round 1094; READ 0x7b7c60): the flashing
## picture, and the alarm once as it begins, for whichever of the two the
## Game tab has on. None at 0.
const ALARM := "prim\\snd\\ui\\alarm_sound.wav"
var _low := [false, false]
var _low_fx: Array = [null, null]

func _step_low() -> void:
	for i in 2:
		var g := _hp_gauge if i == 0 else _mp_gauge
		var low: bool = g != null and g.value > g.min_value and g.ratio < HudQuickParty.CAUTION_RATIO
		var on: bool = low and GameOptions.on("caution_hp" if i == 0 else "caution_mp")
		if low and not _low[i] and on and GameOptions.on("caution_sound"):
			UiSounds.play_path(ALARM, "alarm_sound", "HP low" if i == 0 else "MP low")
		_low[i] = low
		var fx := _low_fx[i] as TextureRect
		if fx != null and (on or fx.visible):
			HudQuickParty._caution_show(fx, on, (Time.get_ticks_msec() / HudQuickParty.CAUTION_FRAME_MS) % HudQuickParty.CAUTION_FRAMES)

func _process(delta: float) -> void:
	_step_low()
	if _burn_running:
		_burn_clock += delta
		while _burn_clock >= HWAN_BURN_FRAME_SEC:
			_burn_clock -= HWAN_BURN_FRAME_SEC
			for i in range(_burns.size()):
				_burn_frame[i] = (int(_burn_frame[i]) + 1) % HWAN_BURN_FRAMES
				_show_burn_frame(i)
	if not _hwan_active:
		return
	_drain_clock += delta
	while _hwan_active and _drain_clock >= _drain_period and _hwan_drained < BERSERK_ORBS:
		_drain_clock -= _drain_period
		_drain_one()

## vslot_005 case 2 (client timer 2): one orb and its flame fade out, the top
## one first; the fifth ends the display and its timers.
func _drain_one() -> void:
	var k := _hwan_drained
	if k < _circles.size():
		_fade(_circles[k] as CanvasItem, 1.0, 0.0, HWAN_ORB_FADE_SEC)
	if k < _burns.size():
		_fade(_burns[k] as CanvasItem, 1.0, 0.0, HWAN_ORB_FADE_SEC)
	_hwan_drained += 1
	if _hwan_drained >= BERSERK_ORBS:
		print("HudPlayerInfo: berserk display ended by its drain (%d steps of %.3f s)" % [BERSERK_ORBS, _drain_period])
		_hwan_active = false
		_burn_running = false
		for item in _circles + _burns:
			var old = _fades.get(item)
			if old != null and (old as Tween).is_valid():
				(old as Tween).kill()
			_fades.erase(item)
			(item as CanvasItem).visible = false
			(item as CanvasItem).modulate.a = 1.0
		for fx in [_hwan_face, _hwan_glow]:
			if fx != null and fx.visible:
				_fade(fx, fx.modulate.a, 0.0, HWAN_FACE_FADE_SEC, true)

# ---------------------------------------------------------------------------
# The stat panel, round 629.
#
# READ: Create takes GDR_PMI_BTN_CINFO (id 20, pmi_button.ddj at 41,56) and
# the twenty panel controls -- GDR_PMI_STA_CINFOBG (id 21, window_all.ddj's
# 135x189 slice) and the ten label/value pairs -- into +0x3cc..+0x420, hides
# the twenty, and gives the button the tooltip
# UIIT_STT_CHARACTER_ABILITY_VIEW_OFF. The message map sends a press of id 20
# to 0x007b4c60, which flips the background's visibility and gives every row
# the background's new state: a plain toggle, open until pressed again.
# vslot_012 (0x007b7c60), run every frame, rewrites the values from the
# character: "%d" Str (+0x87c) and Int (+0x87e); "%d ~ %d" Phy. atk; "%d"
# Phy. def.; "%d ~ %d" Mag. atk; "%d" Mag. def., Hit rate, Parry ratio; and
# the two balances computed right there (balance_percent below).
# ---------------------------------------------------------------------------

const CINFO_BUTTON := "GDR_PMI_BTN_CINFO"
const CINFO_BG := "GDR_PMI_STA_CINFOBG"
const CINFO_ROWS := [
	"GDR_PMI_TXT_STR", "GDR_PMI_TXT_INT", "GDR_PMI_TXT_PHYATT", "GDR_PMI_TXT_PHYDEF",
	"GDR_PMI_TXT_MAGATT", "GDR_PMI_TXT_MAGDEF", "GDR_PMI_TXT_HIT", "GDR_PMI_TXT_PARRY",
	"GDR_PMI_TXT_PHYBAL", "GDR_PMI_TXT_MAGBAL",
	"GDR_PMI_TXT_STRDAT", "GDR_PMI_TXT_INTDAT", "GDR_PMI_TXT_PHYATTDAT", "GDR_PMI_TXT_PHYDEFDAT",
	"GDR_PMI_TXT_MAGATTDAT", "GDR_PMI_TXT_MAGDEFDAT", "GDR_PMI_TXT_HITDAT", "GDR_PMI_TXT_PARRYDAT",
	"GDR_PMI_TXT_PHYBALDAT", "GDR_PMI_TXT_MAGBALDAT",
]
const CINFO_TOOLTIP := "UIIT_STT_CHARACTER_ABILITY_VIEW_OFF"

var _cinfo_nodes: Array = []
var _cinfo_values: Dictionary = {}
var _cinfo_open := false

func _setup_cinfo(root: Control) -> void:
	_cinfo_nodes.clear()
	_cinfo_values.clear()
	var bg := root.find_child(CINFO_BG, true, false) as Control
	if bg != null:
		# OURS: the panel hangs below the block's 212x70 rect, so it takes its
		# own clicks rather than let them walk the character (round 529's
		# reasoning for the block itself).
		bg.mouse_filter = Control.MOUSE_FILTER_STOP
		_cinfo_nodes.append(bg)
	for n in CINFO_ROWS:
		var c := root.find_child(n, true, false) as Control
		if c != null:
			_cinfo_nodes.append(c)
			if n.ends_with("DAT") and c is Label:
				_cinfo_values[n] = c
	var btn := root.find_child(CINFO_BUTTON, true, false) as BaseButton
	if btn != null:
		btn.visible = true
		btn.mouse_filter = Control.MOUSE_FILTER_STOP
		if _builder != null:
			var tip := _builder.resolve_text(CINFO_TOOLTIP)
			if tip != "" and tip != CINFO_TOOLTIP:
				btn.tooltip_text = tip
		btn.pressed.connect(toggle_stat_panel)
	set_stat_panel_open(false)

func toggle_stat_panel() -> void:
	set_stat_panel_open(not _cinfo_open)
	stat_panel_toggled.emit(_cinfo_open)

func set_stat_panel_open(open: bool) -> void:
	_cinfo_open = open
	for c in _cinfo_nodes:
		(c as CanvasItem).visible = open

func is_stat_panel_open() -> bool:
	return _cinfo_open

## Phy./Mag. balance as vslot_012 computes them (READ, 0x007b802c..0x007b81d0):
##
##   phy = ftol( (Str + 2*L + 14) * 100.0 / float32( ((L - 1) * 7.0 + 56.0) * 0.8571428656578064 ) )
##   mag = ftol(  Int * 100.0             /        ( (L + 7) * 5 * 0.8 ) )
##
## each shown as "%d %%" and capped at 120 (`cmp eax,0x78; jge -> 0x78`). L is
## the byte at player+0x20d8 -- the server-sent MaxLevel (READ, round 629's
## review), which FUN_009d4d50 keeps as max(itself, the level at +0x868).
## Checked against a retail screenshot (Str 21, Int 21, Lv 2 -> 72 % and
## 58 %: MEASURED). INFERRED: this server never lowers a level and sends no
## MaxLevel, so the current level stands in for it.
static func balance_percent(stat: int, level: int, magical: bool) -> int:
	var v: float
	if magical:
		v = float(stat) * 100.0 / (float((level + 7) * 5) * 0.8)
	else:
		var den := PackedFloat32Array([(float(level - 1) * 7.0 + 56.0) * 0.8571428656578064])[0]
		v = float(stat + 2 * level + 14) * 100.0 / den
	var pct := int(v)
	return 120 if pct >= 120 else pct

## Fills the panel from the same stats packet the character window reads
## (StatsNet.Stats). Hit rate and Parry ratio are the server's params 11 / 9
## (round 629's review); a server too old to send them leaves them empty.
func set_stats(s: StatsNet.Stats) -> void:
	if s == null or s.error != "":
		return
	if s.has_character_rows:
		_set_value("GDR_PMI_TXT_STRDAT", "%d" % s.str)
		_set_value("GDR_PMI_TXT_INTDAT", "%d" % s.intel)
		_set_value("GDR_PMI_TXT_PHYATTDAT", "%d ~ %d" % [s.phys_attack_min, s.phys_attack])
		_set_value("GDR_PMI_TXT_MAGATTDAT", "%d ~ %d" % [s.mag_attack_min, s.mag_attack_max])
		_set_value("GDR_PMI_TXT_MAGDEFDAT", "%d" % s.mag_defense)
		_set_value("GDR_PMI_TXT_PHYBALDAT", "%d %%" % balance_percent(s.str, s.level, false))
		_set_value("GDR_PMI_TXT_MAGBALDAT", "%d %%" % balance_percent(s.intel, s.level, true))
	_set_value("GDR_PMI_TXT_PHYDEFDAT", "%d" % s.phys_defense)
	# Hit rate / Parry ratio: "%d" of the u16s retail's 0x303D carries; empty
	# from a server too old to send them.
	_set_value("GDR_PMI_TXT_HITDAT", "%d" % s.hit_rate if s.has_rates else "")
	_set_value("GDR_PMI_TXT_PARRYDAT", "%d" % s.parry_rate if s.has_rates else "")
	if _stat_up != null:
		_stat_up.visible = s.has_character_rows and s.stat_points > 0
	if s.has_hwan_count:
		set_hwan_count(s.hwan_count)

func stat_value(control_name: String) -> String:
	var l := _cinfo_values.get(control_name) as Label
	return l.text if l != null else ""

func _set_value(control_name: String, text: String) -> void:
	var l := _cinfo_values.get(control_name) as Label
	if l != null:
		l.text = text

# ---------------------------------------------------------------------------
# The race emblem and the stat-point button, round 629.
#
# READ: the one-time fill 0x007b6fd0 takes GDR_PMI_RACE_MARK (id 15, 53,41,
# 24x24, no DDJ in the layout), shows it, and sets its art from
# FUN_0098caa0(race byte of the character's reference object +0x9c, 0):
# 0 -> interface\ifcommon\com_kindred_china.ddj, 1 -> com_kindred_europe.ddj.
# That byte is _RefObjCommon.Country (0 China / 1 Europe; RE_COMPLETION
# 2026-09-16), characterdata column 14: all 26 CHAR_CH_* rows read 0 and all
# 26 CHAR_EU_* rows 1 (MEASURED, round 629).
# GDR_PMI_BTN_STATUP (id 34) is shown by vslot_012 while the u16 at
# player+0x884 is not 0 -- the unspent stat points, which the server sends in
# 0x304E type 3 (READ, round 629's review). Its blink (FUN_00655ec0(1)) is
# not reproduced: OPEN.
# ---------------------------------------------------------------------------

const RACE_MARK := "GDR_PMI_RACE_MARK"
const RACE_MARK_DDJ := ["interface\\ifcommon\\com_kindred_china.ddj", "interface\\ifcommon\\com_kindred_europe.ddj"]

var _race_mark: TextureRect
var _race_holder: Control
var _stat_up: BaseButton
var _race := -1

func _setup_race_and_statup(root: Control) -> void:
	var mark := root.find_child(RACE_MARK, true, false) as Control
	if mark != null:
		_race_holder = mark
		_race_mark = mark as TextureRect
		if _race_mark == null:
			_race_mark = TextureRect.new()
			_race_mark.name = "Emblem"
			_race_mark.set_anchors_preset(Control.PRESET_FULL_RECT)
			mark.add_child(_race_mark)
		_race_mark.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		_race_mark.stretch_mode = TextureRect.STRETCH_SCALE
		_race_mark.mouse_filter = Control.MOUSE_FILTER_IGNORE
		mark.mouse_filter = Control.MOUSE_FILTER_IGNORE
		mark.visible = false
	_stat_up = root.find_child("GDR_PMI_BTN_STATUP", true, false) as BaseButton
	if _stat_up != null:
		_stat_up.visible = false
		_stat_up.mouse_filter = Control.MOUSE_FILTER_STOP
		_stat_up.pressed.connect(func() -> void: stat_up_pressed.emit())
	if _race >= 0:
		set_race(_race)

## The emblem for a Country value (0 China, 1 Europe); any other value shows
## nothing, as FUN_0098caa0 builds an empty path for it.
func set_race(country: int) -> void:
	_race = country
	if _race_mark == null:
		return
	var holder := _race_holder
	if country < 0 or country >= RACE_MARK_DDJ.size():
		holder.visible = false
		return
	var tex := _builder.load_texture(RACE_MARK_DDJ[country]) if _builder != null else null
	_race_mark.texture = tex
	holder.visible = true
	_race_mark.visible = true

func race_mark_path() -> String:
	return RACE_MARK_DDJ[_race] if _race >= 0 and _race < RACE_MARK_DDJ.size() else ""

# ---------------------------------------------------------------------------
# The portrait, round 635.
#
# READ (docs/protocol/player_mini_info.md, "The portrait"): Create (0x007b5600)
# takes GDR_PMI_PICTURE (id 12, a CIFStaticWithPictureClip at 15,7, 48x48),
# loads interface\playerminiinfo\pmi_face.ddj into the control's +0x380 and
# hands it the 128x128 render buffer's texture (+0x15c, through the
# interface's slot +0x3c). CIFStaticWithPictureClip::vslot_013 (0x0064de80)
# draws one quad over the control's rect with BOTH textures at full UV:
# stage 0 SELECTARG1(TEXTURE) -- the render's colour -- and alpha
# SELECTARG1(CURRENT), which with an FVF of XYZRHW|TEX2 (0x204, no diffuse)
# is 1.0; stage 1 keeps that colour (SELECTARG1(CURRENT)) and takes its
# ALPHA from pmi_face.ddj (SELECTARG1(TEXTURE)); alpha blending on. So the
# 128x128 render is scaled into the 48x48 circle and cut by the face art's
# alpha. MEASURED: pmi_face.ddj is 48x48 ARGB8888, every texel black, alpha
# 255 on a disc of 1804 texels and 0 on the other 500 -- a hard round mask,
# not a picture (the "black circle" was the empty buffer's socket).
# INFERRED: the blend is the UI's SRCALPHA/INVSRCALPHA and the samplers
# filter linearly (the draw sets neither).
# ---------------------------------------------------------------------------

const PORTRAIT_CONTROL := "GDR_PMI_PICTURE"
const PORTRAIT_MASK_DDJ := "interface\\playerminiinfo\\pmi_face.ddj"

const PORTRAIT_MASK_SHADER := """
shader_type canvas_item;
// CIFStaticWithPictureClip::vslot_013: colour from the render, alpha from
// the mask (pmi_face.ddj).
uniform sampler2D mask_tex : filter_linear;
// The item's modulate (the block's fades and hides), which the picture takes
// like every other control. Read in vertex(): in fragment() COLOR already
// holds the texture times it.
varying vec4 modulate;
void vertex() {
	modulate = COLOR;
}
void fragment() {
	COLOR = vec4(texture(TEXTURE, UV).rgb, texture(mask_tex, UV).a) * modulate;
}
"""

var _portrait: PlayerPortrait
var _portrait_view: TextureRect

func _setup_portrait(root: Control) -> void:
	var pic := root.find_child(PORTRAIT_CONTROL, true, false) as Control
	if pic == null:
		return
	if _portrait == null:
		_portrait = PlayerPortrait.new()
		_portrait.name = "Portrait"
		add_child(_portrait)
	_portrait_view = TextureRect.new()
	_portrait_view.name = "PortraitView"
	_portrait_view.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_portrait_view.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	_portrait_view.stretch_mode = TextureRect.STRETCH_SCALE
	_portrait_view.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	_portrait_view.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	var mask := _builder.load_texture(PORTRAIT_MASK_DDJ) if _builder != null else null
	var mat := ShaderMaterial.new()
	var sh := Shader.new()
	sh.code = PORTRAIT_MASK_SHADER
	mat.shader = sh
	mat.set_shader_parameter("mask_tex", mask)
	_portrait_view.material = mat
	# Nothing to show until the first dress (set_portrait): an empty buffer
	# would draw the clear colour, which is what retail shows for the frames
	# before its avatar loads.
	_portrait_view.visible = false
	pic.add_child(_portrait_view)

## The player's dressed body for the portrait: `skeleton` is a copy this
## block takes ownership of, `pose` its ANI_POSE clip (PlayerPortrait.ANI_POSE)
## or null. Renders once; called on every dress (World3D), which is when
## retail marks the block dirty (FUN_007b4c00 after the item-move reply and
## the avatar's reset).
func set_portrait(skeleton: Skeleton3D, pose: BanReader.ParsedAnimation) -> void:
	if _portrait == null:
		_portrait = PlayerPortrait.new()
		_portrait.name = "Portrait"
		add_child(_portrait)
	_portrait.set_character(skeleton, pose)
	if _portrait_view != null:
		_portrait_view.texture = _portrait.get_texture()
		_portrait_view.visible = skeleton != null
		# Retail's 128x128 buffer, or the picture's size on screen in physical
		# pixels where that is larger (round 695, ViewportPixels): at UI scale
		# 2.0 the buffer was magnified past 1:1. A new size renders again.
		var f := ViewportPixels.attach(_portrait_view, _portrait, PlayerPortrait.buffer_for)
		if not f.pixels_changed.is_connected(_on_portrait_pixels):
			f.pixels_changed.connect(_on_portrait_pixels)

func _on_portrait_pixels(_size: Vector2i) -> void:
	if _portrait != null and _portrait.character() != null:
		_portrait.request_render()

## The zone's light for the portrait: environment channel 2 (DiffuseColor)
## and channel 3 (ObjectAmbientColor) as World3D samples them. Retail's
## avatar is lit by the world's light (PlayerPortrait's header); a change
## re-renders a dressed portrait, as retail's world entry and teleport do.
func set_portrait_zone_light(diffuse_channel: Color, ambient_channel: Color) -> void:
	if _portrait == null:
		_portrait = PlayerPortrait.new()
		_portrait.name = "Portrait"
		add_child(_portrait)
	_portrait.set_zone_light(diffuse_channel, ambient_channel)

func portrait() -> PlayerPortrait:
	return _portrait

func portrait_view() -> TextureRect:
	return _portrait_view

# --- Selection glow and leader flag (round 715) -------------------------------
#
# READ (party_gui.md §7, "The player's own yellow glow"): CIFPlayerMiniInfo
# shows GDR_PMI_SELECT (id 200, interface\playerminiinfo\pmi_select.ddj,
# 256x128; MEASURED yellow (255,255,0) / (169,164,77)) exactly when the
# selected id is the player's own (0x7b7cbe..0x7b7cd6 -> 0x7b5490), and
# GDR_PMI_PARTY_LEADER (id 14) while the player leads the party
# (0x7b81ba..0x7b81d9). Both are outside SHOWN_CONTROLS, so they start hidden
# and only these setters show them.

var _select_glow: CanvasItem
var _leader_flag: CanvasItem
var _selected := false
var _party_leader := false

## The player is (not) the selected object.
func set_selected(on: bool) -> void:
	_selected = on
	if _select_glow != null:
		_select_glow.visible = on

func is_selected_shown() -> bool:
	return _select_glow != null and _select_glow.visible

## Whether the player is the selected object (set_selected's last value).
func is_selected() -> bool:
	return _selected

## The player leads (does not lead) a party.
func set_party_leader(on: bool) -> void:
	_party_leader = on
	if _leader_flag != null:
		_leader_flag.visible = on

func is_leader_flag_shown() -> bool:
	return _leader_flag != null and _leader_flag.visible

# Round 898: the PK control (GDR_PMI_PK, id 50, icon\etc\stwin_pk.ddj). READ
# UI_PK c:0x7b60a0: hidden while DailyPK, TotalPK and the penalty are all 0,
# else shown, its tooltip FreePvpNet.pk_tooltip. Outside SHOWN_CONTROLS, so
# it starts hidden and only this setter shows it.
var _pk_icon: Control
var _pk_shown := false
var _pk_tip := ""

func set_pk(shown: bool, tooltip: String) -> void:
	_pk_shown = shown
	_pk_tip = tooltip
	if _pk_icon != null:
		_pk_icon.visible = shown
		_pk_icon.tooltip_text = tooltip
		_pk_icon.mouse_filter = Control.MOUSE_FILTER_STOP

func is_pk_shown() -> bool:
	return _pk_icon != null and _pk_icon.visible

func pk_tooltip() -> String:
	return _pk_icon.tooltip_text if _pk_icon != null else _pk_tip

# Round 1071: a fortress war's two icons under the block, both outside
# SHOWN_CONTROLS. READ c:0x7b62c0: GDR_PMI_BATTLE_GRADE (id 60) wears the battle
# rank's icon; c:0x7b69a0: GDR_PMI_FORTRESS_INFO (id 70) its layout's own.
var _rank_icon: Control
var _fort_icon: Control
var _rank_art := ""

## The rank's icon by its art's path, "" to hide it.
func set_battle_rank(art: String, tip: String) -> void:
	if _rank_icon == null:
		return
	if art != _rank_art and art != "":
		# The layout names no art for it, so its control draws none itself.
		var pic := _rank_icon.get_node_or_null("Art") as TextureRect
		if pic == null:
			pic = TextureRect.new()
			pic.name = "Art"
			pic.set_anchors_preset(Control.PRESET_FULL_RECT)
			pic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			pic.stretch_mode = TextureRect.STRETCH_SCALE
			pic.mouse_filter = Control.MOUSE_FILTER_IGNORE
			_rank_icon.add_child(pic)
		pic.texture = _builder.load_texture(art)
	_rank_art = art
	_show_tipped(_rank_icon, art != "", tip)

## The fortress's icon, hidden without a tip.
func set_fortress(tip: String) -> void:
	if _fort_icon != null:
		_show_tipped(_fort_icon, tip != "", tip)

static func _show_tipped(icon: Control, shown: bool, tip: String) -> void:
	icon.visible = shown
	icon.mouse_filter = Control.MOUSE_FILTER_STOP
	if icon.tooltip_text != tip:
		icon.tooltip_text = tip

func battle_rank_art() -> String:
	return _rank_art

func fortress_tooltip() -> String:
	return _fort_icon.tooltip_text if _fort_icon != null and _fort_icon.visible else ""
