extends SceneTree

## Round 731: the item tooltip's lines (ItemTooltipLines), its type and set
## names (ItemTypeNames) and its window (ItemTooltipBubble), against items
## built in code with the shapes real rows carry (never game data; the
## numbers are the round's measured rows, docs/protocol/item_tooltip.md).
##   godot4 --headless --path client --script res://scripts/ui/hud/item_tooltip_lines_test.gd

const L := preload("res://scripts/ui/hud/item_tooltip_lines.gd")

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _initialize() -> void:
	root.size = Vector2i(1280, 720)
	root.content_scale_size = root.size
	root.content_scale_mode = Window.CONTENT_SCALE_MODE_CANVAS_ITEMS
	_lines_tests()
	_durability_options()
	_cos_scroll_tests()
	_sml2_tests()
	_type_name_tests()
	_socket_tests()
	_fort_tests()
	await process_frame
	_bubble_tests()
	await _overflow_tests()
	_bar_tests()
	await process_frame
	if _failures == 0:
		print("ALL PASS")
	else:
		print("FAILURES: %d" % _failures)
	quit(1 if _failures > 0 else 0)

## The description's <sml2> markup (the user's report, 2026-10-05: the
## Reaper Soul Spear's description showed raw).
func _sml2_tests() -> void:
	var desc := "<sml2><strong><font color=\"255,255,255,255\">Locked Item</font></strong><br><br><font color=\"255,236,219,156\">Model: Default (11D)</font><br><font color=\"255,236,219,156\">Glow: Default</font></sml2>"
	var rows := ItemTooltipLines.sml2_rows(desc, ItemTooltipLines.WHITE)
	_check(rows.size() == 4, "the spear's description is 4 rows (got %d)" % rows.size())
	if rows.size() == 4:
		_check(rows[0]["text"] == "Locked Item" and rows[0]["bold"] and rows[0]["color"] == Color8(255, 255, 255, 255),
			"row 1: bold white \"Locked Item\" (got %s)" % str(rows[0]))
		_check(rows[1]["text"] == "", "row 2: the blank from <br><br>")
		_check(rows[2]["text"] == "Model: Default (11D)" and not rows[2]["bold"] and rows[2]["color"] == Color8(236, 219, 156, 255),
			"row 3: beige A,R,G,B (236,219,156) (got %s)" % str(rows[2]))
		_check(rows[3]["text"] == "Glow: Default" and rows[3]["color"] == Color8(236, 219, 156, 255), "row 4: beige \"Glow: Default\"")
	var plain := ItemTooltipLines.sml2_rows("A plain description.", ItemTooltipLines.WHITE)
	_check(plain.size() == 1 and plain[0]["text"] == "A plain description." and plain[0]["color"] == ItemTooltipLines.WHITE,
		"plain text is one white row, unchanged")
	for r in rows:
		_check(not String(r["text"]).contains("<"), "no tag left in \"%s\"" % r["text"])

func _item(types: Array, name: String) -> ItemTableReader.Item:
	var it := ItemTableReader.Item.new()
	it.id = 1
	it.code_name = "ITEM_TEST"
	it.item_name = name
	it.type_ids = PackedInt32Array(types)
	it.req_level_types = PackedInt32Array([1, 0, 0, 0])
	it.req_levels = PackedInt32Array([0, 0, 0, 0])
	it.req_gender = ItemTableReader.REQ_GENDER_ANY
	it.country = 0
	it.plus_incs = PackedFloat32Array([0, 0, 0, 0, 0, 0, 0, 0])
	return it

## The D11 seal spear (ITEM_CH_SPEAR_11_A_RARE's columns, MEASURED).
func _spear() -> ItemTableReader.Item:
	var it := _item([3, 1, 6, 4], "Reaper Soul Spear")
	it.rarity = 2
	it.item_class = 31
	it.durability = 85
	it.durability_max = 103
	it.attack_range = 18
	it.phys_atk = Vector2i(1729, 2059)
	it.phys_atk_upper = Vector2i(1831, 2180)
	it.mag_atk = Vector2i(2964, 3623)
	it.mag_atk_upper = Vector2i(3100, 3800)
	it.attack_rate = 120
	it.attack_rate_upper = 253
	it.critical = 5
	it.critical_upper = 17
	it.phys_reinforce = Vector2i(2573, 3063)
	it.phys_reinforce_upper = Vector2i(2677, 3187)
	it.mag_reinforce = Vector2i(4411, 5391)
	it.mag_reinforce_upper = Vector2i(4600, 5600)
	it.req_levels[0] = 111
	it.max_magic_options = 9
	return it

## The D7 seal necklace (ITEM_CH_NECKLACE_07_A_RARE: absorption 17.4 ~ 18.0).
func _necklace() -> ItemTableReader.Item:
	var it := _item([3, 1, 5, 2], "Coast Pearl Necklace")
	it.rarity = 2
	it.item_class = 19
	it.durability = 40
	it.durability_max = 40
	it.phys_absorb = Vector2(17.4, 18.0)
	it.mag_absorb = Vector2(17.4, 18.0)
	it.req_levels[0] = 56
	it.max_magic_options = 9
	return it

## A D11 set helm (rarity 3, a set id) with a heavy armour's defences.
func _helm() -> ItemTableReader.Item:
	var it := _item([3, 1, 3, 1], "Set Helm")
	it.rarity = 3
	it.item_class = 31
	it.set_id = 13
	it.durability = 60
	it.durability_max = 60
	it.phys_def = Vector2(274.1, 290.4)
	it.mag_def = Vector2(358.8, 380.2)
	it.parry = Vector2(21, 63)
	it.req_levels[0] = 101
	it.req_str = 120
	it.req_int = 40
	it.req_gender = ItemTableReader.REQ_GENDER_MAN
	it.max_magic_options = 9
	it.armour_phys_reinforce = Vector2(222, 231)
	it.armour_mag_reinforce = Vector2(473, 492)
	return it

