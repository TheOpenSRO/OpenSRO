class_name FortItemTip
extends RefCounted

## The lines a fortress war's item adds to its tooltip (round 1071): who may use
## it, where and when. READ c:0x680380..0x6808e1, the end of the requirement
## block: a blank, then "Available position", and for everything but a siege
## weapon "Available place" and "Available time". The values are the row's
## Param2 (1 inside, 2 outside a fortress), Param3 (1 in the war, 2 outside it)
## and Param5 (guild positions); a line is red when it is not met.

const RED := Color8(0xff, 0x4a, 0x4a)

static var POSITIONS := [[1, "UIIT_STT_FORT_GUILD_COMMANDER", "Commander"], [2, "UIIT_STT_FORT_GUILD_SUBCOMMANDER", "Deputy commander"],
	[4, "UIIT_STT_FORT_GUILD_BATTLEMANAGER", "Battle administrator"], [8, "UIIT_STT_FORT_GUILD_PRODUCTMANAGER", "Production administrator"],
	[0x10, "UIIT_STT_FORT_GUILD_TRAINERMANAGER", "Training administrator"], [0x20, "UIIT_STT_FORT_GUILD_ENGINEER", "Military engineer"]]

static func is_siege_weapon(types: Array) -> bool:
	return types.size() >= 4 and types[0] == 3 and types[1] == 1 and types[2] == 6 and types[3] == 16

## The kinds the block tests for.
static func has_lines(types: Array) -> bool:
	if is_siege_weapon(types):
		return true
	if types.size() < 4 or types[0] != 3 or types[1] != 3:
		return false
	return (types[2] == 3 and types[3] in [6, 7, 8, 9, 11]) or (types[2] in [1, 2] and types[3] == 10) \
		or (types[2] == 6 and types[3] == 2)

## `me` is {"position": mask, "inside": bool, "war": bool}: the player's guild
## position, whether they stand on a fortress's ground, and whether its war is on.
static func lines(item: ItemTableReader.Item, me: Dictionary, t: Callable) -> Array:
	var out: Array = []
	var mask := item.param5
	var names := PackedStringArray()
	for p: Array in POSITIONS:
		if mask & int(p[0]):
			names.append(t.call(p[1], p[2]))
	var who: String = ", ".join(names) if mask != 0 else t.call("UIIT_CTL_PARTYMATCH_PSEARCH_OBJECTALL", "All")
	var member := me.has("position")
	out.append([t.call("UIIT_STT_ITEM_FORMAT_FORT_USEGRADE", "Available position") + ": " + who,
		member and (mask == 0 or (mask & int(me.get("position", 0))) != 0)])
	if is_siege_weapon(Array(item.type_ids)):
		return out
	var inside := bool(me.get("inside", false))
	var war := inside and bool(me.get("war", false))
	var free: String = t.call("UIIT_STT_QUEST_UNLIMITED", "Unlimited")
	out.append([t.call("UIIT_STT_ITEM_FORMAT_FORT_USESPOT", "Available place") + ": " + _either(item.param2, free,
		t.call("UIIT_STT_FORT_ITEMUSE_CONDITION_PLACE_FORTIN", "Zone inside fortress"),
		t.call("UIIT_STT_FORT_ITEMUSE_CONDITION_PLACE_FORTOUT", "Zone outside fortress")), _met(item.param2, inside)])
	out.append([t.call("UIIT_STT_ITEM_FORMAT_FORT_USETIME", "Available time") + ": " + _either(item.param3, free,
		t.call("UIIT_STT_FORT_ITEMUSE_CONDITION_TIME_FORTPERIOD", "Within period of fortress war"),
		t.call("UIIT_STT_FORT_ITEMUSE_CONDITION_TIME_NOTFORTPERIOD", "Period other than fortress war")), _met(item.param3, war)])
	return out

static func _either(v: int, free: String, first: String, second: String) -> String:
	return (free if v == 0 else "") + (first if v & 1 else "") + (second if v & 2 else "")

static func _met(v: int, first: bool) -> bool:
	return first if v == 1 else (not first if v == 2 else true)
