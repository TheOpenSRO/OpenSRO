extends SceneTree
## Round 1152: which disguise is a monster's shape, and the loop it takes.

func _init() -> void:
	var failures := 0
	var shape := WorldNet.EntitySnapshot.new()
	shape.gender = "MOB_CH_MANGNYANG"
	var other := WorldNet.EntitySnapshot.new()
	other.gender = "china_woman"
	var stand := BsrReader.AnimationEntry.TYPE_STAND
	for c in [
		["a monster", MonsterShapes.code_of(shape), "MOB_CH_MANGNYANG"],
		["another player's look", MonsterShapes.code_of(other), ""],
		["the nearest corpse", MonsterShapes.nearest({3: Vector2(50, 0), 4: Vector2(0, 20), 5: Vector2(400, 0)}, Vector2.ZERO), 4],
		["none in reach", MonsterShapes.nearest({5: Vector2(400, 0)}, Vector2.ZERO), -1],
		["none", MonsterShapes.code_of(null), ""],
		["standing", MonsterShapes.action_for(false, true), stand],
		["walking", MonsterShapes.action_for(true, true), BsrReader.AnimationEntry.TYPE_WALK],
		["running", MonsterShapes.action_for(true, false), BsrReader.AnimationEntry.TYPE_RUN],
	]:
		if c[1] != c[2]:
			failures += 1
			print("FAIL %s: %s, want %s" % c)
	var roster := BuffRoster.new()
	for spec in [[7, shape, 1], [8, other, 2]]:
		var bs := SkillNet.BuffStart.new()
		bs.owner_id = spec[0]
		bs.disguise = spec[1]
		bs.token = spec[2]
		roster.start(bs, 0)
	if roster.shapes() != {7: "MOB_CH_MANGNYANG"}:
		failures += 1
		print("FAIL the roster's shapes: %s" % [roster.shapes()])
	var be := SkillNet.BuffEnd.new()
	be.owner_id = 7
	be.tokens = [1]
	roster.end(be)
	if not roster.shapes().is_empty():
		failures += 1
		print("FAIL a shape outlived its buff")
	print("ALL PASS" if failures == 0 else "FAILURES: %d" % failures)
	quit(1 if failures > 0 else 0)
