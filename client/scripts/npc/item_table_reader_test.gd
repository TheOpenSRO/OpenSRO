extends SceneTree

## Exercises ItemTableReader against synthetic rows shaped like the real
## tables (never real game data):
##   godot4 --headless --path client --script res://scripts/npc/item_table_reader_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## A real itemdata row is ~160 columns and carries three resource paths --
## two `.bsr` models and one `.ddj` icon -- which is why the icon is found
## by extension rather than by index.
func _row(id: String, item_name: String, icon: String, icon_col: int,
		model := "item\\china\\man_item\\clothes_01_ba.bsr") -> String:
	var cols := PackedStringArray()
	cols.resize(160)
	cols.fill("0")
	cols[0] = "1"
	cols[ItemTableReader.COL_ID] = id
	cols[ItemTableReader.COL_CODE_NAME] = "ITEM_CH_M_CLOTHES_01_BA_A_RARE"
	cols[ItemTableReader.COL_NAME] = item_name
	# The classification and requirement columns as a real Cotton Suit
	# row carries them: type ids 3/1/1/3, China, man, character level 1.
	cols[9] = "3"
	cols[10] = "1"
	cols[11] = "1"
	cols[12] = "3"
	cols[ItemTableReader.COL_COUNTRY] = "0"
	cols[ItemTableReader.COL_REQ_LEVEL_TYPE1] = "1"
	cols[ItemTableReader.COL_REQ_LEVEL1] = "1"
	cols[34] = "-1"
	cols[36] = "-1"
	cols[38] = "-1"
	cols[52] = model
	cols[53] = "item\\etc\\drop_ch_equip_rare.bsr"
	cols[ItemTableReader.COL_REQ_GENDER] = "1"
	cols[ItemTableReader.COL_STORE_FLAGS] = "192"
	if icon != "":
		cols[icon_col] = icon
	return "\t".join(cols)

