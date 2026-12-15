extends SceneTree

## Round 922 (OURS): the Macro window -- the Bot window's Macro page, its
## settings windows (MacroForm, MacroSkills), the Macro icon (MacroIcon),
## the Action window's Macro button, and BotBuiltin's profile-by-keys calls
## -- without the library: a stand-in whose "TOML" is JSON (MacroBot), so
## the file a change writes can be read back here.
##
## Without an archive: MacroSpecs' key paths, fields and sections, the
## title, the comment test, BotBuiltin's calls with and without a library
## that has them, drinks_potions, the Action button's slot, and the action's
## plan. With the box's archive: the page and its boxes from the example and
## from a file, a box off and on again, Configure Auto-Potion with a wrong
## number and a right one, Configure Auto-Hunt with its range, Here, its
## resurrection and a profile the library refuses, Configure Auto-Skills
## (add, order, take away, the box), the Options window's tabs, a Profile
## page with unsaved changes, a library without the calls, Escape, and the
## icon (its place, its click, its glow).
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
	await _test_potion_form()
	await _test_hunt_form()
	await _test_skills()
	await _test_options()
	await _test_blocked()
	await _test_escape()
	await _test_icon()
	await _test_known_skills()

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

func _configure(which: String) -> HudWindow:
	(_node(BotWindow.MACRO_CONFIGURE_NODE + which) as BaseButton).pressed.emit()
	return _win.settings_window()

func _in(w: Node, n: String) -> Control:
	return w.find_child(n, true, false) as Control

