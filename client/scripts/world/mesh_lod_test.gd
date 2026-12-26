extends SceneTree

## Round 1172: the levels of detail of a character's meshes (MeshLod,
## BmsReader.lod_sets), on SYNTHETIC input.
##
##   godot4 --headless --path client --script res://scripts/world/mesh_lod_test.gd

const MeshLod := preload("res://scripts/world/mesh_lod.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	_rule()
	_sets()
	_surface()
	_bodies()
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(1 if _failures > 0 else 0)

func _rule() -> void:
	_check(is_equal_approx(MeshLod.gain(2.0, 1.0), 1.21), "a person's gain is 1.3 - 0.09 x 1")
	_check(is_equal_approx(MeshLod.gain(7.0, 3.0), 1.3 - 0.09 * 10.5), "a giant's gain counts its scale")
	var g := MeshLod.gain(2.0, 1.0)
	var got := []
	for d in [0.0, 165.0, 166.0, 330.0, 331.0, 495.0, 496.0, 661.0, 662.0, 5000.0]:
		got.append(MeshLod.level(d, g))
	_check(got == [0, 0, 1, 1, 2, 2, 3, 3, 4, 4], "a person's levels start at 165.3, 330.6, 495.9, 661.2: %s" % str(got))
	_check(MeshLod.level(5000.0, -0.2) == 0, "a body so big its gain is negative stays full")
	_check(MeshLod.bias(-0.2, 1.0) == MeshLod.ALWAYS_FULL, "and so does its bias")
	# The renderer's test: key x scale x bias / (depth x width at depth 1) <= threshold / width.
	for size: Vector2 in [Vector2(1280, 720), Vector2(3440, 1440)]:
		var fov := 45.0
		var width_at_1: float = 2.0 * tan(deg_to_rad(fov) * 0.5) * size.x / size.y
		var thr := MeshLod.threshold(size, fov) / size.x
		var ok := true
		for scale: float in [1.0, 1.7]:
			var gs := MeshLod.gain(3.0, scale)
			for d in range(10, 1500, 7):
				var drawn := 0
				for k in range(1, 5):
					if MeshLod.STEP * k * scale * MeshLod.bias(gs, scale) / (d * width_at_1) > thr:
						break
					drawn = k
				ok = ok and drawn == MeshLod.level(d, gs)
		_check(ok, "the renderer's choice is the rule's at %s" % str(size))

## A strip of eight vertices, six triangles; the last four can go, each onto
## the one two before it, two triangles each for the last two and one for the
## others.
func _strip(stride: int) -> Array:
	var extra := PackedByteArray()
	var falls := [[-1, 0], [-1, 0], [-1, 0], [-1, 0], [2, 1], [3, 1], [4, 2], [5, 2]]
	for f in falls:
		var at := extra.size()
		extra.resize(at + stride)
		extra.encode_s32(at + stride - 8, f[0])
		extra.encode_s32(at + stride - 4, f[1])
	return [PackedInt32Array([0, 1, 2, 1, 7, 2, 2, 6, 5, 3, 5, 4, 4, 5, 6, 5, 7, 6]), extra]

func _sets() -> void:
	var want := [
		# 7 -> 5: two triangles go, 7 in the second is 5.
		PackedInt32Array([0, 2, 1, 1, 2, 5, 2, 5, 6, 3, 4, 5]),
		# 6 -> 4: two more; 7 -> 5, both still there.
		PackedInt32Array([0, 2, 1, 1, 2, 5]),
		# 5 -> 3: 7 -> 5 -> 3.
		PackedInt32Array([0, 2, 1]),
		# Nothing left: the level before it.
		PackedInt32Array([0, 2, 1]),
	]
	var native := NativeAssets.models()
	for stride in [12, 20]:
		var m := _strip(stride)
		var got := BmsReader.lod_sets_of(m[0], m[1], stride, 4)
		_check(got == want, "a strip's four levels at %d bytes: %s" % [stride, str(got)])
		_check(BmsReader.lod_sets_of(m[0], m[1], stride, 0).is_empty(), "no count, no levels")
		_check(BmsReader.lod_sets_of(m[0], m[1], stride, 9).is_empty(), "a count past the vertices: no levels")
		var bad: PackedByteArray = (m[1] as PackedByteArray).duplicate()
		bad.encode_s32(7 * stride + stride - 8, -1)
		var broken := BmsReader.lod_sets_of(m[0], bad, stride, 4)
		_check(broken.size() == 4 and (broken[0] as PackedInt32Array).size() == 18 and broken[2] == want[2],
			"a corner that leads nowhere: the level before it")
		if native != null and native.has_method("bms_lod_sets"):
			_check(native.call("bms_lod_sets", m[0], m[1], stride, 4) == got, "native: the same levels")
			_check(native.call("bms_lod_sets", m[0], bad, stride, 4) == broken, "native: the same for a broken one")
			_check((native.call("bms_lod_sets", m[0], m[1], stride, 9) as Array).is_empty(), "native: no levels")

func _surface() -> void:
	var mesh := BmsReader.ParsedMesh.new()
	var m := _strip(12)
	mesh.indices = m[0]
	mesh.lod_vertices = 4
	for i in range(8):
		var v := BmsReader.Vertex.new()
		v.position = Vector3(i, i % 2, 0)
		v.normal = Vector3.UP
		v.extra = (m[1] as PackedByteArray).slice(i * 12, i * 12 + 12)
		mesh._vertices.append(v)
	var levels := BmsReader.lods(mesh)
	_check(levels.keys() == [200.0, 400.0, 600.0], "a level that is the one before it is left out: %s" % str(levels.keys()))
	mesh.lod_vertices = 0
	_check(BmsReader.lods(mesh).is_empty(), "a mesh without a count has no levels")
	mesh.lod_vertices = 4
	_check(BmsReader.to_array_mesh(mesh, true).get_surface_count() == 1, "a character's piece is built with them")

func _bodies() -> void:
	var body := Node3D.new()
	var a := MeshInstance3D.new()
	var b := MeshInstance3D.new()
	body.add_child(a)
	a.add_child(b)
	MeshLod.apply(body, 0.0, 1.0)
	_check(is_equal_approx(a.lod_bias, 1.0 / 1.21) and is_equal_approx(b.lod_bias, 1.0 / 1.21), "no Size: a person's, on every mesh")
	MeshLod.apply(body, 7.0, 1.5)
	_check(is_equal_approx(a.lod_bias, 1.0 / ((1.3 - 0.09 * 5.25) * 1.5)), "the model's own scale is taken out again")
	_check(is_equal_approx(float(body.get_meta(MeshLod.GAIN_META)), 1.3 - 0.09 * 5.25), "the gain is kept for the cloth")
	MeshLod.apply(body, 2.0, 1.0, true)
	_check(a.lod_bias == MeshLod.ALWAYS_FULL, "a unique keeps level 0")
	body.free()
