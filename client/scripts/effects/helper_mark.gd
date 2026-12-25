extends RefCounted
class_name HelperMark

## The helper mark over a character's name: bit 2 of _CHAR.AutoInvestExp,
## toggled by action 1011 (ActionCommands.HELPER, 0x7402 [flags]) and carried
## by the spawn record and 0xB402. OURS: no level limit, kept until toggled
## off. Its look is SYSTEM_HELPERMARK's ACT_L BSR row (res\etc\helpermark.bsr
## at `*`), drawn by AuraModel as the guild war mark is.

const EFFECT := "SYSTEM_HELPERMARK"
const BIT := 2

## The mark's row, {path, bone, offset}, or {} without one.
static func row() -> Dictionary:
	for r in SkillEffects.rows_named(EFFECT, SkillAudio.ACT_L, true):
		if int(r.get("kind", 0)) == SkillEffects.KIND_BSR:
			return {"path": String(r["path"]), "bone": String(r["bone"]), "offset": r["offset"]}
	return {}
