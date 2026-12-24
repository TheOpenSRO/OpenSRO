extends SceneTree

## Round 1075: a fortress's structure's look by its health (StructureWear).

const Wear := preload("res://scripts/world/structure_wear.gd")

var _fails := 0
var _done := false

func _check(ok: bool, what: String) -> void:
	if not ok:
		_fails += 1
		print("FAIL ", what)

func _run() -> void:
	for c in [[100, 100, false, 0, -1], [99, 100, false, 0, 0], [81, 100, false, 0, 0], [79, 100, false, 0, 1],
			[61, 100, false, 0, 1], [60, 100, false, 1, 1], [59, 100, false, 1, 2], [39, 100, false, 1, 3], [1, 100, false, 1, 4],
			[0, 100, false, 1, 5], [100, 100, true, 2, 5], [0, 0, false, 2, 5]]:
		_check(Wear.stage(c[0], c[1], c[2]) == Vector2i(c[3], c[4]), "%s: %s" % [str(c), str(Wear.stage(c[0], c[1], c[2]))])
	var looks := Wear.parse("\r\n".join([
		"TOWER\t#BSR\t0\tres\\a\\whole.bsr\t0.0\t0.0\t0.0\t0\t0\t0",
		"TOWER\t#BSR\t2\tres\\a\\broken.bsr\t0.0\t0.0\t0.0\t0\t0\t0",
		"TOWER\t#SOUND\t1\tSND_ONE\t1.0\t0.0\t0.0\t0\t0\t0",
		"TOWER\t#SOUND\t2\tSND_TWO\t0.0\t0.0\t0.0\t0\t0\t0",
		"TOWER\t#EFFECT\t1\tfire.efp\t-60.0\t4.5\t-17.0\t0\t1\t0",
		"TOWER\t#EFFECT\t5\tblast.efp\t0.0\t2.0\t0.0\t0\t0\t1",
		"#TARGET\tWALL", "#BSR\t1\tres\\b.bsr", "#EFFECT\t0\tsmoke.efp\t1\t2\t3\t0", "rubbish", ""]))
	_check(looks.keys() == ["TOWER", "WALL"], "the structures: %s" % str(looks.keys()))
	var t = looks["TOWER"]
	_check(t.models == {0: "a\\whole.bsr", 2: "a\\broken.bsr"}, "models: %s" % str(t.models))
	_check(t.sounds == {1: ["snd_one", true], 2: ["snd_two", false]}, "sounds: %s" % str(t.sounds))
	var fire = t.fires[1][0]
	_check(fire.efp == "fire.efp" and fire.offset == Vector3(-60, 4.5, -17) and fire.loop, "a fire")
	_check(looks["WALL"].models == {1: "b.bsr"} and looks["WALL"].fires[0].size() == 1, "a row below its #TARGET")
	var new := Vector2i(-1, -1)
	_check(Wear.fires_at(t, Vector2i(0, 0), Vector2i(0, 1)).size() == 1 and Wear.fires_at(t, new, Vector2i(0, 1)).size() == 1, "a fire burns however it began")
	_check(Wear.fires_at(t, Vector2i(1, 4), Vector2i(2, 5)).size() == 1, "a blast as it breaks")
	_check(Wear.fires_at(t, new, Vector2i(2, 5)).is_empty(), "none for one found broken")
	_check(Wear.fires_at(t, Vector2i(2, 5), Vector2i(2, 5)).is_empty(), "none for a ruin built again")
	_check(Wear.fires_at(t, Vector2i(0, 1), Vector2i(0, -1)).is_empty() and Wear.fires_at(null, new, Vector2i(0, 1)).is_empty(), "none at full health or without a look")
	_done = true

func _initialize() -> void:
	_run()
	_check(_done, "the test ran to its end")
	print("ALL PASS" if _fails == 0 else "%d FAILURES" % _fails)
	quit(1 if _fails else 0)