func _init() -> void:
	var text := "\t".join(PackedStringArray(["//", "a comment row"])) + "\n" \
		+ _row("4842", "Cotton Suit", "item\\china\\man_item\\clothes_01_ba.ddj", 54) + "\n" \
		+ _row("4734", "Cotton Hat", "item\\china\\man_item\\clothes_01_ha.ddj", 61) + "\n" \
		+ _row("9999", "", "", 54) + "\n"
	var items := ItemTableReader.parse(text.to_utf16_buffer())

	_check(items.size() == 2, "two items parsed, the comment and the empty row skipped (got %d)" % items.size())

	var suit: ItemTableReader.Item = items.get(4842)
	_check(suit != null, "item 4842 present")
	if suit != null:
		_check(suit.item_name == "Cotton Suit", "name round-trips (got %s)" % suit.item_name)
		_check(suit.store_flags == 192, "column 19 reads the packed storage flags (got %d)" % suit.store_flags)
		# The icon path in the table is relative; the file lives under icon\.
		_check(suit.icon_path == "icon\\item\\china\\man_item\\clothes_01_ba.ddj",
			"icon path is prefixed with icon\\ (got %s)" % suit.icon_path)

	# The icon column moves between parts, so it is found by extension. The
	# two .bsr paths in the same row must not be mistaken for it.
	var hat: ItemTableReader.Item = items.get(4734)
	_check(hat != null and hat.icon_path.ends_with("clothes_01_ha.ddj"),
		"an icon in a different column is still found (got %s)" % (hat.icon_path if hat != null else "-"))
	_check(hat != null and not hat.icon_path.ends_with(".bsr"),
		"a model path is not mistaken for the icon")
	var flagged := _row("5001", "Flagged", "", 54).split("	")
	flagged[ItemTableReader.COL_STORE_FLAGS] = "64"
	var flagged_item: ItemTableReader.Item = ItemTableReader.parse(("\t".join(flagged) + "\n").to_utf16_buffer()).get(5001)
	_check(flagged_item != null and flagged_item.store_flags == 64,
		"column 19 keeps the bits the server sends (got %d)" % (flagged_item.store_flags if flagged_item != null else -1))

	# The server's own starting kit ids -- the table's `_A_DEF` rows -- must
	# be resolvable, or a new character's inventory shows unnamed rows.
	var kit_rows := PackedStringArray()
	for pair in [["3643", "Cotton Suit"], ["3644", "Cotton Trousers"], ["3645", "Cotton Shoes"],
			["3632", "Copper Sword"]]:
		kit_rows.append(_row(pair[0], pair[1], "item\\china\\man_item\\x.ddj", 54))
	var kit_items := ItemTableReader.parse(("\n".join(kit_rows) + "\n").to_utf16_buffer())
	_check(kit_items.size() == 4, "the four starting-kit ids all parse (got %d)" % kit_items.size())

	# The worn model and who may wear it, by column -- the game's own
	# _RefObjCommon layout, checked against real rows.
	if suit != null:
		_check(suit.model_path == "item\\china\\man_item\\clothes_01_ba.bsr",
			"column 52 is the model the item is worn as (got %s)" % suit.model_path)
		_check(suit.drop_model_path == "item\\etc\\drop_ch_equip_rare.bsr",
			"column 53 is the model it lies on the ground as (got %s)" % suit.drop_model_path)
		_check(suit.is_equipment(), "an item with a worn model is equipment")
		_check(suit.code_name == "ITEM_CH_M_CLOTHES_01_BA_A_RARE", "the code name is kept (got %s)" % suit.code_name)
		_check(suit.type_ids == PackedInt32Array([3, 1, 1, 3]), "type ids 1-4 are columns 9-12 (got %s)" % str(suit.type_ids))
		_check(suit.country == 0 and suit.req_gender == ItemTableReader.REQ_GENDER_MAN,
			"country and required gender are columns 14 and 58 (got %d, %d)" % [suit.country, suit.req_gender])
		_check(suit.req_level_types == PackedInt32Array([1, -1, -1, -1]) and suit.req_levels == PackedInt32Array([1, 0, 0, 0]),
			"the four requirement pairs are columns 32-39 (got %s / %s)" % [str(suit.req_level_types), str(suit.req_levels)])
		_check(suit.required_character_level() == 1,
			"a type-1 pair is the character's own level (got %d)" % suit.required_character_level())

	# Round 626: a Degree-11 set piece lists TWO models, comma-separated,
	# and the client splits them (GlobalDataManager::FUN_00972910): the
	# first is the one drawn, the second only while the whole set is worn.
	# Taking the whole string as one path named no file and drew nothing --
	# a set chest missing from the body.
	var set_chest: ItemTableReader.Item = ItemTableReader.parse(_row("25541", "Set Chest",
		"item\\common\\man_item\\x.ddj", 54,
		"item\\common\\man_item\\heavy_11_set_b_ba.bsr,item\\common\\man_item\\heavy_11_set_b_ba_fullset.bsr").to_utf16_buffer()).get(25541)
	_check(set_chest != null and set_chest.model_path == "item\\common\\man_item\\heavy_11_set_b_ba.bsr",
		"a two-model column draws its first model (got %s)" % (set_chest.model_path if set_chest != null else "-"))
	_check(set_chest != null and set_chest.model_paths.size() == 2
		and set_chest.model_paths[1] == "item\\common\\man_item\\heavy_11_set_b_ba_fullset.bsr",
		"both models are kept, in file order (got %s)" % (str(set_chest.model_paths) if set_chest != null else "-"))
	if suit != null:
		_check(suit.model_paths == PackedStringArray([suit.model_path]),
			"a one-model column lists exactly that model (got %s)" % str(suit.model_paths))

	# A row that writes `xxx` where its model would be is not equipment --
	# the Cotton Hood does exactly that -- and no `.bsr` is invented for it.
	var hood: ItemTableReader.Item = ItemTableReader.parse(_row("4770", "Cotton Hood", "item\\china\\man_item\\clothes_01_ca.ddj", 54, "xxx").to_utf16_buffer()).get(4770)
	_check(hood != null and hood.model_path == "" and not hood.is_equipment(),
		"a row with xxx for a model has no model (got %s)" % (hood.model_path if hood != null else "-"))

	# A weapon's stat columns, with the real Copper Sword's own values in
	# the verified positions: base physical attack 15~16, magical 25~28,
	# durability 62, attack rate 24, critical 3, phys reinforce 306/342,
	# mag reinforce 519/591. These are the exact figures its real +5
	# tooltip showed (growth backed out), so the tooltip lines must read
	# them out unchanged.
	var w := PackedStringArray()
	w.resize(160)
	w.fill("0")
	w[ItemTableReader.COL_ID] = "3632"
	w[ItemTableReader.COL_CODE_NAME] = "ITEM_CH_SWORD_01_A_DEF"
	w[ItemTableReader.COL_NAME] = "Copper Sword"
	w[ItemTableReader.COL_TYPE_ID1] = "3"
	w[11] = "6" # TypeID3 = weapon family
	w[ItemTableReader.COL_TYPE_ID4] = "2" # sword
	w[ItemTableReader.COL_COUNTRY] = "0"
	w[ItemTableReader.COL_REQ_LEVEL_TYPE1] = "1"
	w[ItemTableReader.COL_REQ_LEVEL1] = "1"
	w[ItemTableReader.COL_REQ_GENDER] = "2"
	w[54] = "item\\china\\weapon\\sword_01.ddj"
	w[ItemTableReader.COL_DURABILITY] = "62"
	w[ItemTableReader.COL_PHYS_ATK_MIN] = "15"
	w[ItemTableReader.COL_PHYS_ATK_MAX] = "16"
	w[ItemTableReader.COL_MAG_ATK_MIN] = "25"
	w[ItemTableReader.COL_MAG_ATK_MAX] = "28"
	w[ItemTableReader.COL_PHYS_REINFORCE_MIN] = "306"
	w[ItemTableReader.COL_PHYS_REINFORCE_MAX] = "342"
	w[ItemTableReader.COL_MAG_REINFORCE_MIN] = "519"
	w[ItemTableReader.COL_MAG_REINFORCE_MAX] = "591"
	w[ItemTableReader.COL_ATTACK_RATE] = "24"
	w[ItemTableReader.COL_CRITICAL] = "3"
	w[94] = "6" # Range: a sword reaches 6 (retail ITEM_CH_SWORD_01_A_DEF)
	var sword: ItemTableReader.Item = ItemTableReader.parse(("\t".join(w) + "\n").to_utf16_buffer()).get(3632)
	_check(sword != null and sword.is_weapon(), "the sword parses and is a weapon")
	if sword != null:
		_check(sword.phys_atk == Vector2i(15, 16), "physical attack 15~16 (got %s)" % str(sword.phys_atk))
		_check(sword.mag_atk == Vector2i(25, 28), "magical attack 25~28 (got %s)" % str(sword.mag_atk))
		_check(sword.durability == 62 and sword.attack_rate == 24 and sword.critical == 3, "durability, rate, critical")
		_check(sword.phys_reinforce == Vector2i(306, 342), "phys reinforce tenths (got %s)" % str(sword.phys_reinforce))
		_check(sword.attack_range == 6, "column 94 is the sword's range 6 (got %d)" % sword.attack_range)
		# The tooltip's own lines are ItemTooltipLines' (round 731,
		# item_tooltip_lines_test); here only the columns it reads.
		_check(sword.critical_upper == 0 and sword.phys_atk_upper == Vector2i.ZERO and sword.plus_incs.size() == 8,
			"round 731's columns parse on a short row (crit upper %d, atk upper %s, %d increments)" % [
				sword.critical_upper, str(sword.phys_atk_upper), sword.plus_incs.size()])

	# Fixed-point stats in both readers, including the upper quality bounds.
	var decimals := w.duplicate()
	decimals[57] = "99.0"
	decimals[63] = " 63.0 "
	decimals[64] = "78.5"
	for i in range(95, 118):
		decimals[i] = "42.00" if i % 2 == 0 else "33.75"
	var d: ItemTableReader.Item = ItemTableReader.parse("\t".join(decimals).to_utf16_buffer()).get(3632)
	_check(d.durability == 63 and d.durability_max == 78 and d.max_stack == 1, "decimal durability, strict stack limit")
	_check(d.phys_atk == Vector2i(33, 33) and d.phys_atk_upper == Vector2i(42, 42)
		and d.mag_atk == Vector2i(42, 42) and d.mag_atk_upper == Vector2i(33, 33), "decimal attack ranges")
	_check(d.phys_reinforce == Vector2i(33, 33) and d.phys_reinforce_upper == Vector2i(42, 42)
		and d.mag_reinforce == Vector2i(33, 33) and d.mag_reinforce_upper == Vector2i(42, 42), "decimal reinforcement ranges")
	_check(d.attack_rate == 33 and d.attack_rate_upper == 42 and d.critical == 42 and d.critical_upper == 33
		and d.plus_incs[ItemTableReader.PLUS_INC_PA] == 33.75, "hit and critical, preserving fractional plus increments")
	for malformed in ["4.2x", "9.2.3", "5.+3", "2.", "1e2"]:
		decimals[95] = malformed
		_check(ItemTableReader._int_at(decimals, 95) == 0, "malformed stat rejected: " + malformed)

	# A bow's range is 180 (retail ITEM_CH_BOW_01_A_DEF, column 94); a row cut
	# short before column 94 has no range at all, 0, not a neighbour's value.
	var bow_cols := w.duplicate()
	bow_cols[ItemTableReader.COL_ID] = "3636"
	bow_cols[ItemTableReader.COL_CODE_NAME] = "ITEM_CH_BOW_01_A_DEF"
	bow_cols[ItemTableReader.COL_NAME] = "Hunting Bow"
	bow_cols[ItemTableReader.COL_TYPE_ID4] = "6"
	bow_cols[94] = "180"
	var short_cols := w.slice(0, 90)
	short_cols[ItemTableReader.COL_ID] = "3999"
	var ranged := ItemTableReader.parse(("\t".join(bow_cols) + "\n" + "\t".join(short_cols) + "\n").to_utf16_buffer())
	var bow: ItemTableReader.Item = ranged.get(3636)
	var cut: ItemTableReader.Item = ranged.get(3999)
	_check(bow != null and bow.attack_range == 180, "column 94 is the bow's range 180 (got %s)" % (str(bow.attack_range) if bow != null else "-"))
	_check(cut != null and cut.attack_range == 0, "a row too short for column 94 has range 0 (got %s)" % (str(cut.attack_range) if cut != null else "-"))

	# display_name: the client's own English name or nothing -- never the
	# archive's mangled column 3, never an id. Shapes taken from the real
	# archive (2026-09-19): the potion's row has column 3 "HP ?? ??" and its
	# SN_ key resolves in textdata_object with 0-based column 7 "0" and column
	# 8 the English; a weapon's column 3 is English and stands in when no table is
	# given; a name of only "?" or digits shows nothing.
	var potion_cols := _row("4", "HP ?? ??", "", 54).split("\t")
	potion_cols[ItemTableReader.COL_CODE_NAME] = "ITEM_ETC_HP_POTION_01"
	potion_cols[ItemTableReader.COL_NAME_STRID] = "SN_ITEM_ETC_HP_POTION_01"
	var sword_cols := _row("3632", "Copper Sword", "", 54).split("\t")
	sword_cols[ItemTableReader.COL_CODE_NAME] = "ITEM_CH_SWORD_01_A_DEF"
	sword_cols[ItemTableReader.COL_NAME_STRID] = "SN_ITEM_CH_SWORD_01_A_DEF"
	var name_items := ItemTableReader.parse(("\t".join(potion_cols) + "\n" + "\t".join(sword_cols) + "\n").to_utf16_buffer())
	var potion: ItemTableReader.Item = name_items.get(4)
	var copper: ItemTableReader.Item = name_items.get(3632)
	_check(potion != null and copper != null, "name fixture rows parse")
	if potion != null and copper != null:
		# The object table in the real file's shape (0-based): column 7 holds
		# "0", column 8 -- the parser's first choice -- the English.
		var object_names := UiTextTable.parse(
			"1\tSN_ITEM_ETC_HP_POTION_01\tHP\t\t\t\t\t0\tHP Recovery Herb\n".to_utf16_buffer())
		_check(potion.display_name(object_names) == "HP Recovery Herb",
			"potion resolves through the object table (got '%s')" % potion.display_name(object_names))
		# The UI-string catalog has no SN_ITEM_ keys: nothing resolves, and the
		# mangled column 3 must NOT be shown.
		var ui_strings := UiTextTable.parse("1\tUIIT_STT_GOLD\t\t\t\t\t\t\tGold\n".to_utf16_buffer())
		_check(potion.display_name(ui_strings) == "",
			"potion through the UI catalog shows nothing, not 'HP ?? ??' (got '%s')" % potion.display_name(ui_strings))
		_check(potion.display_name(null) == "", "potion with no table shows nothing")
		_check(copper.display_name(null) == "Copper Sword", "an English column 3 stands in when no table is given")
		_check(copper.display_name(ui_strings) == "Copper Sword", "an English column 3 stands in when the key is unknown")
	_check(ItemTableReader.Item.reads_as_english("Copper Sword"), "reads_as_english: plain English")
	_check(not ItemTableReader.Item.reads_as_english("HP ?? ??"), "reads_as_english: question marks rejected")
	_check(not ItemTableReader.Item.reads_as_english("회복 약"), "reads_as_english: Hangul rejected")
	_check(not ItemTableReader.Item.reads_as_english("12 34"), "reads_as_english: digits only rejected")
	_check(not ItemTableReader.Item.reads_as_english("   "), "reads_as_english: blank rejected")

	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)
