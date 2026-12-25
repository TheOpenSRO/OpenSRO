extends SceneTree

## Round 785's client review: the merged client's defects, each driven
## through World3D's own handlers on a World3D.tscn whose frame hooks do
## nothing (self_cast_fx_test.gd's pattern), with synthetic tables, bodies,
## clips and effects -- never game data. Run headless on the render box:
## `client/tools/remote_godot.sh tests`. Every check here FAILs on d8b43cf7.
##
## 1. another player's Ghost Walk slide arrives (the eased walk no longer
##    pulls it back), leaves an afterimage per 20 units covered, and a slide
##    held back ends at its time limit;
## 2. no script calls a NetClient method that is not there (list_quests);
## 4. a one-shot started during a cast's WAIT hold plays once; a held die
##    clip survives the cast's end; death and a walk order end the cast;
## 5. a zone change undoes this player's abnormal-state look;
## 6. a monster's death and its forgetting drop its state look and clip
##    speed; a gone skeleton's speed is pruned;
## 7. an OpAttackResult naming a plain swing leaves a pending cast pending;
##    one naming the skill answers it; one naming nothing keeps the old rule;
## 10. a self cast's act shoots only its own decoration;
## 11. a swing's turn yields to a walked leg, a slide and a pick-up;
## 12. a blow drawn after a newer HP report does not write its older HP;
## 14. the dungeon minimap clears the field's quest signs.

var _failures := 0
var _net: Node
var _made: Array = []
var _tex: Texture2D = ImageTexture.create_from_image(Image.create(2, 2, false, Image.FORMAT_RGBA8))

