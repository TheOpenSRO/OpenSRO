extends SceneTree

## Round 922 (OURS), round 925: the Macro window -- the Bot window's Macro
## page (the original macro's rows: a name, a switch, Options), its one
## settings window (MacroForm, a tab per section, MacroSkills its skills
## tab), the Macro icon (MacroIcon), the Action window's Macro button, and
## BotBuiltin's profile-by-keys calls -- without the library: a stand-in
## whose "TOML" is JSON (MacroBot), so the file a change writes can be read
## back here.
##
## Without an archive: MacroSpecs' key paths, fields, pages and sections,
## the title, the comment test, BotBuiltin's calls with and without a
## library that has them, drinks_potions, the Action button's slot, and the
## action's plan. With the box's archive: the page's rows, switches and
## badges from the example and from a file, a switch off and on again, the
## settings window taking the Macro window's place and giving it back, the
## Auto-Potion tab with a wrong number and a right one, the Auto-Hunt tab
## with its range, Here, its resurrection and a profile the library refuses,
## the skills tab (add, order, take away, the switch), the Auto-Pickup,
## Return to town and Auto-Party tabs, what a switched-off section keeps, a
## Profile page with unsaved changes, a library without the calls, Escape and
## the icon's click while the settings are open, and the icon (its slot
## beside the chest, its size, the mouse's effects, its click, its glow).
##
##   godot --headless --path client --script res://scripts/bot/bot_macro_test.gd

const T := preload("res://scripts/bot/bot_bridge_test.gd")
const B := preload("res://scripts/bot/bot_builtin_test.gd")
const P := preload("res://scripts/bot/bot_bridge_proto.gd")
const MEDIA := "/opt/sro-files/client/Media.pk2"
const PROFILE := "user://r922_macro_test.toml"
const REFUSE := "REFUSE"

## The library with the profile-by-keys calls; its profile text is JSON.
## The example's keys are what oBot's own example sets on.
class MacroBot:
	extends B.FakeBot
	var fields_calls := 0
	var text_calls := 0
	func profile_fields(text: String) -> String:
		fields_calls += 1
		if text == example:
			return JSON.stringify({"fields": {"hunt": {"monsters": "any"}, "loot": {}, "potions": {"health_below": 60, "mana_below": 30}}})
		var v: Variant = JSON.parse_string(text)
		if v is Dictionary:
			return JSON.stringify({"fields": v})
		return JSON.stringify({"error": "the stand-in reads JSON only"})
	func profile_text(fields: String) -> String:
		text_calls += 1
		return JSON.stringify({"text": fields})
	func check_profile(text: String, media: String, data: String) -> String:
		if text.contains(REFUSE):
			return "the profile: the stand-in refuses this."
		return super.check_profile(text, media, data)

var _failures := 0
var _now := 100000

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok   ", msg)
	else:
		_failures += 1
		print("FAIL ", msg)

func _initialize() -> void:
	await _run()
	OBotLibrary.override = null
	_rm()
	if _failures == 0:
		print("ALL PASS")
	else:
		print("%d FAILURES" % _failures)
	quit(1 if _failures > 0 else 0)

func _run() -> void:
	await process_frame
	_test_specs()
	_test_title_and_comments()
	_test_calls()
	_test_action()
	if not FileAccess.file_exists(MEDIA):
		print("SKIP the window checks (no %s)" % MEDIA)
		return
	var pk2 := Pk2Reader.open(MEDIA)
	_check(pk2 != null, "Media.pk2 opens")
	if pk2 == null:
		return
	root.size = Vector2i(1280, 720)
	_builder = UiBuilder.new(pk2, null)
	await _test_page()
	await _test_swap()
	await _test_potion_tab()
	await _test_hunt_tab()
	await _test_training_place()
	await _test_skills()
	await _test_skills_arrive()
	await _test_characters()
	await _test_other_tabs()
	await _test_blocked()
	await _test_escape()
	await _test_icon()
	await _test_known_skills()
	await _test_go_row()

# --- stand-ins ------------------------------------------------------------------

var _net: B.Net
var _world: T.FakeWorld
var _hud: T.FakeHud
var _b: BotBuiltin
var _old := false
var _builder: UiBuilder
var _panels: Node
var _win: BotWindow

func _make() -> Object:
	return B.FakeBot.new() if _old else MacroBot.new()

func _rm() -> void:
	DirAccess.remove_absolute(ProjectSettings.globalize_path(PROFILE))

func _write(v: Dictionary) -> void:
	var f := FileAccess.open(PROFILE, FileAccess.WRITE)
	f.store_string(JSON.stringify(v))
	f.close()

func _disk() -> String:
	return FileAccess.get_file_as_string(PROFILE) if FileAccess.file_exists(PROFILE) else "<none>"

## The saved profile's keys, numbers made whole ({} with no file).
func _saved() -> Dictionary:
	var v: Variant = JSON.parse_string(_disk()) if FileAccess.file_exists(PROFILE) else {}
	return MacroSpecs.wholes(v) if v is Dictionary else {}

func _setup(old: bool = false) -> void:
	_old = old
	_net = B.Net.new()
	_world = T.FakeWorld.new()
	_hud = T.FakeHud.new()
	_world._hud_panels = _hud
	_world._ground_items = T.FakeGround.new()
	_world._hud_player_info = T.FakeInfo.new()
	root.add_child(_net)
	OBotLibrary.override = true
	BotBuiltin.apply(_net)
	_b = _net.bot_builtin
	_b.world_override = _world
	_b.make_bot = _make
	_b.profile_path = PROFILE
	_b.set_process(false)
	_rm()

func _teardown() -> void:
	if _panels != null:
		root.remove_child(_panels)
		_panels.free()
		_panels = null
		_win = null
	root.remove_child(_net)
	_world.player.free()
	_world.free()
	_hud.free()
	_net.free()
	OBotLibrary.override = null
	_rm()

func _open() -> void:
	var panels_script: GDScript = load("res://scripts/ui/hud/hud_panels.gd")
	_panels = panels_script.new(_builder)
	_panels.set("bot_builtin", _b)
	root.add_child(_panels)
	_win = _panels.call("open_bot_window") as BotWindow
	for i in 3:
		await process_frame

func _node(n: String) -> Control:
	return _win.find_child(n, true, false) as Control if _win != null else null

func _box(which: String) -> BaseButton:
	return _node(BotWindow.MACRO_BOX_NODE + which) as BaseButton

## Options on a row: the settings window it opens (null for none).
func _configure(which: String) -> MacroForm:
	(_node(BotWindow.MACRO_CONFIGURE_NODE + which) as BaseButton).pressed.emit()
	return _win.settings_window() as MacroForm

func _in(w: Node, n: String) -> Control:
	return w.find_child(n, true, false) as Control

