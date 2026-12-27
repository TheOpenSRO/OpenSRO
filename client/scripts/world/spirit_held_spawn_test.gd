extends SceneTree

## Round 1083's op 2: a clip found in a devil's spirit's stance group hides
## the body's held items. The local player's stand loop goes through
## _held_for_clip every frame, but another player's body drew its spawn loop
## directly and never asked, so their weapon stayed in hand while the devil
## stance played. The exchange portrait read the skeleton's weapon_group meta
## (the fallback group) instead of the stance look, so the partner's picture
## stood in their weapon idle.
##
## Run headless:
##   godot --headless --path client --script res://scripts/world/spirit_held_spawn_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await process_frame
	var world := _make_world()
	if world != null:
		await _test_spawn(world)
		_test_exchange_portrait(world)
		root.remove_child(world)
		world.free()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

func _make_world() -> Node:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"var groups_seen: Array = []",
		"func _ready() -> void:",
		"\tpass",
		"func _physics_process(_delta: float) -> void:",
		"\tpass",
		"func _process(_delta: float) -> void:",
		"\tpass",
		"func _input(_event: InputEvent) -> void:",
		"\tpass",
		"func _unhandled_input(_event: InputEvent) -> void:",
		"\tpass",
		"func _exit_tree() -> void:",
		"\tpass",
		"func _build_assembled_character(_look: CharacterLook, _body: String = \"\") -> Skeleton3D:",
		"\tvar s := Skeleton3D.new()",
		"\ts.set_meta(\"body\", _body)",
		"\tvar w := Node3D.new()",
		"\tw.name = \"Weapon\"",
		"\tw.set_meta(HeldItems.VISUAL_SLOT_META, HeldItems.SLOT_WEAPON)",
		"\ts.add_child(w)",
		"\treturn s",
		"func _body_animation_for(_gender: String, action_type: int, group: String = \"default\") -> BanReader.ParsedAnimation:",
		"\tgroups_seen.append([action_type, group])",
		"\tvar a := BanReader.ParsedAnimation.new()",
		"\ta.animation_name = \"group:%s:type%d\" % [group, action_type]",
		"\ta.duration_ms = 1000",
		"\tvar b := BanReader.Bone.new()",
		"\tb.keyframes.append(BanReader.Keyframe.new())",
		"\tb.keyframes.append(BanReader.Keyframe.new())",
		"\ta.bones.append(b)",
		"\ta.set_meta(BsrReader.CLIP_META, [action_type, group])",
		"\treturn a",
		"func _body_animation_path(_gender: String, action_type: int, group: String) -> String:",
		"\treturn \"group:%s:type%d\" % [group, action_type]",
		"func _look_group(look: CharacterLook, _body: String) -> String:",
		"\treturn \"avatar_nasrun2\" if look.spirit_skill != \"\" else \"default\"",
		"func _show_loading_screen(_region_id: int = -1) -> int:",
		"\treturn 0",
		"func _reload_zone_assets(_zone: String, _frame: String = \"\") -> void:",
		"\tpass",
		"func _place_at_zone_spawn(_zone: String) -> bool:",
		"\treturn true",
		"func _drain_initial_load(_started: int, _frames: int = 0) -> void:",
		"\tpass",
		""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a subclass of World3D.gd compiles")
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	if not sub.can_instantiate() or scene == null:
		return null
	var warm := Label.new()
	warm.text = "Bram Cleo Dara Eun Aria 0123456789"
	root.add_child(warm)
	var world: Node = scene.instantiate()
	world.set_script(sub)
	root.add_child(world)
	return world

func _snap(id: int, name: String) -> WorldNet.EntitySnapshot:
	var s := WorldNet.EntitySnapshot.new()
	s.character_id = id
	s.char_name = name
	s.gender = CharacterNet.GENDER_CHINA_MAN
	return s

func _test_spawn(world: Node) -> void:
	var look := CharacterLook.new()
	look.spirit_skill = "SKILL_TEST_NASRUN"
	var looks: Dictionary = world.get("_other_looks")
	looks[50] = look
	world.call("_spawn_result_others", [_snap(50, "Bram")], [])
	var give_up := Time.get_ticks_msec() + 30000
	while not (world.get("_other_gaits") as Dictionary).has(50) and Time.get_ticks_msec() < give_up:
		await process_frame
		world.call("_pump_other_builds")
	_check((world.get("_other_gaits") as Dictionary).has(50), "Bram is spawned as an assembled body")
	var gait: Dictionary = (world.get("_other_gaits") as Dictionary).get(50, {})
	var skel = gait.get("skeleton")
	var weapon = skel.get_node_or_null("Weapon") if skel != null else null
	_check(weapon != null and not bool(weapon.visible),
		"a body spawned in the devil stance hides its held weapon (visible %s)" % (str(weapon.visible) if weapon != null else "no weapon"))
	_check(String(gait.get("group", "")) == "avatar_nasrun2", "and its loop uses the spirit group")
	world.call("_seat_result_others", [50])
	_check(weapon != null and bool(weapon.visible),
		"a sitting loop (default group) shows the held weapon again (visible %s)" % (str(weapon.visible) if weapon != null else "no weapon"))

func _test_exchange_portrait(world: Node) -> void:
	var fake := GDScript.new()
	fake.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/ui/hud/hud_panels.gd\"",
		"var portraits: Array = []",
		"func exchange_window_full() -> bool:",
		"\treturn true",
		"func set_exchange_portrait(own: bool, _body: Skeleton3D, clip: BanReader.ParsedAnimation, _light: Array = []) -> void:",
		"\tportraits.append([own, clip])",
		""]))
	_check(fake.reload() == OK and fake.can_instantiate(), "the HUD stub compiles")
	var hud = fake.new()
	world.set("_hud_panels", hud)
	(world.get("groups_seen") as Array).clear()
	world.call("_exchange_portraits", 50)
	var groups: Array = world.get("groups_seen")
	var last_group := String(groups[-1][1]) if not groups.is_empty() else ""
	# Round 1196 (READ c:0x7b2a20 -> 0xa619e0): the picture has no spirit.
	_check(last_group == "default",
		"the partner's exchange portrait stands without the devil stance (got '%s')" % last_group)
	var portraits: Array = hud.get("portraits")
	_check(portraits.size() == 1 and not bool(portraits[0][0]),
		"the partner portrait was handed to the window")
