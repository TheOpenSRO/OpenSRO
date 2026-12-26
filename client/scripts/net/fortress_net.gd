extends RefCounted
class_name FortressNet

## Round 1055: the fortresses' news and what the fortress manager answers
## (docs/protocol/siege.md, "The fortresses in peace"; the server's twin is
## server/internal/siege/wire.go). READ from c:0x895bb0 and c:0x878b40 but for
## INFO_RATES.

const OP_COMMAND := 0x705e
const OP_REPLY := 0xb05e
const OP_INFO := 0x385f
## The action window's return to the fortress (READ c:0x822970, c:0x88e1c0):
## {u32 fortress}; only a refusal comes back, {2, u16 code}.
const OP_RETURN := 0x705d
const OP_RETURN_REPLY := 0xb05d

## A command's first bytes are {u32 npc, u8 command, u32 fortress}.
const CMD_TAX_INFO := 0
const CMD_SET_TAX_RATIO := 1
const CMD_TAX_COLLECT := 2
const CMD_NPC_INFO := 3
const CMD_HIRE_NPC := 4
const CMD_TIMETABLE := 5
const CMD_REQUEST_INFO := 6
const CMD_REQUEST := 7
const CMD_UNREQUEST := 8
## The battle aide's (docs/protocol/siege.md, "Repair and upgrade").
const CMD_UPGRADE := 0x0b
const CMD_REPAIR := 0x0c
const CMD_UPGRADES := 0x18
## A gate's pulley: {u16 state}, 0 shut, STATE_OPEN open.
const CMD_OPERATE := 0x15
const STATE_OPEN := 2
## The blacksmith's; the trainer's are CMD_TRAINER further ("The blacksmith").
const CMD_FORGE_INFO := 0x0d
const CMD_FORGE_ORDER := 0x0e
const CMD_FORGE_CANCEL := 0x0f
const CMD_FORGE_COLLECT := 0x10
const CMD_TRAINER := 4
const CMD_NOTICE_READ := 0x19
const CMD_NOTICE_WRITE := 0x1a
## The manager's blessings, {u32 blessing}, and the fortress's cave ("Blessings",
## "The Cave of Discipline").
const CMD_BLESS := 0x1c
## Sends a guard away / takes a barricade down; they name it where the others
## name the NPC.
const CMD_DISMISS := 0x16
const CMD_TAKE_DOWN := 0x17
const CMD_CAVE_INFO := 0x1d
const CMD_CAVE_OPEN := 0x1e
const CMD_CAVE_ENTER := 0x1f
const CMD_CAVE_LEAVE := 0x20
## The interaction id of a fortress's manager.
const ID_MANAGER := 0x17
const ID_BATTLE_AIDE := 0x19
const ID_SMITH := 0x1a
const ID_TRAINER := 0x1b
const ID_PULLEY := 0x1f
const ID_CAVE_EXIT := 0x28
## The guild positions that order from the two (READ s:0x63276c, s:0x632b5c).
const PRODUCER := 8
const TRAINER_ADMIN := 0x10
## The fortress official's, who takes the sign-ups, and the fortresses each one
## serves (READ, siegefortress.txt).
const ID_OFFICIAL := 0x18
static var OFFICIALS := {"NPC_CH_FORTRESS_OFFICIAL": [1, 6], "NPC_KT_FORTRESS_OFFICIAL": [3]}
## `periods`' bits.
const PERIOD_WAR := 1
const PERIOD_REQUEST := 2
## What each fortress taxes (READ, siegefortress.txt): bits smith, armour,
## grocery, potion, gate, specialty, ferry.
static var TAXED := {1: 63, 3: 63, 6: 96}

