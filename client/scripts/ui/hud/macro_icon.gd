extends TextureButton
class_name MacroIcon

## Round 922 (OURS): the Macro window's icon in the main screen's alarm
## column, beside the chest icon (ItemChestIcon) -- where the original
## macro's icon sits in the games that have one. It is shown only when the
## built-in bot's library loaded; a click opens the Macro window (BotWindow)
## or closes it, and while the bot is on the icon glows, a beat on and a
## beat off as the chest icon blinks.
##
## The art is the archive's own interface\ifcommon\gopro\macro_guide_0.ddj:
## a 32x32 clock in the frame of chest_guide_1.ddj, the chest icon's
## neighbour in that folder (that it is the macro's icon is INFERRED from
## its name and its look). With no such file, the Action window's
## Auto Attack icon stands in.
##
## Round 925 (the user's pictures of a game that has it, and the user: that
## icon is the right one): the clock is drawn as large as the chest's frame
## -- the 32x32 art across the whole 40x40 slot (the chest's art is 40x40
## with its glow around a smaller frame) -- and sits beside the chest with
## no empty slot between (the column's slot 2; the letter alarm then takes
## slot 3, HudPanels.set_letter_alarm). That game draws it to the right of
## the chest; here the rightmost slot is the quest guide's and the letter
## alarm's (READ, QuestInfoGuide), so it is the left. The archive has one
## picture of it (`_0`; the chest has `chest_guide_1` and `_2`), so the
## mouse's effects are drawn (OURS): brighter under the mouse, darker while
## pressed, as the chest icon's own focus and press art are.

signal clicked

const ART := "interface\\ifcommon\\gopro\\macro_guide_0.ddj"
const FALLBACK := "icon\\action\\icon_cha_auto_attack.ddj"
const ICON_SIZE := Vector2(40, 40)
## The alarm column's slot: 0 is the quest guide's, 1 the chest's, 2 the
## letter alarm's while the quest guide shows (HudPanels.set_letter_alarm).
const SLOT := 2
const GLOW_MS := 500
const GLOW := Color(1.6, 1.45, 1.0)
const HOVER := Color(1.25, 1.2, 1.1)
const PRESS := Color(0.75, 0.75, 0.75)

## The built-in bot whose state the icon shows.
var bot: Node = null
var art_source := ""
var _s := 0.0

func _init(builder: UiBuilder = null) -> void:
	name = "MacroIcon"
	ignore_texture_size = true
	stretch_mode = TextureButton.STRETCH_SCALE
	texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	focus_mode = Control.FOCUS_NONE
	custom_minimum_size = ICON_SIZE
	size = ICON_SIZE
	if builder != null:
		var tex := ItemChestIcon.load_image_texture(builder, ART)
		if tex != null:
			texture_normal = tex
			art_source = "macro_guide"
		else:
			tex = builder.load_texture(FALLBACK)
			if tex != null:
				texture_normal = tex
				art_source = "action"
	pressed.connect(func() -> void: clicked.emit())
	mouse_entered.connect(_mouse_look)
	mouse_exited.connect(_mouse_look)
	button_down.connect(_mouse_look)
	button_up.connect(_mouse_look)

## The mouse's effect: brighter under it, darker while pressed (on the
## icon's own colour; the bot's glow is the node's).
func _mouse_look() -> void:
	self_modulate = mouse_look()

func mouse_look() -> Color:
	if is_pressed() or get_draw_mode() == DRAW_PRESSED or get_draw_mode() == DRAW_HOVER_PRESSED:
		return PRESS
	if is_hovered():
		return HOVER
	return Color.WHITE

func _ready() -> void:
	place()
	get_viewport().size_changed.connect(place)

## Where the icon goes on a `view`-sized screen.
static func slot_position(view: Vector2) -> Vector2:
	return QuestInfoGuide.slot_position(view, SLOT)

## Placed from the screen's size, as the chest icon (HudPanels may itself be
## zero-sized under its layer).
func place() -> void:
	if not is_inside_tree():
		return
	set_anchors_preset(Control.PRESET_TOP_LEFT)
	size = ICON_SIZE
	var origin := (get_parent() as CanvasItem).get_global_transform().origin if get_parent() is CanvasItem else Vector2.ZERO
	position = slot_position(get_viewport_rect().size) - origin

func _process(delta: float) -> void:
	advance_seconds(delta)

func advance_seconds(seconds: float) -> void:
	var on := bot != null and is_instance_valid(bot) and bool(bot.is_on())
	if not on:
		_s = 0.0
		modulate = Color.WHITE
		return
	_s += seconds
	modulate = GLOW if int(_s * 1000.0 / GLOW_MS) % 2 == 0 else Color.WHITE

func glowing() -> bool:
	return modulate != Color.WHITE
