extends RefCounted
class_name SiegeStructNet

## A fortress's structures in the ordinary spawn messages (round 1058;
## docs/protocol/siege.md, "The battle"): the heart, towers, gates, positions,
## headquarters and barricades, TypeID 1/2/5. READ c:0x534220, the client's
## CICATStruct: after the RefObjID the health, the structure's id (its event
## zone's, which names the model) and its state, then an NPC's record from the
## unique id on, and a headquarters' guild.

const HEADQUARTERS := 5
const STATE_BROKEN := 1

class Record:
	## The body: ref id, uid, place, angle.
	var npc: NpcSpawnNet.Record
	var hp: int
	var struct_id: int
	var state: int
	var guild_id: int
	var guild_name := ""

	func broken() -> bool:
		return state & STATE_BROKEN != 0

## One record from r; kind is the RefObjID's TypeID4. null with r.error set on
## a bad one.
static func read_record(r: NpcSpawnNet.Reader, kind: int) -> Record:
	var rec := Record.new()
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
