extends SceneTree

## Holds ObjectTemplateCache.clone to Node.duplicate() over the archives' own
## map objects (object.ifo): every stored property of every node, compared by
## value (resources by identity). Run on the render box, never committed output:
##
##   client/tools/remote_godot.sh script res://tools/object_clone_parity.gd -- --pk2-dir=/opt/sro-files/client [--part=I/N]

var _fails := 0
var _props := 0
var _nodes := 0

func _init() -> void:
	var dir := "/opt/sro-files/client"
	var part := 0
	var parts := 1
	for a in OS.get_cmdline_user_args():
		if a.begins_with("--pk2-dir="):
			dir = a.substr(10)
		elif a.begins_with("--part="):
			part = int(a.substr(7).get_slice("/", 0))
			parts = maxi(1, int(a.get_slice("/", 1)))
	var data := Pk2Reader.open(dir.path_join("Data.pk2"))
	var map := Pk2Reader.open(dir.path_join("Map.pk2"))
	var table := ObjidxReader.parse(map.read_file(ObjectLoader.find_file(map, "object.ifo")))
	var paths := {}
	for entry in table.entries:
		if entry != null:
			paths[entry.path.to_lower()] = true
	var at := 0
	var plain := 0
	var other := 0
	var usec := [0, 0]
	for path: String in paths:
		at += 1
		if at % parts != part:
			continue
		var node := ObjectLoader.load_object(data, path, {})
		if node == null:
			continue
		if not ObjectTemplateCache.is_plain(node):
			other += 1
			node.free()
			continue
		plain += 1
		var t := Time.get_ticks_usec()
		var a := node.duplicate()
		usec[0] += Time.get_ticks_usec() - t
		t = Time.get_ticks_usec()
		var b := ObjectTemplateCache.clone(node)
		usec[1] += Time.get_ticks_usec() - t
		_same(path, a, b)
		a.free()
		b.free()
		node.free()
	print("CLONE PARITY %s: %d mismatches; %d models copied, %d left to duplicate(), %d nodes, %d properties; duplicate %d us, clone %d us a model" % [
		"PASS" if _fails == 0 and plain > 0 else "FAIL", _fails, plain, other, _nodes, _props, usec[0] / maxi(plain, 1), usec[1] / maxi(plain, 1)])
	quit(0 if _fails == 0 and plain > 0 else 1)

func _same(path: String, a: Node, b: Node) -> void:
	_nodes += 1
	if a.get_class() != b.get_class() or a.get_child_count() != b.get_child_count() or a.name != b.name:
		_fail("%s: node %s %s / %s %s" % [path, a.get_class(), a.name, b.get_class(), b.name])
		return
	for p in a.get_property_list():
		if not (int(p["usage"]) & PROPERTY_USAGE_STORAGE):
			continue
		_props += 1
		var x: Variant = a.get(p["name"])
		var y: Variant = b.get(p["name"])
		if typeof(x) != typeof(y) or x != y:
			_fail("%s: %s.%s %s / %s" % [path, a.get_class(), p["name"], x, y])
	for i in a.get_child_count():
		_same(path, a.get_child(i), b.get_child(i))

func _fail(msg: String) -> void:
	_fails += 1
	if _fails <= 12:
		print("FAIL " + msg)
