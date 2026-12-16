extends PartyMatchBox
class_name HudCosBox

## The COS windows' two CIFMessageBox dialogs (round 795; client_ui.md 1e and
## 3). Both are built from `resinfo\ifmessagebox.txt` in the shell the party
## dialogs share (PartyMatchBox: the `msgbox2_window_` frame and the title
## static at (10, 11), the width less 21 wide, 12 high), with the file's
## "Create" background tile (GDR_MSGBOX_BG at 16,40) sized to (w - 32, h - 56)
## by CIFMessageBox's resize (0x63b420), as PartyMatchConfirm builds it.
## READ from sro_client.exe unless a line says otherwise.
##
## **The naming box** (CIFCOSInfo 0x7a4350(1000): 0x643c20(4) -- mode 4,
## section MsgBoxInsertMsg -- then purpose 6, UI_SILKMALL 0x641f40 case 6 at
## 0x642ace): the title UIIT_STT_INPUT_BOX (set for every purpose, 0x641f94);
## the box 306x151 (`push 0x97; push 0x132`); the static +0x8f4 at (16, 49),
## 275x11, centred, colour 0xffefdaa4, text UIIT_STT_COSPET_MAKENAME; control
## 11 (the edit's frame) at (12, 71) 281x25; control 12 (its backing tile) at
## (16, 75) 273x17; the edit +0x8f8 limited to 12 characters (0x634f80(0xc)),
## emptied, at (24, 78) 245x16, style 2 (0x635150(2), OPEN: what bit 2 does
## in CIFEdit's WM_CHAR was not read) and focused; OK +0x800 at (72, 114) and
## Cancel +0x804 at (160, 114). That +0x8f4 is GDR_MB_INSERT_MSG_TITLE (10),
## +0x8f8 GDR_MB_INSERT_MSG_EDIT (15) and +0x800 / +0x804 the section's OK
## (205) / Cancel (206) is INFERRED from the section's controls (the purpose
## code addresses them by member, not by ID).
##
## **The transport's terminate question** (FUN_007a0980 case 5 for kind 1:
## the request queue 0x77f0a0 with type 0xd, UI_SILKMALL 0x644c90 case 0xd,
## asm 0x64671f..0x6468cf): the MsgBoxINIF box, title UIIT_STT_AGREEMENT_BOX,
## 388x144 (`push 0x90; push 0x184`); +0x840 and +0x844 moved 40 to the right
## and given UIIT_MSG_COS_CLEAN_CONFIRM1 / _CONFIRM2; +0x800 and +0x804 moved
## 40 to the right; +0x808 hidden. +0x840 / +0x844 as MESSAGE1 / MESSAGE2 and
## +0x800 / +0x804 / +0x808 as OK / CANCEL / CERTIFY is INFERRED, as
## PartyInvitePopup takes them.
##
## Without the archive's text table a key shows as itself (OURS: no English
## is invented for these rows).
##
## **Round 937: every box here drags by its top band** (add_drag_strip at
## the end of each builder; PartyMatchBox has the strip's READ). READ: each
## is made with CIFMessageBox's class (`push 0xee95a0` before gwnd
## 0xba20b0), so each carries the CIFDragableArea its Create (c:0x63e380)
## adds: the naming box at c:0x7a43a4 (in 0x7a4350), the stall boxes at
## c:0x6ba880 (0x6ba7d0), Add friend at c:0x5a719c (0x5a7160), Add block at
## c:0x58561e / c:0x585641 (0x5855e0), the guild name at c:0x6f77dd
## (CIF_NPCTalk 0x6f77c0), the grant name at c:0x5b6563 / c:0x5b66ce
## (0x5b63e0); the terminate question through the request queue 0x77f0a0,
## which calls CMessageBoxManager 0x6ec5d0 (`push 0xee95a0` at c:0x6ec6dc).
## Every edit and button sits at y 66 or lower, under the 34-high band.

