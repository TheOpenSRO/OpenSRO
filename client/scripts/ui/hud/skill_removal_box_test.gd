extends SceneTree

## Round 895: the withdrawal's level box (SkillRemovalBox) against what the
## client does (the class's header has the addresses). The layout is
## synthetic but carries the authored names, types, IDs and rects of
## resinfo\ifskillremovalbox.txt's controls the box drives (MEASURED from the
## archive; no textures, no archive text). Synthetic skills and numbers.
##
##   godot4 --headless --path client --script res://scripts/ui/hud/skill_removal_box_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _c(control_name: String, type: String, rect: String, id: int, text: String = "") -> String:
	return "\t%s:%s\n\t{\n\t\tDDJ=STRING,\"\"\n\t\tFontIndex=INTEGER,\"0\"\n\t\tHAlign=INTEGER,\"0\"\n\t\tID=INTEGER,\"%d\"\n\t\tRect=RECT,\"%s\"\n\t\tStyle=INTEGER,\"0\"\n\t\tText=STRING,\"%s\"\n\t}\n" % [
		control_name, type, id, rect, text]

func _layout() -> String:
	var b := ""
	b += _c("GDR_SKLRB_TEXT_CURRENTMONEY_GOLD", "CIFStatic", "257,188,30,13", 35)
	b += _c("GDR_SKLRB_TEXT_NEEDMONEY_GOLD", "CIFStatic", "257,167,30,13", 34)
	b += _c("GDR_SKLRB_TEXT_CURRENTMONEY", "CIFStatic", "24,188,70,13", 33)
	b += _c("GDR_SKLRB_TEXT_NEEDMONEY", "CIFStatic", "24,164,70,13", 32)
	b += _c("GDR_SKLRB_TEXT_TOTAL_WITHDRAW_SP", "CIFStatic", "14,139,115,13", 31)
	b += _c("GDR_SKLRB_BTN_CANCEL", "CIFButton", "158,212,76,24", 23, "UIIT_STT_CANCEL")
	b += _c("GDR_SKLRB_BTN_OK", "CIFButton", "77,212,76,24", 22, "UIIT_STT_CIRCULATION_WITHDRAW_SKILL")
	b += _c("GDR_SKLRB_BTN_RECOVER", "CIFButton", "141,98,19,12", 21)
	b += _c("GDR_SKLRB_BTN_DOWNGRADE", "CIFButton", "141,110,19,12", 20)
	b += _c("GDR_SKLRB_SKILLNAME", "CIFStatic", "88,78,125,13", 19)
	b += _c("GDR_SKLRB_SKILLICON", "CIFStatic", "28,80,32,32", 18)
	b += _c("GDR_SKLRB_WITHDRAW_POTION", "CIFStatic", "32,43,80,13", 17)
	b += _c("GDR_SKLRB_WITHDRAWED_LEVEL", "CIFStatic", "249,105,20,13", 16)
	b += _c("GDR_SKLRB_TARGETLEVEL", "CIFStatic", "85,104,50,13", 15)
	b += _c("GDR_SKLRB_CURRENTLEVEL", "CIFStatic", "217,78,30,13", 14)
	b += _c("GDR_SKLRB_CURRENTMONEY", "CIFStatic", "102,183,156,24", 13)
	b += _c("GDR_SKLRB_NEEDMONEY", "CIFStatic", "102,158,156,24", 12)
	b += _c("GDR_SKLRB_TOTALPOINT", "CIFStatic", "135,133,156,24", 11)
	return "Interface Text\n\nSection = Create,\"0,0,0,0\",\"0\"\n{\n%s}\n" % b

func _builder() -> UiBuilder:
	var rows := PackedStringArray()
	for k in ["UIIT_STT_LEVEL_LV", "UIIT_STT_UNIT", "UIIT_STT_CIRCULATION_WITHDRAW_SKILL",
			"UIIT_STT_CANCEL", "UIIT_STT_CIRCULATION_WITHDRAW_SKILL_WND", "UIIT_STT_CIRCULATION_WITHDRAW_MASTERY_WND"]:
		rows.append("1\t%s\t\t\t\t\t\t\t<%s>" % [k, k])
	var builder := UiBuilder.new(null, UiTextTable.parse(("\n".join(rows)).to_utf16_buffer()))
	var cache: Dictionary = builder.get("_layout_cache")
	cache[SkillRemovalBox.LAYOUT] = UiLayoutParser.parse(_layout())
	return builder

func _text(box: SkillRemovalBox, control: String) -> String:
	var n := box.find_child(control, true, false)
	if n == null:
		return "<missing>"
	if n is Label:
		return (n as Label).text
	var l := n.get_node_or_null("Text") as Label
	if l == null:
		for c in (n as Node).find_children("*", "Label", true, false):
			l = c
	return l.text if l != null else "<no label>"

func _btn(box: SkillRemovalBox, control: String) -> BaseButton:
	return box.find_child(control, true, false) as BaseButton