func _press_in(w: Node, n: String) -> void:
	(_in(w, n) as BaseButton).pressed.emit()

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
	# The main page's sections.
	var g := {"hunt": {"monsters": "any", "skills": [{"name": "A"}]}, "buffs": {"skills": ["B"]}, "potions": {"health_below": 50}}
	var stash := {}
	_check(MacroSpecs.section_on(g, "potion") and MacroSpecs.section_on(g, "hunt") and MacroSpecs.section_on(g, "skills"), "the three sections are on")
	MacroSpecs.set_section(g, "skills", false, stash)
	_check(not MacroSpecs.section_on(g, "skills") and not g.has("buffs") and not g["hunt"].has("skills") and stash["skills"] == {"attack": [{"name": "A"}], "buffs": ["B"]},
		"the skills off: both lists go, and are kept")
	_check(MacroSpecs.set_section(g, "skills", true, stash) and g["hunt"]["skills"] == [{"name": "A"}] and g["buffs"]["skills"] == ["B"] and not stash.has("skills"),
		"and on again they are back")
	MacroSpecs.set_section(g, "potion", false, stash)
	_check(not g.has("potions") and stash["potions"] == {"health_below": 50}, "the potions off: the table goes and is kept")
	_check(MacroSpecs.set_section(g, "potion", true, stash) and g["potions"] == {"health_below": 50} and not stash.has("potions"), "and on again: the same settings")
	var fresh := {}
	_check(MacroSpecs.set_section(fresh, "potion", true, {}) and fresh == {"potions": {"health_below": 60, "mana_below": 30}}, "on with nothing kept: the example's values")
	var h := {}
	MacroSpecs.set_section(h, "hunt", true, {})
	_check(h == {"hunt": {"monsters": "any"}}, "Auto-Hunt on with nothing kept: any monster (%s)" % str(h))
	# NEGATIVE: the skills cannot come on with nothing chosen, nor attack skills without the hunt.
	_check(not MacroSpecs.set_section({}, "skills", true, {}), "the skills on with nothing kept: refused (they need choosing)")
	_check(not MacroSpecs.set_section({}, "skills", true, {"skills": {"attack": [{"name": "A"}]}}), "attack skills kept but no [hunt]: refused")
	_check(MacroSpecs.skill_ref({"id": 7.0, "reuse_seconds": 2.0}) == [7, ""] and MacroSpecs.skill_ref({"name": "Blade Force"}) == [-1, "Blade Force"]
		and MacroSpecs.skill_ref(9.0) == [9, ""] and MacroSpecs.skill_ref("Iron Skin") == [-1, "Iron Skin"], "a skill entry by id or name, a table or bare")
	# Every row of every window names a kind the form builds and a path.
	var kinds := ["heading", "section", "check", "number", "text", "names", "ids", "stock", "members", "radio", "area"]
	var bad: Array = []
	for which in ["potion", "hunt", "options"]:
		for row in MacroSpecs.rows_of(which):
			if not kinds.has(String(row["kind"])) or (String(row["kind"]) != "heading" and String(row.get("path", "")) == ""):
				bad.append(row)
	_check(bad.is_empty(), "every row is of a kind the form builds, with a key (%s)" % str(bad))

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
	_check(st["ready"] and st["boxes"] == {"potion": true, "skills": false, "hunt": true},
		"no file: the boxes are the example's (potions and hunt on, no skills) (%s)" % str(st["boxes"]))
	_check(String(st["note"]).begins_with("No profile is saved yet") and _disk() == "<none>", "and it says so, and writes nothing")
	var names := []
	for which in ["potion", "skills", "hunt", "options"]:
		var b := _node(BotWindow.MACRO_CONFIGURE_NODE + which) as BaseButton
		names.append((b.get_node("ButtonLabel") as Label).text if b != null and b.get_node_or_null("ButtonLabel") != null else "<none>")
	_check(names[0].contains("Auto-Potion") and names[1].contains("Auto-Skills") and names[2].contains("Auto-Hunt") and names[3] == "Configure Options",
		"four Configure buttons in the original's words (%s)" % str(names))
	_check(_box("options") == null, "Options has no box of its own")
	var right := BotWindow.SIZE.x - BotWindow.TEXT_X
	var inside := true
	var rects: Array = []
	for which in ["potion", "skills", "hunt", "options"]:
		var b := _node(BotWindow.MACRO_CONFIGURE_NODE + which)
		rects.append(Rect2(b.position, b.size))
		inside = inside and b.position.x + b.size.x <= right + 0.5 and b.position.y + b.size.y <= BotWindow.SIZE.y - BotWindow.FRAME_BOTTOM
	var note := _node(BotWindow.MACRO_NOTE_NODE)
	rects.append(Rect2(note.position, note.size))
	_check(inside and note.position.y + note.size.y <= BotWindow.SIZE.y - BotWindow.FRAME_BOTTOM, "the buttons and the note lie inside the frame (%s)" % str(rects))
	# A box off writes the profile without its table; on again puts it back.
	_box("potion").button_pressed = false
	var f := _saved()
	_check(not f.has("potions") and f.get("hunt") == {"monsters": "any"} and _win.macro_note().begins_with("Saved."),
		"Auto-Potion off: the profile is saved without [potions] (%s)" % _disk())
	_check(_b.editor_disk == _disk(), "the Profile page's idea of the file follows")
	_box("potion").button_pressed = true
	_check(_saved().get("potions") == {"health_below": 60, "mana_below": 30} and _win.macro_state()["boxes"]["potion"], "on again: the same settings are back")
	_box("hunt").button_pressed = false
	_check(not _saved().has("hunt") and not _win.macro_state()["boxes"]["hunt"], "Auto-Hunt off: no [hunt]")
	_box("hunt").button_pressed = true
	# A file of the player's: the boxes are its.
	_win.hide()
	_write({"potions": {"health_below": 70}, "buffs": {"skills": ["Iron Skin"]}})
	_panels.call("open_bot_window")
	await process_frame
	st = _win.macro_state()
	_check(st["boxes"] == {"potion": true, "skills": true, "hunt": false} and String(st["note"]).begins_with("A change is saved at once"),
		"a saved file: the boxes are the file's (%s)" % str(st["boxes"]))
	# NEGATIVE: the library refuses the text: nothing is written and the box goes back.
	_write({"potions": {"health_below": 70}, "town": {"npc": REFUSE}})
	_win.macro_load()
	var before := _disk()
	_box("hunt").button_pressed = true
	_check(_disk() == before and not _win.macro_state()["boxes"]["hunt"] and _win.macro_note() == "Not saved: the profile: the stand-in refuses this.",
		"a profile the library refuses is not written, the box goes back, and the note says why (%s)" % _win.macro_note())
	# NEGATIVE: a file the library cannot read.
	var fw := FileAccess.open(PROFILE, FileAccess.WRITE)
	fw.store_string("[hunt")
	fw.close()
	_win.macro_load()
	st = _win.macro_state()
	_check(not st["ready"] and String(st["note"]).begins_with("The saved profile cannot be read here") and (_box("potion") as BaseButton).disabled
		and (_node(BotWindow.MACRO_CONFIGURE_NODE + "hunt") as BaseButton).disabled, "a file it cannot read: the page says so, and nothing can be changed")
	_box("potion").button_pressed = true
	_check(_disk() == "[hunt", "and a box pressed all the same writes nothing")
	_teardown()

