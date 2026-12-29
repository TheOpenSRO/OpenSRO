extends MacroParts
class_name MacroForm

## Round 922 (OURS): the Macro window's settings, built from MacroSpecs with
## the client's own parts (MacroParts). It edits a copy of the profile's
## keys; Save hands the edited keys to the Macro window (`saved`), which
## writes the profile, and Cancel (or the X) drops them.
##
## Round 925 (OURS): one window for every section, as the original macro's
## settings window is (the user's picture): titled as the Macro window, a
## tab per section (the skill window's com_tab art), each page's settings in
## framed groups -- the group frame of the item chest window and the game's
## Auto Potion window (`interface\frame\frameg_wnd_`, ifautopotion.txt's
## GDR_AUTO_POTION_FRAME_2) with a heading on the column-head bar
## (`interface\ifcommon\com_bar02_`, ItemChestWindow's) -- and Save and
## Cancel under them for the whole window. A page has one or two columns of
## groups; a group that is a whole table has a check box on its heading.

## Save was pressed: `fields` are the edited keys, for the owner to write
## (the skills' lists are `skills`'). The owner calls `close` when they are
## written, or `say` with why not.
signal saved(fields: Dictionary)

const WIDTH := 700.0
const LEFT := 32.0
const TAB_Y := 58.0
const TAB_H := 24.0
const TAB_PAD := 24.0
const TAB_MIN_W := 84.0
const TAB_GAP := 2.0
const PAGE_Y := 90.0
const COL_GAP := 12.0
const GROUP_GAP := 8.0
const GROUP_HEAD := 32.0
const GROUP_PAD := 10.0
const GROUP_FOOT := 6.0
const BAR_H := 20.0
const LABEL_W_TWO := 130.0
const LABEL_W_ONE := 170.0
const ROW_H := 24.0
const PITCH := 20.0
const NUMBER_W := 56.0
const NOTE_H := 28.0
const SAVE_NODE := "MacroSave"
const CANCEL_NODE := "MacroCancel"
const NOTE_NODE := "MacroNote"
const HERE := "macro.here"
const GROUP_FRAME := "interface\\frame\\frameg_wnd_"
const HEAD_BAR := "interface\\ifcommon\\com_bar02_"

## The tabs ([tab, button]) and pages by tab.
var _tabs: Array = []
var _pages := {}
## The keys as the window opened, every row (with its tab) and what its
## controls are, and the groups that are tables with their boxes.
var fields: Dictionary = {}
var rows: Array = []
var _row_tabs: Array = []
var _controls: Array = []
var _tables: Array = []
## The Auto-Skills page.
var skills: MacroSkills = null
var _note: Label
## Where the character stands as the minimap shows it (a Vector2i), or null
## when the minimap shows no coordinates (a dungeon); for the area's Here.
var where_now: Callable

