extends RefCounted
class_name MacroSkills

## Round 922 (OURS): the Auto-Skills settings. The character's acquired
## skills on the left (UIIT_STT_SRO_MACRO_AUTO_SKILL_MASTER_SKILL), the
## skills to use on the right: the attack skills Auto-Hunt casts in turn
## (the profile's hunt.skills, UIIT_STT_SRO_MACRO_AUTO_SKILL_ATTACK_OPTION)
## and the buffs it keeps up (buffs.skills, ..._BUFF_OPTION). A skill is put
## in by its name, as the game shows it: the bot then casts the highest
## level of it the character knows (oBot's SkillUse and SkillRef).
##
## Round 925: a page of the settings window (MacroForm's Auto-Skills tab)
## instead of a window of its own; it is built with the form's parts.
##
## Round 1187: an imbue is marked as one. It may be put in either list: the
## bot casts it in a fight, before the blows, and again when it ends (oBot's
## hunt), never as a buff to keep up while nothing is fought.

const ROW := 22.0
const ICON := 20.0
const KNOWN_ROWS := 12
const USE_ROWS := 5
const LIST_W := 220.0
const USE_W := 220.0
const KNOWN_NODE := "MacroKnownSkills"
const ATTACK_NODE := "MacroAttackSkills"
const BUFF_NODE := "MacroBuffSkills"
const SELECTED := Color(1.0, 0.85, 0.45, 0.28)

## A list of skills with their icons, a row picked by a click, and the
## chat's scroll bar when it holds more than it shows.
class SkillList extends Control:
	signal picked(index: int)
	const ROW_PX := 22.0
	var entries: Array = []
	var rows: Array[Control] = []
	var first := 0
	var selected := -1
	var scroll: HudChat.ChatScroll = null
	var _mark: ColorRect

	func lay() -> void:
		var top := maxi(0, entries.size() - rows.size())
		first = clampi(first, 0, top)
		for i in rows.size():
			var at := first + i
			var row := rows[i]
			var icon := row.get_node("Icon") as TextureRect
			var text := row.get_node("Name") as Label
			if at < entries.size():
				var e: Dictionary = entries[at]
				icon.texture = e.get("icon")
				text.text = String(e.get("label", ""))
				HelpTips.set_tip(row, String(e.get("tip", e.get("label", ""))))
			else:
				icon.texture = null
				text.text = ""
				HelpTips.set_tip(row, "")
		var shown := selected - first
		_mark.visible = selected >= 0 and shown >= 0 and shown < rows.size()
		if _mark.visible:
			_mark.position = rows[shown].position
		if scroll != null:
			scroll.visible = top > 0
			scroll.set_range(top, first)

	func pick(index: int) -> void:
		selected = index if index >= 0 and index < entries.size() else -1
		if selected >= 0 and (selected < first or selected >= first + rows.size()):
			first = selected - rows.size() + 1 if selected >= first + rows.size() else selected
		lay()
		picked.emit(selected)

	func set_entries(list: Array) -> void:
		entries = list
		if selected >= entries.size():
			selected = entries.size() - 1
		lay()

	func _gui_input(event: InputEvent) -> void:
		var mb := event as InputEventMouseButton
		if mb == null or not mb.pressed:
			return
		if mb.button_index == MOUSE_BUTTON_WHEEL_UP or mb.button_index == MOUSE_BUTTON_WHEEL_DOWN:
			first += -1 if mb.button_index == MOUSE_BUTTON_WHEEL_UP else 1
			lay()
			accept_event()
		elif mb.button_index == MOUSE_BUTTON_LEFT:
			var i := int(mb.position.y / ROW_PX)
			if i >= 0 and i < rows.size() and first + i < entries.size():
				pick(first + i)
			accept_event()

const IMBUE_TIP := "macro.imbue"

## Whether a skill's code is an imbue's. The game's table has 147 rows of a
## character's that a server takes for an imbue (action kind 3, activity 1,
## with a blow's damage): exactly those with GIGONGTA in their code (MEASURED).
static func is_imbue(basic_code: String) -> bool:
	return basic_code.contains("_GIGONGTA_")