func _test_potion_form() -> void:
	_setup()
	await _open()
	var form := _configure("potion") as MacroForm
	_check(form != null and form.name == "Window_macro_potion" and form.visible and form.get_parent() == _panels, "Configure Auto-Potion opens its window beside the Macro window")
	if form == null:
		_teardown()
		return
	var hp := _in(form, "MacroRow1") as LineEdit
	var vigor := _in(form, "MacroRow3") as LineEdit
	var pill := _in(form, "MacroRow5") as BaseButton
	_check(hp != null and hp.text == "60" and vigor.text == "" and not pill.button_pressed, "it shows the profile's values: HP 60, no vigor, no pill")
	_check(form.size.y <= 600.0, "it fits the least view (%s)" % form.size)
	hp.text = "6o"
	_press_in(form, MacroForm.SAVE_NODE)
	_check(form.visible and form.note().contains("is not a whole number") and _disk() == "<none>", "NEGATIVE: a word in a number: the row says so and nothing is written (%s)" % form.note())
	hp.text = "45"
	vigor.text = "30"
	pill.button_pressed = true
	(_in(form, "MacroRow10") as BaseButton).button_pressed = true
	_press_in(form, MacroForm.SAVE_NODE)
	await process_frame
	var p: Dictionary = _saved().get("potions", {})
	_check(p == {"health_below": 45, "mana_below": 30, "vigor_health_below": 30, "universal_pill": true, "pet_revival": true},
		"Save writes the profile: HP 45, vigor 30, the pill, the pet's resurrection (%s)" % str(p))
	_check(_win.settings_window() == null, "and the window closes")
	# Cancel drops the changes.
	form = _configure("potion") as MacroForm
	(_in(form, "MacroRow1") as LineEdit).text = "10"
	_press_in(form, MacroForm.CANCEL_NODE)
	_check(_win.settings_window() == null and int(_saved()["potions"]["health_below"]) == 45, "Cancel writes nothing")
	# Settings for Auto-Potion while its box is off are kept, not written.
	_box("potion").button_pressed = false
	form = _configure("potion") as MacroForm
	_check((_in(form, "MacroRow1") as LineEdit).text == "45", "off: the window shows the kept settings")
	(_in(form, "MacroRow2") as LineEdit).text = "25"
	_press_in(form, MacroForm.SAVE_NODE)
	_check(not _saved().has("potions") and _win.macro_note().begins_with("Kept"), "saved while off: kept for the box, not written (%s)" % _win.macro_note())
	_box("potion").button_pressed = true
	_check(int(_saved()["potions"]["mana_below"]) == 25, "and the box on writes them")
	_teardown()

