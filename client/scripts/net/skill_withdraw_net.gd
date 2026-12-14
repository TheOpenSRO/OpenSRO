extends RefCounted
class_name SkillWithdrawNet

## The skill withdrawal's wire and its client-side rules (round 895): lowering
## or forgetting a learned skill and lowering a mastery, one potion a level.
## READ from sro_client.exe (c:) and SR_GameServer.exe (s:) unless a line says
## otherwise; docs/protocol/skill_withdraw.md has the whole reading.
##
##   C->S 0x7202 {u32 potion item id, u32 skill id, u8 target}   (c:0x820e30)
##   C->S 0x7203 {u32 potion item id, u32 mastery id, u8 target} (c:0x820f10)
##   S->C 0xB202 {u8 1, u32 id} | {u8 2, u16 code}               (c:0x880db0)
##   S->C 0xB203 {u8 1, u32 mastery, u8 level} | {u8 2, u16 code} (c:0x880e90)
##   S->C 0x3204 {}  the herbalist's window, type 2               (c:0x87fe00)
##   S->C 0x304E kind 2 {u8 2, u32 skill points, u8 show}        (the SP refund)

const OP_SKILL := 0x7202
const OP_MASTERY := 0x7203
const OP_SKILL_RESULT := 0xB202
const OP_MASTERY_RESULT := 0xB203
const OP_OPEN_WINDOW := 0x3204
const CHAR_INFO_SP := 2

## The three potions the server takes (s:0x516a5f..0x516b12).
const POTION_HERBALIST := "ITEM_QSP_ALL_POTION_1_01"
const POTION_RESTORATION := "ITEM_MALL_SKILL_RESTORATION_POTION"
const POTION_OLDWOMAN := "ITEM_QNO_RM_OLDWOMAN_2_02"

## The window's two types (IFSkillWithdrawal::FUN_007bcde0 asserts one of
## them): 2 SKILLWND_TYPE_CIRCULAR_GROWUP, the herbalist's (gold, 80 % of the
## SP back); 3 SKILLWND_TYPE_WITHDRAWAL, a bag potion's (free, all of it).
const TYPE_HERBALIST := 2
const TYPE_POTION := 3

## The refusals' messages (UIIT_MSG_WITHDRAW_SKILL_FAIL_*, shown through
## FUN_00778190(8, code, ...)), with the English textuisystem's words as the
## fallback when the archive's table is not there.
const FAIL_KEYS := {
	0x7801: ["UIIT_MSG_WITHDRAW_SKILL_FAIL_NOT_LEARN", "Cannot withdraw the skill that you have not yet learned."],
	0x7802: ["UIIT_MSG_WITHDRAW_SKILL_FAIL_INVALID_LEVEL", "Cannot withdraw the skill because your current skill level is lower than the requested skill level."],
	0x7803: ["UIIT_MSG_WITHDRAW_SKILL_FAIL_UNKNOWN", "Cannot withdraw the skill due to an unknown error."],
	0x7804: ["UIIT_MSG_WITHDRAW_SKILL_FAIL_NOT_ENOUGH_GOLD", "Cannot withdraw the skill due to insufficient gold."],
	0x7805: ["UIIT_MSG_WITHDRAW_SKILL_FAIL_NOT_ENOUGH_POTION", "Cannot withdraw the skill due to insufficient liquid of refreshment."],
	0x7806: ["UIIT_MSG_WITHDRAW_SKILL_FAIL_DEPENDANCY_LIMIT", "Cannot withdraw the skill because it is required by other skill."],
}

static func encode_request(potion_id: int, id: int, target: int) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(9)
	b.encode_u32(0, potion_id)
	b.encode_u32(4, id)
	b.encode_u8(8, target)
	return b

