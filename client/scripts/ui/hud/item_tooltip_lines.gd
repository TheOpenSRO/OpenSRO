extends RefCounted
class_name ItemTooltipLines

## The lines of an item's hover tooltip, composed as the original composes
## them (round 731; docs/protocol/item_tooltip.md). Each entry is a
## Dictionary {"text": String, "color": Color, "bold": bool, "icon": bool};
## a blank entry has text "" -- the original's colour-0 entries, drawn as an
## empty line (no rule: round 731 measured the "rules" as the window behind).
##
## The four equipment builders share one skeleton (READ, UI_SILKMALL
## 0x6827c0 armour, 0x683040 shield, 0x682ba0 accessory, 0x682df0 weapon):
##
##   name (0x67a570) [blank]                     -- bold, the name icon
##   seal / set (UI_PARAM 0x66fa60)              -- gold / green, bold
##   "Sort of item: <type>"                      -- beige
##   armour position (armour only, 0x6827c0)     -- beige
##   "Degree: %d degrees" (0x66f0c0)             -- beige
##   [blank]
##   the description (0x66f850) [blank]          -- white, when it resolves
##   the stat block (0x66c5b0)                   -- white
##   [blank] requirements (IFSlotWithHelp 0x67eec0) -- white / red
##   "Max. no. of magic options: %dUnit" (0x66e030) -- beige
##   [blank] magic options (0x6780c0)            -- cyan
##   advanced elixir (UI_SOCKET 0x66fd60)        -- grey, bold
##   a store's price (0x6784a0, slot kind 0x0f)  -- white
##
## What is not the binary's is labelled OURS where it is done.

## Colours, ARGB as the client passes them (READ at the addresses named).
const WHITE := Color8(255, 255, 255)
## Sort of item, armour position, degree, max magic options (0xffefdaa4).
const BEIGE := Color8(0xef, 0xda, 0xa4)
## A seal item's name and seal line (0xffffd953).
const GOLD := Color8(0xff, 0xd9, 0x53)
## The set line (0xff6ce675).
const GREEN := Color8(0x6c, 0xe6, 0x75)
## An item with magic options: its name and its option lines (0xff00eaff).
const CYAN := Color8(0x00, 0xea, 0xff)
## An unmet requirement; a broken item's durability (0xffff4a4a).
const RED := Color8(0xff, 0x4a, 0x4a)
## "Able to use Advanced elixir." (0xffc8c8c8, 0x66fd60).
const GREY := Color8(0xc8, 0xc8, 0xc8)

## The equipment families (TypeID3) and their builder (READ, 0x685f20).
const ARMOUR_FAMILIES := [1, 2, 3, 9, 10, 11]
const SHIELD_FAMILY := 4
const ACCESSORY_FAMILIES := [5, 12]
const WEAPON_FAMILY := 6

## Armour position keys by TypeID4 (0x6827c0; the archive's armour rows read
## HA 1, SA 2, BA 3, LA 4, AA 5, FA 6 -- MEASURED).
const ARMOUR_POSITION_KEYS := {
	1: "UIIT_STT_ARMOR_POSITION_HEAD", 2: "UIIT_STT_ARMOR_POSITION_SHOULDER",
	3: "UIIT_STT_ARMOR_POSITION_BREAST", 4: "UIIT_STT_ARMOR_POSITION_LEG",
	5: "UIIT_STT_ARMOR_POSITION_HAND", 6: "UIIT_STT_ARMOR_POSITION_FOOT",
}

## Whether an item has a tooltip of the four-builder shape: equipment of
## TypeID 3/1 in one of those families.
static func is_equipment_shape(item: ItemTableReader.Item) -> bool:
	if item == null or item.type_ids.size() < 4:
		return false
	if item.type_ids[0] != 3 or item.type_ids[1] != 1:
		return false
	var fam := item.family()
	if fam == SHIELD_FAMILY:
		return item.type_ids[3] == 1 or item.type_ids[3] == 2
	return ARMOUR_FAMILIES.has(fam) or ACCESSORY_FAMILIES.has(fam) or fam == WEAPON_FAMILY

## A seal item: Rarity 2 or 6 (FUN_008ba600 on ref +0xa0, READ).
static func is_seal(item: ItemTableReader.Item) -> bool:
	return item.rarity == 2 or item.rarity == 6

## The seal keys' stock English rows (textuisystem.txt), for a table-less test.
const SEAL_FALLBACKS := {"PARAM_RARE_FIRST": "Seal of Star", "PARAM_RARE_FIRST2": "Seal of Nova",
	"PARAM_RARE_SECOND": "Seal of Moon", "PARAM_RARE_THIRD": "Seal of Sun"}

## The degree: (ItemClass - 1) / 3 + 1 (0x66f13b..0x66f15b, READ).
static func degree(item: ItemTableReader.Item) -> int:
	return (item.item_class - 1) / 3 + 1 if item.item_class > 0 else 0

## The seal line's key: the tier (ItemClass - 1) mod 3 (FUN_008ba6e0, READ):
## 0 "Seal of Star" (PARAM_RARE_FIRST2 "Seal of Nova" from ItemClass 31),
## 1 "Seal of Moon", 2 "Seal of Sun".
static func seal_key(item: ItemTableReader.Item) -> String:
	var tier := item.item_class - 1 - ((item.item_class - 1) / 3) * 3
	match tier:
		0:
			return "PARAM_RARE_FIRST2" if item.item_class >= 31 else "PARAM_RARE_FIRST"
		1:
			return "PARAM_RARE_SECOND"
		2:
			return "PARAM_RARE_THIRD"
	return ""

## The "(+x%)" quality of a value inside its [lower, upper] range: f =
## (value - lower) / (upper - lower) x 100, truncated, and 100 when the range
## is empty (0x66c5b0, READ). A reference item with no instance (a store's
## goods) has variance 0, so its value is the lower end: 0 %, or 100 % for an
## empty range -- the original's "Critical 2 (+100%)".
static func quality(value: float, lower: float, upper: float) -> int:
	if upper <= lower:
		return 100
	return int(clampf((value - lower) / (upper - lower), 0.0, 1.0) * 100.0)

## A min ~ max line's "(+x%)" for a reference item: each end rated on its own
## range and the two averaged, truncated (round 732's reading of 0x66c66f..
## 0x66c841) -- so 0 %, 100 % with both ranges empty, 50 % with one.
static func range_quality(lo_l: float, lo_u: float, hi_l: float, hi_u: float) -> int:
	return int((quality(lo_l, lo_l, lo_u) + quality(hi_l, hi_l, hi_u)) * 0.5)

