extends SceneTree

## Round 1034: scenes -- the script's reader (SceneScript), what runs when
## (ScenePlayer, on a stub stage), the bystanders' codes (SceneCast), the
## overlay and the server's message (the bytes server/internal/session's
## TestEncodeScene pins). Synthetic data; no game data.
##   godot4 --headless --path client --script res://scripts/world/scene_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## Notes what a scene asks for.
class Stub extends RefCounted:
	var did: Array = []
	var region := 0
	var pose: IntroCameraPath.Pose = null
	var bars := 0.0
	var sheet := Color()
	func begin(copy: bool, flags: int) -> void: did.append(["begin", copy, flags])
	func finish(keep: bool) -> void: did.append(["finish", keep])
	func view_range(n: int) -> void: did.append(["view", n])
	func music(n: String) -> void: did.append(["music", n])
	func sound(p: String) -> void: did.append(["sound", p])
	func camera(r: int, p: IntroCameraPath.Pose) -> void:
		region = r
		pose = p
	func overlay(b: float, s: Color) -> void:
		bars = b
		sheet = s
	func create(n: String, code: String, r: int, at: Vector3, h: float, s: float) -> void: did.append(["create", n, code, r, at, h, s])
	func dress(n: String) -> void: did.append(["dress", n])
	func place(n: String, r: int, at: Vector3, h: float) -> void: did.append(["place", n, r, at, h])
	func show(n: String, on: bool) -> void: did.append(["show", n, on])
	func play(n: String, a: String, s: float, blend: bool) -> void: did.append(["play", n, a, s, blend])
	func play_file(n: String, f: String, s: float, blend: bool) -> void: did.append(["file", n, f, s, blend])
	func still(n: String) -> void: did.append(["still", n])
	func speed(n: String, running: bool, v: float) -> void: did.append(["speed", n, running, v])
	func gait(n: String, state: int) -> void: did.append(["gait", n, state])
	func move(n: String, r: int, at: Vector3) -> void: did.append(["move", n, r, at])
	func turn(n: String, h: float) -> void: did.append(["turn", n, h])
	func wear(n: String, e: String, b: String, by: Vector3, s: float, after: float) -> void: did.append(["wear", n, e, b, by, s, after])
	func bare(n: String) -> void: did.append(["bare", n])
	func cast(a: String, b: String, code: String) -> void: did.append(["cast", a, b, code])
	func effect(n: String, e: String, r: int, at: Vector3, h: float, s: float, keep: bool) -> void: did.append(["effect", n, e, r, at, h, s, keep])
	func words(n: String, box: Dictionary, al: Vector2i, c: Color, f: int, t: String) -> void: did.append(["words", n, box, al, c, f, t])
	func no_words(n: String) -> void: did.append(["no_words", n])
	func picture(box: Dictionary, steps: Vector3, ddj: String) -> void: did.append(["picture", box, steps, ddj])
	func step(_d: float) -> void: pass
	func release(n: String) -> void: did.append(["release", n])

func _initialize() -> void:
	_message()
	_reader()
	_order()
	_camera()
	_drawing()
	_objects()
	_acting()
	_cast()
	_overlay()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

func _message() -> void:
	var b := PackedByteArray([3, 0, 0x61, 0x5f, 0x62, 42, 0, 0, 0])
	var d := GameWorldNet.decode_script_scene(b)
	_check(d == {"script": "a_b", "seconds": 42}, "the message decodes (got %s)" % str(d))
	_check(GameWorldNet.decode_script_scene(b.slice(0, 8)).is_empty(), "a truncated message is refused")
	_check(GameWorldNet.decode_script_scene(b + PackedByteArray([0])).is_empty(), "a trailing byte is refused")
	_check(SceneStage.load_script(null, "a").is_empty(), "no archive, no commands")

func _parse(text: String, rand: Callable = Callable()) -> Array[SceneScript.Command]:
	return SceneScript.parse(text.to_utf8_buffer(), rand)