func _press_in(w: Node, n: String) -> void:
	(_in(w, n) as BaseButton).pressed.emit()

## A row's edit line by its key's path.
func _edit(form: MacroForm, path: String) -> LineEdit:
	return _in(form, "MacroRow_" + path.replace(".", "_")) as LineEdit

func _tick(form: MacroForm, path: String) -> BaseButton:
	return _in(form, "MacroRow_" + path.replace(".", "_")) as BaseButton

func _group(form: MacroForm, table: String) -> BaseButton:
	return _in(form, "MacroGroup_" + table) as BaseButton

# --- without an archive -----------------------------------------------------------

func _test_specs() -> void:
	var f := {"hunt": {"monsters": "any", "area": {"x": 1.0, "y": 2.0, "radius": 30.0}}}
	_check(MacroSpecs.get_at(f, "hunt.area.radius") == 30.0 and MacroSpecs.get_at(f, "hunt.skills") == null and MacroSpecs.get_at(f, "loot.by") == null,
		"get_at walks the tables and gives null for what is not there")
	MacroSpecs.set_at(f, "loot.by", "pet")
	MacroSpecs.set_at(f, "hunt.monsters", null)
	MacroSpecs.set_at(f, "town.npc", null)
	_check(f["loot"] == {"by": "pet"} and not f["hunt"].has("monsters") and not f.has("town"),
		"set_at makes the tables on the way; null takes a key away and makes nothing")
	_check(MacroSpecs.wholes({"a": [60.0, 1.5], "b": {"c": 2.0}}) == {"a": [60, 1.5], "b": {"c": 2}} and typeof(MacroSpecs.whole(60.0)) == TYPE_INT,
		"numbers JSON reads as fractions are whole again, fractions stay")
	_check(MacroSpecs.parsed("number", " 45 ") == [true, 45] and MacroSpecs.parsed("number", "") == [true, null] and not bool(MacroSpecs.parsed("number", "4x")[0])
		and not bool(MacroSpecs.parsed("number", "-3")[0]), "a number field: a whole number, empty for none; a word or below zero is refused")
	_check(MacroSpecs.parsed("names", "Mangyang, , Ishade ") == [true, ["Mangyang", "Ishade"]] and MacroSpecs.parsed("names", " ") == [true, null],
		"a names field: the names between the commas")
	_check(MacroSpecs.parsed("ids", "4, 9") == [true, [4, 9]] and not bool(MacroSpecs.parsed("ids", "4, x")[0]), "an ids field: numbers only")
	_check(MacroSpecs.parsed("stock", "4:50:200, 5:10:20") == [true, [{"item": 4, "at_least": 50, "up_to": 200}, {"item": 5, "at_least": 10, "up_to": 20}]]
		and not bool(MacroSpecs.parsed("stock", "4:50")[0]), "a stock field: id:under:up to entries")
	_check(MacroSpecs.shown("stock", [{"item": 4.0, "at_least": 50.0, "up_to": 200.0}]) == "4:50:200" and MacroSpecs.shown("ids", [4.0, 9.0]) == "4, 9"
		and MacroSpecs.shown("number", 60.0) == "60" and MacroSpecs.shown("text", null) == "", "and a value is shown as it is typed")
	_check(MacroSpecs.same(5, 5.0) and not MacroSpecs.same(null, 0) and MacroSpecs.same(null, null) and not MacroSpecs.same("5", 5), "same(): 5 is 5.0, nothing is not zero")
	# The small window's sections.
	var g := {"hunt": {"monsters": "any", "skills": [{"name": "A"}]}, "buffs": {"skills": ["B"]}, "potions": {"health_below": 50}, "party": {"accept": "friends"}}
	var stash := {}
	_check(MacroSpecs.section_on(g, "potion") and MacroSpecs.section_on(g, "hunt") and MacroSpecs.section_on(g, "skills") and MacroSpecs.section_on(g, "party"),
		"the four sections are on")
	MacroSpecs.set_section(g, "skills", false, stash)
	_check(not MacroSpecs.section_on(g, "skills") and not g.has("buffs") and not g["hunt"].has("skills") and stash["skills"] == {"attack": [{"name": "A"}], "buffs": ["B"]},
		"the skills off: both lists go, and are kept")
	_check(MacroSpecs.set_section(g, "skills", true, stash) and g["hunt"]["skills"] == [{"name": "A"}] and g["buffs"]["skills"] == ["B"] and not stash.has("skills"),
		"and on again they are back")
	MacroSpecs.set_section(g, "potion", false, stash)
	_check(not g.has("potions") and stash["potions"] == {"health_below": 50}, "the potions off: the table goes and is kept")
	_check(MacroSpecs.set_section(g, "potion", true, stash) and g["potions"] == {"health_below": 50} and not stash.has("potions"), "and on again: the same settings")
	MacroSpecs.set_section(g, "party", false, stash)
	_check(not g.has("party") and MacroSpecs.set_section(g, "party", true, stash) and g["party"] == {"accept": "friends"}, "the party off and on again: the same settings")
	var fresh := {}
	_check(MacroSpecs.set_section(fresh, "potion", true, {}) and fresh == {"potions": {"health_below": 60, "mana_below": 30}}, "on with nothing kept: the example's values")
	var h := {}
	MacroSpecs.set_section(h, "hunt", true, {})
	_check(h == {"hunt": {"monsters": "any"}}, "Auto-Hunt on with nothing kept: any monster (%s)" % str(h))
	# NEGATIVE: what needs choosing cannot come on with nothing kept.
	_check(not MacroSpecs.set_section({}, "skills", true, {}), "the skills on with nothing kept: refused (they need choosing)")
	_check(not MacroSpecs.set_section({}, "party", true, {}), "the party on with nothing kept: refused (its settings are chosen first)")
	_check(not MacroSpecs.set_section({}, "skills", true, {"skills": {"attack": [{"name": "A"}]}}), "attack skills kept but no [hunt]: refused")
	var ps := {}
	MacroSpecs.put_skills(ps, [{"name": "A"}], ["B"])
	_check(ps == {"hunt": {"monsters": "any", "skills": [{"name": "A"}]}, "buffs": {"skills": ["B"]}}, "put_skills: the attack skills make a [hunt] when there is none")
	MacroSpecs.put_skills(ps, [], [])
	_check(ps == {"hunt": {"monsters": "any"}}, "and empty lists take both away (%s)" % str(ps))
	_check(MacroSpecs.skill_ref({"id": 7.0, "reuse_seconds": 2.0}) == [7, ""] and MacroSpecs.skill_ref({"name": "Blade Force"}) == [-1, "Blade Force"]
		and MacroSpecs.skill_ref(9.0) == [9, ""] and MacroSpecs.skill_ref("Iron Skin") == [-1, "Iron Skin"], "a skill entry by id or name, a table or bare")
	# Every row of every page names a kind the form builds and a key; no two
	# rows share a node name; a table's group names a table its rows are in.
	var kinds := ["check", "number", "text", "names", "ids", "stock", "members", "radio", "area"]
	var bad: Array = []
	var names := {}
	var tabs: Array = []
	for t in MacroSpecs.TABS:
		tabs.append(String(t[0]))
		for column in MacroSpecs.page(String(t[0])):
			for group in column:
				var table := String(group.get("path", ""))
				for row in group["rows"]:
					var path := String(row.get("path", ""))
					if not kinds.has(String(row["kind"])) or path == "" or names.has(MacroSpecs.row_node(row)) \
							or (table != "" and not (path == table or path.begins_with(table + "."))):
						bad.append(row)
					names[MacroSpecs.row_node(row)] = true
	_check(bad.is_empty(), "every row is of a kind the form builds, with a key of its group's table and a name of its own (%s)" % str(bad))
	var sections: Array = []
	for s in MacroSpecs.SECTIONS:
		sections.append(String(s[0]))
	_check(sections == ["potion", "skills", "hunt", "party"] and tabs == ["potion", "skills", "hunt", "pickup", "town", "party"],
		"four rows, six tabs, and every row's Options has a tab")
	_check(MacroSpecs.page("skills").is_empty() and MacroSpecs.rows_of("potion").size() == 11, "the skills tab is MacroSkills'; Auto-Potion has eleven settings")

