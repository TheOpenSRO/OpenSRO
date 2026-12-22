extends RefCounted
class_name SceneStage

## Round 1034: the world as a scene's stage (ScenePlayer's commands, READ;
## docs/protocol/scenes.md). The scene's objects are figures of their own --
## no server object, no plate, no collider -- under one node that goes with
## the scene. The camera leaves the player's arm for the scene and goes back
## to it at the end.

const FOLDER := "script\\q_script\\"
const FADE_S := 0.2

## The world (World3D).
var world: Node = null
var root: Node3D = null
var overlay_node: SceneOverlay = null
## Whether the player's own body, and every other player's, is hidden.
var hides_own := false
var hides_others := false

## name -> {"holder", "skeleton", "body", "group", "front", "assembled"}.
var _actors := {}
## name -> the item ids S_ObjectEquipSetIndex will put on it.
var _outfits := {}
var _hud_was := true
var _sight := false
var _music := false
var _ended := false
## The first armour piece turned to the hat's code: for good (READ).
static var _ha := false

## The script of a scene, or an empty list when the archive has none.
static func load_script(media: Pk2Reader, name: String) -> Array[SceneScript.Command]:
	var none: Array[SceneScript.Command] = []
	if media == null or not name.is_valid_filename():
		return none
	var e := ObjectLoader.find_file(media, FOLDER + name.to_lower() + ".txt")
	return SceneScript.parse(media.read_file(e)) if e != null else none

func _init(p_world: Node) -> void:
	world = p_world
	root = Node3D.new()
	root.name = "SceneStage"
	world.add_child(root)
	overlay_node = SceneOverlay.new()
	world.add_child(overlay_node)

## OURS: the figures a script will call for are asked for at its start, so
## their files are decoded before they are due and not on the frame that shows
## them.
func foresee(commands: Array[SceneScript.Command]) -> void:
	var bodies := {}
	for c in commands:
		match c.name:
			"S_ObjectCreateIndex":
				bodies[c.text(0)] = SceneCast.body_code(c.whole(1))
			"S_ObjectCreate":
				if not c.text(1).begins_with("CHAR_"):
					world._monster_templates.request(world._monster_template_key(_snapshot(c.text(1))), world._assemble_monster_model)
			"S_ObjectEquipSetIndex":
				var code: String = bodies.get(c.text(0), "")
				if code == "":
					continue
				_ha = _ha or (randi() & 1) == 1
				var ids: Array = []
				for item in SceneCast.outfit(code, c.whole(1), c.whole(2), c.whole(3), c.whole(4) != 0, _ha, randi):
					var id: int = world._first_worn([item])
					if id == 0:
						break # READ: an unknown code ends the dressing
					ids.append(id)
				_outfits[c.text(0)] = ids
				var ref := int(world._body_id_by_code.get(code, 0))
				if ref > 0 and world._appearance != null:
					var look := CharacterLook.from_ids(ref, CharacterLook.DEFAULT_SCALE, ids)
					world._appearance.kind_ready_look(look.kind(code), look, ref, world._item_drawable)

## A monster row's code as the monster builder takes it.
static func _snapshot(code: String) -> CombatNet.MonsterSnapshot:
	var m := CombatNet.MonsterSnapshot.new()
	m.code_name = code
	return m

# --- ScenePlayer's stage ------------------------------------------------------

func begin(copy_player: bool, flags: int) -> void:
	_hud_was = world.ui_control.visible
	world.ui_control.visible = false
	hides_own = copy_player or (flags & ScenePlayer.INVISIBLE_PLAYER) != 0
	hides_others = (flags & ScenePlayer.INVISIBLE_USER) != 0
	world.player.visible = not hides_own
	if copy_player:
		var skel: Skeleton3D = world._build_assembled_character(
			world._visible_look(world._own_id(), world._player_look_last), world._player_body)
		if skel != null:
			var h := _stand(ScenePlayer.PLAYER, skel, String(skel.get_meta("body", "")),
				world._look_group(world._player_look_last, world._player_body))
			h.global_transform = world.player.global_transform
	print("SCENE begins: the player %s, the others %s" % ["hidden" if hides_own else "shown", "hidden" if hides_others else "shown"])

func finish(keep_camera: bool) -> void:
	if _ended:
		return
	_ended = true
	world.ui_control.visible = _hud_was
	world.player.visible = true
	hides_own = false
	hides_others = false
	if _music:
		AudioService.instance().music.pop_bgm(false, ZoneMusic.LEVEL_SCRIPT)
	if _sight:
		world.apply_video_options(world.video_options())
	# READ: S_End 1 leaves the camera where the scene put it; no script this
	# client plays asks for it, and the player's own camera follows here.
	if keep_camera:
		print("SCENE: the kept camera is not carried out")
	world._scene_camera_back()
	root.queue_free()
	overlay_node.queue_free()
	print("SCENE over: %d object(s) freed" % _actors.size())
	_actors.clear()

func view_range(step: int) -> void:
	_sight = true
	world._apply_view_distance(clampi(step, 1, 5))

func music(name: String) -> void:
	var svc := AudioService.instance()
	if svc != null and name != "":
		_music = true
		svc.music.push_bgm(name, ZoneMusic.LEVEL_SCRIPT)

func sound(path: String) -> void:
	SoundTable.play_file(path)

func camera(region: int, pose: IntroCameraPath.Pose) -> void:
	world._scene_camera_take()
	world.camera_3d.global_transform = IntroCameraPath.camera_transform(pose, _to_world.bind(region))

func overlay(bars: float, sheet: Color) -> void:
	overlay_node.set_state(bars, sheet)

