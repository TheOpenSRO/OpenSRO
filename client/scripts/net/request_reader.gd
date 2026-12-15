extends RefCounted
class_name RequestReader

## Round 910 (OURS; the bot bridge, docs/protocol/bot_bridge.md): the head
## most requests of OpenSRO's own protocol start with -- the character's
## name, a u16 length and its UTF-8 bytes -- read back. The bridge takes a
## program's requests in the layouts the client's encoders write and carries
## each out through the client's own functions; the decoders beside those
## encoders start here.

## [name, the offset after it] when `data` starts with a name; [] when it is
## cut short.
static func name_head(data: PackedByteArray) -> Array:
	if data.size() < 2:
		return []
	var n := int(data.decode_u16(0))
	if data.size() < 2 + n:
		return []
	return [data.slice(2, 2 + n).get_string_from_utf8(), 2 + n]

## name_head when exactly `tail` bytes follow the name; [] otherwise.
static func named(data: PackedByteArray, tail: int) -> Array:
	var head := name_head(data)
	if head.is_empty() or data.size() != int(head[1]) + tail:
		return []
	return head

## A request that is a name and nothing else: {"name"}, or {}.
static func name_only(data: PackedByteArray) -> Dictionary:
	var head := named(data, 0)
	return {"name": head[0]} if not head.is_empty() else {}
