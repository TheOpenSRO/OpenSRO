extends RefCounted
class_name SceneCast

## Round 1034: who a scene's bystanders are (READ, docs/protocol/scenes.md):
## S_ObjectCreateIndex's body by number (c:0x521810) and the item codes of
## S_ObjectEquipSetIndex (c:0x5290d0). The words and the degree by level are
## the ones the NPC thieves dress by (JobMobDress).

const BODIES := {
	"CH_MAN": ["ADVENTURER", "BOGY", "FIGHTER", "MERCHANT", "MONK", "MONKEY", "NECROMANCER", "NOBLEBOY",
		"PERFORMER", "PRIEST", "SCHOLAR", "TATTOO", "WARRIOR"],
	"CH_WOMAN": ["ADVENTURER", "ASSASSIN", "BOGY", "FIGHTER", "FOX", "KANGSI", "KISAENG", "MERCHANT",
		"NECROMENCERB", "NECROMENCERW", "NOBLEGIRL", "SCHOLAR", "WARRIOR"],
	"EU_MAN": ["ADVENTURER", "ANGEL", "BARBARIAN", "DEVIL", "EXORCIST", "GLADIATOR", "KNIGHT", "MERCHANT",
		"NECROMENCER", "NOBLE", "PRIEST", "WARRIOR", "WEREWOLF"],
	"EU_WOMAN": ["ADVENTURER", "AMAZONESS", "ANGEL", "CRUSADER", "DEVIL", "GLADIATOR", "KNIGHT", "MERCHANT",
		"NOBLE", "ORACLE", "SUCCUBUS", "SUMMONER", "WITCH"],
}

## The body of a number, the first one's past the table's end.
static func body_code(index: int) -> String:
	var at := index if index >= 0 and index < 52 else 0
	for kind in BODIES:
		if at < 13:
			return "CHAR_%s_%s" % [kind, BODIES[kind][at]]
		at -= 13
	return ""

## The codes to wear in order: the weapon, its shield, the six pieces. `body`
## is a CHAR_ code; `rand` draws for a weapon of the other race (() -> int);
## `ha` puts a hat's place on the first piece.
static func outfit(body: String, level: int, armour: int, weapon: int, rare: bool, ha: bool, rand: Callable) -> PackedStringArray:
	var out := PackedStringArray()
	var race := "EU" if body.contains("_EU_") else "CH"
	var sex := "W" if body.contains("_WOMAN_") else "M"
	var tail := "_RARE" if rare else ""
	var deg := JobMobDress.degree(level)
	var kind := weapon
	if race == "CH" and (kind < 2 or kind > 6):
		kind = posmod(int(rand.call()), 5) + 2
	elif race == "EU" and (kind < 7 or kind > 15):
		kind = posmod(int(rand.call()), 9) + 7
	out.append("ITEM_%s_%s_%02d_A%s" % [race, JobMobDress.WEAPON_WORDS[kind], deg, tail])
	if JobMobDress.has_shield(kind):
		out.append("ITEM_%s_SHIELD_%02d_A%s" % [race, deg, tail])
	var cloth: String = JobMobDress.ARMOUR_WORDS[armour if armour >= 1 and armour <= 3 else 1]
	for i in JobMobDress.PIECES.size():
		var piece: String = "HA" if i == 0 and ha else String(JobMobDress.PIECES[i])
		out.append("ITEM_%s_%s_%s_%02d_%s_A%s" % [race, sex, cloth, deg, piece, tail])
	return out
