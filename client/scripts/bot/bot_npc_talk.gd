extends RefCounted
class_name BotNpcTalk

## Round 1220 (OURS): an NPC's store or storage opened for a bot
## (docs/protocol/bot_bridge.md, "Items"). The original's own select
## 0x7045, open 0x7046 and end 0x704B, sent by NpcTalkNet as a click's are,
## with no window: the server buys, sells and stores only while one is open.
## World3D asks this first when a reply comes, and shows a window only for
## the replies that are the player's.

enum Stage { NONE, SELECTING, OPENING, OPEN }

## What a bot may have opened: the store and the storage.
const STORE := 1
const STORAGE := 3

var stage: int = Stage.NONE
var entity := 0
var service := 0
## The bot's stopped talks whose end 0x704B is not answered yet, oldest first:
## [the request that was out (SELECTING or OPENING, else NONE), its NPC, its
## service]. That request's reply is still the bot's, and opens nothing for
## the player. The bot may be at another NPC by then (round 1230).
var _left: Array = []

func active() -> bool:
	return stage != Stage.NONE

## A request of the bot's is out and unanswered.
func in_flight() -> bool:
	return stage == Stage.SELECTING or stage == Stage.OPENING

func start(net: NpcTalkNet, npc: int, id: int) -> void:
	stage = Stage.SELECTING
	entity = npc
	service = id
	net.select(npc)

## A stopped talk's reply is in: `of` for that NPC or service (`at` 1 or 2).
func _late(of: int, at: int, value: int) -> bool:
	for talk in _left:
		if talk[0] == of and (at == 0 or talk[at] == value):
			talk[0] = Stage.NONE
			return true
	return false

## The select's reply. True when it is the bot's: the open goes out.
func on_selected(net: NpcTalkNet, npc: int) -> bool:
	if _late(Stage.SELECTING, 1, npc):
		return true
	if stage != Stage.SELECTING or npc != entity:
		return false
	stage = Stage.OPENING
	net.open(service)
	return true

## The open's reply. True when it is the bot's.
func on_opened(id: int) -> bool:
	if _late(Stage.OPENING, 2, id):
		return true
	if stage != Stage.OPENING or id != service:
		return false
	stage = Stage.OPEN
	return true

## A refusal of the select (`of` SELECTING) or the open (OPENING).
func on_refused(of: int) -> void:
	if not _late(of, 0, 0) and stage == of:
		stage = Stage.NONE

## 0xB04B. The answer to a stopped talk's end leaves the talk begun since;
## any other means nothing is open now.
func on_ended() -> void:
	if _left.is_empty():
		stage = Stage.NONE
	else:
		_left.pop_front()

## A zone change: nothing is open and no reply is owed.
func forget() -> void:
	stage = Stage.NONE
	_left.clear()

## Ends the talk. While the open is in flight the end follows the open on
## the wire, which the server takes in that order.
func stop(net: NpcTalkNet) -> void:
	if stage == Stage.NONE:
		return
	_left.append([stage if in_flight() else Stage.NONE, entity, service])
	stage = Stage.NONE
	net.open_in_flight = false
	net.send_end(entity)