func _test_hunt_form() -> void:
	_setup()
	await _open()
	_win.where_now = func() -> Variant: return Vector2i(100, -200)
	var form := _configure("hunt") as MacroForm
	_check(form != null and form.size.y <= 600.0, "Configure Auto-Hunt opens, inside the least view (%s)" % (form.size if form != null else Vector2.ZERO))
	if form == null:
		_teardown()
		return
	(_in(form, "MacroRow0") as LineEdit).text = "Mangyang"
	_press_in(form, "MacroRow42")
	_press_in(form, MacroForm.SAVE_NODE)
	_check(form.visible and form.note().contains("the centre's X and Y are needed"), "NEGATIVE: a range with no centre: the row says so (%s)" % form.note())
	_press_in(form, "MacroRow4Here")
	_check((_in(form, "MacroRow4X") as LineEdit).text == "100" and (_in(form, "MacroRow4Y") as LineEdit).text == "-200", "Here puts the minimap's X and Y in")
	(_in(form, "MacroRow5") as BaseButton).button_pressed = true
	_press_in(form, "MacroRow63")
	(_in(form, "MacroRow7") as BaseButton).button_pressed = true
	(_in(form, "MacroRow8") as BaseButton).button_pressed = true
	(_in(form, "MacroRow10") as LineEdit).text = "30"
	_press_in(form, MacroForm.SAVE_NODE)
	var f := _saved()
	_check(f.get("hunt") == {"monsters": "Mangyang", "area": {"x": 100, "y": -200, "radius": 50}, "berserk": true, "return_after_minutes": 300}
		and f.get("revive") == {"scroll": true, "wait_seconds": 30}, "Save: the monster, the 50 m range at Here, berserk, back in 5 hours, the scroll and the wait (%s)" % str(f))
	# A value the window has no choice for is kept as written.
	_write({"hunt": {"monsters": "any", "return_after_minutes": 90, "area": {"x": 5, "y": 6, "radius": 42}}})
	_win.macro_load()
	form = _configure("hunt") as MacroForm
	_press_in(form, MacroForm.SAVE_NODE)
	_check(_saved()["hunt"] == {"return_after_minutes": 90, "area": {"x": 5, "y": 6, "radius": 42}}, "90 minutes and 42 m, which no button names, are kept as written; any is the default (%s)" % str(_saved()))
	# NEGATIVE: the library refuses: the window stays, the file too.
	form = _configure("hunt") as MacroForm
	(_in(form, "MacroRow0") as LineEdit).text = REFUSE
	var before := _disk()
	_press_in(form, MacroForm.SAVE_NODE)
	_check(form.visible and form.note() == "Not saved: the profile: the stand-in refuses this." and _disk() == before, "a refused profile: not written, the window says why")
	_press_in(form, MacroForm.CANCEL_NODE)
	# A dungeon: no X and Y to take.
	_win.where_now = func() -> Variant: return null
	form = _configure("hunt") as MacroForm
	_press_in(form, "MacroRow4Here")
	_check(form.note().contains("shows no X and Y"), "in a dungeon Here says the minimap shows none")
	_teardown()

func _test_skills() -> void:
	_setup()
	await _open()
	_win.known_skills = func() -> Array:
		return [{"id": 101, "ids": PackedInt64Array([100, 101]), "name": "Blade Force", "icon": null},
			{"id": 201, "ids": PackedInt64Array([201]), "name": "Iron Skin", "icon": null}]
	_box("skills").button_pressed = true
	var sk := _win.settings_window() as MacroSkills
	_check(not _box("skills").button_pressed and sk != null and sk.name == "Window_macro_skills" and _win.macro_note().begins_with("Choose the skills"),
		"the skills ticked with none chosen: the box stays off and Configure Auto-Skills opens")
	if sk == null:
		_teardown()
		return
	_check(sk.known_list().entries.size() == 2 and String(sk.known_list().entries[0]["label"]) == "Blade Force", "the acquired skills are listed")
	_press_in(sk, "MacroAttackAdd")
	_check(sk.note() == "Pick one of the acquired skills first." and sk.attack.is_empty(), "NEGATIVE: Add with nothing picked adds nothing")
	sk.known_list().pick(0)
	_press_in(sk, "MacroAttackAdd")
	sk.known_list().pick(1)
	_press_in(sk, "MacroAttackAdd")
	_press_in(sk, "MacroBuffAdd")
	_press_in(sk, "MacroBuffAdd")
	_check(sk.attack == [{"name": "Blade Force"}, {"name": "Iron Skin"}] and sk.buffs == ["Iron Skin"] and sk.note().contains("in that list already"),
		"Add puts a skill in by its name, once")
	_press_in(sk, "MacroAttackUp")
	_check(sk.attack == [{"name": "Iron Skin"}, {"name": "Blade Force"}], "Up moves the picked one up")
	_press_in(sk, MacroSkills.SAVE_NODE)
	var f := _saved()
	_check(f["hunt"]["skills"] == [{"name": "Iron Skin"}, {"name": "Blade Force"}] and f["buffs"]["skills"] == ["Iron Skin"] and _box("skills").button_pressed
		and _win.settings_window() == null, "Save writes both lists, and the box comes on (%s)" % str(f))
	_box("skills").button_pressed = false
	f = _saved()
	_check(not f["hunt"].has("skills") and not f.has("buffs"), "the box off takes both lists away")
	_box("skills").button_pressed = true
	_check(_saved()["hunt"]["skills"] == [{"name": "Iron Skin"}, {"name": "Blade Force"}], "and on again puts them back")
	# An entry by id shows its name, from any of its levels; one the
	# character does not know says so.
	_write({"hunt": {"monsters": "any", "skills": [{"id": 100, "reuse_seconds": 3}, {"name": "Unknown Art"}]}})
	_win.macro_load()
	sk = _configure("skills") as MacroSkills
	var rows: Array = sk._attack_list.entries
	_check(String(rows[0]["label"]) == "Blade Force" and String(rows[0]["tip"]).contains("reused every 3 s") and String(rows[1]["tip"]).contains("not among the character's skills"),
		"an entry by a level's id is the skill's name; an unknown one says so")
	sk._attack_list.pick(1)
	_press_in(sk, "MacroAttackRemove")
	_press_in(sk, MacroSkills.SAVE_NODE)
	_check(_saved()["hunt"]["skills"] == [{"id": 100, "reuse_seconds": 3}], "Remove takes one away; the other keeps its id and its reuse")
	_teardown()

