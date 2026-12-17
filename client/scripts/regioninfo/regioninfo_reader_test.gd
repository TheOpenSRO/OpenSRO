extends SceneTree

## Exercises RegioninfoReader and RegioninfoNames against synthetic
## regioninfo-shaped buffers (never real game data), run headless:
## `godot4 --headless --path client --script res://scripts/regioninfo/regioninfo_reader_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _bytes(text: String) -> PackedByteArray:
	return text.to_ascii_buffer()

## Joins fields with real tabs and terminates with CRLF, the way the real
## file does. A field may be a String or raw bytes (for a name, which is
## really EUC-KR and so cannot be expressed as ASCII).
func _line(fields: Array) -> PackedByteArray:
	var out := PackedByteArray()
	for i in range(fields.size()):
		if i > 0:
			out.append(0x09)
		var f = fields[i]
		out.append_array(f if f is PackedByteArray else _bytes(f))
	out.append(0x0D)
	out.append(0x0A)
	return out

func _initialize() -> void:
	# Two high bytes standing in for a real EUC-KR name, plus a second,
	# longer one so the keys are clearly distinguishable.
	var name_a := PackedByteArray([0xc0, 0xe5])
	var name_b := PackedByteArray([0xb5, 0xb7, 0xc8, 0xb2])

	var compact := _line(["#FIELD", "Outside", "22", "31", "ALL", "0", "0", "0", "0"])
	compact.append_array(_line(["#TOWN", name_a, "22", "31", "RECT", "100", "100", "300", "300"]))
	compact.append_array(_line(["#TOWN", "Market", "23", "31", "ALL", "0", "0", "0", "0"]))
	var flat := RegioninfoReader.parse(compact)
	_check(flat != null and flat.zone_for_position(31, 23, 80, 80) == 2, "inline whole-town claim")
	_check(flat != null and flat.zone_for_position(31, 22, 150, 150) == 1, "inline town rectangle beats the field")
	_check(flat != null and flat.zone_for_position(31, 22, 400, 400) == 0, "outside the rectangle stays a field")

	var data := PackedByteArray()
	data.append_array(_line(["\t", "", ""]))                      # padding line
	data.append_array(_line(["#TOWN", name_a, "", ""]))
	data.append_array(_line(["168", "98", "ALL", "", ""]))        # whole region
	data.append_array(_line(["169", "97", "RECT", "0", "220", "1920", "220"]))
	data.append_array(_line([]))
	data.append_array(_line(["#FIELD", name_b, ""]))
	data.append_array(_line(["169", "97", "RECT", "1720", "0", "1720", "1920"]))
	data.append_array(_line(["100", "100", "ALL"]))
	data.append_array(_line(["#BOGUS", name_a]))                  # unknown kind
	data.append_array(_line(["1", "2", "SOMETHINGELSE"]))         # unknown token

	var table := RegioninfoReader.parse(data)
	_check(table != null, "parses a real-shaped buffer")
	if table != null:
		_check(table.zones.size() == 2, "keeps only the real TOWN/FIELD sections (got %d)" % table.zones.size())
		_check(table.zones[0].kind == "TOWN", "reads the real section kind")
		_check(table.zones[1].kind == "FIELD", "reads a real FIELD section")
		_check(table.zones[0].name_key == "c0e5", "hex name key from the real raw bytes (got %s)" % table.zones[0].name_key)
		_check(table.zones[1].name_key == "b5b7c8b2", "hex name key for the longer name (got %s)" % table.zones[1].name_key)
		_check(table.zones[0].name_bytes == name_a, "keeps the real name bytes undecoded")

		# Column order really is <y> then <x>.
		var first: RegioninfoReader.Claim = table.zones[0].claims[0]
		_check(first.region_y == 168 and first.region_x == 98, "reads <y> then <x> (got x=%d y=%d)" % [first.region_x, first.region_y])
		_check(first.whole_region, "ALL is a whole-region claim")
		_check(first.rect.is_empty(), "an ALL claim carries no rect")

		var second: RegioninfoReader.Claim = table.zones[0].claims[1]
		_check(not second.whole_region, "RECT is a partial claim")
		_check(second.rect.size() == 4 and second.rect[0] == 0 and second.rect[3] == 220, "carries RECT's four real numbers unread")

		_check(table.zones[1].claims.size() == 2, "unknown tokens are skipped, real ones kept (got %d)" % table.zones[1].claims.size())

		_check(table.zone_indices_for(98, 168) == [0], "resolves a region claimed once")
		_check(table.zone_indices_for(97, 169).size() == 2, "a split region lists both real zones")
		_check(table.zone_indices_for(1, 1).is_empty(), "an unclaimed region lists nothing")

		_check(table.sole_zone_for(98, 168) == 0, "a whole-region claim resolves")
		_check(table.sole_zone_for(97, 169) == -1, "a region split between two zones stays ambiguous")
		_check(table.sole_zone_for(1, 1) == -1, "an unclaimed region stays ambiguous")

		# A region claimed once but only partially still depends on where
		# you stand, so the region-only answer declines.
		var partial := PackedByteArray()
		partial.append_array(_line(["#TOWN", name_a]))
		partial.append_array(_line(["50", "60", "RECT", "0", "0", "10", "10"]))
		var partial_table := RegioninfoReader.parse(partial)
		_check(partial_table != null and partial_table.sole_zone_for(60, 50) == -1, "a lone RECT claim declines a region-only answer")

	# --- the real client's own resolution order ---
	# Region y=169 x=98 is shaped like the real table's own rows: a whole
	# region belonging to one zone, with a box carved out for another.
	var split := PackedByteArray()
	split.append_array(_line(["#TOWN", name_a]))
	split.append_array(_line(["169", "98", "ALL"]))
	split.append_array(_line(["#FIELD", name_b]))
	split.append_array(_line(["169", "98", "RECT", "100", "200", "300", "400"]))
	var split_table := RegioninfoReader.parse(split)
	_check(split_table != null, "parses a split region")
	if split_table != null:
		_check(split_table.default_zone_for(98, 169) == 0, "the ALL row is the region's default")
		_check(split_table.sole_zone_for(98, 169) == -1, "a region with a RECT has no region-only answer")
		_check(split_table.zone_for_position(98, 169, 200.0, 300.0) == 1, "a point inside the box takes the box's zone")
		_check(split_table.zone_for_position(98, 169, 50.0, 300.0) == 0, "a point outside falls back to the default")
		_check(split_table.zone_for_position(98, 169, 200.0, 500.0) == 0, "outside on the z axis falls back too")
		# The real test is inclusive on all four sides.
		_check(split_table.zone_for_position(98, 169, 100.0, 200.0) == 1, "the box's min corner is inside")
		_check(split_table.zone_for_position(98, 169, 300.0, 400.0) == 1, "the box's max corner is inside")
		_check(split_table.zone_for_position(98, 169, 99.99, 300.0) == 0, "just outside the min edge is out")
		_check(split_table.zone_for_position(98, 169, 300.01, 400.0) == 0, "just outside the max edge is out")
		_check(split_table.zone_for_position(1, 1, 0.0, 0.0) == -1, "an unclaimed region has no zone at any position")

		# The real table really does contain zero-thickness and inverted
		# boxes; under the client's own inclusive test they match only an
		# exact coordinate, or nothing. Reproduced rather than corrected.
		var degenerate := PackedByteArray()
		degenerate.append_array(_line(["#TOWN", name_a]))
		degenerate.append_array(_line(["167", "99", "RECT", "0", "220", "1920", "220"]))
		degenerate.append_array(_line(["#FIELD", name_b]))
		degenerate.append_array(_line(["167", "99", "ALL"]))
		var deg_table := RegioninfoReader.parse(degenerate)
		_check(deg_table != null and deg_table.zone_for_position(99, 167, 500.0, 220.0) == 0, "a zero-thickness box still matches its exact line")
		_check(deg_table != null and deg_table.zone_for_position(99, 167, 500.0, 221.0) == 1, "one unit off that line falls back to the default")

		var inverted := PackedByteArray()
		inverted.append_array(_line(["#TOWN", name_a]))
		inverted.append_array(_line(["10", "20", "RECT", "300", "0", "100", "1920"]))
		inverted.append_array(_line(["#FIELD", name_b]))
		inverted.append_array(_line(["10", "20", "ALL"]))
		var inv_table := RegioninfoReader.parse(inverted)
		_check(inv_table != null and inv_table.zone_for_position(20, 10, 200.0, 500.0) == 1, "an inverted box matches nothing and the default stands")

		# Nine real regions carry two ALL rows from different sections. The
		# client's loader overwrites the region's record each time, so the
		# later row wins -- taking the first would name them wrongly.
		var twice := PackedByteArray()
		twice.append_array(_line(["#TOWN", name_a]))
		twice.append_array(_line(["153", "102", "ALL"]))
		twice.append_array(_line(["#FIELD", name_b]))
		twice.append_array(_line(["153", "102", "ALL"]))
		var twice_table := RegioninfoReader.parse(twice)
		_check(twice_table != null and twice_table.default_zone_for(102, 153) == 1, "the last ALL row wins, not the first")
		_check(twice_table != null and twice_table.sole_zone_for(102, 153) == 1, "a doubly-claimed region still answers, with the later zone")
		_check(twice_table != null and twice_table.zone_for_position(102, 153, 5.0, 5.0) == 1, "position lookup uses the same later default")

	_check(RegioninfoReader.parse(PackedByteArray()) == null, "rejects an empty buffer")
	_check(RegioninfoReader.parse(_bytes("no sections here\r\n")) == null, "rejects a buffer with no real section")

	# --- names / overrides ---
	RegioninfoNames.clear_overrides()
	_check(RegioninfoNames.display_for("c0e5bec8") == "Jangan", "a real known key gets this project's own name")
	_check(RegioninfoNames.display_for("deadbeef") == "", "an unknown key resolves to nothing, not a guess")

	RegioninfoNames.set_override("c0e5bec8", "장안")
	_check(RegioninfoNames.display_for("c0e5bec8") == "장안", "an override wins over the default")
	RegioninfoNames.set_overrides({"deadbeef": "Somewhere", "b5b7c8b2": "Dunhuang"})
	_check(RegioninfoNames.display_for("deadbeef") == "Somewhere", "an override can name a key the defaults never had")
	_check(RegioninfoNames.display_for("b5b7c8b2") == "Dunhuang", "set_overrides merges rather than replaces")
	_check(RegioninfoNames.display_for("c0e5bec8") == "장안", "merging keeps earlier overrides")
	RegioninfoNames.clear_overrides()
	_check(RegioninfoNames.display_for("c0e5bec8") == "Jangan", "clearing restores the defaults")

	if table != null:
		RegioninfoNames.set_override("c0e5", "Test Town")
		_check(RegioninfoNames.display_for_region(table, 98, 168) == "Test Town", "resolves a region straight to a display name")
		_check(RegioninfoNames.display_for_region(table, 97, 169) == "", "a split region has no region-only name")
		RegioninfoNames.clear_overrides()
	if split_table != null:
		RegioninfoNames.set_overrides({"c0e5": "Town", "b5b7c8b2": "Field"})
		_check(RegioninfoNames.display_for_position(split_table, 98, 169, 200.0, 300.0) == "Field", "a position inside the box names the box's zone")
		_check(RegioninfoNames.display_for_position(split_table, 98, 169, 50.0, 50.0) == "Town", "a position outside names the default zone")
		RegioninfoNames.clear_overrides()
	_check(RegioninfoNames.display_for_position(null, 0, 0, 0.0, 0.0) == "", "position lookup tolerates a null table")
	_check(RegioninfoNames.display_for_region(null, 0, 0) == "", "tolerates a null table")

	_check(RegioninfoNames.DEFAULT_NAMES.size() == 15, "ships a name for each of the 15 real zones (got %d)" % RegioninfoNames.DEFAULT_NAMES.size())

	# The English table (Data.pk2's root regioninfo.txt, round 612): ASCII
	# names and a third group column; the zone music is keyed by these names.
	# Reached through the script's constant map and has_method so a reader
	# without them FAILS here rather than failing to parse.
	var consts := (RegioninfoReader as Script).get_script_constant_map()
	_check(consts.get("ENGLISH_PATH", "") == "regioninfo.txt", "the reader names the English table's path (regioninfo.txt at Data.pk2's root)")
	_check(consts.get("SHADER_PATH", "") == "Shader\\regioninfo.txt", "and still the Shader\\ copy the zone label reads")
	var english := PackedByteArray()
	english.append_array(_line(["#TOWN", "TestTown", "", "", ""]))
	english.append_array(_line(["10", "20", "ALL", "", "", ""]))
	english.append_array(_line(["#FIELD", "TestField", "testgroup", "", ""]))
	english.append_array(_line(["10", "20", "RECT", "0", "0", "100", "1920"]))
	english.append_array(_line(["11", "20", "ALL"]))
	var en_table := RegioninfoReader.parse(english)
	_check(en_table != null and en_table.has_method("zone_name_for_position"), "a table answers zone_name_for_position")
	if en_table != null and en_table.has_method("zone_name_for_position"):
		_check(en_table.call("zone_name_for_position", 20, 10, 50.0, 900.0) == "TestField", "a RECT claim names its zone in English")
		_check(en_table.call("zone_name_for_position", 20, 10, 500.0, 900.0) == "TestTown", "outside it the region's ALL zone")
		_check(en_table.call("zone_name_for_position", 20, 11, 5.0, 5.0) == "TestField", "a section with a group column still claims its regions")
		_check(en_table.call("zone_name_for_position", 1, 1, 5.0, 5.0) == "", "an unclaimed region has no name")

	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)
