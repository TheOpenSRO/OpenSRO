extends SceneTree

## Exercises SkillDataReader against synthetic rows shaped like the real
## skillgroup.txt / skilldata_*.txt (never real game data):
##   godot4 --headless --path client --script res://scripts/npc/skill_data_reader_test.gd

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## A skillgroup row with the fields at the columns the reader reads.
func _group(mastery: String, row: String, name_code: String, icon: String) -> String:
	var cols := PackedStringArray()
	cols.resize(7)
	cols.fill("0")
	cols[SkillDataReader.G_MASTERY] = mastery
	cols[SkillDataReader.G_ROW] = row
	cols[SkillDataReader.G_NAME] = name_code
	cols[SkillDataReader.G_ICON] = icon
	return "\t".join(cols)

## A skilldata row (119 columns) with the fields the reader reads.
func _skill(base_id: String, level: String, mastery: String, req_ml: String,
		group_row: String, icon: String, name: String) -> String:
	var cols := PackedStringArray()
	cols.resize(119)
	cols.fill("0")
	cols[SkillDataReader.S_UNIQUE_ID] = str(int(base_id) * 100 + int(level))
	cols[SkillDataReader.S_BASE_ID] = base_id
	cols[SkillDataReader.S_BASIC_CODE] = name.replace("SN_", "") + "_0" + level
	cols[SkillDataReader.S_LEVEL] = level
	cols[SkillDataReader.S_MASTERY] = mastery
	cols[SkillDataReader.S_REQ_MASTERY_LEVEL] = req_ml
	cols[SkillDataReader.S_GROUP_ROW] = group_row
	cols[SkillDataReader.S_ICON] = icon
	cols[SkillDataReader.S_NAME] = name
	# Cast stats: cast/cooldown/range constant per skill; sp/mp rise per level.
	cols[SkillDataReader.S_CAST_TIME] = "400"
	cols[SkillDataReader.S_REUSE_DELAY] = "3000"
	cols[SkillDataReader.S_RANGE] = "0"
	cols[SkillDataReader.S_TARGET_REQUIRED] = "1"
	cols[SkillDataReader.S_TARGET_LAND] = "0"
	cols[SkillDataReader.S_REQ_SP] = str(int(level) * 10)
	cols[SkillDataReader.S_CONSUME_MP] = str(int(level) * 5)
	cols[SkillDataReader.S_TOOLTIP_DESC] = name + "_TT"
	# Level 2 of every synthetic skill needs group 174 at level 9 -- the shape
	# of the real SKILL_CH_SWORD_SMASH_B_01 row (ReqLearn_Skill1/Level1).
	if level == "2":
		cols[SkillDataReader.S_REQ_SKILL_1] = "174"
		cols[SkillDataReader.S_REQ_SKILL_LEVEL_1] = "9"
	return "\t".join(cols)

func _init() -> void:
	var timed := _skill("1", "1", "257", "1", "1", "x", "SN_A").split("\t")
	timed[8] = "2"
	timed[11] = "500"
	timed[12] = "800"
	timed[13] = "900"
	timed[14] = "1500"
	_check(SkillDataReader.reuse_ms(timed) == 2200, "active skill timer includes the whole cast")
	timed[14] = "0"
	_check(SkillDataReader.reuse_ms(timed) == 0, "untimed links stay ready")
	_test_groups()
	_test_skills()
	_test_chain_head()
	_test_extension_requirement()
	_test_range_passives()
	_test_level_range_and_targeting()
	_test_europe()
	if _failures == 0:
		print("ALL PASS")
		quit(0)
	else:
		print("%d FAILURES" % _failures)
		quit(1)

