extends RefCounted
class_name EquipSlotNames

## The help of an empty equipment slot (round 1277), READ in the current
## client: the worn slots by index (0xaf1a20) and the avatar's five
## (0xaf1780). Slot 7 says "Arrows/Bolts" while a bow or a crossbow is worn
## (the weapon's fourth type 6 or 12), else "Shield".

const WEAPON := 6
const SHIELD := 7
const AMMO := "SN_ITEM_TOOLTIP_GROUPING_048"
const BOW := 6
const CROSSBOW := 12
static var WORN: Array = ["UIIT_STT_ARMOR_POSITION_HEAD", "UIIT_STT_ARMOR_POSITION_BREAST",
	"UIIT_STT_ARMOR_POSITION_SHOULDER", "UIIT_STT_ARMOR_POSITION_HAND", "UIIT_STT_ARMOR_POSITION_LEG",
	"UIIT_STT_ARMOR_POSITION_FOOT", "SN_TAB_WEAPON", "SN_ITEM_TOOLTIP_GROUPING_004",
	"SN_ITEM_TOOLTIP_GROUPING_140", "SN_ITEM_TOOLTIP_GROUPING_010", "SN_ITEM_TOOLTIP_GROUPING_011",
	"SN_ITEM_TOOLTIP_GROUPING_012", "SN_ITEM_TOOLTIP_GROUPING_012"]
static var AVATAR: Array = ["SN_ITEM_TOOLTIP_GROUPING_033", "SN_ITEM_TOOLTIP_GROUPING_034",
	"SN_ITEM_TOOLTIP_GROUPING_035", "SN_ITEM_TOOLTIP_GROUPING_036", "SN_ITEM_TOOLTIP_GROUPING_037"]

## Whether a weapon of these four types shoots, so that slot 7 takes its
## ammunition.
static func shoots(types: Variant) -> bool:
	return types != null and types.size() == 4 and int(types[3]) in [BOW, CROSSBOW]
