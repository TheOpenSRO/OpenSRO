class_name HuntingPoints
extends RefCounted
## The players this Rogue's Hunting Point marks (round 1153): where the server
## last told each to be (server session/huntingpoint.go), for the red arrow
## the client draws of them on the minimap and the world map.
##
## READ (c:0x662696.., c:0x61be40): `wmap_sign_huntingpoint.ddj`, 16x16 (+-8),
## at the player's body when it is in view, else at the place last told;
## turned by -heading of the last told angle, its texture transposed as the
## party's. On the minimap it stays on the rim (47 pixels) when it is farther.

const OP := 0x014A
const SIGN_DDJ := "interface\\worldmap\\wmap_sign_huntingpoint.ddj"
const SIGN_SIZE := Vector2(16, 16)

class Mark:
	var id := 0
	var region := 0
	var pos := Vector3.ZERO ## the region's own x, z
	var turn := 0.0 ## the sign's rotation
	var name := ""

var marks := {} # character id -> Mark

## {u8 on, i64 id, [u16 region, f32 x, y, z, u16 angle, u8 length, name]}
func on_packet(data: PackedByteArray) -> void:
	if data.size() < 9:
		return
	var id := data.decode_s64(1)
	if data[0] == 0:
		marks.erase(id)
		return
	if data.size() < 26:
		return
	var m := Mark.new()
	m.id = id
	m.region = data.decode_u16(9)
	m.pos = Vector3(data.decode_float(11), data.decode_float(15), data.decode_float(19))
	m.turn = turn_of(data.decode_u16(23))
	m.name = data.slice(26, 26 + data[25]).get_string_from_utf8()
	marks[id] = m

## The sign's rotation for a wire angle: the quad by -(angle + pi / 2)
## (0x9c40b0 adds the quarter turn), and its transposed texture's own turn.
static func turn_of(angle: int) -> float:
	return -(float(angle) / 65535.0 * TAU + PI / 2.0) + PartyMapMarks.TRANSPOSE_TURN
