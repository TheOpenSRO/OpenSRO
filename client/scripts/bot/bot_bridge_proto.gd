extends RefCounted
class_name BotBridgeProto

## Round 910 (OURS): the bot bridge's own messages and its token
## (docs/protocol/bot_bridge.md, the page a bot program is written against).
## Everything here is OpenSRO's own design; the original game has nothing of
## the kind. The Go twin is server/cmd/bridgebot.
##
## The bridge speaks the game's framing (Packet) on a loopback TCP port. Its
## own messages take the block 0x0018..0x001F, which nothing on the game
## connection uses in either direction; 0x001D..0x001F are kept for it.

const OP_ATTACH := 0x0018    # program -> client, the first frame
const OP_ATTACHED := 0x0019  # client -> program
const OP_ARRIVAL := 0x001A   # client -> program
const OP_REFUSED := 0x001B   # client -> program
const OP_DETACH := 0x001C    # either way, empty
const OP_BLOCK_FIRST := 0x0018
const OP_BLOCK_LAST := 0x001F

const VERSION := 1
## ATTACH's kind byte: the bot hello's "a program beside a running client".
const KIND_BESIDE_CLIENT := 2
## The bot hello's kind of the client's built-in bot (round 912, BotBuiltin).
const KIND_BUILTIN := 3
## What the token's 64 characters are hashed behind (SHA-256) for ATTACH.
const DOMAIN := "opensro-bot-bridge-v1:"
const PROOF_SIZE := 32
const ATTACH_SIZE := 2 + PROOF_SIZE

## The listener's port when [bot] bridge_port is not set. 15790, the first
## choice, is the server's own default for -relay-listen.
const DEFAULT_PORT := 15795
const HOST := "127.0.0.1"
const TOKEN_PATH := "user://bot_bridge.token"
const TOKEN_BYTES := 32

## ATTACHED's verdicts.
const VERDICT_ATTACHED := 1
const VERDICT_WRONG_TOKEN := 2
const VERDICT_NOT_IN_WORLD := 3
const VERDICT_SERVER_REFUSED := 4
const VERDICT_BUSY := 5
const VERDICT_UNREADABLE := 6

## REFUSED's reasons.
const REASON_NO_ENTRY := 1
const REASON_UNREADABLE := 2
const REASON_NOT_NOW := 3

## The server's bot hello (round 907, docs/protocol/bot_hello.md) and the
## view request (round 910, docs/protocol/view_again.md), as this client
## sends them.
const OP_BOT_HELLO := 0x000C
const OP_BOT_ANSWER := 0x000D
const OP_VIEW_AGAIN := 0x000E
const OP_VIEW_AGAIN_ANSWER := 0x000F
const BOT_VERDICT_ACCEPTED := 1
## 0x000F's verdicts: the spawns follow; asked again too soon; not in the world.
const VIEW_SENT := 1
const VIEW_TOO_SOON := 2
const VIEW_NOT_IN_WORLD := 3

# --- the token ----------------------------------------------------------------

## The token in `path`: 64 lower-case hex characters, or "" when the file is
## missing or holds anything else.
static func read_token(path: String = TOKEN_PATH) -> String:
	if not FileAccess.file_exists(path):
		return ""
	var text := FileAccess.get_file_as_string(path).strip_edges()
	return text if is_token(text) else ""

static func is_token(text: String) -> bool:
	if text.length() != TOKEN_BYTES * 2:
		return false
	for c in text:
		if not ((c >= "0" and c <= "9") or (c >= "a" and c <= "f")):
			return false
	return true

## The token in `path`, made first (32 random bytes from the OS's source,
## written as 64 hex characters and a newline) when the file has none. ""
## when the file cannot be written. Never printed.
static func ensure_token(path: String = TOKEN_PATH) -> String:
	var have := read_token(path)
	if have != "":
		return have
	var token := Crypto.new().generate_random_bytes(TOKEN_BYTES).hex_encode()
	var f := FileAccess.open(path, FileAccess.WRITE)
	if f == null:
		return ""
	f.store_string(token + "\n")
	f.close()
	return token

## ATTACH's 32 bytes for a token: SHA-256 of DOMAIN + the 64 characters.
static func proof(token: String) -> PackedByteArray:
	var ctx := HashingContext.new()
	ctx.start(HashingContext.HASH_SHA256)
	ctx.update((DOMAIN + token).to_utf8_buffer())
	return ctx.finish()

## Whether two proofs are the same, compared without an early exit.
static func same_proof(a: PackedByteArray, b: PackedByteArray) -> bool:
	if a.size() != PROOF_SIZE or b.size() != PROOF_SIZE:
		return false
	var diff := 0
	for i in PROOF_SIZE:
		diff |= a[i] ^ b[i]
	return diff == 0

