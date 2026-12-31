extends RefCounted
class_name CommunityLetters

## Round 895: the community view's letter pane, CNIFLetter -- cumunity_note.2dt's
## pane 700 with its frame 800 and its multi-letter list 900 -- as sro_client.exe
## runs it. READ is the client (c: addresses); MEASURED is what the game shows.
##
## **The list** (row fill c:0x5c32b0, row text c:0x5c13d0): the letters in
## the server's order (the wire index of 0x7308 / 0x730A is a letter's place
## in it); a row shows the sender (341) and the date (304)
## "YY-MM-DD Forenoon|Afternoon hh:mm" (LetterNet.date_text); an unread
## letter's two texts are weight 600 (0x4774f0(0, 2) -- the flag a checked
## tab's caption takes, TwoDtBuilder._caption_weight; MEASURED: bold, the
## colour unchanged). The count 18 is ": n / 20". A left press selects a row
## (com_bar01select_), a double-click selects and reads (CNIFLetterSlot
## 0x5c2b10). The selection is the letter's place in the list (+0x7b8), so a
## letter arriving or a delete keeps it on that place (MEASURED: a new
## letter at the top leaves the mark on the letter that was selected; after
## deleting the first letter the mark is on the one that took its place).
## The order (0x5c41f0): newest first at the start; "Received time" (113)
## flips it on every press, "From" (114) sorts by sender ascending, case
## sensitive. Equal keys keep the list order (reversed when descending).
##
## **Showing the pane** (vslot_023 0x5bf6d0): the first time, the list is
## asked for (0x730B); the letter alarm goes; 900 hides; Guild msg (56) is
## enabled only in a guild of level 3 or more and Union msg (57) at level 4
## (disabled, not hidden: MEASURED greyed without a guild).
##
## **Frame 800** (centred on the screen, 0x798be0): the write view (55, "Write
## message", "To", Send 100 / Cancel 200), the read view (40 or a
## double-click, "Read msg", "From", both edits read-only, Reply 118 /
## Delete 119 / Close 120). The recipient takes 12 characters and the text
## 1000 (0x5c4a70). Reply fills the sender, empties the text and keeps the
## frame where it is. Send (0x5c4b90): an empty name banners "Enter the ID",
## an empty text "Write the note" (MEASURED, the centre banner); a name
## starting with '*' puts UIIT_MSG_MEMO_NOTUSE_JOB on the system line and
## sends nothing; otherwise 0x7309. In every non-empty case Send and Cancel
## are disabled for 5 s (timer 0x19; 0xB309 does not re-enable them) and the
## frame closes at once. MEASURED: an apostrophe in the text arrives as a
## space ("it's" read back as "it s").
##
## **Delete** (41, or 119 after closing the frame): "Will you delete the
## note?" under "Confirmation window" (MEASURED), Yes sends 0x730A.
##
## **Guild / Union msg** (56 / 57, c:0x5bec10 / 0x5bec40): 900 lists the
## guild's members (header "Guild member") or the union's other guilds'
## masters ("Name of the allied guild"), all unchecked; Select (115) checks
## or clears them all; Send msg then opens the write view in mode 1 / 2 with
## the recipient "Guild member" / "Union guild master", read-only, if a row is
## checked (else mode 0), and Send sends 0x730C with the checked names.

const ID_PANE := 700
const ID_FRAME := 800
const ID_MULTI := 900
const COUNT := 18
const SCROLL := 338
const BTN_WRITE := 55
const BTN_READ := 40
const BTN_DELETE := 41
const BTN_GUILD := 56
const BTN_UNION := 57
const HEAD_FROM := 114
const HEAD_TIME := 113
const ROW_CLASS := "CNIFLetterSlot"
const ROW_SENDER := 341
const ROW_DATE := 304
const F_CAPTION := 53
const F_LABEL := 59
const F_TO := 64
const F_TEXT := 67
const F_SEND := 100
const F_CANCEL := 200
const F_REPLY := 118
const F_DELETE := 119
const F_CLOSE := 120
const M_HEADER := 71
const M_SELECT := 115
const M_SCROLL := 117
const M_ROW_CLASS := "CNIFMultiLetterSlot"
const M_CHECK := 75
const M_RACE := 76
const M_NAME := 341

const COUNT_FORMAT := ": %d / %d"
const NAME_MAX := 12
const SEND_LOCK_MS := 5000
const GUILD_LEVEL_LETTER := 3
const UNION_LEVEL_LETTER := 4
const SORT_DATE := 1
const SORT_NAME := 0