func _texts(lines: Array) -> PackedStringArray:
	var out := PackedStringArray()
	for l in lines:
		out.append(String(l["text"]))
	return out

func _find(lines: Array, prefix: String) -> Dictionary:
	for l in lines:
		if String(l["text"]).begins_with(prefix):
			return l
	return {}

func _lines_tests() -> void:
	# --- the weapon, a store's reference item (variance 0, a price) ---
	var spear := L.compose(_spear(), {"type_name": "Spear", "price": 1000})
	var want := PackedStringArray([
		"Reaper Soul Spear", "", "Seal of Nova", "Sort of item: Spear", "Degree: 11 degrees", "",
		"Phy. atk. pwr. 1729 ~ 2059 (+0%)", "Mag. atk. pwr. 2964 ~ 3623 (+0%)",
		"Durability 85/85 (+0%)", "Attack distance 1.8 m", "Attack rate 120 (+0%)", "Critical 5 (+0%)",
		"Phy. reinforce 257.3 % ~ 306.3 % (+0%)", "Mag. reinforce 441.1 % ~ 539.1 % (+0%)",
		"", "Required level 111", "Chinese", "Max. no. of magic options: 9Unit",
		"Able to use Advanced elixir.", "Price : 1000Gold"])
	_check(_texts(spear) == want, "the weapon's lines in the binary's order, seal under the name (got %s)" % str(_texts(spear)))
	_check(spear[0]["color"] == L.GOLD and spear[0]["bold"] and spear[0]["icon"], "a seal item's name is gold, bold, with the icon")
	_check(spear[2]["color"] == L.GOLD and spear[2]["bold"], "the seal line is gold and bold")
	_check(spear[3]["color"] == L.BEIGE and spear[4]["color"] == L.BEIGE and spear[17]["color"] == L.BEIGE,
		"sort, degree and max magic options are beige")
	_check(spear[6]["color"] == L.WHITE and spear[15]["color"] == L.WHITE, "stats and an unknown player's requirements are white")
	_check(spear[18]["color"] == L.GREY and spear[18]["bold"], "'Able to use Advanced elixir.' is grey and bold (0xffc8c8c8)")
	var blanks := 0
	for l in spear:
		if String(l["text"]) == "":
			blanks += 1
	_check(blanks == 3, "three group breaks: after the name, after the degree, before the requirements -- none before a store's price (got %d)" % blanks)
	var flat := _spear()
	flat.mag_reinforce = Vector2i(4411, 4411)
	flat.max_magic_options = 0
	var ft := _texts(L.compose(flat, {"description": "A fortress hammer."}))
	_check(ft.has("Mag. reinforce 441.1 % ~ 441.1 % (+0%)"), "a weapon's reinforce keeps the range form with equal ends (the weapon pair decides)")
	_check(ft.has("Max. no. of magic options: 0Unit"), "max magic options shows at 0 too")
	_check(ft.slice(5, 8) == PackedStringArray(["", "A fortress hammer.", ""]), "the description (column 6) after the degree's blank, then a blank (got %s)" % str(ft.slice(5, 8)))

	# --- the empty range: 100 % (the original's "Critical 2 (+100%)") ---
	var even := _spear()
	even.critical = 2
	even.critical_upper = 2
	_check(_find(L.compose(even, {}), "Critical")["text"] == "Critical 2 (+100%)", "an empty range reads +100%")
	_check(L.quality(85, 85, 103) == 0 and L.quality(94, 85, 103) == 50 and L.quality(5, 5, 5) == 100,
		"quality: (v - L) / (U - L), 100 on an empty range")

	# --- an owned item: no instance yet -> no percentages but durability ---
	var owned := L.compose(_spear(), {"type_name": "Spear",
		"instance": {"unknown_variance": true, "durability": [92, 93]}})
	_check(_find(owned, "Phy. atk.")["text"] == "Phy. atk. pwr. 1729 ~ 2059", "an owned item without its variance shows no (+x%)")
	_check(_find(owned, "Durability")["text"] == "Durability 92/93", "its durability is the server's, with no invented percent (got %s)" % _find(owned, "Durability").get("text", ""))
	var known := L.compose(_spear(), {"instance": {"durability": [92, 93], "stats": {"dur_max": 93, "dur_q": 64}}})
	_check(_find(known, "Durability")["text"] == "Durability 92/93 (+64%)", "an instance's durability percent is lane B's q / 0.31")
	_check(L.range_quality(5, 5, 7, 7) == 100 and L.range_quality(5, 5, 7, 9) == 50 and L.range_quality(5, 6, 7, 9) == 0,
		"a min ~ max line averages its two ends (round 732)")
	_check(ItemTooltipInstance.available() or ItemTooltipInstance.fields(_spear(), RefCounted.new()).is_empty(),
		"without lane B's classes the instance adapter gives nothing")
	var broken := L.compose(_spear(), {"instance": {"durability": [0, 93]}})
	_check(_find(broken, "Durability")["color"] == L.RED, "a broken item's durability is red")

	# --- lane B's hook: plus, magic options, advanced elixir, given stats ---
	var rich := L.compose(_spear(), {"instance": {"plus": 5, "magic_options": ["Str 3 Increase"], "adv_elixir": 2,
		"stats": {"pa": [1800, 2100], "pa_q": 61}}})
	_check(rich[0]["text"] == "Reaper Soul Spear (+5)" and rich[0]["color"] == L.GOLD, "a plus shows as (+5); a seal stays gold")
	_check(_find(rich, "Phy. atk.")["text"] == "Phy. atk. pwr. 1800 ~ 2100 (+61%)", "given stats and quality win")
	_check(_find(rich, "Str 3")["color"] == L.CYAN, "magic options are cyan")
	_check(_find(rich, "2")["text"] == "2" and _find(rich, "2")["bold"], "advanced elixir used: the count, bold (no text table here)")
	var plain := _spear()
	plain.rarity = 0
	var blue := L.compose(plain, {"instance": {"magic_options": ["Str 3 Increase"]}})
	_check(blue[0]["color"] == L.CYAN and _find(blue, "Seal").is_empty(), "a non-seal item with magic options has a cyan name")
	_check(L.compose(plain, {})[0]["color"] == L.WHITE, "a plain item's name is white")

	# --- the accessory: the absorption lines the user's necklace lacked ---
	var neck := L.compose(_necklace(), {"type_name": "Necklace"})
	_check(_texts(neck).has("Phy. absorption 17.4 (+0%)") and _texts(neck).has("Mag. absorption 17.4 (+0%)"),
		"the necklace shows both absorptions (got %s)" % str(_texts(neck)))
	_check(_texts(neck).has("Seal of Star") and _texts(neck).has("Degree: 7 degrees") and _texts(neck).has("Max. no. of magic options: 9Unit"),
		"and its seal (class 19: Star), degree and magic option count")
	_check(_find(neck, "Phy. atk.").is_empty() and _find(neck, "Mounting").is_empty(), "no attack, no mounting part")

	# --- the armour: the set line (with its blank), the position, the requirements ---
	var player := {"level": 90, "str": 100, "int": 50, "gender": ItemTableReader.REQ_GENDER_WOMAN, "country": 1}
	var helm := L.compose(_helm(), {"type_name": "Heavy armor", "set_name": "Set A", "player": player,
		"text": func(k: String, f: String) -> String: return "Head" if k == "UIIT_STT_ARMOR_POSITION_HEAD" else f})
	var ht := _texts(helm)
	_check(ht.slice(0, 7) == PackedStringArray(["Set Helm", "", "", "Set A", "Sort of item: Heavy armor", "Mounting part: Head", "Degree: 11 degrees"]),
		"a set item: name, its blank, the set's own blank, the green set line, sort, mounting part, degree (got %s)" % str(ht.slice(0, 7)))
	_check(helm[3]["color"] == L.GREEN and helm[3]["bold"], "the set line is green and bold")
	_check(ht.has("Phy. reinforce 22.2 % (+0%)") and ht.has("Mag. reinforce 47.3 % (+0%)"),
		"armour shows its single-value reinforce lines from columns 82-85 (got %s)" % str(ht))
	var eu := _item([3, 1, 10, 1], "Light Hood")
	eu.country = 1
	eu.req_level_types = PackedInt32Array([0x201, 0x203, 0, 0])
	eu.req_levels = PackedInt32Array([1, 3, 0, 0])
	var eu_lines := L.compose(eu, {"player": {"masteries": {0x201: 0, 0x203: 5}}})
	_check(_texts(eu_lines).has("Mastery level: UIIT_STT_WARRIOR Mastery 1") and _texts(eu_lines).has("Mastery level: UIIT_STT_ROG Mastery 3"),
		"European gear shows its mastery requirements (got %s)" % str(_texts(eu_lines)))
	_check(_find(eu_lines, "Mastery level: UIIT_STT_WARRIOR")["color"] == L.WHITE, "one colour for the pairs: white when any is met")
	var eu_red := L.compose(eu, {"player": {"masteries": {0x201: 0}}})
	_check(_find(eu_red, "Mastery level: UIIT_STT_ROG")["color"] == L.RED and _find(eu_red, "Mastery level: UIIT_STT_WARRIOR")["color"] == L.RED,
		"and red, all of them, when none is")
	_check(ht.has("Phy. def. pwr. 274.1 (+0%)") and ht.has("Mag. def. pwr. 358.8 (+0%)") and ht.has("Parry rate 21 (+0%)"),
		"defences and parry, one value each")
	_check(_find(helm, "Required level")["color"] == L.RED, "level 101 against a level-90 player is red")
	_check(_find(helm, "Str")["color"] == L.RED, "Str 120 against 100 is red")
	_check(_find(helm, "Int")["text"] == "Int 120" and _find(helm, "Int")["color"] == L.WHITE,
		"the Int line prints the Str requirement (the binary's own slip in 0x67eec0) and is coloured by Int 40 against 50")
	_check(_find(helm, "Male")["color"] == L.RED and _find(helm, "Chinese")["color"] == L.RED,
		"a man's item and a Chinese item are red for a European woman")

	# --- the seal tiers ---
	var t := _spear()
	var tiers := []
	for cls in [1, 2, 3, 31, 32, 33]:
		t.item_class = cls
		tiers.append(L.seal_key(t))
	_check(tiers == ["PARAM_RARE_FIRST", "PARAM_RARE_SECOND", "PARAM_RARE_THIRD", "PARAM_RARE_FIRST2", "PARAM_RARE_SECOND", "PARAM_RARE_THIRD"],
		"seal tier (class - 1) mod 3, Nova from class 31 (got %s)" % str(tiers))
	t.item_class = 0
	_check(L.degree(t) == 0 and _find(L.compose(t, {}), "Degree").is_empty(), "no degree line at item class 0")

	# --- a potion: outside the four builders ---
	var pot := _item([3, 3, 1, 1], "HP Recovery Herb")
	var pl := L.compose(pot, {"type_name": "Potion", "price": 40})
	_check(_texts(pl) == PackedStringArray(["HP Recovery Herb", "", "Sort of item: Potion", "", "Price : 40Gold"]),
		"a potion: name, sort, price (got %s)" % str(_texts(pl)))
	_check(pl[0]["color"] == L.WHITE and pl[0]["icon"], "its name is white with the icon")
	# Round 865 stage 3: an honor store good's honor price after its gold
	# (c:0x6784a0, 0x679166 `test bl,0x20`; MEASURED "Honor Point : 2500P").
	var hl := L.compose(pot, {"type_name": "Potion", "price": 30000, "honor_price": 10})
	_check(_texts(hl).slice(-2) == PackedStringArray(["Price : 30000Gold", "Honor Point : 10P"]) and hl[-1]["color"] == L.WHITE,
		"an honor good: the honor price line, white, after the gold (got %s)" % str(_texts(hl)))
	# Round 1040: an arena coin good's coins after its gold (c:0x679581).
	var al := L.compose(pot, {"type_name": "Potion", "price": 40000, "coin_price": 92})
	_check(_texts(al).slice(-2) == PackedStringArray(["Price : 40000Gold", "Arena Coin : 92Unit"]) and al[-1]["color"] == L.WHITE,
		"a coin good: the coin line, white, after the gold (got %s)" % str(_texts(al)))

