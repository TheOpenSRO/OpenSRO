extends SceneTree

## Round 1064: what a guild uses in its fortress's war (FortItemUse).

var _bad := 0

func _initialize() -> void:
	await process_frame
	_run()
	print("fort_item_use_test: %s" % ("PASS" if _bad == 0 else "FAIL (%d)" % _bad))
	quit(0 if _bad == 0 else 1)

func _check(ok: bool, what: String) -> void:
	if not ok:
		_bad += 1
		print("FAIL: ", what)

func _run() -> void:
	var use = load("res://scripts/world/fort_item_use.gd")
	var kinds := {[3, 6]: use.Kind.POINT, [3, 9]: use.Kind.POINT, [3, 8]: use.Kind.SITE, [1, 10]: use.Kind.TARGET,
		[6, 2]: use.Kind.TARGET, [3, 11]: use.Kind.HERE, [6, 1]: use.Kind.NONE, [3, 1]: use.Kind.NONE}
	for k in kinds:
		_check(use.kind_of(PackedInt32Array([3, 3, k[0], k[1]])) == kinds[k], "3/3/%d/%d" % [k[0], k[1]])
	_check(use.kind_of(PackedInt32Array([3, 1, 3, 6])) == use.Kind.NONE, "another item")
	_check(use.asks(6) and use.asks(7) and not use.asks(9), "a guard and a tablet ask first, a flag does not")
	var body: PackedByteArray = use.point_body(3, 25000, Vector3(1.5, 2.0, 1900.0))
	_check(body.size() == 18 and body.decode_u32(0) == 3 and body.decode_u16(4) == 25000 and body.decode_float(6) == 1.5
		and body.decode_float(14) == 1900.0, "a point's body")
	_check(use.site_body(1, 265) == PackedByteArray([1, 0, 0, 0, 9, 1, 0, 0]), "a place's body")

	var sw = load("res://scripts/world/structure_world.gd")
	var site: Dictionary = sw.build_site_of("1\t109\tSTRUCTURE_POS_JA_BARRICADE_01\tBARRICADE\t2\t0\t0\t0\t0\tSTRUCTURE_BARRICADE_05\tINS_FORT_JA")
	_check(site.get("zone") == 109 and site.get("fortress") == 1 and not site.get("camp") and site.get("code") == "STRUCTURE_BARRICADE_05", "a barricade's place %s" % site)
	site = sw.build_site_of("1\t178\tSTRUCTURE_POS_BJ_HEADQUARTERS_07\tHEADQUARTERS\t1\t0\t0\t0\t0\tSTRUCTURE_HEADQUARTERS_00\tINS_FORT_BJ")
	_check(site.get("fortress") == 6 and site.get("camp"), "a headquarters' place")
	_check(sw.build_site_of("1\t1\tSTRUCTURE_POS_JA_GATE_01\tGATE\t1\t0\t0\t0\t0\tX\tY").is_empty(), "a gate is no building place")
	var line: PackedVector2Array = sw.barricade_line(Vector3(10, 0, 20), 0, "STRUCTURE_BARRICADE_05")
	_check(absf(line[0].distance_to(line[1]) - 500.0) < 0.1, "a barricade's width")

	var net = load("res://scripts/net/fortress_net.gd").new()
	_check(net.handle_info(PackedByteArray([0x82, 1, 7, 0, 0, 0, 9, 0, 0, 0, 2, 0, 65, 66])) and net.guards == {7: [9, "AB"]}, "the guards %s" % net.guards)
	_check(net.handle_info(PackedByteArray([0x82, 0])) and net.guards.is_empty(), "no guards")
