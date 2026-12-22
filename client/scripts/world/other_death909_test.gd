extends SceneTree

## Round 909: another player's body falls when it dies and stands when it is
## revived. Run headless on the render box: `client/tools/remote_godot.sh tests`.
##
## The user's report: killing a player in PvP, the killer never saw the body
## hit the floor. The client drew a hit reaction for the killing blow and
## nothing else; the server never told the view the life state. Now:
##
##   - a killing blow drawn on another player (_fall_other: the PvP result's,
##     a zone OpPlayerStruck's, a monster's, a skill's) plays the body's die
##     clip (type 4) and HOLDS its last frame;
##   - a hit reaction or a loop refresh does not stand a dead body up;
##   - 0x30BF kind 0 value 1 (the revive, READ s:0x4a9caa) stands it in its
##     stand loop; value 2 lays it down after LIFE_FALL_GRACE when no blow
##     was drawn, and not when a revive came first;
##   - a body built while its player is dead (NetClient.user_lives, from the
##     spawn's life byte) is drawn lying at once, with no fall.
##
## The world is World3D.tscn with seated_spawn_test.gd's subclass: a bare
## Skeleton3D per body and one synthetic clip per action type ("type<N>").
##
## NEGATIVES: with _fall_other's _lay_other call removed, the killing-blow
## checks fail (the stand loop stays); with _play_other_hit's dead guard
## removed, "a hit on a dead body" fails (the hit clip replaces the die).

var _failures := 0
var _net: Node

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
	_net = root.get_node_or_null("NetClient")
	_check(_net != null, "the NetClient autoload")
	var world := _make_world()
	if world != null and _net != null:
		await _test(world)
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
		"var clips: Dictionary = {}",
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
		"\treturn Skeleton3D.new()",
		"func _body_animation_for(_gender: String, action_type: int, _group: String = \"default\") -> BanReader.ParsedAnimation:",
		"\tif not clips.has(action_type):",
		"\t\tvar a := BanReader.ParsedAnimation.new()",
		"\t\ta.animation_name = \"type%d\" % action_type",
		"\t\ta.duration_ms = 1000",
		"\t\tvar b := BanReader.Bone.new()",
		"\t\tb.keyframes.append(BanReader.Keyframe.new())",
		"\t\tb.keyframes.append(BanReader.Keyframe.new())",
		"\t\ta.bones.append(b)",
		"\t\tclips[action_type] = a",
		"\treturn clips[action_type]",
		"func _body_animation_path(_gender: String, action_type: int, _group: String) -> String:",
		"\treturn \"type%d\" % action_type",
		""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a subclass of World3D.gd compiles")
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	if not sub.can_instantiate() or scene == null:
		return null
	# The default font first (seated_spawn_test.gd's note, round 848).
	var warm := Label.new()
	warm.text = "Bram Cleo Dara 0123456789"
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

func _clip(world: Node, action_type: int) -> BanReader.ParsedAnimation:
	return world.call("_body_animation_for", "", action_type, "default")

## The first _animated entry driving id's body, or [].
func _entry(world: Node, id: int) -> Array:
	var gait: Dictionary = (world.get("_other_gaits") as Dictionary).get(id, {})
	if gait.is_empty():
		return []
	for entry in world.get("_animated"):
		if entry[0] == gait["skeleton"]:
			return entry
	return []

## "die held", "loop type0", ... -- what id's body plays.
func _pose(world: Node, id: int) -> String:
	var e := _entry(world, id)
	if e.is_empty():
		return "nothing"
	var clip: BanReader.ParsedAnimation = e[1]
	if bool(e[4]):
		return "loop " + clip.animation_name
	return "%s %s" % [clip.animation_name, "held" if e.size() > 7 and bool(e[7]) else "once"]

func _dead(world: Node, id: int) -> bool:
	return (world.get("_other_dead") as Dictionary).has(id)

func _life(id: int, value: int) -> WorldNet.StateChange:
	var c := WorldNet.StateChange.new()
	c.object_id = id
	c.kind = WorldNet.STATE_KIND_LIFE
	c.value = value
	return c

