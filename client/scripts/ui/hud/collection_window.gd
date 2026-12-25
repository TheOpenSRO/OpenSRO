extends HudWindow
class_name CollectionWindow

## Round 1095: the collection book (READ CNIFCollectionWnd, c:0x58eaa0,
## window 0xd2, res_ui\nifcollectionwnd.2dt), its question before a talisman is
## filed (CNIFCollectionMsgBox) and a talisman's story
## (CNIFCollectionItemStoryWnd). One class: each is a .2dt with a few texts.
## READ: the themes are listed top left (c:0x58e690), the picked one with
## com_bar01select, its description below them (c:0x58d950); on the right a
## slot shows its talisman's picture once filed and com_collection_deco_window
## before (c:0x58d1c0). A filed one's click opens its story (c:0x589520). A
## talisman filed just now plays com_collection_effect over its slot, 13
## pictures 100 ms apart (c:0x58dac0, 0x589480, 0x58e8b0).

const TwoDtBuilder = preload("res://scripts/ui/twodt_builder.gd")
const FILE := "res_ui\\nifcollectionwnd.2dt"
const FILE_ASK := "res_ui\\nifcollectionmsgbox.2dt"
const FILE_STORY := "res_ui\\nifcollectionitemstory.2dt"
const ID_CLOSE := 992
const ID_THEMES := 1087
const ID_THEME_TEXT := 1082
const THEME_CLASS := "CNIFCollectionThemeSlot"
const ID_DESC_HOST := 1103
const ID_DESC := 53
const ID_ITEMS := 1112
const ITEM_CLASS := "CNIFCollectionItemSlot"
const ID_PICTURE := 1002
const ID_EFFECT := 1003
const BAR_PICKED := "interface\\ifcommon\\com_bar01select_"
const EMPTY := "interface\\ifcommon\\com_collection_deco_window.ddj"
const EFFECT := "interface\\ifcommon\\com_collection_effect.ddj"
const EFFECT_FRAMES := 13
const EFFECT_FRAME := Vector2(128, 168)
const EFFECT_SECONDS := 0.1

signal story_wanted(talisman: Dictionary)
signal agreed

var root: Control
var book: CollectionBook
var picked := -1
## The game's texts, the item table's too (World3D._resolve_any_text).
var texts := Callable()
var _twodt: TwoDtBuilder
var _filed := {}
var _theme_rows: Array[Control] = []
var _slots: Array[Control] = []
var _shown := {} # slot index -> the talisman it shows
var _desc: TextEdit
var _effect: TextureRect
var _effect_time := -1.0

func _say(key: String) -> String:
	return String(texts.call(key, key)) if texts.is_valid() else _builder.resolve_text(key)

func _frame(builder: UiBuilder, path: String, title: String) -> TwoDtReader.TwoDtFile:
	_builder = builder
	var file := builder.load_2dt(path) if builder != null else null
	if file == null or file.records.is_empty():
		return null
	_twodt = TwoDtBuilder.new(builder)
	root = _twodt.build(file, path)
	panel_root = root
	size = Vector2(file.root().rect.size)
	custom_minimum_size = size
	mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(root)
	_add_title_bar(builder.resolve_text(title))
	return file

func build_book(builder: UiBuilder, tables: CollectionBook) -> bool:
	var file := _frame(builder, FILE, "UIIT_PAG_COLLECTION_WINDOW")
	if file == null:
		return false
	name = "CollectionWindow"
	book = tables
	for r in file.records:
		if r.name == THEME_CLASS:
			var row := TwoDtBuilder.find_path(root, [ID_THEMES, r.id])
			if row != null:
				var n := _theme_rows.size()
				_theme_rows.append(row)
				_on_press(row, func() -> void: pick(n))
		elif r.name == ITEM_CLASS:
			var slot := TwoDtBuilder.find_path(root, [ID_ITEMS, r.id])
			if slot != null:
				var n := _slots.size()
				_slots.append(slot)
				_on_press(slot, func() -> void:
					if _shown.has(n):
						story_wanted.emit(_shown[n]))
				var fx := TwoDtBuilder.child(slot, ID_EFFECT)
				if fx != null:
					fx.hide()
	_desc = _page(TwoDtBuilder.find_path(root, [ID_DESC_HOST, ID_DESC]))
	var close := TwoDtBuilder.child(root, ID_CLOSE) as BaseButton
	if close != null:
		close.pressed.connect(hide)
	show_book({})
	return true

## A click anywhere on `host`: its records let the mouse through to it.
static func _on_press(host: Control, what: Callable) -> void:
	host.mouse_filter = Control.MOUSE_FILTER_STOP
	for c in host.find_children("*", "Control", true, false):
		(c as Control).mouse_filter = Control.MOUSE_FILTER_IGNORE
	host.gui_input.connect(func(e: InputEvent) -> void:
		if e is InputEventMouseButton and e.pressed and e.button_index == MOUSE_BUTTON_LEFT:
			host.accept_event()
			what.call())

func show_book(filed: Dictionary) -> void:
	_filed = filed
	for i in _theme_rows.size():
		var text := TwoDtBuilder.child(_theme_rows[i], ID_THEME_TEXT)
		if text != null:
			_twodt.set_text(text, _say(book.themes[i]["name"]) if i < book.themes.size() else "")
	pick(picked)

