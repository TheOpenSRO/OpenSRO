extends RefCounted
class_name FlagwarNet

## Round 1041: Capture the Flag on the wire (docs/protocol/capture_the_flag.md):
## the request 0x74B2, which has no body, and the news 0x34B1, as the client
## reads them (READ c:0x703767, c:0x4f8890). The server's twin is
## internal/ctf/wire.go; both are tested on the same bytes.

const OP_REQUEST := 0x74B2
const OP_NEWS := 0x34B1

## Event So-Ok's byte in the select reply (c:0x6f8560).
const MENU_JOIN := 1
const MENU_CANCEL := 2
const MIN_LEVEL := 20
const LENGTH_MS := 1200000
const TEAM_NONE := 0xFF

const SOON_10 := 0x02
const START := 0x04
const CLOSED := 0x05
const BEGIN := 0x08
const ENDED := 0x09
const WORKING := 0x0A
const SOON_5 := 0x0D
const SOON_1 := 0x0E
const PERSONAL := 0xFF

const SUB_DONE := 0x00
const SUB_FLAG_OURS := 0x09
const SUB_KEY := 0x0B
const SUB_REVIVE := 0x0C
const SUB_CLOCK := 0x0E
const SUB_PLANTED := 0x10
## OURS: the player's own team, in the battle arena too, and whether the map
## has this event's two doors.
const SUB_TEAM := 0xF0

## The news that is one line of text for everybody.
static var NEWS_KEYS := {
	SOON_10: "UIIT_MSG_FLAGWAR_STANDBY_10",
	SOON_5: "UIIT_MSG_FLAGWAR_STANDBY_5",
	SOON_1: "UIIT_MSG_FLAGWAR_STANDBY_1",
	START: "UIIT_MSG_FLAGWAR_GAME_START",
	BEGIN: "UIIT_MSG_FLAGWAR_GAME_START_MISSION",
	ENDED: "UIIT_MSG_FLAGWAR_GAME_END",
}
## And the personal lines.
static var LINE_KEYS := {
	0x04: "UIIT_MSG_FLAGWAR_GAME_START_NOT_ENTER",
	0x05: "UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR",
	0x06: "UIIT_MSG_FLAGWAR_GAME_CANCEL",
	0x08: "UIIT_MSG_FLAGWAR_FLAGZONE_CANNOT_ENTER",
	0x0A: "UIIT_MSG_FLAGWAR_PICKUP_FLAG_OTHERTEAM",
	0x0F: "UIIT_MSG_FLAGWAR_FLAG_DROP",
	0x11: "UIIT_MSG_FLAGWAR_GAME_WIN",
	0x12: "UIIT_MSG_FLAGWAR_PLAYER_FLAG_PICKUP",
	0x13: "UIIT_MSG_FLAGWAR_PLAYER_FLAG_PICKUP",
	0x14: "UIIT_MSG_FLAGWAR_GAME_ENTERD_ERORR",
	0x15: "UIIT_MSG_FLAGWAR_GAME_ENTERD_ERORR",
	0x16: "UIIT_MSG_FLAGWAR_GAME_LOSE",
	0x17: "UIIT_MSG_FLAGWAR_GAME_DRAW",
}

## A news as {"what", "sub", ...}; {} when it is short or unknown.
static func decode(d: PackedByteArray) -> Dictionary:
	if d.is_empty():
		return {}
	var what := int(d[0])
	match what:
		SOON_10, SOON_5, SOON_1, START, CLOSED, ENDED:
			return {"what": what}
		BEGIN:
			return {"what": what, "world": d.decode_u16(1)} if d.size() >= 3 else {}
		WORKING:
			return {"what": what, "uid": d.decode_u32(1)} if d.size() >= 5 else {}
		PERSONAL:
			return _personal(d) if d.size() >= 2 else {}
	return {}

static func _personal(d: PackedByteArray) -> Dictionary:
	var sub := int(d[1])
	var out := {"what": PERSONAL, "sub": sub}
	var at := 2
	match sub:
		SUB_DONE, SUB_REVIVE:
			return out
		SUB_CLOCK:
			if d.size() < 6:
				return {}
			out["played"] = d.decode_u32(2)
			return out
		SUB_TEAM:
			if d.size() < 4:
				return {}
			out["team"] = int(d[2])
			out["doors"] = d[3] != 0
			return out
		SUB_FLAG_OURS:
			pass
		SUB_KEY:
			if d.size() < 7:
				return {}
			out["door"] = d.decode_u32(2)
			out["team"] = int(d[6])
			at = 7
		SUB_PLANTED:
			if d.size() < 3:
				return {}
			out["team"] = int(d[2])
			at = 3
		_:
			return out if LINE_KEYS.has(sub) else {}
	if d.size() < at + 2 or d.size() < at + 2 + d.decode_u16(at):
		return {}
	out["name"] = d.slice(at + 2, at + 2 + d.decode_u16(at)).get_string_from_utf8()
	return out

## Whether another player is an opponent by the team bytes alone (READ
## c:0x9de780, its first rule): with a team of one's own, everyone of another.
static func opposed(own: int, theirs: int) -> bool:
	return own != TEAM_NONE and own != theirs