## Composes the lines.
##
## ctx:
##   "text": Callable(key: String, fallback: String) -> String -- the UI table
##   "names": UiTextTable or null -- the object names (item and set names)
##   "type_name": String -- "Sort of item"'s name (ItemTypeNames), "" if none
##   "set_name": String -- the set line's text, "" if none
##   "player": {"level", "str", "int", "country", "gender"} -- -1 unknown
##   "instance": {} for a reference item (a store's goods: variance 0);
##     otherwise any of "plus", "durability" [cur, max], "magic_options"
##     (Array of String), "adv_elixir" (int), "stats" (Dictionary of the
##     instance's computed values, lane B), "unknown_variance" (bool: an
##     owned item whose white stats the client does not have yet)
##   "price": int, a store's own price for its goods, or -1
##   "description": String, column 6's text through the object table, or ""
static func compose(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	if item == null:
		return lines
	var t: Callable = ctx.get("text", func(_k, f): return f)
	var instance: Dictionary = ctx.get("instance", {})
	var names: UiTextTable = ctx.get("names", null)
	var plus: int = int(instance.get("plus", 0))
	var options: Array = instance.get("magic_options", [])
	# Round 789: the avatar (TypeID3 13) and devil's spirit (14) builders.
	if item.is_avatar():
		return compose_avatar(item, ctx)
	if item.is_devil_spirit():
		return compose_devil_spirit(item, ctx)
	# Round 795: a pet's summon scroll (3/2/1) has its own builder.
	if is_pet_scroll(item):
		return compose_pet_scroll(item, ctx)
	# Round 1153: and the Rogue's monster mask (3/2/2).
	if is_monster_mask(item):
		return compose_monster_mask(item, ctx)
	# Round 869: a Dimension hole (3/3/12/7) through the generic builder.
	if DimensionHole.is_hole(item.type_ids):
		return compose_dimension_hole(item, ctx)
	# Round 1071: what a guild uses in its fortress's war, likewise.
	if FortItemTip.has_lines(Array(item.type_ids)) and not FortItemTip.is_siege_weapon(Array(item.type_ids)):
		return _compose_fort(item, ctx)
	if not is_equipment_shape(item):
		return _compose_other(item, ctx)

	# 1. The name (0x67a570): "%s (+%d)" with the plus, gold for a seal item,
	# cyan with magic options, else white; bold, with the name icon; a blank
	# after it.
	var name := item.display_name(names)
	if name == "":
		name = item.code_name
	if plus > 0:
		name = "%s (+%d)" % [name, plus]
	var name_colour := WHITE
	if is_seal(item):
		name_colour = GOLD   # pink 0xffff75f2 when FUN_008bd660 holds: OPEN
	elif not options.is_empty():
		name_colour = CYAN
	_add(lines, name, name_colour, true, true)
	_blank(lines)

	# 2. Seal and set (0x66fa60): the seal line, bold gold; Rarity above 2
	# adds the set line, bold green, after a blank when there was no seal.
	var sealed := false
	if is_seal(item):
		var key := seal_key(item)
		if key != "":
			_add(lines, t.call(key, SEAL_FALLBACKS.get(key, key)), GOLD, true)
			sealed = true
	if item.rarity > 2:
		if not sealed:
			_blank(lines)
		var set_name: String = ctx.get("set_name", "")
		if set_name != "":
			_add(lines, set_name, GREEN, true)

	# 3. Sort of item, armour position, degree -- beige -- then a blank.
	var type_name: String = ctx.get("type_name", "")
	_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), type_name], BEIGE)
	var fam := item.family()
	if ARMOUR_FAMILIES.has(fam):
		var pos_key: String = ARMOUR_POSITION_KEYS.get(item.type_ids[3], "")
		if pos_key != "":
			_add(lines, "%s: %s" % [t.call("UIIT_STT_ARMOR_POSITION", "Mounting part"), t.call(pos_key, pos_key)], BEIGE)
	var deg := degree(item)
	if deg > 0:
		var fmt: String = t.call("UIIT_TOOLTIP_EQUIPMENT_CLASS", "Degree: %d degrees")
		_add(lines, fmt.replace("%d", str(deg)), BEIGE)
	_blank(lines)

	# 3b. The description (0x66f850): column 6's key through the object text
	# table (FUN_008c9bb0), white, then a blank -- only when it resolves.
	var desc: String = ctx.get("description", "")
	if desc != "":
		# The text can be <sml2> markup (the archive's own descriptions, e.g.
		# "<sml2><strong><font color=...>Locked Item</font></strong><br>...") --
		# the user's report of 2026-10-05 showed it raw. One row per <br>,
		# each in its <font> colour (A,R,G,B, round 714's review) and bold
		# under <strong>, every tag stripped.
		for row in sml2_rows(desc, WHITE):
			_add(lines, row["text"], row["color"], row["bold"])
		_blank(lines)

	# 4. The stat block (0x66c5b0).
	_stats(lines, item, ctx, t, plus)

	# 5. Requirements (0x67eec0): a blank, then each line white when met and
	# red when not.
	_requirements(lines, item, ctx, t)
	_fort_lines(lines, item, ctx, t)

	# 6. Max. no. of magic options (0x66e030), beige -- always, 0 included
	# (every builder calls it unconditionally).
	_add(lines, "%s: %d%s" % [t.call("UIIT_STT_AVATAR_MAGICOPTION_MAXCOUNT", "Max. no. of magic options"),
		item.max_magic_options, t.call("UIIT_STT_UNIT", "Unit")], BEIGE)

	# 7. Magic options (0x6780c0): a blank, then each option in cyan. The
	# option texts come from the instance (lane B, round 732).
	if not options.is_empty():
		_blank(lines)
		for o in options:
			_add(lines, String(o), CYAN)

	# 8. Advanced elixir (0x66fd60): unused -> grey bold "Able to use Advanced
	# elixir."; used -> UIIT_STT_SOCKET_TIP_UPPER_REINFOREC_USED with the
	# count, white bold.
	var adv: int = int(instance.get("adv_elixir", 0))
	if adv == 0:
		_add(lines, t.call("UIIT_STT_SOCKET_TIP_UPPER_REINFOREC_UNUSE", "Able to use Advanced elixir."), GREY, true)
	else:
		var used: String = t.call("UIIT_STT_SOCKET_TIP_UPPER_REINFOREC_USED", "%d")
		_add(lines, used.replace("%d", str(adv)), WHITE, true)

	# 9. Prices (0x6784a0): a store's goods (slot kind 0x0f) print
	# "%s : %I64d%s" with UIIT_STT_PRICE and UIIT_STT_GOLD, no blank before
	# (READ, 0x678cf2..). PARAM_STORE_PURCHASE_PRICE is the store's offer for
	# the player's own item while a shop is open (kinds 0x46/0x47/0x21): not
	# built (OPEN).
	_price(lines, ctx, t)
	return lines

