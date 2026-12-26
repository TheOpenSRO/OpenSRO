extends RefCounted

## One hover at a time. Keep the skill book compact and share the same
## parameter walk with buff icons. Display the skill's own values; the
## target-dependent damage roll belongs to combat, not the tooltip.
var rows := PackedStringArray()
var _text: Callable

func _init(ctx: Dictionary) -> void:
	_text = ctx.get("text", Callable())

# Only replace these specific English table strings. Localized and custom
# text packs should continue to provide their own terminology.
const ENGLISH_LABELS := {
	"Continuous hours": "Duration", "Second": "sec", "Day": "days",
	"Time/times": "hits", "Status error effect": "Elemental effects",
	"Treat status error": "Effects removed", "Phy. Def. pwr. Of shield": "Shield physical defense",
	"Blood Sucking Amount": "Life steal", "Disperse Rate": "Damage shared",
	"Surrounding range": "Area", "Front range": "Front", "Simultaneous attack": "Targets",
	"Attack distance": "Range", "Transfer range": "Chain", "Number of Connections": "Links",
}

func _t(key: String, fallback: String) -> String:
	if _text.is_valid():
		var value := String(_text.call(key, fallback)).strip_edges()
		if value not in ["", "0", "NULL", key]:
			return ENGLISH_LABELS.get(value, value)
	return fallback

func _seconds(ms: int) -> String:
	# Cast times can be shorter than a tenth of a second.
	return "%s %s" % [String.num(ms / 1000.0, 3).trim_suffix(".0"), _t("PARAM_SECOND", "sec")]

func _distance(units: int) -> String:
	return "%.1f%s" % [units / 10.0, _t("UIIT_STT_DISTANCE_UNIT", "m")]

func cast_details(cast_ms: int, reuse_ms: int, reach: int) -> void:
	if reach > 0:
		rows.append("%s %s" % [_t("PARAM_RANGE", "Attack distance"), _distance(reach)])
	if cast_ms > 0:
		rows.append("Casting time %s" % _seconds(cast_ms))
	if reuse_ms > 0:
		rows.append("%s %s" % [_t("UIIT_STT_ITEM_FORMAT_COOLTIME", "Reuse time"), _seconds(reuse_ms)])

func describe(words: PackedInt64Array, duration: bool, followups: Array[PackedInt64Array] = []) -> void:
	var block := SkillBuffCatalog.walk(words)
	var values: Dictionary = block["values"]
	if duration and values.has("dura"):
		# Long durations can have the high bit set in a signed table.
		var ms := int(values["dura"][0]) & 0xffffffff
		if ms > 0:
			var span := _seconds(ms) if ms <= 86400000 else "%d %s" % [int(ms / 86400000.0), _t("PARAM_DAY", "days")]
			rows.append("%s %s" % [_t("PARAM_DURA", "Duration"), span])
	if values.has("lnks"):
		var link: PackedInt64Array = values["lnks"]
		if link[1] > 0:
			rows.append("%s %s" % [_t("UIIT_STT_EU_LINK_INTERVAL", "Connection distance"), _distance(link[1])])
		if link[2] > 0:
			rows.append("%s %d" % [_t("UIIT_STT_EU_LINK_AMOUNT", "Number of connections"), link[2]])
	var blocks := [block]
	for link in followups:
		blocks.append(SkillBuffCatalog.walk(link))
	_attack(blocks)
	# A follow-up may introduce a status or repeat an earlier effect.
	# Decode every run, not just the first value of a repeated code.
	for part in blocks:
		for i in part["codes"].size():
			var code: String = part["codes"][i]
			# Threat is applied to each blow separately. Listing the varying
			# flat terms of a chain as simultaneous bonuses is misleading.
			if code in ["tant", "tnt2"] and blocks.size() > 1:
				continue
			_effect(code, part["runs"][i])
	var unique := PackedStringArray()
	for row in rows:
		if row not in unique:
			unique.append(row)
	rows = unique