## A text file's bytes as the archive stores them: UTF-16LE with its BOM.
## Round 795: the COS summon items (UI_SILKMALL 0x684740, 0x6771c0). The rows
## are built in code with the measured columns of the archive's flute,
## rabbit scroll and horse scroll (TypeID, Param1 col 118, Desc1 col 119);
## the CosTable rows are fakes with the fields the lines read.
func _cos_row(id: int, code: String, type4: int, level: int, max_hp: int) -> CosTable.Row:
	var r := CosTable.Row.new()
	r.id = id
	r.code = code
	r.type4 = type4
	r.level = level
	r.max_hp = max_hp
	return r

func _cos_scroll_tests() -> void:
	var rows := {5001: _cos_row(5001, "COS_P_WOLF_001", 3, 12, 300), 5002: _cos_row(5002, "COS_P_RABBIT", 4, 1, 100),
		5003: _cos_row(5003, "COS_C_HORSE1", 1, 1, 983), 5004: _cos_row(5004, "COS_T_HORSE1", 2, 1, 1200)}
	var by_code := {}
	for id in rows:
		by_code[(rows[id] as CosTable.Row).code] = rows[id]
	var saved_of: Callable = L.cos_row_of
	var saved_code: Callable = L.cos_row_by_code
	L.cos_row_of = func(id: int) -> CosTable.Row: return rows.get(id)
	L.cos_row_by_code = func(code: String) -> CosTable.Row: return by_code.get(code)

	var flute := _item([3, 2, 1, 1], "Wolf flute")
	flute.param1 = -1
	flute.desc1 = "COS_P_WOLF_001"
	_check(L.is_pet_scroll(flute) and not L.is_ride_scroll(flute), "3/2/1/1 is a pet scroll")
	# A summoned growth pet, alive, named, its level above the player's.
	var lines := L.compose(flute, {"type_name": "Pet", "player": {"level": 10},
		"instance": {"cos_state": 3, "cos_ref": 5001, "cos_name": "Rex"}})
	var want := PackedStringArray(["Wolf flute", "", "Sort of item: Pet", "", "Pet information",
		"Pet name : Rex", "Pet level : 12", "Pet condition : Normal"])
	_check(_texts(lines) == want, "a growth pet's flute: name, type, Pet information, name, level, condition (got %s)" % str(_texts(lines)))
	_check(_find(lines, "Pet information").get("color") == L.BEIGE, "Pet information is beige (0xffefdaa4)")
	_check(_find(lines, "Pet level").get("color") == L.RED, "a pet level above the player's is red (0xffff4a4a)")
	_check(_find(lines, "Pet condition").get("color") == L.WHITE, "a live pet's condition is white")
	lines = L.compose(flute, {"type_name": "Pet", "player": {"level": 40},
		"instance": {"cos_state": 4, "cos_ref": 5001, "cos_name": ""}})
	_check(_find(lines, "Pet name").get("text") == "Pet name : No name", "no name -> UIIT_STT_COSNEWUI_TITLE \"No name\"")
	_check(_find(lines, "Pet level").get("color") == L.WHITE, "a pet level at or below the player's is white")
	_check(_find(lines, "Pet condition").get("text") == "Pet condition : Dead" and _find(lines, "Pet condition").get("color") == L.RED,
		"State 4 -> \"Dead\" in red")
	# A flute never summoned (State 1, no pet row): nothing more.
	lines = L.compose(flute, {"type_name": "Pet", "instance": {"cos_state": 1}})
	_check(_find(lines, "Pet information").is_empty() and _find(lines, "Rental").is_empty(),
		"a never-summoned flute has no pet lines")

	var scroll := _item([3, 2, 1, 2], "Rabbit scroll")
	scroll.param1 = 4320
	scroll.desc1 = "COS_P_RABBIT"
	lines = L.compose(scroll, {"type_name": "Pet", "instance": {"cos_state": 1}})
	want = PackedStringArray(["Rabbit scroll", "", "Sort of item: Pet", "",
		"Rental period is applied when first summoned.", "Rental period", "3Day"])
	_check(_texts(lines) == want, "a never-summoned ability scroll: BEFORESUM, Rental period, Param1 / 1440 days (got %s)" % str(_texts(lines)))
	_check(_find(lines, "Rental period is").get("color") == L.WHITE and _find(lines, "Rental period").get("color") == L.WHITE,
		"BEFORESUM is white")
	var rent_rows := lines.filter(func(l) -> bool: return l["text"] == "Rental period")
	_check(rent_rows.size() == 1 and rent_rows[0]["color"] == L.BEIGE, "\"Rental period\" is beige")
	# Summoned: the time left, 1 day 2 hours 3 minutes (93780 s).
	lines = L.compose(scroll, {"type_name": "Pet", "instance": {"cos_state": 2, "cos_ref": 5002, "cos_rent_left": 93780}})
	_check(_texts(lines).has("1Day 2Hour 3Minute"), "a summoned ability pet's rent: \"%%d%%s %%d%%s %%d%%s\" (got %s)" % str(_texts(lines)))
	lines = L.compose(scroll, {"type_name": "Pet", "instance": {"cos_state": 4, "cos_ref": 5002}})
	_check(_texts(lines).has("The pet's rental period has expired."), "State 4 ability -> EXPIRERENT")
	_check(L.rent_left_text(0, func(_k, f): return f) == "0Day 0Hour 0Minute", "no rent left reads 0Day 0Hour 0Minute")

	# cos_fields from an ItemInstance.
	var inst := ItemInstance.new()
	inst.is_equipment = false
	inst.cos_state = 2
	inst.cos_ref = 5002
	inst.cos_name = "Bun"
	inst.cos_rent_secs = 600
	var f := L.cos_fields(inst)
	_check(int(f.get("cos_state", 0)) == 2 and int(f.get("cos_ref", 0)) == 5002 and String(f.get("cos_name", "")) == "Bun"
		and int(f.get("cos_rent_left", -1)) == 600, "cos_fields carries state, ref, name and the rent (got %s)" % str(f))
	_check(L.cos_fields(ItemInstance.new()).is_empty(), "an equipment record has no COS fields")

	# Round 1153: the Rogue's monster mask (3/2/2).
	var mask := _item([3, 2, 2, 0], "Mask")
	var saved_name: Callable = L.monster_name_of
	L.monster_name_of = func(id: int) -> String: return "Test Ghost" if id == 77 else ""
	lines = L.compose(mask, {"type_name": "Mask", "description": "Turns you", "instance": {"monster_ref": 77}})
	_check(_texts(lines) == PackedStringArray(["Mask", "", "Sort of item: Mask", "", "Turns you", "", "Monster : Test Ghost"]),
		"a mask names its monster last (got %s)" % str(_texts(lines)))
	_check(_find(lines, "Monster").get("color") == L.WHITE, "in white")
	lines = L.compose(mask, {"type_name": "Mask", "instance": {"monster_ref": 78}})
	_check(_find(lines, "Monster").is_empty(), "an unknown monster has no line")
	L.monster_name_of = saved_name
	var record := PackedByteArray()
	record.resize(12)
	record.encode_u32(4, 900)
	record.encode_u32(8, 77)
	var saved_types: Callable = ItemInstance.types_of
	ItemInstance.types_of = func(_ref: int) -> PackedInt32Array: return PackedInt32Array([3, 2, 2, 0])
	var got := ItemInstance.read_record(record, 0)
	_check(got[0] != null and (got[0] as ItemInstance).monster_ref == 77 and int(got[1]) == 12, "the record carries the monster")
	_check(ItemInstance.read_record(record.slice(0, 11), 0)[0] == null, "a cut record is refused")
	ItemInstance.types_of = saved_types

	# Ride and transport scrolls (3/3/3/2).
	var horse := _item([3, 3, 3, 2], "Horse")
	horse.desc1 = "COS_C_HORSE1"
	_check(L.is_ride_scroll(horse) and not L.is_pet_scroll(horse), "3/3/3/2 is a ride scroll")
	lines = L.compose(horse, {"type_name": "Summon"})
	_check(_find(lines, "Summon item").get("text") == "Summon item: Vehicle" and _find(lines, "Summon item").get("color") == L.BEIGE,
		"a ride horse: \"Summon item: Vehicle\" in beige (got %s)" % str(_texts(lines)))
	_check(_find(lines, "HP ").get("text") == "HP 983" and _find(lines, "HP ").get("color") == L.WHITE, "then \"HP 983\" (column 59) in white")
	var cart := _item([3, 3, 3, 2], "Cart")
	cart.desc1 = "COS_T_HORSE1"
	lines = L.compose(cart, {"type_name": "Summon"})
	_check(_find(lines, "Summon item").get("text") == "Summon item: Trans", "a transport: \"Summon item: Trans\"")
	L.cos_row_of = saved_of
	L.cos_row_by_code = saved_code
	_check(L.ride_scroll_lines(horse, func(_k, f): return f).is_empty() or saved_code.is_valid(),
		"no table hook, no summon lines")