const LAYOUT := "resinfo\\ifmessagebox.txt"

const NAME_SIZE := Vector2(306, 151)
const NAME_MAX := 12
const NAME_TITLE_RECT := Rect2(16, 49, 275, 11)
const NAME_TITLE_COLOUR := Color8(0xef, 0xda, 0xa4)
const NAME_FRAME_RECT := Rect2(12, 71, 281, 25)
const NAME_BG_RECT := Rect2(16, 75, 273, 17)
const NAME_EDIT_RECT := Rect2(24, 78, 245, 16)
const NAME_OK_AT := Vector2(72, 114)
const NAME_CANCEL_AT := Vector2(160, 114)

## Round 814: the guild's grant-name box -- the same MsgBoxInsertMsg box,
## purpose 3 of UI_SILKMALL 0x641f40 (asm 0x642555..0x642748, READ), which
## CNIFGuildWnd's fourth command button (47 -> 40, the dispatcher 0x5b63e0's
## index 3) opens: 360x170; the static +0x8f4 at (67, 57), 225x14, the
## formatted UIIT_MSG_GUILD_NAME_GRANT_INPUT (0xd9bd30) with the member's
## name; control 11 at (51, 78) 260x28; control 12 at (55, 82) 252x20; the
## edit +0x8f8 limited to 12 (0x634f80(0xc)), emptied, at (58, 82) 243x20,
## style 2; OK +0x800 at (95, 124), Cancel +0x804 at (183, 124). The
## static's colour is not set on this path (OURS: the naming box's).
const GRANT_SIZE := Vector2(360, 170)
const GRANT_TITLE_RECT := Rect2(67, 57, 225, 14)
const GRANT_FRAME_RECT := Rect2(51, 78, 260, 28)
const GRANT_BG_RECT := Rect2(55, 82, 252, 20)
const GRANT_EDIT_RECT := Rect2(58, 82, 243, 20)
const GRANT_OK_AT := Vector2(95, 124)
const GRANT_CANCEL_AT := Vector2(183, 124)

## Round 834: the friend pane's Add friend box -- the same MsgBoxInsertMsg
## box (CNIFFriendWnd 0x5a7160: id 0x51, 0x132 x 0x97, 0x643c20(4)), purpose
## 4 of UI_SILKMALL 0x641f40 (asm 0x64274d..0x64290f, READ): the static
## +0x8f4 at (1, 49), 305x12, centred, colour 0xffefdaa4, text
## UIIT_MSG_FRIEND_IDINPUT; control 11 at (12, 71) 281x25; control 12 at
## (16, 75) 273x17; the edit +0x8f8 emptied, at (19, 73) 266x20, style 2,
## focused, with no length set (the server takes 1..32); OK +0x800 at
## (72, 114), Cancel +0x804 at (160, 114). 0x5a7160 then puts its string
## argument in the edit (0x63c8a0): the selected player's name.
const FRIEND_TITLE_RECT := Rect2(1, 49, 305, 12)
const FRIEND_EDIT_RECT := Rect2(19, 73, 266, 20)

