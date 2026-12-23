extends RefCounted
class_name ArenaNet

## Round 1040: the battle arena on the wire (docs/protocol/battle_arena.md):
## the request 0x74D3 and the news 0x34D2, as the client writes and reads them
## (READ c:0x584830, c:0x7020c0 item 0x3a, c:0x89f860, c:0x89c940). The server's
## twin is internal/arena/wire.go; both are tested on the same bytes.

const OP_REQUEST := 0x74D3
const OP_NEWS := 0x34D2

const KIND_RANDOM := 0
const KIND_PARTY := 1
const KIND_GUILD := 2
const KIND_JOB := 3
const GOAL_OCCUPY := 0
const GOAL_SCORE := 1
const GOAL_FLAG := 2

const ACTION_JOIN := 1
const ACTION_CANCEL := 2
## The most guild members a request names (c:0x580dd0's "%d / 16").
const MAX_GUESTS := 16
## Sign-up starts at this level (c:0x7036f7).
const MIN_LEVEL := 20

const TEAM_RED := 0
const TEAM_BLUE := 1

const SIGN_UP := 0x02
const CLOSED := 0x03
const START := 0x04
const ENDED := 0x05
const BEGIN := 0x08
const RESULT := 0x09
const GOING_ON := 0x0B
const GOING_ON_2 := 0x0C
const FIVE_MINUTES := 0x0D
const ONE_MINUTE := 0x0E
const REMINDER := 0x0F
const PERSONAL := 0xFF

const SUB_DONE := 0x00
const SUB_POINTS := 0x40
const SUB_BOARD := 0x41
const SUB_FLAG_OURS := 0x80
const SUB_FLAG_THEIRS := 0x81
const SUB_PLACING := 0x82
const SUB_DROPPED := 0x83
const SUB_INSTALLED := 0x84
const SUB_BEING_TAKEN := 0x85
const SUB_BEING_SET := 0x86
const SUB_SAFE_ZONE := 0x87
const SUB_FLAG_SCORE := 0x88
const SUB_HAS_FLAG := 0x89
const SUB_CLOCK := 0xF0
const SUB_REVIVE := 0xF1
const SUB_BAG_FULL := 0xF2

## The manager's menu word (c:0x6f87b0): bit 15 "on a list", the low nibble the
## kind on offer (4 none), the bits above it the goals.
const MENU_SIGNED_UP := 0x8000
const MENU_KIND := 0x0F
const MENU_GOALS := 0xF0

static var KIND_KEYS := ["UIIT_STT_ARENA_RANDOMMATCH", "UIIT_STT_ARENA_PARTY", "UIIT_STT_ARENA_GUILD", "UIIT_STT_ARENA_JOB"]
static var GOAL_KEYS := ["UIIT_STT_ARENA_RANDOM", "UIIT_STT_ARENA_SCORE", "UIIT_STT_ARENA_FLAG"]
static var TEAM_KEYS := ["UIIT_MGS_ARENA_FLAGWAR_RED", "UIIT_MGS_ARENA_FLAGWAR_BLUE"]

## A personal message that is one line of text and nothing else, by its sub
## (c:0x89c940). 0x0e and 0x0f have no case in the original's client, which
## holds both texts and names neither (OURS: shown).
static var LINE_KEYS := {
	0x02: "UIIT_MGS_ARENA_ALREADY_JOIN_ERR",
	0x03: "UIIT_MGS_ARENA_UNKNOWN_USER",
	0x04: "UIIT_MGS_ARENA_CANT_PARTICIPATE_RIGHT_NOW",
	0x05: "UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR",
	0x06: "UIIT_MSG_FLAGWAR_GAME_CANCEL",
	0x08: "UIIT_MGS_ARENA_ENTRANCE_FAIL",
	0x09: "UIIT_MSG_ARENA_GAME_ENTERD_ERORR",
	0x0B: "UIIT_MGS_ARENA_CANT_PARTICIPATE_ENTRANCE_CONDITION_PARTY",
	0x0C: "UIIT_MGS_ARENA_CANT_PARTICIPATE_ENTRANCE_CONDITION_GUILD",
	0x0D: "UIIT_MGS_ARENA_CANT_PARTICIPATE_ENTRANCE_CONDITION",
	0x0E: "UIIT_MSG_ARENA_PARTY_MAX_COUNT_WARNING",
	0x0F: "UIIT_MSG_ARENA_GUILD_MAX_COUNT_WARNING",
	SUB_FLAG_THEIRS: "UIIT_MSG_FLAGWAR_PICKUP_FLAG_OTHERTEAM",
	SUB_DROPPED: "UIIT_MSG_FLAGWAR_FLAG_DROP",
	SUB_BEING_TAKEN: "UIIT_MSG_FLAGWAR_PLAYER_FLAG_PICKUP",
	SUB_BEING_SET: "UIIT_MGS_ARENA_FLAGWAR_PLAYER_PUTDOWN_FLAG",
	SUB_SAFE_ZONE: "UIIT_MGS_ARENA_FLAGWAR_ERR_CANT_PICKING_FLAG_IN_SAFEZONE",
	SUB_HAS_FLAG: "UIIT_MGS_ARENA_ERR_FLAG_PICKUP",
	SUB_BAG_FULL: "UIIT_MSG_ARENA_REWARD_MESSAGE_ERR",
}