## The stat block, in the binary's order, each line only when its value is
## non-zero. Values: an instance's computed stats when given (lane B,
## ItemTooltipInstance); otherwise the reference's lower ends plus the plus
## increments -- what a variance-0 instance computes. The "(+x%)" is printed
## for a reference item (variance 0: 0 %, or 100 % on an empty range; a
## min ~ max line averages its two ends) and for an instance whose variance
## is known; an owned item whose instance the client has not got shows none
## (OURS: the percent would be invented).
static func _stats(lines: Array, item: ItemTableReader.Item, ctx: Dictionary, t: Callable, plus: int) -> void:
	var instance: Dictionary = ctx.get("instance", {})
	var given: Dictionary = instance.get("stats", {})
	var unknown := bool(instance.get("unknown_variance", false)) and given.is_empty()
	var inc := item.plus_incs
	# The plus bonus is TRUNCATED (round 732: c:0x8bdb75's fistp chops).
	var inc_at := func(i: int) -> float: return float(int(float(inc[i]) * plus)) if i < inc.size() else 0.0

	# Phy./Mag. atk: "%s %d ~ %d (+%d%%)".
	if item.phys_atk != Vector2i.ZERO:
		var pa: Array = given.get("pa", [item.phys_atk.x + roundi(inc_at.call(ItemTableReader.PLUS_INC_PA)),
			item.phys_atk.y + roundi(inc_at.call(ItemTableReader.PLUS_INC_PA))])
		var q: int = int(given.get("pa_q", range_quality(item.phys_atk.x, item.phys_atk_upper.x, item.phys_atk.y, item.phys_atk_upper.y)))
		# Round 1071: a siege weapon's has its own name (READ c:0x66c8a4).
		var label: String = t.call("UIIT_STT_ITEM_FORMAT_FORT_ATTACKP", "Siege attack force") \
			if FortItemTip.is_siege_weapon(Array(item.type_ids)) else t.call("PARAM_PA", "Phy. atk. pwr.")
		_stat(lines, "%s %d ~ %d" % [label, pa[0], pa[1]], q, unknown)
	if item.mag_atk != Vector2i.ZERO:
		var ma: Array = given.get("ma", [item.mag_atk.x + roundi(inc_at.call(ItemTableReader.PLUS_INC_MA)),
			item.mag_atk.y + roundi(inc_at.call(ItemTableReader.PLUS_INC_MA))])
		var q: int = int(given.get("ma_q", range_quality(item.mag_atk.x, item.mag_atk_upper.x, item.mag_atk.y, item.mag_atk_upper.y)))
		_stat(lines, "%s %d ~ %d" % [t.call("PARAM_MA", "Mag. atk. pwr."), ma[0], ma[1]], q, unknown)
	# Defences and absorptions: "%s %.1f (+%d%%)", one value.
	for spec in [["pd", "PARAM_PD", "Phy. def. pwr.", item.phys_def, ItemTableReader.PLUS_INC_PD],
			["md", "PARAM_MD", "Mag. def. pwr.", item.mag_def, ItemTableReader.PLUS_INC_MD],
			["pr", "PARAM_PR", "Phy. absorption", item.phys_absorb, ItemTableReader.PLUS_INC_PAR],
			["mr", "PARAM_MR", "Mag. absorption", item.mag_absorb, ItemTableReader.PLUS_INC_MAR]]:
		var range_v: Vector2 = spec[3]
		if range_v == Vector2.ZERO:
			continue
		var v: float = float(given.get(spec[0], range_v.x + inc_at.call(spec[4])))
		var q: int = int(given.get(spec[0] + "_q", quality(range_v.x, range_v.x, range_v.y)))
		_stat(lines, "%s %.1f" % [t.call(spec[1], spec[2]), v], q, unknown)
	# Durability: "%s %d/%d (+%d%%)", red when broken (0x66c5b0). The max is
	# the instance's (lane B's dur_max, or the server's durability block),
	# else the reference's lower end; the percent is the instance's
	# trunc(q / 0.31) (round 732), 0 for a reference item.
	var dur: Array = instance.get("durability", [])
	var dur_l := item.durability
	if dur_l > 0 or dur.size() == 2:
		var mx: int = int(dur[1]) if dur.size() == 2 else int(given.get("dur_max", dur_l))
		var cur: int = int(dur[0]) if dur.size() == 2 else int(instance.get("durability_cur", mx))
		var body := "%s %d/%d" % [t.call("PARAM_DUR", "Durability"), cur, mx]
		var known := given.has("dur_q") or not bool(instance.get("unknown_variance", false))
		if known:
			body = "%s (+%d%%)" % [body, int(given.get("dur_q", 0))]
		_add(lines, body, RED if cur == 0 and (dur.size() == 2 or instance.has("durability_cur")) else WHITE)
	# Attack distance: "%s %.1f m", the range in tenths (ref +0x254).
	if item.attack_range != 0:
		_add(lines, "%s %.1f m" % [t.call("PARAM_RANGE", "Attack distance"), item.attack_range / 10.0], WHITE)
	# Attack rate, parry rate, critical, blocking rate: "%s %d (+%d%%)".
	if item.attack_rate != 0:
		var v: int = int(given.get("hr", item.attack_rate + roundi(inc_at.call(ItemTableReader.PLUS_INC_HR))))
		_stat(lines, "%s %d" % [t.call("PARAM_HR", "Attack rate"), v],
			int(given.get("hr_q", quality(item.attack_rate, item.attack_rate, item.attack_rate_upper))), unknown)
	if item.parry != Vector2.ZERO:
		var v: int = int(given.get("er", roundi(item.parry.x + inc_at.call(ItemTableReader.PLUS_INC_ER))))
		_stat(lines, "%s %d" % [t.call("PARAM_ER", "Parry rate"), v],
			int(given.get("er_q", quality(item.parry.x, item.parry.x, item.parry.y))), unknown)
	if item.critical != 0:
		var v: int = int(given.get("cr", item.critical))
		_stat(lines, "%s %d" % [t.call("PARAM_CRITICAL", "Critical"), v],
			int(given.get("cr_q", quality(item.critical, item.critical, item.critical_upper))), unknown)
	if item.block != Vector2.ZERO:
		var v: int = int(given.get("br", roundi(item.block.x)))
		_stat(lines, "%s %d" % [t.call("PARAM_BLOCKING", "Blocking rate"), v],
			int(given.get("br_q", quality(item.block.x, item.block.x, item.block.y))), unknown)
	# Reinforce: "%s %.1f %% ~ %.1f %% (+%d%%)", tenths of a percent.
	# 0x66c5b0 picks the form by the WEAPON pair: non-zero -> the range form
	# from columns 105-112; zero -> the single form from the armour/shield
	# pair, columns 82/83 (84/85 magic), stored / 1000 and shown x 100, i.e.
	# the column / 10, rated on its own [L, U] (round 731's review, READ).
	for spec in [["ps", "PARAM_PHYSICAL_SPECIALIZE", "Phy. reinforce", item.phys_reinforce, item.phys_reinforce_upper, item.armour_phys_reinforce],
			["ms", "PARAM_MAGICAL_SPECIALIZE", "Mag. reinforce", item.mag_reinforce, item.mag_reinforce_upper, item.armour_mag_reinforce]]:
		var r: Vector2i = spec[3]
		var ru: Vector2i = spec[4]
		var a: Vector2 = spec[5]
		var label: String = t.call(spec[1], spec[2])
		if r != Vector2i.ZERO:
			var vals: Array = given.get(spec[0], [r.x, r.y])
			var body := "%s %.1f %% ~ %.1f %%" % [label, float(vals[0]) / 10.0, float(vals[1]) / 10.0]
			_stat(lines, body, int(given.get(spec[0] + "_q", range_quality(r.x, ru.x, r.y, ru.y))), unknown)
		elif a != Vector2.ZERO:
			var v: float = float(given.get(spec[0], a.x))
			_stat(lines, "%s %.1f %%" % [label, v / 10.0], int(given.get(spec[0] + "_q", quality(a.x, a.x, a.y))), unknown)

static func _stat(lines: Array, body: String, q: int, unknown: bool) -> void:
	_add(lines, body if unknown else "%s (+%d%%)" % [body, q], WHITE)

## The mastery requirement types (ReqLevelType 0x101..0x114, 0x201..0x206)
## and their name keys, READ from 0x67eec0's branches; the type is the
## mastery's own id (257 = 0x101 ... 518 = 0x206).
const MASTERY_KEYS := {
	0x101: "UIIT_STT_MASTERY_VI", 0x102: "UIIT_STT_MASTERY_HEUK", 0x103: "UIIT_STT_MASTERY_PA",
	0x111: "UIIT_STT_MASTERY_HAN", 0x112: "UIIT_STT_MASTERY_PUNG", 0x113: "UIIT_STT_MASTERY_HWA",
	0x114: "UIIT_STT_MASTERY_GI",
	0x201: "UIIT_STT_WARRIOR", 0x202: "UIIT_STT_WIZARD", 0x203: "UIIT_STT_ROG",
	0x204: "UIIT_STT_WARLOCK", 0x205: "UIIT_STT_BARD", 0x206: "UIIT_STT_CLERIC",
}