## Round 839: the stall's two MsgBoxInsertMsg boxes (CIFMessageBox mode 4, ID
## 1000, built by c:0x6ba7d0 and filled by UI_SILKMALL 0x641f40 purposes 0
## and 1; READ, docs/protocol/stall.md): title UIIT_STT_INPUT_BOX, centred;
## the title box 280x144 -- the prompt UIIT_STT_INSERT_STALL_NAME at (27, 47)
## 225x14, control 11 at (11, 68) 257x25, 12 at (15, 72) 249x17, the edit at
## (18, 70) 243x20 taking 40 characters, OK (55, 104), Cancel (143, 104) --
## and the greeting box 420x144 -- UIIT_STT_INSERT_OWNER_MESSAGE at (0, 48)
## 420x12, 11 at (9, 66) 400x28, 12 at (13, 70) 392x20, the edit at (16, 68)
## 386x20 taking 64, OK (128, 104), Cancel (216, 104). The prompts' colour is
## not set on this path (OURS: the naming box's).
const STALL_TITLE_SIZE := Vector2(280, 144)
const STALL_TITLE_PROMPT_RECT := Rect2(27, 47, 225, 14)
const STALL_TITLE_FRAME_RECT := Rect2(11, 68, 257, 25)
const STALL_TITLE_BG_RECT := Rect2(15, 72, 249, 17)
const STALL_TITLE_EDIT_RECT := Rect2(18, 70, 243, 20)
const STALL_TITLE_OK_AT := Vector2(55, 104)
const STALL_TITLE_CANCEL_AT := Vector2(143, 104)
const STALL_TITLE_MAX := 40
const STALL_GREETING_SIZE := Vector2(420, 144)
const STALL_GREETING_PROMPT_RECT := Rect2(0, 48, 420, 12)
const STALL_GREETING_FRAME_RECT := Rect2(9, 66, 400, 28)
const STALL_GREETING_BG_RECT := Rect2(13, 70, 392, 20)
const STALL_GREETING_EDIT_RECT := Rect2(16, 68, 386, 20)
const STALL_GREETING_OK_AT := Vector2(128, 104)
const STALL_GREETING_CANCEL_AT := Vector2(216, 104)
const STALL_GREETING_MAX := 64

## Round 848: the guild founding's name box -- the same MsgBoxInsertMsg box,
## purpose 2 of UI_SILKMALL 0x641f40 (asm 0x642443..0x642550, then the
## shared tail 0x6421a4; READ). The guild manager's talk line 0x12
## (UIIT_CTL_GUILD_CREATE: the click's jump table 0x703c6c / 0x703d2c sends
## item 0x12 to 0x702af5) calls CIF_NPCTalk 0x6f77c0(2), which destroys the
## talk box's last box (+0x7b8, 0x6f73d0), creates this one as the talk
## box's child at 0x118 x 0x90 (280 x 144) with ID 0x64, mode 4
## (0x643c20(4)), purpose 2, shows it and centres it on the screen
## (0x798b70). The static +0x8f4 at (0x1b, 0x2f), 0xe1 x 0xe, the text
## UIIT_MSG_GUILD_NAME_INPUT (0xd9bd70), its colour not set on this path (so
## the record's own); control 11 at (0xb, 0x44) 0x104 x 0x1c; control 12 at
## (0xf, 0x48) 0xfc x 0x14; the edit +0x8f8 limited to 12 (0x634f80(0xc)),
## emptied, at (0x12, 0x46) 0xf3 x 0x14, style 2; OK +0x800 at (0x37, 0x68),
## Cancel +0x804 at (0x8f, 0x68). OPEN: whether the box gives the edit the
## keyboard (neither purpose 2 nor 0x6f77c0 is seen to; this client does, as
## round 521's prompt did).
const GUILD_NAME_SIZE := Vector2(0x118, 0x90)
const GUILD_NAME_PROMPT_RECT := Rect2(0x1b, 0x2f, 0xe1, 0xe)
const GUILD_NAME_FRAME_RECT := Rect2(0xb, 0x44, 0x104, 0x1c)
const GUILD_NAME_BG_RECT := Rect2(0xf, 0x48, 0xfc, 0x14)
const GUILD_NAME_EDIT_RECT := Rect2(0x12, 0x46, 0xf3, 0x14)
const GUILD_NAME_OK_AT := Vector2(0x37, 0x68)
const GUILD_NAME_CANCEL_AT := Vector2(0x8f, 0x68)

const CLEAN_SIZE := Vector2(388, 144)
const CLEAN_SHIFT := 40.0

## OK on the box: the edit's text for the naming box, "" for the question.
signal accepted(text: String)
signal cancelled

var edit: LineEdit