func _test_title_and_comments() -> void:
	var server := ClientSettings.server_name().strip_edges()
	var want := "%s Macro" % server if server != "" else MacroSpecs.TITLE_FALLBACK
	_check(BotWindow.macro_title(null) == want, "the title is the server's name and Macro, or SRO Macro with none (%s)" % BotWindow.macro_title(null))
	_check(BotWindow._has_comments("# a\n[hunt]\n") and BotWindow._has_comments("[hunt]\nmonsters = \"any\" # all\n")
		and not BotWindow._has_comments("[hunt]\nmonsters = \"A # B\"\n") and not BotWindow._has_comments("[hunt]\n"),
		"a comment is a # outside a string")

func _test_calls() -> void:
	_setup()
	_check(_b.can_edit_fields(), "a library with the two calls: the profile can be edited by its keys")
	var got := _b.profile_fields("{\"hunt\": {\"monsters\": \"any\"}}")
	_check(got.get("fields") == {"hunt": {"monsters": "any"}}, "profile_fields: the keys (%s)" % str(got))
	_check(_b.profile_fields("[hunt").has("error"), "a text it cannot read: an error, no keys")
	var text := _b.profile_text({"potions": {"health_below": 45}})
	_check(text.has("text") and JSON.parse_string(String(text["text"])) is Dictionary, "profile_text: a text from the keys")
	_check(not _b.drinks_potions(), "off: the bot drinks nothing")
	_b.state = BotBuiltin.State.ON
	_b.behaviours = PackedStringArray(["hunt", "protect"])
	_check(_b.drinks_potions(), "on with its protect behaviour: it drinks, and the game's Auto Potion steps aside")
	_b.behaviours = PackedStringArray(["hunt"])
	_check(not _b.drinks_potions(), "on with no [potions]: it does not, and the game's Auto Potion goes on")
	_b.state = BotBuiltin.State.OFF
	_teardown()
	_setup(true)
	_check(not _b.can_edit_fields() and _b.profile_fields("x").has("error") and _b.profile_text({}).has("error"),
		"NEGATIVE: an older library without the calls: no keys, no text, and nothing called")
	_teardown()

func _test_action() -> void:
	_check(ActionCommands.plan(ActionCommands.MACRO) == {"kind": "macro"}, "the Macro button's action opens the Macro window")
	var panels_script: GDScript = load("res://scripts/ui/hud/hud_panels.gd")
	var rows: Array = []
	for s in [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 17]:
		var e := ActionWndData.Entry.new()
		e.id = 1000 + s
		e.section = ActionWndData.SECTION_CONTROL
		e.slot = s
		rows.append(e)
	var m: ActionWndData.Entry = panels_script.call("macro_action_entry", rows, "X Macro")
	_check(m != null and m.slot == 16 and m.id == ActionCommands.MACRO and m.icon == MacroIcon.ART and m.text_key == "X Macro"
		and m.section == ActionWndData.SECTION_CONTROL and m.control_id() == 116, "the Macro button takes the free slot 16 of the first section, with the icon's art")
	var taken := rows.duplicate()
	var e16 := ActionWndData.Entry.new()
	e16.id = 1100
	e16.section = ActionWndData.SECTION_CONTROL
	e16.slot = 16
	taken.append(e16)
	_check(panels_script.call("macro_action_entry", taken, "X") == null, "NEGATIVE: a full section: no button")
	taken.remove_at(3)
	var m3: ActionWndData.Entry = panels_script.call("macro_action_entry", taken, "X")
	_check(m3 != null and m3.slot == 3, "16 and 17 taken: the first free slot from 0")
	rows.append(m)
	_check(panels_script.call("macro_action_entry", rows, "X") == null, "NEGATIVE: the rows have it already: no second one")

# --- the window ---------------------------------------------------------------------

