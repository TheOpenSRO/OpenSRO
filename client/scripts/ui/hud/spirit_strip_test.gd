extends SceneTree

## Round 1149: the devil's spirit's skill strip on the inventory's avatar page.
## Synthetic ids and texts:
##   godot4 --headless --path client --script res://scripts/ui/hud/spirit_strip_test.gd

## HudPanels names the autoloads, so it is loaded once they stand.
const STRIP := "GDR_AVATAR_SKILL_WND"
const SPIRIT := 900001
const SKILL_A := 700001
const SKILL_B := 700002

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _spirit(seconds: int, plus: int = 5) -> ItemInstance:
	var it := ItemInstance.new()
	it.ref_item_id = SPIRIT
	it.opt_level = plus
	it.durability = (1 << 31) | seconds
	return it

func _mouse(button: MouseButton, pressed: bool, at: Vector2) -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = button
	e.pressed = pressed
	e.position = at
	e.global_position = at
	return e

func _def(type: String, size: Vector2i) -> UiLayoutParser.ControlDef:
	var d := UiLayoutParser.ControlDef.new()
	d.type = type
	d.name = "X"
	d.rect = Rect2i(Vector2i.ZERO, size)
	return d

## A skilldata row as the index reads it: an active self buff in no mastery.
func _skill_row(id: int) -> PackedStringArray:
	var c := PackedStringArray()
	c.resize(120)
	c.fill("0")
	c[SkillBuffCatalog.COL_ID] = str(id)
	c[3] = _code(id)
	c[SkillBuffCatalog.COL_LEVEL] = "1"
	c[8] = "2"
	c[SkillBuffCatalog.COL_NAME] = "N%d" % id
	c[SkillBuffCatalog.COL_DESC] = "D%d" % id
	return c

func _code(id: int) -> String:
	return ("SKILL_MALL_NASRUN_TT_%d" if id == SKILL_A else "SKILL_EVENT_AMALRUN_TT_%d") % id

func _initialize() -> void:
	await process_frame
	var net: Node = root.get_node("NetClient")
	# The holder draws nothing; a list row still has its layers.
	var b := UiBuilder.new(null)
	var holder := b.build_control(_def("CIFEquipSkillSlotWnd", Vector2i(177, 50)))
	_check(holder.get_child_count() == 0 and holder.size == Vector2(177, 50), "the strip's window is an empty holder of its size")
	var row := b.build_control(_def("CIFPartyMatchSlot", Vector2i(400, 24)))
	_check(row.get_node_or_null("ItemIcon") != null, "a list row is still built as a slot")
	holder.free()
	row.free()

	var script: GDScript = load("res://scripts/ui/hud/hud_panels.gd")
	var p: Control = script.new()
	var tip_meta: StringName = script.get_script_constant_map()["BUBBLE_TIP_META"]
	root.add_child(p)
	p.spirit_skills_of = func(id: int, plus: int) -> PackedInt32Array:
		return PackedInt32Array([SKILL_A, SKILL_B]) if id == SPIRIT and plus == 5 else PackedInt32Array()
	p.skill_row_of = func(id: int) -> Dictionary:
		return SkillBuffCatalog.parse_row(_skill_row(id))
	p.skill_text_of = func(key: String) -> String: return "text " + key
	p._load_items()
	var item := ItemTableReader.Item.new()
	item.type_ids = PackedInt32Array([3, 1, 14, 1])
	p._items[SPIRIT] = item
	_check(p.item_types(SPIRIT) == PackedInt32Array([3, 1, 14, 1]), "the synthetic spirit is a 3/1/14/1 (got %s)" % str(p.item_types(SPIRIT)))
	var w := HudWindow.new()
	w.panel_root = Control.new()
	w.add_child(w.panel_root)
	var strip := Control.new()
	strip.name = STRIP
	strip.size = Vector2(177, 50)
	w.panel_root.add_child(strip)
	root.add_child(w)
	p._windows["inventory"] = w

	net.last_avatar_instances = {4: _spirit(600)}
	p._fill_spirit_strip(w, true)
	var a := strip.get_node("SpiritSlot0") as TextureRect
	var third := strip.get_node("SpiritSlot2") as TextureRect
	_check(a.visible and not third.visible and not (strip.get_node("SpiritSlotBg2") as Control).visible, "two skills: two slots show, the others hide")
	_check(p.is_skill_known(SKILL_A) and p.is_skill_known(SKILL_B) and not p.is_skill_known(SKILL_A + 9), "a worn awake spirit's skills may go on a quick slot")

	# The help.
	_check(a.has_meta(tip_meta) and not third.has_meta(tip_meta), "a slot with a skill has its help, an empty one none")
	var said := ItemTooltipLines.as_text((a.get_meta(tip_meta)["source"] as Callable).call())
	_check(said.contains("text N%d" % SKILL_A) and said.contains("text D%d" % SKILL_A), "the help names and describes the skill (got %s)" % said)

	for id in [SKILL_A, SKILL_B]:
		_check(SelfCast.plan(p.skill_reach(id), false) == SelfCast.PLAN_SELF, "%s is cast on the player with nothing selected" % _code(id))

	# The mouse.
	var used := []
	p.skill_use_requested.connect(func(id: int, code: String) -> void: used.append([id, code]))
	a.texture = ImageTexture.create_from_image(Image.create(32, 32, false, Image.FORMAT_RGBA8))
	var at := a.get_global_rect().get_center()
	a.gui_input.emit(_mouse(MOUSE_BUTTON_RIGHT, false, at))
	_check(used == [[SKILL_A, _code(SKILL_A)]], "a right click casts it as a skill (got %s)" % str(used))
	a.gui_input.emit(_mouse(MOUSE_BUTTON_LEFT, false, at))
	var held: Dictionary = p.held_icon.payload if p.held_icon != null and p.held_icon.is_holding() else {}
	_check(held.get("kind") == "skill" and held.get("skill_id") == SKILL_A and held.get("code") == _code(SKILL_A),
		"a left click picks its icon up as a skill's (got %s)" % str(held))

	# A worn socket stone's skill is picked up the same way (round 1150).
	p.held_icon.cancel()
	var stone: TextureRect = p._stone_slot(0, {"option": SKILL_B, "stone": 5})
	root.add_child(stone)
	stone.texture = a.texture
	stone.gui_input.emit(_mouse(MOUSE_BUTTON_LEFT, false, stone.get_global_rect().get_center()))
	_check(p.held_icon.is_holding() and p.held_icon.payload.get("skill_id") == SKILL_B, "a stone's skill is picked up with a click")
	p.held_icon.cancel()
	stone.queue_free()

	# The quick slots: kept when the time runs out, cleared when taken off.
	var lost := []
	p.spirit_skills_lost.connect(func(ids: PackedInt32Array) -> void: lost.append(ids))
	p._note_worn_spirit(false)
	net.last_avatar_instances = {4: _spirit(0)}
	p._fill_spirit_strip(w, false)
	p._note_worn_spirit(true)
	_check(lost.is_empty() and not p.is_skill_known(SKILL_A), "its time over: the skill is not usable, its quick slots stay")
	_check(not a.visible and not a.has_meta(tip_meta), "the slot empties, help and all")
	net.last_avatar_instances = {}
	p._note_worn_spirit(true)
	p._note_worn_spirit(true)
	_check(lost == [PackedInt32Array([SKILL_A, SKILL_B])], "taken off: its skills are lost, once (got %s)" % str(lost))

	if _failures == 0:
		print("ALL PASS")
	quit(1 if _failures > 0 else 0)
