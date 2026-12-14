extends RefCounted
class_name CommunityBlock

## Round 895: the community view's block pane, CNIFBlockWnd -- cumunity_cut.2dt's
## pane 59 -- as sro_client.exe runs it. READ is the client (c: addresses);
## MEASURED is what the game shows.
##
## **Two lists** (sub-tabs 395 / 396, c:0x587830): the whisper block list,
## kept by the server (395, header "Block whisper (Stored on server)", count
## ": n / 20"), and the chat block list, kept on this computer (396, "Block
## all chat (Stored on PC)", count ": n"). The help mark 337 shows the tab's
## help line on hover (UIIT_STT_CHATING_SHUT_SAVE_SERVER_HELP / _PC_HELP,
## MEASURED as a hover hint). Ten rows (CNIFBlockSlot): the lamp 46, always
## off, and the name 400; a left press selects a row (c:0x587300), there is
## no double-click.
##
## **Add Block** (40, c:0x5855e0): the input box "Input window" with "Enter
## the character name you wish to block." and a 13-character edit (MEASURED
## title and line). OK with a name: the name check (c:0x8c3cb0) -- a refusal
## is UIO_MSG_ERROR_CHARACTER_WRONGSTRING on the system line -- then on the
## server tab 0x730D {1, name}; on the PC tab the name is added here ("Name
## already exists." for one already listed, else "Blocked message from
## [%s]."), and the list saved.
##
## **Remove Block** (41, c:0x585f90): with a row selected, "Delete [%s] from
## the block list?" under "Confirmation window" (MEASURED, Yes / No); Yes
## sends 0x730D {2, name} (server tab) or drops the name here (PC tab).
##
## **0xB30D** (c:0x89c3a0): every line goes to the system line (MEASURED):
## "Blocked whisper from [%s]." / "Removed whisper block from [%s]." with the
## list changed, "Name already exists." (1, MEASURED for the same name in
## another case: the server's match ignores case), "User does not exist." (2,
## MEASURED for a name no character has and for the player's own), "Cannot
## register any more users to block list." (3); 4 shows nothing.
##
## **The PC list's file**: the original keeps it in
## Setting\SRChattingBlockingList.dat; this client keeps it in its own
## settings (OURS), and drops a chat line whose sender is on it (c:0x5871d0,
## an exact, case-sensitive match; that the line is dropped is INFERRED).

const ID_PANE := 59
const TAB_SERVER := 395
const TAB_PC := 396
const HEADER := 336
const HELP := 337
const COUNT := 18
const SCROLL := 338
const BTN_ADD := 40
const BTN_REMOVE := 41
const ROW_CLASS := "CNIFBlockSlot"
const ROW_LAMP := 46
const ROW_NAME := 400
const SERVER_COUNT_FORMAT := ": %d / %d"
const PC_COUNT_FORMAT := ": %d"
const NAME_MAX := 13

const SETTINGS_SECTION := "chat_block"
const SETTINGS_KEY := "names"

## 0x730D {op, name}.
signal block_requested(op: int, name: String)
## A system line, already formatted.
signal system_line(text: String)

var window: GuildWindow
## +0x7dc, the server's list.
var server_names: Array = []
## +0x7ec, this computer's list.
var pc_names: Array = []
## +0x795: false the server tab, true the PC tab.
var pc_tab := false
## +0x7a0, the selected row's name ("" none).
var selected := ""
var _scroll: VScroll2dt
var _box: Control
## Whether the PC list is written to the settings (off in tests).
var persist := true

func _init(w: GuildWindow, load_pc: bool = true) -> void:
	window = w
	persist = load_pc
	if load_pc:
		pc_names = load_pc_list()
	var p := pane()
	if p == null:
		return
	var server_tab := TwoDtBuilder.child(p, TAB_SERVER) as BaseButton
	if server_tab != null:
		server_tab.pressed.connect(func() -> void: set_pc_tab(false))
	var pc := TwoDtBuilder.child(p, TAB_PC) as BaseButton
	if pc != null:
		pc.pressed.connect(func() -> void: set_pc_tab(true))
	var add := TwoDtBuilder.child(p, BTN_ADD) as BaseButton
	if add != null:
		add.pressed.connect(press_add)
	var remove := TwoDtBuilder.child(p, BTN_REMOVE) as BaseButton
	if remove != null:
		remove.pressed.connect(press_remove)
	for row in rows():
		var r := row
		r.mouse_filter = Control.MOUSE_FILTER_STOP
		r.gui_input.connect(func(e: InputEvent) -> void: _on_row_input(e, r))
	if window._builder != null:
		_scroll = VScroll2dt.build_on(TwoDtBuilder.child(p, SCROLL), window._builder, p)
		if _scroll != null:
			_scroll.changed.connect(func(_l: int) -> void: refresh())
	_help()
	p.visibility_changed.connect(func() -> void:
		if p.is_visible_in_tree():
			refresh())