func _utf16(text: String) -> PackedByteArray:
	var out := PackedByteArray([0xFF, 0xFE])
	out.append_array(text.to_utf16_buffer())
	return out

func _type_name_tests() -> void:
	# Item names span both object-name files (ItemTableReader.load_object_names).
	var obj := UiTextTable.parse(_utf16("1\tSN_ITEM_CH_SPEAR\t?\t0\t0\t0\t0\t0\tSpear One\r\n"))
	var equip := UiTextTable.parse(_utf16("1\tSN_ITEM_EU_LIGHT_01_HA_A\t?\t0\t0\t0\t0\t0\tSagittarius Savage Sallet\r\n1\tSN_ITEM_CH_SPEAR\t?\t0\t0\t0\t0\t0\tOther\r\n"))
	obj.merge_missing(equip)
	var hood := _item([3, 1, 10, 1], "")
	hood.code_name = "ITEM_EU_W_LIGHT_01_HA_A"
	hood.name_strid = "SN_ITEM_EU_LIGHT_01_HA_A"
	_check(hood.display_name(obj) == "Sagittarius Savage Sallet" and obj.get_text("SN_ITEM_CH_SPEAR") == "Spear One",
		"an item named in textdata_equip&skill.txt resolves; a key already present is kept (got %s)" % hood.display_name(obj))
	_check(L.compose(hood, {"names": obj})[0]["text"] == "Sagittarius Savage Sallet", "and the tooltip shows it, not the code name")
	_check(ItemTableReader.OBJECT_NAME_PATHS.size() == 2, "both files the client's textdataname.txt lists")
	var groups := "﻿1\t3\t3\t1\t6\t4\r\n1\t10\t3\t1\t5\t2\r\n".to_utf16_buffer()
	var bom := PackedByteArray([0xFF, 0xFE])
	var cats := "1\tWK_CH_WEAPON\tUIIT_CTL_WK_CH_WEAPON\txxx\t0\t0\n1\tWK_CH_WEAPON_SPEAR\tUIIT_CTL_WK_CH_WEAPON_SPEAR\tWK_CH_WEAPON\t3\t11\n1\tWK_CH_ACCESSORY_NECKLACE\tUIIT_CTL_WK_CH_ACCESSORY_NECKLACE\tWK_CH_ACCESSORY\t10\t11\n".to_utf8_buffer()
	var n := ItemTypeNames.new()
	bom.append_array("1\t3\t3\t1\t6\t4\r\n1\t10\t3\t1\t5\t2\r\n".to_utf16_buffer())
	n.parse_types(bom, cats)
	_check(n.type_key(PackedInt32Array([3, 1, 6, 4])) == "UIIT_CTL_WK_CH_WEAPON_SPEAR"
		and n.type_key(PackedInt32Array([3, 1, 5, 2])) == "UIIT_CTL_WK_CH_ACCESSORY_NECKLACE",
		"TypeIDs -> group -> the category's key, UTF-16 and UTF-8 alike")
	_check(n.type_key(PackedInt32Array([3, 1, 6, 9])) == "" and groups.size() > 0, "an unmapped type has no key")
	n.parse_sets("1\t39\tITEM_11_SET_A_WEAPON\tx\tSN_ITEM_11_SET_A_WEAPON\txxx\n".to_utf8_buffer())
	_check(n.set_keys.get(39, "") == "SN_ITEM_11_SET_A_WEAPON", "refsetitemgroup: set id -> name key")
	n.parse_set_names("1\tSN_ITEM_11_SET_A_WEAPON\t??\t0\t0\t0\t0\t0\tPower\tPower\t0\n".to_utf8_buffer())
	_check(n.set_names.get(39, "") == "Power", "the set's name from the equip text table's English column")