const INFO_LIST := 0
const INFO_WAR_START := 2
const INFO_WAR_END := 6
const INFO_TAX_RATIO := 7
const INFO_TAKEN := 8
const INFO_DEFENDERS := 0x10
const INFO_UNSEALED := 0x0a
const INFO_REWARDED := 0x13
const INFO_REWARD_LOST := 0x14
const INFO_CAVE_OPENED := 0x15
const INFO_CAVE_CLOSED := 0x16
## The war's notices -> {start, minutes} (READ c:0x895bb0).
static var NOTICES := {1: [true, 30], 3: [false, 30], 4: [false, 20], 5: [false, 10], 9: [false, 1]}
const INFO_STRUCT := 0x0b
const INFO_REQUEST_ADDED := 0x0c
const INFO_RANK := 0x0e
const INFO_RECORD := 0x11
const INFO_STRUCTS := 0x0f
const INFO_REQUEST_REMOVED := 0x0d
const INFO_REQUEST_START := 0x33
const INFO_REQUEST_END := 0x34
const INFO_NPC_HIRED := 0x12
const INFO_NOTICE := 0x1a
## OURS: the rates this player pays, {u8 n, n x {u32 fortress, s16}}. The
## original's gates are talked to through the server; this client places its own.
const INFO_RATES := 0x80
const INFO_GROUNDS := 0x81
## Whose guild's the called guards are (round 1064).
const INFO_GUARDS := 0x82

## A fortress's state changed.
signal changed
## The war or the sign-up began or ended, one of the INFO_* kinds.
signal period_changed(kind: int)
## Minutes to the war's start, or to its end.
signal notice(start: bool, minutes: int)
## The list came, with the war's waits.
signal listed
## A guild took a fortress during the war.
signal defenders_changed
signal taken(fortress: int, guild: String)
## Every guard tower of a fortress is down.
signal unsealed(fortress: int)
## The war paid its holder; false: the master's bag was full.
signal rewarded(ok: bool)
## The guild's cave was opened, or is gone.
signal cave_changed(open: bool)
## A structure's new state (SiegeStructNet.STATE_BROKEN).
signal struct_state(uid: int, state: int)
## A command post was broken; its guild.
signal camp_fallen(uid: int, guild: String)
## A fortress's structures, for the battle aide's map: [{id, ref, hp, state}].
signal structs_listed(fortress: int, list: Array)
## A battle rank earned: by `name`, "" for this player.
signal ranked(name: String, rank: int)
## This player's record in the war changed.
signal recorded
## The return to the fortress was refused.
signal return_refused(code: int)
## An answer to a command: its refusal code, 0 for done, and what it holds.
signal answered(cmd: int, code: int, values: Dictionary)

## Fortress id -> {guild, guild_id, master, notice, union_id}.
var rows := {}
## Fortress id -> percent, what this player pays there.
var rates := {}
var periods := 0
var _return_at := 0

func set_return_wait(seconds: int) -> void:
	_return_at = Time.get_ticks_msec() + seconds * 1000

## Seconds until the next return to the fortress.
func return_wait() -> int:
	return maxi(0, ceili((_return_at - Time.get_ticks_msec()) / 1000.0))

func handle_return(data: PackedByteArray) -> bool:
	if data.size() >= 3 and data[0] == 2:
		return_refused.emit(data.decode_u16(1))
	return true
## The guilds that defend since the last capture (0x385f kind 0x10): id -> true.
var defenders := {}
## This player's kills and deaths in the running war.
var kills := 0
var deaths := 0
## Region id -> the fortress whose ground it is (OURS, INFO_GROUNDS).
var grounds := {}
## A called guard's monster id -> [its guild's id, its name] (OURS, INFO_GUARDS).
var guards := {}
## This player's guild's fortress, 0 for none, and the NPCs it hired.
var own := 0
## The fortress whose war this player's guild has a part in, 0 for none (OURS).
var part := 0
## Fortress id -> [seconds until its attackers may enter, until its heart can be
## struck], as the list came (READ c:0x895d52, c:0x895d9e).
var waits := {}
var hired := 0
## This player's guild's sign-up, {fortress, union}, empty for none.
var request := {}

## How another guild stands to this player's own on a fighting fortress's ground
## (READ c:0x998280: every guild but one's own and its union's is an enemy, two
## attacking ones too).
enum Relation { NONE, FRIEND, FOE }

static func relation(fighting: bool, own_guild: String, their_guild: String, allied: bool) -> Relation:
	if not fighting or own_guild == "" or their_guild == "":
		return Relation.NONE
	return Relation.FRIEND if own_guild == their_guild or allied else Relation.FOE

