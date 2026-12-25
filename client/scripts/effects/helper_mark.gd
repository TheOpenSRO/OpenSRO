extends RefCounted
class_name HelperMark

## The helper mark over a character's name: bit 2 of _CHAR.AutoInvestExp,
## toggled by action 1011 (ActionCommands.HELPER, 0x7402 [flags]) and carried
## by the spawn record and 0xB402. READ: no level limit; both bits are kept
## in the one saved byte. It shares one decoration slot with the cape and war
## marks (READ c:0x9ddb00): the cape's (bit 8) first, then the guild war mark
## (bit 4), then the helper mark (bit 2). Its look is SYSTEM_HELPERMARK's
## ACT_L BSR row (res\etc\helpermark.bsr at `*`), drawn by AuraModel.

const EFFECT := "SYSTEM_HELPERMARK"
const BIT := 2

## Whether the helper mark is the one shown: no cape (or cape change) and no
## war mark takes the slot first.
static func shown(helper_on: bool, caped: bool, cape_changing: bool, war_on: bool) -> bool:
	return helper_on and not caped and not cape_changing and not war_on

## The mark's row, {path, bone, offset}, or {} without one.
static func row() -> Dictionary:
	for r in SkillEffects.rows_named(EFFECT, SkillAudio.ACT_L, true):
		if int(r.get("kind", 0)) == SkillEffects.KIND_BSR:
			return {"path": String(r["path"]), "bone": String(r["bone"]), "offset": r["offset"]}
	return {}