# --- the messages -------------------------------------------------------------

static func encode_attach(token: String, version: int = VERSION, kind: int = KIND_BESIDE_CLIENT) -> PackedByteArray:
	var out := PackedByteArray([version & 0xff, kind & 0xff])
	out.append_array(proof(token))
	return out

## ATTACH read: {"version", "kind", "proof"}, or {} when it is not 34 bytes.
static func decode_attach(data: PackedByteArray) -> Dictionary:
	if data.size() != ATTACH_SIZE:
		return {}
	return {"version": int(data[0]), "kind": int(data[1]), "proof": data.slice(2)}

static func encode_attached(verdict: int, detail: int = 0) -> PackedByteArray:
	return PackedByteArray([VERSION, verdict & 0xff, detail & 0xff])

static func decode_attached(data: PackedByteArray) -> Dictionary:
	if data.size() != 3:
		return {}
	return {"version": int(data[0]), "verdict": int(data[1]), "detail": int(data[2])}

## ARRIVAL: the character as the client has it now.
static func encode_arrival(char_name: String, character_id: int, zone: String, frame: String,
		at: Vector3, heading: float, hp: int, max_hp: int, server_knows: bool) -> PackedByteArray:
	var out := _string(char_name)
	var id := PackedByteArray()
	id.resize(4)
	id.encode_u32(0, character_id & 0xffffffff)
	out.append_array(id)
	out.append_array(_string(zone))
	out.append_array(_string(frame))
	var tail := PackedByteArray()
	tail.resize(25)
	tail.encode_float(0, at.x)
	tail.encode_float(4, at.y)
	tail.encode_float(8, at.z)
	tail.encode_float(12, heading)
	tail.encode_s32(16, hp)
	tail.encode_s32(20, max_hp)
	tail[24] = 1 if server_knows else 0
	out.append_array(tail)
	return out

static func decode_arrival(data: PackedByteArray) -> Dictionary:
	var name := _string_at(data, 0)
	if name.is_empty() or int(name[1]) + 4 > data.size():
		return {}
	var id := int(data.decode_u32(int(name[1])))
	var zone := _string_at(data, int(name[1]) + 4)
	if zone.is_empty():
		return {}
	var frame := _string_at(data, int(zone[1]))
	if frame.is_empty() or data.size() != int(frame[1]) + 25:
		return {}
	var at := int(frame[1])
	return {"name": String(name[0]), "character_id": id, "zone": String(zone[0]), "frame": String(frame[0]),
		"x": data.decode_float(at), "y": data.decode_float(at + 4), "z": data.decode_float(at + 8),
		"heading": data.decode_float(at + 12), "hp": int(data.decode_s32(at + 16)), "max_hp": int(data.decode_s32(at + 20)),
		"server_knows": data[at + 24] == 1}

## REFUSED: the request's opcode, the reason and, for REASON_NOT_NOW only,
## the words.
static func encode_refused(opcode: int, reason: int, detail: String = "") -> PackedByteArray:
	var out := PackedByteArray([0, 0, reason & 0xff])
	out.encode_u16(0, opcode & 0xffff)
	if reason == REASON_NOT_NOW:
		out.append_array(_string(detail))
	return out

static func decode_refused(data: PackedByteArray) -> Dictionary:
	if data.size() < 3:
		return {}
	var out := {"opcode": int(data.decode_u16(0)), "reason": int(data[2]), "detail": ""}
	if int(data[2]) == REASON_NOT_NOW:
		var s := _string_at(data, 3)
		if s.is_empty() or int(s[1]) != data.size():
			return {}
		out["detail"] = String(s[0])
	elif data.size() != 3:
		return {}
	return out

## The bot hello's three bytes: version 1, the kind (2 for the bridge's
## program, 3 for the built-in bot), the state.
static func encode_bot_hello(on: bool, kind: int = KIND_BESIDE_CLIENT) -> PackedByteArray:
	return PackedByteArray([1, kind & 0xff, 1 if on else 0])

## The server's answer read: {"verdict", "policy"}, or {}.
static func decode_bot_answer(data: PackedByteArray) -> Dictionary:
	if data.size() != 3 or data[0] != 1:
		return {}
	return {"verdict": int(data[1]), "policy": int(data[2])}

static func _string(s: String) -> PackedByteArray:
	var bytes := s.to_utf8_buffer()
	var out := PackedByteArray()
	out.resize(2)
	out.encode_u16(0, bytes.size())
	out.append_array(bytes)
	return out

static func _string_at(data: PackedByteArray, at: int) -> Array:
	if at + 2 > data.size():
		return []
	var n := int(data.decode_u16(at))
	if at + 2 + n > data.size():
		return []
	return [data.slice(at + 2, at + 2 + n).get_string_from_utf8(), at + 2 + n]
