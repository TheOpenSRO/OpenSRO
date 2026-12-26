extends Node
class_name ServerUi

## Round 949 (OURS): the UI hook on the HUD -- the menu's button and its
## window, the windows a tool puts up for this player (ServerWindow) and
## its HUD lines -- drawn from NetClient's state (UiHookNet), which outlives
## the HUD: a zone load builds the HUD again and this puts everything back
## where the player left it.
##
## With no tool nothing is drawn: no menu means no button; no window, no
## line. HudPanels makes one of these (attach_server_ui) under itself and
## the windows are HudPanels' children, as every other window, so they drag,
## raise on a click and keep their order the same way.
##
## - The server_menu action in MinimapButtons uses the archive guide art
##   (ICON_ART), the folder of the chest's and the Macro's icons.
## - Round 1181: the entry AUTO_ENTRY (a tool's auto-equip) is a button of
##   its own beside it, with MaxiGuard's art, and is then not in the menu.
##   Without that art it stays an entry of the menu.
## - The menu opens in a window of its own (ServerWindow.build_menu) and a
##   pick closes it.
## - HUD lines are a stack of at most four in the middle of the screen's top
##   (OURS), each a line of the client's face, white with a dark outline, a
##   countdown counting down by itself.

const ICON_NODE := "ServerMenuIcon"
const HUD_NODE := "ServerHudLines"
const ICON_SIZE := Vector2(40, 40)
## The menu's icon: the first of these the archive has, else the Action
## window's icon below. menu_guide_1 is a 40x40 house in the alarm icons'
## frame, beside chest_guide_ and macro_guide_ in that folder; that it is a
## menu's icon is INFERRED from its name (OURS to use it here). The event
## calendar is the same folder's.
const ICON_ART := ["interface\\ifcommon\\gopro\\menu_guide_1.ddj", "interface\\ifcommon\\gopro\\summer_event_calendar.ddj"]
const ICON_FALLBACK := "icon\\action\\icon_cha_auto_attack.ddj"
const ICON_TIP := "Server menu"
## The entry with a button of its own (round 1181): OpenFilter's auto-equip.
const AUTO_ENTRY := "of.autoequip"
const AUTO_NODE := "AutoEquipIcon"
## Normal, under the mouse, pressed: 32x32 PNG files in the archive.
const AUTO_ART := ["maxiguard\\menu\\images\\autoequip.png", "maxiguard\\menu\\images\\autoequip_focus.png",
	"maxiguard\\menu\\images\\autoequip_onpress.png"]
## A second press this soon is not sent: the first is still being answered.
const AUTO_AGAIN_MS := 1000
const HUD_WIDTH := 460.0
const HUD_Y := 112.0
const HUD_LINE_H := 18.0
## Windows that arrive with no place of their own step this far from the
## last, as cascaded windows do.
const CASCADE := Vector2(24, 24)

var host: Control = null
var net: UiHookNet = null
var _builder: UiBuilder = null
var icon: TextureButton = null
var auto_icon: TextureButton = null
## AUTO_ART's textures, loaded when the entry first comes; all null: the
## archive has none.
var auto_art: Array = []
var _auto_sent := -AUTO_AGAIN_MS
var menu_window: ServerWindow = null
var windows := {}
var hud_box: Control = null
var _hud_labels := {}
var _tick := 0.0

## Starts drawing `the_net`'s state on `the_host` (HudPanels).
func attach(the_host: Control, builder: UiBuilder, the_net: UiHookNet) -> void:
	host = the_host
	_builder = builder
	net = the_net
	if net == null:
		return
	net.menu_changed.connect(_sync_menu)
	net.window_put.connect(_on_window_put)
	net.window_closed.connect(_on_window_closed)
	net.hud_changed.connect(_sync_hud)
	_sync_menu()
	for id in net.window_order:
		_on_window_put(id, false)
	_sync_hud()

func _ready() -> void:
	get_viewport().size_changed.connect(_on_view_resized)

func _on_view_resized() -> void:
	place_hud()

func _exit_tree() -> void:
	if net == null:
		return
	# What the player left in each window, for the next HUD (a zone load).
	for id in windows:
		var w: ServerWindow = windows[id]
		if is_instance_valid(w) and net.windows.has(id):
			net.views[id] = w.view()
	for pair in [[net.menu_changed, _sync_menu], [net.window_put, _on_window_put], [net.window_closed, _on_window_closed], [net.hud_changed, _sync_hud]]:
		if (pair[0] as Signal).is_connected(pair[1]):
			(pair[0] as Signal).disconnect(pair[1])

# --- the menu ---------------------------------------------------------------------------

