extends SceneTree

## Round 1207: the effects' shaders taken one a call (EfpEffect.warm_take,
## which ShaderWarm makes while the character list is up) are the ones the world's start warms, so
## warm_glow_shaders afterwards makes none.
##
## NEGATIVE: with warm_take returning null at once, the second check fails.
##
## `godot4 --headless --path client --script res://scripts/efp/efp_warm_test.gd`

var _failures := 0
var _checks := 0

func _check(cond: bool, msg: String) -> void:
	_checks += 1
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _init() -> void:
	var calls := 0
	while calls < 1000 and EfpEffect.warm_take() != null:
		calls += 1
	var made: int = EfpEffect._shaders.size()
	_check(calls >= 40, "one shader a call (%d calls)" % calls)
	var all := EfpEffect.warm_glow_shaders()
	_check(all.size() == calls and EfpEffect._shaders.size() == made,
		"the world's warm-up lists the same %d and makes none (%d -> %d kept)" % [all.size(), made, EfpEffect._shaders.size()])
	var seen := {}
	for sh in all:
		seen[sh] = true
	_check(seen.size() == all.size() and not seen.has(null), "no shader twice, none missing")
	_check(EfpEffect.warm_take() == null, "nothing left")
	_check(CrowdGpu.enabled and CrowdGpu.prewarm_take() != null, "ShaderWarm's order: the crowd's twins are asked for first")
	# Its task: made on a worker, waited for once.
	var sh := Shader.new()
	sh.code = "shader_type spatial;"
	ShaderWarm._task = WorkerThreadPool.add_task(sh.get_rid, true, "shader warm")
	ShaderWarm.wait()
	_check(ShaderWarm._task == -1 and sh.get_rid().is_valid(), "a shader made on a worker is there after the wait")
	print("ALL PASS" if _failures == 0 and _checks == 6 else "%d FAILED" % _failures)
	quit(0 if _failures == 0 else 1)