func pane() -> Control:
	return TwoDtBuilder.child(window.community_root, ID_PANE) if window.community_root != null else null

func _text(key: String) -> String:
	var t := window._builder.resolve_text(key) if window._builder != null else ""
	return t if t != "" else key

func rows() -> Array[Control]:
	var out: Array[Control] = []
	var p := pane()
	if p == null:
		return out
	for c in p.get_children():
		if c is Control and str(c.get_meta(TwoDtBuilder.META_CLASS, "")) == ROW_CLASS:
			out.append(c)
	out.sort_custom(func(a: Control, b: Control) -> bool: return a.position.y < b.position.y)
	return out

func names() -> Array:
	return pc_names if pc_tab else server_names

## The help mark's hover line (c:0x46d7d0, style 0x80).
func _help() -> void:
	var h := TwoDtBuilder.child(pane(), HELP)
	if h != null:
		h.tooltip_text = _text("UIIT_STT_CHATING_SHUT_SAVE_PC_HELP" if pc_tab else "UIIT_STT_CHATING_SHUT_SAVE_SERVER_HELP")

## 0x587830: the tab, the hint, no selection, the rows.
func set_pc_tab(on: bool) -> void:
	pc_tab = on
	var p := pane()
	TwoDtBuilder.set_tab_checked(TwoDtBuilder.child(p, TAB_SERVER), not on)
	TwoDtBuilder.set_tab_checked(TwoDtBuilder.child(p, TAB_PC), on)
	selected = ""
	_help()
	if _scroll != null:
		_scroll.scroll_to(0)
	refresh()

## 0x5877a0 -> 0x586aa0.
func refresh() -> void:
	var list := rows()
	var src := names()
	if _scroll != null:
		_scroll.set_max_line(src.size() - list.size())
	var first := _scroll.line if _scroll != null else 0
	for i in list.size():
		var row := list[i]
		var k := first + i
		var lamp := TwoDtBuilder.child(row, ROW_LAMP)
		var name_node := TwoDtBuilder.child(row, ROW_NAME)
		if k >= src.size():
			for c in [lamp, name_node]:
				if c != null:
					c.visible = false
			row.set_meta("block_name", "")
			window._mark_row(row, false)
			continue
		var who := str(src[k])
		row.set_meta("block_name", who)
		if name_node != null:
			window._twodt.set_text(name_node, who)
		for c in [lamp, name_node]:
			if c != null:
				c.visible = true
		window._mark_row(row, who != "" and who == selected)
	var header := TwoDtBuilder.child(pane(), HEADER)
	if header != null:
		window._twodt.set_text(header, _text("UIIT_STT_CHATING_SHUT_SAVE_PC" if pc_tab else "UIIT_STT_CHATING_SHUT_SAVE_SERVER"))
	var count := TwoDtBuilder.child(pane(), COUNT)
	if count != null:
		var t := PC_COUNT_FORMAT % src.size() if pc_tab else SERVER_COUNT_FORMAT % [src.size(), LetterNet.MAX_BLOCKED]
		window._twodt.set_text(count, t)

func _on_row_input(event: InputEvent, row: Control) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	if mb.button_index != MOUSE_BUTTON_LEFT:
		if _scroll != null:
			_scroll._wheel(event)
		return
	var who := str(row.get_meta("block_name", ""))
	if who != "":
		select(who)

func select(who: String) -> void:
	selected = who
	for row in rows():
		window._mark_row(row, who != "" and str(row.get_meta("block_name", "")) == who)

# --- the server list ----------------------------------------------------------

## The list at world entry (0x3013's block section; OpenSRO's 0x00E0).
func set_server_list(list: Array) -> void:
	server_names = list.duplicate()
	refresh()

