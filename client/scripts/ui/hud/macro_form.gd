extends MacroParts
class_name MacroForm

## Round 922 (OURS): one of the Macro window's settings windows (Configure
## Auto-Potion, Configure Auto-Hunt, the Options), built from MacroSpecs'
## rows with the client's own parts (MacroParts). It edits a copy of the
## profile's keys; Save hands the edited keys to the Macro window (`saved`),
## which writes the profile, and Cancel (or the X) drops them.

## Save was pressed: `fields` are the edited keys, for the owner to write.
## The owner calls `close` when they are written, or `say` with why not.
signal saved(fields: Dictionary)

const WIDTH := 470.0
const LEFT := 41.0
const TOP := 62.0
const LABEL_W := 150.0
const ROW_H := 24.0
const PITCH := 20.0
const INDENT := 18.0
const NUMBER_W := 56.0
const BUTTONS_GAP := 10.0
const NOTE_H := 28.0
const SAVE_NODE := "MacroSave"
const CANCEL_NODE := "MacroCancel"
const NOTE_NODE := "MacroNote"
const HERE := "Here"
const TAB_H := 24.0
const TAB_MIN_W := 60.0

## The pages (one but for the Options window), their tabs, and the control
## rows are being built into.
var _pages: Array[Control] = []
var _tabs: Array = []
var _into: Control

## Which window this is: "potion", "hunt" or "options".
var which := ""
var rows: Array = []
## The keys as the window opened, and what each row's controls are.
var fields: Dictionary = {}
var _controls: Array = []
var _note: Label
## Where the character stands as the minimap shows it (a Vector2i), or null
## when the minimap shows no coordinates (a dungeon); for the area's Here.
var where_now: Callable

## Builds the window for `which` over `the_fields`. False when the archive
## lacks the parts (MacroParts.build_frame).
func build_form(builder: UiBuilder, which_one: String, title: String, the_fields: Dictionary, where: Callable) -> bool:
	_builder = builder
	which = which_one
	rows = MacroSpecs.rows_of(which)
	fields = (MacroSpecs.wholes(the_fields) as Dictionary).duplicate(true)
	where_now = where
	var right := WIDTH - LEFT
	# The pages: the Options window has one per table, each behind a tab
	# (all of them at once are taller than the smallest view, 800x600);
	# the others have one.
	var starts: Array = [0]
	if MacroSpecs.TABBED.has(which):
		starts = []
		for i in rows.size():
			if String(rows[i]["kind"]) == "section":
				starts.append(i)
	var rows_top := TOP + (TAB_H + 6.0 if starts.size() > 1 else 0.0)
	var tallest := 0.0
	for p in starts.size():
		var end: int = starts[p + 1] if p + 1 < starts.size() else rows.size()
		var h := 0.0
		for i in range(starts[p], end):
			h += _row_height(rows[i], right)
		tallest = maxf(tallest, h)
	var height := rows_top + tallest + NOTE_H + BotWindow.SMALL_BUTTON_SIZE.y + BUTTONS_GAP + BotWindow.FRAME_BOTTOM + 14.0
	if not build_frame(builder, Vector2(WIDTH, height), title, "MacroForm"):
		return false
	var tab_x := LEFT
	for p in starts.size():
		var end: int = starts[p + 1] if p + 1 < starts.size() else rows.size()
		var page := Control.new()
		page.name = "MacroPage%d" % p
		page.size = size
		page.mouse_filter = Control.MOUSE_FILTER_IGNORE
		page.visible = p == 0
		panel_root.add_child(page)
		_pages.append(page)
		_into = page
		var y := rows_top
		var section := -1
		for i in range(starts[p], end):
			var row: Dictionary = rows[i]
			var kind := String(row["kind"])
			if kind == "section":
				section = i
			elif kind == "heading":
				section = -1
			var indent := INDENT if section >= 0 and kind != "section" else 0.0
			_controls.append(_build_row(i, row, Vector2(LEFT + indent, y), right))
			y += _row_height(row, right)
		if starts.size() > 1:
			var words := _words(rows[starts[p]])
			var w := maxf(TAB_MIN_W, text_width(words) + 16.0)
			_tabs.append(tab(panel_root, "MacroTab%d" % p, Rect2(tab_x, TOP, w, TAB_H), words, p == 0))
			var index := p
			(_tabs[p] as BaseButton).pressed.connect(func() -> void: show_tab(index))
			tab_x += w + 2.0
	_into = panel_root
	var y := rows_top + tallest
	_note = label(panel_root, NOTE_NODE, Rect2(LEFT, y + 2.0, right - LEFT, NOTE_H), "")
	_note.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_note.clip_text = false
	_note.max_lines_visible = 2
	_note.add_theme_color_override("font_color", HEADING_COLOUR)
	var by := y + NOTE_H + 4.0
	var gap := 8.0
	var bx := WIDTH / 2.0 - BotWindow.SMALL_BUTTON_SIZE.x - gap / 2.0
	var save := small_button(panel_root, SAVE_NODE, text_of(MacroSpecs.SAVE_KEY, "Save"), Vector2(bx, by))
	var cancel := small_button(panel_root, CANCEL_NODE, text_of(MacroSpecs.CANCEL_KEY, "Cancel"), Vector2(bx + BotWindow.SMALL_BUTTON_SIZE.x + gap, by))
	if save == null or cancel == null:
		return false
	save.pressed.connect(_on_save)
	cancel.pressed.connect(close)
	_settle()
	return true

