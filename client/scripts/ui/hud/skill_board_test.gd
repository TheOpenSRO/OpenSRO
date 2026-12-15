extends SceneTree

## Round 781: the skill window's rules and layout as read from the retail
## client (SkillBoard, SkillPracticeBox). No archive -- the board builds from
## a plain model and the checks read the nodes it made:
##   godot4 --headless --path client --script res://scripts/ui/hud/skill_board_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _init() -> void:
	_test_slot_view()
	_test_levelup()
	_test_texts()
	_test_layout()
	_test_columns()
	_test_practice_box()
	_test_practice_box_layout()
	_test_cooldowns()
	_test_tips()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

## A three-level skill: ids 101..103, mastery 1 / 5 / 9, cost 2 / 10 / 20.
func _view(learned: int, mastery: int, sp: int, prereqs := true) -> Dictionary:
	return SkillBoard.slot_view(learned, 3, mastery, PackedInt64Array([101, 102, 103]),
		PackedInt32Array([1, 5, 9]), PackedInt32Array([2, 10, 20]), prereqs, sp)

func _test_slot_view() -> void:
	var v := _view(0, 0, 100)
	_check(v["locked"] and not v["dim"] and v["button"] == SkillBoard.Btn.NONE and not v["badge"],
		"unlearned below level 1's mastery: the locked book, no button, no level (0x9c0c80, 0x6a1740)")
	v = _view(0, 1, 100)
	_check(not v["locked"] and v["dim"] and v["button"] == SkillBoard.Btn.ADD and v["target_id"] == 101,
		"unlearned, mastery met, points enough: its own icon dimmed and ADD for level 1 (state 8)")
	v = _view(0, 1, 1)
	_check(v["button"] == SkillBoard.Btn.NONE and not v["locked"],
		"NEGATIVE: 1 SP against a 2 SP level 1 -- no button, icon still its own (0x6a1245 jb)")
	v = _view(0, 1, 100, false)
	_check(v["button"] == SkillBoard.Btn.NONE, "NEGATIVE: a missing prerequisite skill hides ADD (0x6a11a6)")
	v = _view(1, 4, 100)
	_check(v["badge"] and v["level"] == 1 and v["button"] == SkillBoard.Btn.NONE and v["target_id"] == 102,
		"learned Lv 1, mastery 4 < level 2's 5: the badge and no UP")
	v = _view(1, 5, 100)
	_check(v["button"] == SkillBoard.Btn.UP and v["target_id"] == 102 and not v["dim"] and not v["locked"],
		"learned Lv 1, mastery 5: UP for level 2 (state 0), full strength")
	v = _view(3, 50, 100)
	_check(v["button"] == SkillBoard.Btn.MAX and v["badge"] and v["level"] == 3,
		"learned at its top level: MAX (0x6a109b)")
	# OURS: a level with no learn cost offers nothing (the server's 0x3409).
	var free := SkillBoard.slot_view(0, 1, 9, PackedInt64Array([7]), PackedInt32Array([1]), PackedInt32Array([0]), true, 50)
	_check(free["button"] == SkillBoard.Btn.NONE, "NEGATIVE: a 0-cost level offers no ADD (round 691's 0x3409)")

func _test_levelup() -> void:
	_check(SkillBoard.levelup_visible(0, 1, 0, 999), "level 0: LEVEL UP always shows (0x69c880)")
	_check(not SkillBoard.levelup_visible(20, 20, 999, 1), "NEGATIVE: level + 1 above the character's level hides it")
	_check(SkillBoard.levelup_visible(19, 20, 53, 53), "cost == points shows it (ja, 0x69c7ea)")
	_check(not SkillBoard.levelup_visible(19, 20, 52, 53), "NEGATIVE: one point short hides it")
	_check(not SkillBoard.levelup_visible(120, 140, 999999, 0), "NEGATIVE: level 120 hides it (cmp al,0x78; jae)")
	_check(SkillBoard.levelup_visible(119, 140, 999999, 5), "level 119 can still show it")