## 0xB30D: the line on the system line, the list changed for a result 0.
func on_result(op: int, result: int, who: String) -> void:
	if result == 0:
		if op == LetterNet.BLOCK_ADD:
			if not server_names.has(who):
				server_names.append(who)
		elif op == LetterNet.BLOCK_REMOVE:
			server_names.erase(who)
			if selected == who:
				selected = ""
		refresh()
		var key := str(LetterNet.BLOCK_OK_TEXTS.get(op, ""))
		if key != "":
			system_line.emit(_text(key).strip_edges().replace("%s", who))
		return
	var k := str(LetterNet.BLOCK_TEXTS.get(result, ""))
	if k != "":
		system_line.emit(_text(k))

# --- the buttons --------------------------------------------------------------

## The name check (c:0x8c3cb0) as far as this client has it: letters, digits
## and the underscore (the original also checks its forbidden-word lists).
static func name_ok(who: String) -> bool:
	if who == "":
		return false
	for ch in who:
		var c := ch.unicode_at(0)
		var ok := (c >= 0x30 and c <= 0x39) or (c >= 0x41 and c <= 0x5a) or (c >= 0x61 and c <= 0x7a) or c == 0x5f or c > 0x7f
		if not ok:
			return false
	return true

## 40, Add Block.
func press_add() -> void:
	if is_instance_valid(_box):
		_box.queue_free()
	var box := HudCosBox.new()
	if not box.build_block_add_input(window._builder):
		box.free()
		return
	var on_pc := pc_tab
	box.accepted.connect(func(who: String) -> void: add_name(who.strip_edges(), on_pc))
	var host: Node = window.get_parent() if window.get_parent() != null else window
	host.add_child(box)
	box.centre_on(window.get_viewport_rect().size)
	_box = box

## The input box's OK (c:0x588ac0).
func add_name(who: String, on_pc: bool) -> void:
	if who == "":
		return
	if not name_ok(who) and not (on_pc and who.begins_with("*")):
		system_line.emit(_text("UIO_MSG_ERROR_CHARACTER_WRONGSTRING").replace("\\n", "\n"))
		return
	if not on_pc:
		block_requested.emit(LetterNet.BLOCK_ADD, who)
		return
	pc_add(who, true)

## c:0x588410: the PC list's add.
func pc_add(who: String, save: bool) -> bool:
	if pc_names.has(who):
		system_line.emit(_text("UIIT_MSG_COSPETERR_PETNAME_SUMENESS"))
		return false
	pc_names.append(who)
	system_line.emit(_text("UIIT_MSG_CHAT_BLOCK_MSG").strip_edges().replace("%s", who))
	if save:
		save_pc_list()
	refresh()
	return true

## c:0x587cf0: the PC list's remove.
func pc_remove(who: String, save: bool) -> void:
	pc_names.erase(who)
	if selected == who:
		selected = ""
	if save:
		save_pc_list()
	refresh()

## 41, Remove Block.
func press_remove() -> void:
	if selected == "" or is_instance_valid(_box):
		return
	var fmt := _text("UIIT_STT_BLOCKMAN_DELETE_WND")
	var box := PartyMatchConfirm.new()
	if not box.build(window._builder, fmt.replace("%s", selected) if fmt.count("%s") == 1 else fmt):
		box.free()
		return
	box.name = "BlockRemoveConfirm"
	var who := selected
	var on_pc := pc_tab
	box.confirmed.connect(func() -> void:
		if on_pc:
			pc_remove(who, true)
		else:
			block_requested.emit(LetterNet.BLOCK_REMOVE, who)
		selected = "")
	box.declined.connect(func() -> void: selected = "")
	var host: Node = window.get_parent() if window.get_parent() != null else window
	host.add_child(box)
	box.centre_on(window.get_viewport_rect().size)
	_box = box

# --- the PC list --------------------------------------------------------------

## Whether chat from `sender` is dropped (c:0x5871d0: exact, case-sensitive).
func chat_blocked(sender: String) -> bool:
	return sender != "" and pc_names.has(sender)

static func load_pc_list() -> Array:
	var v: Variant = ClientSettings.get_value(SETTINGS_SECTION, SETTINGS_KEY, [])
	var out: Array = []
	if v is Array:
		for n in v:
			out.append(str(n))
	return out

func save_pc_list() -> void:
	if persist:
		ClientSettings.set_value(SETTINGS_SECTION, SETTINGS_KEY, pc_names.duplicate())