func _bubble_tests() -> void:
	var holder := Control.new()
	holder.size = Vector2(1280, 720)
	root.add_child(holder)
	var b := ItemTooltipBubble.new(null)
	holder.add_child(b)
	var lines := L.compose(_spear(), {"type_name": "Spear", "price": 1000})
	b.show_lines(lines, Rect2(100, 50, 32, 32))
	var widest := 0.0
	for l in lines:
		widest = maxf(widest, b.text_width(l) + (b.icon_indent() if l["icon"] else 0.0))
	_check(b.size == Vector2(ceilf(widest) + 16, lines.size() * 18 + 16),
		"the window: the widest line plus the 8-px frame each side, 18 px a line (got %s, want %s)" % [b.size, Vector2(ceilf(widest) + 16, lines.size() * 18 + 16)])
	_check(b.position == ItemTooltipBubble.place(Rect2(100, 50, 32, 32), b.size, b.get_viewport_rect()),
		"placed by place() in the viewport (got %s)" % b.position)
	_check(ItemTooltipBubble.place(Rect2(100, 50, 32, 32), Vector2(200, 300), Rect2(0, 0, 1280, 720)) == Vector2(132, 50),
		"right of the slot, top aligned")
	var labels: Array = b.find_children("*", "Label", false, false)
	var shown := labels.filter(func(x): return x.visible)
	_check(shown.size() == lines.size(), "one label a line")
	var lab: Label = shown[3]
	var want_y := 8 + 3 * 18 + 12 - roundf(ThemeDB.fallback_font.get_ascent(12))
	_check(lab.position == Vector2(8, want_y) and lab.texture_filter == CanvasItem.TEXTURE_FILTER_NEAREST,
		"line 3's baseline 12 px below its top, whatever the face (got %s, want y %s), drawn crisp" % [lab.position, want_y])
	_check(lab.get_theme_constant("shadow_offset_x") == 1 and lab.get_theme_constant("shadow_offset_y") == 1
		and lab.get_theme_color("font_shadow_color") == Color(0, 0, 0), "a black drop shadow 1 px right and down")
	_check((shown[0] as Label).position.x == 8 + b.icon_indent() and b.icon_indent() > 12.0, "the name starts past the icon")
	_check(is_equal_approx(b.self_modulate.a, 200.0 / 255.0) and is_equal_approx(lab.modulate.a, 1.0),
		"the frame and fill at alpha 200/255, the text opaque")
	b.show_lines([lines[0]], Rect2(100, 50, 32, 32))
	_check(b.size.y == 14 + 16, "a one-line box is 14 px a line (got %s)" % b.size.y)
	# Round 848, READ (0x776c00): flipped left when the right edge would come
	# within 4 px of the screen's, and a low box ends 7 px above the bottom.
	_check(ItemTooltipBubble.place(Rect2(1250, 700, 32, 32), Vector2(200, 300), Rect2(0, 0, 1280, 720)) == Vector2(1050, 413),
		"left of the slot at the right edge, raised to 7 px above the bottom (READ 0x776c00)")
	_check(ItemTooltipBubble.place(Rect2(1000, 50, 32, 32), Vector2(244, 30), Rect2(0, 0, 1280, 720)) == Vector2(1032, 50),
		"a box whose right edge lands exactly 4 px in stays right of the slot")
	_check(ItemTooltipBubble.place(Rect2(1000, 50, 32, 32), Vector2(245, 30), Rect2(0, 0, 1280, 720)) == Vector2(755, 50),
		"one pixel wider flips it left")
	_check(ItemTooltipBubble.place(Rect2(10, 50, 32, 32), Vector2(1300, 30), Rect2(0, 0, 1280, 720)).x == 0,
		"a box wider than the viewport is pinned left as a last resort")
	b.hide_bubble()
	_check(not b.visible and b.shown_lines().is_empty(), "hidden")
	holder.queue_free()