## Shows page `index` and lights its tab.
func show_tab(index: int) -> void:
	for p in _pages.size():
		_pages[p].visible = p == index
	for p in _tabs.size():
		set_tab(_tabs[p], p == index)

func page_shown() -> int:
	for p in _pages.size():
		if _pages[p].visible:
			return p
	return -1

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
			choices.append(["", "%s (as written)" % str(MacroSpecs.whole(v)), MacroSpecs.whole(v)])
	return choices

func _area_labels() -> Array:
	var out: Array = [text_of("UIIT_STT_SRO_MACRO_AUTO_HUNTING_IMMEDIATELY", "All")]
	for r in MacroSpecs.RANGES:
		out.append(text_of("UIIT_STT_SRO_MACRO_AUTO_HUNTING_AREA_%dM" % (int(r) / 10), "%d m" % r))
	var area: Variant = MacroSpecs.get_at(fields, "hunt.area")
	if area is Dictionary and area.get("radius") != null and not MacroSpecs.RANGES.has(MacroSpecs.whole(area["radius"])):
		out.append("%s m (as written)" % str(MacroSpecs.whole(area["radius"])))
	return out

## Whether the area is written in the map's own units (x and z), which this
## window leaves as it is.
func _area_in_map_units() -> bool:
	var area: Variant = MacroSpecs.get_at(fields, "hunt.area")
	return area is Dictionary and area.get("z") != null

func _row_height(row: Dictionary, right: float) -> float:
	var x := LEFT + LABEL_W
	match String(row["kind"]):
		"heading":
			return 20.0
		"check", "section":
			return 22.0
		"members":
			var places := flow(_choice_words(row), Vector2(x, 0), right, PITCH)
			return float(places[-1]) + 4.0
		"radio":
			var places := flow(_choice_words({"choices": _radio_choices(row)}), Vector2(x, 0), right, PITCH)
			return float(places[-1]) + 4.0
		"area":
			if _area_in_map_units():
				return ROW_H * 2.0
			var places := flow(_area_labels(), Vector2(x, 0), right, PITCH)
			return float(places[-1]) + 4.0 + ROW_H
	return ROW_H