func _reader() -> void:
	var c := _parse("2.0\tS_B 1 2\r\n// 1 S_Gone\n1 S_A \"two words\" 3 // tail\n\nwords only\n2 S_C\n")
	_check(c.size() == 3 and c[0].name == "S_A" and c[1].name == "S_B" and c[2].name == "S_C", "in time order, ties as written, no comments")
	_check(c[0].args == PackedStringArray(["two words", "3"]) and c[0].time_ms == 1000, "a quoted argument is one (got %s)" % str(c[0].args))
	_check(_parse("0.0304 S_A")[0].time_ms == 30, "the time is whole milliseconds")
	_check(_parse("-1 S_A\n99999 S_A").is_empty(), "times out of bounds are dropped")
	_check(SceneScript.fill_rand("a #rand(70,100) #rand(1,3)", func() -> int: return 31) == "a 71.0 2.0", "#rand draws from [a, b)")
	_check(SceneScript.fill_rand("#rand(5,5) #rand(1", func() -> int: return 9) == "5.0 #rand(1", "an empty range is its start; an open one stays")

func _run(text: String, seconds: float, dt: float = 0.05) -> Array:
	var st := Stub.new()
	var p := ScenePlayer.new(_parse(text), st)
	var t := 0.0
	while t < seconds - 0.0001:
		t += dt
		if not p.step(dt):
			break
	return [st, p]

func _order() -> void:
	var r := _run("0 S_Start 1 INVISIBLE_USER\n0.1 S_ViewSightRanger 5\n0.5 S_SetBGM \"x\" 0\n0.5 S_SoundPlay \"a\\b.wav\"\n1 S_End 0\n1.2 S_SoundPlay \"late\"", 3.0)
	var st: Stub = r[0]
	_check(st.did == [["begin", true, 2], ["view", 5], ["music", "x"], ["sound", "a\\b.wav"], ["finish", false]],
		"the commands in order, none after the end (got %s)" % str(st.did))
	_check(not (r[1] as ScenePlayer).step(0.1), "and the scene is over")
	st = _run("0 S_Start 0 INVISIBLE_PLAYER|INVISIBLE_USER\n0.1 S_NoSuch 1", 1.0)[0]
	_check(st.did == [["begin", false, 3], ["finish", false]], "both words; an unknown command passes; no S_End ends with the last")
	st = _run("0.2 S_SoundPlay \"now\"\n5 S_End 0", 0.2)[0]
	_check(st.did.is_empty(), "a command waits until its time is past")

func _camera() -> void:
	# A teleport stops its frame: the sound of the same time comes a frame later.
	var st := Stub.new()
	var p := ScenePlayer.new(_parse("0 S_CameraTeleport 10 20 1 2 3 0.1 0.2 0.3 50\n0 S_SoundPlay \"s\"\n0.2 S_CameraCreate 0\n"
		+ "0.2 S_CameraInsert 0 10 20 0 0 0 0 0 0 10\n0.2 S_CameraInsert 1 11 19 0 0 0 0 0 0 20\n0.3 S_CameraStart\n9 S_End 0"), st)
	p.step(0.05)
	_check(st.did.is_empty() and st.region == (20 << 8 | 10) and st.pose.target == Vector3(1, 2, 3) and is_equal_approx(st.pose.distance, 50.0),
		"the teleport places the camera and ends the frame")
	p.step(0.05)
	_check(st.did == [["sound", "s"]], "the rest runs on the next")
	for i in 60:
		p.step(0.05)
	_check(st.pose.target.is_equal_approx(Vector3(1920, 0, -1920)) and is_equal_approx(st.pose.distance, 20.0),
		"a key of another region is a region away, and the path holds its last (got %s)" % str(st.pose.target))
	# Released, the camera stays; a shake then walks the point it looks at.
	st = Stub.new()
	p = ScenePlayer.new(_parse("0 S_CameraTeleport 10 20 0 0 0 0 0 0 10\n0.1 S_CameraShake 0 300 1000 10\n9 S_End 0"), st)
	var moved := false
	for i in 10:
		p.step(0.05)
		moved = moved or st.pose.target != Vector3.ZERO
	_check(moved, "a shake moves the point looked at")
	for i in 30:
		p.step(0.05)
	var rest := st.pose.target
	p.step(0.05)
	_check(st.pose.target == rest, "and leaves it once it is over")

