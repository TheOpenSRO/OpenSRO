extends SceneTree

## Round 900: the Free PvP team mark's size and height.
## - EfpEffect.file_scale_of: a "0012"+ file's header f32 is the effect's own
##   scale (READ CEFEffect::vslot_005 c:0xcab470 / vslot_010 c:0xcaa0b0 /
##   FUN_00cabda0), 1 for an older file or a value that is no scale;
## - a template carries it to its effects;
## - AuraModel's ambient effects are drawn at it: the mark's file holds 0.3,
##   so its 30-unit plates draw 9 units and its +20 lift 6, the mark's model
##   at `*` (20 for a player, Size 2) + 10 -- a centre 36 over the feet;
## - the player's own mark and another player's are the same (READ
##   c:0x891250: one FUN_009cf960 call for both); before, the own one was
##   drawn 1.5 times over.
## No game data.
## `godot4 --headless --path client --script res://scripts/effects/free_pvp_mark900_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	process_frame.connect(_run, CONNECT_ONE_SHOT)

func _file(version: String, header: float) -> EfpReader.EfpFile:
	var f := EfpReader.EfpFile.new()
	f.version = version
	f.header_0012 = header
	return f

## A one-plate effect whose template carries `file_scale`.
func _effect(file_scale: float) -> EfpEffect:
	var n := EfpReader.EfpNode.new()
	n.frames = 3
	var ex := EfpReader.EfpCommand.new()
	ex.name = "NormalTimeExtinct"
	n.extinct = ex
	var em := EfpReader.EfpCommand.new()
	em.name = "StaticEmit"
	em.value = {"type": "SEFStaticEmit", "delay": 0, "duration": 1, "interval": 1, "max_live": 1, "per_trigger": 1.0}
	n.emit.append(em)
	var rd := EfpReader.EfpCommand.new()
	rd.name = "RenderPlate"
	n.render = rd
	var vw := EfpReader.EfpCommand.new()
	vw.name = "ViewNone"
	n.view = vw
	n.state = EfpReader.EfpRenderState.new()
	var ref := EfpReader.EfpMeshRef.new()
	ref.textures = PackedStringArray(["missing.ddj"])
	n.meshes.append(ref)
	var t := EfpSim.compile(n)
	t.file_scale = file_scale
	return EfpEffect.from_template(t, func(_p): return null, func(_p): return null, 5)

func _entry(efp: String) -> BsrReader.ParticleEntry:
	var e := BsrReader.ParticleEntry.new()
	e.efp = efp
	e.mode = 1
	e.offset = Vector3.ZERO
	return e

