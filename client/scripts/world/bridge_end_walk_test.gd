extends SceneTree

## Round 1191: a player walking over a bridge whose end runs a little under
## its road (Hotan's east gate), through World3D's own walk and its lift out of
## the ground, on synthetic data:
##   - the walk crosses the deck, whether or not it stops on its end;
##   - a player under the deck whom the server has on it is put on it at the
##     server's second word, not its first.
## `godot4 --headless --path client --script res://scripts/world/bridge_end_walk_test.gd`

const ROAD := 2.0
const BANK := -200.0

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## A deck at 0 from x 273 to 500; the road at 2 ends at x 320, the bank under it.
func _graph() -> NavGraph:
	var r := NvmReader.ParsedRegion.new()
	r.heights.resize(NvmReader.HEIGHT_COUNT)
	for i in range(NvmReader.HEIGHT_COUNT):
		r.heights[i] = ROAD if i % 97 <= 16 else BANK
	var cell := NvmReader.Cell.new()
	cell.rect_max = Vector2(1920.0, 1920.0)
	cell.object_indices = [0]
	r.cells.append(cell)
	for _i in range(NvmReader.TILE_COUNT):
		var t := NvmReader.Tile.new()
		t.cell_index = 0
		r.tiles.append(t)
	var mesh := BmsReader.CollisionMesh.new()
	for p in [Vector3(0, 0, 0), Vector3(227, 0, 0), Vector3(227, 0, 100), Vector3(0, 0, 100)]:
		var v := BmsReader.CollisionVertex.new()
		v.position = p
		mesh.vertices.append(v)
	for tri in [[0, 1, 2], [0, 2, 3]]:
		var c := BmsReader.CollisionCell.new()
		c.a = tri[0]
		c.b = tri[1]
		c.c = tri[2]
		mesh.cells.append(c)
	for e in [[0, 1, 0, 3], [1, 2, 0, 0], [2, 3, 1, 3], [3, 0, 1, 0]]:
		mesh.outline_edges.append(_edge(e[0], e[1], e[2], BmsReader.NO_CELL, e[3]))
	mesh.internal_edges.append(_edge(0, 2, 0, 1, 4))
	var placed: Array[NavGraph.PlacedObject] = [NavGraph.place(mesh, 0, Vector3(273, 0, 200), 0.0)]
	return NavGraph.build(r, placed)

func _edge(v0: int, v1: int, from: int, to: int, flags: int) -> BmsReader.CollisionEdge:
	var e := BmsReader.CollisionEdge.new()
	e.v0 = v0
	e.v1 = v1
	e.cell_from = from
	e.cell_to = to
	e.flags = flags
	return e

func _make_world() -> Node:
	var sub := GDScript.new()
	sub.source_code = "\n".join(PackedStringArray([
		"extends \"res://scripts/World3D.gd\"",
		"func _ready() -> void:", "\tpass",
		"func _physics_process(_delta: float) -> void:", "\tpass",
		"func _process(_delta: float) -> void:", "\tpass",
		"func _exit_tree() -> void:", "\tpass", ""]))
	_check(sub.reload() == OK and sub.can_instantiate(), "a subclass of World3D.gd compiles")
	var world: Node = (load("res://scenes/World3D.tscn") as PackedScene).instantiate()
	world.set_script(sub)
	root.add_child(world)
	var group := Node3D.new()
	world.add_child(group)
	(world.get("_grid") as RegionGridState).add_nav_graph(0, 0, _graph(), group)
	# The road as the terrain rays see it.
	var body := StaticBody3D.new()
	body.collision_layer = int((world.get_script() as GDScript).get_base_script().get_script_constant_map()["TERRAIN_ONLY_COLLISION_MASK"])
	var shape := CollisionShape3D.new()
	var box := BoxShape3D.new()
	box.size = Vector3(320, 10, 400)
	shape.shape = box
	shape.position = Vector3(160, ROAD - 5.0, 250)
	body.add_child(shape)
	world.add_child(body)
	return world

## One tick of the walk and the lift, as _physics_process runs them.
func _walk(world: Node, player: Node3D, until_x: float) -> void:
	for _i in range(1200):
		if player.position.x >= until_x:
			return
		player.set("velocity", Vector3(50, 0, 0))
		world.call("_move_on_nav_graph", 1.0 / 60.0)
		world.call("_recover_if_below_terrain")

func _initialize() -> void:
	create_timer(60.0).timeout.connect(func() -> void:
		print("FAIL the suite never reported (a script error stopped it)")
		quit(1))
	await process_frame
	var world := _make_world()
	await physics_frame
	await physics_frame
	var player: Node3D = world.get("player")
	player.position = Vector3(300, ROAD - 3.0, 250)
	world.call("_recover_if_below_terrain")
	_check(player.position.y > ROAD - 0.1, "a player under the ground is still lifted onto it (y %.2f)" % player.position.y)
	player.position = Vector3(260, ROAD, 250)
	_walk(world, player, 290.0)
	_check(int(world.get("_nav_footing")) == 0 and absf(player.position.y) < 0.01,
		"on the bridge's end under the road the player stays on the bridge (y %.2f)" % player.position.y)
	# A stop there: the server's word puts the player where the walk has it.
	player.position = world.call("_ground_on_walk_surface", player.position)
	_walk(world, player, 450.0)
	_check(int(world.get("_nav_footing")) == 0 and absf(player.position.y) < 0.01 and player.position.x >= 450.0,
		"and walks on over the bank (%s)" % str(player.position))
	# Under the bridge, and the server on it.
	player.position = Vector3(400, BANK, 250)
	player.set("velocity", Vector3.ZERO)
	world.call("_move_on_nav_graph", 1.0 / 60.0)
	var first: Vector3 = world.call("_ground_on_walk_surface", Vector3(400, 0, 250))
	_check(absf(first.y - BANK) < 0.01, "the server's first word above is taken for a guess (y %.2f)" % first.y)
	player.position = first
	var again: Vector3 = world.call("_ground_on_walk_surface", Vector3(401, 0, 250))
	_check(absf(again.y) < 0.01 and int(world.get("_nav_footing")) == 0, "its second puts the player on the bridge (y %.2f)" % again.y)
	root.remove_child(world)
	world.free()
	print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
	quit(0 if _failures == 0 else 1)