## The chain tooltip averages the damage fields across attack records
## (integer truncation), but counts all the hits in the sequence.
func _attack(blocks: Array) -> void:
	var mask := 0
	var percent := 0
	var low := 0
	var high := 0
	var count := 0
	var hits := 0
	for block in blocks:
		var values: Dictionary = block["values"]
		hits += int(values["mc"][1]) if values.has("mc") else 1
		if not values.has("att"):
			continue
		var att: PackedInt64Array = values["att"]
		mask |= att[0]
		percent += att[1]
		low += att[2]
		high += att[3]
		count += 1
	if count > 0 and mask & 12 and low > 0 and high > 0:
		@warning_ignore("integer_division")
		rows.append("%s %d~%d (%d%%)" % [_power(mask & 4 != 0), low / count, high / count, percent / count])
	if hits > 1:
		var title := _t("PARAM_MC_COUNT", "Successive shots")
		var unit := _t("UIIT_STT_COUNT", "hits")
		rows.append("%d hits" % hits if title == "Successive shots" and unit == "hits" else "%s %d %s" % [title, hits, unit])

func _area(v: PackedInt64Array) -> void:
	var label := ""
	var count_label := _t("UIIT_STT_SAME_TIME_ATTACK", "Simultaneous attack")
	match v[1]:
		1, 2:
			label = _t("UIIT_STT_NEAR_RANGE", "Surrounding range") if v[1] == 1 else _t("UIIT_STT_FRONT_RANGE", "Front range")
			label += " %s %s" % [_t("UIIT_STT_RADIUS", "Radius"), _distance(v[2])]
		3, 4:
			label = _t("UIIT_STT_PIERCING_RANGE", "Penetration range")
			count_label = _t("UIIT_STT_PIERCING_NUM", "Penetrations")
		6:
			label = "%s %s %s" % [_t("UIIT_STT_TRANSITION_RANGE", "Transfer range"), _t("UIIT_STT_DISTANCE", "Distance"), _distance(v[2])]
			count_label = _t("UIIT_STT_TRANSITION_COUNT", "Transfers")
		_:
			return
	if v[3] > 0:
		label += " (%s %d)" % [count_label, v[3]]
	if v[1] in [3, 4] and v[4] > 0:
		label += ", %s %s -%d%%" % [_t("UIIT_STT_DAMAGE", "Damage"), _t("PARAM_DECREASE", "Reduce"), v[4]]
	rows.append(label)

func _power(physical: bool) -> String:
	return _t("PARAM_PA", "Phy. atk. pwr.") if physical else _t("PARAM_MA", "Mag. atk. pwr.")

func _damage(physical: bool) -> String:
	return _t("UIIT_STT_PHY_DAMAGE", "Physical damage") if physical else _t("UIIT_STT_MAG_DAMAGE", "Magical damage")

func _defense(physical: bool) -> String:
	return _t("PARAM_PD", "Phy. def. pwr.") if physical else _t("PARAM_MD", "Mag. def. pwr.")

func _stat(label: String, amount: int, percent: bool = false) -> void:
	if amount != 0:
		rows.append("%s %+d%s" % [label, amount, "%" if percent else ""])

func _pair(label: String, v: PackedInt64Array) -> void:
	_stat(label, v[0])
	_stat(label, v[1], true)

const ELEMENTS := {
	"fz": ["FZ", "Freezing"], "fb": ["FB", "Frostbite"], "es": ["ES", "Electric shock"],
	"bu": ["BU", "Burn"], "ps": ["PS", "Poisoning"], "zb": ["ZB", "Zombie"],
}
const STATES := {
	"se": ["SLEEP", "Sleep"], "rt": ["ROOT", "Bind"], "sl": ["SLOW", "Dull"],
	"fe": ["FEAR", "Fear"], "my": ["MYOPIA", "Short-sight"], "bl": ["BLOOD", "Bleed"],
	"dn": ["DN", "Darkness"], "st": ["STUN", "Stun"], "ds": ["DISEASE", "Disease"],
	"ca": ["CHAOS", "Confusion"], "cssr": ["CURSE_STR", "Impotent"], "csit": ["CURSE_INT", "Division"],
	"cspd": ["CURSE_PD", "Decay"], "csmd": ["CURSE_MD", "Weaken"], "cshp": ["CURSE_HP", "Panic"],
	"csmp": ["CURSIE_MP", "Combustion"], "tb": ["TIME_BOMB", "Hidden"], "stns": ["STONE", "Petrify"],
}

