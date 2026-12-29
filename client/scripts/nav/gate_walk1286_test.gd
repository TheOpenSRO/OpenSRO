extends SceneTree

## Round 1286: a shut gate stops the walk at its own cells (NavWalk.stops; the
## server's internal/navmesh/gate1286_test.go has the same cases).
var _failed := false
var _asked := ""

func _check(ok: bool, what: String) -> void:
	if not ok:
		_failed = true
		print("FAIL: ", what)

func _edge(v0: int, v1: int, from: int, to: int, flags: int) -> BmsReader.CollisionEdge:
	var e := BmsReader.CollisionEdge.new()
	e.v0 = v0
	e.v1 = v1
	e.cell_from = from
	e.cell_to = to
	e.flags = flags
	return e

## A 300 x 100 road at 800/800 over flat ground, whose middle third (cells 2 and
## 3) is the event "Gate_1"; with `event`, only its seam at x 900 is.
func _road(event := 0) -> NavGraph:
	var cm := BmsReader.CollisionMesh.new()
	cm.events.append("other")
	cm.events.append("Gate_1")
	for i in 8:
		var v := BmsReader.CollisionVertex.new()
		v.position = Vector3(i / 2 * 100.0, 5, i % 2 * 100.0)
		cm.vertices.append(v)
	for i in 6:
		var a := i / 2 * 2
		var c := BmsReader.CollisionCell.new()
		c.a = a
		c.b = a + 2 + i % 2
		c.c = a + 3 - i % 2 * 2
		c.event = 0xc1 if event == 0 and (i == 2 or i == 3) else 0
		cm.cells.append(c)
	var no := BmsReader.NO_CELL
	for a in [0, 2, 4]:
		cm.outline_edges.append(_edge(a, a + 2, a, no, 0))
		cm.outline_edges.append(_edge(a + 1, a + 3, a + 1, no, 0))
		cm.internal_edges.append(_edge(a, a + 3, a, a + 1, 4))
		if a > 0:
			cm.internal_edges.append(_edge(a, a + 1, a - 2, a + 1, 4))
			if a == 2:
				cm.internal_edges[-1].event = event
	cm.outline_edges.append(_edge(0, 1, 1, no, 0))
	cm.outline_edges.append(_edge(6, 7, 4, no, 0))
	var region := NvmReader.ParsedRegion.new()
	region.heights.resize(NvmReader.HEIGHT_COUNT)
	region.heights.fill(0.0)
	var cell := NvmReader.Cell.new()
	cell.rect_max = Vector2(1920, 1920)
	cell.object_indices.append(0)
	region.cells.append(cell)
	for i in NvmReader.TILE_COUNT:
		region.tiles.append(NvmReader.Tile.new())
	var placed: Array[NavGraph.PlacedObject] = [NavGraph.place(cm, 0, Vector3(800, 0, 800), 0)]
	return NavGraph.build(region, placed)

func _walk(g: NavGraph, from: Vector3, to: Vector2) -> Dictionary:
	var at := from
	var on := 0 if from.y > 0.0 else NavGraph.ON_TERRAIN
	var rec: NavWalk.Rec = null
	for i in 400:
		var way := to - Vector2(at.x, at.z)
		if way.length() < 0.01:
			break
		var s := g.step_tracked(at, way.limit_length(1.0), on, rec)
		at = s.position
		on = s.standing_on
		rec = s.rec
		if s.blocked:
			return {"at": at, "blocked": true}
	return {"at": at, "blocked": false}

func _gate(event: String, inward: bool) -> bool:
	_asked = event
	return event == "gate_1" and inward

## A closed door is neither entered nor left (round 1288).
func _door(event: String, _inward: bool) -> bool:
	return event == "gate_1"