const OWN := 4242
const T := BsrReader.AnimationEntry

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	var watchdog := create_timer(90.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await process_frame
	_test_net_calls()
	_net = root.get_node_or_null("NetClient")
	_check(_net != null, "the NetClient autoload is there")
	if _net != null:
		_tables()
		var world := _make_world()
		if world != null:
			_net.set("own_character_id", OWN)
			_net.set("current_character_name", "Aria")
			world.call("_sync_own_id")
			_setup_player(world)
			_test_myopia(world)
			_test_other_slide(world)
			_test_slide_limit(world)
			_test_ghost_walk_recovery(world)
			_test_sprint_trail(world)
			_test_remote_sprint(world)
			_test_attack_overlap(world)
			_test_one_shots(world)
			_test_zone_change_states(world)
			_test_monster_states(world)
			_test_late_knock(world)
			_test_result_routing(world)
			_test_quick_casts(world)
			_test_broken_basic(world)
			_test_plain_start(world)
			_test_pvp_basic(world)
			_test_combo(world, true)
			_test_combo(world, false)
			_test_act_shoots_own(world)
			_test_pvp_contact(world)
			await _test_mixed_area(world)
			_test_faces(world)
			await _test_late_strike(world)
			_test_dungeon_signs(world)
			SkillEffects.reset()
			StateLook.clear()
			root.remove_child(world)
			world.free()
		_net.set("own_character_id", -1)
		_net.set("_connected", false)
		_net.set("_peer", null)
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

# --- 2: every NetClient call names something NetClient has --------------------

func _scripts(dir: String, out: Array) -> void:
	var d := DirAccess.open(dir)
	if d == null:
		return
	for f in d.get_files():
		if f.ends_with(".gd"):
			out.append(dir.path_join(f))
	for sub in d.get_directories():
		_scripts(dir.path_join(sub), out)

func _test_net_calls() -> void:
	var net := root.get_node_or_null("NetClient")
	if net == null:
		_check(false, "the NetClient autoload is there")
		return
	var consts: Dictionary = (net.get_script() as Script).get_script_constant_map()
	var re := RegEx.new()
	re.compile("(?<![\\w.])NetClient\\.(\\w+)")
	var files: Array = []
	_scripts("res://scripts", files)
	var missing := PackedStringArray()
	for path in files:
		var text := FileAccess.get_file_as_string(path)
		var n := 0
		for line in text.split("\n"):
			n += 1
			var code := line
			var hash := code.find("#")
			if hash >= 0:
				code = code.substr(0, hash)
			for m in re.search_all(code):
				var name := m.get_string(1)
				if net.has_method(name) or net.has_signal(name) or name in net or consts.has(name):
					continue
				if name in ["connect", "disconnect", "is_connected", "call", "get", "set", "has_method", "set_meta",
						"get_meta", "has_meta", "emit_signal", "call_deferred", "get_node_or_null"]:
					continue
				missing.append("%s:%d NetClient.%s" % [path.get_file(), n, name])
	_check(files.size() > 100 and missing.is_empty(),
		"every NetClient.<name> in %d scripts is a method, signal, property or constant of it (finding 2; missing: %s)" % [
			files.size(), ", ".join(missing)])

# --- the tables and the world ---------------------------------------------------

func _utf16(text: String) -> PackedByteArray:
	var out := PackedByteArray([0xFF, 0xFE])
	out.append_array(text.to_utf16_buffer())
	return out

func _skill_row(id: int, code: String, group: String) -> String:
	return "1\t%d\t%d\t%s\tname\t%s\t0\t1\t0\t0\t0\r\n" % [id, id, code, group]

func _row(id: String, ani: String, ev: int, act: String, obj: String) -> String:
	var cols: Array = ["label", id, ani, str(ev), "FALSE", "none", "none", "0", "0", "0", "0", "1",
		"0,0", act, "MOV_NONE,0,0,0", "0,0,0", "false,0,0,0,0,false", "test\\", obj, "none", "0,0,0",
		"none", "0,0,0", "none", "0", "none", "none", "none"]
	return "\t".join(PackedStringArray(cols)) + "\r\n"

func _tables() -> void:
	var sd := _skill_row(114, "TEST_GHOST_A_01", "TEST_GHOST_A")
	sd += _skill_row(150, "TEST_SELFHEAL_A_01", "TEST_SELFHEAL_A")
	sd += _skill_row(160, "TEST_BOLT_A_01", "TEST_BOLT_A")
	sd += _skill_row(170, "TEST_SPRINT_A_01", "TEST_SPRINT_A")
	sd += _skill_row(191, "SKILL_EU_CROSSBOW_BASE_01", "TEST_BASIC")
	sd += _skill_row(192, "SKILL_CH_SWORD_BASE_01", "TEST_SPRINT_A")
	for i in 3:
		sd += _skill_row(180 + i, "TEST_COMBO_A_%dS_01" % (i + 1), "TEST_COMBO_A")
	SkillAudio.set_tables(SkillAudio.parse_skills(_utf16(sd)), {})
	var text := "#section skilleffectset\r\n"
	text += _row("TEST_BASIC", "SHOT", 1, "AT_MOV_1TAR", "arrow.efp").replace("FALSE", "TRUE").replace("MOV_NONE,0,0,0", "MOV_STRAIGHT,0,400,400")
	text += _row("TEST_GHOST_A", "WAIT", 0, "AT_LOOP", "move_wait.efp")
	text += _row("TEST_SPRINT_A", "SHOT", 0, "AT_LOOP", "sprint.efp")
	text += _row("TEST_SPRINT_A", "SHOT", 1, "AT_ONE_FOLLOW", "none").replace("FALSE", "TRUE")
	for i in 3:
		text += _row("TEST_COMBO_A", "SHOT", i + 1, "AT_ONE_FOLLOW", "none").replace("FALSE", "TRUE")
	text += _row("PARAM_BU", "ACT_L", 0, "AT_LOOP", "status_burn.efp")
	text += _row("PARAM_FB", "ACT_L", 0, "AT_LOOP", "status_frostbite.efp")
	text += _row("PARAM_FZ", "ACT_L", 0, "AT_LOOP", "icing_on.efp")
	text += _row("PARAM_SLOW", "ACT_L", 0, "AT_LOOP", "status_slow.efp")
	SkillEffects.reset()
	SkillEffects.set_rows(SkillEffects.parse_rows(_utf16(text)), {114: [0, 0], 150: [0, 0], 160: [0, 0],
		180: [0, 0, 181], 181: [0, 0, 182], 182: [0, 0, 0]})
	SkillEffects.effect_factory = _effect

## A tiny synthetic effect: one 3-frame plate particle.
func _effect(path: String) -> EfpEffect:
	var n := EfpReader.EfpNode.new()
	n.frames = 3
	var ex := EfpReader.EfpCommand.new()
	ex.name = "NormalTimeExtinct"
	n.extinct = ex
	var em := EfpReader.EfpCommand.new()
	em.name = "StaticEmit"
	em.value = {"type": "SEFStaticEmit", "delay": 0, "duration": 1, "interval": 1, "max_live": 1, "per_trigger": 1.0}
	n.emit.append(em)
	var rd := EfpReader.EfpCommand.new()
	rd.name = "RenderPlate"
	n.render = rd
	var vw := EfpReader.EfpCommand.new()
	vw.name = "ViewNone"
	n.view = vw
	n.state = EfpReader.EfpRenderState.new()
	n.state.src_blend = 5
	n.state.dest_blend = 2
	var ref := EfpReader.EfpMeshRef.new()
	ref.textures = PackedStringArray(["t.ddj"])
	n.meshes.append(ref)
	var fx := EfpEffect.from_template(EfpSim.compile(n), func(p): return _tex if p == "t.ddj" else null, func(_p): return null, 5)
	_made.append([path.get_file(), fx])
	return fx

func _made_named(name: String) -> Array:
	var out: Array = []
	for m in _made:
		if m[0] == name:
			out.append(m[1])
	return out

func _make_world() -> Node:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"var anims := {}",
		"var own_results: Array = []",
		"var strikes: Array = []",
		"var numbers: Array = []",
		"var markers: Array = []",
		"var basic_entry: BsrReader.AnimationEntry",
		"func _body_animation_entry(body: String, action_type: int, group: String) -> BsrReader.AnimationEntry:",
		"\tif basic_entry != null and action_type == 26:",
		"\t\treturn basic_entry",
		"\treturn super._body_animation_entry(body, action_type, group)",
		"var target_hp: Array = []",
		"func _set_target_hp(hp: int, _max_hp: int) -> void:",
		"\ttarget_hp.append(hp)",
		"func _damage_text(_body: Node3D, _art: int, amount: int, _player: bool, _own: bool, _character: bool = true) -> void:",
		"\tnumbers.append(amount)",
		"func _ready() -> void:",
		"\tpass",
		"func _physics_process(_delta: float) -> void:",
		"\tpass",
		"func _process(_delta: float) -> void:",
		"\tpass",
		"func _exit_tree() -> void:",
		"\tpass",
		"func _skill_anisets() -> Dictionary:",
		"\treturn {\"TEST_GHOST_A\": {\"ready\": [], \"wait\": [32], \"shot\": [], \"group\": \"DEFAULT\"},",
		"\t\t\"TEST_SPRINT_A\": {\"ready\": [], \"wait\": [], \"shot\": [26], \"group\": \"default\"},",
		"\t\t\"TEST_COMBO_A\": {\"ready\": [], \"wait\": [], \"shot\": [26], \"group\": \"default\"},",
		"\t\t\"TEST_BASIC\": {\"ready\": [], \"wait\": [], \"shot\": [26], \"group\": \"default\"},",
		"\t\t\"TEST_SELFHEAL_A\": {\"ready\": [], \"wait\": [91], \"shot\": [26], \"group\": \"default\"},",
		"\t\t\"TEST_BOLT_A\": {\"ready\": [], \"wait\": [91], \"shot\": [26], \"group\": \"default\"}}",
		"func _body_animation_for(_body: String, action_type: int, _group: String = \"default\") -> BanReader.ParsedAnimation:",
		"\treturn anims.get(action_type)",
		"func _body_animation_path(_body: String, action_type: int, _group: String) -> String:",
		"\treturn \"t%d.ban\" % action_type",
		"func _deco_clip_info(_body: String, _group: String, _action_type: int) -> Dictionary:",
		"\treturn {\"ms\": 1000, \"events\": markers}",
		"func _own_skill_result(result: CombatNet.AttackResult, skill: int, code: String) -> void:",
		"\tif skill == 170:",
		"\t\tsuper._own_skill_result(result, skill, code)",
		"\town_results.append([skill, code])",
		"func _show_own_strike(attacked: CombatNet.MonsterAttacked, write_hp: bool = true) -> void:",
		"\tstrikes.append([attacked.target_hp, write_hp])",
		"func _play_monster_action(_monster_id: int, _action_type: int, _hold: bool = false, _lead_in: float = 0.0) -> float:",
		"\treturn 1.0",
		"func _monster_action_seconds(_monster_id: int, _action_type: int) -> float:",
		"\treturn 1.0",
		"func _monster_strike_seconds(_monster_id: int, _action_type: int = BsrReader.AnimationEntry.TYPE_ATTACK) -> float:",
		"\treturn 0.2",
		"func _refresh_dungeon_minimap() -> void:",
		"\tpass",
		""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a subclass of World3D.gd compiles (it overrides _show_own_strike(attacked, write_hp))")
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	if not sub.can_instantiate() or scene == null:
		return null
	var world: Node = scene.instantiate()
	world.set_script(sub)
	root.add_child(world)
	SkillEffects.own_body = world.get("player")
	return world

## A clip of `ms` with two keyframes (a one-shot _play_player_once takes).
func _anim(ms: int) -> BanReader.ParsedAnimation:
	var a := BanReader.ParsedAnimation.new()
	a.duration_ms = ms
	var b := BanReader.Bone.new()
	b.keyframes.append(BanReader.Keyframe.new())
	b.keyframes.append(BanReader.Keyframe.new())
	a.bones.append(b)
	return a

var _wait_clip: BanReader.ParsedAnimation
var _shot_clip: BanReader.ParsedAnimation
var _hit_clip: BanReader.ParsedAnimation
var _die_clip: BanReader.ParsedAnimation
var _pick_clip: BanReader.ParsedAnimation

func _setup_player(world: Node) -> void:
	var player: Node3D = world.get("player")
	var skel := Skeleton3D.new()
	skel.add_bone("Bip01")
	player.add_child(skel)
	world.set("_player_skeleton", skel)
	world.set("_player_body", "TESTBODY")
	_wait_clip = _anim(1000)
	_shot_clip = _anim(800)
	_hit_clip = _anim(500)
	_die_clip = _anim(1500)
	_pick_clip = _anim(700)
	world.set("anims", {91: _wait_clip, 26: _shot_clip, T.TYPE_HIT: _hit_clip, T.TYPE_DIE: _die_clip,
		T.TYPE_PICKUP: _pick_clip, 32: _wait_clip})

func _deco_phase(world: Node, body: Node3D) -> int:
	var e: Dictionary = world.call("_deco_on", body)
	return (e["deco"] as SkillDeco).phase if not e.is_empty() else -1

# --- 1: another player's slide --------------------------------------------------

func _test_other_slide(world: Node) -> void:
	var other := Node3D.new()
	other.set_meta("character_id", 5151)
	world.add_child(other)
	(world.get("_other_bodies") as Dictionary)[5151] = other
	(world.get("_other_body_targets") as Dictionary)[5151] = Vector3.ZERO
	_made.clear()
	var mv := SkillNet.SkillMove.new()
	mv.character_id = 5151
	mv.skill_id = 114
	mv.x = 100.0
	mv.y = 0.0
	mv.z = 0.0
	world.call("_on_skill_moved", mv)
	var waits := _made_named("move_wait.efp")
	_check(waits.size() == 1 and _deco_phase(world, other) == SkillDeco.WAIT, "the slide's cast holds WAIT with its loop effect")
	var frames := 0
	var arrived_at := -1
	for f in 120:
		world.call("_tick_skill_slides", 1.0 / 60.0)
		world.call("_step_other_bodies", 1.0 / 60.0, 1)
		frames += 1
		if not (world.get("_skill_slides") as Dictionary).has(other.get_instance_id()) and arrived_at < 0:
			arrived_at = f
	var at := other.position
	_check(arrived_at >= 0 and arrived_at <= 13 and at.distance_to(Vector3(100, 0, 0)) < 0.01,
		"another player's 100-unit slide arrives in 0.2 s at 500 u/s and stays there (frame %d, at %s; finding 1)" % [arrived_at, str(at)])
	_check(_deco_phase(world, other) == -1, "its arrival ends the cast (no WAIT left holding)")
	var n := _made_named("move_wait.efp").size() - 1
	_check(n >= 4 and n <= 5, "an afterimage every 20 units covered: %d for 100 units (READ, FUN_00a50f70)" % n)
	_check(Vector3((world.get("_other_body_targets") as Dictionary)[5151]).distance_to(Vector3(100, 0, 0)) < 0.01,
		"the walk's target is the slide's end")
	(world.get("_other_bodies") as Dictionary).erase(5151)
	(world.get("_other_body_targets") as Dictionary).erase(5151)
	other.free()

## A slide something holds back ends at its time limit, and leaves no
## afterimage for distance it never covered.
func _test_slide_limit(world: Node) -> void:
	var pinned := Node3D.new()
	world.add_child(pinned)
	_made.clear()
	world.call("_start_deco", pinned, 114, null, "pinned", {"due_ms": -1})
	var done := [0]
	var on_arrive := func() -> void: done[0] += 1
	world.call("_start_skill_slide", pinned, Vector3(100, 0, 0), 500.0, 20.0, "pinned", on_arrive, 114)
	var t := 0.0
	while t < 3.0 and done[0] == 0:
		pinned.position = Vector3.ZERO
		world.call("_tick_skill_slides", 1.0 / 60.0)
		t += 1.0 / 60.0
	_check(done[0] == 1 and t <= 1.3, "a slide held back ends at its limit (%.2f s for a 0.2 s slide; finding 1)" % t)
	var n := _made_named("move_wait.efp").size() - 1
	_check(n == 0, "and leaves no afterimage for ground it never covered (got %d)" % n)
	world.call("_end_deco", pinned, "test")
	pinned.free()

## The 500 ms gate begins on the ground request. Advance its clock and
## the actual slide independently to include latency without sleeping.
func _test_ghost_walk_recovery(world: Node) -> void:
	var player: Node3D = world.get("player")
	var original := player.global_transform
	var last := Vector3(350, 0, 0)
	_check(world.get("_ghost_walk_until_ms") == 0, "another player's slide never gates this player")
	var before := Time.get_ticks_msec()
	world.call("_send_self_cast", 114, "TEST_GHOST_A_01", SkillNet.TARGET_GROUND, Vector3(100, 0, 0))
	var until := int(world.get("_ghost_walk_until_ms"))
	_check(until >= before + 500 and until <= Time.get_ticks_msec() + 500, "ground request starts a 500 ms gate")
	world.set("_fx_self_cast", {})
	for distance in [100, 245]:
		player.global_position = Vector3.ZERO
		world.call("_begin_ghost_walk", 1000)
		var to := Vector3(distance, 0, 0)
		world.call("_start_skill_slide", player, to, 500.0, 20.0, "Ghost Walk", Callable(), 114)
		_check(world.call("_issue_walk", Vector3(300, 0, 0)) == "queued", "click saved in flight")
		world.call("_tick_skill_slides", 0.2)
		world.call("_step_ghost_walk", 1200, false)
		_check(world.call("_issue_walk", last) == "queued", "latest ground click replaces the first")
		_check(world.call("_start_heading_run", Vector3.RIGHT) == "ignore", "no early heading run")
		world.call("_step_ghost_walk", 1499, false)
		_check(not world.get("_has_move_target"), "no movement at 499 ms")
		world.call("_step_ghost_walk", 1500, false)
		if distance == 245:
			_check(not world.get("_has_move_target"), "a late slide keeps its remaining travel")
			world.call("_tick_skill_slides", 0.30)
			world.call("_step_ghost_walk", 1550, false)
		_check(player.global_position == to and world.get("_has_move_target") and world.get("_move_target") == last,
			"walk from landing as soon as both timer and slide end")
		_check(world.get("_ghost_walk_click") == Vector3.INF, "click consumed once")
		world.set("_has_move_target", false)
		world.set("_player_move_order", false)
	world.call("_begin_ghost_walk", 2000)
	world.call("_issue_walk", last)
	world.call("_arrow_reset")
	_check(world.get("_ghost_walk_click") == Vector3.INF and world.get("_ghost_walk_until_ms") == 0,
		"death or zone reset discards the destination and timer")
	player.global_transform = original

## A SHOT-only move leaves the row's stationary particle, never a second
## body. A later bare hit marker replaces that row, and a short dash must
## not cut off the attack. Also exercise a frame covering several intervals.
func _test_sprint_trail(world: Node) -> void:
	var player: Node3D = world.get("player")
	var original := player.global_transform
	player.global_position = Vector3.ZERO
	_made.clear()
	var cast: Dictionary = world.call("_start_deco", player, 170, null, "sprint", {"no_clip": true})
	var to := Vector3(160, 0, 0)
	world.call("_start_skill_slide", player, to, 500.0, 20.0, "sprint", Callable(), 170)
	world.call("_tick_skill_slides", 0.04)
	_check(_made.size() == 1, "no mark at exactly 20 units")
	world.call("_tick_skill_slides", 0.1)
	var marks := _made_named("sprint.efp")
	_check(marks.size() == 2, "one moving effect and one mark after a long frame")
	if marks.size() == 2:
		var mark: EfpEffect = marks[1]
		_check(marks[0].loop and not marks[0].static_host and not mark.loop and mark.static_host, "only the attached effect loops")
		_check(mark.reserved and mark.placed_at().distance_to(Vector3(70,0,0)) < 0.01, "mark at the caster's feet")
		world.call("_tick_skill_slides", 0.01)
		mark.step_pre(0.01)
		_check(mark.placed_at().distance_to(Vector3(70,0,0)) < 0.01, "mark stays behind")
		_check(_made.size() == 3, "spacing remainder carried to the next frame")
	var before := _made.size()
	var quality := SkillEffects.quality
	SkillEffects.quality = SkillEffects.EFFECTS_NONE
	world.call("_tick_skill_slides", 0.03)
	SkillEffects.quality = quality
	_check(_made.size() == before, "effect quality applies to the trail")
	world.call("_run_deco", cast, [["group", SkillDeco.SHOT, 1]])
	world.call("_tick_skill_slides", 0.06)
	_check(_made.size() == before, "a bare hit event stops the trail")
	var aim = cast["target"]
	var gone := Node3D.new()
	cast["target"] = gone
	gone.free()
	world.call("_run_deco", cast, [["group", SkillDeco.SHOT, 1]])
	_check(typeof(cast["target"]) == TYPE_NIL, "a target gone in mid-cast is let go of")
	cast["target"] = aim
	world.call("_tick_skill_slides", 0.2)
	world.call("_finish_slide_cast", player, 170)
	_check(_deco_phase(world, player) == SkillDeco.SHOT, "a short dash leaves the strike playing")
	world.call("_end_deco", player, "test")
	player.global_transform = original

## A move and cast start for the same rush are two packets for one clip.
func _test_remote_sprint(world: Node) -> void:
	var other := Node3D.new()
	var skel := Skeleton3D.new()
	skel.add_bone("Bip01")
	other.add_child(skel)
	world.add_child(other)
	var id := 5152
	other.set_meta("character_id", id)
	(world.get("_other_bodies") as Dictionary)[id] = other
	(world.get("_other_gaits") as Dictionary)[id] = {"moving": false, "skeleton": skel, "body": "TESTBODY", "group": "default"}
	_made.clear()
	var mv := SkillNet.SkillMove.new()
	mv.character_id = id
	mv.skill_id = 170
	mv.x = 60
	world.call("_on_skill_moved", mv)
	var sc := SkillNet.SkillCast.new()
	sc.caster_id = id
	sc.caster_kind = SkillNet.OWNER_CHARACTER
	sc.skill_id = mv.skill_id
	sc.phase = SkillNet.CAST_START
	world.call("_on_skill_cast", sc)
	_check(_made_named("sprint.efp").size() == 1, "move and cast share one effect")
	world.call("_tick_skill_slides", 0.05)
	world.call("_tick_skill_slides", 0.05)
	world.call("_tick_skill_slides", 0.05)
	_check(_made_named("sprint.efp").size() == 3 and _deco_phase(world, other) == SkillDeco.SHOT,
		"the observer sees both trail marks and the ongoing strike")
	world.call("_end_deco", other, "test")
	for key in ["_other_bodies", "_other_body_targets", "_other_gaits", "_other_awake"]:
		(world.get(key) as Dictionary).erase(id)
	other.free()

# --- 4: one-shots under a cast's WAIT hold ----------------------------------------

## A hit during the wind-up, hold or release adds a reaction. It must
## never replace the primary clip or move its events to another clock.
func _test_attack_overlap(world: Node) -> void:
	var mixer: ClipMixer = world.get("_player_mixer")
	var e := {"own": true, "body": "TESTBODY", "group": "default", "code": "TEST_BOLT_A"}
	for phase in [SkillDeco.READY, SkillDeco.WAIT, SkillDeco.SHOT]:
		var wait: bool = phase == SkillDeco.WAIT
		var clip := _wait_clip if wait else _shot_clip
		world.set("_player_anim_time", 2.0 + phase)
		world.call("_deco_play_clip", e, phase, 91 if wait else 26, wait)
		world.call("_mix_player", null, -1)
		var serial := mixer.serial_of(clip)
		var start: float = world.get("_player_one_shot_start")
		mixer.step(70.0)
		world.call("_play_player_struck")
		world.call("_mix_player", null, -1)
		_check(mixer.time_ms(_hit_clip) == 0.0 and world.get("_player_one_shot") == clip
			and world.get("_player_one_shot_loop") == wait and world.get("_player_one_shot_start") == start,
			"phase %d keeps its own clock and loop through a hit during fade-in" % phase)
		mixer.step(300.0)
		var t := mixer.time_ms(clip)
		world.call("_play_player_struck")
		world.call("_mix_player", null, -1)
		_check(serial != 0 and mixer.serial_of(clip) == serial and t > 0.0 and mixer.time_ms(clip) == t
			and mixer.time_ms(_hit_clip) == 0.0, "another hit restarts only the reaction in phase %d" % phase)
		mixer.step(100.0)
		_check(mixer.time_ms(clip) > t, "the attack continues after the second blow")
		world.call("_deco_stop_clip", e)
	world.call("_play_player_attack", _shot_clip)
	world.call("_play_player_struck")
	_check(world.get("_player_one_shot") == _shot_clip, "a plain swing keeps its clip too")
	var knock: PlayerKnock = world.get("_knock")
	knock.knock_down(OWN, 0)
	var down := _anim(400)
	(world.get("anims") as Dictionary)[PlayerKnock.ANI_DOWN_DAMAGE] = down
	world.call("_play_player_struck")
	_check(world.get("_player_one_shot") == down, "a downed character still plays down damage")
	knock.forget(OWN)
	world.call("_play_player_attack", _shot_clip)
	world.set("_player_dead", true)
	world.call("_play_player_struck")
	_check(world.get("_player_one_shot") == _die_clip and world.get("_player_one_shot_hold"),
		"death still takes over a swing")
	world.set("_player_dead", false)
	world.set("_player_one_shot_hold", false)
	world.set("_player_one_shot", null)
	world.call("_play_player_struck")
	_check(world.get("_player_one_shot") == _hit_clip, "outside the attack, a hit plays normally")
	world.set("_player_one_shot", null)
	world.call("_mix_player", null, -1)
	mixer.clear()

func _test_one_shots(world: Node) -> void:
	var player: Node3D = world.get("player")
	# (a) Explicitly replacing a clip must not transfer its repeat flag.
	world.call("_start_deco", player, 160, null, "test bolt", {"due_ms": -1, "code": "TEST_BOLT_A_01"})
	_check(world.get("_player_one_shot") == _wait_clip and bool(world.get("_player_one_shot_loop")),
		"the cast's WAIT clip repeats while it holds")
	world.call("_play_player_once", _hit_clip)
	_check(world.get("_player_one_shot") == _hit_clip and not bool(world.get("_player_one_shot_loop")),
		"a replacement one-shot during the hold plays once (finding 4)")
	world.call("_end_deco", player, "test", false)
	# (b) the die clip during the hold: once, and held through the cast's end.
	world.call("_start_deco", player, 160, null, "test bolt", {"due_ms": -1, "code": "TEST_BOLT_A_01"})
	world.call("_hold_player_one_shot", _die_clip)
	_check(world.get("_player_one_shot") == _die_clip and not bool(world.get("_player_one_shot_loop")),
		"the die clip during the hold does not loop (the body falls once)")
	world.call("_end_deco", player, "test", true)
	_check(world.get("_player_one_shot") == _die_clip and bool(world.get("_player_one_shot_hold")),
		"the cast's end leaves the held die clip (a dead player does not stand)")
	world.set("_player_one_shot_hold", false)
	world.set("_player_one_shot", null)
	# (c) death ends the cast.
	world.call("_start_deco", player, 160, null, "test bolt", {"due_ms": -1, "code": "TEST_BOLT_A_01"})
	world.call("_enter_dead_state", 0)
	_check(_deco_phase(world, player) == -1, "death ends this player's cast")
	world.set("_player_dead", false)
	world.set("_player_one_shot_hold", false)
	world.set("_player_one_shot", null)
	# (d) a walk order waits for the cast (round 1020), then stands no longer
	# in its WAIT clip.
	world.call("_start_deco", player, 160, null, "test bolt", {"due_ms": -1, "code": "TEST_BOLT_A_01"})
	var r := String(world.call("_issue_walk", player.position + Vector3(200, 0, 0)))
	_check(r == "held" and _deco_phase(world, player) != -1 and not bool(world.get("_has_move_target")),
		"a click-walk during the hold waits for the cast (%s)" % r)
	world.call("_end_deco", player, "test", true)
	world.call("_step_held_walk", false)
	_check(bool(world.get("_has_move_target")) and world.get("_player_one_shot") == null,
		"and walks when it is over (no glide in the WAIT pose)")
	world.set("_has_move_target", false)
	world.set("_player_move_order", false)
	player.velocity = Vector3.ZERO

# --- 5: the zone change undoes this player's state look ---------------------------

func _test_zone_change_states(world: Node) -> void:
	var player: Node3D = world.get("player")
	_made.clear()
	var st := StatusNet.ObjectStatus.new()
	st.owner_kind = 0
	st.owner_id = OWN
	st.mask = 0x8 | 0x2
	world.call("_on_object_status", st)
	var burn := _made_named("status_burn.efp")
	_check(is_equal_approx(float(world.get("_player_clip_speed")), 0.5) and StateLook.tinted(player) and burn.size() == 1,
		"burn and frostbite on this player: its pulse, its clip speed 0.5, the burn's loop")
	world.call("_replace_others_for_arrival", [], [])
	_check(is_equal_approx(float(world.get("_player_clip_speed")), 1.0), "after the zone change the clips run at 1 (finding 5; got %s)" % world.get("_player_clip_speed"))
	_check(not StateLook.tinted(player), "and the pulse is gone")
	_check((world.get("_state_looks") as Dictionary).is_empty() and (world.get("_abnormal_states") as Dictionary).is_empty(),
		"and the books are empty")
	_check(burn.size() == 1 and (not is_instance_valid(burn[0]) or not bool((burn[0] as EfpEffect).loop)),
		"and the PARAM_ aura is let go")

# --- 6: a monster's death and its forgetting --------------------------------------

func _mob(world: Node, id: int) -> Array:
	var mob := Node3D.new()
	world.add_child(mob)
	var skel := Skeleton3D.new()
	skel.add_bone("Bip01")
	mob.add_child(skel)
	(world.get("_monster_bodies") as Dictionary)[id] = mob
	return [mob, skel]

func _status(world: Node, id: int, mask: int) -> void:
	var st := StatusNet.ObjectStatus.new()
	st.owner_kind = 1
	st.owner_id = id
	st.mask = mask
	world.call("_on_object_status", st)

## The normal blow can start death before an earlier skill's hit key.
func _test_late_knock(world: Node) -> void:
	var id := 782
	var mob: Node3D = _mob(world, id)[0]
	mob.set_meta("monster_id", id)
	mob.position = Vector3(4000, -37, 4000)
	world.call("_begin_monster_death", id)
	world.call("_start_skill_slide", mob, Vector3(4050, 0, 4000), 250.0, 0.0, "knockback")
	world.call("_tick_skill_slides", 0.1)
	_check(mob.position.y == -37, "a late knock cannot lift a corpse while the map loads")
	world.call("_tick_skill_slides", 0.15)
	_check(mob.position == Vector3(4050, -37, 4000) and world.get("_monster_heights_pending").has(id),
		"a missing landing keeps the last height and books a retry")
	var group := Node3D.new()
	group.position = Vector3(4000, -40, 4000)
	world.add_child(group)
	var region := NvmReader.ParsedRegion.new()
	region.heights.resize(NvmReader.HEIGHT_COUNT)
	region.heights.fill(0.0)
	var graph := NavGraph.build(region, [])
	(world.get("_grid") as RegionGridState).add_nav_graph(4, 4, graph, group)
	world.call("_step_monster_bodies", 0.02)
	_check(mob.position == Vector3(4050, -40, 4000) and not world.get("_monster_heights_pending").has(id),
		"a stationary corpse settles when the landing loads")
	world.call("_forget_monster", id)
	group.free()

func _test_monster_states(world: Node) -> void:
	var speeds: Dictionary = world.get("_clip_speeds")
	# Frozen, then killed.
	var a := _mob(world, 777)
	_status(world, 777, 0x1)
	_check(speeds.has((a[1] as Skeleton3D).get_instance_id()) and is_zero_approx(float(speeds[(a[1] as Skeleton3D).get_instance_id()])),
		"a frozen monster's clips hold")
	world.call("_begin_monster_death", 777)
	_check(not speeds.has((a[1] as Skeleton3D).get_instance_id()), "its death lets its die clip run at full speed (finding 6)")
	_check(not (world.get("_state_looks") as Dictionary).has("monster:777"), "and its look is forgotten")
	# Frostbitten (a pulse and half speed), then killed.
	var b := _mob(world, 778)
	_status(world, 778, 0x2)
	_check(StateLook.tinted(b[0]) and is_equal_approx(float(speeds.get((b[1] as Skeleton3D).get_instance_id(), 1.0)), 0.5),
		"a frostbitten monster pulses at half speed")
	world.call("_begin_monster_death", 778)
	_check(not StateLook.tinted(b[0]) and not speeds.has((b[1] as Skeleton3D).get_instance_id()),
		"its death ends the pulse and the half speed: it falls all the way")
	# Slowed, then forgotten.
	var c := _mob(world, 779)
	_status(world, 779, 0x100)
	var c_skel := (c[1] as Skeleton3D).get_instance_id()
	_check(speeds.has(c_skel), "a slowed monster's clips run at 0.75")
	world.call("_forget_monster", 779)
	_check(not speeds.has(c_skel) and not (world.get("_state_looks") as Dictionary).has("monster:779"),
		"forgetting it drops its clip speed and its look")
	# A skeleton freed without either: pruned.
	var gone := Skeleton3D.new()
	var gone_id := gone.get_instance_id()
	speeds[gone_id] = 0.5
	gone.free()
	world.call("_step_clip_speeds", 1.0 / 60.0)
	_check(not speeds.has(gone_id), "a gone skeleton's clip speed is pruned")
	for id in [777, 778, 779]:
		(world.get("_monster_bodies") as Dictionary).erase(id)
	for m in [a[0], b[0], c[0]]:
		if is_instance_valid(m):
			(m as Node).free()

# --- 7: the attack result names what it answers ----------------------------------

func _u32(v: int) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(4)
	b.encode_u32(0, v)
	return b

func _u64(v: int) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(8)
	b.encode_s64(0, v)
	return b

func _attack_reply(monster: int, damage: int, tail: PackedByteArray) -> PackedByteArray:
	var out := PackedByteArray([0, 0])
	out.append_array(_u32(damage))
	out.append_array(_u32(500))
	out.append(0)
	out.append_array(_u32(0))
	out.append_array(_u32(100))
	out.append(0)
	out.append_array(_u32(0))
	out.append(0)
	out.append_array(_u64(0))
	out.append_array(PackedByteArray([0, 0, 0]))
	out.append_array(_u64(monster))
	out.append(1)
	out.append_array(_u64(0))
	out.append_array(_u64(0))
	if not tail.is_empty():
		var wall := PackedByteArray()
		wall.resize(13)
		out.append_array(wall)
		out.append_array(tail)
	return out

func _tail(target: int, damage: int, skill_id: int) -> PackedByteArray:
	var h := SkillHits.new()
	h.target_id = target
	h.flags = SkillHits.FLAG_DAMAGE
	h.hit_count = 1
	var t := SkillHits.Target.new()
	t.id = target
	t.id_kind = 1
	var hit := SkillHits.Hit.new()
	hit.kind = SkillHits.KIND_HIT
	hit.flags = 1
	hit.damage = damage
	t.hits.append(hit)
	h.targets.append(t)
	h.target_kind = 1
	h.skill_id = skill_id
	return SkillHits.encode(h)

func _test_result_routing(world: Node) -> void:
	# The bytes: the section's trailing u32 is read, and its absence is -1.
	var with_id := SkillHits.decode(_tail(555, 100, 160), 0)
	var without := _tail(555, 100, -1)
	_check(with_id != null and with_id.skill_id == 160 and with_id.size == _tail(555, 100, 160).size(),
		"the 0xAB section's trailing u32 is the answered skill (finding 7)")
	var old := SkillHits.decode(without, 0)
	_check(old != null and old.skill_id == -1 and not old.has_skill_id(), "a section without it (an older server) says nothing (-1)")
	var cut := _tail(555, 100, 160)
	cut.resize(cut.size() - 2)
	var c := SkillHits.decode(cut, 0)
	_check(c != null and c.skill_id == -1, "a cut u32 is not read")
	var results: Array = world.get("own_results")
	results.clear()
	var handler := Callable(world, "_on_attack_result")
	_net.connect("attack_result", handler)
	_net.set("_peer", StreamPeerBuffer.new())
	_net.set("_connected", true)
	_net.get("_attacks_in_flight").clear()
	world.set("_pending_skill_id", 160)
	world.set("_pending_skill_hit_code", "TEST_BOLT_A_01")
	world.set("_last_attack_target", 555)
	# A keep-up's plain swing, named 0, in flight while the cast was sent.
	_net.call("_dispatch", Packet.new(CombatNet.OP_ATTACK_RESULT, _attack_reply(555, 90, _tail(555, 90, 0))))
	_check(results.is_empty() and int(world.get("_pending_skill_id")) == 160 and String(world.get("_pending_skill_hit_code")) == "TEST_BOLT_A_01",
		"a result naming a plain swing is drawn as a swing; the cast stays pending (got %s)" % str(results))
	_net.call("_dispatch", Packet.new(CombatNet.OP_ATTACK_RESULT, _attack_reply(555, 300, _tail(555, 300, 160))))
	_check(results.size() == 1 and results[0] == [160, "TEST_BOLT_A_01"] and int(world.get("_pending_skill_id")) == 0,
		"the result naming the skill is the cast's answer (got %s)" % str(results))
	# An older server's result while a cast is pending: the old rule.
	results.clear()
	world.set("_pending_skill_id", 160)
	world.set("_pending_skill_hit_code", "TEST_BOLT_A_01")
	_net.call("_dispatch", Packet.new(CombatNet.OP_ATTACK_RESULT, _attack_reply(555, 300, _tail(555, 300, -1))))
	_check(results.size() == 1 and results[0][0] == 160, "a result naming nothing answers the pending cast, as before")
	_net.disconnect("attack_result", handler)
	world.set("_pending_skill_id", 0)
	world.set("_pending_skill_hit_code", "")
	world.set("_last_attack_target", -1)
	world.set("_player_one_shot", null)

# --- 10: a self cast's act shoots its own decoration only -------------------------

func _test_quick_casts(world: Node) -> void:
	var player: Node3D = world.get("player")
	var mob := Node3D.new()
	world.add_child(mob)
	mob.position = player.position + Vector3(15, 0, 0)
	world.get("_monster_bodies")[610] = mob
	var faces: Dictionary = world.get("_combat_faces")
	faces.erase(player.get_instance_id())
	_net.get("_attacks_in_flight").clear()
	_net.call("_remember_attack", 160, 610, SkillNet.TARGET_ENTITY)
	_check(world.call("_hold_cast_approach"), "an approach waits for the first start packet during a round trip")
	_net.get("_attacks_in_flight")[0]["sent_ms"] -= 1000
	_check(not world.call("_hold_cast_approach"), "a missing start cannot leave an approach stuck")
	_net.call("_remember_attack", 170, 620, SkillNet.TARGET_ENTITY)
	world.set("_pending_skill_id", 170)
	var sc := SkillNet.SkillCast.new()
	sc.caster_kind = SkillNet.OWNER_CHARACTER
	sc.caster_id = OWN
	sc.cast_id = 997
	sc.phase = SkillNet.CAST_START
	sc.target_type = SkillNet.TARGET_ENTITY
	sc.target_id = 610
	sc.skill_id = 160
	world.call("_on_skill_cast", sc)
	_check(world.call("_is_winding_up", 160) and faces.has(player.get_instance_id()),
		"a second key sent before the first start still lets the owner face the first target during preparation")
	_net.call("_remember_attack", 180, 0, SkillNet.TARGET_GROUND)
	var ground := CombatNet.AttackResult.new()
	ground.target_type_echoed = true
	ground.target_type = SkillNet.TARGET_GROUND
	_net.call("_match_attack", ground)
	_check(ground.monster_id == 0 and not _net.call("awaiting_attack", 180, 0, SkillNet.TARGET_GROUND),
		"a ground reply with no skill leaves an outstanding monster attack in place")
	var reply := CombatNet.AttackResult.new()
	reply.error = "refused"
	reply.hits = SkillHits.new()
	reply.hits.skill_id = 170
	_net.call("_match_attack", reply)
	_check(reply.monster_id == 620 and _net.call("awaiting_attack", 160, 610, SkillNet.TARGET_ENTITY),
		"the overtaking refusal consumes its own request and uses its own target")
	world.call("_on_attack_result", reply)
	_check(world.call("_is_winding_up", 160), "refusal of the next key leaves the shot running")
	world.set("_pending_skill_id", 160)
	reply.hits.skill_id = 160
	reply.monster_id = 610
	world.call("_on_attack_result", reply)
	_check(world.call("_is_winding_up", 160), "refusal of a repeated key does not cancel the accepted windup")
	var snap := CombatNet.MonsterSnapshot.new()
	snap.x = player.position.x + 143.0
	snap.z = player.position.z
	world.get("_monster_snapshots")[610] = snap
	world.set("_pending_attack", {"monster": 610, "skill": 170, "stop": 136.0, "reach": 190.0, "tight": true})
	world.set("_has_move_target", false)
	world.call("_step_pending_attack")
	_check(not world.get("_has_move_target") and not world.get("_pending_attack").is_empty(),
		"an extra approach step for a moving target cannot interrupt a windup")
	sc.phase = SkillNet.CAST_CANCEL
	world.call("_on_skill_cast", sc)
	_check(not faces.has(player.get_instance_id()), "cancelling the shot stops its turn")
	world.call("_step_pending_attack")
	_check(world.get("_has_move_target"), "the deferred approach resumes when the cast ends")
	world.set("_has_move_target", false)
	world.set("_pending_attack", {})
	world.get("_monster_snapshots").erase(610)
	_check(not world.call("_is_winding_up", 160), "the server can still interrupt that exact cast")
	world.set("_pending_skill_id", 0)
	world.set("_player_one_shot", null)
	faces.erase(player.get_instance_id())
	_net.get("_attacks_in_flight").clear()
	world.get("_monster_bodies").erase(610)
	mob.free()

func _test_broken_basic(world: Node) -> void:
	var saved: Array = _net.get("last_equipment_durabilities")
	var gear: Dictionary = world.get("_player_equipped_last")
	var old := gear.duplicate()
	var slot := EquipmentNet.SLOT_WEAPON
	gear[slot] = 10000
	for current in [-1, 1, 0]:
		_net.set("last_equipment_durabilities", [{"slot": slot, "current": current}])
		_check(world.call("_weapon_broken") == (current == 0), "weapon serviceability at %d" % current)
	world.call("_attack_monster", 711)
	_check(world.get("_pending_attack").is_empty() and not _net.call("awaiting_attack", 0, 711, SkillNet.TARGET_ENTITY)
			and not world.get("_log_tail").is_empty() and world.get("_log_tail")[-1].contains("broken"),
		"broken weapon warns before an approach or attack request")
	_check(gear.get(slot) == 10000, "a refused swing leaves the weapon visible")
	gear.erase(slot)
	_check(not world.call("_weapon_broken"), "an empty slot permits punching")
	gear.assign(old)
	_net.set("last_equipment_durabilities", saved)

func _test_plain_start(world: Node) -> void:
	var player: Node3D = world.get("player")
	var mob := Node3D.new()
	world.add_child(mob)
	mob.position = player.position + Vector3(0, 0, 50)
	world.get("_monster_bodies")[711] = mob
	var entry := BsrReader.AnimationEntry.new()
	entry.action_type = 26
	entry.events = [PackedInt32Array([600, T.EVENT_HIT])]
	world.set("basic_entry", entry)
	var gear: Dictionary = world.get("_player_equipped_last")
	var kinds: Dictionary = world.get("_item_kinds")
	var weapon = gear.get(EquipmentNet.SLOT_WEAPON)
	gear[EquipmentNet.SLOT_WEAPON] = 10000
	kinds[10000] = 12
	_net.get("_attacks_in_flight").clear()
	_net.call("_remember_attack", 160, 710, SkillNet.TARGET_ENTITY)
	for j in 20:
		_net.call("_remember_attack", 0, 711, SkillNet.TARGET_ENTITY)
	_check(_net.get("_attacks_in_flight").size() == 2, "twenty clicks on a running attack keep one plain request and the skill")
	_net.call("_remember_attack", 0, 712, SkillNet.TARGET_ENTITY)
	_check(not _net.call("awaiting_attack", 0, 711, SkillNet.TARGET_ENTITY) and _net.call("awaiting_attack", 160, 710, SkillNet.TARGET_ENTITY),
		"a new basic target replaces a silent one without consuming an earlier skill")
	_net.get("_attacks_in_flight").clear()
	var sc := SkillNet.SkillCast.new()
	sc.caster_kind = SkillNet.OWNER_CHARACTER
	sc.caster_id = OWN
	sc.cast_id = 201
	sc.phase = SkillNet.CAST_START
	sc.target_type = SkillNet.TARGET_ENTITY
	sc.target_id = 711
	sc.skill_id = 191
	world.set("markers", [600])
	world.set("_player_anim_time", 5.0)
	world.call("_on_skill_cast", sc)
	var start: float = world.get("_player_one_shot_start")
	_check(world.get("_player_one_shot") == _shot_clip and _deco_phase(world, player) == SkillDeco.SHOT,
		"a timed basic with no WAIT starts its SHOT before the result")
	_check(world.call("_take_plain_windup", 712).is_empty(), "another target cannot release that swing")
	world.set("_player_anim_time", 5.55)
	world.set("_pending_skill_id", 160)
	world.set("_last_attack_target", 711)
	var result := CombatNet.decode_attack_result(_attack_reply(711, 90, _tail(711, 90, 0)))
	world.call("_on_attack_result", result)
	_check(world.get("_plain_windup").is_empty() and world.get("_player_one_shot_start") == start
		and world.get("_pending_skill_id") == 160, "the basic result keeps the animation clock and a newer skill")
	world.set("_pending_skill_id", 0)
	world.set("_last_attack_target", -1)
	var count := SkillEffects.flight_count()
	# A new start arrives just before the old clip's last tick.
	world.set("_deco_clock_ms", float(world.get("_deco_clock_ms")) + 800.0)
	sc.cast_id = 202
	world.call("_on_skill_cast", sc)
	_check(SkillEffects.flight_count() == count + 1, "replacing a confirmed basic at the marker still launches its arrow once")
	sc.phase = SkillNet.CAST_CANCEL
	sc.target_id = 0
	sc.target_type = SkillNet.TARGET_NONE
	sc.cast_id = 201
	world.call("_on_skill_cast", sc)
	_check(world.get("_player_one_shot") == _shot_clip, "an old cancel never stops the next swing")
	sc.cast_id = 202
	world.call("_on_skill_cast", sc)
	_check(world.get("_player_one_shot") == null and world.get("_plain_windup").is_empty(),
		"an interrupted basic stops immediately even when the target is gone")
	_check(SkillEffects.flight_count() == count + 1, "cancelling the second swing never launches its arrow")
	SkillEffects.step_flights(1.0)
	world.set("markers", [])
	if weapon == null:
		gear.erase(EquipmentNet.SLOT_WEAPON)
	else:
		gear[EquipmentNet.SLOT_WEAPON] = weapon
	kinds.erase(10000)
	world.set("basic_entry", null)
	world.get("_monster_bodies").erase(711)
	mob.free()

## A combo is one motion: its links' hits land on the clip's own events, and
## only a real next link carries on.
func _test_combo(world: Node, own: bool) -> void:
	var other := Node3D.new()
	world.add_child(other)
	world.get("_other_bodies")[715] = other
	world.get("_other_uids").add(715)
	var body: Node3D = world.get("player")
	if not own:
		body = Node3D.new()
		var skel := Skeleton3D.new()
		skel.add_bone("Bip01")
		body.add_child(skel)
		world.add_child(body)
		world.get("_other_bodies")[716] = body
		world.get("_other_gaits")[716] = {"skeleton": skel, "body": "TESTBODY", "group": "default"}
	var who := "own" if own else "another player's"
	var numbers: Array = world.get("numbers")
	numbers.clear()
	world.set("markers", [100, 300, 700])
	var sc := SkillNet.SkillCast.new()
	sc.caster_kind = SkillNet.OWNER_CHARACTER
	sc.caster_id = OWN if own else 716
	sc.target_type = SkillNet.TARGET_CHARACTER
	sc.target_id = 715
	var link := func(skill: int) -> void:
		sc.skill_id = skill
		sc.cast_id += 1
		sc.phase = SkillNet.CAST_START
		sc.hits = null
		world.call("_on_skill_cast", sc)
		var act := SkillNet.SkillCast.new()
		for f in ["caster_kind", "caster_id", "target_type", "target_id", "skill_id", "cast_id"]:
			act.set(f, sc.get(f))
		act.phase = SkillNet.CAST_ACT
		act.hits = _basic_reply().hits
		act.hits.skill_id = skill
		_area_summary(world, sc.caster_id, 715)
		world.call("_on_skill_cast", act)
	sc.cast_id = 900 if own else 950
	link.call(180)
	var first: Dictionary = world.call("_deco_on", body)
	_check(not first.is_empty() and numbers.is_empty(), "%s combo starts" % who)
	world.call("_tick_decos", 0.08)
	link.call(181)
	_check(is_same(world.call("_deco_on", body), first), "%s second link goes on in the same clip" % who)
	world.call("_tick_decos", 0.23)
	_check(numbers.size() == 1, "%s first blow on the first event: %s" % [who, numbers])
	world.call("_tick_decos", 0.2)
	_check(numbers.size() == 2, "%s second blow on the second: %s" % [who, numbers])
	world.call("_tick_decos", 0.4)
	_check(numbers.size() == 2, "%s third event waits for its link" % who)
	link.call(182)
	_check(is_same(world.call("_deco_on", body), first) and numbers.size() == 3, "%s late link lands at once: %s" % [who, numbers])
	link.call(182)
	_check(not is_same(world.call("_deco_on", body), first), "%s repeat of a skill starts its clip again" % who)
	world.call("_tick_decos", 3.0)
	_check(numbers.size() == 4 and (world.call("_deco_on", body) as Dictionary).is_empty(), "%s blows all land once: %s" % [who, numbers])
	world.set("markers", [])
	world.get("_other_bodies").erase(715)
	other.free()
	if not own:
		world.get("_other_bodies").erase(716)
		world.get("_other_gaits").erase(716)
		body.free()

func _basic_reply() -> CombatNet.AttackResult:
	var result := CombatNet.AttackResult.new()
	result.monster_id = 715
	result.target_type = SkillNet.TARGET_CHARACTER
	result.target_type_echoed = true
	result.hits = _mixed_hits(715, false)
	result.hits.skill_id = 0
	result.hits.targets.resize(1)
	result.hits.targets[0].hits.resize(1)
	result.hits.hit_count = 1
	return result

func _test_pvp_basic(world: Node) -> void:
	_check((CombatNet.encode_monster_list()[0] & CombatNet.MONSTER_LIST_FLAG_PVP_SWING) != 0, "request timed PvP swings")
	var other := Node3D.new()
	world.add_child(other)
	world.get("_other_bodies")[715] = other
	world.get("_other_uids").add(715)
	var numbers: Array = world.get("numbers")
	var sc := SkillNet.SkillCast.new()
	sc.caster_kind = SkillNet.OWNER_CHARACTER
	sc.caster_id = OWN
	sc.target_type = SkillNet.TARGET_CHARACTER
	sc.target_id = 715
	sc.skill_id = 192
	sc.phase = SkillNet.CAST_START
	world.set("markers", [310])
	for delay in [0.2, 0.65]:
		numbers.clear()
		sc.cast_id += 1
		world.set("_pvp_target", {"id": 715, "kind": JobPvpNet.TARGET_CHARACTER, "skill": 0})
		world.call("_on_skill_cast", sc)
		var start: float = world.get("_player_one_shot_start")
		_check(world.get("_player_one_shot") == _shot_clip, "PvP basic starts before the reply")
		_check(world.call("_take_plain_windup", 715).is_empty(), "same-ID monster cannot take a PvP swing")
		world.call("_tick_decos", delay)
		_check(numbers.is_empty(), "no damage before the server confirms the strike")
		_area_summary(world, OWN, 715)
		world.set("_pvp_target", {"id": 716, "kind": JobPvpNet.TARGET_CHARACTER, "skill": 170})
		world.call("_on_attack_result", _basic_reply())
		_check(world.get("_plain_windup").is_empty() and world.get("_player_one_shot_start") == start
			and world.get("_pvp_target").id == 716, "PvP result keeps the clock and a newer target")
		if delay < 0.51:
			_check(numbers.is_empty(), "early result waits for the original marker")
			world.call("_tick_decos", 0.311)
		_check(numbers == [11], "PvP damage on the original marker or late confirmation: %s" % [numbers])
		world.call("_tick_decos", 1.5)
		_check(numbers == [11], "the end does not double the hit")
	# A released crossbow shot can outlive the start of its replacement.
	numbers.clear()
	sc.skill_id = 191
	sc.cast_id += 1
	world.call("_on_skill_cast", sc)
	_area_summary(world, OWN, 715)
	world.call("_on_attack_result", _basic_reply())
	world.set("_deco_clock_ms", float(world.get("_deco_clock_ms")) + 510.0)
	sc.cast_id += 1
	world.call("_on_skill_cast", sc)
	_check(numbers.is_empty(), "the next swing cannot land the previous arrow before it flies")
	SkillEffects.step_flights(1.0)
	_check(numbers == [11], "one PvP contact on arrival of the preserved arrow: %s" % [numbers])
	sc.phase = SkillNet.CAST_CANCEL
	world.call("_on_skill_cast", sc)
	world.set("_pvp_target", {})
	world.set("_player_one_shot", null)
	world.set("markers", [])
	world.get("_other_uids").remove(715)
	world.get("_other_bodies").erase(715)
	other.free()

func _test_act_shoots_own(world: Node) -> void:
	var player: Node3D = world.get("player")
	world.call("_start_deco", player, 160, null, "a cast at a monster", {"due_ms": -1, "code": "TEST_BOLT_A_01"})
	world.set("_fx_self_cast", {"skill": 150, "code": "TEST_SELFHEAL_A_01", "ground": false, "acted": false, "begun": true})
	world.call("_fx_self_cast_acts", 150, "test", false)
	_check(_deco_phase(world, player) == SkillDeco.WAIT and int((world.call("_deco_on", player) as Dictionary)["skill"]) == 160,
		"another cast's act leaves the running cast in WAIT (finding 10; phase %d)" % _deco_phase(world, player))
	world.call("_end_deco", player, "test", false)
	world.call("_start_deco", player, 150, null, "the self cast", {"due_ms": -1, "code": "TEST_SELFHEAL_A_01"})
	world.set("_fx_self_cast", {"skill": 150, "code": "TEST_SELFHEAL_A_01", "ground": false, "acted": false, "begun": true})
	world.call("_fx_self_cast_acts", 150, "test", false)
	_check(_deco_phase(world, player) == SkillDeco.SHOT, "its own cast's act forces its SHOT (phase %d)" % _deco_phase(world, player))
	world.call("_end_deco", player, "test", false)
	world.set("_fx_self_cast", {})
	world.set("_player_one_shot", null)

func _test_pvp_contact(world: Node) -> void:
	var player: Node3D = world.get("player")
	var other := Node3D.new()
	world.add_child(other)
	(world.get("_other_bodies") as Dictionary)[715] = other
	world.set("_pvp_target", {"id": 715, "kind": JobPvpNet.TARGET_CHARACTER, "skill": 170})
	world.set("_fx_self_cast", {"skill": 170, "code": "TEST_SPRINT_A_01", "character": 715,
		"ground": false, "acted": false, "begun": false, "act_after_ms": 0})
	var numbers: Array = world.get("numbers")
	numbers.clear()
	world.set("markers", [310])
	var reply := CombatNet.AttackResult.new()
	reply.monster_damage = 75
	world.call("_on_pvp_result", reply)
	world.call("_tick_decos", 0.509)
	_check(numbers.is_empty(), "PvP attack result waits for the weapon marker")
	world.call("_tick_decos", 0.002)
	_check(numbers == [75], "PvP shows the damage at the bare hit marker")
	world.call("_tick_decos", 1.0)
	_check(numbers == [75], "ending the decoration does not repeat the damage")
	world.set("markers", [])
	world.call("_end_deco", player, "test", false)
	world.set("_player_one_shot", null)
	world.set("_pvp_last", {})
	(world.get("_other_bodies") as Dictionary).erase(715)
	other.free()

func _mixed_hits(primary: int, pet: bool) -> SkillHits:
	var block := SkillHits.new()
	block.skill_id = 170
	block.flags = SkillHits.FLAG_DAMAGE
	block.target_kind = SkillNet.OWNER_CHARACTER
	block.target_id = primary
	block.hit_count = 2
	for row in [[715, SkillNet.OWNER_CHARACTER, 11, 12], [716, SkillNet.OWNER_CHARACTER, 21, 22],
			[715, SkillNet.OWNER_MONSTER, 31, 32]]:
		if pet and row[0] == 715 and row[1] == SkillNet.OWNER_CHARACTER:
			continue
		var victim := SkillHits.Target.new()
		victim.id = row[0]
		victim.id_kind = row[1]
		for i in [2, 3]:
			var hit := SkillHits.Hit.new()
			hit.damage = row[i]
			victim.hits.append(hit)
		block.targets.append(victim)
	return SkillHits.decode(SkillHits.encode(block), 0)

func _area_summary(world: Node, attacker: int, id: int) -> void:
	world.call("_on_player_struck", {"attacker": attacker, "target": id, "cos": false, "died": false,
		"independent": id == 716, "skill_contact": true, "hp": 57, "max_hp": 100, "damage": 43,
		"blocked": false, "critical": false, "exp_lost": 0})

func _test_mixed_area(world: Node) -> void:
	var numbers: Array = world.get("numbers")
	var bodies: Dictionary = world.get("_other_bodies")
	for id in [715, 716]:
		bodies[id] = Node3D.new()
		world.add_child(bodies[id])
		world.get("_other_uids").add(id)
	var monster := Node3D.new()
	world.add_child(monster)
	world.get("_monster_bodies")[715] = monster
	var transport := Node3D.new()
	world.add_child(transport)
	const PET := 0x7e000022
	world.get("_cos_bodies")[PET] = transport
	world.set("markers", [310])
	world.set("_selected_character", 716)
	var hp: Array = world.get("target_hp")
	numbers.clear()
	hp.clear()
	var attack := CombatNet.AttackResult.new()
	attack.monster_id = 715
	attack.monster_damage = 63
	attack.monster_remaining_hp = 37
	attack.hits = _mixed_hits(715, false)
	attack.hits.target_kind = SkillNet.OWNER_MONSTER
	_area_summary(world, OWN, 715)
	_area_summary(world, OWN, 716)
	world.call("_on_attack_result", attack)
	world.call("_tick_decos", 0.511)
	_check(hp == [79] and numbers == [11, 21, 31], "monster primary lands every first hit and updates the selected player's HP: %s / %s" % [hp, numbers])
	world.call("_tick_decos", 1.0)
	_check(hp == [79, 57] and numbers == [11, 21, 31, 12, 22, 32], "final HP after the last contact: %s / %s" % [hp, numbers])
	world.call("_end_deco", world.get("player"), "test")
	for primary in [715, PET]:
		var pet: bool = primary == PET
		var kind := JobPvpNet.TARGET_COS if pet else JobPvpNet.TARGET_CHARACTER
		var result := CombatNet.AttackResult.new()
		result.target_type = kind
		result.monster_id = primary
		result.monster_damage = 55 if pet else 23
		result.hits = _mixed_hits(primary, pet)
		world.set("_pvp_target", {"id": primary, "kind": kind, "skill": 170})
		numbers.clear()
		if pet:
			world.call("_on_player_struck", {"attacker": OWN, "target": PET, "cos": true,
				"died": false, "critical": false, "damage": 55})
		else:
			_area_summary(world, OWN, 715)
		_area_summary(world, OWN, 716)
		world.call("_on_attack_result", result)
		_check(result.hits.contacts.has(716) and world.get("_pvp_contacts").is_empty(),
			"all character summaries bound before the attack, primary %d" % primary)
		world.call("_tick_decos", 0.509)
		_check(numbers.is_empty(), "area attack waits for the first hit marker")
		world.call("_tick_decos", 0.002)
		_check(numbers == ([21, 31, 55] if pet else [11, 21, 31]), "each first hit lands once, including a same-ID monster: %s" % [numbers])
		world.call("_tick_decos", 1.0)
		_check(numbers == ([21, 31, 55, 22, 32] if pet else [11, 21, 31, 12, 22, 32]),
			"remaining hits on the cast's clock, with only one pet total: %s" % [numbers])
		world.call("_end_deco", world.get("player"), "test")
		# A late action delivers its victims exactly once without clearing
		# the new target or taking over the newer animation.
		numbers.clear()
		world.set("_pvp_target", {"id": 719, "kind": JobPvpNet.TARGET_CHARACTER, "skill": 171})
		result.hits = _mixed_hits(primary, pet)
		if pet:
			world.call("_on_player_struck", {"attacker": OWN, "target": PET, "cos": true,
				"died": false, "critical": false, "damage": 55})
		else:
			_area_summary(world, OWN, 715)
		_area_summary(world, OWN, 716)
		world.call("_on_attack_result", result)
		_check(world.get("_pvp_target").id == 719 and numbers == ([21, 31, 55, 22, 32] if pet else [11, 21, 31, 12, 22, 32]),
			"retarget keeps the next attack and settles all late hits: %s" % [numbers])
		world.set("_pvp_target", {})
	# An observer without either primary body still sees secondary hits.
	numbers.clear()
	var act := SkillNet.SkillCast.new()
	act.skill_id = 170
	act.caster_id = 900
	act.caster_kind = SkillNet.OWNER_CHARACTER
	act.target_type = SkillNet.TARGET_ENTITY
	act.target_id = 901
	act.phase = SkillNet.CAST_ACT
	act.hits = _mixed_hits(901, false)
	act.hits.target_kind = SkillNet.OWNER_MONSTER
	_area_summary(world, 900, 715)
	_area_summary(world, 900, 716)
	world.call("_on_skill_cast", act)
	_check(act.hits.contacts.size() == 2 and numbers == [11, 21, 31, 12, 22, 32],
		"an unseen caster and primary still deliver all visible hits: %s" % [numbers])
	# No cast is delivered when the primary is hidden. A secondary
	# victim must still hear its summary, and no paired hit can repeat.
	numbers.clear()
	_area_summary(world, 902, 716)
	await create_timer(1.1).timeout
	_check(numbers == [43] and world.get("_pvp_contacts").is_empty(), "hidden primary fallback lands once: %s" % [numbers])
	world.set("_selected_character", -1)
	world.set("markers", [])
	world.set("_player_one_shot", null)
	world.get("_monster_bodies").erase(715)
	world.get("_cos_bodies").erase(PET)
	for id in [715, 716]:
		world.get("_other_uids").remove(id)
		bodies[id].free()
		bodies.erase(id)
	monster.free()
	transport.free()

# --- 11: the swing's turn yields -------------------------------------------------

func _test_faces(world: Node) -> void:
	var faces: Dictionary = world.get("_combat_faces")
	var other := Node3D.new()
	other.set_meta("character_id", 6161)
	world.add_child(other)
	(world.get("_other_bodies") as Dictionary)[6161] = other
	other.rotation.y = PI / 2.0
	world.call("_face_while_striking", other, 0.0, func() -> Variant: return Vector3(0, 0, 100), 2.0)
	(world.get("_other_legs") as Dictionary)[6161] = {}
	world.call("_step_combat_faces", 1.0 / 60.0)
	_check(not faces.has(other.get_instance_id()) and is_equal_approx(other.rotation.y, PI / 2.0),
		"a player walking a leg is not turned by its swing (finding 11; yaw %.3f)" % other.rotation.y)
	# A stop that the observer is still drawing when the attack arrives
	# must not permanently discard its turn.
	world.call("_face_while_striking", other, 0.0, func() -> Variant: return Vector3(0, 0, 100), 2.0)
	world.call("_step_combat_faces", 1.0 / 60.0)
	_check(faces.has(other.get_instance_id()) and is_equal_approx(other.rotation.y, PI / 2.0),
		"the observer defers facing while drawing the last part of an earlier approach")
	(world.get("_other_legs") as Dictionary).erase(6161)
	world.call("_step_combat_faces", 1.0 / 60.0)
	_check(not is_equal_approx(other.rotation.y, PI / 2.0), "the observer turns to the target when the approach ends")
	world.call("_face_while_striking", other, 0.0, func() -> Variant: return Vector3(0, 0, 100), 2.0)
	world.call("_start_skill_slide", other, Vector3(50, 0, 0), 500.0, 0.0, "test slide")
	_check(not faces.has(other.get_instance_id()), "a slide's start ends the swing's turn")
	world.call("_tick_skill_slides", 1.0)
	var player: Node3D = world.get("player")
	world.call("_face_while_striking", player, 0.0, func() -> Variant: return Vector3(0, 0, 100), 2.0)
	var motion := GroundItemsNet.PickUpMotion.new()
	motion.object_id = OWN
	motion.angle = 64
	world.call("_on_pick_up_motion", motion)
	_check(not faces.has(player.get_instance_id()), "a pick-up's heading ends this player's swing turn")
	world.set("_player_one_shot", null)
	world.set("_player_pickup_clip", null)
	(world.get("_other_bodies") as Dictionary).erase(6161)
	other.free()

# --- 12: a late blow's HP --------------------------------------------------------

func _test_late_strike(world: Node) -> void:
	var strikes: Array = world.get("strikes")
	strikes.clear()
	var mob := Node3D.new()
	world.add_child(mob)
	(world.get("_monster_bodies") as Dictionary)[600] = mob
	var a := CombatNet.MonsterAttacked.new()
	a.monster_id = 600
	a.target_character_id = OWN
	a.target_hp = 100
	a.damage = 0
	world.call("_draw_monster_strike", a, true, true)
	_check(strikes.is_empty(), "the blow's HP waits for the swing's hit event")
	# A potion (any newer HP report) comes before the blow lands.
	_check(world.has_method("_own_hp_told"), "a newer HP report is counted (finding 12)")
	if world.has_method("_own_hp_told"):
		world.call("_own_hp_told")
	await create_timer(0.4).timeout
	_check(strikes.size() == 1 and strikes[0] == [100, false],
		"the late blow does not write its older HP over the newer one (got %s)" % str(strikes))
	strikes.clear()
	world.call("_draw_monster_strike", a, true, true)
	await create_timer(0.4).timeout
	_check(strikes.size() == 1 and strikes[0] == [100, true], "with nothing newer, the blow's HP is shown as it lands")
	(world.get("_monster_bodies") as Dictionary).erase(600)
	mob.free()

# --- 14: the dungeon minimap -----------------------------------------------------

func _test_dungeon_signs(world: Node) -> void:
	var mm_script := GDScript.new()
	mm_script.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/ui/hud/hud_minimap.gd\"",
		"var quest_calls: Array = []",
		"func update_quest(player_local: Vector2, targets_local: PackedVector2Array) -> void:",
		"\tquest_calls.append(targets_local.size())",
		""]))
	_check(mm_script.reload() == OK, "a minimap double compiles")
	var mm = mm_script.new()
	world.set("_hud_minimap", mm)
	world.set("_dungeon", DungeonWorld.Built.new())
	world.call("_refresh_minimap")
	_check((mm.get("quest_calls") as Array) == [0], "in a dungeon the field's quest signs are cleared (finding 14; got %s)" % str(mm.get("quest_calls")))
	world.set("_dungeon", null)
	world.set("_hud_minimap", null)
	mm.free()

func _test_myopia(world: Node) -> void:
	var data := PackedByteArray([0,0,0,0,0,0,0,0,0,0,0,4,0,4,0,0,9])
	data.encode_u64(1, OWN)
	var st := StatusNet.decode_object_status(data)
	_check(st.myopia_percent == 0, "older status packets have no range penalty")
	data.append(53)
	st = StatusNet.decode_object_status(data)
	world.call("_on_object_status", st)
	_check(world.call("_own_effective_range", 0, 180, 20) == 94.0, "Myopia includes the bow passive")
	_check(world.call("_own_effective_range", 100, 180, 0) == 47.0, "Myopia uses the skill reach")
	st.mask = 0
	world.call("_on_object_status", st)
	_check(world.call("_own_effective_range", 0, 180, 20) == 200.0, "cure restores reach")