## Which set a commander's mark is of (READ c:0x998280, 0x9dee5d): white for the
## own side, red between a defender and an attacker, blue between attackers.
enum Mark { NONE = -1, OWN, RIVAL, OPPOSED }
static func mark_side(own_id: int, their_id: int, allied: bool, defending: Dictionary) -> Mark:
	if own_id == 0 or their_id == 0:
		return Mark.NONE
	if defending.has(own_id) != defending.has(their_id):
		return Mark.OPPOSED
	return Mark.OWN if defending.has(own_id) or own_id == their_id or allied else Mark.RIVAL

class Cursor:
	var data: PackedByteArray
	var at := 0
	var ok := true
	func _init(d: PackedByteArray) -> void:
		data = d
	func has(n: int) -> bool:
		ok = ok and at + n <= data.size()
		return ok
	func u8() -> int:
		if not has(1):
			return 0
		at += 1
		return data[at - 1]
	func u16() -> int:
		if not has(2):
			return 0
		at += 2
		return data.decode_u16(at - 2)
	func s16() -> int:
		if not has(2):
			return 0
		at += 2
		return data.decode_s16(at - 2)
	func bytes(n: int) -> Array:
		if not has(n):
			return []
		at += n
		return Array(data.slice(at - n, at))
	func u32() -> int:
		if not has(4):
			return 0
		at += 4
		return data.decode_u32(at - 4)
	func text() -> String:
		var n := u16()
		if not has(n):
			return ""
		at += n
		return data.slice(at - n, at).get_string_from_utf8()

func _row(c: Cursor) -> Dictionary:
	var row := {"guild": c.text(), "guild_id": c.u32(), "master": c.text(), "notice": c.text()}
	c.u32() # the guild's crest
	row["union_id"] = c.u32()
	c.u32() # the union's crest
	return row

## 0x385f. A short message changes nothing; false then, and for a kind this
## client has no use for.
func handle_info(data: PackedByteArray) -> bool:
	var c := Cursor.new(data)
	match c.u8():
		INFO_LIST:
			var got := {}
			var left := {}
			for _i in c.u8():
				var id := c.u32()
				got[id] = _row(c)
				left[id] = [0, 0]
				for j in 2:
					if c.u8() != 0:
						left[id][j] = c.u32()
			var p := c.u8()
			var mine := c.u32()
			if not c.ok:
				return false
			rows = got
			periods = p
			own = mine
			part = c.u32() # an older server sends none, which reads 0
			waits = left
			hired = 0
			listed.emit()
		INFO_TAKEN:
			var id := c.u32()
			var row := _row(c)
			if not c.ok:
				return false
			rows[id] = row
			taken.emit(id, String(row["guild"]))
		INFO_DEFENDERS:
			c.u32() # the fortress
			var got := {}
			for _i in c.u8():
				got[c.u32()] = true
			if not c.ok:
				return false
			defenders = got
			defenders_changed.emit()
		INFO_UNSEALED:
			var id := c.u32()
			if not c.ok:
				return false
			unsealed.emit(id)
		INFO_REWARDED:
			rewarded.emit(true)
		INFO_REWARD_LOST:
			rewarded.emit(false)
		INFO_CAVE_OPENED, INFO_CAVE_CLOSED:
			cave_changed.emit(data[0] == INFO_CAVE_OPENED)
		1, 3, 4, 5, 9:
			notice.emit(NOTICES[data[0]][0], NOTICES[data[0]][1])
		INFO_RATES:
			var got := {}
			for _i in c.u8():
				var id := c.u32()
				got[id] = c.s16()
			if not c.ok:
				return false
			rates = got
		INFO_GROUNDS:
			var got := {}
			for _i in c.u8():
				var id := c.u32()
				for _j in c.u8():
					got[c.u16()] = id
			if not c.ok:
				return false
			grounds = got
		INFO_GUARDS:
			var got := {}
			for _i in c.u8():
				var id := c.u32()
				got[id] = [c.u32(), c.text()]
			if not c.ok:
				return false
			guards = got
		INFO_TAX_RATIO:
			var id := c.u32()
			var rate := c.s16()
			if not c.ok:
				return false
			rates[id] = rate
		INFO_NPC_HIRED:
			c.u32()
			var bits := c.u8()
			if not c.ok:
				return false
			hired = bits
		INFO_WAR_START, INFO_WAR_END, INFO_REQUEST_START, INFO_REQUEST_END:
			var bit := PERIOD_WAR if data[0] in [INFO_WAR_START, INFO_WAR_END] else PERIOD_REQUEST
			if data[0] in [INFO_WAR_START, INFO_REQUEST_START]:
				periods |= bit
			else:
				periods &= ~bit
			if data[0] in [INFO_WAR_START, INFO_WAR_END]:
				defenders = {}
			if data[0] == INFO_WAR_END:
				request = {}
				kills = 0
				deaths = 0
			period_changed.emit(data[0])
		INFO_REQUEST_ADDED:
			var got := {"fortress": c.u32(), "union": c.u8() != 0}
			if not c.ok:
				return false
			request = got
		INFO_STRUCT:
			c.u32() # the fortress
			var uid := c.u32()
			c.u32() # the structure's id
			var state := c.u16()
			if not c.ok:
				return false
			# Only a command post's has a name behind it (READ c:0x896c94).
			var camp := c.text() if c.at < c.data.size() else ""
			if not c.ok:
				return false
			if camp != "":
				camp_fallen.emit(uid, camp)
			struct_state.emit(uid, state)
		INFO_STRUCTS:
			var id := c.u32()
			var list := []
			for _i in c.u8():
				list.append({"id": c.u32(), "ref": c.u32(), "hp": c.u32(), "state": c.u16()})
				if c.u8() != 0:
					list[-1]["guild"] = c.text() # whose camp it is
			if not c.ok:
				return false
			structs_listed.emit(id, list)
		INFO_RANK:
			var who := "" if c.u8() != 0 else c.text()
			var rank := c.u8()
			if not c.ok:
				return false
			ranked.emit(who, rank)
		INFO_RECORD:
			c.u32()
			var won := c.u32()
			var lost := c.u32()
			if not c.ok:
				return false
			kills = won
			deaths = lost
			recorded.emit()
		INFO_REQUEST_REMOVED:
			request = {}
		INFO_NOTICE:
			var id := c.u32()
			c.u32()
			var words := c.text()
			if not c.ok:
				return false
			if rows.has(id):
				rows[id]["notice"] = words
		_:
			return false
	changed.emit()
	return true