## The requirement lines (0x67eec0): a blank; the four ReqLevelType /
## ReqLevel pairs (ref +0xd0 / +0xe0) in order -- type 1 "Required level %d",
## a mastery "%s: %s %s %d" (PARAM_MASTERY_LEVEL, the mastery's name,
## PARAM_MASTERY, the level) -- all in ONE colour, white when any of them is
## met and red when none is (cStack_585); then Str, Int, gender and race,
## each its own colour. The job-grade types 2/3/4 are not built (OPEN). The
## binary's Int line prints the Str requirement's value (READ in 0x67eec0:
## `L"%s %d"` with PARAM_INT and ref +0x1c8); reproduced.
static func _requirements(lines: Array, item: ItemTableReader.Item, ctx: Dictionary, t: Callable) -> void:
	var p: Dictionary = ctx.get("player", {})
	_blank(lines)
	var pair_lines := PackedStringArray()
	var any_met := false
	var any_unknown := false
	var masteries: Dictionary = p.get("masteries", {})
	for i in mini(item.req_level_types.size(), item.req_levels.size()):
		var kind: int = item.req_level_types[i]
		var need: int = item.req_levels[i]
		if kind == ItemTableReader.REQ_TYPE_CHARACTER_LEVEL:
			pair_lines.append("%s %d" % [t.call("PARAM_REQ_LV", "Required level"), need])
			var lv: int = int(p.get("level", -1))
			if lv < 0:
				any_unknown = true
			elif lv >= need:
				any_met = true
		elif MASTERY_KEYS.has(kind):
			pair_lines.append("%s: %s %s %d" % [t.call("PARAM_MASTERY_LEVEL", "Mastery level"),
				t.call(MASTERY_KEYS[kind], MASTERY_KEYS[kind]), t.call("PARAM_MASTERY", "Mastery"), need])
			if masteries.is_empty():
				any_unknown = true
			elif int(masteries.get(kind, 0)) >= need:
				any_met = true
	var pair_colour := WHITE if any_met or any_unknown else RED
	for l in pair_lines:
		_add(lines, l, pair_colour)
	if item.req_str != 0:
		var met: bool = int(p.get("str", -1)) < 0 or int(p.get("str", 0)) >= item.req_str
		_add(lines, "%s %d" % [t.call("PARAM_STR", "Str"), item.req_str], WHITE if met else RED)
	if item.req_int != 0:
		var met: bool = int(p.get("int", -1)) < 0 or int(p.get("int", 0)) >= item.req_int
		_add(lines, "%s %d" % [t.call("PARAM_INT", "Int"), item.req_str], WHITE if met else RED)
	if item.req_gender != ItemTableReader.REQ_GENDER_ANY:
		var key := "UIO_NEWCHAR_CTL_FEMALE" if item.req_gender == ItemTableReader.REQ_GENDER_WOMAN else "UIO_NEWCHAR_CTL_MALE"
		var g: int = int(p.get("gender", -1))
		_add(lines, t.call(key, "Female" if item.req_gender == 0 else "Male"), WHITE if g < 0 or g == item.req_gender else RED)
	if item.country != 3:
		var keys := ["UIO_NEWCHAR_CTL_CHINESE", "UIO_NEWCHAR_CTL_EUROPEAN", "UIO_NEWCHAR_CTL_ARABIAN"]
		var fallbacks := ["Chinese", "European", "Arabian"]
		if item.country >= 0 and item.country < 3:
			var c: int = int(p.get("country", -1))
			_add(lines, t.call(keys[item.country], fallbacks[item.country]), WHITE if c < 0 or c == item.country else RED)

static func _price(lines: Array, ctx: Dictionary, t: Callable) -> void:
	var price: int = int(ctx.get("price", -1))
	if price < 0:
		return
	_add(lines, "%s : %d%s" % [t.call("UIIT_STT_PRICE", "Price"), price, t.call("UIIT_STT_GOLD", "Gold")], WHITE)
	# Round 844 lane G part 2: a guild store good's GP price, after the gold
	# (c:0x6784a0, store slot kind 0x0f: `678fd4 test bl,0x8`, the "%s :
	# %I64d%s" of UIIT_STT_GUILD_POINT, the record's +0x20 and
	# UIIT_STT_GUILD_POINT_GP; untaxed).
	var gp: int = int(ctx.get("gp_price", 0))
	if gp > 0:
		_add(lines, "%s : %d%s" % [t.call("UIIT_STT_GUILD_POINT", "Guild point (GP)"), gp, t.call("UIIT_STT_GUILD_POINT_GP", "GP")], WHITE)
	# Round 865 stage 3: an honor store good's honor-point price, after the
	# GP's place (c:0x6784a0's `679166 test bl,0x20`: "%s : %I64d%s" of
	# UIIT_STT_TC_HONOR_POINT, the package's cost +0x30 and
	# UIIT_STT_SILKMALL_P_POINT, white; MEASURED "Honor Point : 2500P").
	var honor: int = int(ctx.get("honor_price", 0))
	if honor > 0:
		_add(lines, "%s : %d%s" % [t.call("UIIT_STT_TC_HONOR_POINT", "Honor Point"), honor, t.call("UIIT_STT_SILKMALL_P_POINT", "P")], WHITE)
	# Round 1040: a good of the arena's exchanger, its coins last (c:0x6784a0's
	# 0x679581: "%s : %I64d%s" of SN_ITEM_ETC_ARENA_COIN, the package's cost
	# +0x58 and UIIT_STT_UNIT, white).
	var coins: int = int(ctx.get("coin_price", 0))
	if coins > 0:
		_add(lines, "%s : %d%s" % [t.call("SN_ITEM_ETC_ARENA_COIN", "Arena Coin"), coins, t.call("UIIT_STT_UNIT", "Unit")], WHITE)

## Items outside the four equipment builders (consumables, alchemy, quest
## items...): their builders (other branches of 0x6860a0) are not read, so
## these keep the name, the type and the requirement block in the same bubble
## (OURS, labelled in item_tooltip.md).
static func _compose_other(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	var t: Callable = ctx.get("text", func(_k, f): return f)
	var name := item.display_name(ctx.get("names", null))
	if name == "":
		name = item.code_name
	_add(lines, name, WHITE, true, true)
	var type_name: String = ctx.get("type_name", "")
	if type_name != "":
		_blank(lines)
		_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), type_name], BEIGE)
	# Round 795: a ride or transport scroll's summon lines (0x6771c0), after
	# the type line (OURS: where 0x6860a0 puts them among its other lines is
	# not read).
	if is_ride_scroll(item):
		for l in ride_scroll_lines(item, t):
			_add(lines, String(l["text"]), l["color"])
	if item.required_character_level() > 0 or item.req_gender != ItemTableReader.REQ_GENDER_ANY:
		_requirements(lines, item, ctx, t)
	if int(ctx.get("price", -1)) >= 0:
		_blank(lines)
	_price(lines, ctx, t)
	return lines

# --- avatars (round 789) -------------------------------------------------------
#
# READ from sro_client.exe in /root/opensro-pk3av789/AVATAR_ALCHEMY_RESEARCH.md
# section 4: the avatar builder UI_SILKMALL::FUN_00682410 (c:0x682410), the
# devil's spirit builder FUN_0067b460 (c:0x67b460), and the avatar line table
# FUN_00669e20 / FUN_0066a8c0 (c:0x669e20, c:0x66a8c0) that the blue lines of a
# TypeID3 13 item and the grant window's rows go through.

# --- the Dimension hole (round 869) ---------------------------------------------

## A Dimension hole's tooltip, the generic builder UI_SILKMALL::FUN_006860a0
## (READ) on its path for this type: the name (0x67a570) and a blank; "%s: %s"
## UIIT_STT_ITEM_TYPE + the type, beige (0xffefdaa4, c:0x6862b8); the blank
## every item gets (c:0x68683b); the description (0x66f850) and its blank;
## the hole's lines (0x66f400, c:0x686a95 -> DimensionHole.tooltip_lines; no
## blank after them, c:0x686aa8 jumps past the shared one); then the
## requirement block and the price as _compose_other draws them. ctx's
## "reuse_left_ms" is the hole's re-use time left (0 none). MEASURED (grade 1,
## 1280 x 1024): name, "Sort of item: Dimension Hole", the description, a
## blank, "Level : 35 - 50", "Grade : ★", "Number of Players Allowed: 1-4",
## "Reuse time 18000Second", "Quantity 1". The quantity line is not built
## (OPEN, as for every other item: 0x6784a0's amount line is not read).
static func compose_dimension_hole(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	var t: Callable = ctx.get("text", func(_k, f): return f)
	_name_line(lines, item, ctx, 0, false)
	_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), String(ctx.get("type_name", ""))], BEIGE)
	_blank(lines)
	_description(lines, ctx)
	for l in DimensionHole.tooltip_lines(item, t, int(ctx.get("reuse_left_ms", 0))):
		_add(lines, String(l), WHITE)
	if item.required_character_level() > 0 or item.req_gender != ItemTableReader.REQ_GENDER_ANY:
		_requirements(lines, item, ctx, t)
	if int(ctx.get("price", -1)) >= 0:
		_blank(lines)
	_price(lines, ctx, t)
	return lines

## A fortress war's item (round 1071), the same generic builder's path: name,
## type, description, the requirement block with FortItemTip's lines, the price.
static func _compose_fort(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	var t: Callable = ctx.get("text", func(_k, f): return f)
	_name_line(lines, item, ctx, 0, false)
	_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), String(ctx.get("type_name", ""))], BEIGE)
	_blank(lines)
	_description(lines, ctx)
	if item.required_character_level() > 0 or item.req_gender != ItemTableReader.REQ_GENDER_ANY:
		_requirements(lines, item, ctx, t)
	_fort_lines(lines, item, ctx, t)
	if int(ctx.get("price", -1)) >= 0:
		_blank(lines)
	_price(lines, ctx, t)
	return lines