func _test_page() -> void:
	_setup()
	await _open()
	var st := _win.macro_state()
	_check(st["page"] == "macro" and st["title"] == BotWindow.macro_title(_builder) and _win.size == BotWindow.SIZE,
		"the window opens on its Macro page, titled %s" % st["title"])
	_check(st["ready"] and st["boxes"] == {"potion": true, "skills": false, "hunt": true, "party": false},
		"no file: the switches are the example's (potions and hunt on, no skills, no party) (%s)" % str(st["boxes"]))
	_check(st["badges"] == {"potion": "on", "skills": "off", "hunt": "on", "party": "off"}, "and their badges say on and off (%s)" % str(st["badges"]))
	_check(String(st["note"]).begins_with("This character has no profile yet") and _disk() == "<none>", "and it says so, and writes nothing")
	var names := []
	var captions := []
	for which in ["potion", "skills", "hunt", "party"]:
		names.append((_node("BotMacroName_" + which) as Label).text)
		var b := _node(BotWindow.MACRO_CONFIGURE_NODE + which) as BaseButton
		captions.append((b.get_node("ButtonLabel") as Label).text if b != null and b.get_node_or_null("ButtonLabel") != null else "<none>")
	_check(names == ["Auto-Potion", "Auto-Skills", "Auto-Hunt", "Auto-Party"] and captions == ["Options", "Options", "Options", "Options"],
		"four rows in the original's words, each with Options (%s, %s)" % [str(names), str(captions)])
	var inner := Rect2(Vector2(BotWindow.TEXT_X, 0), Vector2(BotWindow.SIZE.x - BotWindow.TEXT_X * 2.0, BotWindow.SIZE.y - BotWindow.FRAME_BOTTOM))
	var inside := true
	var bad: Array = []
	for which in ["potion", "skills", "hunt", "party"]:
		var frame := _node(BotWindow.MACRO_ROW_NODE + which)
		var fr := Rect2(frame.position, frame.size)
		for n in [BotWindow.MACRO_BOX_NODE + which, BotWindow.MACRO_CONFIGURE_NODE + which, "BotMacroName_" + which]:
			var c := _node(n)
			var r := Rect2(c.position, c.size)
			if not fr.encloses(r):
				inside = false
				bad.append([n, r, fr])
		if not inner.grow(0.5).encloses(fr):
			inside = false
			bad.append([which, fr])
	var note := _node(BotWindow.MACRO_NOTE_NODE)
	_check(inside and note.position.y + note.size.y <= BotWindow.SIZE.y - BotWindow.FRAME_BOTTOM,
		"each row's name, switch and Options lie in its frame, and the rows and the note in the window (%s)" % str(bad))
	# A switch off writes the profile without its table; on again puts it back.
	_box("potion").button_pressed = false
	var f := _saved()
	_check(not f.has("potions") and f.get("hunt") == {"monsters": "any"} and _win.macro_note().begins_with("Saved.") and _win.macro_state()["badges"]["potion"] == "off",
		"Auto-Potion off: the profile is saved without [potions], and its badge says off (%s)" % _disk())
	_check(_b.editor_disk == _disk(), "the Profile page's idea of the file follows")
	_box("potion").button_pressed = true
	_check(_saved().get("potions") == {"health_below": 60, "mana_below": 30} and _win.macro_state()["boxes"]["potion"], "on again: the same settings are back")
	_box("hunt").button_pressed = false
	_check(not _saved().has("hunt") and not _win.macro_state()["boxes"]["hunt"], "Auto-Hunt off: no [hunt]")
	_box("hunt").button_pressed = true
	# A file of the player's: the switches are its.
	_win.hide()
	_write({"potions": {"health_below": 70}, "buffs": {"skills": ["Iron Skin"]}, "party": {"accept": "friends"}})
	_panels.call("open_bot_window")
	await process_frame
	st = _win.macro_state()
	_check(st["boxes"] == {"potion": true, "skills": true, "hunt": false, "party": true} and String(st["note"]).begins_with("A change is saved at once"),
		"a saved file: the switches are the file's (%s)" % str(st["boxes"]))
	# NEGATIVE: the library refuses the text: nothing is written and the switch goes back.
	_write({"potions": {"health_below": 70}, "town": {"npc": REFUSE}})
	_win.macro_load()
	var before := _disk()
	_box("hunt").button_pressed = true
	_check(_disk() == before and not _win.macro_state()["boxes"]["hunt"] and _win.macro_note() == "Not saved: the profile: the stand-in refuses this.",
		"a profile the library refuses is not written, the switch goes back, and the note says why (%s)" % _win.macro_note())
	# NEGATIVE: a file the library cannot read.
	var fw := FileAccess.open(PROFILE, FileAccess.WRITE)
	fw.store_string("[hunt")
	fw.close()
	_win.macro_load()
	st = _win.macro_state()
	_check(not st["ready"] and String(st["note"]).begins_with("The saved profile cannot be read here") and (_box("potion") as BaseButton).disabled
		and (_node(BotWindow.MACRO_CONFIGURE_NODE + "hunt") as BaseButton).disabled, "a file it cannot read: the page says so, and nothing can be changed")
	_box("potion").button_pressed = true
	_check(_disk() == "[hunt", "and a switch pressed all the same writes nothing")
	_teardown()

## The settings window takes the Macro window's place and gives it back.
func _test_swap() -> void:
	_setup()
	await _open()
	var form := _configure("hunt")
	_check(form != null and form.name == BotWindow.SETTINGS_NODE and form.visible and form.get_parent() == _panels and not _win.visible,
		"Options opens the settings window in the Macro window's place: the Macro window hides")
	if form == null:
		_teardown()
		return
	var st := _win.macro_state()
	_check(st["settings"] == BotWindow.SETTINGS_NODE and st["settings_tab"] == "hunt" and (form.get_node("TitleBar") as Label).text == BotWindow.macro_title(_builder),
		"at the row's tab (%s), titled as the Macro window" % st["settings_tab"])
	_check(form.size.x <= 800.0 and form.size.y <= 600.0, "the window fits the least view, 800x600 (%s)" % form.size)
	# Every tab's groups lie inside the window, above the note.
	var note := _in(form, MacroForm.NOTE_NODE)
	var bad: Array = []
	var tabs: Array = []
	for t in MacroSpecs.TABS:
		_press_in(form, "MacroTab_" + String(t[0]))
		tabs.append(form.tab_shown())
		var page := _in(form, "MacroPage_" + String(t[0]))
		for c in page.get_children():
			var ctl := c as Control
			if ctl == null or not ctl.visible:
				continue
			var r := Rect2(ctl.position, ctl.size)
			if r.position.x < MacroForm.LEFT - 2.5 or r.end.x > form.size.x - MacroForm.LEFT + 2.5 or r.end.y > note.position.y + 0.5:
				bad.append([String(t[0]), String(ctl.name), r])
	_check(bad.is_empty(), "every tab's parts lie inside the window, above the note (%s)" % str(bad.slice(0, 4)))
	_check(tabs == ["potion", "skills", "hunt", "pickup", "town", "party"] and bool(_in(form, "MacroTab_party").get_meta("selected"))
		and not bool(_in(form, "MacroTab_potion").get_meta("selected")), "a tab shows its page and lights itself (%s)" % str(tabs))
	_check(MacroForm.tab_widths([80.0, 90.0], 200.0) == [80.0, 90.0] and MacroForm.tab_widths([80.0, 150.0, 200.0], 300.0) == [80.0, 110.0, 110.0],
		"tabs too wide for the window: the widest give way")
	_press_in(form, MacroForm.CANCEL_NODE)
	_check(_win.settings_window() == null and _win.visible and _disk() == "<none>", "Cancel: the settings window goes, the Macro window is back, nothing written")
	form = _configure("potion")
	(form.get_node("CloseButton") as BaseButton).pressed.emit()
	_check(_win.settings_window() == null and _win.visible, "its X does the same")
	_teardown()

