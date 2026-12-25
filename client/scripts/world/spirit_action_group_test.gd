extends SceneTree

## Round 1083's review: the spirit stance's group is tried first for an action
## when that group itself has a clip for its type (READ, c:0xa5faf0),
## otherwise the equipped weapon's group, and `default` only when neither has
## it. avatar_nasrun1..3 carry more than their loops -- types 40 (ready),
## 61 (second idle), 91 (wait) and 191 (shot) among them -- so an attack must
## not stay in the spirit group, and a ready or a shot must.
##
## Run headless: godot --headless --path client --script res://scripts/world/spirit_action_group_test.gd

var _failures := 0

const T := BsrReader.AnimationEntry

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _entry(action_type: int, path: String) -> BsrReader.AnimationEntry:
	var e := BsrReader.AnimationEntry.new()
	e.action_type = action_type
	e.path = path
	return e

func _initialize() -> void:
	var parsed := BsrReader.ParsedObject.new()
	parsed.animation_groups = {
		"avatar_nasrun2": [_entry(0, "stand.ban"), _entry(1, "walk.ban"), _entry(7, "run.ban"),
			_entry(40, "ready.ban"), _entry(61, "idle2.ban"), _entry(91, "wait.ban"), _entry(191, "shot.ban")],
		"sword": [_entry(0, "s_stand.ban"), _entry(2, "s_attack.ban"), _entry(7, "s_run.ban"), _entry(191, "s_shot.ban")],
		"default": [_entry(0, "d_stand.ban"), _entry(2, "d_attack.ban"), _entry(17, "d_only.ban")],
	}
	var script := GDScript.new()
	script.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"var parsed: BsrReader.ParsedObject",
		"func _body_assets_or_default(_body: String) -> Dictionary:",
		"\treturn {\"parsed\": parsed}",
		"func _body_assets(_body: String) -> Dictionary:",
		"\treturn {\"parsed\": parsed, \"ref\": 1}",
		"func _ready() -> void:",
		"\tpass",
		"func _process(_delta: float) -> void:",
		"\tpass",
		"func _physics_process(_delta: float) -> void:",
		"\tpass",
	]))
	script.reload()
	var world = script.new()
	world.set("parsed", parsed)
	var skel := Skeleton3D.new()
	skel.set_meta("body", "TESTBODY")
	skel.set_meta("weapon_group", "sword")

	for tc in [[T.TYPE_ATTACK, "sword"], [T.TYPE_RUN, "avatar_nasrun2"],
			[40, "avatar_nasrun2"], [191, "avatar_nasrun2"]]:
		var got := String(world.call("_action_group", "avatar_nasrun2", skel, int(tc[0])))
		_check(got == tc[1], "type %d with a spirit group plays in '%s' (got '%s')" % [int(tc[0]), tc[1], got])
	# A type the spirit group has no entry for and the weapon group does: the
	# weapon's. Neither group has it: the weapon's group, whose lookup falls
	# back to `default` (BsrReader.animation_entry_for).
	_check(String(world.call("_action_group", "avatar_nasrun2", skel, 2)) == "sword",
		"an attack does not fall back to the unarmed `default` clip")
	_check(String(world.call("_action_group", "avatar_nasrun2", skel, 17)) == "sword",
		"a type in neither group names the weapon group for the lookup")
	skel.set_meta("weapon_group", "bow")
	_check(String(world.call("_action_group", "avatar_nasrun2", skel, 2)) == "bow",
		"a bow keeps its own attack group while the devil stance is active")
	skel.set_meta("weapon_group", "")
	_check(String(world.call("_action_group", "avatar_nasrun2", skel, 2)) == "default",
		"no weapon meta leaves `default`")
	_check(String(world.call("_action_group", "sword", skel, 2)) == "sword",
		"a weapon group is returned untouched")
	_check(HeldItems.group_hides_held("avatar_nasrun2") and not HeldItems.group_hides_held("sword"),
		"op 2: a clip found in a spirit group hides the held items, a weapon clip does not")

	# The built skeleton keeps the equipped weapon's group for fallback even
	# though the look's primary group is the spirit stance.
	var fake := GDScript.new()
	fake.source_code = "\n".join(PackedStringArray([
		"extends CharacterAppearance",
		"func build_look(_look: CharacterLook, _ref: int = -1, _drawable: Callable = Callable(), _log_misses: bool = false) -> Body:",
		"\tvar b := Body.new()",
		"\tvar s := Skeleton3D.new()",
		"\tb.add_child(s)",
		"\tb.skeleton = s",
		"\tb.scale = Vector3.ONE",
		"\tb.weapon_group = \"avatar_nasrun2\"",
		"\treturn b",
	]))
	_check(fake.reload() == OK and fake.can_instantiate(), "the appearance stub compiles")
	world.set("_appearance", fake.new())
	world.set("_item_kinds", {77: 6})
	var bow_look := CharacterLook.new()
	bow_look.worn[6] = 77
	var built := world.call("_build_assembled_character", bow_look, "TESTBODY") as Skeleton3D
	_check(built != null and String(built.get_meta("weapon_group", "")) == "bow",
		"the built skeleton keeps the bow's group, not the spirit group")
	if built != null:
		_check(String(world.call("_action_group", "avatar_nasrun2", built, T.TYPE_ATTACK)) == "bow",
			"the devil bow attack resolves to the bow group")
		built.free()

	world.free()
	skel.free()
	if _failures == 0:
		print("ALL PASS")
	quit(1 if _failures > 0 else 0)