## Builds the window over `the_fields`, showing `first_tab`. `known`,
## `attack` and `buffs` are the skills tab's. False when the archive lacks
## the parts (MacroParts.build_frame).
func build_form(builder: UiBuilder, title: String, the_fields: Dictionary, where: Callable, known: Array, attack: Array, buffs: Array, first_tab: String) -> bool:
	_builder = builder
	fields = (MacroSpecs.wholes(the_fields) as Dictionary).duplicate(true)
	where_now = where
	var content_w := WIDTH - LEFT * 2.0
	var tallest := 0.0
	for t in MacroSpecs.TABS:
		var tab_id := String(t[0])
		tallest = maxf(tallest, MacroSkills.height() if tab_id == "skills" else _page_height(tab_id, content_w))
	var height := PAGE_Y + tallest + 6.0 + NOTE_H + BotWindow.SMALL_BUTTON_SIZE.y + 10.0 + BotWindow.FRAME_BOTTOM + 10.0
	if not build_frame(builder, Vector2(WIDTH, height), title, "MacroForm"):
		return false
	var x := LEFT
	var wanted := MacroSpecs.TABS.map(func(t: Array) -> float:
		return maxf(TAB_MIN_W, text_width(text_of(String(t[1]), String(t[2]))) + TAB_PAD))
	var widths := tab_widths(wanted, content_w - TAB_GAP * (wanted.size() - 1))
	for t in MacroSpecs.TABS:
		var tab_id := String(t[0])
		var words := text_of(String(t[1]), String(t[2]))
		var w: float = widths[_tabs.size()]
		var b := tab(panel_root, "MacroTab_" + tab_id, Rect2(x, TAB_Y, w, TAB_H), words, false)
		if w < wanted[_tabs.size()]:
			LabelPeek.cut(b.get_node("Title") as Label, w - TAB_PAD * 0.5, 0.0)
		b.pressed.connect(func() -> void: show_tab(tab_id))
		_tabs.append([tab_id, b])
		x += w + TAB_GAP
		var page := Control.new()
		page.name = "MacroPage_" + tab_id
		page.size = size
		page.mouse_filter = Control.MOUSE_FILTER_IGNORE
		page.visible = false
		panel_root.add_child(page)
		_pages[tab_id] = page
		if tab_id == "skills":
			skills = MacroSkills.new()
			if not skills.build(self, page, Vector2(LEFT, PAGE_Y), content_w, known, attack, buffs):
				return false
		else:
			_build_page(page, tab_id, content_w)
	var note_y := PAGE_Y + tallest + 6.0
	_note = label(panel_root, NOTE_NODE, Rect2(LEFT, note_y, content_w, NOTE_H), "")
	_note.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_note.clip_text = false
	_note.max_lines_visible = 2
	_note.add_theme_color_override("font_color", HEADING_COLOUR)
	var by := note_y + NOTE_H
	var gap := 8.0
	var bx := WIDTH / 2.0 - BotWindow.SMALL_BUTTON_SIZE.x - gap / 2.0
	var save := small_button(panel_root, SAVE_NODE, text_of(MacroSpecs.SAVE_KEY, "Save"), Vector2(bx, by))
	var cancel := small_button(panel_root, CANCEL_NODE, text_of(MacroSpecs.CANCEL_KEY, "Cancel"), Vector2(bx + BotWindow.SMALL_BUTTON_SIZE.x + gap, by))
	if save == null or cancel == null:
		return false
	save.pressed.connect(_on_save)
	cancel.pressed.connect(close)
	show_tab(first_tab if _pages.has(first_tab) else String(MacroSpecs.TABS[0][0]))
	_settle()
	return true

## The tabs' widths in `room`: as wanted when they fit, else the widest are
## made equal and narrower until they do (long languages; round 1276).
static func tab_widths(wanted: Array, room: float) -> Array:
	var ordered := wanted.duplicate()
	ordered.sort()
	var left := room
	var most := INF
	for i in ordered.size():
		var each := left / (ordered.size() - i)
		if ordered[i] > each:
			most = floorf(each)
			break
		left -= ordered[i]
	return wanted.map(func(w: float) -> float: return minf(w, most))

## Shows a tab's page and lights its tab.
func show_tab(tab_id: String) -> void:
	if not _pages.has(tab_id):
		return
	for t in _tabs:
		var on := String(t[0]) == tab_id
		(_pages[t[0]] as Control).visible = on
		set_tab(t[1], on)
	say(skills.greeting() if tab_id == "skills" and skills != null else "")

## The tab shown, "" for none.
func tab_shown() -> String:
	for t in _tabs:
		if (_pages[t[0]] as Control).visible:
			return String(t[0])
	return ""

func _words(row: Dictionary) -> String:
	return text_of(String(row.get("key", "")), String(row.get("label", "")))

func _choice_words(row: Dictionary) -> Array:
	var out: Array = []
	for c in row.get("choices", []):
		out.append(text_of(String(c[0]), String(c[1])))
	return out

## The radio's choices for a row, with the value the profile holds added
## when it is none of them ("as written"), so saving keeps it.
func _radio_choices(row: Dictionary) -> Array:
	var choices: Array = (row.get("choices", []) as Array).duplicate()
	var v: Variant = MacroSpecs.get_at(fields, String(row["path"]))
	if v != null:
		var found := false
		for c in choices:
			if MacroSpecs.same(c[2], v):
				found = true
		if not found:
			choices.append(["", Locale.t("macro.as_written", {"value": str(MacroSpecs.whole(v))}), MacroSpecs.whole(v)])
	return choices

func _area_labels() -> Array:
	var out: Array = [text_of("UIIT_STT_SRO_MACRO_AUTO_HUNTING_IMMEDIATELY", "All")]
	for r in MacroSpecs.RANGES:
		out.append(text_of("UIIT_STT_SRO_MACRO_AUTO_HUNTING_AREA_%dM" % (int(r) / 10), "%d m" % r))
	var area: Variant = MacroSpecs.get_at(fields, "hunt.area")
	if area is Dictionary and area.get("radius") != null and not MacroSpecs.RANGES.has(MacroSpecs.whole(area["radius"])):
		out.append(Locale.t("macro.radius_as_written", {"value": str(MacroSpecs.whole(area["radius"]))}))
	return out

