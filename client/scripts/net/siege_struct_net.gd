extends RefCounted
class_name SiegeStructNet

## A fortress's structures in the ordinary spawn messages (round 1058;
## docs/protocol/siege.md, "The battle"): the heart, towers, gates, positions,
## headquarters and barricades, TypeID 1/2/5. READ c:0x534220, the client's
## CICATStruct: after the RefObjID the health, the structure's id (its event
## zone's, which names the model) and its state, then an NPC's record from the
## unique id on, and a headquarters' guild.

const HEADQUARTERS := 5
const BARRICADE := 6
## A guild's flag, TypeID 1/2/4/2: its record is a common NPC's (OURS: the guild
## and the health after it).
const FLAG := 7
const STATE_BROKEN := 1
## A gate that stands open.
const STATE_OPEN := 2

class Record:
	## The body: ref id, uid, place, angle.
	var npc: NpcSpawnNet.Record
	var hp: int
	var struct_id: int
	var state: int
	var guild_id: int
	var guild_name := ""
	## The look it has, StructureWear.stage; -1 before the first.
	var worn := Vector2i(-1, -1)

	func broken() -> bool:
		return state & STATE_BROKEN != 0

## A structure's TypeID4 by its characterdata code, 0 for another object: the
## 1/2/5 rows by name; in the game's data all of them and nothing else.
static func kind_of_code(code: String) -> int:
	if not code.begins_with("STRUCTURE_"):
		return 0
	var n := code.substr(10)
	for p in ["SMALL_", "BIG_"]:
		n = n.trim_prefix(p)
	if n.begins_with("FORT_STONE_"):
		return 1
	for p in ["GUARD_TOWER_", "LIGHTNING_TOWER_", "BLAZE_TOWER_", "FREEZING_TOWER_", "DARK_TOWER_"]:
		if n.begins_with(p):
			return 2
	# The gates' names go on with a fortress's two letters; a pulley's do not.
	if n.begins_with("GATE_") and n.length() > 8 and n[7] == "_":
		return 3
	if n.begins_with("DEFENSIVE_POSITION_"):
		return 4
	if n.begins_with("HEADQUARTERS_"):
		return HEADQUARTERS
	if n.ends_with("_FLAG") or n.ends_with("_FLAG_UP"):
		return FLAG
	return BARRICADE if n.begins_with("BARRICADE_") else 0

## One record from r; kind is the RefObjID's TypeID4. null with r.error set on
## a bad one.
static func read_record(r: NpcSpawnNet.Reader, kind: int) -> Record:
	var rec := Record.new()
	if kind == FLAG:
		rec.npc = NpcSpawnNet.read_record(r)
		rec.guild_id = r.u32()
		rec.guild_name = r.bytes(r.u16()).get_string_from_utf8()
		rec.hp = r.u32()
		return rec if rec.npc != null and r.error == "" else null
	var ref_id := r.bytes(4)
	rec.hp = r.u32()
	rec.struct_id = r.u32()
	rec.state = r.u16()
	if r.error != "":
		return null
	var body := NpcSpawnNet.Reader.new(ref_id + r.data.slice(r.pos))
	rec.npc = NpcSpawnNet.read_record(body)
	if rec.npc == null:
		r.error = body.error
		return null
	r.pos += body.pos - 4
	if kind == HEADQUARTERS:
		rec.guild_id = r.u32()
		if rec.guild_id != 0:
			rec.guild_name = r.bytes(r.u16()).get_string_from_ascii()
	return rec if r.error == "" else null