static func _fort_lines(lines: Array, item: ItemTableReader.Item, ctx: Dictionary, t: Callable) -> void:
	if not FortItemTip.has_lines(Array(item.type_ids)):
		return
	_blank(lines)
	for row: Array in FortItemTip.lines(item, ctx.get("fort", {}), t):
		_add(lines, row[0], WHITE if row[1] else FortItemTip.RED)

## The avatar line table (c:0x669e20): MATTR code -> [PARAM key, unit key].
const AVATAR_PARAMS := {
	"MATTR_AVATAR_STR": ["PARAM_STR", "PARAM_INCREASE"], "MATTR_AVATAR_STR_2": ["PARAM_STR", "PARAM_INCREASE"],
	"MATTR_AVATAR_STR_3": ["PARAM_STR", "PARAM_INCREASE"], "MATTR_AVATAR_STR_4": ["PARAM_STR", "PARAM_INCREASE"],
	"MATTR_AVATAR_INT": ["PARAM_INT", "PARAM_INCREASE"], "MATTR_AVATAR_INT_2": ["PARAM_INT", "PARAM_INCREASE"],
	"MATTR_AVATAR_INT_3": ["PARAM_INT", "PARAM_INCREASE"], "MATTR_AVATAR_INT_4": ["PARAM_INT", "PARAM_INCREASE"],
	"MATTR_AVATAR_HP": ["PARAM_HP", "PARAM_INCREASE"], "MATTR_AVATAR_MP": ["PARAM_MP", "PARAM_INCREASE"],
	"MATTR_AVATAR_ER": ["PARAM_ER", "PARAM_INCREASE"], "MATTR_AVATAR_HR": ["PARAM_HR", "PARAM_INCREASE"],
	"MATTR_AVATAR_DRUA": ["PARAM_AVATAR_DRUA", "PARAM_INCREASE"], "MATTR_AVATAR_DARA": ["PARAM_AVATAR_DARA", "PARAM_INCREASE"],
	"MATTR_AVATAR_MDIA": ["PARAM_AVATAR_MDIA", "UIIT_STT_PROBABILITY"], "MATTR_AVATAR_MDIA_2": ["PARAM_AVATAR_MDIA", "UIIT_STT_PROBABILITY"],
	"MATTR_AVATAR_MDIA_3": ["PARAM_AVATAR_MDIA", "UIIT_STT_PROBABILITY"], "MATTR_AVATAR_MDIA_4": ["PARAM_AVATAR_MDIA", "UIIT_STT_PROBABILITY"],
	"MATTR_AVATAR_HPRG": ["PARAM_AVATAR_HPRG", "PARAM_INCREASE"], "MATTR_AVATAR_MPRG": ["PARAM_AVATAR_MPRG", "PARAM_INCREASE"],
	"MATTR_AVATAR_LUCK": ["PARAM_LUCK", "PARAM_INCREASE"], "MATTR_AVATAR_LUCK_2": ["PARAM_LUCK", "PARAM_INCREASE"],
	"MATTR_AVATAR_LUCK_3": ["PARAM_LUCK", "PARAM_INCREASE"], "MATTR_AVATAR_LUCK_4": ["PARAM_LUCK", "PARAM_INCREASE"],
	"MATTR_APE": ["PARAM_ATTR_ASSIMILATION", "UIIT_STT_COUNT"],
	"MATTR_REINFORCE_ITEM_SET": ["PARAM_REINFORCE_ITEM_SET", "PARAM_REINFORCE"],
	"MATTR_RESIST_ALL_SET": ["PARAM_RESIST_ALL_SET", "PARAM_INCREASE"],
}

## The line FUN_0066a8c0 builds for `code` at `value`, "" for a code the table
## lacks (READ c:0x66aa34..0x66ab20): a PARAM key containing "STR" or "INT",
## or PARAM_HP / PARAM_MP, prints "%s %d %s"; any other "%s %d%% %s";
## the arguments are the PARAM text, the value and the unit text.
static func avatar_line(code: String, value: int, t: Callable) -> String:
	var keys: Array = AVATAR_PARAMS.get(code, [])
	if keys.is_empty():
		return ""
	var param: String = keys[0]
	var plain := param.contains("STR") or param.contains("INT") or param == "PARAM_HP" or param == "PARAM_MP"
	var fmt := "%s %d %s" if plain else "%s %d%% %s"
	return fmt % [t.call(param, param), value, t.call(keys[1], keys[1])]

## The generic blue line of a TypeID3 7, 13 or 14 item, cut before its
## "(+x%)" (READ c:0x6720fe..0x6721ce: find(L"+"), and when the position
## minus one is above 0 the string is erased from there -- the "(" -- to its
## end; the leading space stays). The cut is made only when the line carries
## the percent (INFERRED: the flag at [esp+0x17] tested before the cut).
static func cut_plus(line: String, carries_pct: bool = true) -> String:
	if not carries_pct:
		return line
	var at := line.find("+") - 1
	if at > 0:
		return line.substr(0, at)
	return line

## The blue lines of a TypeID3 13 or 14 item, each option in order: the
## generic line (0x670dd0) cut before its "(+x%)", then -- for an avatar --
## the avatar table's line (0x672204..0x67228e); each only when it is not
## empty. `options` is [{"code", "value", "pct", "level"}] (ItemTooltipInstance.
## avatar_fields); `t` the tooltip's text lookup.
static func avatar_blue_lines(options: Array, t: Callable, avatar: bool) -> PackedStringArray:
	var out := PackedStringArray()
	var key_text := func(k: String) -> String: return String(t.call(k, k))
	for o in options:
		var code := String(o.get("code", ""))
		var value := int(o.get("value", 0))
		var generic := ""
		# MATTR_STR_AVATAR / MATTR_INT_AVATAR (13/4) have their own branch in
		# 0x670dd0 (c:0x671786..0x671883): "%s %d %s", the row's level when the
		# value is 0.
		if code == "MATTR_STR_AVATAR" or code == "MATTR_INT_AVATAR":
			var shown := value if value != 0 else int(o.get("level", 0))
			generic = "%s %d %s" % [key_text.call("PARAM_STR" if code == "MATTR_STR_AVATAR" else "PARAM_INT"), shown,
				key_text.call("PARAM_INCREASE")]
		else:
			var f := MagicOptionTable.line_format(code)
			if f.is_empty():
				f = NASRUN_FORMATS.get(code, {})
			if not f.is_empty():
				var args: Array = []
				for k in f["keys"]:
					args.append(value if k == "#" else key_text.call(String(k)))
				if f["pct"]:
					args.append(maxi(int(o.get("pct", 0)), 0))
				generic = cut_plus(String(f["format"]) % args, bool(f["pct"]))
		if generic != "":
			out.append(generic)
		if avatar:
			var own := avatar_line(code, value, t)
			if own != "":
				out.append(own)
	return out

## The Nasrun options' formats in 0x670dd0 (READ: the keys; the argument
## order INFERRED by round 732's reverse-fetch rule, AVATAR_ALCHEMY_RESEARCH.md
## OPEN 2), as MagicOptionTable.FORMATS writes them.
const NASRUN_FORMATS := {
	"MATTR_NASRUN_HPNA": {"format": "%s%s %d%% %s", "keys": ["PARAM_MAX", "PARAM_HP", "#", "PARAM_INCREASE"], "pct": false},
	"MATTR_NASRUN_MPNA": {"format": "%s%s %d%% %s", "keys": ["PARAM_MAX", "PARAM_MP", "#", "PARAM_INCREASE"], "pct": false},
	"MATTR_NASRUN_UMDU": {"format": "%d%% %s (+%d%%)", "keys": ["#", "PARAM_NASRUN_UMDU"], "pct": true},
	"MATTR_NASRUN_BLOCKRATE": {"format": "%s %d %s (+%d%%)", "keys": ["PARAM_BLOCKING", "#", "PARAM_INCREASE"], "pct": true},
}