func _test_potion_tab() -> void:
	_setup()
	await _open()
	var form := _configure("potion")
	if form == null:
		_check(false, "the settings window opens")
		_teardown()
		return
	var hp := _edit(form, "potions.health_below")
	var vigor := _edit(form, "potions.vigor_health_below")
	var pill := _tick(form, "potions.universal_pill")
	_check(form.tab_shown() == "potion" and hp != null and hp.text == "60" and vigor.text == "" and not pill.button_pressed,
		"Auto-Potion's tab shows the profile's values: HP 60, no vigor, no pill")
	hp.text = "6o"
	_press_in(form, MacroForm.SAVE_NODE)
	_check(form.visible and form.note().contains("is not a whole number") and _disk() == "<none>", "NEGATIVE: a word in a number: the window says so and nothing is written (%s)" % form.note())
	hp.text = "45"
	vigor.text = "30"
	pill.button_pressed = true
	_tick(form, "potions.pet_revival").button_pressed = true
	_group(form, "pets").button_pressed = true
	_edit(form, "pets.call").text = "9001"
	(_in(form, "MacroRow_pets0") as BaseButton).button_pressed = true
	_press_in(form, MacroForm.SAVE_NODE)
	await process_frame
	var f := _saved()
	_check(f.get("potions") == {"health_below": 45, "mana_below": 30, "vigor_health_below": 30, "universal_pill": true, "pet_revival": true}
		and f.get("pets") == {"call": [9001], "attack": true},
		"Save writes the profile: HP 45, vigor 30, the pill, the pet's resurrection, and the Summon Trigger's pet (%s)" % str(f))
	_check(_win.settings_window() == null and _win.visible and _win.macro_note().begins_with("Saved."), "the settings window closes and the Macro window is back, saying Saved")
	# Settings for Auto-Potion while it is switched off are kept, not written.
	_box("potion").button_pressed = false
	form = _configure("potion")
	_check(_edit(form, "potions.health_below").text == "45", "off: the tab shows the kept settings")
	_edit(form, "potions.mana_below").text = "25"
	_press_in(form, MacroForm.SAVE_NODE)
	_check(not _saved().has("potions") and _win.macro_note().contains("Kept for when it is switched on: Auto-Potion"),
		"saved while off: kept for the switch, not written (%s)" % _win.macro_note())
	_box("potion").button_pressed = true
	_check(int(_saved()["potions"]["mana_below"]) == 25, "and the switch on writes them")
	_teardown()

func _test_training_place() -> void:
	_setup()
	_write({"hunt":{"area":{"x":1,"z":10,"radius":500},"monsters":"Wolf"},"loot":{}})
	await _open()
	_win.hide()
	_panels.call("set_map_training", Vector2i(-32, 45))
	_check(_saved() == {"hunt":{"area":{"x":-32,"y":45,"radius":50},"monsters":"Wolf"},"loot":{}},
		"training place keeps settings and converts a world radius to minimap units")
	_panels.call("set_map_training", Vector2i(-400, 810), 0x8005)
	_check(_saved() == {"hunt":{"area":{"dungeon":0x8005,"x":-400,"z":810,"radius":500},"monsters":"Wolf"},"loot":{}},
		"dungeon training scopes the circle to its region, in world units")
	_check(not _b.is_busy() and not _win.visible, "setting a training place starts nothing")
	var before := _disk()
	_b.editor_loaded = true
	_b.editor_text = "draft"
	_panels.call("set_map_training", Vector2i(7, 8))
	_check(_disk() == before and _b.editor_text == "draft", "an unsaved edit blocks the map save")
	_teardown()

func _test_hunt_tab() -> void:
	_setup()
	await _open()
	_win.where_now = func() -> Variant: return Vector2i(100, -200)
	var form := _configure("hunt")
	if form == null:
		_check(false, "the settings window opens")
		_teardown()
		return
	_check(_edit(form, "hunt.monsters").text == "any", "the monsters field shows any")
	_edit(form, "hunt.monsters").text = "Mangyang"
	_press_in(form, "MacroRow_hunt_area2")
	_press_in(form, "MacroTab_party")
	_press_in(form, MacroForm.SAVE_NODE)
	_check(form.visible and form.note().contains("the centre's X and Y are needed") and form.tab_shown() == "hunt",
		"NEGATIVE: a range with no centre: the window says so, back on its tab (%s)" % form.note())
	_press_in(form, "MacroRow_hunt_areaHere")
	_check((_in(form, "MacroRow_hunt_areaX") as LineEdit).text == "100" and (_in(form, "MacroRow_hunt_areaY") as LineEdit).text == "-200",
		"Here puts the minimap's X and Y in")
	_tick(form, "hunt.berserk").button_pressed = true
	_press_in(form, "MacroRow_hunt_return_after_minutes3")
	_group(form, "revive").button_pressed = true
	_tick(form, "revive.scroll").button_pressed = true
	_edit(form, "revive.wait_seconds").text = "30"
	_press_in(form, MacroForm.SAVE_NODE)
	var f := _saved()
	_check(f.get("hunt") == {"monsters": "Mangyang", "area": {"x": 100, "y": -200, "radius": 50}, "berserk": true, "return_after_minutes": 300}
		and f.get("revive") == {"scroll": true, "wait_seconds": 30}, "Save: the monster, the 50 m range at Here, berserk, back in 5 hours, the scroll and the wait (%s)" % str(f))
	# A value the window has no choice for is kept as written.
	_write({"hunt": {"monsters": "any", "return_after_minutes": 90, "area": {"x": 5, "y": 6, "radius": 42}}})
	_win.macro_load()
	form = _configure("hunt")
	_press_in(form, MacroForm.SAVE_NODE)
	_check(_saved()["hunt"] == {"return_after_minutes": 90, "area": {"x": 5, "y": 6, "radius": 42}}, "90 minutes and 42 m, which no button names, are kept as written; any is the default (%s)" % str(_saved()))
	# NEGATIVE: the library refuses: the window stays, the file too.
	form = _configure("hunt")
	_edit(form, "hunt.monsters").text = REFUSE
	var before := _disk()
	_press_in(form, MacroForm.SAVE_NODE)
	_check(form.visible and form.note() == "Not saved: the profile: the stand-in refuses this." and _disk() == before and not _win.visible,
		"a refused profile: not written, the window stays and says why")
	_press_in(form, MacroForm.CANCEL_NODE)
	# A dungeon: no X and Y to take.
	_win.where_now = func() -> Variant: return null
	form = _configure("hunt")
	_press_in(form, "MacroRow_hunt_areaHere")
	_check(form.note().contains("shows no X and Y"), "in a dungeon Here says the minimap shows none")
	_teardown()