## Builds the naming box. False without the layout.
func build_name_input(builder: UiBuilder) -> bool:
	name = "COSNameInput"
	if not build_shell(builder, NAME_SIZE, "UIIT_STT_INPUT_BOX", "UIIT_STT_INPUT_BOX", LAYOUT, "MsgBoxInsertMsg"):
		return false
	_add_background(builder, NAME_SIZE)
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		_place(title, NAME_TITLE_RECT)
		var l := builder.set_static_text(title, text("UIIT_STT_COSPET_MAKENAME", "UIIT_STT_COSPET_MAKENAME"))
		if l != null:
			l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			l.add_theme_color_override("font_color", NAME_TITLE_COLOUR)
	_rebuild(builder, "MsgBoxInsertMsg", "GDR_MB_INSERT_MSG_EDIT_FRAME", NAME_FRAME_RECT)
	_place(node("GDR_MB_INSERT_MSG_EDIT_BG"), NAME_BG_RECT)
	edit = node("GDR_MB_INSERT_MSG_EDIT") as LineEdit
	if edit != null:
		_place(edit, NAME_EDIT_RECT)
		edit.max_length = NAME_MAX
		edit.text = ""
		edit.text_submitted.connect(func(_t: String) -> void: press_ok())
		edit.call_deferred("grab_focus")
	_wire(node("GDR_MB_INSERT_MSG_BTN_OK"), NAME_OK_AT, press_ok)
	_wire(node("GDR_MB_INSERT_MSG_BTN_CANC"), NAME_CANCEL_AT, press_cancel)
	add_drag_strip()
	return true

## Round 838 (OURS): the Name Change Scroll's box at character select -- the
## naming box with retail's own rename line (textuisystem
## UIIT_MSG_ITEM_CHANGE_NAME, "Enter the new name of your character.": retail
## has a rename item of its own, whose window was not read) over the edit.
## False without the layout.
func build_rename_input(builder: UiBuilder) -> bool:
	if not build_name_input(builder):
		return false
	name = "RenameInput"
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		var l := builder.set_static_text(title, text("UIIT_MSG_ITEM_CHANGE_NAME", "Enter the new name of your character."))
		if l != null:
			l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			l.add_theme_color_override("font_color", NAME_TITLE_COLOUR)
	return true

## Round 838 (OURS): the Custom Title Scroll's box -- "2-A window will open
## where you can enter your custom title" (the scroll's description; the
## private server's window was not seen): the naming box with our own line
## over the edit, the edit taking TitleNet.CUSTOM_MAX characters. False
## without the layout.
const CUSTOM_TITLE_LINE := "Enter your custom title."

func build_custom_title_input(builder: UiBuilder) -> bool:
	if not build_name_input(builder):
		return false
	name = "CustomTitleInput"
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		var l := builder.set_static_text(title, CUSTOM_TITLE_LINE)
		if l != null:
			l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			l.add_theme_color_override("font_color", NAME_TITLE_COLOUR)
	if edit != null:
		edit.max_length = TitleNet.CUSTOM_MAX
	return true

## Builds the Add friend box, its edit holding `prefill`. False without the
## layout.
func build_friend_add_input(builder: UiBuilder, prefill: String) -> bool:
	name = "FriendAddInput"
	if not build_shell(builder, NAME_SIZE, "UIIT_STT_INPUT_BOX", "UIIT_STT_INPUT_BOX", LAYOUT, "MsgBoxInsertMsg"):
		return false
	_add_background(builder, NAME_SIZE)
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		_place(title, FRIEND_TITLE_RECT)
		var l := builder.set_static_text(title, text("UIIT_MSG_FRIEND_IDINPUT", "UIIT_MSG_FRIEND_IDINPUT"))
		if l != null:
			l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			l.add_theme_color_override("font_color", NAME_TITLE_COLOUR)
	_rebuild(builder, "MsgBoxInsertMsg", "GDR_MB_INSERT_MSG_EDIT_FRAME", NAME_FRAME_RECT)
	_place(node("GDR_MB_INSERT_MSG_EDIT_BG"), NAME_BG_RECT)
	edit = node("GDR_MB_INSERT_MSG_EDIT") as LineEdit
	if edit != null:
		_place(edit, FRIEND_EDIT_RECT)
		edit.max_length = 0
		edit.text = prefill
		edit.text_submitted.connect(func(_t: String) -> void: press_ok())
		edit.call_deferred("grab_focus")
	_wire(node("GDR_MB_INSERT_MSG_BTN_OK"), NAME_OK_AT, press_ok)
	_wire(node("GDR_MB_INSERT_MSG_BTN_CANC"), NAME_CANCEL_AT, press_cancel)
	add_drag_strip()
	return true