func _test_texts() -> void:
	_check(SkillBoard.total_text(140, 330) == "140/330", "the footer total is \"%d/%d\" (FUN_006aa3e0)")
	_check(SkillBoard.header_name("Bicheon", "Mastery") == "Bicheon Mastery", "the header name is \"%s %s\"")
	_check(SkillBoard.level_text("Lv", 100) == "Lv 100", "the header level is \"%s %d\"")
	var one := SkillBoard.level_digits(7)
	_check(one.size() == 1 and one[0][0] == SkillBoard.DIGIT_MID and one[0][1] == 7, "Lv 7: one digit at 26,24 (0x6a0bb7)")
	var two := SkillBoard.level_digits(16)
	_check(two.size() == 2 and two[0][0] == SkillBoard.DIGIT_FIRST and two[0][1] == 1
		and two[1][0] == SkillBoard.DIGIT_SECOND and two[1][1] == 6, "Lv 16: tens at 24,24, units at 29,24 (0x6a0afe)")
	_check(SkillBoard.category_tab_rect(1) == Rect2(66, -23, 60, 24), "the second category tab at (66,-23) 60x24 (0x3e pitch)")
	_check(SkillBoard.mastery_tab_rect(2) == Rect2(148, 4, 68, 28), "the third mastery tab at (12 + 2*68, 4) 68x28")
	_check(SkillBoard.slot_rect(7) == Rect2(289, 3, 36, 56), "column 7's slot at x 7*36+37, y 3, 36x56")
	_check(SkillBoard.max_first_row(9) == 5 and SkillBoard.max_first_row(3) == 0, "nine rows scroll to a first row of 5; three do not scroll")

func _slot(view: Dictionary) -> Dictionary:
	return {"icon": null, "view": view, "tooltip": "t", "meta": {}}

func _model(rows: int) -> Dictionary:
	var out: Array = []
	for r in range(rows):
		var slots: Array = []
		slots.resize(SkillBoard.COLUMNS)
		slots[0] = _slot(_view(0, 1, 100))
		slots[1] = _slot(_view(1, 5, 100))
		slots[3] = _slot(_view(3, 50, 100))
		out.append({"icon": null, "focus": null, "name": "Group %d" % r, "slots": slots})
	return {"categories": ["Melee", "Caster"], "category": 0, "masteries": ["Warrior", "Rogue"],
		"mastery": 1, "header": {"name": "Rogue Mastery", "level": "Lv 7", "levelup": false},
		"rows": out, "first_row": 0}

