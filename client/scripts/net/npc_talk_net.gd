extends RefCounted
class_name NpcTalkNet

## The retail NPC interaction (round 727): select 0x7045 -> 0xB045, open
## 0x7046 -> 0xB046, end 0x704B -> 0xB04B, and the client's state around
## them. Every byte is READ from both binaries (docs/protocol/npc_gui.md,
## "The retail NPC protocol (round 727)"; the server's npctalk package
## writes the same layouts). It never touches a window, so it runs headless
## in the tests; World3D opens the talk box, the store and the storage on its
## signals.

const OP_SELECT := 0x7045        # C->S {u32 entity}            (c:0x78f5f0)
const OP_SELECT_RESULT := 0xB045 # S->C                         (c:0x88b200)
const OP_OPEN := 0x7046          # C->S {u32 entity, u8 id}     (c:0x702316)
const OP_OPEN_RESULT := 0xB046
const OP_END := 0x704B           # C->S {u32 entity}            (c:0x78fc20)
const OP_END_RESULT := 0xB04B
const SERVER_OPCODES := [OP_SELECT_RESULT, OP_OPEN_RESULT, OP_END_RESULT]

## The ids the select reply's tail depends on (c:0x88b659, c:0x88b6c3).
const ID_STRUCTURE_UPDATE := 0x1f
const ID_ARENA_MANAGER := 0x21

## The select reply named this NPC and its interaction-id set.
signal selected(entity: int, ids: PackedByteArray)
## Round 1040: the arena manager's menu word (0 at any other NPC), just before
## `selected`.
signal arena_word_read(word: int)
## Round 1055: what the NPC's fortress adds to its prices, in percent, just
## before `selected`; 0 at an NPC of none.
signal tax_rate_read(percent: int)
## The NPC's byte of it (round 1041: Event So-Ok's, FlagwarUi).
signal npc_byte_read(value: int)
## The select's state of the gate a pulley works (id 0x1f), before `selected`.
signal structure_word_read(word: int)
## Round 869: the select reply for a CITeleportGate (the Dimension hole's
## gate; GameWorldNet.decode_gate_select): its ids and destinations.
signal gate_selected(entity: int, reply: Dictionary)
## The select was refused: {u8 2, u16 code} (3 no target or busy, 4 out of
## reach -- the server's 0x50fd41 / 0x50fd11). The client shows nothing for
## it (round 701's reading of 0x88b200's failure branch).
signal select_refused(code: int)
## An open succeeded: the id echoed (10 comes back as 2, s:0x5104a8).
signal opened(id: int)
signal open_refused(code: int)
signal ended
signal end_refused(code: int)

## Sends a message: Callable(opcode: int, payload: PackedByteArray). World3D
## binds NetClient's sender; the tests capture.
var send: Callable
## Round 869: whether an entity is a CITeleportGate the server spawned
## (Callable(uid) -> bool): its 0xB045 is read by c:0x88b200's gate branch.
var is_gate: Callable
## Round 1173: whether that gate's reply has its room's players in it
## (Callable(uid) -> bool).
var gate_counts: Callable
## The NPC the last select named (0 none) and its set.
var entity := 0
var ids := PackedByteArray()
## A 0x7046 is out and unanswered: the close does not send 0x704B meanwhile
## (the NPC window's close slot 0x7040b0 asks 0x841780, "may send", first).
var open_in_flight := false
## The id of the open in flight (World3D acts on the store's or storage's).
var open_id := 0

func _send(opcode: int, payload: PackedByteArray) -> void:
	if send.is_valid():
		send.call(opcode, payload)

## Wires this state to NetClient's dispatcher (round 711's hook).
func register_with(net: Node) -> void:
	for op in SERVER_OPCODES:
		net.register_handler(op, handle.bind(op))

# --- Codecs ------------------------------------------------------------------

static func encode_entity(e: int) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(4)
	b.encode_u32(0, e)
	return b

static func encode_open(e: int, id: int) -> PackedByteArray:
	var b := encode_entity(e)
	b.append(id & 0xff)
	return b