func _state(code: String, v: PackedInt64Array) -> void:
	var chance := _t("UIIT_STT_PROBABILITY", "Probability")
	var lv := _t("UIIT_STT_LEVEL_LV", "Lv")
	if ELEMENTS.has(code):
		var element: Array = ELEMENTS[code]
		var power := "%s %d" % [_t("PARAM_POWER", "Effect"), v[0]]
		if code == "bu":
			power += ", %s %d" % [lv, v[2]]
		rows.append("%s %s %d%% (%s)" % [_t("PARAM_" + element[0], element[1]), chance, v[1], power])
	else:
		var state: Array = STATES[code]
		var span := _seconds(v[0])
		if code == "tb":
			# The bomb packs four fuse choices as seconds, one per byte.
			var times := PackedStringArray()
			for shift: int in [0, 8, 16, 24]:
				var sec := (v[0] >> shift) & 255
				if sec != 0 and str(sec) not in times:
					times.append(str(sec))
			span = "%s %s" % ["/".join(times), _t("PARAM_SECOND", "sec")]
		rows.append("%s %s %d (%s %d%%, %s)" % [_t("PARAM_" + state[0], state[1]), lv, v[2], chance, v[1], span])
		if code == "tb":
			rows.append("%s %d" % [_t("UIIT_STT_EU_TRAP_DEMAGE", "Trap damage"), v[3]])