const MODE_ONE := 0
const MODE_GUILD := 1
const MODE_UNION := 2

## 0x730B, the first time the pane shows.
signal list_requested
## 0x7308.
signal read_requested(index: int)
## 0x7309.
signal send_requested(to: String, text: String)
## 0x730C.
signal multi_requested(kind: int, names: Array, text: String)
## 0x730A (the confirm's Yes).
signal delete_requested(index: int)
## A centre banner line (a text key).
signal banner_requested(key: String)
## A system line (a text key).
signal system_line_requested(key: String)
## The pane came up: the letter alarm goes.
signal alarm_cleared

var window: GuildWindow
## The letters in the server's order (LetterNet.Letter).
var letters: Array = []
## Whether 0xB30B has come (+600).
var loaded := false
## Whether 0x730B went out (the pane shows more than once before the reply).
var requested := false
## The selected letter's place in `letters` (-1 none).
var selected := -1
var sort_mode := SORT_DATE
## +0x7b2: true walks the date order from its end (newest first).
var descending := true
## +0x790: 0 one recipient, 1 guild, 2 union.
var mode := MODE_ONE
## Whether the frame shows the read view.
var reading := false
## Send / Cancel disabled until this tick (msec), 0 when enabled.
var send_locked_until := 0
var text_edit: TextEdit
var _scroll: VScroll2dt
var _multi_scroll: VScroll2dt
## The multi list's entries: [name, race ref, checked].
var multi_entries: Array = []
var _box: Control

func _init(w: GuildWindow) -> void:
	window = w
	var p := pane()
	if p == null:
		return
	var wiring := {BTN_WRITE: press_write, BTN_READ: press_read, BTN_DELETE: press_delete,
		BTN_GUILD: func() -> void: press_multi(MODE_GUILD), BTN_UNION: func() -> void: press_multi(MODE_UNION),
		HEAD_FROM: func() -> void: press_sort(SORT_NAME), HEAD_TIME: func() -> void: press_sort(SORT_DATE)}
	for id in wiring:
		var b := TwoDtBuilder.child(p, id) as BaseButton
		if b != null:
			b.pressed.connect(wiring[id])
	var fwiring := {F_SEND: press_send, F_CANCEL: close_frame, F_REPLY: press_reply,
		F_DELETE: press_frame_delete, F_CLOSE: close_frame}
	for id in fwiring:
		var b := _frame_part(id) as BaseButton
		if b != null:
			b.pressed.connect(fwiring[id])
	var sel := TwoDtBuilder.find_path(p, [ID_MULTI, M_SELECT]) as BaseButton
	if sel != null:
		sel.pressed.connect(press_select_all)
	for row in rows():
		var r := row
		r.mouse_filter = Control.MOUSE_FILTER_STOP
		r.gui_input.connect(func(e: InputEvent) -> void: _on_row_input(e, r))
	for row in multi_rows():
		var r := row
		var check := TwoDtBuilder.child(r, M_CHECK) as BaseButton
		if check != null:
			check.toggle_mode = true
			check.toggled.connect(func(on: bool) -> void: _on_multi_check(r, on))
	if window._builder != null:
		_scroll = VScroll2dt.build_on(TwoDtBuilder.child(p, SCROLL), window._builder, p)
		if _scroll != null:
			_scroll.changed.connect(func(_l: int) -> void: refresh())
		var m := multi()
		if m != null:
			_multi_scroll = VScroll2dt.build_on(TwoDtBuilder.child(m, M_SCROLL), window._builder, m)
			if _multi_scroll != null:
				_multi_scroll.changed.connect(func(_l: int) -> void: fill_multi())
	_build_text_edit()
	var to := _frame_part(F_TO) as LineEdit
	if to != null:
		to.max_length = NAME_MAX
	p.visibility_changed.connect(func() -> void:
		if p.is_visible_in_tree():
			on_shown())

func pane() -> Control:
	return TwoDtBuilder.child(window.community_root, ID_PANE) if window.community_root != null else null

func frame() -> Control:
	return TwoDtBuilder.child(pane(), ID_FRAME)

func multi() -> Control:
	return TwoDtBuilder.child(pane(), ID_MULTI)

func _frame_part(id: int) -> Control:
	return TwoDtBuilder.child(frame(), id)