## 0xB202 / 0xB203: {"ok", "id", "level" (0xB203), "code"}; {} when short.
static func decode_result(op: int, data: PackedByteArray) -> Dictionary:
	if data.size() < 1:
		return {}
	if data.decode_u8(0) == 2:
		if data.size() < 3:
			return {}
		return {"ok": false, "code": data.decode_u16(1)}
	if data.decode_u8(0) != 1 or data.size() < 5:
		return {}
	var out := {"ok": true, "id": int(data.decode_u32(1)), "code": 0}
	if op == OP_MASTERY_RESULT:
		if data.size() < 6:
			return {}
		out["level"] = int(data.decode_u8(5))
	return out

## 0x304E kind 2 as [skill points, show]; empty for another kind.
static func decode_skill_points(data: PackedByteArray) -> Array:
	if data.size() < 6 or data.decode_u8(0) != CHAR_INFO_SP:
		return []
	return [int(data.decode_u32(1)), data.decode_u8(5) != 0]

## The window type a bag item opens, 0 for none (IFSlotWithHelp::FUN_00676570
## c:0x676b9e..0x676bfa): a 3/3/13 item whose TypeID4 is not 9, 0xb or 0x11,
## named one of the two bag potions, opens type 3 and nothing is sent.
static func bag_window_type(code: String, types: PackedInt32Array) -> int:
	if types.size() < 4 or types[0] != 3 or types[1] != 3 or types[2] != 13:
		return 0
	if types[3] == 9 or types[3] == 0xb or types[3] == 0x11:
		return 0
	if code.to_upper() == POTION_RESTORATION or code.to_upper() == POTION_OLDWOMAN:
		return TYPE_POTION
	return 0

## A refusal's line: the code's message in the archive's words, the English
## fallback without it, "" for a code the client has no message for.
static func fail_line(code: int, table) -> String:
	if not FAIL_KEYS.has(code):
		return ""
	var pair: Array = FAIL_KEYS[code]
	if table != null and table.has(pair[0]):
		var t := String(table.get_text(pair[0])).strip_edges()
		if t != "" and t != pair[0]:
			return t
	return String(pair[1])

# --- the removal box's arithmetic (CIFSkillRemovalBox, c:0x7073c0 / c:0x706fb0)

## The most levels the box lets the player pick: min(the dependency limit,
## the potions held) (c:0x7073c0: `+0x7cd = min(param_3, count)`), never below 0.
static func n_max(dependency_limit: int, potions: int) -> int:
	return maxi(0, mini(dependency_limit, potions))

## A skill's dependency limit (c:0x9c0e30): its level less the highest level
## another learned skill needs of its group (0 when none needs it). `needs`
## holds those levels.
static func skill_limit(cur_level: int, needs: Array) -> int:
	var top := 0
	for n in needs:
		top = maxi(top, int(n))
	return maxi(0, cur_level - top)

## A mastery's (c:0x9c14d0): its level less the highest mastery level a
## learned skill of it needs.
static func mastery_limit(cur_level: int, needs: Array) -> int:
	return skill_limit(cur_level, needs)

## The SP the box shows for n levels: the sum of the removed levels' costs,
## then for type 2 `SP - SP*20/100` (c:0x706fb0). `costs` is the removed
## levels' costs, top first; only the first n are summed.
static func sp_shown(costs: Array, n: int, type: int) -> int:
	var sp := 0
	for i in range(mini(n, costs.size())):
		sp += int(costs[i])
	if type == TYPE_HERBALIST:
		sp -= (sp * 20) / 100
	return sp

## One link's gold (s:0x410c80, the box mirrors it at c:0x706fb0 with the same
## .rdata 0.8 / 80 / 10 / 1 / 0.5): trunc((m/10 + 1) * (goldMin/0.8*80) + 0.5).
static func link_gold(gold_min: int, m: int) -> int:
	if gold_min <= 0:
		return 0
	return int(floor((float(m) / 10.0 + 1.0) * (float(gold_min) / 0.8 * 80.0) + 0.5))

## The gold for n levels: one link_gold per removed level with that level's
## m (`ms`, top first: a skill's required mastery level per link; a mastery's
## level L for each step L = cur-1 down).
static func gold_needed(gold_min: int, ms: Array, n: int) -> int:
	var g := 0
	for i in range(mini(n, ms.size())):
		g += link_gold(gold_min, int(ms[i]))
	return g