func _test_layout() -> void:
	var view := SkillBoard.new()
	view.build(_model(6))
	var cats := view.find_child("SkillCategoryTabs", true, false)
	_check(cats != null and cats.get_child_count() == 2, "two category tabs")
	if cats != null and cats.get_child_count() == 2:
		var t1 := cats.get_child(1) as Control
		_check(t1.position == Vector2(66, -23) and t1.size == Vector2(60, 24), "the second category tab sits above the pane")
		_check((t1.get_node("Title") as Label).text == "Caster", "the tab's title")
	var ms := view.find_child("SkillMasteryTabs", true, false)
	_check(ms != null and ms.get_child_count() == 2 and bool(ms.get_child(1).get_meta("selected"))
		and not bool(ms.get_child(0).get_meta("selected")), "two mastery tabs, the second selected")
	var lv := view.find_child("GDR_SKILLBOARD_BTNLEVUP", true, false) as Control
	_check(lv != null and not lv.visible, "LEVEL UP hidden as the model says")
	var lvl := view.find_child("GDR_SKILLBOARD_MASTERYLEV", true, false) as Label
	_check(lvl != null and lvl.text == "Lv 7", "the level box reads 'Lv 7'")
	_check(view.row_count() == 6, "six rows")
	var rows := view.find_child("SkillRows", true, false)
	var shown := 0
	for c in rows.get_children():
		if (c as Control).visible:
			shown += 1
	_check(shown == 4, "four rows show at a time (0x8123f0(4)) (got %d)" % shown)
	_check((rows.get_child(1) as Control).position == Vector2(0, 55), "rows are pitched 55 (0x37)")
	var scrolled: Array = []
	view.scrolled.connect(func(n: int) -> void: scrolled.append(n))
	view.set_first_row(10)
	_check(view.first_row == 2 and scrolled == [2], "scrolling stops at rows - 4 and reports it")
	_check(not (rows.get_child(0) as Control).visible and (rows.get_child(2) as Control).position == Vector2.ZERO,
		"a scrolled-off row is hidden, the first shown sits at the top")
	var row0 := rows.get_child(0)
	_check(row0.get_node_or_null("Nothing2") == null, "a gap before the last used column stays empty (0x69f1e1)")
	_check(row0.get_node_or_null("Nothing4") != null and row0.get_node_or_null("Nothing7") != null
		and row0.get_node_or_null("Nothing3") == null, "the columns after the last skill get skl_mastery_nothing")
	var add := row0.get_node("Slot0/Button") as BaseButton
	var up := row0.get_node("Slot1/Button") as BaseButton
	var mx := row0.get_node("Slot3/Button") as BaseButton
	_check(String(add.get_meta("kind")) == "ADD" and String(up.get_meta("kind")) == "UP"
		and String(mx.get_meta("kind")) == "MAX" and mx.disabled and not up.disabled,
		"ADD, UP and a MAX that cannot be pressed")
	_check(add.position == Vector2(0, 32) and add.size == Vector2(32, 20), "the button at 0,32 32x20 (ifskill_slot.txt)")
	_check(row0.get_node_or_null("Slot0/LevelTab") == null and row0.get_node_or_null("Slot1/LevelTab") != null,
		"only a learned skill carries the level tab")
	var digits: Array = []
	for c in row0.get_node("Slot3").get_children():
		if (c as Node).has_meta("digit"):
			digits.append(int((c as Node).get_meta("digit")))
	_check(digits == [3], "the max-level skill's digit is 3 (got %s)" % str(digits))
	var dim := (row0.get_node("Slot0/Icon") as CanvasItem).modulate.a
	_check(absf(dim - 128.0 / 255.0) < 0.001, "an unlearned skill's icon at 0x80 (got %f)" % dim)
	var learned: Array = []
	view.learn_pressed.connect(func(id: int) -> void: learned.append(id))
	up.pressed.emit()
	add.pressed.emit()
	_check(learned == [102, 101], "UP asks for level 2's id, ADD for level 1's (got %s)" % str(learned))
	view.free()

func _skill(base: int, ui_col: int) -> SkillDataReader.BaseSkill:
	var s := SkillDataReader.BaseSkill.new()
	s.base_id = base
	s.ui_column = ui_col
	return s

func _test_columns() -> void:
	# Bicheon's passive row, as the box's tables have it: 194 col 0, 1064 col
	# 2, 2011 col 1 (MEASURED) -- base-id order put 1064 second.
	var row := [_skill(194, 0), _skill(1064, 2), _skill(2011, 1)]
	SkillDataReader.assign_columns(row)
	_check(row[0].base_id == 194 and row[1].base_id == 2011 and row[2].base_id == 1064
		and row[2].column == 2, "a row follows skilldata col 60, not base-id order")
	var clash := [_skill(10, 0), _skill(11, 0), _skill(12, -1)]
	SkillDataReader.assign_columns(clash)
	_check(clash[0].column == 0 and clash[1].column == 1 and clash[2].column == 2,
		"a taken or missing column falls to the first free one, in base-id order")

