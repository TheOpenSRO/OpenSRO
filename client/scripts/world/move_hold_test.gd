extends SceneTree

## Round 1020: a walk ordered during an attack waits until it is over
## (World3D.gd, "A walk ordered during an attack"). Synthetic data only.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _make_world() -> Node:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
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
		""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a subclass of World3D.gd compiles")
	var scene := load("res://scenes/World3D.tscn") as PackedScene
	if not sub.can_instantiate() or scene == null:
		return null
	var world: Node = scene.instantiate()
	world.set_script(sub)
	root.add_child(world)
	return world


func _initialize() -> void:
	var watchdog := create_timer(60.0)
	watchdog.timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await process_frame
	var net := root.get_node_or_null("NetClient")
	_check(net != null, "the NetClient autoload is there")
	var world := _make_world()
	if net != null and world != null:
		net.set("own_character_id", 777)
		_test_hold(world)
		_test_arrow(world)
		_test_arrow_cancel_rate(world)
		_test_swing(world)
		_test_replaced(world)
		_test_refused_cancel(world)
		_test_answers(world)
		net.set("own_character_id", -1)
		root.remove_child(world)
		world.free()
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(0 if _failures == 0 else 1)

func _act(world: Node, on: bool, skill: int = 6) -> void:
	var decos: Dictionary = world.get("_decos")
	var id: int = (world.get("player") as Node3D).get_instance_id()
	if on:
		decos[id] = {"skill": skill}
	else:
		decos.erase(id)

func _held(world: Node) -> Dictionary:
	return world.get("_held_walk")

## The walk waits for the clip, then goes where the click asked.
func _test_hold(world: Node) -> void:
	var to := Vector3(100, 0, 10)
	_act(world, true)
	_check(String(world.call("_issue_walk", to)) == "held", "a click during an attack is held")
	_check(not bool(world.get("_has_move_target")), "and nothing walks yet")
	world.call("_step_held_walk", false)
	_check(not bool(world.get("_has_move_target")) and not _held(world).is_empty(), "it waits while the clip plays")
	_act(world, false)
	world.call("_step_held_walk", true)
	_check(not bool(world.get("_has_move_target")) and not _held(world).is_empty(), "and while movement is locked")
	world.call("_step_held_walk", false)
	_check(bool(world.get("_has_move_target")) and (world.get("_move_target") as Vector3) == to, "then walks to the point clicked")
	_check(_held(world).is_empty(), "once")
	world.set("_has_move_target", false)
	_act(world, true)
	_check(String(world.call("_start_heading_run", Vector3(1.0, 0.2, 0.0))) == "held", "a click on the sky is held too")
	_act(world, false)
	world.call("_step_held_walk", false)
	_check(bool(world.get("_has_move_target")) and bool(world.get("_move_heading_run")), "and becomes the run")
	world.set("_has_move_target", false)
	world.set("_move_heading_run", false)

## The arrow keys send the action cancel at most once in 2,000 ms (c:0x78f809).
func _test_arrow_cancel_rate(world: Node) -> void:
	_act(world, true)
	world.set("_arrow_cancel_at_ms", -1)
	world.call("_arrow_cancel_action")
	var first := int(world.get("_arrow_cancel_at_ms"))
	_check(first > 0, "the first arrow press sends the cancel")
	var within := Time.get_ticks_msec() - 1000
	world.set("_arrow_cancel_at_ms", within)
	world.call("_arrow_cancel_action")
	_check(int(world.get("_arrow_cancel_at_ms")) == within, "a second press within 2 s sends nothing")
	var stale := Time.get_ticks_msec() - 3000
	world.set("_arrow_cancel_at_ms", stale)
	world.call("_arrow_cancel_action")
	_check(int(world.get("_arrow_cancel_at_ms")) > stale, "after 2 s the next press sends again")
	world.call("_arrow_reset")
	_check(int(world.get("_arrow_cancel_at_ms")) == -1, "a world entry clears the cancel timer")
	_act(world, false)

## Up held through an attack runs when it is over; let go, it does not.
func _test_arrow(world: Node) -> void:
	_act(world, true)
	_check(String(world.call("_arrow_up", true)) == "held", "Up during an attack is held")
	_check(String(world.call("_arrow_turn", 1, true)).begins_with("refused"), "a turn is refused")
	world.call("_arrow_up", false)
	_check(_held(world).is_empty(), "letting go forgets it")
	_act(world, false)