static func goal_bit(goal: int) -> int:
	return 0x10 << goal

static func kind_key(kind: int) -> String:
	return String(KIND_KEYS[kind]) if kind >= 0 and kind < KIND_KEYS.size() else ""

static func goal_key(goal: int) -> String:
	return String(GOAL_KEYS[goal]) if goal >= 0 and goal < GOAL_KEYS.size() else ""

## The sign-up: {u8 1, u8 kind, u8 goal} and a guild's members (u32 each).
static func encode_join(kind: int, goal: int, guests: PackedInt64Array = PackedInt64Array()) -> PackedByteArray:
	var b := PackedByteArray([ACTION_JOIN, kind & 0xff, goal & 0xff])
	if kind == KIND_GUILD:
		for i in mini(guests.size(), MAX_GUESTS):
			var at := b.size()
			b.resize(at + 4)
			b.encode_u32(at, guests[i] & 0xffffffff)
	return b

## Taking the name back: {u8 2} alone.
static func encode_cancel() -> PackedByteArray:
	return PackedByteArray([ACTION_CANCEL])

## A bounds-checked cursor over one message.
class Reader:
	var data: PackedByteArray
	var at := 0
	var ok := true

	func _init(d: PackedByteArray) -> void:
		data = d

	func _take(n: int) -> int:
		if not ok or at + n > data.size():
			ok = false
			return -1
		at += n
		return at - n

	func u8() -> int:
		var p := _take(1)
		return data[p] if p >= 0 else 0

	func u16() -> int:
		var p := _take(2)
		return data.decode_u16(p) if p >= 0 else 0

	func u32() -> int:
		var p := _take(4)
		return data.decode_u32(p) if p >= 0 else 0

	func text() -> String:
		var n := u16()
		var p := _take(n)
		return data.slice(p, p + n).get_string_from_utf8() if p >= 0 else ""

## One news message, {} when it is short or not known.
static func decode(data: PackedByteArray) -> Dictionary:
	var r := Reader.new(data)
	var what := r.u8()
	var out := {"what": what}
	match what:
		SIGN_UP, CLOSED, GOING_ON, GOING_ON_2, FIVE_MINUTES, ONE_MINUTE, REMINDER:
			out["kind"] = r.u8()
			out["goals"] = r.u16()
		START:
			out["kind"] = r.u8()
			out["goal"] = r.u8()
		ENDED:
			out["kind"] = r.u8()
		BEGIN:
			out["left"] = r.u32()
		RESULT:
			out["kind"] = r.u8()
			out["outcome"] = r.u8()
			out["coins"] = r.u8()
			out["skill_exp"] = r.u32()
		PERSONAL:
			_decode_personal(r, out)
		_:
			return {}
	return out if r.ok else {}

static func _decode_personal(r: Reader, out: Dictionary) -> void:
	var sub := r.u8()
	out["sub"] = sub
	match sub:
		SUB_DONE:
			out["action"] = r.u8()
			out["kind"] = r.u8()
		SUB_POINTS:
			out["points"] = r.u32()
		SUB_BOARD:
			out["scores"] = [r.u32(), r.u32()]
			var rows := []
			for i in r.u8():
				var row := {"team": r.u8(), "name": r.text(), "points": r.u32()}
				if not r.ok:
					return
				rows.append(row)
			out["rows"] = rows
		SUB_FLAG_OURS:
			out["name"] = r.text()
		SUB_INSTALLED:
			out["team"] = r.u8()
			out["name"] = r.text()
		SUB_FLAG_SCORE:
			out["scores"] = [r.u32(), r.u32()]
		SUB_CLOCK:
			out["total"] = r.u32()
			out["elapsed"] = r.u32()
			out["kind"] = r.u8()
			out["goal"] = r.u8()

## `format` with each %s / %d replaced in turn (a table's text may hold a bare
## per cent sign, which String's own % would trip on).
static func fill(format: String, values: Array) -> String:
	var out := ""
	var rest := format
	for v in values:
		var s := rest.find("%s")
		var d := rest.find("%d")
		var at := s if d < 0 else d if s < 0 else mini(s, d)
		if at < 0:
			break
		out += rest.left(at) + str(v)
		rest = rest.substr(at + 2)
	return out + rest