func _test_groups() -> void:
	var rows := PackedStringArray([
		"// a comment row the real file carries",
		_group("257", "0", "UIIT_G0", "skillgroup\\china\\pack_sword_smash.ddj"),
		_group("257", "2", "UIIT_G2", "skillgroup\\china\\pack_sword_shield.ddj"),
		_group("257", "1", "UIIT_G1", "skillgroup\\china\\pack_sword_chain.ddj"),
		# Europe (round 691) -- kept too: its window lays out these bars.
		_group("513", "0", "EU_WARRIOR_GROUP_FRENZY_TT_DESC", "skillgroup\\europe\\pack_frenzy.ddj"),
		# A group of neither race's icon directory -- dropped.
		_group("1", "0", "xxx", "xxx"),
	])
	var groups := SkillDataReader.parse_groups(("\n".join(rows) + "\n").to_utf16_buffer())
	_check(groups.has(257) and groups.has(513) and not groups.has(1),
		"china and europe groups kept, a group of neither dropped")
	if groups.has(257):
		var g: Array = groups[257]
		_check(g.size() == 3, "three groups for mastery 257 (got %d)" % g.size())
		_check(g[0].row == 0 and g[1].row == 1 and g[2].row == 2,
			"groups are ordered by row")
		_check(g[0].icon_path == "skillgroup\\china\\pack_sword_smash.ddj",
			"the group icon is the table's own path")

func _test_skills() -> void:
	var rows := PackedStringArray([
		# SMASH_A: two levels -> one base skill, max level 2, min req 5.
		_skill("174", "1", "257", "5", "0", "skill\\china\\sword_smash_a.ddj", "SN_SKILL_CH_SWORD_SMASH_A"),
		_skill("174", "2", "257", "7", "0", "skill\\china\\sword_smash_a.ddj", "SN_SKILL_CH_SWORD_SMASH_A"),
		# SMASH_B, same row.
		_skill("175", "1", "257", "27", "0", "skill\\china\\sword_smash_b.ddj", "SN_SKILL_CH_SWORD_SMASH_B"),
		# CHAIN_A, row 1.
		_skill("177", "1", "257", "7", "1", "skill\\china\\sword_chain_a.ddj", "SN_SKILL_CH_SWORD_CHAIN_A"),
		# A skill for a mastery the caller did not ask for -> dropped.
		_skill("900", "1", "999", "1", "0", "skill\\x.ddj", "SN_SKILL_CH_OTHER"),
		# The ungrouped basic attack (row 255) -> dropped from the grid.
		_skill("173", "1", "257", "0", "255", "skill\\basic.ddj", "SN_SKILL_CH_BASIC"),
	])
	var grid := SkillDataReader.parse_skills(
		[("\n".join(rows) + "\n").to_utf16_buffer()], PackedInt32Array([257, 258]))
	_check(grid.has("257:0") and grid.has("257:1"), "rows keyed by mastery:row")
	_check(not grid.has("257:255"), "the ungrouped row 255 is dropped")
	_check(not grid.has("999:0"), "a mastery the caller did not ask for is dropped")
	if grid.has("257:0"):
		var r0: Array = grid["257:0"]
		_check(r0.size() == 2, "row 0 has two base skills, levels collapsed (got %d)" % r0.size())
		if r0.size() == 2:
			_check(r0[0].base_id == 174 and r0[0].column == 0
				and r0[1].base_id == 175 and r0[1].column == 1,
				"columns are assigned by base-id order")
			_check(r0[0].max_level == 2, "max level aggregates across a skill's levels")
			_check(r0[0].min_req_mastery_level == 5,
				"min required mastery level aggregates across levels")
			_check(r0[0].first_level_id == 174 * 100 + 1,
				"first_level_id is the level-1 row's unique id (got %d)" % r0[0].first_level_id)
			_check(r0[0].level_ids.size() == 2
				and r0[0].level_ids[0] == 174 * 100 + 1
				and r0[0].level_ids[1] == 174 * 100 + 2,
				"level_ids holds each level's unique id in order")
			_check(r0[0].level_reqs.size() == 2
				and r0[0].level_reqs[0] == 5 and r0[0].level_reqs[1] == 7,
				"level_reqs holds each level's required mastery level")
			_check(r0[0].level_sp.size() == 2
				and r0[0].level_sp[0] == 10 and r0[0].level_sp[1] == 20,
				"level_sp holds each level's learn SP cost")
			_check(r0[0].level_mp.size() == 2
				and r0[0].level_mp[0] == 5 and r0[0].level_mp[1] == 10,
				"level_mp holds each level's cast MP cost")
			_check(r0[0].cast_time_ms == 400 and r0[0].cooldown_ms == 3000
				and r0[0].range_val == 0,
				"cast time / cooldown / range are the skill's constants")
			_check(r0[0].desc_code == "SN_SKILL_CH_SWORD_SMASH_A_TT",
				"desc_code is the tooltip description token")
			_check(r0[0].level_prereqs.size() == 2 and (r0[0].level_prereqs[0] as Array).is_empty()
				and (r0[0].level_prereqs[1] as Array).size() == 1
				and int(r0[0].level_prereqs[1][0][0]) == 174 and int(r0[0].level_prereqs[1][0][1]) == 9,
				"level_prereqs holds each level's (group, level) prerequisites (got %s)" % str(r0[0].level_prereqs))
			_check(r0[0].cast_anim_name() == "skill_ch_sword_smash_a",
				"cast_anim_name lowercases Basic_Code and drops the level suffix (got %s)" % r0[0].cast_anim_name())