## Round 1187: the window goes with the character; the old shared profile is
## offered once; an imbue is marked.
func _test_characters() -> void:
	_setup()
	_check(MacroSkills.is_imbue("SKILL_CH_COLD_GIGONGTA_A") and not MacroSkills.is_imbue("SKILL_CH_COLD_GANGGI_A"), "an imbue is told by its code")
	_net.account_name = "r1187"
	_net.current_character_name = "One"
	_b.profile_path = ""
	var one := _b.profile_path
	var two := BotBuiltin.path_for("r1187", "Two")
	for path in [one, two, BotBuiltin.OLD_PROFILE_PATH]:
		DirAccess.remove_absolute(path)
	var f := FileAccess.open(BotBuiltin.OLD_PROFILE_PATH, FileAccess.WRITE)
	f.store_string(JSON.stringify({"hunt": {"monsters": "Wolf"}}))
	f.close()
	await _open()
	var box := _win.ask_box()
	_check(box != null and (box.get_node("Message") as Label).text == Locale.t(BotWindow.ASK_OLD) and not FileAccess.file_exists(one),
		"a character without a profile is asked about the old shared one, and nothing is taken yet")
	if box == null:
		_teardown()
		return
	box.confirmed.emit()
	_check(JSON.parse_string(FileAccess.get_file_as_string(one)) == {"hunt": {"monsters": "Wolf"}} and _box("hunt").button_pressed and not _box("potion").button_pressed,
		"Yes: it is this character's profile now, and the page shows it (%s)" % _win.macro_note())
	_box("hunt").button_pressed = false
	_check(not _win.macro_stash.is_empty(), "what a switch took away is kept")
	box.close()
	_net.current_character_name = "Two"
	_win.macro_load()
	box = _win.ask_box()
	_check(_win.macro_stash.is_empty() and box != null and not FileAccess.file_exists(two) and _win.macro_note().begins_with("This character has no profile yet"),
		"another character: none of the first one's settings, and the question again")
	if box != null:
		box.close()
	_win.macro_load()
	_check(_win.ask_box() == null, "closed without a Yes: not asked again")
	_box("hunt").button_pressed = false
	_check(FileAccess.file_exists(two) and JSON.parse_string(FileAccess.get_file_as_string(one)).get("hunt") == null
		and not JSON.parse_string(FileAccess.get_file_as_string(two)).has("hunt"), "a change makes its own profile")
	_win.known_skills = func() -> Array:
		return [{"id": 9, "ids": PackedInt64Array([9]), "name": "Ice Force", "icon": null, "imbue": true}]
	_win.open_settings("skills")
	var form := _win.settings_window() as MacroForm
	form.skills.known_list().pick(0)
	_press_in(form, "MacroAttackAdd")
	_check(String(form.skills.known_list().entries[0]["label"]) == "Ice Force (imbue)" and String(form.skills.attack_list().entries[0]["tip"]).contains("one imbue at a time")
		and form.skills.attack == [{"name": "Ice Force"}], "an imbue is marked in both lists, and named as it is in the profile")
	for path in [one, two, BotBuiltin.OLD_PROFILE_PATH]:
		DirAccess.remove_absolute(path)
	_teardown()

## Round 954: the settings opened before the character's skills are known,
## and the skills arriving while it is open.
func _test_skills_arrive() -> void:
	_setup()
	await _open()
	_win.known_skills = func() -> Array: return []
	_win.open_settings("skills")
	var form := _win.settings_window() as MacroForm
	_check(form != null and form.skills != null and form.skills.known_list().entries.is_empty() and form.note().begins_with("No acquired skills"),
		"no skill known yet: the list is empty and the page says so")
	if form == null or form.skills == null:
		_teardown()
		return
	_win.known_skills = func() -> Array:
		return [{"id": 101, "ids": PackedInt64Array([100, 101]), "name": "Blade Force", "icon": null}]
	_win.skills_arrived()
	_check(form.skills.known_list().entries.size() == 1 and String(form.skills.known_list().entries[0]["label"]) == "Blade Force" and form.note() == "",
		"the skills arrived: the open page lists them and the line goes (%s)" % form.note())
	_win.close_settings(false)
	_win.skills_arrived()
	_check(_win.settings_window() == null, "NEGATIVE: with no settings window open, skills arriving does nothing")
	_teardown()

func _test_skills() -> void:
	_setup()
	await _open()
	_win.known_skills = func() -> Array:
		return [{"id": 101, "ids": PackedInt64Array([100, 101]), "name": "Blade Force", "icon": null},
			{"id": 201, "ids": PackedInt64Array([201]), "name": "Iron Skin", "icon": null}]
	_box("skills").button_pressed = true
	var form := _win.settings_window() as MacroForm
	_check(not _box("skills").button_pressed and form != null and form.tab_shown() == "skills" and form.note().begins_with("Choose the skills"),
		"the skills switched on with none chosen: the switch stays off and the settings open at Auto-Skills")
	if form == null:
		_teardown()
		return
	var sk := form.skills
	_check(sk.known_list().entries.size() == 2 and String(sk.known_list().entries[0]["label"]) == "Blade Force", "the acquired skills are listed")
	_press_in(form, "MacroAttackAdd")
	_check(form.note() == "Pick one of the acquired skills first." and sk.attack.is_empty(), "NEGATIVE: Add with nothing picked adds nothing")
	sk.known_list().pick(0)
	_press_in(form, "MacroAttackAdd")
	sk.known_list().pick(1)
	_press_in(form, "MacroAttackAdd")
	_press_in(form, "MacroBuffAdd")
	_press_in(form, "MacroBuffAdd")
	_check(sk.attack == [{"name": "Blade Force"}, {"name": "Iron Skin"}] and sk.buffs == ["Iron Skin"] and form.note().contains("in that list already"),
		"Add puts a skill in by its name, once")
	_press_in(form, "MacroAttackUp")
	_check(sk.attack == [{"name": "Iron Skin"}, {"name": "Blade Force"}], "Up moves the picked one up")
	_press_in(form, MacroForm.SAVE_NODE)
	var f := _saved()
	_check(f["hunt"]["skills"] == [{"name": "Iron Skin"}, {"name": "Blade Force"}] and f["buffs"]["skills"] == ["Iron Skin"] and _box("skills").button_pressed
		and _win.settings_window() == null and _win.visible, "Save writes both lists, and the switch comes on (%s)" % str(f))
	_box("skills").button_pressed = false
	f = _saved()
	_check(not f["hunt"].has("skills") and not f.has("buffs"), "the switch off takes both lists away")
	# Saving another tab leaves the kept lists alone.
	form = _configure("potion")
	_edit(form, "potions.health_below").text = "55"
	_press_in(form, MacroForm.SAVE_NODE)
	_check(int(_saved()["potions"]["health_below"]) == 55 and not _saved()["hunt"].has("skills") and not _box("skills").button_pressed,
		"a Save of the potions' tab leaves the switched-off skills off")
	_box("skills").button_pressed = true
	_check(_saved()["hunt"]["skills"] == [{"name": "Iron Skin"}, {"name": "Blade Force"}], "and on again puts them back")
	# An entry by id shows its name, from any of its levels; one the
	# character does not know says so.
	_write({"hunt": {"monsters": "any", "skills": [{"id": 100, "reuse_seconds": 3}, {"name": "Unknown Art"}]}})
	_win.macro_load()
	form = _configure("skills")
	var rows: Array = form.skills.attack_list().entries
	_check(String(rows[0]["label"]) == "Blade Force" and String(rows[0]["tip"]).contains("reused every 3 s") and String(rows[1]["tip"]).contains("not among the character's skills"),
		"an entry by a level's id is the skill's name; an unknown one says so")
	form.skills.attack_list().pick(1)
	_press_in(form, "MacroAttackRemove")
	_press_in(form, MacroForm.SAVE_NODE)
	_check(_saved()["hunt"]["skills"] == [{"id": 100, "reuse_seconds": 3}], "Remove takes one away; the other keeps its id and its reuse")
	_teardown()

