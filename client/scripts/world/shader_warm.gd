extends RefCounted
class_name ShaderWarm

## Round 1207 (OURS): the shaders the world's loading screen would make, made
## on a worker while the character list is up -- the far crowd's twins
## (CrowdGpu.prewarm_take), then the effects' (EfpEffect.warm_take).
##
## A twin costs 65-80 ms on a quad core (MEASURED, round 1189), at the list as
## under the loading screen, and only four or five of the eighteen fit under
## the black before the list. READ (Godot 4.8): with the separate render thread
## `shader_create_from_code` compiles on the thread that asks, and
## Shader.get_rid takes the shader's own lock, so a world that needs one still
## in the making waits for that one only. In the world's own load a worker does
## not pay (round 1189: the cores are busy).
##
## One shader a task and one task at a time: leaving the list, or the game,
## never waits for more than one.

static var _task := -1

static func can_run() -> bool:
	return VideoOptions.forward_plus_running() and FrameSplit.render_threaded()

## Called each frame of the list. False once nothing is left to make.
static func step() -> bool:
	if not can_run():
		return false
	if _task >= 0:
		if not WorkerThreadPool.is_task_completed(_task):
			return true
		wait()
	var sh := next()
	if sh == null:
		return false
	_task = WorkerThreadPool.add_task(sh.get_rid, true, "shader warm")
	return true

## The next shader to make, marked as made.
static func next() -> Shader:
	var sh := CrowdGpu.prewarm_take()
	return sh if sh != null else EfpEffect.warm_take()

## Waits for the shader in the making (ShutdownRelease.wait_tasks).
static func wait() -> void:
	if _task >= 0:
		PoolWait.task(_task)
	_task = -1