func _run() -> void:
	# The header f32.
	_check(is_equal_approx(EfpEffect.file_scale_of(_file("0012", 0.3)), 0.3), "0012 with 0.3: 0.3")
	_check(is_equal_approx(EfpEffect.file_scale_of(_file("0013", 31.25)), 31.25), "0013 with 31.25: 31.25")
	# NEGATIVE: an older file has no f32 (whatever the field holds), and a
	# value that is no scale is not taken.
	_check(EfpEffect.file_scale_of(_file("0011", 0.3)) == 1.0, "0011: 1")
	_check(EfpEffect.file_scale_of(_file("0012", 0.0)) == 1.0, "0012 with 0: 1")
	_check(EfpEffect.file_scale_of(_file("0012", -2.0)) == 1.0, "0012 with -2: 1")
	_check(EfpEffect.file_scale_of(null) == 1.0, "no file: 1")
	var plain := _effect(0.3)
	_check(is_equal_approx(plain.file_scale, 0.3) and plain.effect_scale == 1.0, "the template hands the file's scale to its effect; the effect's own stays 1")
	plain.free()

	# The mark on two bodies from its rows, as FreePvpUi._deco puts it for
	# 0xB516 (FreePvpUi itself needs NetClient, which a --script run lacks).
	var scales := {"system\\freebattle_red_keep.efp": 0.3, "system\\old.efp": 1.0}
	AuraModel.builder = func(p: String) -> Node3D:
		var t := Node3D.new()
		t.set_meta(AmbientParticles.META_ENTRIES, [[_entry("system\\freebattle_red_keep.efp" if p.contains("freebattle") else "system\\old.efp")]])
		return t
	AuraModel.effect_factory = func(p: String) -> EfpEffect: return _effect(float(scales.get(p, 1.0)))
	AuraModel.star_height_of = func(_h: Node3D) -> float: return GuildWarMark.star_height(2.0)
	var own := Node3D.new()
	own.position = Vector3(5, 2, 7)
	get_root().add_child(own)
	var other := Node3D.new()
	other.position = Vector3(-40, 1, 3)
	other.rotation.y = 1.0
	get_root().add_child(other)
	var marks: Array = []
	for pair in [[own, 1], [other, 3]]:
		var rows := FreePvpNet.effect_rows(FreePvpNet.mark_effect(int(pair[1])), [])
		var ms: Array = []
		for row in rows:
			var m := AuraModel.spawn(String(row["path"]), pair[0], String(row["bone"]), row["offset"])
			if m != null:
				ms.append(m)
		marks.append(ms)
	_check(marks[0].size() == 1 and marks[1].size() == 1, "one model on each body")
	var heights: Array = []
	var sizes: Array = []
	for i in 2:
		if marks[i].size() != 1:
			continue
		var m := marks[i][0] as AuraModel
		var host := own if i == 0 else other
		m._place()
		_check(is_equal_approx(m.global_transform.basis.get_scale().x, 1.0), "%s: the model is not scaled (no own-mark 1.5)" % ["own", "other"][i])
		_check(is_equal_approx(m.global_position.y - host.global_position.y, 30.0), "%s: the model at `*` 20 + 10 = 30 over the feet (%.2f)" % [["own", "other"][i], m.global_position.y - host.global_position.y])
		_check(m.ambient_fx.size() == 1, "%s: its ambient effect plays" % ["own", "other"][i])
		if m.ambient_fx.size() != 1:
			continue
		var fx := m.ambient_fx[0] as EfpEffect
		_check(is_equal_approx(fx.effect_scale, 0.3), "%s: the effect at its file's 0.3" % ["own", "other"][i])
		fx._place()
		var g := fx.global_transform
		_check(is_equal_approx(g.basis.get_scale().y, 0.3), "%s: drawn at 0.3 (anchor %.3f)" % [["own", "other"][i], g.basis.get_scale().y])
		var centre := g * Vector3(0, 20, 0)
		heights.append(centre.y - host.global_position.y)
		sizes.append(30.0 * g.basis.get_scale().x)
		_check(is_equal_approx(centre.y - host.global_position.y, 36.0), "%s: the plates' +20 lands 36 over the feet (%.2f)" % [["own", "other"][i], centre.y - host.global_position.y])
		_check(is_equal_approx(30.0 * g.basis.get_scale().x, 9.0), "%s: a 30-unit plate draws 9" % ["own", "other"][i])
	_check(heights.size() == 2 and is_equal_approx(heights[0], heights[1]) and is_equal_approx(sizes[0], sizes[1]), "own and other: one height and one size")
	# NEGATIVE: an older file's effect on the same model path stays at 1 (the
	# guild war mark's `map\guild\guild_war_mark.efp` is "0011").
	var plainhost := Node3D.new()
	get_root().add_child(plainhost)
	var old := AuraModel.spawn("res\\etc\\old.bsr", plainhost, "*", Vector3(0, 3, 0))
	_check(old != null and old.ambient_fx.size() == 1 and (old.ambient_fx[0] as EfpEffect).effect_scale == 1.0, "an older file's effect stays at 1")
	for ms in marks:
		for m in ms:
			(m as AuraModel).release()
	if old != null:
		old.release()
	own.queue_free()
	other.queue_free()
	plainhost.queue_free()
	AuraModel.effect_factory = Callable()
	AuraModel.star_height_of = Callable()
	AuraModel.reset()
	_finish.call_deferred()

func _finish() -> void:
	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)