func _test(world: Node) -> void:
	var die := "type%d" % BsrReader.AnimationEntry.TYPE_DIE
	var stand := "loop type%d" % BsrReader.AnimationEntry.TYPE_STAND
	var lives: Dictionary = _net.get("user_lives")
	lives.clear()
	# Dara is dead when she comes into view (her spawn's life byte).
	lives[44] = WorldNet.LIFE_DEAD
	world.call("_spawn_result_others", [_snap(42, "Bram"), _snap(43, "Cleo"), _snap(44, "Dara")], [])
	# Round 1024: the frame's build budget can leave a body for a later one.
	var give_up := Time.get_ticks_msec() + 30000
	while not (world.get("_other_build_args") as Dictionary).is_empty() and Time.get_ticks_msec() < give_up:
		await process_frame
		world.call("_pump_other_builds")
	_check(_pose(world, 42) == stand, "Bram, alive, loops the stand clip (%s)" % _pose(world, 42))
	_check(_pose(world, 44) == die + " held" and _dead(world, 44),
		"Dara, dead on arrival, is drawn in her die clip, held (%s)" % _pose(world, 44))
	var de := _entry(world, 44)
	var now := float(world.get("_idle_anim_time"))
	_check(not de.is_empty() and float(de[5]) <= now - 0.999,
		"and lying at once: the clip started a full duration ago (start %.3f, now %.3f)" % [float(de[5]) if not de.is_empty() else -1.0, now])

	# The killing blow on Bram (the killer's own PvP result).
	world.call("_fall_other", 42, "a test's killing blow")
	_check(_pose(world, 42) == die + " held" and _dead(world, 42),
		"the killing blow fells Bram: his die clip, held (%s)" % _pose(world, 42))
	var be := _entry(world, 42)
	_check(not be.is_empty() and float(be[5]) > float(world.get("_idle_anim_time")) - 0.5,
		"and he falls -- the clip starts now, not on its last frame")
	world.call("_play_other_hit", 42)
	_check(_pose(world, 42) == die + " held", "a hit on a dead body does not stand it up (%s)" % _pose(world, 42))
	world.call("_refresh_other_loop", 42)
	_check(_pose(world, 42) == die + " held", "nor does a loop refresh (%s)" % _pose(world, 42))
	world.call("_fall_other", 42, "a second blow")
	_check(_entry(world, 42) == be, "a second killing blow does not replay the fall")

	# The life state's revive stands him up.
	world.call("_on_life_state", _life(42, WorldNet.LIFE_ALIVE))
	_check(_pose(world, 42) == stand and not _dead(world, 42),
		"life state 1 stands Bram in his stand loop (%s)" % _pose(world, 42))

	# Life state 2 with no blow drawn: Cleo falls after the grace, not at once.
	lives[43] = WorldNet.LIFE_DEAD
	world.call("_on_life_state", _life(43, WorldNet.LIFE_DEAD))
	_check(_pose(world, 43) == stand, "life state 2 waits for a blow's own fall (%s)" % _pose(world, 43))
	# Bram: dead, then revived within the grace -- he never falls.
	lives[42] = WorldNet.LIFE_DEAD
	world.call("_on_life_state", _life(42, WorldNet.LIFE_DEAD))
	lives[42] = WorldNet.LIFE_ALIVE
	world.call("_on_life_state", _life(42, WorldNet.LIFE_ALIVE))
	# World3D.LIFE_FALL_GRACE is 1.5 s.
	await create_timer(1.8).timeout
	_check(_pose(world, 43) == die + " held" and _dead(world, 43),
		"after the grace, Cleo lies in her die clip (%s)" % _pose(world, 43))
	_check(_pose(world, 42) == stand and not _dead(world, 42),
		"a revive inside the grace leaves Bram standing (%s)" % _pose(world, 42))

	# Who leaves takes the dead mark along.
	world.call("_on_entity_left_now", 43)
	_check(not _dead(world, 43), "Cleo leaving the view forgets her dead body")
	lives.clear()