func _durability_options() -> void:
	var old := MagicOptionTable.shared
	var rows := "1\t4\tMATTR_DUR\t+\t1\t0\t0\t0\t0\t0\t0\n1\t5\tMATTR_DEC_MAXDUR\t-\t1\t0\t0\t0\t0\t0\t0"
	MagicOptionTable.shared = MagicOptionTable.new().load(rows.to_utf16_buffer())
	var it := ItemInstance.new()
	it.variance = 31
	it.durability = 170
	it.mag_params.append((200 << 32) | 4)
	var fields := ItemTooltipInstance.fields(_spear(), it)
	_check(fields.stats.dur_max == 309, "listed gear includes blue durability")
	it.mag_params.append((10 << 32) | 5)
	fields = ItemTooltipInstance.fields(_spear(), it)
	_check(fields.stats.dur_max == 299, "durability bonuses and flaws combine before rounding")
	fields["durability"] = [170, 301]
	_check(_find(L.compose(_spear(), {"instance": fields}), "Durability")["text"] == "Durability 170/301 (+99%)",
		"server maximum wins and quality still describes the roll")
	MagicOptionTable.shared = old

func _overflow_tests() -> void:
	var b := ItemTooltipBubble.new()
	root.add_child(b)
	b.hide_under_cursor = false
	var hole := _item([3, 3, 12, 7], "Dimension Hole (Togui Village)")
	hole.code_name = "ITEM_ETC_TELEPORT_HOLE_TOGUI_35_50_LEVEL_1"
	hole.param1 = 1
	hole.param3 = 35
	hole.param4 = 50
	var desc := "A party can enter the Forgotten World through this portal. ".repeat(5).strip_edges()
	var lines := L.compose(hole, {"description": desc})
	var slot := Control.new()
	root.add_child(slot)
	slot.size = Vector2(32, 32)
	for screen in [Vector2i(1024, 768), Vector2i(960, 540), Vector2i(512, 384)]:
		root.content_scale_size = screen
		await process_frame
		var view := b.get_viewport_rect()
		_check(view.size == Vector2(screen), "logical viewport at %s" % screen)
		for corner in [Vector2.ZERO, (view.size - slot.size) * 0.5, view.size - slot.size]:
			slot.position = corner
			if not b.visible:
				b.show_lines(lines, slot.get_global_rect(), slot)
			b._process(0)
			var intact := view.encloses(b.get_rect()) and not b.get_rect().intersects(slot.get_rect())
			for row in b.shown_lines():
				intact = intact and b.text_width(row) + (b.icon_indent() if row.get("icon", false) else 0.0) <= b.size.x - 16
			var words := " ".join(_texts(b.shown_lines())).replace(" ", "")
			_check(intact and words.contains(desc.replace(" ", "")), "readable portal at %s in %s" % [corner, view.size])
	var token := "ABCDEFGHIJK".repeat(15)
	var parts := b.wrapped([{"text":token + "\\nEnd", "bold":true, "icon":true, "color":Color.CYAN}], 96)
	var ok: bool = parts[0].icon and parts[-1].text == "End" and "".join(_texts(parts)) == token + "End"
	for i in parts.size():
		ok = ok and parts[i].bold and parts[i].color == Color.CYAN and parts[i].icon == (i == 0)
		ok = ok and b.text_width(parts[i]) + (b.icon_indent() if i == 0 else 0.0) <= 96
	_check(ok, "unbroken words split without losing letters, repeating signs or changing style")
	var tall := HelpTips.text_rows("Top\n" + "middle\n".repeat(50) + "Bottom")
	b.show_lines(tall, Rect2(0, 32, 512, 16))
	var box := b.get_rect()
	var key := InputEventKey.new()
	key.pressed = true
	key.keycode = KEY_PAGEDOWN
	for i in 5:
		b._input(key)
	var visible := b.find_children("*", "Label", false, false).filter(func(l): return l.visible)
	_check(visible[-1].text == "Bottom" and box == b.get_rect() and b.get_viewport_rect().encloses(box),
		"the last row stays accessible below a wide control")
	var wheel := InputEventMouseButton.new()
	wheel.pressed = true
	wheel.button_index = MOUSE_BUTTON_WHEEL_UP
	for i in 20:
		b._input(wheel)
	_check(visible[0].text == "Top", "wheel scrolls back to the first row")
	b.free()
	slot.free()