func _build_row(i: int, row: Dictionary, at: Vector2, right: float) -> Dictionary:
	var kind := String(row["kind"])
	var path := String(row.get("path", ""))
	var name := "MacroRow%d" % i
	var x := LEFT + LABEL_W
	var v: Variant = MacroSpecs.get_at(fields, path) if path != "" else null
	match kind:
		"heading":
			label(_into, name, Rect2(at.x, at.y + 2.0, right - at.x, 16.0), _words(row), HEADING_COLOUR)
			return {}
		"section":
			var box := check_box(_into, name, at + Vector2(0, 2), _words(row), fields.get(path) is Dictionary)
			(_into.get_node(name + "Text") as Label).add_theme_color_override("font_color", HEADING_COLOUR)
			return {"box": box}
		"check":
			var on := bool(v) if v != null else bool(row.get("default", false))
			return {"box": check_box(_into, name, at + Vector2(0, 2), _words(row), on)}
		"members":
			label(_into, name + "Label", Rect2(at.x, at.y + 3.0, x - at.x - 4.0, 16.0), _words(row))
			var on: Array = []
			for c in row["choices"]:
				if bool(row.get("flags", false)):
					on.append(MacroSpecs.get_at(fields, String(c[2])) == true)
				else:
					on.append(v is Array and (v as Array).has(c[2]))
			return {"boxes": check_row(_into, name, Vector2(x, at.y + 2.0), _choice_words(row), on, right, PITCH)[0]}
		"radio":
			label(_into, name + "Label", Rect2(at.x, at.y + 3.0, x - at.x - 4.0, 16.0), _words(row))
			var choices := _radio_choices(row)
			var current: Variant = v if v != null else row.get("default")
			var chosen := -1
			for j in choices.size():
				if MacroSpecs.same(choices[j][2], current):
					chosen = j
			var made := radio_row(_into, name, Vector2(x, at.y + 2.0), _choice_words({"choices": choices}), chosen, right, PITCH)
			return {"radios": made[0], "choices": choices}
		"area":
			label(_into, name + "Label", Rect2(at.x, at.y + 3.0, x - at.x - 4.0, 16.0), _words(row))
			if _area_in_map_units():
				var l := label(_into, name + "Note", Rect2(x, at.y + 3.0, right - x, ROW_H * 2.0 - 4.0),
					"Set in the map's own units (x and z): change it on the Profile page.")
				l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
				l.clip_text = false
				return {"kept": true}
			var area: Dictionary = v if v is Dictionary else {}
			var chosen := 0
			if area.get("radius") != null:
				var r: Variant = MacroSpecs.whole(area["radius"])
				chosen = MacroSpecs.RANGES.find(r) + 1 if MacroSpecs.RANGES.has(r) else MacroSpecs.RANGES.size() + 1
			var made := radio_row(_into, name, Vector2(x, at.y + 2.0), _area_labels(), chosen, right, PITCH)
			var y2: float = at.y + float(made[1]) + 4.0
			label(_into, name + "XLabel", Rect2(x, y2 + 3.0, 14.0, 16.0), "X")
			var ex := edit_line(_into, name + "X", Rect2(x + 14.0, y2, NUMBER_W + 8.0, 20.0), MacroSpecs.shown("number", area.get("x")))
			label(_into, name + "YLabel", Rect2(x + 92.0, y2 + 3.0, 14.0, 16.0), "Y")
			var ey := edit_line(_into, name + "Y", Rect2(x + 106.0, y2, NUMBER_W + 8.0, 20.0), MacroSpecs.shown("number", area.get("y")))
			var here := small_button(_into, name + "Here", HERE, Vector2(right - BotWindow.SMALL_BUTTON_SIZE.x, y2 - 2.0))
			if here != null:
				here.pressed.connect(func() -> void: _put_here(ex, ey))
			return {"radios": made[0], "x": ex, "y": ey, "radius": area.get("radius")}
	# A field: number, text, names, ids, stock.
	label(_into, name + "Label", Rect2(at.x, at.y + 4.0, x - at.x - 4.0, 16.0), _words(row))
	var w := NUMBER_W + 8.0 if kind == "number" else right - x
	var shown_text := MacroSpecs.shown(kind, v)
	if kind == "text" and v != null and MacroSpecs.same(v, row.get("default")):
		shown_text = String(v)
	var e := edit_line(_into, name, Rect2(x, at.y + 1.0, w, 20.0), shown_text)
	if row.has("unit"):
		label(_into, name + "Unit", Rect2(x + w + 6.0, at.y + 4.0, right - x - w - 6.0, 16.0), String(row["unit"]))
	return {"edit": e}

## Here: where the character stands, as the minimap shows it.
func _put_here(ex: CifEdit, ey: CifEdit) -> void:
	var at: Variant = where_now.call() if where_now.is_valid() else null
	if at == null:
		say("The minimap shows no X and Y here (a dungeon): type them.")
		return
	ex.text = str(int(at.x))
	ey.text = str(int(at.y))
	say("")

## A line under the rows: why Save did not save, or what happened.
func say(line: String) -> void:
	if _note != null:
		_note.text = line
		HelpTips.set_tip(_note, line)

func note() -> String:
	return _note.text if _note != null else ""

## The keys the window's controls say: a Dictionary, or a String saying
## which row is wrong.
func collect() -> Variant:
	var out: Dictionary = fields.duplicate(true)
	var sections: Array = []
	for i in rows.size():
		var row: Dictionary = rows[i]
		var c: Dictionary = _controls[i]
		var path := String(row.get("path", ""))
		match String(row["kind"]):
			"heading":
				pass
			"section":
				sections.append([path, MacroParts.is_on(c["box"])])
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
					return "%s: the centre's X and Y are needed (Here takes where the character stands)." % _words(row)
				MacroSpecs.set_at(out, path, {"x": int(tx), "y": int(ty), "radius": radius})
			_:
				var kind := String(row["kind"])
				var got := MacroSpecs.parsed(kind, (c["edit"] as CifEdit).text)
				if not bool(got[0]):
					return "%s: %s." % [_words(row), String(got[1])]
				var value: Variant = got[1]
				if row.has("default") and MacroSpecs.same(value, row["default"]):
					value = null
				MacroSpecs.set_at(out, path, value)
	# A section's box decides its table: off takes it away, whatever its
	# rows say; on keeps it, empty when none of its rows is set.
	for s in sections:
		if bool(s[1]):
			if not (out.get(s[0]) is Dictionary):
				out[s[0]] = {}
		else:
			out.erase(s[0])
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
