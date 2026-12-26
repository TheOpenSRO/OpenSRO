extends RefCounted

## Whether the player can use an equipment item: the client's own check
## (READ c:0x8bb570 with every bit on), which marks an item in the bag, on the
## body and on a quick slot (round 1167). `p` holds the player's facts
## (HudPanels._tip_player), a missing or -1 one passing (OURS); `worn` the
## TypeIDs of what slots 0..5 hold.
##
## The level: one of the level pairs met, when there is one. The masteries:
## one the player has at the level asked, when there is one. Str and Int, the
## sex, the race. The armour: a garment or robe with no other armour on, and
## the other way round (bit 0x80). A fortress weapon (3/1/6/16, bit 0x400): one
## of the guild positions its param5 names, for a guild's member (round 1179).
## Left out: the item's own state +0x178 (bit 0x800), a rental not begun (0) or
## run out (2); the game's data has no rentals.
## Broken is DurabilityMark's.

const ARMOR := [1, 2, 3, 9, 10, 11]
const CLOTH := [1, 9]
const ANY_COUNTRY := 3

static func is_equipment(item: ItemTableReader.Item) -> bool:
	return item != null and _is_kind(item.type_ids)

static func _is_kind(types: PackedInt32Array) -> bool:
	return types.size() >= 3 and types[0] == 3 and types[1] == 1

static func can_use(item: ItemTableReader.Item, p: Dictionary, worn: Array) -> bool:
	if not _enough(item.req_str, p, "str") or not _enough(item.req_int, p, "int"):
		return false
	var level := int(p.get("level", -1))
	var masteries: Dictionary = p.get("masteries", {})
	var level_ok := true
	var mastery_ok := true
	var level_met := level < 0
	var mastery_met := false
	for i in mini(item.req_level_types.size(), item.req_levels.size()):
		var kind := item.req_level_types[i]
		var need := item.req_levels[i]
		if kind == ItemTableReader.REQ_TYPE_CHARACTER_LEVEL:
			level_ok = false
			level_met = level_met or level >= need
		elif kind > 10 and masteries.has(kind):
			mastery_ok = false
			mastery_met = mastery_met or int(masteries[kind]) >= need
	if not (level_ok or level_met) or not (mastery_ok or mastery_met):
		return false
	var sex := int(p.get("gender", -1))
	if sex >= 0 and item.req_gender != ItemTableReader.REQ_GENDER_ANY and item.req_gender != sex:
		return false
	var country := int(p.get("country", -1))
	if country >= 0 and item.country != ANY_COUNTRY and item.country != country:
		return false
	var position := int(p.get("position", -1))
	if position >= 0 and _is_fortress_weapon(item.type_ids) and item.param5 & position == 0:
		return false
	var kind3 := item.type_ids[2]
	if ARMOR.has(kind3):
		for types: PackedInt32Array in worn:
			if _is_kind(types) and ARMOR.has(types[2]) and CLOTH.has(types[2]) != CLOTH.has(kind3):
				return false
	return true

static func _is_fortress_weapon(types: PackedInt32Array) -> bool:
	return types.size() >= 4 and types[2] == 6 and types[3] == 16

static func _enough(need: int, p: Dictionary, key: String) -> bool:
	var have := int(p.get(key, -1))
	return have < 0 or need <= have