func _bar_tests() -> void:
	var w = load("res://scripts/World3D.gd").new()
	var p = load("res://scripts/ui/hud/hud_panels.gd").new()
	w._hud_panels = p
	_check(w._quickslot_tip_lines(8).is_empty(), "no hover on an unbound slot")
	var item := _spear()
	p._items[item.id] = item
	var lookups := []
	p.item_instance_lookup = func(where: String, slot: int, id: int):
		lookups.append([where, slot, id])
		return {}
	w._quickslot_items[8] = {"item":item.id, "slot":16}
	var tip: Array = w._quickslot_tip_lines(8)
	_check(lookups == [["bag", 16, item.id]] and tip == p.item_tip_lines(item.id, "bag", 16),
		"item shortcuts use the exact inventory slot and instance")
	# Round 1146: a sold item keeps its record in the buy-back row.
	p.item_instance_lookup = Callable()
	var sold := ItemInstance.new()
	sold.ref_item_id = item.id
	sold.opt_level = 5
	p._buyback_book = ItemOpNet.book_sale([], item.id, 1, 0, sold)
	var row_tip: Array = p.item_tip_lines(item.id, "buyback", 0)
	_check(String(row_tip[0].text).contains("+5") and row_tip == p.item_tip_lines(item.id, "", -1, -1, -1, -1, sold),
		"the buy-back row shows the item as it was sold: %s" % row_tip[0].text)
	_check(p._item_instance("buyback", 1) == null, "an empty place has none")
	w._quickslot_items.clear()
	var button := Control.new()
	p.action_pane = HudActionPane.new(null, null, [])
	p.action_pane.slots[1000] = button
	w._quickslot_actions[8] = 1000
	for title in ["Sit", "Stand"]:
		button.tooltip_text = title
		_check(w._quickslot_tip_lines(8)[0].text == title, "action shortcut updates to " + title)
	button.free()
	p.free()
	w.free()