## Whether the area is written in the map's own units (x and z), which this
## window leaves as it is.
func _area_in_map_units() -> bool:
	var area: Variant = MacroSpecs.get_at(fields, "hunt.area")
	return area is Dictionary and area.get("z") != null

# --- the layout -----------------------------------------------------------------------

## A page's columns: [x, width] each.
func _columns(count: int, content_w: float) -> Array:
	var out: Array = []
	var w := (content_w - COL_GAP * float(count - 1)) / float(count)
	for i in count:
		out.append([LEFT + (w + COL_GAP) * i, w])
	return out

func _label_w(columns: int) -> float:
	return LABEL_W_ONE if columns == 1 else LABEL_W_TWO

## Where a group's rows put their fields: [label x, field x, right].
func _row_xs(row: Dictionary, gx: float, gw: float, label_w: float) -> Array:
	var lx := gx + GROUP_PAD
	return [lx, lx if bool(row.get("bare", false)) else lx + label_w, gx + gw - GROUP_PAD]

func _page_height(tab_id: String, content_w: float) -> float:
	var page := MacroSpecs.page(tab_id)
	var cols := _columns(page.size(), content_w)
	var tallest := 0.0
	for c in page.size():
		var h := 0.0
		for group in page[c]:
			h += _group_height(group, float(cols[c][0]), float(cols[c][1]), _label_w(page.size())) + GROUP_GAP
		tallest = maxf(tallest, h - GROUP_GAP)
	return tallest

func _group_height(group: Dictionary, gx: float, gw: float, label_w: float) -> float:
	var h := GROUP_HEAD + GROUP_FOOT
	for row in group["rows"]:
		var xs := _row_xs(row, gx, gw, label_w)
		h += _row_height(row, float(xs[1]), float(xs[2]))
	return h

func _row_height(row: Dictionary, fx: float, right: float) -> float:
	match String(row["kind"]):
		"check":
			return 22.0
		"members":
			var places := flow(_choice_words(row), Vector2(fx, 0), right, PITCH)
			return float(places[-1]) + 4.0
		"radio":
			var places := flow(_choice_words({"choices": _radio_choices(row)}), Vector2(fx, 0), right, PITCH)
			return float(places[-1]) + 4.0
		"area":
			if _area_in_map_units():
				return ROW_H * 2.0
			var places := flow(_area_labels(), Vector2(fx, 0), right, PITCH)
			return float(places[-1]) + 4.0 + ROW_H
	return ROW_H

func _build_page(page: Control, tab_id: String, content_w: float) -> void:
	var columns := MacroSpecs.page(tab_id)
	var cols := _columns(columns.size(), content_w)
	var label_w := _label_w(columns.size())
	for c in columns.size():
		var gx: float = cols[c][0]
		var gw: float = cols[c][1]
		var y := PAGE_Y
		for group in columns[c]:
			var gh := _group_height(group, gx, gw, label_w)
			_build_group(page, group, Rect2(gx, y, gw, gh))
			var ry := y + GROUP_HEAD
			for row in group["rows"]:
				var xs := _row_xs(row, gx, gw, label_w)
				rows.append(row)
				_row_tabs.append(tab_id)
				_controls.append(_build_row(page, row, float(xs[0]), float(xs[1]), ry, float(xs[2])))
				ry += _row_height(row, float(xs[1]), float(xs[2]))
			y += gh + GROUP_GAP

## A group's frame and its heading on the bar; a table's group has a check
## box at the heading's left (a click on the heading toggles it too).
func _build_group(page: Control, group: Dictionary, r: Rect2) -> void:
	var def := UiLayoutParser.ControlDef.new()
	def.ddj = GROUP_FRAME
	def.rect = Rect2i(Vector2i.ZERO, Vector2i(r.size))
	var frame := _builder._build_frame(def)
	frame.name = "MacroFrame_" + String(group.get("path", group.get("label", ""))).replace(".", "_").replace(" ", "")
	frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
	frame.position = r.position
	frame.size = r.size
	frame.set_meta(UiBuilder.AUTHORED_RECT_META, r)
	page.add_child(frame)
	var bar_rect := Rect2(r.position + Vector2(6, 6), Vector2(r.size.x - 12.0, BAR_H))
	var bar := Control.new()
	bar.name = frame.name + "Bar"
	bar.position = bar_rect.position
	bar.size = bar_rect.size
	bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
	page.add_child(bar)
	_builder._add_row_bar_from(bar, HEAD_BAR, bar_rect.size)
	var words := text_of(String(group.get("key", "")), String(group.get("label", "")))
	var head := label(page, frame.name + "Heading", Rect2(bar_rect.position + Vector2(0, 3), Vector2(bar_rect.size.x, 16.0)), words, HEADING_COLOUR)
	head.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	var path := String(group.get("path", ""))
	if path != "":
		var box := check_box(page, MacroSpecs.group_node(group), bar_rect.position + Vector2(4, 2), "", fields.get(path) is Dictionary)
		head.mouse_filter = Control.MOUSE_FILTER_STOP
		head.gui_input.connect(func(e: InputEvent) -> void:
			var mb := e as InputEventMouseButton
			if mb != null and mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
				box.button_pressed = not box.button_pressed)
		_tables.append([path, box])