## The select reply: {} on a short or failed message, else
## {"entity", "flag", "flag_word", "ids", "structure_word", "npc_byte",
## "arena_word", "tax_rate"} -- the client's own read order (c:0x88b200): u8 1, u32
## entity, the target's u8 flag (0x88b37c; an NPC's is 0, s:0x4c79f0) and a
## u32 when its bit 0 is set (0x88b385..0x88b393), u8 n (0x88b3fb), n ids
## (0x88b419), a u16 when 0x1f is among them, the NPC's u8, a u16 when 0x21
## is, and an s16 at an NPC a fortress taxes (0x88b716..0x88b748).
static func decode_select(data: PackedByteArray) -> Dictionary:
	if data.size() < 7 or data[0] != 1:
		return {}
	var out := {"entity": data.decode_u32(1), "flag": int(data[5]), "flag_word": 0, "ids": PackedByteArray(),
		"structure_word": 0, "npc_byte": 0, "arena_word": 0, "tax_rate": 0}
	var at := 6
	if int(data[5]) & 1:
		if data.size() < at + 4:
			return {}
		out["flag_word"] = data.decode_u32(at)
		at += 4
	if data.size() < at + 1:
		return {}
	var n := int(data[at])
	at += 1
	if data.size() < at + n:
		return {}
	var id_set := data.slice(at, at + n)
	out["ids"] = id_set
	at += n
	if id_set.has(ID_STRUCTURE_UPDATE):
		if data.size() < at + 2:
			return {}
		out["structure_word"] = data.decode_u16(at)
		at += 2
	if data.size() < at + 1:
		return {}
	out["npc_byte"] = data[at]
	at += 1
	if id_set.has(ID_ARENA_MANAGER):
		if data.size() < at + 2:
			return {}
		out["arena_word"] = data.decode_u16(at)
		at += 2
	if data.size() >= at + 2:
		out["tax_rate"] = data.decode_s16(at)
	return out

## A refusal's code ({u8 2, u16 code}), -1 when the message is not one.
static func refusal_code(data: PackedByteArray) -> int:
	if data.size() >= 3 and data[0] == 2:
		return data.decode_u16(1)
	return -1

# --- Requests ----------------------------------------------------------------

## 0x7045: select an NPC (the click in reach, or a talk approach's arrival).
func select(e: int) -> void:
	_send(OP_SELECT, encode_entity(e))

## 0x7046: open interaction `id` at the selected NPC.
func open(id: int) -> void:
	if entity == 0:
		return
	open_in_flight = true
	open_id = id
	_send(OP_OPEN, encode_open(entity, id))

## 0x704B: end the interaction -- the NPC window's close (its close button,
## the end line, a store line's close) while no open is in flight
## (c:0x7040b0 -> 0x841780), and the store's or storage's close. False when
## nothing was sent.
func end() -> bool:
	if entity == 0 or open_in_flight:
		return false
	_send(OP_END, encode_entity(entity))
	return true

## An item use's refusal while the server has an NPC open (round 1228).
const CODE_ITEM_WHILE_OPEN := 0x1835

## 0x704B for one NPC, whatever the state here (BotNpcTalk).
func send_end(e: int) -> void:
	_send(OP_END, encode_entity(e))

## A request's own bytes read back (the bot bridge's table): {} when they
## are not the layout.
static func decode_open_request(data: PackedByteArray) -> Dictionary:
	return {"entity": data.decode_u32(0), "id": int(data[4])} if data.size() == 5 else {}

static func decode_end_request(data: PackedByteArray) -> Dictionary:
	return {"entity": data.decode_u32(0)} if data.size() == 4 else {}

# --- Replies -----------------------------------------------------------------

func handle(data: PackedByteArray, op: int) -> void:
	match op:
		OP_SELECT_RESULT:
			var code := refusal_code(data)
			if code >= 0:
				select_refused.emit(code)
				return
			if is_gate.is_valid() and data.size() >= 5 and data[0] == 1 and bool(is_gate.call(data.decode_u32(1))):
				var g := GameWorldNet.decode_gate_select(data, gate_counts.is_valid() and bool(gate_counts.call(data.decode_u32(1))))
				if g.is_empty():
					return
				entity = int(g["entity"])
				ids = g["ids"]
				gate_selected.emit(entity, g)
				return
			var s := decode_select(data)
			if s.is_empty():
				return
			entity = int(s["entity"])
			ids = s["ids"]
			arena_word_read.emit(int(s["arena_word"]))
			npc_byte_read.emit(int(s["npc_byte"]))
			structure_word_read.emit(int(s["structure_word"]))
			tax_rate_read.emit(int(s["tax_rate"]))
			selected.emit(entity, ids)
		OP_OPEN_RESULT:
			open_in_flight = false
			var code := refusal_code(data)
			if code >= 0:
				open_refused.emit(code)
				return
			if data.size() >= 2 and data[0] == 1:
				opened.emit(int(data[1]))
		OP_END_RESULT:
			var code := refusal_code(data)
			if code >= 0:
				end_refused.emit(code)
				return
			if data.size() >= 1 and data[0] == 1:
				ended.emit()