## Round 895: the block pane's Add Block box (c:0x5855e0: style 4, purpose
## 7): "Input window", UIIT_STT_BLOCKMAN_ENTRY_WND over an empty edit of 13
## characters (c:0x634f80(0xd)). False without the layout.
const BLOCK_NAME_MAX := 13

func build_block_add_input(builder: UiBuilder) -> bool:
	if not build_friend_add_input(builder, ""):
		return false
	name = "BlockAddInput"
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		var l := builder.set_static_text(title, text("UIIT_STT_BLOCKMAN_ENTRY_WND", "UIIT_STT_BLOCKMAN_ENTRY_WND"))
		if l != null:
			l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			l.add_theme_color_override("font_color", NAME_TITLE_COLOUR)
	if edit != null:
		edit.max_length = BLOCK_NAME_MAX
	return true

## Round 839: the stall's title box (purpose 0) or greeting box (purpose 1),
## its edit holding `prefill`. False without the layout.
func build_stall_input(builder: UiBuilder, greeting: bool, prefill: String) -> bool:
	name = "StallGreetingInput" if greeting else "StallTitleInput"
	var box_size := STALL_GREETING_SIZE if greeting else STALL_TITLE_SIZE
	if not build_shell(builder, box_size, "UIIT_STT_INPUT_BOX", "UIIT_STT_INPUT_BOX", LAYOUT, "MsgBoxInsertMsg"):
		return false
	_add_background(builder, box_size)
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		_place(title, STALL_GREETING_PROMPT_RECT if greeting else STALL_TITLE_PROMPT_RECT)
		var key := "UIIT_STT_INSERT_OWNER_MESSAGE" if greeting else "UIIT_STT_INSERT_STALL_NAME"
		var l := builder.set_static_text(title, text(key, key))
		if l != null:
			l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			l.add_theme_color_override("font_color", NAME_TITLE_COLOUR)
	_rebuild(builder, "MsgBoxInsertMsg", "GDR_MB_INSERT_MSG_EDIT_FRAME", STALL_GREETING_FRAME_RECT if greeting else STALL_TITLE_FRAME_RECT)
	_place(node("GDR_MB_INSERT_MSG_EDIT_BG"), STALL_GREETING_BG_RECT if greeting else STALL_TITLE_BG_RECT)
	edit = node("GDR_MB_INSERT_MSG_EDIT") as LineEdit
	if edit != null:
		_place(edit, STALL_GREETING_EDIT_RECT if greeting else STALL_TITLE_EDIT_RECT)
		edit.max_length = STALL_GREETING_MAX if greeting else STALL_TITLE_MAX
		edit.text = prefill
		edit.caret_column = prefill.length()
		edit.text_submitted.connect(func(_t: String) -> void: press_ok())
		edit.call_deferred("grab_focus")
	_wire(node("GDR_MB_INSERT_MSG_BTN_OK"), STALL_GREETING_OK_AT if greeting else STALL_TITLE_OK_AT, press_ok)
	_wire(node("GDR_MB_INSERT_MSG_BTN_CANC"), STALL_GREETING_CANCEL_AT if greeting else STALL_TITLE_CANCEL_AT, press_cancel)
	add_drag_strip()
	return true