static func encode(npc: int, cmd: int, fortress: int, extra: PackedByteArray = PackedByteArray()) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(9)
	b.encode_u32(0, npc)
	b[4] = cmd
	b.encode_u32(5, fortress)
	b.append_array(extra)
	return b

static func text_bytes(words: String) -> PackedByteArray:
	var utf := words.to_utf8_buffer()
	var b := PackedByteArray([0, 0])
	b.encode_u16(0, utf.size())
	b.append_array(utf)
	return b

## 0xb05e: {u8 command, 2, u16 code} or {u8 command, 1, ...}.
func handle_reply(data: PackedByteArray) -> bool:
	var c := Cursor.new(data)
	var cmd := c.u8()
	var result := c.u8()
	var code := 0
	var v := {}
	if result == 2:
		code = c.u16()
	elif result == 1:
		match cmd:
			CMD_TAX_INFO:
				v = {"fortress": c.u32(), "rate": c.s16(), "gold": c.u32() | c.u32() << 32}
			CMD_SET_TAX_RATIO:
				v = {"rate": c.s16()}
			CMD_TAX_COLLECT:
				v = {"gold": c.u32() | c.u32() << 32}
			CMD_NPC_INFO, CMD_HIRE_NPC:
				v = {"hired": c.u8()}
			CMD_NOTICE_READ:
				v = {"fortress": c.u32(), "notice": c.text()}
			CMD_NOTICE_WRITE, CMD_BLESS, CMD_CAVE_OPEN, CMD_DISMISS:
				pass
			CMD_TAKE_DOWN:
				v = {"id": c.u32()}
			CMD_CAVE_INFO:
				v = {"used": c.u8(), "open": c.u8() == 1, "inside": 0}
				if v["open"]:
					v["inside"] = c.u8()
				v["paid"] = c.u8() == 1
			CMD_TIMETABLE:
				v = {"last": c.bytes(5), "next": c.bytes(5), "attacked": c.u8() != 0}
			CMD_REQUEST_INFO:
				v = {"war_start": c.bytes(4), "war_end": c.bytes(4), "request_start": c.bytes(4), "request_end": c.bytes(4), "request": {}}
				if c.u8() != 0:
					v["request"] = {"fortress": c.u32(), "union": c.u8() != 0}
			CMD_UPGRADE:
				v = {"fortress": c.u32(), "id": c.u32(), "class": c.u8()}
			CMD_REPAIR:
				v = {"fortress": c.u32(), "id": c.u32(), "hp": c.u32()}
			CMD_OPERATE:
				v = {"fortress": c.u32(), "id": c.u32(), "state": c.u16()}
			CMD_UPGRADES:
				v = {"fortress": c.u32(), "waits": {}}
				for _i in c.u8():
					var id := c.u32()
					v["waits"][id] = c.u32()
			CMD_FORGE_INFO, CMD_FORGE_INFO + CMD_TRAINER:
				v = {"fortress": c.u32()}
				if c.u8() != 0:
					v.merge({"item": c.u32(), "count": c.u16(), "ready": c.u8() != 0, "left": c.u32() | c.u32() << 32})
			CMD_FORGE_ORDER, CMD_FORGE_ORDER + CMD_TRAINER:
				v = {"fortress": c.u32(), "item": c.u32(), "count": c.u16(), "ready": false, "left": c.u32() | c.u32() << 32}
			CMD_FORGE_CANCEL, CMD_FORGE_CANCEL + CMD_TRAINER:
				v = {"fortress": c.u32(), "item": c.u32()}
			CMD_FORGE_COLLECT, CMD_FORGE_COLLECT + CMD_TRAINER:
				v = {"fortress": c.u32(), "item": c.u32(), "count": c.u16()}
			CMD_REQUEST, CMD_UNREQUEST:
				v = {"fortress": c.u32(), "union": c.u8() != 0}
			_:
				return false
	else:
		return false
	if not c.ok:
		return false
	if v.has("hired"):
		hired = v["hired"]
	match cmd if code == 0 else -1:
		CMD_REQUEST_INFO:
			request = v["request"]
		CMD_REQUEST:
			request = v
		CMD_UNREQUEST:
			request = {}
	answered.emit(cmd, code, v)
	return true