func _test_other_tabs() -> void:
	_setup()
	await _open()
	var form := _configure("hunt")
	_press_in(form, "MacroTab_pickup")
	_check(_group(form, "loot").button_pressed and not _group(form, "town").button_pressed and _tick(form, "loot.seals").button_pressed,
		"the example's [loot] is ticked, [town] is not; seals are on, their default")
	_group(form, "town").button_pressed = true
	_edit(form, "town.npc").text = "Jangan"
	_edit(form, "town.stock").text = "4:50:200"
	_press_in(form, "MacroRow_loot_by1")
	_press_in(form, "MacroRow_party_accept2")
	_press_in(form, MacroForm.SAVE_NODE)
	var f := _saved()
	_check(f.get("town") == {"npc": "Jangan", "stock": [{"item": 4, "at_least": 50, "up_to": 200}]} and f.get("loot") == {"by": "pet"},
		"Save: the town's NPC and stock, the pet alone picks up (%s)" % str(f))
	_check(not f.has("party") and _win.macro_note().contains("Kept for when it is switched on: Auto-Party"),
		"Auto-Party switched off: its settings are kept, not written (%s)" % _win.macro_note())
	_box("party").button_pressed = true
	_check(_saved().get("party") == {"accept": "everybody"} and _win.macro_state()["badges"]["party"] == "on", "and switched on, written")
	form = _configure("party")
	_check(form.tab_shown() == "party", "Auto-Party's Options opens its tab")
	_press_in(form, "MacroTab_pickup")
	_group(form, "loot").button_pressed = false
	_tick(form, "loot.seals").button_pressed = false
	_press_in(form, MacroForm.SAVE_NODE)
	_check(not _saved().has("loot"), "Auto-Pickup unticked: no [loot], whatever its rows say")
	# Auto-Party switched on with nothing kept: its tab opens, and its Save
	# turns it on.
	_box("party").button_pressed = false
	_win.macro_stash.erase("party")
	_box("party").button_pressed = true
	form = _win.settings_window() as MacroForm
	_check(form != null and form.tab_shown() == "party" and form.note().begins_with("Choose the party's settings") and not _box("party").button_pressed,
		"Auto-Party on with nothing kept: the switch stays off and its tab opens")
	_press_in(form, "MacroRow_party_accept1")
	_press_in(form, MacroForm.SAVE_NODE)
	_check(_saved().get("party") == {"accept": "friends"} and _box("party").button_pressed, "and its Save writes [party] and switches it on")
	_teardown()

func _test_blocked() -> void:
	_setup()
	_write({"hunt": {"monsters": "any"}})
	await _open()
	_win.show_tab("profile")
	var edit := _node(BotWindow.EDIT_NODE) as TextEdit
	edit.text = "{\"loot\": {}}"
	edit.text_changed.emit()
	_win.show_tab("macro")
	var st := _win.macro_state()
	_check(not st["ready"] and String(st["note"]).begins_with("The Profile page has changes that are not saved"), "unsaved text on the Profile page: the Macro page waits for it")
	_win.show_tab("profile")
	edit.text = _disk()
	edit.text_changed.emit()
	_win.show_tab("macro")
	_check(_win.macro_state()["ready"], "saved or reverted: the page works again")
	_box("potion").button_pressed = true
	_win.show_tab("profile")
	_check(edit.text == _disk() and not _b.editor_unsaved(), "a change made on the Macro page is in the Profile page's field")
	_teardown()
	# NEGATIVE: an older library.
	_setup(true)
	await _open()
	var st2 := _win.macro_state()
	_check(not st2["ready"] and String(st2["note"]).begins_with("This bot library cannot change the profile here") and (_box("hunt") as BaseButton).disabled,
		"a library without the calls: the page says so and nothing can be changed")
	_teardown()

func _test_escape() -> void:
	_setup()
	await _open()
	_configure("potion")
	_check(bool(_panels.call("_escape_close")) and _win.settings_window() == null and _win.visible, "Escape closes the settings window first, and the Macro window is back")
	_check(bool(_panels.call("_escape_close")) and not _win.visible, "then the Macro window")
	_panels.call("open_bot_window")
	_configure("hunt")
	_panels.call("toggle_bot_window")
	_check(_win.settings_window() == null and not _win.visible, "the icon's click while the settings are open closes them, and the Macro window stays closed")
	_panels.call("open_bot_window")
	_configure("hunt")
	_panels.call("open_bot_window")
	_check(_win.settings_window() == null and _win.visible, "the System row's opening while the settings are open: the Macro window, unsaved settings gone")
	_teardown()