func _text(key: String) -> String:
	var t := window._builder.resolve_text(key) if window._builder != null else ""
	return t if t != "" else key

## The rows top to bottom.
func rows() -> Array[Control]:
	return _rows_of(pane(), ROW_CLASS)

func multi_rows() -> Array[Control]:
	return _rows_of(multi(), M_ROW_CLASS)

static func _rows_of(parent: Control, cls: String) -> Array[Control]:
	var out: Array[Control] = []
	if parent == null:
		return out
	for c in parent.get_children():
		if c is Control and str(c.get_meta(TwoDtBuilder.META_CLASS, "")) == cls:
			out.append(c)
	out.sort_custom(func(a: Control, b: Control) -> bool: return a.position.y < b.position.y)
	return out

# --- the list ---------------------------------------------------------------

## vslot_023 (0x5bf6d0).
func on_shown() -> void:
	if not loaded and not requested:
		requested = true
		list_requested.emit()
	alarm_cleared.emit()
	var m := multi()
	if m != null:
		m.visible = false
	enable_multi_buttons()
	refresh()

## 0x5bec70: 56 needs a guild of level 3, 57 one of level 4.
func enable_multi_buttons() -> void:
	var d := window.data
	var level := d.level if d != null and d.in_guild else 0
	var g := TwoDtBuilder.child(pane(), BTN_GUILD) as BaseButton
	var u := TwoDtBuilder.child(pane(), BTN_UNION) as BaseButton
	if g != null:
		g.disabled = level < GUILD_LEVEL_LETTER
	if u != null:
		u.disabled = level < UNION_LEVEL_LETTER

## 0xB30B: the list replaced.
func set_list(list: Array) -> void:
	letters = list.duplicate()
	loaded = true
	if selected >= letters.size():
		selected = -1
	refresh()

## 0x3B07 kind 8: the letter added at the end.
func add_letter(l: LetterNet.Letter) -> void:
	if l == null:
		return
	letters.append(l)
	refresh()

## 0xB30A: the letter at `index` gone (the frame is not touched).
func remove_letter(index: int) -> void:
	if index < 0 or index >= letters.size():
		return
	letters.remove_at(index)
	if selected >= letters.size():
		selected = -1
	refresh()

## 0xB308: the text kept, the letter read, the read view filled and shown.
func show_read(index: int, text: String) -> void:
	if index < 0 or index >= letters.size():
		return
	var l: LetterNet.Letter = letters[index]
	l.text = text
	l.status = 1
	_fill_frame("UIIT_STT_LETTER_READ", "UIIT_STT_LETTER_SENDER", l.sender, text)
	_show_frame(true)

## The places in `letters`, in the rows' order (0x5c41f0).
func view_order() -> Array:
	var idx: Array = range(letters.size())
	if sort_mode == SORT_NAME:
		idx.sort_custom(func(a: int, b: int) -> bool:
			var sa: String = (letters[a] as LetterNet.Letter).sender
			var sb: String = (letters[b] as LetterNet.Letter).sender
			return sa < sb if sa != sb else a < b)
		return idx
	idx.sort_custom(func(a: int, b: int) -> bool:
		var ka := LetterNet.date_key((letters[a] as LetterNet.Letter).date)
		var kb := LetterNet.date_key((letters[b] as LetterNet.Letter).date)
		return ka < kb if ka != kb else a < b)
	if descending:
		idx.reverse()
	return idx

## 0x5c47b0.
func press_sort(m: int) -> void:
	if m == SORT_DATE:
		descending = not descending
	sort_mode = m
	refresh()

## 0x5c47f0 / 0x5c32b0.
func refresh() -> void:
	var list := rows()
	var order := view_order()
	if _scroll != null:
		_scroll.set_max_line(order.size() - list.size())
	var first := _scroll.line if _scroll != null else 0
	var forenoon := _text("UIIT_STT_LETTER_FORENOON")
	var afternoon := _text("UIIT_STT_LETTER_AFTEMOON")
	for i in list.size():
		var row := list[i]
		var k := first + i
		var sender_node := TwoDtBuilder.child(row, ROW_SENDER)
		var date_node := TwoDtBuilder.child(row, ROW_DATE)
		if k >= order.size():
			for c in [sender_node, date_node]:
				if c != null:
					c.visible = false
			row.set_meta("letter_index", -1)
			window._mark_row(row, false)
			continue
		var index: int = order[k]
		var l: LetterNet.Letter = letters[index]
		row.set_meta("letter_index", index)
		for pair in [[sender_node, l.sender], [date_node, LetterNet.date_text(l.date, forenoon, afternoon)]]:
			var c: Control = pair[0]
			if c == null:
				continue
			window._twodt.set_text(c, str(pair[1]))
			TwoDtBuilder._caption_weight(c, l.status == 0)
			c.visible = true
		window._mark_row(row, index == selected)
	var count := TwoDtBuilder.child(pane(), COUNT)
	if count != null:
		window._twodt.set_text(count, COUNT_FORMAT % [letters.size(), LetterNet.MAX_LETTERS])