func _build_row(page: Control, row: Dictionary, lx: float, fx: float, y: float, right: float) -> Dictionary:
	var kind := String(row["kind"])
	var path := String(row.get("path", ""))
	var name := MacroSpecs.row_node(row)
	var bare := bool(row.get("bare", false))
	var v: Variant = MacroSpecs.get_at(fields, path) if path != "" else null
	if not bare and kind != "check":
		LabelPeek.cut(label(page, name + "Label", Rect2(lx, y + 4.0, fx - lx - 4.0, 16.0), _words(row)), fx - lx - 4.0, 0.0)
	match kind:
		"check":
			var on := bool(v) if v != null else bool(row.get("default", false))
			return {"box": check_box(page, name, Vector2(lx, y + 2.0), _words(row), on)}
		"members":
			var on: Array = []
			for c in row["choices"]:
				if bool(row.get("flags", false)):
					on.append(MacroSpecs.get_at(fields, String(c[2])) == true)
				else:
					on.append(v is Array and (v as Array).has(c[2]))
			return {"boxes": check_row(page, name, Vector2(fx, y + 2.0), _choice_words(row), on, right, PITCH)[0]}
		"radio":
			var choices := _radio_choices(row)
			var current: Variant = v if v != null else row.get("default")
			var chosen := -1
			for j in choices.size():
				if MacroSpecs.same(choices[j][2], current):
					chosen = j
			var made := radio_row(page, name, Vector2(fx, y + 2.0), _choice_words({"choices": choices}), chosen, right, PITCH)
			return {"radios": made[0], "choices": choices}
		"area":
			if _area_in_map_units():
				var note := Locale.t("macro.own_units")
				var circle: Dictionary = MacroSpecs.get_at(fields, "hunt.area")
				if circle.has("dungeon"):
					note = Locale.t("macro.dungeon_place", {"dungeon": int(circle.dungeon), "x": int(circle.x), "z": int(circle.z), "radius": str(float(circle.radius) / 10.0)})
				var l := label(page, name + "Note", Rect2(fx, y + 3.0, right - fx, ROW_H * 2.0 - 4.0), note)
				l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
				l.clip_text = false
				return {"kept": true}
			var area: Dictionary = v if v is Dictionary else {}
			var chosen := 0
			if area.get("radius") != null:
				var r: Variant = MacroSpecs.whole(area["radius"])
				chosen = MacroSpecs.RANGES.find(r) + 1 if MacroSpecs.RANGES.has(r) else MacroSpecs.RANGES.size() + 1
			var made := radio_row(page, name, Vector2(fx, y + 2.0), _area_labels(), chosen, right, PITCH)
			var y2: float = y + float(made[1]) + 4.0
			label(page, name + "XLabel", Rect2(fx, y2 + 3.0, 14.0, 16.0), "X")
			var ex := edit_line(page, name + "X", Rect2(fx + 14.0, y2, NUMBER_W + 8.0, 20.0), MacroSpecs.shown("number", area.get("x")))
			label(page, name + "YLabel", Rect2(fx + 92.0, y2 + 3.0, 14.0, 16.0), "Y")
			var ey := edit_line(page, name + "Y", Rect2(fx + 106.0, y2, NUMBER_W + 8.0, 20.0), MacroSpecs.shown("number", area.get("y")))
			var here := small_button(page, name + "Here", Locale.t(HERE), Vector2(right - BotWindow.SMALL_BUTTON_SIZE.x, y2 - 2.0))
			if here != null:
				here.pressed.connect(func() -> void: _put_here(ex, ey))
			return {"radios": made[0], "x": ex, "y": ey, "radius": area.get("radius")}
	# A field: number, text, names, ids, stock.
	var w := NUMBER_W + 8.0 if kind == "number" else right - fx
	var shown_text := MacroSpecs.shown(kind, v)
	if kind == "text" and v == null and row.has("default"):
		shown_text = String(row["default"])
	var e := edit_line(page, name, Rect2(fx, y + 1.0, w, 20.0), shown_text)
	if row.has("unit"):
		label(page, name + "Unit", Rect2(fx + w + 6.0, y + 4.0, right - fx - w - 6.0, 16.0), String(row["unit"]))
	return {"edit": e}