static func _known_row(k: Dictionary) -> Dictionary:
	var name := String(k["name"])
	if bool(k.get("imbue", false)):
		return {"label": name + " (imbue)", "icon": k.get("icon"), "tip": Locale.t(IMBUE_TIP) % name}
	return {"label": name, "icon": k.get("icon")}

## The character's skills: [{"id", "ids" (every level's), "name", "icon",
## "imbue", "english" (where another skill has the same name)}].
var known: Array = []
## The lists as the page shows them: attack entries as the profile holds
## them (tables), buffs as bare names or ids; and as they were at the start.
var attack: Array = []
var buffs: Array = []
var _attack_at_start: Array = []
var _buffs_at_start: Array = []
var _parts: MacroParts
var _known_list: SkillList
var _attack_list: SkillList
var _buff_list: SkillList

## The page's height.
static func height() -> float:
	return maxf(20.0 + ROW * KNOWN_ROWS, (20.0 + ROW * USE_ROWS) * 2.0 + 10.0)

## Builds the page into `page` from `at`, `width` wide, with `parts`' art.
## False when a button cannot be made.
func build(parts: MacroParts, page: Control, at: Vector2, width: float, known_skills: Array, attack_now: Array, buffs_now: Array) -> bool:
	_parts = parts
	known = known_skills
	attack = MacroSpecs.wholes(attack_now.duplicate(true)) as Array
	buffs = MacroSpecs.wholes(buffs_now.duplicate(true)) as Array
	_attack_at_start = attack.duplicate(true)
	_buffs_at_start = buffs.duplicate(true)
	var right := at.x + width
	var use_x := right - USE_W
	var mid_x := at.x + LIST_W + (use_x - at.x - LIST_W - BotWindow.SMALL_BUTTON_SIZE.x) / 2.0
	parts.label(page, "KnownTitle", Rect2(at.x, at.y, LIST_W, 16.0), parts.text_of("UIIT_STT_SRO_MACRO_AUTO_SKILL_MASTER_SKILL", "Acquired Skills"), MacroParts.HEADING_COLOUR)
	_known_list = _list(page, KNOWN_NODE, Vector2(at.x, at.y + 20.0), LIST_W, KNOWN_ROWS)
	parts.label(page, "AttackTitle", Rect2(use_x, at.y, USE_W, 16.0), parts.text_of("UIIT_STT_SRO_MACRO_AUTO_SKILL_ATTACK_OPTION", "Configure Attack Skills"), MacroParts.HEADING_COLOUR)
	_attack_list = _list(page, ATTACK_NODE, Vector2(use_x, at.y + 20.0), USE_W, USE_ROWS)
	var buff_top := at.y + 20.0 + ROW * USE_ROWS + 10.0
	parts.label(page, "BuffTitle", Rect2(use_x, buff_top, USE_W, 16.0), parts.text_of("UIIT_STT_SRO_MACRO_AUTO_SKILL_BUFF_OPTION", "Configure Buff Skills"), MacroParts.HEADING_COLOUR)
	_buff_list = _list(page, BUFF_NODE, Vector2(use_x, buff_top + 20.0), USE_W, USE_ROWS)
	var pitch := floorf(ROW * USE_ROWS / 4.0)
	for spec in [["Attack", at.y + 20.0, "attack"], ["Buff", buff_top + 20.0, "buffs"]]:
		var y: float = spec[1]
		var which: String = spec[2]
		var add := parts.small_button(page, "Macro%sAdd" % spec[0], Locale.t("macro.add"), Vector2(mid_x, y))
		var remove := parts.small_button(page, "Macro%sRemove" % spec[0], Locale.t("macro.remove"), Vector2(mid_x, y + pitch))
		var up := parts.small_button(page, "Macro%sUp" % spec[0], Locale.t("macro.up"), Vector2(mid_x, y + pitch * 2.0))
		var down := parts.small_button(page, "Macro%sDown" % spec[0], Locale.t("macro.down"), Vector2(mid_x, y + pitch * 3.0))
		if add == null or remove == null or up == null or down == null:
			return false
		add.pressed.connect(func() -> void: add_selected(which))
		remove.pressed.connect(func() -> void: remove_selected(which))
		up.pressed.connect(func() -> void: move_selected(which, -1))
		down.pressed.connect(func() -> void: move_selected(which, 1))
	var known_rows: Array = []
	for k in known:
		known_rows.append(_known_row(k))
	_known_list.set_entries(known_rows)
	_relist()
	return true