## Range kept per level, and the two targeting bytes the skill tick reads.
## The shapes are the real ones, synthetic values: a SKILL_CH_BOW_SPECIAL-like
## skill whose Range rises 2 a level (204, 206), a self-cast skill with
## Target_Required 0 (the SKILL_CH_WATER_SELFHEAL shape), and a land-targeted
## one (the SKILL_CH_LIGHTNING_GYEONGGONG_B/D shape).
func _test_level_range_and_targeting() -> void:
	var bow1 := _skill("467", "1", "258", "1", "0", "skill\\china\\bow_special_a.ddj", "SN_SKILL_CH_BOW_SPECIAL_A").split("\t")
	var bow2 := _skill("467", "2", "258", "3", "0", "skill\\china\\bow_special_a.ddj", "SN_SKILL_CH_BOW_SPECIAL_A").split("\t")
	bow1[SkillDataReader.S_RANGE] = "204"
	bow2[SkillDataReader.S_RANGE] = "206"
	var heal := _skill("600", "1", "276", "1", "1", "skill\\china\\water_selfheal.ddj", "SN_SKILL_CH_WATER_SELFHEAL_A").split("\t")
	heal[SkillDataReader.S_TARGET_REQUIRED] = "0"
	var land := _skill("700", "1", "274", "1", "2", "skill\\china\\lightning_gyeonggong.ddj", "SN_SKILL_CH_LIGHTNING_GYEONGGONG_B").split("\t")
	land[SkillDataReader.S_TARGET_LAND] = "1"
	var rows := PackedStringArray(["\t".join(bow1), "\t".join(bow2), "\t".join(heal), "\t".join(land)])
	var grid := SkillDataReader.parse_skills(
		[("\n".join(rows) + "\n").to_utf16_buffer()], PackedInt32Array([258, 274, 276]))
	if not (grid.has("258:0") and grid.has("276:1") and grid.has("274:2")):
		_check(false, "the three synthetic skills parse (got %s)" % str(grid.keys()))
		return
	var bow: SkillDataReader.BaseSkill = grid["258:0"][0]
	_check(bow.level_range.size() == 2 and bow.level_range[0] == 204 and bow.level_range[1] == 206,
		"level_range keeps each level's Range (got %s)" % str(bow.level_range))
	_check(bow.range_val == 204, "range_val stays the level-1 Range (got %d)" % bow.range_val)
	_check(bow.level_target_required[0] == 1 and bow.level_target_required[1] == 1
		and bow.level_target_land[0] == 0,
		"a targeted skill reads Target_Required 1, TargetType_Land 0")
	var self_heal: SkillDataReader.BaseSkill = grid["276:1"][0]
	_check(self_heal.level_target_required.size() == 1 and self_heal.level_target_required[0] == 0,
		"a self heal reads Target_Required 0 (col 22)")
	var ghost: SkillDataReader.BaseSkill = grid["274:2"][0]
	_check(ghost.level_target_required[0] == 1 and ghost.level_target_land[0] == 1,
		"a land-targeted skill reads TargetType_Land 1 (col 24)")