func _sync_menu() -> void:
	_sync_auto()
	var entries := _menu_entries()
	if entries.is_empty():
		if icon != null:
			icon.visible = false
		if menu_window != null:
			menu_window.hide()
		return
	if icon == null:
		icon = _make_icon()
		host.add_child(icon)
	icon.visible = true
	MinimapButtons.for_host(host).register("server_menu", icon)
	if menu_window != null:
		menu_window.set_entries(entries)

## The menu's entries: without the one that has its own button.
func _menu_entries() -> Array:
	if net == null:
		return []
	return net.menu.filter(func(e: Dictionary) -> bool: return e["id"] != AUTO_ENTRY or auto_icon == null or not auto_icon.visible)

func _sync_auto() -> void:
	var entry: Dictionary = {}
	for e: Dictionary in (net.menu if net != null else []):
		if e["id"] == AUTO_ENTRY:
			entry = e
	if entry.is_empty():
		if auto_icon != null:
			auto_icon.visible = false
		return
	if auto_icon == null:
		if auto_art.is_empty():
			auto_art = AUTO_ART.map(func(path: String) -> Texture2D: return ItemChestIcon.load_image_texture(_builder, path))
		if auto_art[0] == null:
			return
		auto_icon = TextureButton.new()
		auto_icon.name = AUTO_NODE
		auto_icon.ignore_texture_size = true
		auto_icon.stretch_mode = TextureButton.STRETCH_KEEP_CENTERED
		auto_icon.focus_mode = Control.FOCUS_NONE
		auto_icon.custom_minimum_size = ICON_SIZE
		auto_icon.size = ICON_SIZE
		auto_icon.texture_normal = auto_art[0]
		auto_icon.texture_hover = auto_art[1]
		auto_icon.texture_pressed = auto_art[2]
		auto_icon.pressed.connect(_on_auto)
		host.add_child(auto_icon)
	auto_icon.visible = true
	HelpTips.set_tip(auto_icon, String(entry["label"]))
	MinimapButtons.for_host(host).register_extra(auto_icon)

func _on_auto() -> void:
	var now := Time.get_ticks_msec()
	if net == null or now - _auto_sent < AUTO_AGAIN_MS:
		return
	_auto_sent = now
	net.pick_menu(AUTO_ENTRY)

func _make_icon() -> TextureButton:
	var b := TextureButton.new()
	b.name = ICON_NODE
	b.ignore_texture_size = true
	b.stretch_mode = TextureButton.STRETCH_SCALE
	b.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	b.focus_mode = Control.FOCUS_NONE
	b.custom_minimum_size = ICON_SIZE
	b.size = ICON_SIZE
	var tex: Texture2D = null
	for path in ICON_ART:
		if _builder == null:
			break
		tex = _builder.load_texture(path)
		if tex == null:
			tex = ItemChestIcon.load_image_texture(_builder, path)
		if tex != null:
			b.set_meta("art", path)
			break
	if tex == null and _builder != null:
		tex = _builder.load_texture(ICON_FALLBACK)
		b.set_meta("art", ICON_FALLBACK)
	b.texture_normal = tex
	HelpTips.set_tip(b, ICON_TIP)
	b.pressed.connect(toggle_menu)
	b.mouse_entered.connect(func() -> void: b.self_modulate = MacroIcon.HOVER)
	b.mouse_exited.connect(func() -> void: b.self_modulate = Color.WHITE)
	return b

## The icon's click: the menu opens, or closes when it is open.
func toggle_menu() -> void:
	if menu_window != null and menu_window.visible:
		menu_window.hide()
		UiSounds.window_toggled(false, true, "server menu")
		return
	open_menu()

func open_menu() -> ServerWindow:
	var entries := _menu_entries()
	if entries.is_empty():
		return null
	if menu_window == null:
		var w := ServerWindow.new()
		host.add_child(w)
		if not w.build_menu(_builder, entries):
			host.remove_child(w)
			w.queue_free()
			return null
		w.picked_entry.connect(_on_entry)
		w.centre()
		menu_window = w
	else:
		menu_window.set_entries(entries)
	menu_window.show()
	menu_window.move_to_front()
	UiSounds.window_toggled(true, true, "server menu")
	return menu_window

func _on_entry(entry: String) -> void:
	if net != null:
		net.pick_menu(entry)
	if menu_window != null:
		menu_window.hide()

# --- windows ------------------------------------------------------------------------------

