extends RefCounted
class_name DeviceId

## The device id (round 905, OURS; docs/protocol/device_id.md): an opaque,
## stable 32-byte id this PC sends a server just before each login, so the
## server (and a filter in front of it) can limit accounts per device and ban
## a device. The Go twin is server/internal/device.
##
## It is derived from the character lock's per-server token
## (CharacterLockDevice, user://character_lock.cfg): SHA-256 of
## "opensro-device-id-v1:" followed by the token's 64 hex characters. So it
## is stable across restarts and client updates (the file lives in the
## user's data folder, not the install), new for a fresh profile, different
## for each server, and carries no hardware fact. The derivation is one-way:
## the id does not give away the token, which is the key to a remembered
## PC's PIN, so the id may be logged and shown where the token never is.
##
## Spoofable: a modified client can send anything, and deleting the file
## makes a new id. It is a first step against casual multi-accounting, not a
## lock.

## client -> server: u8 VERSION, then the SIZE bytes. No reply.
const OP_HELLO := 0x000B
const VERSION := 1
const SIZE := 32
const DOMAIN := "opensro-device-id-v1:"
## The hex characters of the id a log line shows (the server's TagLen).
const TAG_LEN := 12

## The id for a token (the derivation, a pure function).
static func from_token(token: String) -> PackedByteArray:
	var ctx := HashingContext.new()
	ctx.start(HashingContext.HASH_SHA256)
	ctx.update((DOMAIN + token).to_utf8_buffer())
	return ctx.finish()

## This PC's id for the server at host:port: its character lock token, made
## and saved on first use, then derived. `path` is a test seam.
static func for_server(host: String, port: int, path: String = CharacterLockDevice.PATH) -> PackedByteArray:
	return from_token(CharacterLockDevice.token_for(host, port, path))

## The hello's payload.
static func encode_hello(id: PackedByteArray) -> PackedByteArray:
	var out := PackedByteArray([VERSION])
	out.append_array(id)
	return out

## The id's first TAG_LEN hex characters, what the server's login line shows.
static func tag(id: PackedByteArray) -> String:
	return id.hex_encode().substr(0, TAG_LEN)
