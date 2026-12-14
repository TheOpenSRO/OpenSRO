extends RefCounted
class_name DropHold

## A kill's drops wait for the killing blow (round 893).
##
## The server announces a kill's gold and loot (OpGroundItemSpawned, with the
## monster's id since round 893) as the kill is decided -- for the killer that
## is when the attack's result comes back, a swing before the blow lands and
## the die clip starts (World3D._on_attack_result's deferred blow). Shown at
## once, the gold lay on the ground before the sword reached the monster.
##
## READ (sro_client.exe): the 0x3015 spawn's trailer (CIItem::vslot_026,
## c:0x9e1a30) is a source byte, 5 for a monster's drop with the dropper's id
## kept at the item's +0x28c. While that id is set, the item's update
## (CIItem::vslot_009, c:0x9e13c0) returns at once as long as the dropper is
## still there and still has bit 0 of its state word +0x65c -- state 0, the
## one the life-state change enters for "alive" (FUN_008a80a0, c:0x8a80a0,
## 0x30BF type 0 value 1) -- and the item's name is not drawn either
## (CIItem::vslot_010, c:0x9e15b0, needs +0x28c == 0). The dropper leaves
## state 0 when it enters state 1, whose clear mask (the state table at
## 0x00ec5fb8, stride 0x28: 0xffcf) takes bit 0 away: as the killing hit is
## applied (NetProcessInNavAndSkill FUN_008a4b00, c:0x8a4b00, a hit with flag
## 0x80), or 5000 ms after the server's "dead" (the same handler schedules
## event 0xe for value 2; GlobalDataManager FUN_009ca260 enters state 1 on
## it). A dropper the client no longer has releases the item at once.
##
## OpenSRO's counterpart of "still alive on this client": the monster has a
## body here and its death has not begun (World3D._begin_monster_death sets
## `death_begun`). The release paths are that death beginning, the body going,
## and FALLBACK_SECONDS after the drop arrived.

## READ: event 0xe's 5000 ms (FUN_008a80a0). Counted here from the drop's
## arrival, which comes with the kill's "dead" (OURS: the same moment within a
## packet's spacing).
const FALLBACK_SECONDS := 5.0

## dropper monster id -> Array of held snapshots, in arrival order.
var _by_dropper := {}
## ground item id -> dropper monster id.
var _dropper_of := {}

## Whether a drop must wait: it names a dropper, and that monster is still
## standing on this client (a body whose death has not begun).
static func should_hold(dropper_id: int, dropper_standing: bool) -> bool:
	return dropper_id != 0 and dropper_standing

## Keep `snap` until its dropper's death begins (or release_item / its
## fallback).
func hold(snap: GroundItemsNet.Snapshot) -> void:
	if not _by_dropper.has(snap.dropper_id):
		_by_dropper[snap.dropper_id] = []
	(_by_dropper[snap.dropper_id] as Array).append(snap)
	_dropper_of[snap.id] = snap.dropper_id

## Every drop held for `dropper_id`, in arrival order; they are no longer held.
func release(dropper_id: int) -> Array:
	var out: Array = _by_dropper.get(dropper_id, [])
	_by_dropper.erase(dropper_id)
	for s in out:
		_dropper_of.erase((s as GroundItemsNet.Snapshot).id)
	return out

## One held drop by its ground id (its fallback), or null when it is not held
## any more.
func release_item(ground_id: int) -> GroundItemsNet.Snapshot:
	if not _dropper_of.has(ground_id):
		return null
	var dropper: int = _dropper_of[ground_id]
	_dropper_of.erase(ground_id)
	var list: Array = _by_dropper.get(dropper, [])
	for i in range(list.size()):
		var s: GroundItemsNet.Snapshot = list[i]
		if s.id == ground_id:
			list.remove_at(i)
			if list.is_empty():
				_by_dropper.erase(dropper)
			return s
	return null

## A held drop left the ground before it was shown (picked, expired): forget
## it. Returns whether it was held.
func forget(ground_id: int) -> bool:
	return release_item(ground_id) != null

func is_held(ground_id: int) -> bool:
	return _dropper_of.has(ground_id)

func count() -> int:
	return _dropper_of.size()

## Everything held, released (a zone change).
func clear() -> void:
	_by_dropper.clear()
	_dropper_of.clear()
