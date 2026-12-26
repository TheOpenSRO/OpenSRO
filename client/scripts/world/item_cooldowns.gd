extends RefCounted
class_name ItemCooldowns

## Round 826: this player's item re-use timers, as the original's
## CItemReuseDelayManager keeps them (game process +0x77c, 0x778bc0). READ
## from sro_client.exe unless a line says otherwise.
##
## THREE STORES, one key space here: a list keyed by a "re-use kind" ("k<n>"),
## a map keyed by a COOLTIME group ("g<n>") and a map keyed by the item's ref
## id ("r<n>"); each entry {total ms, left ms}. Every frame the left falls by
## the frame's ms (0x9b9f60), floored at 0, and an entry at 0 goes (the
## original holds kind 0x10 at 1 ms; OURS: it goes too).
##
## ARMED on an accepted use (Item_OnUseItemResult 0x87a7b0 -> 0x778960(kind,
## ms, item)):
## - an item with a COOLTIME pair (ItemTableReader.cooltime_of; ref +0x53c /
##   +0x540): kind 0x12 for its ms -- its group's entry, or its own id's
##   when the group is 0 (0x87a872..0x87a899);
## - 3/3/1 (potions): a base of 1000 ms for a China character, 15000 for a
##   Europe one (the character's country byte, 0x87a92b..0x87a96f), 4000
##   for a percentage potion (Param2 or Param4 not 0, 0x87a97e..); then by
##   TypeID4 (the table at 0x87b6b8): 1 kind 1 for the base, + 4000 while
##   the player is in panic (0x200000 in its state mask); 2 kind 2, + 4000
##   while in combustion (0x400000); 3 kind 3 for the base, only with no
##   COOLTIME; 4, 5, 7, 9 kinds 4, 5, 6, 7 for 1000; 6, 8, 10 nothing;
## - 3/3/2 (pills, a base of 1000 for both, 0x87abd3): TypeID4 1 kind 0xd for
##   20000 (0x87ac00), 6 kind 0xe and 7 kind 0xf for 1000.
## - round 1150: 3/3/13 with no COOLTIME (the table at 0x87b700), TypeID4
##   1, 2, 3 kinds 0x13, 0x14, 0x15 and 6..11 kinds 0x16..0x1b, 1000 each;
##   3/3/6 (fireworks) kind 0x1f, 1000 (0x87b342); 3/3/12 TypeID4 3 (the
##   guild recall) kind 0x1d, 3600000 (0x87b0d3).
## - at a world entry (0x320C kind 2, 0x88db79): job 3 is what is left of
##   kind 0x1d, job 4 of kind 0x1e (TypeID4 1, the guild's soldiers, of
##   1200000).
## - round 1162: a job suit (3/1/7 TypeID4 1..3, 0x666e60) taken off into the
##   bag, kind 0x10 for 600000 (0x87ce5b), shown by every job suit
##   (0x67cd85). Nothing refuses a suit for it.
## Not armed here (OPEN): kind 0x11, one item's (ITEM_ETC_AUTOMOB, 3600000).
##
## SHOWN (UI_SILKMALL::FUN_0067cbf0, `key_of`): a slot's item picks the
## entry it shows by the same kinds -- 3/3/1 TypeID4 1..5 kinds 1..5 (3 only
## with no COOLTIME), 7 kind 6, 9 kind 7, 3 with a COOLTIME and 10 the
## group's or the id's entry, 6 and 8 none; 3/3/2 TypeID4 1, 6, 7 kinds 0xd,
## 0xe, 0xf; anything else the group's entry when it has a group, else the
## id's (the other 3/3/2 rows INFERRED to take that path).

const KIND_DATA := 0x12
const RECALL_MS := 3600000
const SOLDIERS_MS := 1200000
const SUIT_KEY := "k16"
const SUIT_MS := 600000
const PANIC := 0x200000
const COMBUSTION := 0x400000

## key -> [total ms, left ms]
var _entries := {}

## What the entry key of an item is: its COOLTIME group's when it has one,
## else its own id's.
static func data_key(item_id: int, cool_group: int) -> String:
	return "g%d" % cool_group if cool_group != 0 else "r%d" % item_id

## Whether an item is a job suit (0x666e60).
static func is_suit(types: PackedInt32Array) -> bool:
	return types.size() >= 4 and types[0] == 3 and types[1] == 1 and types[2] == 7 and types[3] >= 1 and types[3] <= 3

