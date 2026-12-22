extends RefCounted
class_name ScenePlayer

## Round 1034: a running scene (READ, the engine's frame c:0x51d6b0 ->
## 0x518770; docs/protocol/scenes.md has each command and its address). Every
## frame runs each command whose time has come, in order; S_CameraTeleport
## ends that frame's commands, S_End ends the scene. What a command does to
## the world is the stage's (SceneStage; a stub in the tests).

## S_Start's words.
const INVISIBLE_PLAYER := 1
const INVISIBLE_USER := 2

## *SCR_OBJ_... words that hide and show an object; the others steer habits a
## scene's objects do not have here (no fidget, no plate, no culling).
const OBJ_NODRAW := "*SCR_OBJ_NODRAW"
const OBJ_DRAW := "*SCR_OBJ_DRAW"
const OBJ_QUIET := ["*SCR_OBJ_NOIDLE", "*SCR_OBJ_NODRAWNAME", "*SCR_OBJ_NOFRUSTUM", "*SCR_OBJ_FRUSTUM"]
const OBJ_WALKSPEED := "*SCR_OBJ_WALKSPEED"
const OBJ_RUNSPEED := "*SCR_OBJ_RUNSPEED"
const NOBLEND := "*SCR_ANI_NOBLEND"

## The player's own copy (S_Start makes it).
const PLAYER := "*player"

var stage: Object = null
var commands: Array[SceneScript.Command] = []
var clock_ms := 0.0
var over := false
## The camera: where it looks and from, region-local to `region` (0: the
## scene has not taken it yet).
var region := 0
var pose := IntroCameraPath.Pose.new()
var keys: Array = []
var path: IntroCameraPath = null
var shake := CameraShake.new()
## The letterbox bars: their height now, and the change running.
var bars := 0.0
## The sheet over the picture: its colour, alpha 0 when none.
var sheet := Color(0, 0, 0, 0)
var _bar_from := 0.0
var _bar_to := 0.0
var _bar_start := 0.0
var _bar_len := 0.0
var _sheet_start := 0.0
var _sheet_len := 0.0
var _sheet_mode := -1
## Mode 3's three times, ms: covering, covered, clearing.
var _sheet_steps := Vector3.ZERO
var _next := 0

func _init(p_commands: Array[SceneScript.Command], p_stage: Object) -> void:
	commands = p_commands
	stage = p_stage

## Runs the scene on by `delta` seconds; false once it is over.
func step(delta: float) -> bool:
	if over:
		return false
	clock_ms += maxf(delta, 0.0) * 1000.0
	while _next < commands.size() and float(commands[_next].time_ms) < clock_ms:
		var cmd := commands[_next]
		_next += 1
		if _run(cmd):
			break
		if over:
			return false
	if path != null:
		pose = path.advance(delta)
	shake.step(int(clock_ms))
	# READ: added to the look-at point itself, which only a playing path
	# writes afresh each frame.
	pose.target += shake.offset()
	_step_bars()
	_step_sheet()
	if region != 0:
		stage.camera(region, pose)
	stage.overlay(bars, sheet)
	stage.step(delta)
	# OURS: a script without S_End ends with its last command.
	if _next >= commands.size() and path == null:
		finish(false)
	return not over

## Ends the scene, from S_End or from outside (a zone change).
func finish(keep_camera: bool) -> void:
	if over:
		return
	over = true
	stage.finish(keep_camera)

