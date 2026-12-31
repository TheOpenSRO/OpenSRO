extends HudWindow
class_name FortressNoticeWindow

## Round 1055: CNIFGuildIntroWnd, "About Guild" (res_ui\guild_intro.2dt), the
## words the fortress's tooltip shows on the world map. READ (Create
## c:0x5b9960, frame c:0x5b4aa0, answer c:0x5b7440): the tip (1214), the text
## (1215, 120 characters), its count (1216), Confirm (1228). Only the guild's
## master can write.

const TwoDtBuilder = preload("res://scripts/ui/twodt_builder.gd")
const FILE := "res_ui\\guild_intro.2dt"
const ID_TIP := 1214
const ID_EDIT := 1215
const ID_COUNT := 1216
const ID_OK := 1228
const MAX_LEN := 120

signal submitted(words: String)

var root: Control
var edit: TextEdit
var fortress := 0
var _twodt: TwoDtBuilder

func build_notice(builder: UiBuilder, id: int, words: String, master: bool) -> bool:
	_builder = builder
	var file := builder.load_2dt(FILE) if builder != null else null
	if file == null or file.records.is_empty():
		return false
	fortress = id
	_twodt = TwoDtBuilder.new(builder)
	root = _twodt.build(file, FILE)
	panel_root = root
	size = Vector2(file.root().rect.size)
	custom_minimum_size = size
	mouse_filter = Control.MOUSE_FILTER_STOP
	name = "FortressNotice"
	add_child(root)
	_add_title_bar(builder.resolve_text("UIIT_PAG_GUILD_INTRODUCE"))
	var tip := TwoDtBuilder.child(root, ID_TIP)
	if tip != null:
		# Record type 7, a text box: it wraps inside its 396 x 61.
		var words_label := _twodt.set_text(tip, builder.resolve_text("UIIT_STT_GUILD_INTRODUCE_TIP"))
		words_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		words_label.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	var host := TwoDtBuilder.child(root, ID_EDIT)
	if host == null:
		return false
	edit = TextEdit.new()
	edit.name = "NoticeText"
	edit.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	edit.wrap_mode = TextEdit.LINE_WRAPPING_BOUNDARY
	OriginalScroll.hide_bars(edit)
	for style in ["normal", "focus", "read_only"]:
		edit.add_theme_stylebox_override(style, StyleBoxEmpty.new())
	CifEdit.style_text_edit(edit, Color.WHITE, func(s: String) -> bool: return s.to_utf8_buffer().size() <= MAX_LEN)
	if builder.font_at(0) != null:
		edit.add_theme_font_override("font", builder.font_at(0))
	edit.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	edit.text = words
	edit.editable = master
	edit.text_changed.connect(_on_typed)
	host.add_child(edit)
	var ok := TwoDtBuilder.child(root, ID_OK) as BaseButton
	if ok != null:
		_twodt.set_text(ok, builder.resolve_text("UIIS_CTL_CONFIRM"))
		ok.disabled = not master
		ok.pressed.connect(func() -> void:
			submitted.emit(edit.text)
			hide())
	_count()
	return true

## The server counts bytes, so the limit here does too.
static func fitting(words: String) -> String:
	while words.to_utf8_buffer().size() > MAX_LEN:
		words = words.left(words.length() - 1)
	return words

func _on_typed() -> void:
	var fit := fitting(edit.text)
	if fit != edit.text:
		edit.text = fit
		edit.set_caret_line(edit.get_line_count() - 1)
		edit.set_caret_column(edit.get_line(edit.get_line_count() - 1).length())
	_count()

func _count() -> void:
	var n := TwoDtBuilder.child(root, ID_COUNT)
	if n != null:
		_twodt.set_text(n, GuildWindow.format_d(_builder.resolve_text("UIIT_STT_GUILD_INTRODUCE_LIMIT"),
			[edit.text.to_utf8_buffer().size(), MAX_LEN]))