## Whether the lists differ from what they were when the page was built.
func changed() -> bool:
	return attack != _attack_at_start or buffs != _buffs_at_start

## What the page says when it is shown.
func greeting() -> String:
	return Locale.t("macro.no_skills_yet") if known.is_empty() else ""

## Round 954: the character's skills arrived while the page is open: the
## acquired list is filled again; the lists chosen stay as they are.
func set_known(known_skills: Array) -> void:
	known = known_skills
	var known_rows: Array = []
	for k in known:
		known_rows.append(_known_row(k))
	_known_list.set_entries(known_rows)
	_relist()

func _list(page: Control, node_name: String, at: Vector2, width: float, count: int) -> SkillList:
	var frame_rect := Rect2(at - Vector2(2, 2), Vector2(width + 4.0, ROW * count + 4.0))
	if _parts._field_sec != null:
		_parts._part(page, _parts._field_sec, BotWindow.FIELD_TILE, node_name + "Tile", Rect2i(frame_rect))
		_parts._part(page, _parts._field_sec, BotWindow.FIELD_FRAME, node_name + "Frame", Rect2i(frame_rect))
	var list := SkillList.new()
	list.name = node_name
	list.position = at
	list.size = Vector2(width - MacroParts.BOX - 2.0, ROW * count)
	list.clip_contents = true
	list.mouse_filter = Control.MOUSE_FILTER_STOP
	page.add_child(list)
	list._mark = ColorRect.new()
	list._mark.name = "Selected"
	list._mark.color = SELECTED
	list._mark.size = Vector2(list.size.x, ROW)
	list._mark.mouse_filter = Control.MOUSE_FILTER_IGNORE
	list._mark.visible = false
	list.add_child(list._mark)
	for i in count:
		var row := Control.new()
		row.name = "Row%d" % i
		row.position = Vector2(0, ROW * i)
		row.size = Vector2(list.size.x, ROW)
		row.mouse_filter = Control.MOUSE_FILTER_PASS
		var icon := TextureRect.new()
		icon.name = "Icon"
		icon.position = Vector2(2, (ROW - ICON) / 2.0)
		icon.size = Vector2(ICON, ICON)
		icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon.stretch_mode = TextureRect.STRETCH_SCALE
		icon.mouse_filter = Control.MOUSE_FILTER_IGNORE
		row.add_child(icon)
		var name_label := _parts.label(row, "Name", Rect2(ICON + 6.0, 4.0, list.size.x - ICON - 8.0, 16.0))
		name_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		list.add_child(row)
		list.rows.append(row)
	var builder := _parts._builder
	var scroll := HudChat.ChatScroll.new()
	scroll.name = node_name + "Scroll"
	scroll.up_texture = builder.load_texture(HudChat.ARROW_UP_DDJ)
	scroll.down_texture = builder.load_texture(HudChat.ARROW_DOWN_DDJ)
	scroll.bar_texture = builder.load_texture(HudChat.SCROLL_BAR_DDJ)
	scroll.thumb_texture = builder.load_texture(HudChat.SCROLL_THUMB_DDJ)
	scroll.length = ROW * count - HudChat.SCROLL_BUTTON.y * 3.0
	scroll.position = Vector2(at.x + width - MacroParts.BOX, at.y)
	scroll.size = Vector2(MacroParts.BOX, ROW * count)
	scroll.moved.connect(func(pos: int) -> void:
		list.first = pos
		list.lay())
	page.add_child(scroll)
	list.scroll = scroll
	return list