func _opts(type: int) -> Dictionary:
	# A level-3 skill whose levels cost 10/20/30 SP (top first 30, 20, 10) and
	# need mastery 1/3/5; a learned dependant needs its level 1, so 2 can go.
	return {"kind": SkillRemovalBox.Kind.SKILL, "id": 103, "type": type, "level": 3,
		"limit": SkillWithdrawNet.skill_limit(3, [1]), "potions": 5, "sp_costs": [30, 20, 10],
		"gold_ms": [5, 3, 1], "gold_min": 7, "gold": 100000, "potion_name": "Potion", "name": "Strike"}

func _test_state() -> void:
	var box := SkillRemovalBox.new()
	box.setup(_opts(SkillWithdrawNet.TYPE_HERBALIST))
	_check(box.nmax == 2 and box.n == 0, "n starts at 0, n_max = min(limit 2, 5 potions)")
	box.down()
	box.down()
	box.down()
	_check(box.n == 2, "the down arrow stops at n_max")
	_check(box.target_level() == 1, "the target is the level less n")
	_check(box.sp_back() == 40, "type 2: 50 SP shown as 40")
	_check(box.gold_needed() == 1960, "type 2's gold: (1.5 + 1.3) * 700")
	box.up()
	box.up()
	box.up()
	_check(box.n == 0, "the up arrow stops at 0")
	var three := SkillRemovalBox.new()
	var o := _opts(SkillWithdrawNet.TYPE_POTION)
	o["potions"] = 1
	three.setup(o)
	three.down()
	three.down()
	_check(three.n == 1, "one potion: one level")
	_check(three.sp_back() == 30 and three.gold_needed() == 0, "type 3: the whole SP, no gold")
	box.free()
	three.free()

func _test_built(builder: UiBuilder) -> void:
	var box := SkillRemovalBox.new()
	root.add_child(box)
	_check(box.build(builder, _opts(SkillWithdrawNet.TYPE_HERBALIST)), "the box builds from its layout")
	_check(box.size == SkillRemovalBox.SIZE, "OURS size")
	_check(_text(box, "GDR_SKLRB_CURRENTLEVEL") == "<UIIT_STT_LEVEL_LV> 3", "the current level, \"%s %d\"")
	_check(_text(box, "GDR_SKLRB_TARGETLEVEL") == "<UIIT_STT_LEVEL_LV> 3", "the level after, with n 0")
	_check(_text(box, "GDR_SKLRB_WITHDRAW_POTION") == "Potion 5 <UIIT_STT_UNIT>", "the potion line \"%s %d %s\"")
	_check(_btn(box, "GDR_SKLRB_BTN_RECOVER").disabled, "the up arrow is grey at n 0")
	_check(not _btn(box, "GDR_SKLRB_BTN_DOWNGRADE").disabled, "the down arrow is live")
	var sent: Array = []
	box.confirmed.connect(func(k: int, id: int, t: int) -> void: sent.append([k, id, t]))
	box.confirm()
	_check(sent.is_empty() and box.visible, "OK with n 0 sends nothing")
	_btn(box, "GDR_SKLRB_BTN_DOWNGRADE").pressed.emit()
	_btn(box, "GDR_SKLRB_BTN_DOWNGRADE").pressed.emit()
	_check(box.n == 2 and _btn(box, "GDR_SKLRB_BTN_DOWNGRADE").disabled, "two downs reach n_max and grey the arrow")
	_check(_text(box, "GDR_SKLRB_TARGETLEVEL") == "<UIIT_STT_LEVEL_LV> 1", "the level after follows n")
	_check(_text(box, "GDR_SKLRB_WITHDRAWED_LEVEL") == "2", "the levels taken")
	_check(_text(box, "GDR_SKLRB_TOTALPOINT") == "40", "the SP back at 80 %")
	_check(_text(box, "GDR_SKLRB_NEEDMONEY") == "1960", "the gold needed")
	_check(_text(box, "GDR_SKLRB_CURRENTMONEY") == "100000", "the gold held")
	_btn(box, "GDR_SKLRB_BTN_OK").pressed.emit()
	_check(sent == [[SkillRemovalBox.Kind.SKILL, 103, 1]], "OK sends the skill with target cur - n")
	_check(not box.visible, "and hides the box, no confirm")

	var three := SkillRemovalBox.new()
	root.add_child(three)
	var o := _opts(SkillWithdrawNet.TYPE_POTION)
	o["kind"] = SkillRemovalBox.Kind.MASTERY
	o["id"] = 257
	three.build(builder, o)
	var gold := three.find_child("GDR_SKLRB_NEEDMONEY", true, false) as CanvasItem
	_check(gold != null and not gold.visible, "type 3 hides the gold rows (OURS)")
	var cancelled := [false]
	three.cancelled.connect(func() -> void: cancelled[0] = true)
	_btn(three, "GDR_SKLRB_BTN_CANCEL").pressed.emit()
	_check(cancelled[0] and not three.visible, "Cancel hides the box")

func _init() -> void:
	_test_state()
	_test_built(_builder())
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)
