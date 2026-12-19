extends SceneTree

var errors := 0
var ground := GroundItems.new()
var scan := PetPickup.new()
var pos := Vector3(100, 1500, 200)

func _check(ok: bool, what: String) -> void:
	if ok:
		print("ok  " + what)
	else:
		printerr("FAIL  " + what)
		errors += 1

func _add(id: int, dx: float, dz: float, gold := true) -> void:
	var s := GroundItemsNet.Snapshot.new()
	s.id = id
	s.x = pos.x + dx
	s.y = 0.0
	s.z = pos.z + dz
	s.gold = gold
	ground._items[id] = s

func _next(now: int, uid := 9) -> int:
	return scan.next(uid, pos, ground, func(s): return s.gold, now)

func _remove(id: int) -> void:
	ground._items.erase(id)
	scan.removed(id)

func _initialize() -> void:
	_add(1, 3, 4)
	_add(2, 300, 400)
	_add(3, 300, 401)
	_add(4, 1, 0, false)
	_check(_next(0) == 1, "nearby gold at placeholder height, nearer filtered item ignored")
	_check(_next(1) == -1, "only one order in flight")
	_check(_next(2, 10) == 2, "second pet skips assigned drop and includes radius boundary")
	scan.cancel(10)
	scan.refused(9, 1, GroundItemsNet.ERR_BUSY, 10)
	_check(_next(11) == 2, "busy nearest drop does not starve the next drop")
	scan.refused(9, 1, 0x189c, 12)
	_remove(1)
	_check(_next(13) == -1, "stale reply and stale removal cannot release newer order")
	_remove(2)
	_check(_next(14) == -1, "outside horizontal radius")
	_add(5, 4, 6)
	_check(_next(100) == 5, "subsequent drop")
	scan.refused(9, 5, 0x189c, 150)
	_check(_next(151) == -1 and _next(1500) == 5, "interruption retries after backoff")
	scan.refused(9, 5, GroundItemsNet.ERR_NOT_OWNER, 1501)
	_check(_next(1502) == -1, "respect reservation")
	scan.owner_released(5)
	_check(_next(1503) == 5, "release wakes the waiting drop")
	scan.refused(9, 5, 0x18b4, 1550)
	_check(_next(2000) == -1 and _next(6551) == 5, "retry after a full bag")
	_add(6, 25, 0)
	_check(_next(16552) == 6, "lost reply cannot stall the pet")
	ground._items.erase(6)
	scan.reconcile(ground)
	_check(_next(20000) == 5, "replacement ground list retires an order")
	scan.refused(9, 5, GroundItemsNet.ERR_CANNOT_PICK, 20001)
	_check(_next(40000) == -1, "permanent refusal does not loop")
	scan.clear()
	_check(_next(40001) == 5, "world change allows repeated drop IDs")
	ground.free()
	print("%d failure(s)" % errors)
	quit(int(errors > 0))