func _test_options() -> void:
	_setup()
	await _open()
	var form := _configure("options") as MacroForm
	_check(form != null and form.size.y <= 600.0 and _in(form, "MacroTab3") != null and _in(form, "MacroTab4") == null and form.page_shown() == 0,
		"the Options window: four tabs, the first shown, inside the least view (%s)" % (form.size if form != null else Vector2.ZERO))
	if form == null:
		_teardown()
		return
	_press_in(form, "MacroTab1")
	_check(form.page_shown() == 1 and bool(_in(form, "MacroTab1").get_meta("selected")) and not bool(_in(form, "MacroTab0").get_meta("selected")), "a tab shows its page")
	_check((_in(form, "MacroRow0") as BaseButton).button_pressed and not (_in(form, "MacroRow7") as BaseButton).button_pressed and (_in(form, "MacroRow5") as BaseButton).button_pressed,
		"the example's [loot] is ticked, [town] is not; seals are on, their default")
	(_in(form, "MacroRow7") as BaseButton).button_pressed = true
	(_in(form, "MacroRow8") as LineEdit).text = "Jangan"
	(_in(form, "MacroRow11") as LineEdit).text = "4:50:200"
	_press_in(form, "MacroRow61")
	(_in(form, "MacroRow16") as BaseButton).button_pressed = true
	_press_in(form, "MacroRow172")
	_press_in(form, MacroForm.SAVE_NODE)
	var f := _saved()
	_check(f.get("town") == {"npc": "Jangan", "stock": [{"item": 4, "at_least": 50, "up_to": 200}]} and f.get("loot") == {"by": "pet"}
		and f.get("party") == {"accept": "everybody"}, "Save: the town's NPC and stock, the pet alone picks up, everybody's invitations (%s)" % str(f))
	form = _configure("options") as MacroForm
	(_in(form, "MacroRow0") as BaseButton).button_pressed = false
	(_in(form, "MacroRow5") as BaseButton).button_pressed = false
	_press_in(form, MacroForm.SAVE_NODE)
	_check(not _saved().has("loot"), "Auto-Pickup unticked: no [loot], whatever its rows say")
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
	_check(bool(_panels.call("_escape_close")) and _win.settings_window() == null and _win.visible, "Escape closes the settings window first")
	_check(bool(_panels.call("_escape_close")) and not _win.visible, "then the Macro window")
	_panels.call("open_bot_window")
	_configure("hunt")
	(_win.get_node("CloseButton") as BaseButton).pressed.emit()
	_check(_win.settings_window() == null, "closing the Macro window closes its settings window")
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
	_check(icon != null and icon.visible and icon.art_source == "macro_guide" and icon.texture_normal != null and icon.size == MacroIcon.ICON_SIZE,
		"with the bot: the Macro icon, the archive's macro_guide_0 art (%s)" % (icon.art_source if icon != null else "none"))
	if icon == null:
		_teardown()
		return
	_check(icon.global_position == MacroIcon.slot_position(Vector2(root.size)) and MacroIcon.slot_position(Vector2(1280, 720)) == Vector2(1280 - 6 - 42 * 4, 180),
		"it sits in the alarm column's fourth slot, beside the chest's (%s)" % icon.global_position)
	_check(HelpTips.tip_text(icon) == BotWindow.macro_title(_builder) and icon.tooltip_text == "",
		"its help is the window's title, in the game's bubble")
	_win.hide()
	icon.pressed.emit()
	_check(_win.visible, "a click opens the Macro window")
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