## Here: where the character stands, as the minimap shows it.
func _put_here(ex: CifEdit, ey: CifEdit) -> void:
	var at: Variant = where_now.call() if where_now.is_valid() else null
	if at == null:
		say(Locale.t("macro.type_xy"))
		return
	ex.text = str(int(at.x))
	ey.text = str(int(at.y))
	say("")

## A line under the pages: why Save did not save, or what happened.
func say(line: String) -> void:
	if _note != null:
		_note.text = line
		HelpTips.set_tip(_note, line)

func note() -> String:
	return _note.text if _note != null else ""

## A row's controls by its key's path ({} for none).
func controls_of(path: String) -> Dictionary:
	for i in rows.size():
		if String(rows[i].get("path", "")) == path:
			return _controls[i]
	return {}

## The keys the window's controls say: a Dictionary, or a String saying
## which row is wrong (and its tab is shown).
func collect() -> Variant:
	var out: Dictionary = fields.duplicate(true)
	for i in rows.size():
		var row: Dictionary = rows[i]
		var c: Dictionary = _controls[i]
		var path := String(row.get("path", ""))
		match String(row["kind"]):
			"check":
				var on := MacroParts.is_on(c["box"])
				MacroSpecs.set_at(out, path, null if on == bool(row.get("default", false)) else on)
			"members":
				var boxes: Array = c["boxes"]
				if bool(row.get("flags", false)):
					for j in boxes.size():
						MacroSpecs.set_at(out, String(row["choices"][j][2]), true if MacroParts.is_on(boxes[j]) else null)
				else:
					var chosen: Array = []
					for j in boxes.size():
						if MacroParts.is_on(boxes[j]):
							chosen.append(row["choices"][j][2])
					MacroSpecs.set_at(out, path, chosen if not chosen.is_empty() else null)
			"radio":
				var j := MacroParts.radio_choice(c["radios"])
				var value: Variant = c["choices"][j][2] if j >= 0 else null
				MacroSpecs.set_at(out, path, null if row.has("default") and MacroSpecs.same(value, row["default"]) else value)
			"area":
				if c.has("kept"):
					continue
				var j := MacroParts.radio_choice(c["radios"])
				if j <= 0:
					MacroSpecs.set_at(out, path, null)
					continue
				var radius: Variant = MacroSpecs.RANGES[j - 1] if j <= MacroSpecs.RANGES.size() else MacroSpecs.whole(c["radius"])
				# The minimap's X and Y may be below zero (west and south).
				var tx := (c["x"] as CifEdit).text.strip_edges()
				var ty := (c["y"] as CifEdit).text.strip_edges()
				if not tx.is_valid_int() or not ty.is_valid_int():
					show_tab(String(_row_tabs[i]))
					return Locale.t("macro.centre_needed", {"what": _words(row)})
				MacroSpecs.set_at(out, path, {"x": int(tx), "y": int(ty), "radius": radius})
			_:
				var kind := String(row["kind"])
				var got := MacroSpecs.parsed(kind, (c["edit"] as CifEdit).text)
				if not bool(got[0]):
					show_tab(String(_row_tabs[i]))
					return "%s: %s." % [_words(row), String(got[1])]
				var value: Variant = got[1]
				if row.has("default") and MacroSpecs.same(value, row["default"]):
					value = null
				MacroSpecs.set_at(out, path, value)
	# A table's box decides it: off takes it away, whatever its rows say;
	# on keeps it, empty when none of its rows is set.
	for t in _tables:
		if MacroParts.is_on(t[1]):
			if not (out.get(t[0]) is Dictionary):
				out[t[0]] = {}
		else:
			out.erase(t[0])
	return out

func _on_save() -> void:
	var got: Variant = collect()
	if got is String:
		say(String(got))
		return
	say("")
	saved.emit(got)

## Closes the window for good (a settings window is made for each opening).
func close() -> void:
	hide()
	closed.emit()
	queue_free()

## The X closes it as Cancel does.
func _on_close_pressed() -> void:
	close()