func _swing(world: Node, on: bool) -> void:
	world.set("_player_one_shot", BanReader.ParsedAnimation.new() if on else null)
	world.set("_player_attack_clip", on)

func _test_swing(world: Node) -> void:
	world.set("_last_attack_target", 5)
	_swing(world, true)
	_check(String(world.call("_issue_walk", Vector3(100, 0, 10))) == "held", "a click during a plain swing is held")
	_check(not bool(world.call("_hold_cast_approach")), "the walk to another target is not")
	(world.get("_dying_until") as Dictionary)[5] = 1.0
	world.call("_step_held_walk", false)
	_check(not bool(world.get("_has_move_target")), "nor does the killing blow let it go early")
	_swing(world, false)
	world.call("_step_held_walk", false)
	_check(bool(world.get("_has_move_target")), "it goes when the swing is over")
	(world.get("_dying_until") as Dictionary).erase(5)
	world.set("_last_attack_target", -1)
	world.set("_has_move_target", false)
	_swing(world, false)

## One order waits: the last click's. Dying or a new attack drops it.
func _test_replaced(world: Node) -> void:
	_act(world, true)
	world.call("_issue_walk", Vector3(100, 0, 10))
	world.call("_issue_walk", Vector3(-80, 0, 40))
	_check(_held(world).get("point") == Vector3(-80, 0, 40), "a second click replaces the first")
	world.set("_pending_attack", {"monster": 5})
	world.call("_issue_walk", Vector3(60, 0, 0))
	_check((world.get("_pending_attack") as Dictionary).is_empty(), "an attack still walking into reach gives way")
	world.call("_send_attack", 5, 0, "")
	_check(_held(world).is_empty(), "a new attack drops the walk")
	world.set("_move_send_block_ms", 0.0)
	world.call("_issue_walk", Vector3(60, 0, 0))
	world.set("_player_dead", true)
	world.call("_step_held_walk", false)
	_check(_held(world).is_empty(), "so does dying")
	world.set("_player_dead", false)
	_act(world, false)

## Between two links of a combo no clip may play: the refusal holds the walk
## until the server reports the skill over.
func _test_refused_cancel(world: Node) -> void:
	_act(world, true)
	world.call("_issue_walk", Vector3(100, 0, 10))
	world.call("_on_action_result", ActionNet.RESULT_ERROR, 1, 0x4004)
	_act(world, false)
	world.call("_step_held_walk", false)
	_check(not bool(world.get("_has_move_target")), "a refused cancel keeps the walk back between two clips")
	world.call("_on_action_result", ActionNet.RESULT_ENDED, 1, 0)
	world.call("_step_held_walk", false)
	_check(not bool(world.get("_has_move_target")), "the plain attack that follows is cancelled first")
	world.call("_on_action_result", ActionNet.RESULT_ENDED, 0, 0)
	_swing(world, true)
	world.call("_step_held_walk", false)
	_check(not bool(world.get("_has_move_target")), "its swing plays out")
	_swing(world, false)
	world.call("_step_held_walk", false)
	_check(bool(world.get("_has_move_target")), "then the walk goes")
	world.set("_has_move_target", false)
	world.call("_issue_walk", Vector3(-100, 0, 10))
	_check(bool(world.get("_has_move_target")), "with nothing playing a click walks at once")
	world.set("_has_move_target", false)
	world.set("_action_kept_ms", Time.get_ticks_msec() - 60000)
	_check(not bool(world.call("_own_action_holds_walk")), "a report that never comes does not root the player")
	world.set("_action_kept_ms", 0)

## An attack's answers are not a trace's.
func _test_answers(world: Node) -> void:
	world.call("_on_action_result", ActionNet.RESULT_ERROR, 1, 0x4004)
	_check(int(world.get("_action_depth")) == 0, "an attack's refusal leaves the trace's depth alone")
	world.call("_on_action_result", ActionNet.RESULT_ENDED, 0, 0)
	_check(int(world.get("_action_kept_ms")) == 0, "and its end clears the hold")