## The kind keys the dress line and the grant window name (READ c:0x8092f0).
const AVATAR_KIND_KEYS := {1: "UIIT_STT_SILKMALL_HAT", 2: "UIIT_STT_SILKMALL_DRESS", 3: "UIIT_STT_SILKMALL_ATTACH"}

## The avatar tooltip, UI_SILKMALL::FUN_00682410 (c:0x682410), line by line:
##   1 the name (0x67a570: gold seal / cyan with options / white), a blank
##   2 seal and set (0x66fa60; Rarity 0 on every avatar, MEASURED: none)
##   3 "%s: %s" UIIT_STT_ITEM_TYPE + the type name, beige
##   4 a blank
##   5 the description and a blank, when it resolves, white
##   6 a dress only: "%s: %s" UIIT_STT_SILKMALL_ATTACH + UIIT_STT_AVATAR_WEAR
##     (ChildItemCount != 0) or UIIT_STT_AVATAR_NOT_WEAR, beige
##   7 "%s: %d%s" UIIT_STT_AVATAR_MAGICOPTION_MAXCOUNT, col 158, UIIT_STT_UNIT, beige
##   8 the stat block (0x66c5b0; avatars carry none)
##   9 the requirements (0x67eec0)
##  10 the blue options (0x6780c0): a blank, then each line, cyan
##  11 the prices (0x6784a0)
## The rent/expiry block (0x672990) and the socket block (0x672740) after
## them are not built (OPEN: their contents on an avatar are not READ).
## ctx as compose(); the instance's "avatar_options" are its options as
## avatar_blue_lines takes them.
static func compose_avatar(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	var t: Callable = ctx.get("text", func(_k, f): return f)
	var instance: Dictionary = ctx.get("instance", {})
	var options: Array = instance.get("avatar_options", [])
	_name_line(lines, item, ctx, int(instance.get("plus", 0)), not options.is_empty())
	_seal_lines(lines, item, ctx, t)
	_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), String(ctx.get("type_name", ""))], BEIGE)
	_blank(lines)
	_description(lines, ctx)
	if item.type_ids.size() >= 4 and item.type_ids[3] == 2:
		var wear_key := "UIIT_STT_AVATAR_WEAR" if item.child_item_count != 0 else "UIIT_STT_AVATAR_NOT_WEAR"
		_add(lines, "%s: %s" % [t.call("UIIT_STT_SILKMALL_ATTACH", "Attachment"), t.call(wear_key, wear_key)], BEIGE)
	_add(lines, "%s: %d%s" % [t.call("UIIT_STT_AVATAR_MAGICOPTION_MAXCOUNT", "Max. no. of magic options"),
		item.max_magic_options, t.call("UIIT_STT_UNIT", "Unit")], BEIGE)
	_stats(lines, item, ctx, t, int(instance.get("plus", 0)))
	_requirements(lines, item, ctx, t)
	if not options.is_empty():
		_blank(lines)
		for l in avatar_blue_lines(options, t, true):
			_add(lines, l, CYAN)
	_price(lines, ctx, t)
	return lines

## The devil's spirit tooltip, UI_SILKMALL::FUN_0067b460 (c:0x67b460):
##   1 the name, a blank
##   2 "%s: %s" UIIT_STT_ITEM_TYPE, beige
##   3 a blank; the description and a blank when it resolves
##   4 for group g = 0, 1, 2 of the ability of (RefItemID, plus): a header
##     UIIT_STT_NASRUN_BASIC_OPTION / _ADD_OPTION / _MAGIC_OPTION, beige, then
##     each entry -- text 'xxx': the option line through 0x670dd0, else the
##     entry's own key -- white (0), green (1), cyan (2); a blank after a group
##     that printed
##   5 with magic options: UIIT_STT_NASRUN_MAGIC_OPTION, beige, the blue lines,
##     a blank
##   6 UIIT_STT_NASRUN_AWAKE_TIME (beige); not active: Param1 == -1 ?
##     UIIT_STT_NASRUN_NOT_AWAKE : "%d%s" Param1 / 86400, PARAM_DAY; active:
##     the time left, 0 -> UIIT_STT_NASRUN_AWAKE_TIMEOVER, else "%d%s %d%s
##     %d%s" days PARAM_DAY, hours PARAM_HOUR, minutes PARAM_MINUTE (white)
## The heading's font 2 is not modelled (OURS: the bubble has one size).
## ctx's "ability_groups": [[{"code", "value", "pct", "level", "text"}], x3]
## (ItemTooltipInstance.spirit_groups); the instance's "avatar_options" and
## "period" (the record's period word; absent: not active).
static func compose_devil_spirit(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	var t: Callable = ctx.get("text", func(_k, f): return f)
	var instance: Dictionary = ctx.get("instance", {})
	var options: Array = instance.get("avatar_options", [])
	_name_line(lines, item, ctx, int(instance.get("plus", 0)), not options.is_empty())
	_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), String(ctx.get("type_name", ""))], BEIGE)
	_blank(lines)
	_description(lines, ctx)
	var groups: Array = ctx.get("ability_groups", [])
	var headers := ["UIIT_STT_NASRUN_BASIC_OPTION", "UIIT_STT_NASRUN_ADD_OPTION", "UIIT_STT_NASRUN_MAGIC_OPTION"]
	var colours := [WHITE, GREEN, CYAN]
	for g in 3:
		var entries: Array = groups[g] if g < groups.size() else []
		if entries.is_empty():
			continue
		_add(lines, t.call(headers[g], headers[g]), BEIGE)
		for e in entries:
			var own := String(e.get("text", ""))
			if own != "":
				_add(lines, t.call(own, own), colours[g])
				continue
			for l in avatar_blue_lines([e], t, false):
				_add(lines, l, colours[g])
		_blank(lines)
	if not options.is_empty():
		_add(lines, t.call("UIIT_STT_NASRUN_MAGIC_OPTION", "UIIT_STT_NASRUN_MAGIC_OPTION"), BEIGE)
		for l in avatar_blue_lines(options, t, false):
			_add(lines, l, CYAN)
		_blank(lines)
	_add(lines, t.call("UIIT_STT_NASRUN_AWAKE_TIME", "UIIT_STT_NASRUN_AWAKE_TIME"), BEIGE)
	var period := int(instance.get("period", 0))
	if (period >> 31) & 1 == 0:
		if item.param1 == -1:
			_add(lines, t.call("UIIT_STT_NASRUN_NOT_AWAKE", "UIIT_STT_NASRUN_NOT_AWAKE"), WHITE)
		else:
			_add(lines, "%d%s" % [item.param1 / 86400, t.call("PARAM_DAY", "Day")], WHITE)
	else:
		var left := period & 0x7fffffff
		if left == 0:
			_add(lines, t.call("UIIT_STT_NASRUN_AWAKE_TIMEOVER", "UIIT_STT_NASRUN_AWAKE_TIMEOVER"), WHITE)
		else:
			_add(lines, "%d%s %d%s %d%s" % [left / 86400, t.call("PARAM_DAY", "Day"), (left % 86400) / 3600,
				t.call("PARAM_HOUR", "Hour"), (left % 3600) / 60, t.call("PARAM_MINUTE", "Minute")], WHITE)
	return lines

## The name line and its blank (0x67a570), as compose() draws it.
static func _name_line(lines: Array, item: ItemTableReader.Item, ctx: Dictionary, plus: int, has_options: bool) -> void:
	var name := item.display_name(ctx.get("names", null))
	if name == "":
		name = item.code_name
	if plus > 0:
		name = "%s (+%d)" % [name, plus]
	var colour := WHITE
	if is_seal(item):
		colour = GOLD
	elif has_options:
		colour = CYAN
	_add(lines, name, colour, true, true)
	_blank(lines)