func _drawing() -> void:
	var st: Stub = _run("0 S_SubTitle STITLE_START 2.0 120\n9 S_End 0", 1.05)[0]
	_check(absf(st.bars - 60.0) < 4.0, "the bars are half grown half-way (got %.1f)" % st.bars)
	st = _run("0 S_SubTitle STITLE_START 2.0 120\n3 S_SubTitle STITLE_FINISH 2.0 120\n9 S_End 0", 2.9)[0]
	_check(is_equal_approx(st.bars, 120.0), "and stay grown")
	st = _run("0 S_SubTitle STITLE_START 2.0 120\n3 S_SubTitle STITLE_FINISH 2.0 120\n9 S_End 0", 6.0)[0]
	_check(is_equal_approx(st.bars, 0.0), "and go")
	st = _run("0 S_Lighting 1 0 10 20 30 0\n9 S_End 0", 0.55)[0]
	_check(absf(st.sheet.a - 0.5) < 0.06 and st.sheet.r8 == 10 and st.sheet.b8 == 30, "the sheet clears (got %s)" % str(st.sheet))
	st = _run("0 S_Lighting 1 0 0 0 1 0\n9 S_End 0", 1.5)[0]
	_check(st.sheet.a == 0.0, "to nothing")
	st = _run("0 S_Lighting 1 0 0 0 1 1\n9 S_End 0", 1.5)[0]
	_check(st.sheet.a == 1.0, "and covers in mode 1")

func _objects() -> void:
	var st: Stub = _run("0 S_ObjectCreate m MOB_X 1 2 3 4 5 90 2\n0.1 S_ObjectCreateIndex p 13.0 1 2 3 4 5 0 1\n0.2 S_ObjectEquipSetIndex p 70 1 2 1\n"
		+ "0.3 S_ObjectAniToIndex m *SCR_ANI_NOBLEND 0.8 *ANI_EMOTION01\n0.4 S_ObjectOptionSet p *SCR_OBJ_NODRAW\n0.4 S_ObjectOptionSet p *SCR_OBJ_NOIDLE\n"
		+ "0.5 S_Teleport *player 1 2 3 4 5 180\n0.6 S_ObjectRelease m\n0.7 S_End 0", 2.0)[0]
	_check(st.did.slice(0, 2) == [["create", "m", "MOB_X", 513, Vector3(3, 4, 5), deg_to_rad(90.0), 2.0],
		["create", "p", "CHAR_CH_WOMAN_ADVENTURER", 513, Vector3(3, 4, 5), 0.0, 1.0]], "objects by code and by number (got %s)" % str(st.did.slice(0, 2)))
	_check(st.did.slice(2) == [["dress", "p"], ["play", "m", "*ANI_EMOTION01", 0.8, false], ["show", "p", false],
		["place", "*player", 513, Vector3(3, 4, 5), PI], ["release", "m"], ["finish", false]], "and what they are told (got %s)" % str(st.did.slice(2)))
	var clip := BanReader.ParsedAnimation.new()
	clip.duration_ms = 800
	clip.key_times = PackedInt32Array([0, 400, 800])
	var slow := SceneStage.at_speed(clip, 0.8)
	_check(slow.duration_ms == 1000 and slow.key_times == PackedInt32Array([0, 500, 1000]) and clip.duration_ms == 800, "a clip at 0.8 runs longer; the shared one stays")