func pick(n: int) -> void:
	if n >= book.themes.size():
		return
	picked = n
	for i in _theme_rows.size():
		_bar(_theme_rows[i], i == n)
	if _desc != null:
		_desc.text = _say(book.themes[n]["desc"]) if n >= 0 else ""
	_shown.clear()
	var list := book.of_theme(book.themes[n]["id"]) if n >= 0 else {}
	for i in _slots.size():
		var t: Dictionary = list.get(i + 1, {})
		var have := not t.is_empty() and CollectionBook.filed(_filed, t["theme"], i + 1)
		if have:
			_shown[i] = t
		_picture(TwoDtBuilder.child(_slots[i], ID_PICTURE), String(t["picture"]) if have else EMPTY)

## A picked row's bar over its plain one.
func _bar(row: Control, on: bool) -> void:
	var bar := row.get_node_or_null("Picked") as Control
	if bar == null and on:
		bar = Control.new()
		bar.name = "Picked"
		bar.size = row.size
		bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
		_builder._add_row_bar_from(bar, BAR_PICKED, row.size)
		for c in bar.find_children("*", "Control", true, false):
			(c as Control).mouse_filter = Control.MOUSE_FILTER_IGNORE
		row.add_child(bar)
		var text := TwoDtBuilder.child(row, ID_THEME_TEXT)
		if text != null:
			row.move_child(bar, text.get_index())
	if bar != null:
		bar.visible = on

## The records of type 6, a multi-line edit nobody types in (CNIFEdit), in
## `host`'s place.
func _page(host: Control) -> TextEdit:
	if host == null:
		return null
	var text := TextEdit.new()
	text.name = "Page"
	text.position = host.position
	text.size = host.size
	text.editable = false
	text.wrap_mode = TextEdit.LINE_WRAPPING_BOUNDARY
	OriginalScroll.hide_bars(text)
	for style in ["normal", "focus", "read_only"]:
		text.add_theme_stylebox_override(style, StyleBoxEmpty.new())
	CifEdit.style_text_edit(text, Color.WHITE)
	if _builder.font_at(0) != null:
		text.add_theme_font_override("font", _builder.font_at(0))
	text.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	host.get_parent().add_child(text)
	host.hide()
	return text

## A record's own picture, whatever node the reader made for it.
func _picture(node: Control, path: String) -> void:
	if node == null:
		return
	var art := node.get_node_or_null("Art") as TextureRect
	if art == null:
		art = TextureRect.new()
		art.name = "Art"
		art.set_anchors_preset(Control.PRESET_FULL_RECT)
		art.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		art.mouse_filter = Control.MOUSE_FILTER_IGNORE
		node.add_child(art)
		node.move_child(art, 0)
	art.texture = _builder.load_texture(path)

## A talisman filed just now: its theme opens and its slot shines.
func reveal(theme: int, slot: int) -> void:
	for i in book.themes.size():
		if book.themes[i]["id"] == theme:
			pick(i)
	if slot < 1 or slot > _slots.size():
		return
	if _effect == null:
		_effect = TextureRect.new()
		_effect.name = "Reveal"
		_effect.texture = AtlasTexture.new()
		(_effect.texture as AtlasTexture).atlas = _builder.load_texture(EFFECT)
		_effect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		_effect.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(_effect)
	var host := TwoDtBuilder.child(_slots[slot - 1], ID_EFFECT)
	_effect.global_position = host.global_position if host != null else _slots[slot - 1].global_position
	_effect.size = EFFECT_FRAME
	_effect_time = 0.0
	_step_effect()
	set_process(true)

func _process(delta: float) -> void:
	if _effect_time < 0.0:
		set_process(false)
		return
	_effect_time += delta
	_step_effect()

func _step_effect() -> void:
	var frame := int(_effect_time / EFFECT_SECONDS)
	_effect.visible = frame < EFFECT_FRAMES
	if not _effect.visible:
		_effect_time = -1.0
		return
	(_effect.texture as AtlasTexture).region = Rect2(Vector2(frame * EFFECT_FRAME.x, 0), EFFECT_FRAME)

## "Do you want to register talisman into your collection?" (READ
## c:0x588e80's pair and c:0x589020: Confirm hides it and uses the item).
func build_question(builder: UiBuilder, talisman: Dictionary) -> bool:
	if _frame(builder, FILE_ASK, "UIIT_STT_CONFIRM_BOX") == null:
		return false
	name = "CollectionQuestion"
	_picture(TwoDtBuilder.child(root, 267), talisman["picture"])
	_twodt.set_text(TwoDtBuilder.child(root, 270), _say("SN_" + String(talisman["code"])))
	var text := TwoDtBuilder.child(root, 271)
	if text != null:
		_twodt.set_text(text, builder.resolve_text("UIIT_MSG_COLLECTION_WINDOW_RECORD_CONFIRM")).autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	var yes := TwoDtBuilder.child(root, 268) as BaseButton
	var no := TwoDtBuilder.child(root, 269) as BaseButton
	if yes == null or no == null:
		return false
	yes.pressed.connect(func() -> void:
		hide()
		agreed.emit())
	no.pressed.connect(hide)
	return true

func build_story(builder: UiBuilder, talisman: Dictionary) -> bool:
	if _frame(builder, FILE_STORY, "UIIT_PAG_COLLECTION_SCENARIO_BOOK") == null:
		return false
	name = "CollectionStory"
	_picture(TwoDtBuilder.child(root, 28), talisman["picture"])
	_twodt.set_text(TwoDtBuilder.child(root, 27), _say("SN_" + String(talisman["code"])))
	var story := _page(TwoDtBuilder.child(root, 14))
	if story == null:
		return false
	story.text = _say(talisman["story"])
	var close := TwoDtBuilder.child(root, 6) as BaseButton
	if close != null:
		close.pressed.connect(hide)
	return true