## Runs one command; true when the frame's commands stop there.
func _run(c: SceneScript.Command) -> bool:
	match c.name:
		"S_Start":
			var flags := 0
			for i in range(1, c.args.size()):
				for word in c.args[i].split("|"):
					match word:
						"INVISIBLE_PLAYER": flags |= INVISIBLE_PLAYER
						"INVISIBLE_USER": flags |= INVISIBLE_USER
			stage.begin(c.whole(0) != 0, flags)
		"S_End":
			finish(c.whole(0) != 0)
		"S_ViewSightRanger":
			stage.view_range(c.whole(0))
		"S_SetBGM":
			stage.music(c.text(0))
		"S_SoundPlay":
			stage.sound(c.text(0))
		"S_SubTitle":
			_bar_from = bars
			_bar_to = c.number(2) if c.text(0) == "STITLE_START" else 0.0
			_bar_start = clock_ms
			_bar_len = maxf(c.number(1) * 1000.0, 1.0)
		"S_Lighting":
			# READ: seconds, an unread number, the colour, 0 to clear / 1 to cover.
			sheet = Color8(c.whole(2) & 0xFF, c.whole(3) & 0xFF, c.whole(4) & 0xFF, 0)
			_sheet_start = clock_ms
			_sheet_len = maxf(c.number(0) * 1000.0, 1.0)
			_sheet_mode = c.whole(5)
			_sheet_steps = Vector3(c.number(6), c.number(7), c.number(8)) * 1000.0
			if _sheet_mode > 1 and _sheet_mode != 3:
				_sheet_mode = -1
				print("SCENE: S_Lighting's mode %s is not drawn" % c.text(5))
		"S_CameraSetState":
			pass # whether a camera with no path follows the player: a scene's never does here
		"S_CameraTeleport":
			path = null
			region = _region(c, 0)
			pose = IntroCameraPath.Pose.new()
			pose.target = Vector3(c.number(2), c.number(3), c.number(4))
			pose.pitch = c.number(5)
			pose.yaw = c.number(6)
			pose.roll = c.number(7)
			pose.distance = clampf(c.number(8), 0.0, IntroScript.MAX_DISTANCE)
			return true
		"S_CameraCreate":
			keys = []
		"S_CameraInsert":
			var k := IntroScript.Keyframe.new()
			k.time = c.number(0)
			k.region_lo = c.whole(1) & 0xFF
			k.region_hi = c.whole(2) & 0xFF
			k.pos = Vector3(c.number(3), c.number(4), c.number(5))
			k.pitch = c.number(6)
			k.yaw = c.number(7)
			k.roll = c.number(8)
			k.distance = c.number(9)
			var bad := IntroScript.out_of_bounds(k)
			if bad != "" or keys.size() >= IntroScript.MAX_KEYFRAMES:
				print("SCENE: a camera key is dropped (%s)" % (bad if bad != "" else "too many"))
				return false
			if region != 0:
				k.pos.x += float(k.region_lo - (region & 0xFF)) * IntroScript.REGION_SPAN
				k.pos.z += float(k.region_hi - (region >> 8)) * IntroScript.REGION_SPAN
			keys.append(k)
		"S_CameraStart":
			if not keys.is_empty():
				if region == 0:
					region = (keys[0] as IntroScript.Keyframe).region_word()
				path = IntroCameraPath.from_keyframes(keys)
		"S_CameraRelease":
			path = null
			keys = []
		"S_CameraShake":
			shake.start(c.whole(0), c.whole(1), c.whole(2), c.whole(3), int(clock_ms))
		"S_Teleport":
			stage.place(c.text(0), _region(c, 1), Vector3(c.number(3), c.number(4), c.number(5)), deg_to_rad(c.number(6)))
		"S_ObjectCreate":
			stage.create(c.text(0), c.text(1), _region(c, 2), Vector3(c.number(4), c.number(5), c.number(6)),
				deg_to_rad(c.number(7)), c.number(8))
		"S_ObjectCreateIndex":
			stage.create(c.text(0), SceneCast.body_code(c.whole(1)), _region(c, 2),
				Vector3(c.number(4), c.number(5), c.number(6)), deg_to_rad(c.number(7)), c.number(8))
		"S_ObjectEquipSetIndex":
			stage.dress(c.text(0))
		"S_ObjectOptionSet":
			match c.text(1):
				OBJ_NODRAW: stage.show(c.text(0), false)
				OBJ_DRAW: stage.show(c.text(0), true)
				OBJ_WALKSPEED: stage.speed(c.text(0), false, c.number(2))
				OBJ_RUNSPEED: stage.speed(c.text(0), true, c.number(2))
				_:
					if not OBJ_QUIET.has(c.text(1)):
						print("SCENE: option %s is not known" % c.text(1))
		"S_ObjectAniToIndex":
			stage.play(c.text(0), c.text(3), c.number(2), c.text(1) != NOBLEND)
		"S_ObjectAniToName":
			stage.play_file(c.text(0), c.text(3), c.number(2), c.text(1) != NOBLEND)
		"S_ObjectAniStopAll":
			stage.still(c.text(0))
		"S_ObjectMotionState":
			stage.gait(c.text(0), c.whole(1))
		"S_ObjectMoveTo":
			# READ: a further number (an angle, in every script) is not read.
			stage.move(c.text(0), _region(c, 1), Vector3(c.number(3), c.number(4), c.number(5)))
		"S_ObjectTurn":
			stage.turn(c.text(0), deg_to_rad(c.number(1)))
		"S_DecoEftAdd":
			stage.wear(c.text(0), c.text(7), c.text(8), Vector3(c.number(1), c.number(2), c.number(3)), c.number(5), c.number(6))
		"S_DecoEftClear":
			stage.bare(c.text(0))
		"S_DecoSkillTarget":
			stage.cast(c.text(1), c.text(2), c.text(3))
		"S_EffectCreate":
			stage.effect(c.text(0), c.text(1), _region(c, 2), Vector3(c.number(4), c.number(5), c.number(6)),
				deg_to_rad(c.number(7)), c.number(8), c.whole(9) != 0)
		"S_StaticCreateEx":
			stage.words(c.text(0), _box(c), Vector2i(POS.get(c.text(9), 0), POS.get(c.text(10), 0)),
				Color8(c.whole(11) & 0xFF, c.whole(12) & 0xFF, c.whole(13) & 0xFF), c.whole(14), c.text(15))
		"S_StaticRelease":
			stage.no_words(c.text(0))
		"S_TextureFade":
			stage.picture(_box(c), Vector3(c.number(9), c.number(10), c.number(11)), c.text(12))
		"S_ObjectRelease":
			stage.release(c.text(0))
		_:
			print("SCENE: %s is not carried out" % c.name)
	return false