## Builds the guild's grant-name box for `member` (round 814). False without
## the layout. The title's key is formatted with the name when the archive's
## text has one %s (else the key's text alone).
func build_grant_name_input(builder: UiBuilder, member: String) -> bool:
	name = "GuildGrantNameInput"
	if not build_shell(builder, GRANT_SIZE, "UIIT_STT_INPUT_BOX", "UIIT_STT_INPUT_BOX", LAYOUT, "MsgBoxInsertMsg"):
		return false
	_add_background(builder, GRANT_SIZE)
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		_place(title, GRANT_TITLE_RECT)
		var fmt := text("UIIT_MSG_GUILD_NAME_GRANT_INPUT", "UIIT_MSG_GUILD_NAME_GRANT_INPUT")
		var shown := fmt % member if fmt.count("%s") == 1 and fmt.count("%") == 1 else fmt
		var l := builder.set_static_text(title, shown)
		if l != null:
			l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			l.add_theme_color_override("font_color", NAME_TITLE_COLOUR)
	_rebuild(builder, "MsgBoxInsertMsg", "GDR_MB_INSERT_MSG_EDIT_FRAME", GRANT_FRAME_RECT)
	_place(node("GDR_MB_INSERT_MSG_EDIT_BG"), GRANT_BG_RECT)
	edit = node("GDR_MB_INSERT_MSG_EDIT") as LineEdit
	if edit != null:
		_place(edit, GRANT_EDIT_RECT)
		edit.max_length = NAME_MAX
		edit.text = ""
		edit.text_submitted.connect(func(_t: String) -> void: press_ok())
		edit.call_deferred("grab_focus")
	_wire(node("GDR_MB_INSERT_MSG_BTN_OK"), GRANT_OK_AT, press_ok)
	_wire(node("GDR_MB_INSERT_MSG_BTN_CANC"), GRANT_CANCEL_AT, press_cancel)
	add_drag_strip()
	return true

## Builds the guild founding's name box (round 848). False without the layout.
func build_guild_name_input(builder: UiBuilder) -> bool:
	name = "GuildNamePrompt"
	if not build_shell(builder, GUILD_NAME_SIZE, "UIIT_STT_INPUT_BOX", "UIIT_STT_INPUT_BOX", LAYOUT, "MsgBoxInsertMsg"):
		return false
	_add_background(builder, GUILD_NAME_SIZE)
	var title := node("GDR_MB_INSERT_MSG_TITLE")
	if title != null:
		_place(title, GUILD_NAME_PROMPT_RECT)
		builder.set_static_text(title, text("UIIT_MSG_GUILD_NAME_INPUT", "UIIT_MSG_GUILD_NAME_INPUT"))
	_rebuild(builder, "MsgBoxInsertMsg", "GDR_MB_INSERT_MSG_EDIT_FRAME", GUILD_NAME_FRAME_RECT)
	_place(node("GDR_MB_INSERT_MSG_EDIT_BG"), GUILD_NAME_BG_RECT)
	edit = node("GDR_MB_INSERT_MSG_EDIT") as LineEdit
	if edit != null:
		_place(edit, GUILD_NAME_EDIT_RECT)
		edit.max_length = NAME_MAX
		edit.text = ""
		edit.text_submitted.connect(func(_t: String) -> void: press_ok())
		edit.call_deferred("grab_focus")
	_wire(node("GDR_MB_INSERT_MSG_BTN_OK"), GUILD_NAME_OK_AT, press_ok)
	_wire(node("GDR_MB_INSERT_MSG_BTN_CANC"), GUILD_NAME_CANCEL_AT, press_cancel)
	add_drag_strip()
	return true

