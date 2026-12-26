class_name MonsterShapes
extends RefCounted
## Characters in a monster's shape (round 1152, the Rogue's Mask of the
## Monster): the server's 0x3207 there, a disguise naming a monster's row here
## (server session/monstermask.go monsterShape).
##
## OURS: the character's own body stays under the shape, hidden, with its
## equipment, clips and effects going on as ever; the monster's model stands
## in its place and takes the loop of what the character does. So the end of
## the shape only shows the body again, and nothing that dresses or moves a
## character has to know of it. Skill clips go to the monster's model
## (World3D._deco_body_of).

const PREFIX := "MOB_"
## The mask skills' code, and how far off they take a corpse (the server's
## maskReach). The text is OURS.
const MASK_SKILL := "SKILL_EU_ROG_TRANSFORMA_MASK_"
const REACH := 100.0
const NO_CORPSE_TEXT := "There is no dead monster near enough for the mask."

class Shape:
	var code := ""
	var key := ""
	var assembled: SkinnedBsrAssembler.AssembledCharacter
	var hidden: Skeleton3D
	var action := -1
	var height := 0.0

var _world: Node
var _shapes := {} # character id -> Shape

func _init(world: Node) -> void:
	_world = world

## The monster a disguise names, "" for another player's look or none.
static func code_of(snap: WorldNet.EntitySnapshot) -> String:
	return snap.gender if snap != null and snap.gender.begins_with(PREFIX) else ""

## The loop for what a character does.
static func action_for(moving: bool, walking: bool) -> int:
	if not moving:
		return BsrReader.AnimationEntry.TYPE_STAND
	return BsrReader.AnimationEntry.TYPE_WALK if walking else BsrReader.AnimationEntry.TYPE_RUN

## The nearest of `at` {id: ground point} within REACH of `from`, -1 for none.
static func nearest(at: Dictionary, from: Vector2) -> int:
	var best := -1
	var left := REACH
	for id in at:
		var d := from.distance_to(at[id])
		if d <= left:
			best = int(id)
			left = d
	return best

func has(uid: int) -> bool:
	return _shapes.has(uid)

## The monster uid stands as, "" for none.
func code_for(uid: int) -> String:
	var s: Shape = _shapes.get(uid)
	return s.code if s != null else ""

## How high uid's name stands over its shape, 0 for no shape (round 1163).
func height_of(uid: int) -> float:
	var s: Shape = _shapes.get(uid)
	return s.height if s != null else 0.0

## The model uid is drawn as, null for its own.
func assembled_of(uid: int) -> SkinnedBsrAssembler.AssembledCharacter:
	var s: Shape = _shapes.get(uid)
	if s == null or s.assembled == null or not is_instance_valid(s.assembled.skeleton):
		return null
	return s.assembled

## Once a frame, after the characters moved: the shapes the buffs ask for
## (BuffRoster.shapes) are put on, their loops follow, and one no longer asked
## for comes off.
func step(wanted: Dictionary) -> void:
	if wanted.is_empty() and _shapes.is_empty():
		return
	for uid in _shapes.keys():
		if String(wanted.get(uid, "")) != (_shapes[uid] as Shape).code:
			_take_off(uid)
	for uid in wanted:
		_keep(int(uid), String(wanted[uid]))

func _keep(uid: int, code: String) -> void:
	var on: Dictionary = _world.shape_host(uid)
	if on.is_empty():
		_take_off(uid) # out of view
		return
	var s: Shape = _shapes.get(uid)
	if s == null:
		s = Shape.new()
		s.code = code
		_shapes[uid] = s
	if s.assembled == null or not is_instance_valid(s.assembled.skeleton):
		s.assembled = _world.shape_model(code)
		if s.assembled == null:
			return # still being put together: the own body stands meanwhile
		s.action = -1
		s.height = _world.shape_height(code)
		_world.shape_plate(uid)
		print("MonsterShapes: %d stands as %s" % [uid, code])
	var skel := s.assembled.skeleton
	var node: Node3D = on["node"]
	if skel.get_parent() != node:
		if skel.get_parent() != null:
			skel.get_parent().remove_child(skel)
		node.add_child(skel)
	# A redress builds a new body: it is the one to hide.
	var own: Skeleton3D = on["skeleton"]
	if s.hidden != own:
		s.hidden = own
	own.visible = false
	var action := action_for(bool(on["moving"]), bool(on["walking"]))
	if action != s.action:
		s.action = action
		_world.shape_loop(s.assembled, action)

func _take_off(uid: int) -> void:
	var s: Shape = _shapes.get(uid)
	if s == null:
		return
	_shapes.erase(uid)
	if s.hidden != null and is_instance_valid(s.hidden):
		s.hidden.visible = true
	if s.assembled != null and is_instance_valid(s.assembled.skeleton):
		s.assembled.skeleton.queue_free()
	_world.shape_plate(uid)