## The acquired skill an entry names, or {}: first the one whose own English
## name it is, where two skills share the name shown.
func _known_of(entry: Variant) -> Dictionary:
	var ref := MacroSpecs.skill_ref(entry)
	for k in known:
		if String(ref[1]) != "" and String(k.get("english", "")).to_lower() == String(ref[1]).to_lower():
			return k
	for k in known:
		if int(ref[0]) >= 0 and (int(k["id"]) == int(ref[0]) or (k.get("ids", PackedInt64Array()) as PackedInt64Array).has(int(ref[0]))):
			return k
		if String(ref[1]) != "" and MacroNames.same_skill(String(k["name"]), String(ref[1])):
			return k
	return {}

func _row_of(entry: Variant) -> Dictionary:
	var ref := MacroSpecs.skill_ref(entry)
	var k := _known_of(entry)
	var text := String(k["name"]) if not k.is_empty() else (String(ref[1]) if String(ref[1]) != "" else "#%d" % int(ref[0]))
	var tip := text
	if k.is_empty():
		tip += " (%s)" % Locale.t("macro.not_known")
		if not known.is_empty():
			text += " (%s)" % Locale.t("macro.not_learned")
	elif bool(k.get("imbue", false)):
		text = String(_known_row(k)["label"])
		tip = String(_known_row(k)["tip"])
	if entry is Dictionary and entry.get("reuse_seconds") != null:
		tip += ", " + Locale.t("macro.reused", {"seconds": str(MacroSpecs.whole(entry["reuse_seconds"]))})
	return {"label": text, "icon": k.get("icon") if not k.is_empty() else null, "tip": tip}

func _relist() -> void:
	var a: Array = []
	for e in attack:
		a.append(_row_of(e))
	_attack_list.set_entries(a)
	var b: Array = []
	for e in buffs:
		b.append(_row_of(e))
	_buff_list.set_entries(b)

func _list_of(which: String) -> Array:
	return attack if which == "attack" else buffs

func _view_of(which: String) -> SkillList:
	return _attack_list if which == "attack" else _buff_list

func _say(line: String) -> void:
	if _parts != null and _parts.has_method("say"):
		_parts.call("say", line)

## A skill's name as a profile holds it: the English one, which holds in every
## language; where two skills share this one, `own` (the skill's), or as it is.
static func written_name(name: String, own := "") -> String:
	if own != "":
		return own
	var english := MacroNames.english(name, MacroNames.skills)
	return english[0] if english.size() == 1 else name

## Puts the acquired skill picked on the left into a list, by its name.
func add_selected(which: String) -> void:
	var i := _known_list.selected
	if i < 0 or i >= known.size():
		_say(Locale.t("macro.pick_first"))
		return
	var k: Dictionary = known[i]
	var list := _list_of(which)
	for e in list:
		if not _known_of(e).is_empty() and _known_of(e)["id"] == k["id"]:
			_say(Locale.t("macro.in_list", {"skill": String(k["name"])}))
			return
	var name := written_name(String(k["name"]), String(k.get("english", "")))
	if which == "attack":
		list.append({"name": name} if name != "" else {"id": int(k["id"])})
	else:
		list.append(name if name != "" else int(k["id"]))
	_say("")
	_relist()
	_view_of(which).pick(list.size() - 1)

func remove_selected(which: String) -> void:
	var view := _view_of(which)
	var list := _list_of(which)
	if view.selected < 0 or view.selected >= list.size():
		return
	list.remove_at(view.selected)
	_relist()

func move_selected(which: String, by: int) -> void:
	var view := _view_of(which)
	var list := _list_of(which)
	var i := view.selected
	var j := i + by
	if i < 0 or i >= list.size() or j < 0 or j >= list.size():
		return
	var e: Variant = list[i]
	list[i] = list[j]
	list[j] = e
	_relist()
	view.pick(j)

func known_list() -> SkillList:
	return _known_list

func attack_list() -> SkillList:
	return _attack_list