func _test_practice_box() -> void:
	_check(SkillPracticeBox.message(SkillPracticeBox.Mode.SKILL, "Smash", 1, "Learn [%s]skill.", "reinforce [%s]skill upto level [%d].")
		== "Learn [Smash]skill.", "level 1 of a skill: the learn text (0x70658e)")
	_check(SkillPracticeBox.message(SkillPracticeBox.Mode.SKILL, "Smash", 4, "Learn [%s]skill.", "reinforce [%s]skill upto level [%d].")
		== "reinforce [Smash]skill upto level [4].", "a higher level: the reinforce text with the level (0x7065ec)")
	_check(SkillPracticeBox.message(SkillPracticeBox.Mode.MASTERY, "Bicheon", 21, "Learn [%s]skill.", "")
		== "Learn [Bicheon]skill.", "a mastery: the learn text, its extra level argument unused (0x706798)")
	var box := SkillPracticeBox.new()
	box.mode = SkillPracticeBox.Mode.SKILL
	box.target_id = 102
	box.cost = 10
	box.skill_points = 9
	var got: Array = []
	box.confirmed.connect(func(m: int, id: int) -> void: got.append([m, id]))
	box.refused.connect(func(t: String) -> void: got.append(t))
	box.confirm()
	_check(got.size() == 1 and got[0] is String, "NEGATIVE: Confirm with 9 SP against 10 sends nothing (0x706a5f jae)")
	_check(box.is_queued_for_deletion(), "Confirm closes the box either way")
	var box2 := SkillPracticeBox.new()
	box2.mode = SkillPracticeBox.Mode.MASTERY
	box2.target_id = 257
	box2.cost = 10
	box2.skill_points = 10
	var got2: Array = []
	box2.confirmed.connect(func(m: int, id: int) -> void: got2.append([m, id]))
	box2.confirm()
	_check(got2 == [[SkillPracticeBox.Mode.MASTERY, 257]], "Confirm with the points sends the raise for the mastery")

## Round 911: the practice box's frame encloses its content, with the margin
## the original leaves under it, and the buttons' captions sit by the
## original's rule -- since round 914 with their top inset 6, a row above the
## layout's (OURS, the user's decision). The layout is synthetic but carries
## ifskillpracticebox.txt's names, IDs, rects and caption fields for the
## controls the checks need; the texts are synthetic. No archive: the frame's
## art is absent, its rect is not.
func _test_practice_box_layout() -> void:
	for box_mode in [SkillPracticeBox.Mode.SKILL, SkillPracticeBox.Mode.MASTERY]:
		var box := _built_practice_box(box_mode)
		var tag := "skill mode" if box_mode == SkillPracticeBox.Mode.SKILL else "mastery mode"
		if box == null:
			_check(false, "%s: the box builds from the layout" % tag)
			continue
		var frame := box.get_node_or_null("Frame") as Control
		var frame_rect := Rect2(frame.position, frame.size) if frame != null else Rect2()
		var content := box.content_rect()
		_check(box.size == Vector2(320, 334) and frame_rect == Rect2(0, 0, 320, 334),
			"%s: the box and its frame are 320x334, the getter's rect (0x782620), not the registry's 320x310 (%s)" % [tag, frame_rect])
		_check(content.end.y > SkillPracticeBox.REGISTRY_HEIGHT,
			"NEGATIVE (%s): the layout's content ends at %d, past the registry rect's %d -- a 310-high frame left it hanging out" % [
				tag, int(content.end.y), SkillPracticeBox.REGISTRY_HEIGHT])
		_check(frame_rect.encloses(content), "%s: the frame encloses the content (%s in %s)" % [tag, content, frame_rect])
		_check(is_equal_approx(frame_rect.end.y - content.end.y, 16.0),
			"%s: the frame's bottom 16 px under the content's, as MEASURED (%d)" % [tag, int(frame_rect.end.y - content.end.y)])
		var title := box.get_node_or_null("Title") as Control
		_check(title != null and title.position == Vector2(10, 11) and title.size.x == 299.0,
			"%s: the caption at 10,11, width-21 wide (0x705eb0) (%s)" % [tag, Rect2(title.position, title.size) if title != null else "none"])
		for n in ["GDR_SKLPB_BTN_PRACTICE", "GDR_SKLPB_BTN_CANCEL"]:
			var b := box.find_child(n, true, false) as Control
			var l := b.get_node_or_null("ButtonLabel") as Label if b != null else null
			if l == null:
				_check(false, "%s %s: a caption" % [tag, n])
				continue
			# The client's rule (UiBuilder.place_label, 0x64d9b0): the text in
			# the button's rect less its ClientRect, across by HAlign 1
			# (centred), down by VAlign 0 (its top at the rect's top). The
			# layout authors 0,7,0,0; round 914 (OURS, the user: "the confirm
			# on the confirm button seems a bit low", then "go ahead") lays
			# this box's two captions with the top inset 6, a row higher.
			var text := UiBuilder.text_rect(Rect2(Vector2.ZERO, b.size), Rect2i(0, 6, 0, 0))
			_check(l.horizontal_alignment == HORIZONTAL_ALIGNMENT_CENTER
				and absf(l.position.x + l.size.x / 2.0 - text.get_center().x) <= 0.5,
				"%s %s: '%s' centred across the button (middle %.1f of %.1f)" % [tag, n, l.text,
					l.position.x + l.size.x / 2.0, text.get_center().x])
			_check(l.vertical_alignment == VERTICAL_ALIGNMENT_TOP and l.position.y == text.position.y
				and text.position.y == float(SkillPracticeBox.BUTTON_CAPTION_TOP) and SkillPracticeBox.BUTTON_CAPTION_TOP == 6,
				"%s %s: OURS, the caption's top at 6, a row above the layout's ClientRect 7 (%.1f)" % [tag, n, l.position.y])
			_check(l.get_meta(UiBuilder.CLIENT_RECT_META, Rect2i()) == Rect2i(0, 6, 0, 0),
				"%s %s: only the top inset changes, the others as authored (%s)" % [tag, n,
					l.get_meta(UiBuilder.CLIENT_RECT_META, Rect2i())])
		box.free()
	# NEGATIVE: the raise is this box's, not the rule's -- another 76x24
	# button built from the same ClientRect 0,7,0,0 keeps its caption at 7.
	var other := _built_other_button()
	var ol := other.get_node_or_null("ButtonLabel") as Label if other != null else null
	_check(ol != null and ol.position.y == 7.0,
		"NEGATIVE: a 0,7,0,0 button outside the box keeps its caption at 7 (%s)" % [str(ol.position.y) if ol != null else "none"])
	if other != null:
		other.free()