## The seal and set lines (0x66fa60), as compose() draws them.
static func _seal_lines(lines: Array, item: ItemTableReader.Item, ctx: Dictionary, t: Callable) -> void:
	var sealed := false
	if is_seal(item):
		var key := seal_key(item)
		if key != "":
			_add(lines, t.call(key, SEAL_FALLBACKS.get(key, key)), GOLD, true)
			sealed = true
	if item.rarity > 2:
		if not sealed:
			_blank(lines)
		var set_name: String = ctx.get("set_name", "")
		if set_name != "":
			_add(lines, set_name, GREEN, true)

## The description (0x66f850) and its blank, when it resolves.
static func _description(lines: Array, ctx: Dictionary) -> void:
	var desc: String = ctx.get("description", "")
	if desc == "":
		return
	for row in sml2_rows(desc, WHITE):
		_add(lines, row["text"], row["color"], row["bold"])
	_blank(lines)

## `<sml2>` markup as tooltip rows (the user's report, 2026-10-05): split
## at `<br>`; a row takes the colour of the `<font color="a,r,g,b">` span it
## opens with or sits in (the four numbers are A, R, G, B -- round 714's
## review), and is bold inside `<strong>`; every tag is stripped, unknown ones
## too. A row mixing two colours takes its first (OURS: a tooltip row is one
## colour here). Plain text without tags is one row, unchanged.
static func sml2_rows(s: String, default_color: Color) -> Array:
	var rows: Array = []
	var colour := default_color
	var bold := false
	var text := ""
	var row_colour: Variant = null
	var row_bold := false
	var i := 0
	var src := s.replace("\r", "").replace("\n", "<br>")
	while i < src.length():
		var ch := src[i]
		if ch == "<":
			var close := src.find(">", i)
			if close == -1:
				text += src.substr(i)
				break
			var tag := src.substr(i + 1, close - i - 1).strip_edges()
			var lower := tag.to_lower()
			if lower == "br" or lower == "br/" or lower == "br /":
				rows.append({"text": text.strip_edges(false, true), "color": row_colour if row_colour != null else colour, "bold": row_bold or bold})
				text = ""
				row_colour = null
				row_bold = false
			elif lower == "strong" or lower == "b":
				bold = true
			elif lower == "/strong" or lower == "/b":
				bold = false
			elif lower.begins_with("font"):
				var q1 := tag.find("\"")
				var q2 := tag.find("\"", q1 + 1)
				if q1 != -1 and q2 != -1:
					var parts := tag.substr(q1 + 1, q2 - q1 - 1).split(",")
					if parts.size() == 4:
						colour = Color8(int(parts[1]), int(parts[2]), int(parts[3]), int(parts[0]))
			elif lower == "/font":
				colour = default_color
			i = close + 1
			continue
		if text.strip_edges() == "" and ch != " ":
			row_colour = colour
			row_bold = bold
		elif row_colour == null:
			row_colour = colour
		text += ch
		i += 1
	if text.strip_edges() != "" or rows.is_empty():
		rows.append({"text": text.strip_edges(false, true), "color": row_colour if row_colour != null else colour, "bold": row_bold or bold})
	return rows

# --- COS summon items (round 795) ----------------------------------------------
#
# READ from sro_client.exe (client_ui.md section 4; this round's reading of
# the builders on the box): the tooltip dispatcher 0x686c50 sends TypeID
# 3/2/1 (3/2/1/1 growth pets' flutes, 3/2/1/2 ability pets' scrolls) to
# UI_SILKMALL 0x684740, and the ride and transport scrolls, 3/3/3/2, to the
# generic 0x6860a0, whose summon block is 0x6771c0. Which characterdata row a
# scroll summons is itemdata column 119 (Desc1: ITEM_COS_C_HORSE1 ->
# COS_C_HORSE1, ITEM_COS_P_RABBIT_SCROLL -> COS_P_RABBIT; MEASURED on the
# box's Media.pk2 rows); a summoned pet's own row is its record's RefObjID.

## RefObjID -> CosTable.Row (or null), and characterdata code -> row. The
## client sets them where it loads the COS table (World3D); unset, the lines
## that need a row are left out.
static var cos_row_of: Callable
static var cos_row_by_code: Callable

## Whether `item` is a pet's summon item (TypeID 3/2/1).
static func is_pet_scroll(item: ItemTableReader.Item) -> bool:
	return item != null and item.type_ids.size() >= 4 and item.type_ids[0] == 3 \
		and item.type_ids[1] == 2 and item.type_ids[2] == 1

## Whether `item` is a ride or transport scroll (TypeID 3/3/3/2).
static func is_ride_scroll(item: ItemTableReader.Item) -> bool:
	return item != null and item.type_ids.size() >= 4 and item.type_ids[0] == 3 \
		and item.type_ids[1] == 3 and item.type_ids[2] == 3 and item.type_ids[3] == 2

## A monster's name by its RefObjID, "" when unknown (World3D binds it).
static var monster_name_of: Callable

## Whether `item` is the Rogue's monster mask (TypeID 3/2/2, c:0x666cb0).
static func is_monster_mask(item: ItemTableReader.Item) -> bool:
	return item != null and item.type_ids.size() >= 4 and item.type_ids[0] == 3 \
		and item.type_ids[1] == 2 and item.type_ids[2] == 2

## The mask's tooltip, UI_SILKMALL 0x685b80 (READ): the name and a blank; the
## type, beige, and a blank; the description and its blank; "%s : %s"
## UIIT_STT_MONSTER + the held monster's name, white, when it has a row; the
## requirements and the price.
static func compose_monster_mask(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	var t: Callable = ctx.get("text", func(_k, f): return f)
	_name_line(lines, item, ctx, 0, false)
	_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), String(ctx.get("type_name", ""))], BEIGE)
	_blank(lines)
	_description(lines, ctx)
	var ref := int((ctx.get("instance", {}) as Dictionary).get("monster_ref", 0))
	var monster := String(monster_name_of.call(ref)) if ref > 0 and monster_name_of.is_valid() else ""
	if monster != "":
		_add(lines, "%s : %s" % [t.call("UIIT_STT_MONSTER", "Monster"), monster], WHITE)
	if item.required_character_level() > 0 or item.req_gender != ItemTableReader.REQ_GENDER_ANY:
		_requirements(lines, item, ctx, t)
	if int(ctx.get("price", -1)) >= 0:
		_blank(lines)
	_price(lines, ctx, t)
	return lines

## A summon item's own fields as compose() reads them from ctx["instance"]:
## "cos_state" (CosNet.ITEM_STATE_*), "cos_ref" (the pet's RefObjID), "cos_name"
## and "cos_rent_left" (an ability pet's rent, seconds left now).
static func cos_fields(inst: ItemInstance) -> Dictionary:
	if inst == null or inst.is_equipment or inst.cos_state == 0:
		return {}
	return {"cos_state": inst.cos_state, "cos_ref": inst.cos_ref, "cos_name": inst.cos_name,
		"cos_rent_left": inst.rent_left_secs()}

static func _cos_row(ref_id: int) -> CosTable.Row:
	if ref_id == 0 or not cos_row_of.is_valid():
		return null
	return cos_row_of.call(ref_id) as CosTable.Row