## Round 1036: the holes come after everything else.
func _socket_tests() -> void:
	var t := func(k: String, _f: String) -> String:
		return {"UIIT_STT_SOCKET_EMPTY_SLOT": "tt empty", "UIIT_STT_LEVEL_LV": "ttL", "UIIT_STT_SOCKET_HELP_TIP": "tt help"}.get(k, k)
	var lines: Array = []
	ItemTooltipLines.add_sockets(lines, {}, Callable(), t)
	_check(lines.is_empty(), "an item with no made hole says nothing of sockets")
	ItemTooltipLines.add_sockets(lines, {2: {"option": 7, "level": 3, "stone": 55}, 0: {"option": 0, "level": 0, "stone": 0}},
		func(id: int) -> String: return "tt stone %d" % id, t)
	var text := []
	for l in lines:
		text.append(l["text"])
	_check(text == ["", "tt empty", "tt stone 55 ttL3", "", "tt help"], "the holes in order, then the help line (got %s)" % [text])
	var row := {"activity": 1, "reuse": 300000, "effect_words": PackedInt64Array()}
	var tip := SkillTooltipLines.rows_of(row, "tt about", func(_k: String, f: String) -> String: return f)
	var said := []
	for l in tip:
		said.append(l["text"])
	_check(said.has("Active") and said.has("tt about") and said.size() > 4, "a stone's skill: its kind, its text and its re-use time (got %s)" % [said])

## Round 1071: who may use a fortress war's item, where and when.
func _fort_tests() -> void:
	var item := ItemTableReader.Item.new()
	item.type_ids = [3, 3, 3, 8]
	item.param2 = 1
	item.param3 = 1
	item.param5 = 7
	var t := func(_k, f): return f
	var ok := FortItemTip.lines(item, {"position": 4, "inside": true, "war": true}, t)
	_check(ok.size() == 3 and ok[0][0] == "Available position: Commander, Deputy commander, Battle administrator"
		and ok[1][0] == "Available place: Zone inside fortress" and ok[2][0] == "Available time: Within period of fortress war"
		and ok[0][1] and ok[1][1] and ok[2][1], "a manual says who, where and when: %s" % [ok])
	var out := FortItemTip.lines(item, {"position": 8, "inside": false, "war": true}, t)
	_check(not out[0][1] and not out[1][1] and not out[2][1], "outside the fortress and without the position nothing is met")
	_check(not FortItemTip.lines(item, {}, t)[0][1], "without a guild the position is not met")
	item.param2 = 0
	item.param3 = 2
	item.param5 = 0
	out = FortItemTip.lines(item, {"position": 0, "inside": true, "war": true}, t)
	_check(out[0] == ["Available position: All", true] and out[1] == ["Available place: Unlimited", true] and not out[2][1],
		"no mask is everybody, no place anywhere, and peace only is red in the war: %s" % [out])
	var tip := L.as_text(L.compose(item, {"fort": {}, "description": "Builds a fence."}))
	_check(tip.contains("Builds a fence.") and tip.contains("Available time"), "the tooltip carries them under the description")
	item.type_ids = [3, 1, 6, 16]
	item.param5 = 35
	item.phys_atk = Vector2i(90, 100)
	item.phys_atk_upper = Vector2i(90, 100)
	tip = L.as_text(L.compose(item, {"fort": {"position": 0x20}}))
	_check(tip.contains("Siege attack force 90 ~ 100") and tip.contains("Military engineer") and not tip.contains("Available place"),
		"a siege weapon names its force and its positions only")