func _effect(code: String, v: PackedInt64Array) -> void:
	if ELEMENTS.has(code) or STATES.has(code):
		_state(code, v)
		return
	match code:
		"efr":
			_area(v)
		"ko":
			rows.append("%s %d%% (%s %d)" % [_t("PARAM_KO", "Knock-down"), v[1], _t("UIIT_STT_LEVEL_LV", "Lv"), v[0]])
		"kb":
			rows.append("%s %d%%" % [_t("PARAM_KB", "Knock-back probability"), v[0]])
		"da":
			_stat(_t("PARAM_DA", "Down-attack damage"), v[0] - 100, true)
		"cr":
			_pair(_t("PARAM_CRITICAL", "Critical"), v)
		"ck":
			rows.append("%s %d%%" % [_t("PARAM_CK", "Slaughter probability"), v[0]])
		"ru":
			rows.append("%s +%s" % [_t("PARAM_RU", "Shot range"), _distance(v[0])])
		"tele", "tel2", "tel3":
			rows.append("%s %s" % [_t("PARAM_TELE", "Moving distance"), _distance(v[1])])
		"defp", "defr":
			_stat(_defense(true), v[0], code == "defr")
			_stat(_defense(false), v[1], code == "defr")
		"apau", "apru":
			_stat(_power(true), v[0], code == "apru")
			_stat(_power(false), v[1], code == "apru")
		"dru":
			_stat(_damage(true), v[0], true)
			_stat(_damage(false), v[1], true)
		"dru2", "odar", "lkdr":
			for mask in [4, 8]:
				if v[0] & mask:
					var label := _damage(mask == 4)
					if code == "odar":
						label += " " + _t("PARAM_ABSORB", "Absorption")
					elif code == "lkdr":
						label += " " + _t("PARAM_TRANS", "Transfer")
					_stat(label, v[1], true)
		"ar":
			_stat(_t("PARAM_PR", "Phy. absorption"), v[0], true)
			_stat(_t("PARAM_MR", "Mag. absorption"), v[1], true)
		"br":
			_stat(_t("PARAM_BLOCKING", "Blocking rate"), v[1])
		"hr":
			_pair(_t("PARAM_HR", "Attack rate"), v)
		"er":
			_pair(_t("PARAM_ER", "Parry rate"), v)
		"thrd":
			_stat(_t("PARAM_HR", "Attack rate"), -v[0])
		"terd":
			_stat(_t("PARAM_ER", "Parry rate"), -v[0])
		"hpi", "mpi":
			_pair(_t("PARAM_MAX", "Maximum") + (" HP" if code == "hpi" else " MP"), v)
		"stri", "inti":
			_stat(_t("PARAM_STR", "Str") if code == "stri" else _t("PARAM_INT", "Int"), v[0])
		"hste", "hst2", "hst3":
			_stat(_t("PARAM_HSTE", "Moving speed"), v[0], true)
		"irgc":
			_stat("HP " + _t("PARAM_IRGC", "Regeneration"), v[0], true)
			_stat("MP " + _t("PARAM_IRGC", "Regeneration"), v[1], true)
		"heal":
			_pair(_t("PARAM_HEAL_HP", "HP recovery"), v)
			_pair(_t("PARAM_HEAL_MP", "MP recovery"), v.slice(2))
		"puls":
			rows.append("Interval %s" % _seconds(v[0]))
		"onff":
			# Two editions of the text table disagree on the argument order.
			rows.append("%s / %s" % [_t("PARAM_REQ_MP", "Consumed MP: %d").replace("%d", str(v[1])), _seconds(v[0])])
		"resu":
			rows.append("%s (%s %d)" % [_t("PARAM_RESU", "Revival"), _t("UIIT_STT_LEVEL_LV", "Lv"), v[0]])
			if v[1] > 0:
				rows.append("%s %d%% %s" % [_t("PARAM_LOSE_EXP", "Lost Experience Point"), v[1], _t("PARAM_RESTORE", "Restoration")])
		"pdmg":
			rows.append("%s %d" % [_t("UIIT_STT_DAMAGE", "Damage"), v[0]])
		"lfst":
			rows.append("%s %d" % [_t("PARAM_LIFE_STEAL", "Life steal"), v[0]])
		"spda":
			_stat(_t("PARAM_SPD", "Shield physical defense"), -v[0], true)
			_stat(_power(true), v[1])
		"dgmp":
			rows.append("%s to MP %d%%" % [_t("UIIT_STT_DAMAGE", "Damage"), v[0]])
		"pola":
			rows.append("%s (%s %d)" % [_t("PARAM_POLA", "Preemptive attack prevention"), _t("UIIT_STT_LEVEL_LV", "Lv"), v[1]])
		"hide":
			# A hidden trap has no player movement penalty.
			if v[0] not in [1, 2]:
				return
			rows.append("%s %s %d" % [_t("PARAM_STEALTH", "Stealth") if v[0] == 1 else _t("PARAM_INVISIBLE", "Invisible"), _t("UIIT_STT_LEVEL_LV", "Lv"), v[1]])
			_stat(_t("PARAM_HSTE", "Moving speed"), -v[2], true)
		"dtt", "dttp":
			rows.append("%s %s %d" % [_t("PARAM_DETECT", "Detect"), _t("UIIT_STT_LEVEL_LV", "Lv"), v[1]])
		"dcmp":
			_stat(_t("PARAM_PSKILL_CONSUME_MP", "MP consumption"), -v[0], true)
		"rhru":
			_stat(_t("PARAM_HEAL_HP", "HP recovery") + " " + _t("UIIT_STT_EU_RECEIVE_AMOUNT", "Amount received"), v[0], true)
		"pmhp", "pmmp", "pmdg", "pmdp":
			if v[3] != 2:
				return
			if code in ["pmhp", "pmmp"]:
				var label := _t("PARAM_MAX", "Maximum") + (" HP" if code == "pmhp" else " MP")
				_stat(label, -v[1] if v[1] != 0 else -v[2], v[1] == 0)
			else:
				_stat(_defense(true) if code == "pmdp" else _damage(true), -v[1], true)
				_stat(_defense(false) if code == "pmdp" else _damage(false), -v[2], true)
		"setv":
			_passive(SkillBuffCatalog.code_of(v[0]), v[1])
		_:
			_support(code, v)

