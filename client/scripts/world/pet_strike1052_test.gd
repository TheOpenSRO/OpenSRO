extends SceneTree

## Round 1052's review: the server names the pet whose blow a monster took
## (MonsterDamaged's trailing striker) and the client plays the pet's attack
## clip for it. A player's blow carries no striker and does not move the pet.
##
## Run headless: godot --headless --path client --script res://scripts/world/pet_strike1052_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _damaged_payload(monster_id: int, damage: int, hp: int, striker: int) -> PackedByteArray:
	var out := PackedByteArray()
	out.resize(16)
	out.encode_s64(0, monster_id)
	out.encode_u32(8, damage)
	out.encode_u32(12, hp)
	if striker != 0:
		var extra := PackedByteArray()
		extra.resize(4)
		extra.encode_u32(0, striker)
		out.append_array(extra)
	return out

func _initialize() -> void:
	var plain := CombatNet.decode_monster_damaged(_damaged_payload(7, 12, 88, 0))
	var pet := CombatNet.decode_monster_damaged(_damaged_payload(7, 12, 88, 21))
	_check(plain != null and plain.striker == 0 and plain.monster_id == 7 and plain.damage == 12,
		"a player's 16-byte OpMonsterDamaged decodes with no striker")
	_check(pet != null and pet.striker == 21 and pet.monster_id == 7 and pet.remaining_hp == 88,
		"a pet's 20-byte OpMonsterDamaged carries the striker")

	var script := GDScript.new()
	script.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"var played: Array = []",
		"func _cos_play(uid: int, action_type: int, _hold: bool = false) -> float:",
		"\tplayed.append([uid, action_type])",
		"\treturn 1.0",
		"func _play_monster_action(monster_id: int, action_type: int, hold: bool = false, lead_in: float = 0.0) -> float:",
		"\treturn 0.0",
		"func _apply_monster_hp(_id: int, _hp: int) -> void:",
		"\tpass",
		"func _ready() -> void:",
		"\tpass",
		"func _process(_delta: float) -> void:",
		"\tpass",
		"func _physics_process(_delta: float) -> void:",
		"\tpass",
	]))
	script.reload()
	var world = script.new()
	(world.get("_cos_bodies") as Dictionary)[21] = Node3D.new()

	# Another player's hit: no striker, the pet stays put.
	var hit := CombatNet.MonsterDamaged.new()
	hit.monster_id = 7
	hit.damage = 12
	hit.remaining_hp = 88
	world.call("_on_monster_damaged", hit)
	_check((world.get("played") as Array).is_empty(), "another player's hit (no striker) does not move the pet")

	# The pet's own blow: the server names it, the pet swings.
	hit.striker = 21
	world.call("_on_monster_damaged", hit)
	var played: Array = world.get("played")
	_check(played.size() == 1 and played[0][0] == 21 and int(played[0][1]) == BsrReader.AnimationEntry.TYPE_ATTACK,
		"a striker the client knows plays that COS's attack clip")

	# A striker the client does not have costs nothing.
	hit.striker = 99
	world.call("_on_monster_damaged", hit)
	_check((world.get("played") as Array).size() == 1, "an unknown striker plays nothing")

	for node in (world.get("_cos_bodies") as Dictionary).values():
		(node as Node).free()
	world.free()
	if _failures == 0:
		print("ALL PASS")
	quit(1 if _failures > 0 else 0)