## What keeps everybody out, by its record's state.
func _states() -> void:
	var sw = load("res://scripts/world/structure_world.gd").new(null)
	sw._zones_read = true
	sw._zone_names = {5: "pos_a", 6: "pos_b"}
	var rec := StructureSpawnNet.Record.new()
	rec.uid = 1
	rec.siege = SiegeStructNet.Record.new()
	rec.siege.struct_id = 5
	sw.records = {1: rec}
	for c in [[3, 0, true], [3, SiegeStructNet.STATE_OPEN, false], [3, SiegeStructNet.STATE_BROKEN, false], [SiegeStructNet.BARRICADE, 0, true],
			[1, 0, true], [2, SiegeStructNet.STATE_BROKEN, true], [4, 0, true], [SiegeStructNet.HEADQUARTERS, 0, true], [SiegeStructNet.FLAG, 0, false]]:
		rec.kind = StructureSpawnNet.KIND_SIEGE + c[0]
		rec.siege.state = c[1]
		_check(sw.shuts("pos_a") == c[2] and not sw.shuts("pos_a", false) and not sw.shuts("pos_b"), "kind %d in state %d" % [c[0], c[1]])
	rec.siege = null
	rec.kind = StructureSpawnNet.KIND_EVENT
	rec.zone_id = 6
	rec.state = StructureSpawnNet.STATE_DRAWN
	_check(sw.shuts("pos_b") and sw.shuts("pos_b", false) and not sw.shuts("pos_a"), "a door that stands")
	rec.state = StructureSpawnNet.STATE_REMOVED
	_check(not sw.shuts("pos_b"), "a door that is gone")

func _initialize() -> void:
	await process_frame
	var table := NavGraph.zones_of_table("JMXVOBJI1000\r\n2\r\n0x4447ac01 0x00000000 71 68 0x0 0x0 0x0 0x0 \"POS_A\"\r\n0xffff0001 0x0 1 128 0x0 0x0 0x0 0x0 \"POS_B\"\r\n".to_ascii_buffer())
	_check(table == {0x4447ac01: "pos_a"}, "the placed objects' zones: %s" % table)
	for c in [["Pos_Gate_01_r90", "", "pos_gate_01"], ["pos_gate_01_r270", "pos_a", "pos_gate_01"], ["EVENT", "pos_a", "pos_a"],
			["GATE_JINSI_OUT", "", "gate_jinsi_out"], ["start_pos_1", "", "start_pos_1"], ["_r1", "", "_r1"]]:
		_check(NavGraph.zone_of(c[0], c[1]) == c[2], "the zone of %s: %s" % [c[0], NavGraph.zone_of(c[0], c[1])])
	_states()
	var g := _road()
	for c in [
		["along the road", Vector3(850, 5, 850), Vector2(950, 850), 900.0, true, true],
		["back along it", Vector3(1050, 5, 860), Vector2(950, 860), 1000.0, true, true],
		["open", Vector3(850, 5, 850), Vector2(950, 850), 950.0, false, false],
		["from inside, out", Vector3(950, 5, 850), Vector2(1050, 850), 1050.0, true, false],
		["inside, over its two cells", Vector3(910, 5, 890), Vector2(990, 810), 990.0, true, false],
		["beside it", Vector3(810, 5, 850), Vector2(890, 850), 890.0, true, false],
	]:
		NavWalk.gates = _gate if c[4] else func(_n: String, _i: bool) -> bool: return false
		var r := _walk(g, c[1], c[2])
		_check(r.blocked == c[5] and absf(r.at.x - c[3]) < 1.3, "%s: %s" % [c[0], r])
	_check(_asked == "gate_1", "asked for %s" % _asked)
	NavWalk.gates = _door
	for c in [[Vector3(950, 5, 850), Vector2(1050, 850), 1000.0], [Vector3(950, 5, 850), Vector2(850, 850), 900.0]]:
		var r := _walk(g, c[0], c[1])
		_check(r.blocked and absf(r.at.x - c[2]) < 1.3, "out of a closed door: %s" % r)
	_check(not _walk(g, Vector3(910, 5, 890), Vector2(990, 810)).blocked, "about in a door")
	NavWalk.gates = _gate
	var side := _walk(g, Vector3(950, 0, 780), Vector2(950, 850))
	_check(side.blocked and side.at.z <= 800.0 and side.at.z > 798.0, "from the field over the side: %s" % side)
	for c in [[0xc1, 850.0, 950.0, true], [0xc1, 950.0, 850.0, false], [0x81, 850.0, 950.0, false]]:
		var r := _walk(_road(c[0]), Vector3(c[1], 5, 850), Vector2(c[2], 850))
		_check(r.blocked == c[3], "the edge's event %x from %s: %s" % [c[0], c[1], r])
	NavWalk.gates = Callable()
	_check(not _walk(g, Vector3(850, 5, 850), Vector2(950, 850)).blocked, "nothing to ask")
	print("gate_walk1286_test: %s" % ("failed" if _failed else "ok"))
	quit(1 if _failed else 0)