## POS_ words: the start, the middle and the end of a side.
const POS := {"POS_LEFT": 0, "POS_TOP": 0, "POS_CENTER": 1, "POS_RIGHT": 2, "POS_BOTTOM": 2}

## A box on the screen from argument 1 on (READ, c:0x503f10): {"at": the
## screen's point, "of": the box's own point put there, "size", "by"}.
static func _box(c: SceneScript.Command) -> Dictionary:
	return {"at": Vector2i(POS.get(c.text(1), 0), POS.get(c.text(2), 0)), "of": Vector2i(POS.get(c.text(3), 0), POS.get(c.text(4), 0)),
		"size": Vector2(c.number(5), c.number(6)), "by": Vector2(c.number(7), c.number(8))}

static func _region(c: SceneScript.Command, at: int) -> int:
	return ((c.whole(at + 1) & 0xFF) << 8) | (c.whole(at) & 0xFF)

func _step_bars() -> void:
	if _bar_len > 0.0:
		bars = lerpf(_bar_from, _bar_to, clampf((clock_ms - _bar_start) / _bar_len, 0.0, 1.0))

func _step_sheet() -> void:
	if _sheet_mode < 0:
		sheet.a = 0.0
		return
	var t := clock_ms - _sheet_start
	if _sheet_mode == 3:
		sheet.a = in_and_out(t, _sheet_steps)
		return
	var u := clampf(t / _sheet_len, 0.0, 1.0)
	sheet.a = 1.0 - u if _sheet_mode == 0 else u

## How much of a sheet or a picture shows `t` after its start: it comes over
## steps.x, stays for steps.y and goes over steps.z (all of one unit).
static func in_and_out(t: float, steps: Vector3) -> float:
	if t < steps.x:
		return maxf(t, 0.0) / steps.x
	t -= steps.x + steps.y
	return 1.0 if t <= 0.0 else clampf(1.0 - t / maxf(steps.z, 0.001), 0.0, 1.0)