func _acting() -> void:
	var st: Stub = _run("0 S_ObjectOptionSet a *SCR_OBJ_WALKSPEED 12\n0 S_ObjectMotionState a 1\n0 S_ObjectMoveTo a 1 2 3 4 5 90\n0 S_ObjectTurn a 180 1\n"
		+ "0.1 S_ObjectAniToName a *SCR_ANI_BLEND 1.5 \"x\\y.ban\"\n0.1 S_ObjectAniStopAll a\n0.2 S_DecoEftAdd a 1 2 3 1 0.5 250 \"e.efp\" \"Bip01\"\n"
		+ "0.2 S_DecoEftClear a\n0.3 S_DecoSkillTarget 1 a b SKILL_X 0\n0.3 S_EffectCreate f \"g.efp\" 1 2 3 4 5 90 2 1\n9 S_End 0", 1.0)[0]
	_check(st.did == [["speed", "a", false, 12.0], ["gait", "a", 1], ["move", "a", 513, Vector3(3, 4, 5)], ["turn", "a", PI],
		["file", "a", "x\\y.ban", 1.5, true], ["still", "a"], ["wear", "a", "e.efp", "Bip01", Vector3(1, 2, 3), 0.5, 250.0], ["bare", "a"],
		["cast", "a", "b", "SKILL_X"], ["effect", "f", "g.efp", 513, Vector3(3, 4, 5), PI / 2.0, 2.0, true]], "figures walk, turn, act and cast (got %s)" % str(st.did))
	st = _run("0 S_StaticCreateEx t POS_CENTER POS_BOTTOM POS_CENTER POS_BOTTOM 400 50 0 -20 POS_CENTER POS_TOP 255 128 0 4 \"*SN_X\"\n0.1 S_StaticRelease t\n"
		+ "0.2 S_TextureFade p POS_LEFT POS_TOP POS_LEFT POS_TOP 1024 768 0 0 1 2 3 \"a.ddj\"\n9 S_End 0", 1.0)[0]
	var low := {"at": Vector2i(1, 2), "of": Vector2i(1, 2), "size": Vector2(400, 50), "by": Vector2(0, -20)}
	_check(st.did == [["words", "t", low, Vector2i(1, 0), Color8(255, 128, 0), 4, "*SN_X"], ["no_words", "t"],
		["picture", {"at": Vector2i.ZERO, "of": Vector2i.ZERO, "size": Vector2(1024, 768), "by": Vector2.ZERO}, Vector3(1, 2, 3), "a.ddj"]],
		"texts and pictures (got %s)" % str(st.did))
	_check(SceneOverlay.place(low, Vector2(1000, 700)) == Rect2(300, 630, 400, 50), "a box stands where its two points say (got %s)" % str(SceneOverlay.place(low, Vector2(1000, 700))))
	var steps := Vector3(1, 2, 4)
	_check(ScenePlayer.in_and_out(0.5, steps) == 0.5 and ScenePlayer.in_and_out(2.9, steps) == 1.0 and ScenePlayer.in_and_out(5.0, steps) == 0.5
		and ScenePlayer.in_and_out(8.0, steps) == 0.0, "it comes, stays and goes")
	_check(ScenePlayer.in_and_out(0.0, Vector3(0, 1, 0)) == 1.0 and ScenePlayer.in_and_out(1.1, Vector3(0, 1, 0)) == 0.0, "at once when a time is nothing")
	st = _run("0 S_Lighting 1 0 9 9 9 3 0.5 1 0.5\n9 S_End 0", 1.0)[0]
	_check(st.sheet.a == 1.0 and st.sheet.r8 == 9, "a flash covers (got %s)" % str(st.sheet))
	st = _run("0 S_Lighting 1 0 9 9 9 3 0.5 1 0.5\n9 S_End 0", 3.0)[0]
	_check(st.sheet.a == 0.0, "and is gone")
	_check(SceneStage.walked(Vector3.ZERO, Vector3(10, 4, 0), 5.0) == Vector3(5, 2, 0) and SceneStage.walked(Vector3.ZERO, Vector3(3, 1, 0), 5.0) == Vector3(3, 1, 0),
		"a walk is even and ends where it should")

func _cast() -> void:
	_check(SceneCast.body_code(0) == "CHAR_CH_MAN_ADVENTURER" and SceneCast.body_code(51) == "CHAR_EU_WOMAN_WITCH", "the table's ends")
	_check(SceneCast.body_code(52) == SceneCast.body_code(0) and SceneCast.body_code(-1) == SceneCast.body_code(0), "past them, the first")
	var roll := func() -> int: return 11
	var o := SceneCast.outfit("CHAR_CH_MAN_MONK", 76, 3, 3, true, false, roll)
	_check(o.size() == 8 and o[0] == "ITEM_CH_BLADE_09_A_RARE" and o[1] == "ITEM_CH_SHIELD_09_A_RARE" and o[2] == "ITEM_CH_M_HEAVY_09_CA_A_RARE",
		"a blade, its shield and heavy armour (got %s)" % str(o))
	o = SceneCast.outfit("CHAR_EU_WOMAN_WITCH", 70, 9, 3, false, true, roll)
	_check(o[0] == "ITEM_EU_AXE_08_A" and o[1] == "ITEM_EU_W_CLOTHES_08_HA_A" and o.size() == 7, "the other race's weapon is drawn again (got %s)" % str(o))

func _overlay() -> void:
	var press := InputEventKey.new()
	press.pressed = true
	var let_go := InputEventKey.new()
	_check(SceneOverlay.swallows(press) and not SceneOverlay.swallows(let_go), "a press is kept from the world, a release is not")
	_check(SceneOverlay.swallows(InputEventMouseMotion.new()), "nor does the mouse turn anything")
	var ov := SceneOverlay.new()
	ov.set_state(0.0, Color(0, 0, 0, 0))
	var shown := 0
	for c in ov.get_children():
		shown += int((c as Control).visible)
	_check(shown == 0, "nothing is drawn when there is nothing")
	ov.free()