## The entry a slot holding this item shows (0x67cbf0), or "" for none.
## `types` is TypeID1..4.
static func key_of(item_id: int, types: PackedInt32Array, cool_group: int, cool_ms: int) -> String:
	if types.size() >= 4 and types[0] == 3 and types[1] == 3 and types[2] == 1:
		match types[3]:
			1, 2, 4, 5:
				return "k%d" % types[3]
			3:
				return "k3" if cool_ms == 0 else data_key(item_id, cool_group)
			7:
				return "k6"
			9:
				return "k7"
			10:
				return data_key(item_id, cool_group)
		return ""
	if types.size() >= 4 and types[0] == 3 and types[1] == 3 and types[2] == 2:
		match types[3]:
			1:
				return "k13"
			6:
				return "k14"
			7:
				return "k15"
	if is_suit(types):
		return SUIT_KEY
	# Round 1150 (0x67cd95..0x67ce96).
	if types.size() >= 4 and types[0] == 3 and types[1] == 3:
		match types[2]:
			3:
				if types[3] == 2:
					return ""
			6:
				return data_key(item_id, cool_group) if types[3] == 2 else "k31"
			12:
				if types[3] <= 3:
					return ["", "k30", "", "k29"][types[3]]
			13:
				if cool_ms == 0 and types[3] <= 11:
					var kind := _kind_of_13(types[3])
					return "k%d" % kind if kind != 0 else ""
	return data_key(item_id, cool_group)

## The kind of a 3/3/13 item with no COOLTIME, 0 for none (0x87b700).
static func _kind_of_13(type4: int) -> int:
	if type4 >= 1 and type4 <= 3:
		return 0x12 + type4
	return 0x10 + type4 if type4 >= 6 and type4 <= 11 else 0

## The entries an accepted use arms: [[key, ms], ...] (0x87a7b0).
static func arms_of(item_id: int, types: PackedInt32Array, cool_group: int, cool_ms: int, param2: int,
		param4: int, europe: bool, states: int) -> Array:
	var out: Array = []
	if cool_ms != 0:
		out.append([data_key(item_id, cool_group), cool_ms])
	if types.size() < 4 or types[0] != 3 or types[1] != 3:
		return out
	if types[2] == 1:
		var base := 15000 if europe else 1000
		if param2 != 0 or param4 != 0:
			base = 4000
		match types[3]:
			1:
				out.append(["k1", base + (4000 if states & PANIC else 0)])
			2:
				out.append(["k2", base + (4000 if states & COMBUSTION else 0)])
			3:
				if cool_ms == 0:
					out.append(["k3", base])
			4, 5:
				out.append(["k%d" % types[3], 1000])
			7:
				out.append(["k6", 1000])
			9:
				out.append(["k7", 1000])
	elif types[2] == 2:
		match types[3]:
			1:
				out.append(["k13", 20000])
			6:
				out.append(["k14", 1000])
			7:
				out.append(["k15", 1000])
	elif types[2] == 6:
		out.append(["k31", 1000])
	elif types[2] == 12 and types[3] == 3:
		out.append(["k29", RECALL_MS])
	elif types[2] == 13 and cool_ms == 0 and _kind_of_13(types[3]) != 0:
		out.append(["k%d" % _kind_of_13(types[3]), 1000])
	return out

func arm(key: String, ms: int) -> void:
	if key == "" or ms <= 0:
		return
	_entries[key] = [ms, ms]

## A re-use time still running at a world entry (round 1150, 0x3077; READ
## c:0x88e090: the group's entry or the item's own, as DATA arms it).
func restore(item_id: int, cool_group: int, total_ms: int, left_ms: int) -> void:
	if left_ms > 0:
		_entries[data_key(item_id, cool_group)] = [maxi(total_ms, left_ms), left_ms]

## 0x320C kind 2's jobs 3 and 4: what is left of a guild item's hour or
## twenty minutes. False for another job.
func restore_job(job: int, left_ms: int) -> bool:
	if job != 3 and job != 4:
		return false
	if left_ms > 0:
		var total := RECALL_MS if job == 3 else SOLDIERS_MS
		_entries["k29" if job == 3 else "k30"] = [maxi(total, left_ms), left_ms]
	return true

## One frame of `ms` milliseconds (0x9b9f60).
func tick(ms: int) -> void:
	if ms <= 0 or _entries.is_empty():
		return
	for key in _entries.keys():
		var e: Array = _entries[key]
		e[1] = maxi(int(e[1]) - ms, 0)
		if int(e[1]) == 0:
			_entries.erase(key)

func left_ms(key: String) -> int:
	var e: Array = _entries.get(key, [])
	return int(e[1]) if not e.is_empty() else 0

## left / total, 0 for none.
func ratio(key: String) -> float:
	var e: Array = _entries.get(key, [])
	return float(e[1]) / float(e[0]) if not e.is_empty() and int(e[0]) > 0 else 0.0

func count() -> int:
	return _entries.size()

## Drops COOLTIME group `group`'s entry at once (round 872, OURS: the
## Forgotten World timer reset's OpTimersReset; the original has no message
## that clears a running entry -- GameWorldNet.OP_TIMERS_RESET has the
## READ). Answers whether one was there.
func clear_group(group: int) -> bool:
	return _entries.erase("g%d" % group)

func clear() -> void:
	_entries.clear()
