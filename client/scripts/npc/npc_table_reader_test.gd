extends SceneTree

## Exercises NpcTableReader against synthetic tables (never real game data),
## shaped like the real ones:
##   godot4 --headless --path client --script res://scripts/npc/npc_table_reader_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _init() -> void:
	# npcpos.txt: npc id, region id, X, Y, Z. Region 25257 is 98/169 and
	# 25001 is 97/169 under the (x << 8) | y key this project uses
	# everywhere else.
	var positions := "\t".join(["2023", "25257", "659.73999", "0.0", "981.13"]) + "\n" \
		+ "\t".join(["2015", "25001", "183.8", "-35.990002", "913.08002"]) + "\n" \
		+ "// a comment row the real files carry\n" \
		+ "\t".join(["short", "row"]) + "\n"
	var spawns := NpcTableReader.parse_positions(positions.to_utf16_buffer())
	_check(spawns.size() == 2, "two spawns parsed, comment and short row skipped (got %d)" % spawns.size())
	if spawns.size() == 2:
		_check(spawns[0].npc_id == 2023, "npc id (got %d)" % spawns[0].npc_id)
		_check(spawns[0].region_x == 98 and spawns[0].region_y == 169,
			"25257 decodes to region 98/169 (got %d/%d)" % [spawns[0].region_x, spawns[0].region_y])
		_check(spawns[1].region_x == 97 and spawns[1].region_y == 169,
			"25001 decodes to region 97/169 (got %d/%d)" % [spawns[1].region_x, spawns[1].region_y])
		_check(is_equal_approx(spawns[0].local_position.x, 659.73999)
			and is_equal_approx(spawns[0].local_position.z, 981.13),
			"local position round-trips (got %s)" % spawns[0].local_position)
		# The middle column is height, not a second horizontal axis -- the
		# same X/Y/Z order the rest of this project's region-local data uses.
		_check(is_equal_approx(spawns[1].local_position.y, -35.990002),
			"the middle column is height (got %f)" % spawns[1].local_position.y)

	# characterdata: wide rows where the .bsr path is not at a fixed index,
	# which is why it is found by content.
	var wide := PackedStringArray()
	wide.resize(104)
	wide.fill("0")
	wide[0] = "1"
	wide[1] = "2023"
	wide[2] = "NPC_CH_PRIEST"
	wide[52] = "npc\\npc\\chinaquest_priest.bsr"
	var narrow := PackedStringArray()
	narrow.resize(60)
	narrow.fill("0")
	narrow[0] = "1"
	narrow[1] = "2015"
	narrow[2] = "NPC_CH_TICKET"
	# Deliberately a different column, to prove the index isn't assumed.
	narrow[31] = "npc\\npc\\chinasystem_bookmakergirl.bsr"

	var models := NpcTableReader.parse_models(("\t".join(wide) + "\n").to_utf16_buffer())
	models = NpcTableReader.parse_models(("\t".join(narrow) + "\n").to_utf16_buffer(), models)
	_check(models.size() == 2, "two models parsed (got %d)" % models.size())
	_check(models.get(2023, "") == "npc\\npc\\chinaquest_priest.bsr",
		"model path found at column 52 (got %s)" % models.get(2023, ""))
	_check(models.get(2015, "") == "npc\\npc\\chinasystem_bookmakergirl.bsr",
		"model path found at a different column too (got %s)" % models.get(2015, ""))

	# A character put together in its file (round 1038).
	narrow[31] = "Char\\China\\shinmu.cpd"
	var put_together := NpcTableReader.parse_models(("\t".join(narrow) + "\n").to_utf16_buffer())
	_check(put_together.get(2015, "") == "Char\\China\\shinmu.cpd", "a .cpd is a model (got %s)" % put_together.get(2015, ""))

	# A row with no model at all must not invent one.
	var modelless := PackedStringArray()
	modelless.resize(20)
	modelless.fill("0")
	modelless[1] = "9999"
	var none := NpcTableReader.parse_models(("\t".join(modelless) + "\n").to_utf16_buffer())
	_check(none.is_empty(), "a row with no .bsr yields no entry (got %d)" % none.size())

	# id -> display name, the other half of the same join. An NPC placed
	# from npcpos.txt carries an id and nothing else, so this is what lets
	# it be labelled with what the game calls it.
	#
	# The text table is UTF-16, tab separated, with the key in column 1 and
	# the English name in a later column -- UiTextTable picks that column by
	# content, so the row here is shaped like a real one.
	var names_text := "1\tSN_NPC_CH_PRIEST\t\uc2b9\ub824\t\t\t\t\t\tPriest\n" \
		+ "1\tSN_NPC_CH_TICKET\t\ud45c\t\t\t\t\t\tTicket Seller\n"
	var names := UiTextTable.parse(names_text.to_utf16_buffer())

	var keyed := PackedStringArray()
	keyed.resize(104)
	keyed.fill("0")
	keyed[1] = "2023"
	keyed[2] = "SN_NPC_CH_PRIEST"
	keyed[52] = "npc\\npc\\chinaquest_priest.bsr"
	var unknown := PackedStringArray()
	unknown.resize(104)
	unknown.fill("0")
	unknown[1] = "2099"
	unknown[2] = "SN_NPC_CH_NOT_IN_THE_TABLE"
	unknown[52] = "npc\\npc\\whoever.bsr"

	var named := NpcTableReader.parse_names(
		("\t".join(keyed) + "\n" + "\t".join(unknown) + "\n").to_utf16_buffer(), names)
	_check(named.get(2023, "") == "Priest",
		"an id resolves to its display name (got %s)" % str(named.get(2023, "-")))
	_check(not named.has(2099),
		"a key the text table does not know is left out, not labelled SN_... (got %s)"
			% str(named.get(2099, "-")))
	_check(NpcTableReader.parse_names(("\t".join(keyed) + "\n").to_utf16_buffer(), null).is_empty(),
		"no text table means no names rather than a crash")

	# code name -> model: the join that does not go through a display name
	# at all, so it comes out the same whatever language columns an archive
	# carries. The default prefix keeps it to player bodies; "" takes every
	# row that has a code and a model.
	var body := PackedStringArray()
	body.resize(104)
	body.fill("0")
	body[1] = "1907"
	body[2] = "CHAR_CH_MAN_FIGHTER"
	body[46] = "16"
	body[47] = "50"
	body[52] = "char\\china\\chinaman_fighter.bsr"
	var mob := PackedStringArray()
	mob.resize(104)
	mob.fill("0")
	mob[1] = "1933"
	mob[2] = "MOB_CH_MANGNYANG"
	mob[46] = "8"
	mob[47] = "22"
	mob[52] = "mob\\china\\mangnyang.bsr"
	var coded_rows := ("\t".join(body) + "\n" + "\t".join(mob) + "\n" + "\t".join(modelless) + "\n").to_utf16_buffer()
	var bodies := NpcTableReader.parse_models_by_code(coded_rows)
	_check(bodies.size() == 1 and bodies.get("CHAR_CH_MAN_FIGHTER", "") == "char\\china\\chinaman_fighter.bsr",
		"the default prefix takes the CHAR_ row only (got %s)" % str(bodies))
	var everything := NpcTableReader.parse_models_by_code(coded_rows, {}, "")
	_check(everything.size() == 2 and everything.get("MOB_CH_MANGNYANG", "") == "mob\\china\\mangnyang.bsr",
		"an empty prefix takes the MOB_ row too, and a row with no model is left out (got %s)" % str(everything))

	# The walk/run speeds (columns 46/47, world units per second -- the words
	# the server's deserializer keeps at +0xe4/+0xe6 and its movers apply).
	var speeds := NpcTableReader.parse_speeds_by_code(coded_rows)
	_check(speeds.size() == 1 and speeds.get("CHAR_CH_MAN_FIGHTER", []) == [16.0, 50.0],
		"the player row's speeds read as walk 16 / run 50 (got %s)" % str(speeds))
	var all_speeds := NpcTableReader.parse_speeds_by_code(coded_rows, {}, "")
	_check(all_speeds.get("MOB_CH_MANGNYANG", []) == [8.0, 22.0],
		"an empty prefix reads the Mangyang's 8 / 22 too (got %s)" % str(all_speeds.get("MOB_CH_MANGNYANG", [])))

	# BCRadius (column 50, world units), the base of the reach band. Rows
	# shaped like the retail ones: a player body 4, a Mangyang 6, a Yeoha 11.
	# A row cut short before column 50 and a row whose column 50 is not a
	# number must be skipped, not read as a radius of 0.
	var yeoha := PackedStringArray()
	yeoha.resize(104)
	yeoha.fill("0")
	yeoha[1] = "1943"
	yeoha[2] = "MOB_CH_YEOHA"
	yeoha[50] = "11"
	body[50] = "4"
	mob[50] = "6"
	var short_row := PackedStringArray()
	short_row.resize(50)
	short_row.fill("0")
	short_row[1] = "1950"
	short_row[2] = "MOB_CH_TOMBSTONE_CLON"
	var junk_row := PackedStringArray()
	junk_row.resize(104)
	junk_row.fill("0")
	junk_row[1] = "1941"
	junk_row[2] = "MOB_CH_STONEGHOST"
	junk_row[50] = "xxx"
	var radius_rows := ("\t".join(body) + "\n" + "\t".join(mob) + "\n" + "\t".join(yeoha) + "\n"
		+ "\t".join(short_row) + "\n" + "\t".join(junk_row) + "\n").to_utf16_buffer()
	var radii := NpcTableReader.parse_bc_radius_by_code(radius_rows)
	_check(radii.get("CHAR_CH_MAN_FIGHTER", -1) == 4 and radii.get("MOB_CH_MANGNYANG", -1) == 6
		and radii.get("MOB_CH_YEOHA", -1) == 11,
		"column 50 reads the body's 4, the Mangyang's 6 and the Yeoha's 11 (got %s)" % str(radii))
	_check(not radii.has("MOB_CH_TOMBSTONE_CLON"), "a row too short for column 50 is skipped (got %s)" % str(radii))
	_check(not radii.has("MOB_CH_STONEGHOST"), "a non-numeric column 50 is skipped, not read as 0 (got %s)" % str(radii))
	var body_radii := NpcTableReader.parse_bc_radius_by_code(radius_rows, {}, "CHAR_")
	_check(body_radii.size() == 1 and body_radii.get("CHAR_CH_MAN_FIGHTER", -1) == 4,
		"a CHAR_ prefix keeps only the body row (got %s)" % str(body_radii))

	# Round 1031: a boss with a model for each shape, a plain monster, and an
	# upper-case file name.
	var boss := PackedStringArray(mob)
	boss[2] = "MOB_TEST_MASK"
	boss[52] = "mob\\test\\mask.bsr, mob\\test\\mask_t2.BSR,mob\\test\\mask_t3.bsr"
	var shapes := NpcTableReader.parse_shape_models(("\t".join(mob) + "\n" + "\t".join(boss) + "\n").to_utf16_buffer())
	_check(shapes.size() == 1 and (shapes.get("MOB_TEST_MASK", PackedStringArray()) as PackedStringArray).size() == 3,
		"only the row with several models is kept (got %s)" % str(shapes))
	var shape_models: PackedStringArray = shapes.get("MOB_TEST_MASK", PackedStringArray())
	_check(NpcTableReader.shape_model(shape_models, 0) == "mob\\test\\mask.bsr" and NpcTableReader.shape_model(shape_models, 5) == "mob\\test\\mask_t2.BSR"
		and NpcTableReader.shape_model(shape_models, 6) == "mob\\test\\mask_t3.bsr", "shapes 0, 5 and 6 draw the first, second and third model")
	_check(NpcTableReader.shape_model(PackedStringArray(["a.bsr", "b.bsr"]), 6) == "", "a third shape without a third model names none")

	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)