## Whether a row's texts are drawn at weight 600 (unread).
static func row_bold(row: Control) -> bool:
	var c := TwoDtBuilder.child(row, ROW_SENDER)
	var label := c.get_node_or_null(TwoDtBuilder.TEXT_NODE) as Label if c != null else null
	return label != null and label.has_theme_font_override("font") and \
		(not label.has_meta(TwoDtBuilder.META_CAPTION_FONT) or label.get_theme_font("font") != label.get_meta(TwoDtBuilder.META_CAPTION_FONT))

func select(index: int) -> void:
	selected = index
	for row in rows():
		window._mark_row(row, index >= 0 and int(row.get_meta("letter_index", -1)) == index)

func _on_row_input(event: InputEvent, row: Control) -> void:
	var mb := event as InputEventMouseButton
	if mb == null or not mb.pressed:
		return
	if mb.button_index != MOUSE_BUTTON_LEFT:
		if _scroll != null:
			_scroll._wheel(event)
		return
	var index := int(row.get_meta("letter_index", -1))
	if index < 0:
		return
	select(index)
	if mb.double_click:
		press_read()

# --- the frame --------------------------------------------------------------

## The text edit: a TextEdit over the layout's CIFEdit 67 (Godot's LineEdit
## is one line), 1000 characters, with its bar (flag 0x40 makes one).
func _build_text_edit() -> void:
	var host := _frame_part(F_TEXT)
	if host == null:
		return
	if host is LineEdit:
		(host as LineEdit).editable = false
	host.visible = false
	text_edit = TextEdit.new()
	text_edit.name = "LetterText"
	text_edit.position = host.position
	text_edit.size = host.size
	text_edit.wrap_mode = TextEdit.LINE_WRAPPING_BOUNDARY
	for style in ["normal", "focus", "read_only"]:
		text_edit.add_theme_stylebox_override(style, StyleBoxEmpty.new())
	CifEdit.style_text_edit(text_edit, (host as CifEdit).colour() if host is CifEdit else Color.WHITE,
		func(s: String) -> bool: return s.length() <= LetterNet.MAX_TEXT)
	if window._builder != null and window._builder.font_at(0) != null:
		text_edit.add_theme_font_override("font", window._builder.font_at(0))
	text_edit.add_theme_font_size_override("font_size", UiBuilder.FONT_SIZES[0])
	text_edit.text_changed.connect(func() -> void:
		if text_edit.text.length() > LetterNet.MAX_TEXT:
			text_edit.text = text_edit.text.left(LetterNet.MAX_TEXT)
			text_edit.set_caret_line(text_edit.get_line_count() - 1)
			text_edit.set_caret_column(text_edit.get_line(text_edit.get_line_count() - 1).length()))
	host.get_parent().add_child(text_edit)

func _fill_frame(caption_key: String, label_key: String, who: String, body: String) -> void:
	var cap := _frame_part(F_CAPTION)
	if cap != null:
		window._twodt.set_text(cap, _text(caption_key))
	var lab := _frame_part(F_LABEL)
	if lab != null:
		window._twodt.set_text(lab, _text(label_key))
	var to := _frame_part(F_TO) as LineEdit
	if to != null:
		to.text = who
	if text_edit != null:
		text_edit.text = body

func _set_buttons(read_view: bool) -> void:
	reading = read_view
	for id in [F_SEND, F_CANCEL]:
		var b := _frame_part(id)
		if b != null:
			b.visible = not read_view
	for id in [F_REPLY, F_DELETE, F_CLOSE]:
		var b := _frame_part(id)
		if b != null:
			b.visible = read_view

func _set_editable(to_editable: bool, text_editable: bool) -> void:
	var to := _frame_part(F_TO) as LineEdit
	if to != null:
		to.editable = to_editable
	if text_edit != null:
		text_edit.editable = text_editable