## A lone 76x24 button with the practice box's ClientRect, built by the same
## builder rule outside the box.
func _built_other_button() -> Control:
	var builder := UiBuilder.new(null, UiTextTable.parse(("1\tUIIT_CTL_CONFIRM\t\t\t\t\t\t\tConfirm").to_utf16_buffer()))
	var layout := UiLayoutParser.parse("Interface Text\n\nSection = Create,\"0,0,0,0\",\"0\"\n{\n%s}\n" %
		_ctl("GDR_OTHER_BTN", "CIFButton", "10,10,76,24", 3, "UIIT_CTL_CONFIRM", "", 1, 0, "0,7,0,0"))
	var root_ctl := builder.build_section(layout, "Create")
	if root_ctl == null:
		return null
	var b := root_ctl.get_node_or_null("GDR_OTHER_BTN") as Control
	if b != null:
		root_ctl.remove_child(b)
	root_ctl.free()
	return b

func _built_practice_box(box_mode: int) -> SkillPracticeBox:
	var rows := PackedStringArray()
	for pair in [["UIIT_CTL_CONFIRM", "Confirm"], ["UIIT_CTL_CANCEL", "Cancel"], ["UIIT_STT_NEED_SP", "Points"],
			["UIIT_STT_CIRCULATION_PRACTICE_SKILL_WND", "Skill box"], ["UIIT_STT_CIRCULATION_PRACTICE_MASTERY_WND", "Mastery box"]]:
		rows.append("1\t%s\t\t\t\t\t\t\t%s" % pair)
	var builder := UiBuilder.new(null, UiTextTable.parse(("\n".join(rows)).to_utf16_buffer()))
	var cache: Dictionary = builder.get("_layout_cache")
	cache[SkillPracticeBox.LAYOUT] = UiLayoutParser.parse(_practice_layout())
	var box := SkillPracticeBox.new()
	if not box.build(builder, box_mode, 101, {"name": "Smash", "level": 1, "cost": 2, "sp": 9}):
		box.free()
		return null
	return box