## Round 691: Europe's skills read like China's -- SKILL_EU_ rows of a Europe
## mastery land in the grid, with their weapon requirement; the race's tables
## and the cast clip's race directory.
func _test_europe() -> void:
	var cross := _skill("764", "1", "518", "4", "8", "skill\\europe\\cleric\\cross.ddj", "SN_SKILL_EU_CLERIC_BATTLEA_CROSS_A")
	var cols := cross.split("\t")
	cols[SkillDataReader.S_REQ_WEAPON_1] = "15"
	cols[SkillDataReader.S_REQ_WEAPON_2] = "255"
	var rows := PackedStringArray(["\t".join(cols),
		# A China row asked for under a Europe mastery list is dropped.
		_skill("174", "1", "257", "5", "0", "skill\\china\\sword_smash_a.ddj", "SN_SKILL_CH_SWORD_SMASH_A")])
	var grid := SkillDataReader.parse_skills([("\n".join(rows) + "\n").to_utf16_buffer()],
		PackedInt32Array([513, 514, 515, 516, 517, 518]))
	_check(grid.has("518:8") and not grid.has("257:0"), "a Europe mastery's SKILL_EU_ row is read; China's is not asked for")
	if grid.has("518:8"):
		var s: SkillDataReader.BaseSkill = (grid["518:8"] as Array)[0]
		_check(s.req_weapon_1 == 15 and s.req_weapon_2 == 255, "ReqCast_Weapon1/2 read (got %d/%d)" % [s.req_weapon_1, s.req_weapon_2])
		_check(s.weapon_requirement() == "Light Staff", "the weapon line names the code (got '%s')" % s.weapon_requirement())
		_check(s.cast_anim_name() == "skill_eu_cleric_battlea_cross_a", "the clip base name (got %s)" % s.cast_anim_name())
	var none := SkillDataReader.BaseSkill.new()
	_check(none.weapon_requirement() == "", "no requirement (255/255) gives no weapon line")
	none.req_weapon_1 = 7
	none.req_weapon_2 = 8
	_check(none.weapon_requirement() == "One-handed Sword or Two-handed Sword", "two codes join (got '%s')" % none.weapon_requirement())
	_check(SkillDataReader.cast_clip_path("europe_woman", "skill_eu_x") == "Prim\\Ani\\Char\\Europe\\woman\\skill_eu_x.ban",
		"a Europe woman's clip is under Europe\\woman (got %s)" % SkillDataReader.cast_clip_path("europe_woman", "skill_eu_x"))
	_check(SkillDataReader.cast_clip_path("europe_man", "a") == "Prim\\Ani\\Char\\Europe\\man\\a.ban"
		and SkillDataReader.cast_clip_path("china_woman", "a") == "Prim\\Ani\\Char\\China\\woman\\a.ban"
		and SkillDataReader.cast_clip_path("china_man", "a") == "Prim\\Ani\\Char\\China\\man\\a.ban"
		and SkillDataReader.cast_clip_path("", "a") == "Prim\\Ani\\Char\\China\\man\\a.ban",
		"the other bodies keep China's directories")
	_check(SkillDataReader.tables_for_race(1) == SkillDataReader.LEGACY_EUROPE_SKILL_TABLES
		and SkillDataReader.tables_for_race(0) == SkillDataReader.LEGACY_SKILL_TABLES, "without an archive, each race reads its legacy cover")
	var all := SkillDataReader.all_tables()
	var nums: Array = []
	for p in all:
		nums.append(SkillDataReader._table_number(String(p)))
	_check(nums == [1000, 5000, 9000, 10000, 12000, 15000, 22000, 25000, 30000, 35000],
		"all_tables is both lists once each in numeric order (got %s)" % str(nums))

