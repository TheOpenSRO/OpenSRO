extends RefCounted

## The chat's command list (CIFChatModeViewer, GDR_CHAT_MODE_VIEW_WND, ID 42;
## round 1168), opened by the button left of the chat line (ID 41, 0x7a9f10).
## READ:
## - `ifchatviewer.txt`'s section CreateChatMode; seven rows 16 apart, the
##   window 7 * 16 + 8 high with its two edges 4 above and below (0x7a9860),
##   4 right of and 4 above the chat's lower edge (0x7a9d60);
## - a click on a row writes its command into the chat line, with the selected
##   player's name after it, gives the line the keyboard and closes the list
##   (0x7aa380). The last row writes "$", a whisper's mark.

const UiBuilder = preload("res://scripts/ui/ui_builder.gd")
const UiLayoutParser = preload("res://scripts/ui/ui_layout_parser.gd")
const PickRows = preload("res://scripts/ui/hud/pick_rows.gd")

const SECTION := "CreateChatMode"
const PITCH := 16
## [the row's text, its words here without a table, the command's text, ours].
const ROWS := [
	["UIIT_STT_CHAT_FRIEND_INVITE", "Friend", "UIIT_STT_CHAT_COMMAND_FRIEND_INVITE1", "/invite"],
	["UIIT_STT_CHAT_GUILD_INVITE", "Guild", "UIIT_STT_CHAT_COMMAND_GUILD_INVITE1", "/join"],
	["UIIT_STT_CHAT_BLOCK", "Block", "UIIT_STT_CHAT_COMMAND_BLOCK", "/ban"],
	["UIIT_STT_CHAT_ADMISSION", "Unblock", "UIIT_STT_CHAT_COMMAND_ADMISSION", "/unban"],
	["UIIT_STT_CHAT_WHISPER_BLOCK", "Block Whisper", "UIIT_STT_CHAT_COMMAND_WHISPER_BLOCK", "/mute"],
	["UIIT_STT_CHAT_WHISPER_ADMISSION", "Unblock Whisper", "UIIT_STT_CHAT_COMMAND_WHISPER_ADMISSION", "/unmute"],
	["UIIT_STT_CHAT_COMMAND_WHISPER1", "/whisper", "", "$"],
]
## The words a player may type for a command the console knows, in the client's
## language (0x7aebb0.. compares them one by one).
const WORDS := {
	"/invite": ["UIIT_STT_CHAT_COMMAND_FRIEND_INVITE1", "UIIT_STT_CHAT_COMMAND_FRIEND_INVITE2", "UIIT_STT_CHAT_COMMAND_FRIEND_INVITE"],
	"/join": ["UIIT_STT_CHAT_COMMAND_GUILD_INVITE1", "UIIT_STT_CHAT_COMMAND_GUILD_INVITE2", "UIIT_STT_CHAT_COMMAND_GUILD_INVITE"],
	"/ban": ["UIIT_STT_CHAT_COMMAND_BLOCK"],
	"/unban": ["UIIT_STT_CHAT_COMMAND_ADMISSION"],
	"/mute": ["UIIT_STT_CHAT_COMMAND_WHISPER_BLOCK"],
	"/unmute": ["UIIT_STT_CHAT_COMMAND_WHISPER_ADMISSION"],
	# Rounds 1170 and 1171: the rest of c:0x7adf70.
	"/return": ["UIIT_STT_PREMIUM_COMMAND_RETURN_HIGH_SPEED"],
	"/reverse": ["UIIT_STT_PREMIUM_COMMAND_REVERSE_RETURN"],
	"/resurrection": ["UIIT_STT_PREMIUM_COMMAND_RESURRECTION_100%"],
	"/party": ["UIIT_STT_CHAT_COMMAND_PARTY_INVITE", "UIIT_STT_CHAT_COMMAND_PARTY_INVITE2"],
	"/kick": ["UIIT_STT_CHAT_COMMAND_PARTY_EXPEL"],
	"/leave": ["UIIT_STT_CHAT_COMMAND_PARTY_EXIT"],
	"/trade": ["UIIT_STT_CHAT_COMMAND_TRADE", "UIIT_STT_CHAT_COMMAND_TRADE2"],
	"/stall": ["UIIT_STT_CHAT_COMMAND_STREETSTORE"],
	"/reply": ["UIIT_STT_CHAT_COMMAND_REPLY1", "UIIT_STT_CHAT_COMMAND_REPLY2", "UIIT_STT_CHAT_COMMAND_REPLY3", "UIIT_STT_CHAT_COMMAND_REPLY4"],
	"/attack": ["UIIT_KEY_COS_ATTACK"],
	"/charm": ["UIIT_KEY_COS_CHARM"],
	"/unsummon": ["UIIT_KEY_COS_RETURN"],
	"/board": ["UIIT_KEY_COS_RIDING"],
	"/dismount": ["UIIT_KEY_COS_DISMOUNT"],
	"/vanish": ["UIIT_KEY_COS_LEAVEOUT"],
	"/follow": ["UIIT_KEY_COS_FOLLOW"],
	"/offensive": ["UIIT_KEY_COS_AGGRESSIVE"],
	"/defensive": ["UIIT_KEY_COS_DEFENSIVE"],
	"/w": ["UIIT_STT_CHAT_COMMAND_WHISPER1", "UIIT_STT_CHAT_COMMAND_WHISPER2", "UIIT_STT_CHAT_COMMAND_WHISPER3"],
}