## The fortress whose manager, battle aide, smith or trainer has this code, 0
## for another NPC (the server's siege.IDOfStaff).
static func fortress_of_staff(code: String) -> int:
	code = code.to_upper()
	if not code.contains("_FORTRESS_"):
		return 0
	if code.begins_with("NPC_KT_"):
		return 3
	if code.begins_with("NPC_CH_"):
		return 1 if code.ends_with("1") else 6 if code.ends_with("2") else 0
	return 0

## Whether the trainer makes an item, not the blacksmith (READ s:0x6327c4).
static func trained(type_ids: Array) -> bool:
	return type_ids == [3, 3, 3, 2]

## What `percent` adds to `price`; under 0 is a discount. Whole numbers, as the
## server counts (siege.Levy).
static func levy(price: int, percent: int) -> int:
	return price * percent / 100

## The fortress an NPC or a gate pays tax to, by its code, 0 for none (READ
## from the rows' column 55; only these are taxed).
static func fortress_of(code: String) -> int:
	match code.to_upper():
		"NPC_CH_SMITH", "NPC_CH_ARMOR", "NPC_CH_POTION", "NPC_CH_ACCESSORY", "NPC_CH_SPECIAL", "STORE_CH_GATE":
			return 1
		"NPC_KT_SMITH", "NPC_KT_ARMOR", "NPC_KT_POTION", "NPC_KT_ACCESSORY", "NPC_KT_SPECIAL", "STORE_KT_GATE":
			return 3
		"NPC_CH_FERRY", "NPC_CH_FERRY2", "NPC_CH_SPECIAL2":
			return 6
	return 0

## The fortress's name's text key.
static func name_strid(id: int) -> String:
	return str({1: "SN_FORTRESS_JANGAN", 3: "SN_FORTRESS_HOTAN", 6: "SN_FORTRESS_BIJEOKDAN"}.get(id, ""))

func guild_at_war() -> bool:
	return periods & PERIOD_WAR != 0 and (own != 0 or not request.is_empty())

func rate_at(code: String) -> int:
	return int(rates.get(fortress_of(code), 0))
