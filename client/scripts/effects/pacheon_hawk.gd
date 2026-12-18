extends AuraModel
class_name PacheonHawk

## READ, CIDPHawk 0xa57280, 0xa56ea0, 0xa56fc0 and 0xa57090. The model
## flies to a point short of the victim, then its own attack animation
## provides the dive. Event 1 displays the hit. Event 100 ends the clip.
## Between strikes it stays near the target for up to five seconds.
enum State { HOME, OUTBOUND, ATTACK, FOLLOW, RETURN }
const SPEED := 100.0 # elapsed milliseconds / 10
const TURN_RATE := 5.0
const SNAP_SQ := 250000.0
const FOLLOW_SECONDS := 5.0

var _state := State.HOME
var _victim: Node3D
var _victim_skel: Skeleton3D
var _follow_left := 0.0
var _standing := Callable()
var _contact := Callable()
var _hit_s := 0.0
var _end_s := 0.0

static func summon(row: Dictionary, owner: Node3D) -> PacheonHawk:
	if BsrEffect.archive == null and not BsrEffect.assembler.is_valid():
		return null
	var bird := PacheonHawk.new()
	bird.name = "PacheonHawk"
	bird.path = row["path"]
	bird.host = owner
	bird.top_level = true
	owner.add_child(bird)
	BsrEffect.preload_path(bird.path)
	bird.global_position = bird._home()
	bird.rotation.y = BsrEffect.host_turn(owner).get_euler().y
	return bird

static func _height(body: Node3D, skel: Skeleton3D) -> float:
	var frame := skel.global_basis if is_instance_valid(skel) and skel.is_inside_tree() else body.global_basis
	return AuraModel.star_offset(body, Vector3.ZERO).y * frame.y.length()

func _home() -> Vector3:
	return host.global_position + Vector3.UP * (_height(host, _skeleton()) + 1.0)

func strike(target: Node3D, standing: Callable = Callable()) -> void:
	if not is_instance_valid(target) or not target.is_inside_tree():
		return
	_land()
	_victim = target
	_standing = standing
	_victim_skel = SkillEffects.skeleton_of(target)
	_follow_left = FOLLOW_SECONDS
	_state = State.OUTBOUND
	if model != null:
		_play(BsrReader.AnimationEntry.TYPE_RUN)

## Only presentation waits for the clip. A late result, missing model or
## unrecognized target falls through to the ordinary immediate display.
func on_contact(target: Node3D, show: Callable) -> bool:
	if model == null or target != _victim or _contact.is_valid() or is_queued_for_deletion():
		return false
	if _state != State.OUTBOUND and not (_state == State.ATTACK and (model as BsrEffect)._t < _hit_s):
		return false
	_contact = show
	return true

func _land() -> void:
	var show := _contact
	_contact = Callable()
	if show.is_valid() and _valid_target():
		show.call()

func _valid_target() -> bool:
	return is_instance_valid(_victim) and _victim.is_inside_tree() and not _victim.is_queued_for_deletion() \
		and not _victim.has_meta("death_begun") and (not _standing.is_valid() or _standing.call())

func release() -> void:
	_land()
	super.release()

func _play(action: int) -> void:
	var bird := model as BsrEffect
	var anim := BsrEffect._clip(bird.assembled, action)
	if anim == null:
		if action == BsrReader.AnimationEntry.TYPE_ATTACK:
			_land()
			_state = State.FOLLOW
			_play(BsrReader.AnimationEntry.TYPE_STAND)
		return
	bird.clips.clear()
	bird.clips.append([anim, anim.cyclic])
	bird._t = 0.0
	bird._pose()
	if action == BsrReader.AnimationEntry.TYPE_ATTACK:
		var entry := bird.assembled.parsed.animation_entry_for(action, "default")
		var ms := entry.first_event_time(BsrReader.AnimationEntry.EVENT_HIT)
		_end_s = anim.duration_seconds()
		_hit_s = clampf(float(ms) / 1000.0, 0.0, _end_s)

func _face(direction: Vector3, delta: float) -> void:
	if not Vector2(direction.x, direction.z).is_zero_approx():
		rotation.y = rotate_toward(rotation.y, atan2(-direction.x, -direction.z), delta * TURN_RATE)

func _return_home() -> void:
	_contact = Callable()
	_standing = Callable()
	_victim = null
	_victim_skel = null
	_state = State.RETURN
	_play(BsrReader.AnimationEntry.TYPE_RUN)

func _process(delta: float) -> void:
	if not is_instance_valid(host):
		queue_free()
		return
	if model == null:
		var cache := BsrEffect.templates()
		cache.poll()
		if not cache.has(path):
			return
		model = BsrEffect.spawn(path, {"parent": self, "local": true, "until_freed": true})
		if model == null:
			queue_free()
			return
		if _state == State.OUTBOUND:
			_play(BsrReader.AnimationEntry.TYPE_RUN)
	if _state == State.HOME:
		global_position = _home()
		var skel := _skeleton()
		var facing := skel.global_basis if skel != null and skel.is_inside_tree() else host.global_basis
		_face(-facing.z, delta)
		return
	if _state != State.RETURN and not _valid_target():
		_return_home()
	if _state == State.RETURN:
		var home := _home()
		_face(home - global_position, delta)
		global_position = global_position.move_toward(home, SPEED * delta)
		if global_position.is_equal_approx(home):
			_state = State.HOME
			_play(BsrReader.AnimationEntry.TYPE_STAND)
		return
	if _state == State.ATTACK:
		var elapsed := (model as BsrEffect)._t
		if elapsed >= _hit_s:
			_land()
		if elapsed >= _end_s:
			_state = State.FOLLOW
			_play(BsrReader.AnimationEntry.TYPE_STAND)
		return
	var direction := _victim.global_position - global_position
	direction.y = 0
	if direction.is_zero_approx():
		direction = Vector3.BACK
	if not is_instance_valid(_victim_skel) or _victim_skel.is_queued_for_deletion():
		_victim_skel = SkillEffects.skeleton_of(_victim)
	var goal := _victim.global_position - direction.normalized() * 10.0
	goal.y += _height(_victim, _victim_skel) + 9.0
	if _state == State.OUTBOUND:
		_face(goal - global_position, delta)
		if global_position.distance_squared_to(goal) > SNAP_SQ:
			global_position = goal
	else:
		_face(direction, delta)
		_follow_left -= delta
		if _follow_left <= 0.0:
			_return_home()
			return
	global_position = global_position.move_toward(goal, SPEED * delta)
	if _state == State.OUTBOUND and global_position.is_equal_approx(goal):
		_state = State.ATTACK
		_play(BsrReader.AnimationEntry.TYPE_ATTACK)