func _support(code: String, v: PackedInt64Array) -> void:
	match code:
		"alcu", "luck":
			_stat(_t("PARAM_ALCU", "Alchemy probability") if code == "alcu" else _t("PARAM_LUCK", "Luck"), v[0], true)
		"gdr":
			rows.append(_t("PARAM_GOLD_DROP_RATE", "Gold drop rate +%d%%").replace("%d", str(v[0])).replace("%%", "%"))
		"expu":
			_stat("EXP", v[0], true)
			_stat("SP", v[1], true)
		"expi":
			_stat("Pet EXP", v[1], true)
		"dcri":
			_stat(_t("PARAM_EVADE_CRITICAL", "Critical") + " " + _t("PARAM_RESIST", "Resistance"), v[0])
		"dmgr":
			rows.append("%s %d%% (%s)" % [_t("PARAM_REFLECT", "Reflect"), v[0], _distance(v[3])])
			if v[1] > 0:
				rows.append("%s %d%%" % [_damage(true), v[1]])
			if v[2] > 0:
				rows.append("%s %d%%" % [_damage(false), v[2]])
		"pw":
			rows.append("%s %d" % [_t("PARAM_HP", "HP"), v[1]])
			for mask in [4, 8]:
				if v[0] & mask:
					if v[2] > 0:
						rows.append("%s %d" % [_defense(mask == 4), v[2]])
					if v[3] > 0:
						var absorption := _t("PARAM_PR", "Phy. absorption") if mask == 4 else _t("PARAM_MR", "Mag. absorption")
						rows.append("%s %d" % [absorption, v[3]])
		"summ":
			if v[2] > 0:
				rows.append("Attack interval %s" % _seconds(v[2]))
			if v[3] > 0:
				rows.append("%s %d" % [_power(true), v[3]])
			if v[4] > 0:
				rows.append("%s %d" % [_power(false), v[4]])
		"bgra", "reat", "curt":
			var label := _t("PARAM_CURE", "Treat") if code == "curt" else _t("PARAM_RESIST", "Resistance")
			if v[0] == 63:
				label += " (" + _t("PARAM_ABNO", "Abnormal status") + ")"
			else:
				var names := PackedStringArray()
				for i in ELEMENTS.size():
					if v[0] & (1 << i):
						var state: Array = ELEMENTS[ELEMENTS.keys()[i]]
						names.append(_t("PARAM_" + state[0], state[1]))
				label += " " + ", ".join(names)
			_stat(label, v[1], code == "bgra")
		"real", "curl":
			var label := _t("PARAM_CURE", "Treat") if code == "curl" else _t("PARAM_RESIST", "Resistance")
			rows.append("%s %d%% (%s %d)" % [label, v[1], _t("UIIT_STT_LEVEL_LV", "Lv"), v[2]])
		"rcur":
			rows.append("%s %d" % [_t("UIIT_STT_CURE_ALL", "Treat status error"), v[0]])
		"lkdd":
			rows.append("%s %d%%" % [_t("UIIT_STT_EU_DISPERSION_RATIO", "Disperse rate"), v[0]])
		"lkag":
			rows.append("%s %s %d%%" % [_t("PARAM_AGGRO", "Aggro"), _t("PARAM_TRANS", "Transfer"), v[0]])
		"lkdh", "dmgt":
			if v[0] > 0:
				rows.append("%s %d%%" % [_t("PARAM_HEAL_HP", "HP recovery"), v[0]])
			if v[1] > 0:
				rows.append("%s %d%%" % [_t("PARAM_HEAL_MP", "MP recovery"), v[1]])
			if code == "lkdh" and v[2] > 0:
				rows.append("%s %d" % [_t("PARAM_MAX", "Maximum"), v[2]])
		"dtnt":
			_stat(_t("PARAM_AGGRO", "Aggro"), -v[0])
			_stat(_t("PARAM_AGGRO", "Aggro"), -v[1], true)
		"mwhh", "mwmh", "mwhs", "mwdt", "pwtt":
			var weapon := _t("PARAM_WEAPON_PA_RATIO", "Weapon physical attack") if code == "pwtt" else _t("PARAM_WEAPON_MA_RATIO", "Weapon magical attack")
			var source := _t("PARAM_AGGRO", "Aggro")
			match code:
				"mwhh":
					source = _t("PARAM_HEAL_HP", "HP recovery")
				"mwmh":
					source = _t("PARAM_HEAL_MP", "MP recovery")
				"mwhs":
					source = _t("PARAM_LIFE_STEAL", "Life steal")
			_stat("%s (%s)" % [source, weapon], -v[0] if code == "mwdt" else v[0], true)
		"hwir":
			rows.append("Berserk orb chance ×%s" % String.num(v[0] / 100.0, 2).trim_suffix(".0"))
		"chcr", "cmcr":
			rows.append("%s %s %d%%" % [_t("UIIT_STT_EU_END_BUFF", "When buff ends"), "HP" if code == "chcr" else "MP", v[0]])
		"abnb":
			rows.append("%s %s" % [_t("UIIT_STT_EU_ABNORMAL_VALID_RANGE", "Effect range"), _distance(v[0])])
		"tant", "tnt2":
			_pair(_t("PARAM_AGGRO", "Aggro"), v)
		"atca":
			var names := PackedStringArray()
			const BY_BIT := {6: "se", 7: "rt", 8: "sl", 14: "st"}
			for bit in BY_BIT:
				if v[0] & (1 << bit):
					var key: String = BY_BIT[bit]
					var state: Array = STATES[key]
					names.append(_t("PARAM_" + state[0], state[1]))
			if not names.is_empty():
				_stat("%s (%s)" % [_t("UIIT_STT_DAMAGE", "Damage"), ", ".join(names)], v[1], true)
		"cnsm":
			if v[0] == 4 and v[1] in [1, 2] and v[2] > 0:
				rows.append("%s per hit %d" % ["Arrows" if v[1] == 1 else "Bolts", v[2]])
		"msch", "mcap":
			# Round 1163 (READ c:0x960b50, its last two formats): the mask a
			# monster of up to this level makes, and the highest one it turns into.
			var limit := v[1] if code == "msch" else v[0]
			var can := _t("UIIT_STT_EU_POSSIBLE", "Possible")
			var lv := _t("PARAM_LV", "Lv")
			if limit > 0 and code == "mcap":
				rows.append("%s %s (%s %s %s %d)" % [_t("SN_ITEM_ETC_TRANS_MONSTER", "Mask"), _t("UIIT_STT_EU_MAKE", "Make"), can,
					_t("UIIT_STT_MONSTER", "Monster"), lv, limit])
			elif limit > 0:
				rows.append("%s %s %s %s %d" % [_t("PARAM_MAX", "Max"), _t("UIIT_STT_EU_TRANS", "Transform"), can, lv, limit])