func create(name: String, code: String, region: int, at: Vector3, heading: float, scale: float) -> void:
	release(name)
	if code.begins_with("CHAR_"):
		var ref := int(world._body_id_by_code.get(code, 0))
		if ref <= 0:
			print("SCENE: no body %s" % code)
			return
		var look := CharacterLook.bare(ref, CharacterLook.DEFAULT_SCALE)
		var skel: Skeleton3D = world._build_assembled_character(look, code)
		if skel == null:
			return
		_stand(name, skel, code, world._look_group(look, code))
	else:
		var snap := _snapshot(code)
		var key: String = world._monster_template_key(snap)
		var a: SkinnedBsrAssembler.AssembledCharacter = world._monster_templates.instance(key, world._assemble_monster_model)
		if a == null or a.skeleton == null:
			print("SCENE: no model for %s" % code)
			return
		var holder := _hold(name)
		a.skeleton.set_meta(ClothDriver.ALWAYS_NEAR_META, true)
		holder.add_child(a.skeleton)
		_actors[name] = {"holder": holder, "skeleton": a.skeleton, "assembled": a,
			"front": MonsterMotion.front_yaw(MonsterMotion.front_of(world._monster_model_for(snap)))}
		world._animate(a)
		world._body_fx_attach(a.skeleton, a.parsed, key)
	(_actors[name]["holder"] as Node3D).scale = Vector3.ONE * (scale if scale > 0.0 and scale < 100.0 else 1.0)
	_put(name, region, at, heading)
	world._light_character(_actors[name]["holder"])

func dress(name: String) -> void:
	var a: Dictionary = _actors.get(name, {})
	var ids: Array = _outfits.get(name, [])
	if a.is_empty() or ids.is_empty() or not a.has("body"):
		return
	var code: String = a["body"]
	var look := CharacterLook.from_ids(int(world._body_id_by_code.get(code, 0)), CharacterLook.DEFAULT_SCALE, ids)
	var skel: Skeleton3D = world._build_assembled_character(look, code)
	if skel == null:
		return
	var old: Node3D = a["holder"]
	var at := old.global_transform
	_stand(name, skel, code, world._look_group(look, code)).global_transform = at
	old.queue_free()
	world._light_character(_actors[name]["holder"])

## S_Teleport: on the walkable surface at the point (READ, the mover's
## placement c:0x9e0d50 resolves it; a created object stands where it is told).
func place(name: String, region: int, at: Vector3, heading: float) -> void:
	var pair: Array = world._grid.nav_graph_for_region(region >> 8, region & 0xFF)
	if not pair.is_empty():
		at.y = (pair[0] as NavGraph).landing_height_at(at.x, at.z, at.y)
	_put(name, region, at, heading)

func _put(name: String, region: int, at: Vector3, heading: float) -> void:
	var a: Dictionary = _actors.get(name, {})
	if a.is_empty():
		return
	var h: Node3D = a["holder"]
	h.global_position = _to_world(at, region)
	h.rotation = Vector3(0.0, RemoteFacing.yaw_of(heading, float(a["front"])), 0.0)

func show(name: String, shown: bool) -> void:
	var a: Dictionary = _actors.get(name, {})
	if not a.is_empty():
		(a["holder"] as Node3D).visible = shown

## The action words' types (*ANI_EMOTION01 is 50, READ).
const ACTIONS := {"*ANI_EMOTION01": 50}

func play(name: String, action: String, speed: float) -> void:
	var a: Dictionary = _actors.get(name, {})
	var type := int(ACTIONS.get(action, -1))
	if a.is_empty() or type < 0:
		print("SCENE: %s cannot play %s" % [name, action])
		return
	var clip: BanReader.ParsedAnimation = SkinnedBsrAssembler.animation_for(world._data_pk2, a["assembled"], type) \
		if a.has("assembled") else world._body_animation_for(a["body"], type, a["group"])
	if clip != null:
		var s: float = world._play_once(a["skeleton"], at_speed(clip, speed), false, FADE_S)
		print("SCENE: %s plays %s for %.2f s" % [name, action, s])

func release(name: String) -> void:
	var a: Dictionary = _actors.get(name, {})
	if not a.is_empty():
		(a["holder"] as Node3D).queue_free()
		_actors.erase(name)

# --- Helpers ------------------------------------------------------------------

## `clip` played `speed` times as fast: its keys' times stretched.
static func at_speed(clip: BanReader.ParsedAnimation, speed: float) -> BanReader.ParsedAnimation:
	if speed <= 0.0 or is_equal_approx(speed, 1.0):
		return clip
	var out := BanReader.ParsedAnimation.new()
	out.animation_name = clip.animation_name
	out.authored_fps = clip.authored_fps
	out.cyclic = clip.cyclic
	out.bones = clip.bones
	out.duration_ms = roundi(clip.duration_ms / speed)
	var times := PackedInt32Array()
	for t in clip.key_times:
		times.append(roundi(t / speed))
	out.key_times = times
	return out

func _to_world(at: Vector3, region: int) -> Vector3:
	return world._region_point_world(region, at, 0.0)

func _hold(name: String) -> Node3D:
	var h := Node3D.new()
	h.name = "Actor_" + name.validate_node_name().replace("*", "")
	root.add_child(h)
	return h

## A creatable body on its own holder, standing in its weapon's idle. Its
## front is -Z on a node whose front is +Z, as every player's.
func _stand(name: String, skel: Skeleton3D, body: String, group: String) -> Node3D:
	var h := _hold(name)
	skel.rotation.y = PI
	BodyMirror.apply(skel)
	h.add_child(skel)
	_actors[name] = {"holder": h, "skeleton": skel, "body": body, "group": group, "front": 0.0}
	world._animate_skeleton(skel, world._body_animation_for(body, BsrReader.AnimationEntry.TYPE_STAND, group))
	return h