func _test_icon() -> void:
	_setup()
	var panels_script: GDScript = load("res://scripts/ui/hud/hud_panels.gd")
	var plain: Node = panels_script.new(_builder)
	root.add_child(plain)
	_check(plain.get("macro_icon") == null, "no built-in bot: no Macro icon")
	root.remove_child(plain)
	plain.free()
	await _open()
	var icon := _panels.get("macro_icon") as MacroIcon
	await process_frame
	_check(icon != null and icon.visible and icon.art_source == "macro_guide" and icon.texture_normal != null and icon.size == MacroIcon.ICON_SIZE
		and icon.stretch_mode == TextureButton.STRETCH_SCALE, "with the bot: the Macro icon, the archive's macro_guide_0 art across the 40x40 slot (%s)" % (icon.art_source if icon != null else "none"))
	if icon == null:
		_teardown()
		return
	var chest_at := MinimapButtons.slot_position(Vector2(root.size), 2)
	_check(icon.global_position == MinimapButtons.slot_position(Vector2(root.size), 1) and icon.global_position == chest_at - Vector2(43, 0),
		"it sits in the alarm column beside the chest, no slot between (%s, the chest %s)" % [icon.global_position, chest_at])
	_check(HelpTips.tip_text(icon) == BotWindow.macro_title(_builder) and icon.tooltip_text == "",
		"its help is the window's title, in the game's bubble")
	# The quest guide cannot displace the alarm.
	var qg := Control.new()
	qg.name = "QuestInfoGuide"
	root.add_child(qg)
	_panels.call("set_letter_alarm", true)
	var alarm := _panels.get("letter_alarm") as Control
	_check(alarm != null and alarm.global_position == MinimapButtons.slot_position(Vector2(root.size), 3),
		"the letter alarm comes next, no slot empty (%s)" % (alarm.global_position if alarm != null else Vector2()))
	_panels.call("set_letter_alarm", false)
	root.remove_child(qg)
	qg.free()
	# The mouse, through the real input path.
	_win.hide()
	var centre := icon.global_position + icon.size / 2.0
	var move := InputEventMouseMotion.new()
	move.position = centre
	move.global_position = centre
	root.push_input(move)
	await process_frame
	_check(icon.mouse_look() == MacroIcon.HOVER and icon.self_modulate == MacroIcon.HOVER, "under the mouse it is brighter")
	var down := InputEventMouseButton.new()
	down.button_index = MOUSE_BUTTON_LEFT
	down.pressed = true
	down.position = centre
	down.global_position = centre
	root.push_input(down)
	await process_frame
	_check(icon.self_modulate == MacroIcon.PRESS, "pressed it is darker")
	var up := down.duplicate() as InputEventMouseButton
	up.pressed = false
	root.push_input(up)
	await process_frame
	_check(_win.visible and icon.self_modulate == MacroIcon.HOVER, "let go: a click, the Macro window opens, and it is bright again under the mouse")
	var away := InputEventMouseMotion.new()
	away.position = Vector2(5, 5)
	away.global_position = Vector2(5, 5)
	root.push_input(away)
	await process_frame
	_check(icon.self_modulate == Color.WHITE, "the mouse gone: its own colour")
	icon.pressed.emit()
	_check(not _win.visible, "a second click closes it")
	icon.advance_seconds(0.1)
	_check(not icon.glowing(), "the bot off: no glow")
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	icon.advance_seconds(0.1)
	var first := icon.glowing()
	icon.advance_seconds(0.5)
	_check(first and not icon.glowing(), "the bot on: it glows a beat on and a beat off")
	_b.turn_off()
	icon.advance_seconds(0.1)
	_check(not icon.glowing(), "off again: no glow")
	_teardown()

## The acquired skills from the archive's own tables: a learned level of an
## active skill is listed by its name and icon; a passive one and an
## unlearned one are not.
func _test_known_skills() -> void:
	_setup()
	await _open()
	_panels.call("_load_skill_catalog")
	var grid: Dictionary = _panels.get("_skill_grid")
	var active: SkillDataReader.BaseSkill = null
	var passive: SkillDataReader.BaseSkill = null
	for key in grid:
		for entry in grid[key]:
			var bs: SkillDataReader.BaseSkill = entry
			if bs.level_ids.size() >= 2 and bs.activity != 0 and bs.activity != -1 and active == null:
				active = bs
			if bs.level_ids.size() >= 1 and bs.activity == 0 and passive == null:
				passive = bs
	_check(active != null, "the archive's skill tables have an active skill of two levels or more")
	if active == null:
		_teardown()
		return
	var known := {int(active.level_ids[0]): true, int(active.level_ids[1]): true}
	if passive != null:
		known[int(passive.level_ids[0])] = true
	_panels.set("_skill_known", known)
	var list: Array = _panels.call("macro_known_skills")
	_check(list.size() == 1, "one learned active skill: one entry; the passive one is left out (%d)" % list.size())
	if list.size() >= 1:
		var k: Dictionary = list[0]
		_check(int(k["id"]) == int(active.level_ids[1]) and (k["ids"] as PackedInt64Array) == active.level_ids,
			"the entry is the highest level learned, with every level's id")
		_check(String(k["name"]) != "" and String(k["name"]) != active.name_code and k["icon"] is Texture2D,
			"its name from the text table (%s) and its icon" % String(k["name"]))
	_panels.set("_skill_known", {})
	_check((_panels.call("macro_known_skills") as Array).is_empty(), "nothing learned: nothing listed")
	_teardown()

## Round 928: the Go to row: in its frame above the note; Go says what came
## of it, and reads Stop while the character is on its way.
func _test_go_row() -> void:
	_setup()
	await _open()
	var row := _node(BotWindow.GO_ROW_NODE)
	var field := _node(BotWindow.GO_FIELD_NODE) as LineEdit
	var go := _node(BotWindow.GO_BUTTON_NODE) as BaseButton
	var title := _node(BotWindow.GO_NAME_NODE) as Label
	var note := _node(BotWindow.MACRO_NOTE_NODE)
	var fr := Rect2(row.position, row.size) if row != null else Rect2()
	var party := _node(BotWindow.MACRO_ROW_NODE + "party")
	_check(row != null and field != null and go != null and title != null and title.text == "Go to"
		and fr.encloses(Rect2(field.position, field.size)) and fr.encloses(Rect2(go.position, go.size)) and fr.encloses(Rect2(title.position, title.size))
		and party != null and fr.position.y >= party.position.y + party.size.y and fr.position.y + fr.size.y <= note.position.y
		and note.position.y + note.size.y <= BotWindow.SIZE.y - BotWindow.FRAME_BOTTOM,
		"a fifth row, Go to, under Auto-Party: its name, line and button in its frame, and the note under it in the window")
	var caption := func() -> String:
		return (go.get_node("ButtonLabel") as Label).text if go.get_node_or_null("ButtonLabel") != null else "<none>"
	_check(caption.call() == "Go", "its button says Go")
	field.text = "Mangyang"
	go.pressed.emit()
	_check(_win.macro_note() == "Go to: start the macro first.", "the bot off: it says to start it (%s)" % _win.macro_note())
	# On, with a library that goes.
	var goer := B.FakeGoer.new()
	_b.make_bot = func() -> Object: return goer
	_b.turn_on(_now)
	_b.tap(Packet.new(P.OP_BOT_ANSWER, PackedByteArray([1, 1, 1])))
	field.text_submitted.emit(field.text)
	_check(goer.asked.back() == ["monster", "Mangyang"] and _win.macro_note() == "Go to: going where Mangyang live: 3 place(s)." and caption.call() == "Stop",
		"Enter in the line goes, the note says how it was taken, and the button reads Stop (%s, %s)" % [_win.macro_note(), caption.call()])
	go.pressed.emit()
	_check(goer.asked.back() == ["stop"] and _win.macro_note() == "Go to: stopped." and caption.call() == "Go", "Stop stops it, and says so (%s)" % _win.macro_note())
	field.text = "6437 1029"
	go.pressed.emit()
	goer.words = "there"
	_now += BotBuiltin.STATS_EVERY_MS + 1
	_b.poll(_now)
	_check(goer.asked.back() == ["place", 6437.0, 1029.0] and _win.macro_note() == "Go to: there." and caption.call() == "Go", "a place, and there: the note says so (%s)" % _win.macro_note())
	_b.turn_off()
	_teardown()