func _ctl(control_name: String, type: String, rect: String, id: int, text := "", ddj := "",
		halign := 0, valign := 0, client := "0,0,0,0") -> String:
	return "\t%s:%s\n\t{\n\t\tClientRect=RECT,\"%s\"\n\t\tDDJ=STRING,\"%s\"\n\t\tFontIndex=INTEGER,\"0\"\n\t\tHAlign=INTEGER,\"%d\"\n\t\tID=INTEGER,\"%d\"\n\t\tRect=RECT,\"%s\"\n\t\tStyle=INTEGER,\"0\"\n\t\tText=STRING,\"%s\"\n\t\tVAlign=INTEGER,\"%d\"\n\t}\n" % [
		control_name, type, client, ddj, halign, id, rect, text, valign]

func _practice_layout() -> String:
	var body := ""
	body += _ctl("GDR_SKLPB_NEEDSP_AMOUNT", "CIFStatic", "170,254,89,24", 23, "", "", 1, 1)
	body += _ctl("GDR_SKLPB_NEEDSP", "CIFStatic", "43,255,119,20", 22, "UIIT_STT_NEED_SP", "", 2, 1)
	body += _ctl("GDR_SKLPB_NEXTSTATEMSG", "CIFStatic", "6,225,307,20", 21, "", "", 1, 1)
	body += _ctl("GDR_SKLPB_BTN_CANCEL", "CIFButton", "162,288,76,24", 20, "UIIT_CTL_CANCEL", "", 1, 0, "0,7,0,0")
	body += _ctl("GDR_SKLPB_BTN_PRACTICE", "CIFButton", "81,288,76,24", 19, "UIIT_CTL_CONFIRM", "", 1, 0, "0,7,0,0")
	body += _ctl("GDR_SKLPB_MASTERYNAME", "CIFStatic", "59,60,190,12", 17, "", "", 1)
	body += _ctl("GDR_SKLPB_SKILLNAME", "CIFStatic", "76,52,168,20", 13, "", "", 1, 1)
	body += _ctl("GDR_SKLPB_FILL_COLOR", "CIFStatic", "20,101,280,112", 8)
	body += _ctl("GDR_SKLPB_BGTILE2", "CIFNormalTile", "16,217,288,101", 6)
	body += _ctl("GDR_SKLPB_BGTILE", "CIFNormalTile", "16,40,288,57", 5)
	return "Interface Text\n\nSection = Create,\"0,0,0,0\",\"0\"\n{\n%s}\n" % body