## Builds the transport's terminate question. False without the layout.
func build_clean_confirm(builder: UiBuilder) -> bool:
	name = "COSCleanConfirm"
	if not build_shell(builder, CLEAN_SIZE, "UIIT_STT_AGREEMENT_BOX", "UIIT_STT_AGREEMENT_BOX", LAYOUT, "MsgBoxINIF"):
		return false
	_add_background(builder, CLEAN_SIZE)
	for spec in [["GDR_MBIN_STATIC_MESSAGE1", "UIIT_MSG_COS_CLEAN_CONFIRM1"],
			["GDR_MBIN_STATIC_MESSAGE2", "UIIT_MSG_COS_CLEAN_CONFIRM2"]]:
		var n := node(spec[0])
		if n != null:
			_shift(n)
			builder.set_static_text(n, text(spec[1], spec[1]))
	var ok := node("GDR_MBIN_BTN_OK")
	var cancel := node("GDR_MBIN_BTN_CANCEL")
	for b in [ok, cancel]:
		if b != null:
			_shift(b)
	if ok is BaseButton:
		(ok as BaseButton).pressed.connect(press_ok)
	if cancel is BaseButton:
		(cancel as BaseButton).pressed.connect(press_cancel)
	var certify := node("GDR_MBIN_BTN_CERTIFY")
	if certify != null:
		certify.visible = false
	add_drag_strip()
	return true

## The edit's text as typed.
func typed() -> String:
	return edit.text if edit != null else ""

func press_ok() -> void:
	accepted.emit(typed())
	close()

func press_cancel() -> void:
	cancelled.emit()
	close()

## The file's "Create" (GDR_MSGBOX_BG), behind the section, sized by 0x63b420.
func _add_background(builder: UiBuilder, box: Vector2) -> void:
	var layout: UiLayoutParser.LayoutDef = builder.load_layout(LAYOUT)
	if layout == null or not layout.sections.has("Create"):
		return
	var base := builder.build_section(layout, "Create")
	if base == null:
		return
	add_child(base)
	move_child(base, root.get_index())
	var tile := base.get_node_or_null("GDR_MSGBOX_BG") as Control
	if tile != null:
		var r := Rect2(tile.position, Vector2(box.x - 32, box.y - 56))
		tile.set_meta(UiBuilder.AUTHORED_RECT_META, r)
		tile.custom_minimum_size = Vector2.ZERO
		tile.size = r.size
	UiBuilder.settle_authored_rects(base)

## An 8-slice frame resized in code is laid out again at its new size (its
## pieces are placed when it is built), in the same place among its siblings.
func _rebuild(builder: UiBuilder, section: String, control_name: String, r: Rect2) -> void:
	var old := node(control_name)
	var layout: UiLayoutParser.LayoutDef = builder.load_layout(LAYOUT)
	var sec := layout.get_section(section) if layout != null else null
	if old == null or sec == null or not sec.control_by_name.has(control_name):
		_place(old, r)
		return
	var def: UiLayoutParser.ControlDef = sec.control_by_name[control_name]
	var fresh := builder.build_control(def.with_rect(Rect2i(r)))
	if fresh == null:
		_place(old, r)
		return
	var parent := old.get_parent()
	var at := old.get_index()
	parent.remove_child(old)
	old.queue_free()
	parent.add_child(fresh)
	parent.move_child(fresh, at)

static func _place(n: Control, r: Rect2) -> void:
	if n == null:
		return
	n.set_meta(UiBuilder.AUTHORED_RECT_META, r)
	n.custom_minimum_size = Vector2.ZERO
	n.position = r.position
	n.size = r.size

func _shift(n: Control) -> void:
	var r: Rect2 = n.get_meta(UiBuilder.AUTHORED_RECT_META, Rect2(n.position, n.size))
	r.position.x += CLEAN_SHIFT
	_place(n, r)

static func _wire(n: Control, at: Vector2, handler: Callable) -> void:
	if n == null:
		return
	var r: Rect2 = n.get_meta(UiBuilder.AUTHORED_RECT_META, Rect2(n.position, n.size))
	_place(n, Rect2(at, r.size))
	if n is BaseButton:
		(n as BaseButton).pressed.connect(handler)