func _on_window_put(id: String, _replaced: bool) -> void:
	var the_doc: Dictionary = net.windows.get(id, {})
	if the_doc.is_empty():
		return
	var w: ServerWindow = windows.get(id)
	if w != null and is_instance_valid(w):
		w.apply(the_doc)
		return
	w = ServerWindow.new()
	host.add_child(w)
	var keep: Dictionary = net.views.get(id, {})
	if not w.build_server(_builder, id, the_doc, keep):
		host.remove_child(w)
		w.queue_free()
		print("ServerUi: window %s could not be built from the game's files" % id)
		return
	if not keep.has("pos"):
		w.centre()
		w.position += CASCADE * float(windows.size() % 6)
	w.pressed_button.connect(func(button: String, inputs: Dictionary, picks: Dictionary) -> void:
		if net != null:
			net.press(id, button, inputs, picks))
	w.closed.connect(func() -> void: _player_closed(id))
	windows[id] = w
	w.show()
	w.move_to_front()
	if keep.is_empty():
		UiSounds.window_toggled(true, true, "server window")

func _player_closed(id: String) -> void:
	_drop(id)
	if net != null:
		net.player_closed(id)
	UiSounds.window_toggled(false, true, "server window (X)")

func _on_window_closed(id: String) -> void:
	_drop(id)

func _drop(id: String) -> void:
	var w: ServerWindow = windows.get(id)
	windows.erase(id)
	if w != null and is_instance_valid(w):
		w.hide()
		w.queue_free()

## The window `id` on screen, else null.
func window(id: String) -> ServerWindow:
	var w: ServerWindow = windows.get(id)
	return w if w != null and is_instance_valid(w) else null

# --- HUD lines ----------------------------------------------------------------------------

func _sync_hud() -> void:
	if net == null:
		return
	if net.hud_order.is_empty():
		if hud_box != null:
			hud_box.visible = false
		_hud_labels.clear()
		if hud_box != null:
			for c in hud_box.get_children():
				hud_box.remove_child(c)
				c.queue_free()
		return
	if hud_box == null:
		hud_box = Control.new()
		hud_box.name = HUD_NODE
		hud_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
		host.add_child(hud_box)
	for c in hud_box.get_children():
		hud_box.remove_child(c)
		c.queue_free()
	_hud_labels.clear()
	var i := 0
	for id in net.hud_order:
		var l := Label.new()
		l.name = "HudLine_" + id
		l.position = Vector2(0, HUD_LINE_H * i)
		l.size = Vector2(HUD_WIDTH, HUD_LINE_H)
		l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		l.clip_text = true
		l.mouse_filter = Control.MOUSE_FILTER_IGNORE
		l.add_theme_color_override("font_color", Color.WHITE)
		l.add_theme_color_override("font_outline_color", Color(0, 0, 0, 0.9))
		l.add_theme_constant_override("outline_size", 3)
		var font := _builder.font_at(0) if _builder != null else null
		if font != null:
			l.add_theme_font_override("font", font)
		l.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
		hud_box.add_child(l)
		_hud_labels[id] = l
		i += 1
	hud_box.visible = true
	place_hud()
	call_deferred("place_hud")
	_hud_words()

func place_hud() -> void:
	if hud_box == null or not hud_box.is_inside_tree():
		return
	var view := hud_box.get_viewport_rect().size
	var origin := host.get_global_transform().origin
	hud_box.position = Vector2(floorf((view.x - HUD_WIDTH) / 2.0), HUD_Y) - origin
	hud_box.size = Vector2(HUD_WIDTH, HUD_LINE_H * _hud_labels.size())

func _hud_words() -> void:
	var now := Time.get_ticks_msec()
	for id in _hud_labels:
		(_hud_labels[id] as Label).text = net.hud_text(id, now)

func _process(delta: float) -> void:
	if net == null or _hud_labels.is_empty() or not net.hud_counting():
		return
	_tick += delta
	if _tick >= 0.25:
		_tick = 0.0
		_hud_words()

## QA and tests: the HUD lines as shown.
func hud_shown() -> Array:
	var out: Array = []
	if hud_box == null or not hud_box.visible:
		return out
	for id in net.hud_order:
		if _hud_labels.has(id):
			out.append((_hud_labels[id] as Label).text)
	return out

## QA: the hook on screen.
func census() -> Dictionary:
	var ws := {}
	for id in windows:
		var w := window(id)
		if w != null:
			ws[id] = w.state()
	return {"icon": icon != null and icon.visible, "icon_art": String(icon.get_meta("art", "")) if icon != null else "",
		"menu_open": menu_window != null and menu_window.visible, "menu": net.menu.size() if net != null else 0,
		"auto_equip": auto_icon != null and auto_icon.visible,
		"windows": ws, "hud": hud_shown(), "received": net.received if net != null else 0}