## Round 786: the skill window draws the re-use display on a learned skill's
## slot, as the bar does (READ: its icon is a CIFSlotWithHelp of kind 0x49,
## CIFSkillSlot::Create 0x6a0980, drawn by the same 0x67cfb0). One 16-pixel
## cell of the (synthetic, MEASURED-size) 256 x 256 sheet over the 32 x 32 icon.
func _test_cooldowns() -> void:
	var m := _model(1)
	var row: Dictionary = m["rows"][0]
	(row["slots"][1] as Dictionary)["meta"] = {"skill_id": 102}
	(row["slots"][3] as Dictionary)["meta"] = {"skill_id": 303}
	var view := SkillBoard.new()
	view.build(m)
	var sheets := {SkillDelayOverlay.DELAY_DDJ: ImageTexture.create_from_image(Image.create(256, 256, false, Image.FORMAT_RGBA8)),
		SkillDelayOverlay.CHARGE_DDJ: ImageTexture.create_from_image(Image.create(64, 64, false, Image.FORMAT_RGBA8))}
	var sheet_for := func(path: String) -> Texture2D: return sheets.get(path)
	var frames := {102: [17, -1], 303: [-1, 6]}
	var asked: Array = []
	var frames_for := func(id: int) -> Array:
		asked.append(id)
		return frames.get(id, [-1, -1])
	view.set_cooldowns(frames_for, sheet_for)
	asked.sort()
	_check(asked == [102, 303], "only the learned slots are asked (got %s)" % str(asked))
	var row0 := view.find_child("SkillRows", true, false).get_child(0)
	var over := row0.get_node_or_null("Slot1/Delay") as TextureRect
	var a: AtlasTexture = over.texture as AtlasTexture if over != null else null
	_check(over != null and over.visible and a != null and a.region == Rect2(16, 16, 16, 16),
		"a cooling skill's slot shows ONE 16-pixel delay cell (got %s)" % (str(a.region) if a != null else "none"))
	_check(over != null and over.position == Vector2.ZERO and over.size == Vector2(32, 32),
		"over the icon's 32 x 32, not the 36 x 56 slot")
	var icon := row0.get_node("Slot1/Icon")
	var tab := row0.get_node_or_null("Slot1/LevelTab")
	_check(over != null and over.get_index() == icon.get_index() + 1 and tab != null and over.get_index() < tab.get_index(),
		"right over the icon, under the level badge")
	_check(view.cooldown_shown(303).slice(0, 2) == ["charge", 6], "the charged flash on another (got %s)" % str(view.cooldown_shown(303)))
	_check(row0.get_node_or_null("Slot0/Delay") == null, "NEGATIVE: an unlearned slot draws none")
	frames.clear()
	view.set_cooldowns(frames_for, sheet_for)
	_check(view.cooldown_shown(102) == [] and view.cooldown_shown(303) == [], "the time and the tail over: nothing drawn")
	view.free()

## Round 786 (the user: "when hovering over skills you should see the blue
## windows but it shows the native game gui instead"): no control of the
## board carries Godot's tooltip_text; every help goes to tip_wirer (HudPanels
## routes it to the original's bubble), a skill's as its rows' Callable.
func _test_tips() -> void:
	var model := _model(2)
	var rows_fn := func() -> Array: return [{"text": "Strike Smash Lv 1", "color": Color.WHITE, "bold": true, "icon": true}]
	(model["rows"][0]["slots"][1] as Dictionary)["tip"] = rows_fn
	model["header"]["tooltip"] = "Bicheon"
	(model["rows"][0]["slots"][0] as Dictionary)["button_tooltip"] = "Consumed MP: 7"
	var wired: Dictionary = {}
	var wirer := func(c: Control, src: Variant) -> void: wired[c] = src
	var view := SkillBoard.new()
	view.tip_wirer = wirer
	view.build(model)
	var natives := 0
	for n in view.find_children("*", "Control", true, false):
		if (n as Control).tooltip_text != "":
			natives += 1
	_check(natives == 0, "NEGATIVE: no control on the board has a native tooltip_text (got %d)" % natives)
	var rows := view.find_child("SkillRows", true, false)
	var icon := rows.get_child(0).get_node("Slot1/Icon") as Control
	_check(wired.has(icon) and wired[icon] is Callable and String(((wired[icon] as Callable).call() as Array)[0]["text"]) == "Strike Smash Lv 1",
		"a skill slot's help is its rows' Callable, handed to tip_wirer")
	var plain := rows.get_child(0).get_node("Slot3/Icon") as Control
	_check(wired.has(plain) and String(wired[plain]) == "t", "a slot with only a tooltip string hands that string over")
	var btn := rows.get_child(0).get_node("Slot0/Button") as Control
	_check(wired.has(btn) and String(wired[btn]) == "Consumed MP: 7", "the ADD button's help goes the same way")
	var group := rows.get_child(0).get_node("GroupIcon") as Control
	_check(wired.has(group) and String(wired[group]) == "Group 0", "the group icon's help (its name, 0x69effd) too")
	view.free()
	# Without a wirer (a test or tool), the help stays on the meta, still not native.
	var bare := SkillBoard.new()
	bare.build(model)
	var bicon := bare.find_child("SkillRows", true, false).get_child(0).get_node("Slot1/Icon") as Control
	_check(bicon.tooltip_text == "" and bicon.get_meta("tip") is Callable, "no wirer: the rows wait on the meta, no tooltip_text")
	bare.free()