signal command_picked(text: String)

var _box: Control
var _text: Callable

## Fills the chat's own control `box`; `text` is HudChat._text.
func build(builder: UiBuilder, box: Control, layout: UiLayoutParser.LayoutDef, font: Font, font_size: int, text: Callable) -> void:
	_box = box
	_text = text
	box.visible = false
	box.mouse_filter = Control.MOUSE_FILTER_STOP
	# get_section answers with the first section when there is none so named.
	var section := layout.get_section(SECTION)
	if section == null or section.name != SECTION:
		return
	var body := builder.build_section(layout, SECTION)
	box.add_child(body)
	var width := box.size.x
	var height := float(ROWS.size() * PITCH + 8)
	for spot in [["GDR_CHAT_MODE_BG_MID", 0.0, height], ["GDR_CHAT_MODE_BG_MID_2", 0.0, height],
			["GDR_CHAT_MODE_BG_UP", -4.0, 4.0], ["GDR_CHAT_MODE_BG_DOWN", height, 4.0]]:
		var piece := body.get_node_or_null(spot[0]) as Control
		if piece != null:
			_lay(piece, Rect2(0, spot[1], width, spot[2]))
			piece.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_lay(box, Rect2(box.position, Vector2(width, height)))
	var list := body.get_node_or_null("GDR_LIST_CHAT_MODE") as Control
	if list == null:
		return
	_lay(list, Rect2(list.position, Vector2(width, ROWS.size() * PITCH)))
	var rows := PickRows.new()
	rows.name = "Commands"
	rows.font = font
	rows.font_size = font_size
	rows.rows = ROWS.size()
	rows.pitch = PITCH
	for row in ROWS:
		rows.entries.append(String(text.call(row[0], row[1])))
	rows.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
	list.add_child(rows)
	rows.row_pressed.connect(func(i: int) -> void:
		box.visible = false
		command_picked.emit(command_text(i)))

static func _lay(c: Control, r: Rect2) -> void:
	c.custom_minimum_size = r.size
	c.set_meta(UiBuilder.AUTHORED_RECT_META, r)
	c.position = r.position
	c.size = r.size

func command_text(row: int) -> String:
	var key: String = ROWS[row][2]
	return String(ROWS[row][3]) if key == "" else String(_text.call(key, ROWS[row][3])) + " "

func toggle() -> void:
	if _box != null:
		_box.visible = not _box.visible
		# INFERRED: a window shown comes to the front; the chat's lists would
		# otherwise take its clicks.
		_box.move_to_front()

func shown() -> bool:
	return _box != null and _box.visible

## 0x7a9d60: over the chat's lower edge.
func place(edge: Vector2) -> void:
	if _box != null:
		_lay(_box, Rect2(edge + Vector2(4, -4 - _box.size.y), _box.size))

## A typed command with the client's own word for it replaced by the console's.
static func canonical(line: String, text: Callable) -> String:
	for ours: String in WORDS:
		for key: String in WORDS[ours]:
			var word := String(text.call(key, ours))
			if word != "" and (line == word or line.begins_with(word + " ")):
				return ours + line.substr(word.length())
	return line
