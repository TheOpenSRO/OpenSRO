extends SceneTree

## Round 1277: what an empty equipment slot says under the mouse.

class Texts extends UiBuilder:
	func resolve_text(key: String) -> String:
		return {"UIIT_STT_ARMOR_POSITION_HEAD": "Head", "SN_ITEM_TOOLTIP_GROUPING_004": "Shield",
			EquipSlotNames.AMMO: "Arrows/Bolts", "SN_ITEM_TOOLTIP_GROUPING_033": "Avatar Hat"}.get(key, key)

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	print(("ok  " if cond else "FAIL ") + msg)
	if not cond:
		_failures += 1

func _initialize() -> void:
	await process_frame
	_check(EquipSlotNames.WORN.size() == 13 and EquipSlotNames.AVATAR.size() == AvatarEquipment.DISPLAYS, "a name for each slot")
	_check(EquipSlotNames.shoots([3, 1, 6, 6]) and EquipSlotNames.shoots([3, 1, 6, 12]), "a bow and a crossbow shoot")
	_check(not EquipSlotNames.shoots([3, 1, 6, 2]) and not EquipSlotNames.shoots(null) and not EquipSlotNames.shoots([]), "a sword and no weapon do not")
	var panels: Variant = (load("res://scripts/ui/hud/hud_panels.gd") as GDScript).new()
	panels._builder = Texts.new()
	var icon := TextureRect.new()
	root.get_node("NetClient").last_equipment_instances = {}
	_check(panels._empty_slot_tip(icon, 0, EquipSlotNames.WORN) == "Head", "an empty slot says what it takes")
	_check(panels._empty_slot_tip(icon, 7, EquipSlotNames.WORN) == "Shield", "slot 7 without a bow: Shield")
	_check(panels._empty_slot_tip(icon, 0, EquipSlotNames.AVATAR) == "Avatar Hat", "the avatar's own names")
	_check(panels._empty_slot_tip(icon, 1, EquipSlotNames.WORN) == "", "a text the table lacks is not shown as its key")
	icon.texture = ImageTexture.create_from_image(Image.create(1, 1, false, Image.FORMAT_RGBA8))
	_check(panels._empty_slot_tip(icon, 0, EquipSlotNames.WORN) == "", "a filled slot leaves it to the item")
	icon.free()
	panels.free()
	print("equip_slot_names_test: %d failing" % _failures)
	quit(1 if _failures > 0 else 0)
