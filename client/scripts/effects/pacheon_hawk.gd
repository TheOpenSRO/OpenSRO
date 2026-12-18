extends AuraModel
class_name PacheonHawk

## MEASURED: all five bow summons have a skill ACT_L AT_ONE_FOLLOW model
## and a looping default/0. Offensive birds also have a default/2 attack.
## Keep the skinned model for the buff's lifetime, even though a one-shot
## decoration would normally expire. The buff owns the carrier so ending
## the buff or removing the body releases both the bird and its movement.
var _flight_s := 0.0
var _goal := Vector3.ZERO
var _victim: Node3D
var _strike_pending := false

static func summon(row: Dictionary, owner: Node3D) -> PacheonHawk:
	if BsrEffect.archive == null and not BsrEffect.assembler.is_valid():
		return null
	var bird := PacheonHawk.new()
	bird.name = "PacheonHawk"
	bird.path = row["path"]
	bird.host = owner
	bird.bone = row["bone"]
	bird.offset = row["offset"]
	bird.top_level = true
	owner.add_child(bird)
	BsrEffect.preload_path(bird.path)
	bird._place()
	return bird

func strike(target: Node3D) -> void:
	if not is_instance_valid(target) or not target.is_inside_tree():
		return
	_victim = target
	_goal = _aim(target)
	_strike_pending = true

static func _aim(target: Node3D) -> Vector3:
	return SkillEffects.bone_point(target, "Bip01 Spine", Vector3.ZERO)

func _process(_delta: float) -> void:
	if not is_instance_valid(host):
		queue_free()
		return
	_place()
	if model == null:
		var cache := BsrEffect.templates()
		cache.poll()
		if not cache.has(path):
			return
		model = BsrEffect.spawn(path, {"parent": self, "local": true, "until_freed": true})
		if model == null:
			queue_free()
			return
	var bird := model as BsrEffect
	if _strike_pending:
		_strike_pending = false
		var attack := BsrEffect._clip(bird.assembled, BsrEffect.TYPE_TARGET)
		if attack != null:
			_flight_s = attack.duration_seconds()
			# Preserve the idle loop, replace a previous one-shot.
			if not bird.clips.is_empty() and not bird.clips.back()[1]:
				bird.clips.pop_back()
			bird.clips.append([attack, false])
			bird._t = 0.0
	if _flight_s <= 0.0 or bird._t >= _flight_s:
		return
	# OURS: use the clip's own dive and return, with a smooth excursion
	# to the victim at mid-clip. Keep tracking a moving owner as it returns.
	var t := bird._t / _flight_s
	if t <= 0.5 and is_instance_valid(_victim) and _victim.is_inside_tree():
		_goal = _aim(_victim)
	var home := global_position
	var dir := _goal - home
	dir.y = 0.0
	var weight := sin(PI * t)
	weight *= weight
	if not dir.is_zero_approx():
		var facing := Basis.looking_at(dir.normalized(), Vector3.UP)
		var turn := global_basis.orthonormalized().slerp(facing, weight)
		global_basis = turn.scaled(global_basis.get_scale())
	global_position = home.lerp(_goal, weight)