## The frame shown, centred on the screen (0x798be0) when `centre`.
func _show_frame(centre: bool) -> void:
	var f := frame()
	if f == null:
		return
	f.visible = true
	# Over the list's header and rows, which come after it in the file
	# (the original's frame is a child window drawn above its siblings).
	f.move_to_front()
	if centre and f.is_inside_tree():
		var view := f.get_viewport_rect().size
		f.global_position = ((view - f.size) / 2.0).floor()
		# The window's settling pass re-applies the authored rect for a few
		# frames after it is built: the new place becomes the authored one.
		if f.has_meta(UiBuilder.AUTHORED_RECT_META):
			f.set_meta(UiBuilder.AUTHORED_RECT_META, Rect2(f.position, f.size))

func frame_shown() -> bool:
	var f := frame()
	return f != null and f.visible

## 55, Send msg (0x5bfa30): the write view in the mode the multi list gives.
func press_write() -> void:
	if mode != MODE_ONE and checked_names().is_empty():
		mode = MODE_ONE
	_set_buttons(false)
	match mode:
		MODE_GUILD:
			_fill_frame("UIIT_STT_LETTER_LETTERWRITE", "UIIT_STT_LETTER_ADDRESEE", _text("UIIT_MSG_LETTERERR_GUILD"), "")
			_set_editable(false, true)
		MODE_UNION:
			_fill_frame("UIIT_STT_LETTER_LETTERWRITE", "UIIT_STT_LETTER_ADDRESEE", _text("UIIT_MSG_LETTERERR_UNION"), "")
			_set_editable(false, true)
		_:
			_fill_frame("UIIT_STT_LETTER_LETTERWRITE", "UIIT_STT_LETTER_ADDRESEE", "", "")
			_set_editable(true, true)
	_show_frame(true)
	var to := _frame_part(F_TO) as LineEdit
	if mode == MODE_ONE and to != null and to.is_inside_tree():
		to.grab_focus()
	elif text_edit != null and text_edit.is_inside_tree():
		text_edit.grab_focus()

## 40, Read msg (0x5c0d60): with a letter selected, the read view and 0x7308.
func press_read() -> void:
	var m := multi()
	if m != null:
		m.visible = false
	_set_buttons(true)
	if selected < 0 or selected >= letters.size():
		return
	var l: LetterNet.Letter = letters[selected]
	_fill_frame("UIIT_STT_LETTER_READ", "UIIT_STT_LETTER_SENDER", l.sender, l.text)
	_set_editable(false, false)
	_show_frame(true)
	read_requested.emit(selected)

## 118, Reply (0x5bfc40): the sender kept, the text emptied, the frame not
## moved; the recipient stays read-only (its flag is not cleared, INFERRED).
func press_reply() -> void:
	if selected < 0 or selected >= letters.size():
		return
	mode = MODE_ONE
	_set_buttons(false)
	_fill_frame("UIIT_STT_LETTER_LETTERWRITE", "UIIT_STT_LETTER_ADDRESEE", (letters[selected] as LetterNet.Letter).sender, "")
	_set_editable(false, true)
	if text_edit != null and text_edit.is_inside_tree():
		text_edit.grab_focus()

## 200 / 120 (0x5c49a0): the frame hidden, the list refreshed.
func close_frame() -> void:
	var f := frame()
	if f != null:
		f.visible = false
	refresh()

## Whether Send and Cancel are disabled (timer 0x19).
func send_locked() -> bool:
	return send_locked_until != 0 and Time.get_ticks_msec() < send_locked_until

func _lock_send(on: bool) -> void:
	send_locked_until = Time.get_ticks_msec() + SEND_LOCK_MS if on else 0
	for id in [F_SEND, F_CANCEL]:
		var b := _frame_part(id) as BaseButton
		if b != null:
			b.disabled = on
	if on and window.is_inside_tree():
		window.get_tree().create_timer(float(SEND_LOCK_MS) / 1000.0).timeout.connect(func() -> void:
			if send_locked_until != 0 and Time.get_ticks_msec() >= send_locked_until:
				_lock_send(false))

## 0xB30C done (no failures, or code 2): Send and Cancel back at once.
func unlock_send() -> void:
	_lock_send(false)

## The text as it goes out: MEASURED, an apostrophe arrives as a space.
static func outgoing_text(t: String) -> String:
	return t.replace("'", " ")

