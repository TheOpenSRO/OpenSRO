extends RefCounted
class_name PetBagFlow

## Round 1159, OURS: the pet bag's "Move all to inventory". The layout has the
## button (ifcosinventory.txt id 18, under TAKE_FROM_PET_INVENTORY_AT_ONCE),
## but sro_client.exe's window answers no such id (its handlers, c:0xd71470,
## are the boxes', the page spin's and Sell All's). Each item is moved as a
## drag moves it, the next after the last one's answer; a refusal ends it.

## items(uid) -> the pet bag, slot -> ItemInstance.
var items: Callable
## used() -> {bag slot: true}.
var used: Callable
## send(uid, src, dst): one move, dst a bag slot.
var send: Callable
var uid := 0
var _filled := {}
var _src := -1

func start(pet: int) -> void:
	if uid != 0:
		return
	uid = pet
	_filled.clear()
	_next()

func _next() -> void:
	var slots: Array = (items.call(uid) as Dictionary).keys()
	if slots.is_empty():
		uid = 0
		return
	slots.sort()
	var taken: Dictionary = used.call()
	var dst := 0
	while taken.has(dst) or _filled.has(dst):
		dst += 1
	_filled[dst] = true
	_src = int(slots[0])
	send.call(uid, _src, dst)

## A bag move's answer (CosNet.decode_bag_op), after the pet's bag took it in.
func answered(op: Dictionary) -> void:
	if uid == 0:
		return
	if not bool(op.get("ok", false)):
		uid = 0
	elif int(op.get("type", 0)) == CosNet.BAG_COS_TO_BAG and int(op.get("cos", 0)) == uid and int(op.get("src", -1)) == _src:
		_next()

func reset() -> void:
	uid = 0