func _test_chain_head() -> void:
	var head := _skill("791", "1", "257", "110", "4", "head.ddj", "SN_SKILL_CH_HEAD").split("\t")
	head[SkillDataReader.S_REQ_SP] = "33"
	head[SkillDataReader.S_REQ_SKILL_1] = "712"
	head[SkillDataReader.S_REQ_SKILL_LEVEL_1] = "8"
	var part := _skill("791", "1", "257", "110", "4", "part.ddj", "SN_SKILL_CH_PART").split("\t")
	part[SkillDataReader.S_UNIQUE_ID] = "79201"
	part[SkillDataReader.S_REQ_SP] = "0"
	var a := ("\t".join(head) + "\n").to_utf16_buffer()
	var b := ("\t".join(part) + "\n").to_utf16_buffer()
	for files in [[a, b], [b, a], [a, b, a, b]]:
		var grid := SkillDataReader.parse_skills(files, PackedInt32Array([257]))
		var s: SkillDataReader.BaseSkill = grid["257:4"][0]
		_check(s.first_level_id == 79101 and s.level_ids[0] == 79101 and s.level_sp[0] == 33, "learn the head in either file order")
		_check(s.level_prereqs[0] == [[712, 8]] and s.icon_path == "head.ddj" and s.basic_code == "SKILL_CH_HEAD_01", "only the head supplies prerequisites and visuals")
		var view := SkillBoard.slot_view(0, 1, 110, s.level_ids, s.level_reqs, s.level_sp, true, 33)
		_check(view.button == SkillBoard.Btn.ADD and view.target_id == 79101, "mastery 110 can add the chain")

func _test_extension_requirement() -> void:
	var cols := _skill("32", "1", "274", "10", "6", "icon.ddj", "SN_SKILL_CH_LIGHT_SAINTA_ABNORMAL_A").split("\t")
	cols[SkillDataReader.S_UNIQUE_ID] = str((1 << 20) + 36791)
	for pair in [[10, 110], [75, 75]]:
		cols[SkillDataReader.S_REQ_MASTERY_LEVEL] = str(pair[0])
		var grid := SkillDataReader.parse_skills(["\t".join(cols).to_utf16_buffer()], PackedInt32Array([274]))
		var s: SkillDataReader.BaseSkill = grid["274:6"][0]
		_check(s.level_reqs[0] == pair[1] and s.min_req_mastery_level == pair[1],
			"the remapped Lightning requirement follows the server and preserves a custom limit")

func _test_range_passives() -> void:
	var rows := PackedStringArray()
	for i in [1, 2, 3]:
		var cols := _skill(str(i), "1", "515", "1", "0", "icon.ddj", "SN_SKILL_EU_RANGE").split("\t")
		var words := ["1936028790", "1128419905", "10"] if i == 1 else [
			"1734702198", "123", "1734702198", "1128419905" if i == 2 else "1464422997"]
		for j in words.size():
			cols[SkillBuffCatalog.PARAM_BLOCK_COLUMN + j] = words[j]
		rows.append("\t".join(cols))
		if i == 1:
			cols[SkillDataReader.S_LEVEL] = "2"
			cols[SkillDataReader.S_UNIQUE_ID] = "102"
			cols[SkillBuffCatalog.PARAM_BLOCK_COLUMN + 2] = "20"
			rows.append("\t".join(cols))
	var grid := SkillDataReader.parse_skills(["\n".join(rows).to_utf16_buffer()], PackedInt32Array([515]))
	var skills: Array = grid["515:0"]
	var passive: SkillDataReader.BaseSkill = skills[0]
	var known := {101: true, 102: true}
	var bonus := SkillDataReader.range_bonus(skills[1].range_vars[201], [passive], known)
	_check(CombatNet.effective_range(0, 180, bonus) == 200 and CombatNet.effective_range(150, 180, bonus) == 170,
		"highest learned range passive follows the weapon fallback or explicit skill range")
	_check(SkillDataReader.range_bonus(skills[2].range_vars[301], [passive], known) == 0,
		"crossbow range leaves wizard spells unchanged")
	known.erase(102)
	_check(SkillDataReader.range_bonus(skills[1].range_vars[201], [passive], known) == 10,
		"withdrawing the top rank immediately reduces range")