## 100, Send (0x5c4b90).
func press_send() -> void:
	if send_locked():
		return
	var to := _frame_part(F_TO) as LineEdit
	var who := to.text.strip_edges() if to != null else ""
	var body := text_edit.text if text_edit != null else ""
	if mode == MODE_ONE and who == "":
		banner_requested.emit("UIIT_MSG_LETTERERR_IDWRITE")
		return
	if body.strip_edges() == "":
		banner_requested.emit("UIIT_MSG_LETTERERR_MESSAGEWRITE")
		return
	body = outgoing_text(body)
	match mode:
		MODE_GUILD, MODE_UNION:
			multi_requested.emit(mode, checked_names(), body)
			press_multi(mode)
		_:
			if who.begins_with("*"):
				system_line_requested.emit("UIIT_MSG_MEMO_NOTUSE_JOB")
			else:
				send_requested.emit(who, body)
	_lock_send(true)
	close_frame()

## 41 (0x5c12d0) and 119 after closing the frame (0x5c49c0).
func press_delete() -> void:
	var m := multi()
	if m != null:
		m.visible = false
	if selected < 0 or selected >= letters.size() or is_instance_valid(_box):
		return
	var box := PartyMatchConfirm.new()
	if not box.build(window._builder, _text("UIIT_MSG_LETTER_LETTERDELETE")):
		box.free()
		return
	box.name = "LetterDeleteConfirm"
	var index := selected
	box.confirmed.connect(func() -> void: delete_requested.emit(index))
	var host: Node = window.get_parent() if window.get_parent() != null else window
	host.add_child(box)
	box.centre_on(window.get_viewport_rect().size)
	_box = box

func press_frame_delete() -> void:
	close_frame()
	press_delete()

# --- the multi-letter list --------------------------------------------------

## 56 / 57 (0x5bec10 / 0x5bec40 -> 0x5cc1e0): the list filled, all unchecked.
func press_multi(kind: int) -> void:
	multi_entries.clear()
	var d := window.data
	if d != null and d.in_guild:
		if kind == MODE_GUILD:
			for m in d.members:
				multi_entries.append([m.member_name, m.ref_obj_id, false])
		elif d.union != null:
			for id in d.union.guilds:
				var e: UnionData.Entry = d.union.guilds[id]
				if e.guild_name != d.guild_name:
					multi_entries.append([e.master, e.master_model, false])
	var header := TwoDtBuilder.child(multi(), M_HEADER)
	if header != null:
		window._twodt.set_text(header, _text("UIIT_MSG_LETTERERR_GUILD" if kind == MODE_GUILD else "UIIT_STT_GUILD_RESPECT_ALLY_NAME"))
	var m := multi()
	if m != null:
		m.visible = true
		m.move_to_front()
	mode = kind
	if _multi_scroll != null:
		_multi_scroll.scroll_to(0)
	fill_multi()

func fill_multi() -> void:
	var list := multi_rows()
	if _multi_scroll != null:
		_multi_scroll.set_max_line(multi_entries.size() - list.size())
	var first := _multi_scroll.line if _multi_scroll != null else 0
	for i in list.size():
		var row := list[i]
		var k := first + i
		var parts := [TwoDtBuilder.child(row, M_CHECK), TwoDtBuilder.child(row, M_RACE), TwoDtBuilder.child(row, M_NAME)]
		if k >= multi_entries.size():
			for c in parts:
				if c != null:
					c.visible = false
			row.set_meta("multi_index", -1)
			continue
		var e: Array = multi_entries[k]
		row.set_meta("multi_index", k)
		var check := parts[0] as BaseButton
		if check != null:
			check.set_pressed_no_signal(bool(e[2]))
		window._set_art(parts[1], window._race_art(int(e[1])))
		if parts[2] != null:
			window._twodt.set_text(parts[2], str(e[0]))
		for c in parts:
			if c != null:
				c.visible = true

func _on_multi_check(row: Control, on: bool) -> void:
	var k := int(row.get_meta("multi_index", -1))
	if k >= 0 and k < multi_entries.size():
		multi_entries[k][2] = on

## 115, Select: every row checked, or every row cleared when all were.
func press_select_all() -> void:
	var all := not multi_entries.is_empty()
	for e in multi_entries:
		all = all and bool(e[2])
	for e in multi_entries:
		e[2] = not all
	fill_multi()

func checked_names() -> Array:
	var out: Array = []
	for e in multi_entries:
		if bool(e[2]):
			out.append(str(e[0]))
	return out