## Effects granted to other skills that reference these passive variables.
func _passive(key: String, value: int) -> void:
	match key:
		"DGAT", "CBAT", "E1SA", "E2SA", "E2AA":
			_stat(_damage(true), value, true)
		"EAAT", "COAT", "FIAT", "LIAT", "DTAT", "BLAT", "MUAT", "HLAT":
			_stat(_damage(false), value, true)
		"WIMD", "BDMD", "HLMD":
			_stat(_t("PARAM_PSKILL_CONSUME_MP", "MP consumption"), -value, true)
		"DGHR", "E2AH":
			_stat(_t("PARAM_HR", "Attack rate"), value)
		"CBRA", "WIRU":
			rows.append("%s +%s" % [_t("PARAM_RU", "Shot range"), _distance(value)])
		"RPBU", "STDU":
			rows.append("%s +%s" % [_t("PARAM_DURA", "Duration"), _seconds(value)])
		"DTDR":
			_stat(_t("PARAM_DURA", "Duration"), value, true)
		"STSP":
			_stat(_t("PARAM_HSTE", "Moving speed"), value, true)
		"DGAA":
			_stat(_damage(true), value)
		"HLBP", "HLSM":
			_stat(_defense(key == "HLBP"), value)
		"HLFS", "HLMI":
			_stat(_t("PARAM_STR", "Str") if key == "HLFS" else _t("PARAM_INT", "Int"), value)
		"HLRU":
			_stat(_t("PARAM_HEAL_HP", "HP recovery"), value, true)
		"MUER", "DSER":
			rows.append("%s +%s" % [_t("PARAM_EFF_RANGE", "Range"), _distance(value)])
		"MUCR", "DSCR":
			_stat(_t("PARAM_RESIST", "Resistance"), value, true)
		"BSHP":
			_stat(_t("PARAM_LIFE_STEAL", "Life steal"), value)
		"SAAA":
			_stat(_t("UIIT_STT_EU_CRUALSPELL_ATTACK", "Cruel spell attack"), value)
		"TRAA":
			_stat(_t("UIIT_STT_EU_TRAP_DEMAGE", "Trap damage"), value)
		"RPDU":
			_stat(_t("PARAM_POISON_DAMAGE", "Poison damage"), value)
		"RPTU":
			_stat(_t("PARAM_PS", "Poisoning") + " " + _t("PARAM_POWER", "Effect"), value)
