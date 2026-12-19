extends SceneTree

## Manual pickup shares the result stream with pets. Exercise the actual
## handlers without a connection or game data.
var errors := 0

func _check(ok: bool, what: String) -> void:
	if not ok:
		printerr("FAIL " + what)
		errors += 1

func _initialize() -> void:
	create_timer(20.0).timeout.connect(func(): quit(1))
	call_deferred("_run")

func _run() -> void:
	var w = load("res://scripts/World3D.gd").new()
	var net := root.get_node("NetClient")
	net.own_character_id = 77
	var g := GroundItems.new()
	root.add_child(g)
	w._ground_items = g
	for id in [1, 2]:
		var node := Node3D.new()
		g.add_child(node)
		node.position = Vector3(id * 4, 0, 0)
		g._nodes[id] = node
		var snap := GroundItemsNet.Snapshot.new()
		snap.id = id
		snap.item_id = id
		snap.owner_id = 88 if id == 1 else 77
		snap.gold = true
		g._items[id] = snap
	var choose := func(): return g.nearest_within(Vector3.ZERO, 50, w._pickup_owner_allows)
	var opt := CosNet.PICK_ALL | CosNet.PICK_GOLD
	var near := g.snapshot(1)
	_check(choose.call() == 2, "G skips a closer reserved drop")
	_check(not w._cos_pick_wants(near, opt), "the pet skips a reserved drop too")
	var member := PartyNet.Member.new()
	member.jid = 88
	net.party.in_party = true
	net.party.members.append(member)
	_check(choose.call() == 2 and not w._cos_pick_wants(near, opt), "free-for-all keeps reserved loot private")
	net.party.flags = PartyNet.FLAG_ITEM_SHARE
	_check(choose.call() == 1 and w._cos_pick_wants(near, CosNet.PICK_GOLD), "party loot is available")
	var row := ItemTableReader.Item.new()
	row.type_ids = PackedInt32Array([3, 3, 9])
	row.code_name = "ITEM_BOUND"
	w._item_rows[1] = row
	_check(choose.call() == 2, "a bound quest item stays reserved")
	row.code_name = "ITEM_QNO_RM_ARCHEMY_TEST"
	_check(choose.call() == 1, "the exemption stays shareable")
	near.owner_id = -1
	_check(choose.call() == 2, "masked owner stays reserved")
	w._on_ground_item_owner_released(1)
	_check(choose.call() == 1 and w._cos_pick_wants(near, opt), "released loot becomes available")
	_check(not w._cos_pick_wants(near, CosNet.PICK_GOLD), "own-only pet still skips public loot")
	var reply := GroundItemsNet.PickUpResult.new()
	reply.ground_id = 1
	reply.gold = true
	reply.quantity = 12
	w._pending_pickup_id = 2
	w._pickup_inflight = true
	w._on_pick_up_result(reply)
	_check(w._pending_pickup_id == 2 and w._pickup_inflight, "other gold keeps the request")
	reply.code = GroundItemsNet.ERR_REFUSED
	w._on_pick_up_result(reply)
	_check(w._pending_pickup_id == 2 and w._pickup_inflight, "late refusal keeps the request")
	reply.ground_id = 2
	reply.code = GroundItemsNet.ERR_TOO_FAR
	w._has_move_target = true
	w._on_pick_up_result(reply)
	_check(w._pending_pickup_id == 2 and not w._pickup_inflight, "walk survives a range reply")
	reply.ground_id = 1
	reply.code = 0
	w._on_pick_up_result(reply)
	_check(w._pending_pickup_id == 2, "pet delivery does not cancel the walk")
	w._pickup_inflight = true
	w._has_move_target = false
	w._ask_pickup_after_walk()
	_check(w._pickup_arrived and w._pickup_inflight, "early arrival waits for the first verdict")
	reply.ground_id = 2
	w._on_pick_up_result(reply)
	_check(w._pending_pickup_id == -1 and not w._pickup_inflight and not w._pickup_arrived, "success clears the order")
	# Record packets in memory. A delayed range reply and a late arrival
	# must each send exactly one follow-up, and no more if a wall intervenes.
	var peer := StreamPeerBuffer.new()
	net._peer = peer
	net._connected = true
	w._ghost_walk_until_ms = 1 # skip movement packets in this fixture
	var expected := Packet.new(GroundItemsNet.OP_PICK_UP, GroundItemsNet.encode_pick_up(net.current_character_name, 2)).encode()
	reply.code = GroundItemsNet.ERR_TOO_FAR
	for arrive_first in [true, false]:
		peer.clear()
		w._pending_pickup_id = 2
		w._pickup_inflight = true
		w._has_move_target = not arrive_first
		if arrive_first:
			w._ask_pickup_after_walk()
		w._on_pick_up_result(reply)
		if not arrive_first:
			w._has_move_target = false
			w._ask_pickup_after_walk()
		_check(peer.data_array == expected and w._pickup_inflight, "one arrival request regardless of latency")
		w._on_pick_up_result(reply)
		_check(peer.data_array == expected and w._pending_pickup_id == -1, "blocked arrival stops")
	net._connected = false
	net._peer = null
	w.free()
	g.free()
	print("pickup_order_test: %d failure(s)" % errors)
	quit(int(errors != 0))
