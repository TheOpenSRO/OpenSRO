extends RefCounted
class_name PetPickup

## One pickup order at a time per pet. A ground removal identifies the
## exact order even when a successful bag transfer spans several slots.
const RADIUS := 500.0
const STALLED_MS := 10000
const RETRY_MS := 1250
const BAG_FULL_MS := 5000

var _pending := {} # pet -> ground ID
var _deadline := {} # pet -> last time to hear back
var _retry := {} # ground ID -> earliest retry time

func clear() -> void:
	_pending.clear()
	_deadline.clear()
	_retry.clear()

func cancel(uid: int) -> void:
	_pending.erase(uid)
	_deadline.erase(uid)

func removed(gid: int) -> void:
	_retry.erase(gid)
	var uid = _pending.find_key(gid)
	if uid != null:
		cancel(int(uid))

func owner_released(gid: int) -> void:
	_retry.erase(gid)

func reconcile(ground: GroundItems) -> void:
	for gid in _pending.values():
		if ground.snapshot(int(gid)) == null:
			removed(int(gid))
	for gid in _retry.keys():
		if ground.snapshot(int(gid)) == null:
			_retry.erase(gid)

func refused(uid: int, gid: int, code: int, now: int) -> void:
	# Ignore stale replies, including replies to a different bot order.
	if int(_pending.get(uid, -1)) != gid:
		return
	cancel(uid)
	match code:
		GroundItemsNet.ERR_NOT_THERE, GroundItemsNet.ERR_CANNOT_PICK, 0x180b:
			_retry[gid] = 0x7fffffffffffffff
		0x18b4, 0x18b5, GroundItemsNet.ERR_NOT_OWNER:
			_retry[gid] = now + BAG_FULL_MS
		_:
			_retry[gid] = now + RETRY_MS

func next(uid: int, at: Vector3, ground: GroundItems, wants: Callable, now: int) -> int:
	if _pending.has(uid):
		if now < int(_deadline[uid]):
			return -1
		# Older servers can lose the reply on an interrupted approach.
		refused(uid, int(_pending[uid]), GroundItemsNet.ERR_BUSY, now)
	var best := -1
	var best_d := RADIUS * RADIUS
	for gid in ground.ids():
		if int(_retry.get(gid, 0)) > now or _pending.find_key(gid) != null:
			continue
		var snap := ground.snapshot(int(gid))
		if snap == null:
			continue
		# Monster drops can have a placeholder height of zero. Like the
		# server's pet reach, compare positions on the ground plane.
		var dx := at.x - snap.x
		var dz := at.z - snap.z
		var dist := dx * dx + dz * dz
		if dist <= best_d and wants.call(snap):
			best_d = dist
			best = int(gid)
	if best >= 0:
		_retry.erase(best)
		_pending[uid] = best
		_deadline[uid] = now + STALLED_MS
	return best