## The pet scroll's tooltip, UI_SILKMALL 0x684740:
##   1 the name (bold, with the name icon) and a blank; "%s: %s"
##     UIIT_STT_ITEM_TYPE + the type, beige; a blank; the description
##   2 no pet row yet (State 1, never summoned): an ability scroll whose Param1
##     (column 118, ref +0x2b4, minutes) is not -1 adds UIIT_STT_COSNEWUI_
##     ITEM_BEFORESUM (white), UIIT_STT_COSNEWUI_RENTTIME (beige) and
##     "%d%s" Param1 / 1440 with PARAM_DAY
##   3 a growth pet's row (TypeID4 not 4): UIIT_STT_COSNEWUI_TOOLTIP_PETINFO
##     (beige); "%s : %s" ..._PETNAME + the name or UIIT_STT_COSNEWUI_TITLE
##     (white); "%s : %d" ..._PETLEVEL + the row's level, red above the
##     player's (0xffff4a4a), else white; "%s : %s" ..._PETSTATE + _DEAD
##     (State 4, red) or _NORMAL (white)
##   4 an ability pet's row with Param1 not -1: State 1 BEFORESUM; State 2 or
##     3 RENTTIME (beige) and "%d%s %d%s %d%s" days / hours / minutes of the
##     rent left (white); State 4 UIIT_STT_COSNEWUI_ITEM_EXPIRERENT
##   5 the requirements (0x67eec0) and the prices (0x6784a0)
## The colour of a line whose call was not read (the "%d%s" days, BEFORESUM
## and EXPIRERENT in branch 4) is white, the builder's shared tail colour
## (INFERRED). The per-timer rows of 4 (UIIT_PAG_SKILL / UIIT_STT_COS_INVENTORY
## and their time left) are not built: the record reader keeps no timed jobs
## (OPEN). The name's font 3 is not modelled (the bubble has one size; bold).
static func compose_pet_scroll(item: ItemTableReader.Item, ctx: Dictionary) -> Array:
	var lines: Array = []
	var t: Callable = ctx.get("text", func(_k, f): return f)
	var instance: Dictionary = ctx.get("instance", {})
	_name_line(lines, item, ctx, 0, false)
	_add(lines, "%s: %s" % [t.call("UIIT_STT_ITEM_TYPE", "Sort of item"), String(ctx.get("type_name", ""))], BEIGE)
	_blank(lines)
	_description(lines, ctx)
	var state := int(instance.get("cos_state", 0))
	var row := _cos_row(int(instance.get("cos_ref", 0)))
	var rent_on := item.param1 != -1
	if row == null:
		if item.type_ids[3] == 2 and rent_on and state == 1:
			_add(lines, t.call("UIIT_STT_COSNEWUI_ITEM_BEFORESUM", "Rental period is applied when first summoned."), WHITE)
			_add(lines, t.call("UIIT_STT_COSNEWUI_RENTTIME", "Rental period"), BEIGE)
			_add(lines, "%d%s" % [item.param1 / 1440, t.call("PARAM_DAY", "Day")], WHITE)
	elif row.type4 != 4:
		_add(lines, t.call("UIIT_STT_COSNEWUI_TOOLTIP_PETINFO", "Pet information"), BEIGE)
		var pet_name := String(instance.get("cos_name", ""))
		if pet_name == "":
			pet_name = t.call("UIIT_STT_COSNEWUI_TITLE", "No name")
		_add(lines, "%s : %s" % [t.call("UIIT_STT_COSNEWUI_TOOLTIP_PETNAME", "Pet name"), pet_name], WHITE)
		var player_level := int((ctx.get("player", {}) as Dictionary).get("level", -1))
		_add(lines, "%s : %d" % [t.call("UIIT_STT_COSNEWUI_TOOLTIP_PETLEVEL", "Pet level"), row.level],
			RED if player_level >= 0 and row.level > player_level else WHITE)
		var dead := state == 4
		_add(lines, "%s : %s" % [t.call("UIIT_STT_COSNEWUI_TOOLTIP_PETSTATE", "Pet condition"),
			t.call("UIIT_STT_COSNEWUI_TOOLTIP_PETSTATE_DEAD" if dead else "UIIT_STT_COSNEWUI_TOOLTIP_PETSTATE_NORMAL",
				"Dead" if dead else "Normal")], RED if dead else WHITE)
	elif rent_on:
		if state == 1:
			_add(lines, t.call("UIIT_STT_COSNEWUI_ITEM_BEFORESUM", "Rental period is applied when first summoned."), WHITE)
		elif state == 2 or state == 3:
			_add(lines, t.call("UIIT_STT_COSNEWUI_RENTTIME", "Rental period"), BEIGE)
			_add(lines, rent_left_text(int(instance.get("cos_rent_left", 0)) * 1000, t), WHITE)
		elif state == 4:
			_add(lines, t.call("UIIT_STT_COSNEWUI_ITEM_EXPIRERENT", "The pet's rental period has expired."), WHITE)
	# The requirement block as _compose_other draws it (only when the item
	# has one), then the price.
	if item.required_character_level() > 0 or item.req_gender != ItemTableReader.REQ_GENDER_ANY:
		_requirements(lines, item, ctx, t)
	if int(ctx.get("price", -1)) >= 0:
		_blank(lines)
	_price(lines, ctx, t)
	return lines

## "%d%s %d%s %d%s" of `ms` (0x684740's rent line): ms / 86400000 days, the
## remainder / 3600000 hours, (remainder % 3600000) / 60000 minutes.
static func rent_left_text(ms: int, t: Callable) -> String:
	var ms_left := maxi(ms, 0)
	var rem := ms_left % 86400000
	return "%d%s %d%s %d%s" % [ms_left / 86400000, t.call("PARAM_DAY", "Day"), rem / 3600000,
		t.call("PARAM_HOUR", "Hour"), (rem % 3600000) / 60000, t.call("PARAM_MINUTE", "Minute")]

## A ride or transport scroll's summon lines (0x6771c0, READ): "%s: %s"
## UIIT_STT_ITEM_SUMMON + SN_TAB_VEHICLE for a row of TypeID4 1 or SN_TAB_CART
## for 2 (beige; any other row gets an empty line), then "%s %d" PARAM_HP +
## the row's MaxHP (ref +0x1c8, column 59; white). The speed line ("%s %d %s"
## PARAM_HSTE, ref +0x10c / 10, UIIT_STT_DISTANCE_UNIT; "%s %0.1f m" when
## not a multiple of 10) and a transport's "%s %d" UIIT_STT_SLOT_AMOUNT (ref
## byte +0x1d0) are not built: neither field's characterdata column is mapped
## (OPEN, client_ui.md 6.10). Empty without a row.
static func ride_scroll_lines(item: ItemTableReader.Item, t: Callable) -> Array:
	var out: Array = []
	if not cos_row_by_code.is_valid() or item.desc1 == "":
		return out
	var row := cos_row_by_code.call(item.desc1) as CosTable.Row
	if row == null:
		return out
	var summon := ""
	if row.type4 == 1:
		summon = "%s: %s" % [t.call("UIIT_STT_ITEM_SUMMON", "Summon item"), t.call("SN_TAB_VEHICLE", "Vehicle")]
	elif row.type4 == 2:
		summon = "%s: %s" % [t.call("UIIT_STT_ITEM_SUMMON", "Summon item"), t.call("SN_TAB_CART", "Trans")]
	out.append({"text": summon, "color": BEIGE})
	out.append({"text": "%s %d" % [t.call("PARAM_HP", "HP"), row.max_hp], "color": WHITE})
	return out

## The holes of an item that has any (round 1036, READ 0x672740 behind
## 0x8ba660): a blank, each made hole -- UIIT_STT_SOCKET_EMPTY_SLOT or "<stone>
## <Lv><level>", white and bold -- a blank, then UIIT_STT_SOCKET_HELP_TIP. It
## comes after everything else.
static func add_sockets(lines: Array, sockets: Dictionary, name_of: Callable, t: Callable) -> void:
	if sockets.is_empty():
		return
	_blank(lines)
	for hole in 3:
		if not sockets.has(hole):
			continue
		var h: Dictionary = sockets[hole]
		if int(h["stone"]) == 0:
			_add(lines, t.call("UIIT_STT_SOCKET_EMPTY_SLOT", "Empty slot"), WHITE, true)
		else:
			_add(lines, "%s %s%d" % [name_of.call(int(h["stone"])), t.call("UIIT_STT_LEVEL_LV", "Lv"), int(h["level"])], WHITE, true)
	_blank(lines)
	_add(lines, t.call("UIIT_STT_SOCKET_HELP_TIP", "Right-click it for more about its sockets."), WHITE)

static func _add(lines: Array, text: String, colour: Color, bold: bool = false, icon: bool = false) -> void:
	lines.append({"text": text, "color": colour, "bold": bold, "icon": icon})

static func _blank(lines: Array) -> void:
	lines.append({"text": "", "color": WHITE, "bold": false, "icon": false})

## Plain text of the lines, one per row (for logs and tests).
static func as_text(lines: Array) -> String:
	var out := PackedStringArray()
	for l in lines:
		out.append(String(l["text"]))
	return "\n".join(out)
