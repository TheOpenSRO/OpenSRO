extends RefCounted
class_name LetterNet

## Round 895: letters and the whisper block list on the retail wire,
## mirroring server/internal/session/letter.go. docs/protocol/friends.md
## (3.1, 3.5, 3.6) has the reading (c: the client's addresses).
##
##   C->S 0x730B {}                                  the list, on the letter pane's first show (c:0x820c10)
##   S->C 0xB30B {1, u8 n, n x {str sender, u32 ref, u32 date, u8 status}} | {2, u16 code}  (c:0x882030)
##   C->S 0x7308 {u8 index}                          read (c:0x820cb0)
##   S->C 0xB308 {1, u8 index, str text} | {2, u16 code}   (c:0x886170)
##   C->S 0x7309 {str to, str text}                  send (c:0x824760)
##   S->C 0xB309 {1} | {2, u16 code}                 (c:0x8820b0)
##   C->S 0x730A {u8 index}                          delete (c:0x820d70)
##   S->C 0xB30A {1, u8 index} | {2, u16 code}       (c:0x882130)
##   C->S 0x730C {u8 kind, u8 n, n x str, str text}  guild (1) or union (2) letter (c:0x825490)
##   S->C 0xB30C {1, u8 nFailed, n x {str name, u16 code}} | {2, u16 code}  (c:0x895530)
##   S->C 0x3B07 {8, str sender, u32 ref, u32 date}  a new letter (c:0x8866c0)
##   S->C 0x3B07 {9, u8 unread}                      the unread notice at world entry (c:0x886702)
##   C->S 0x730D {u8 op, str name}                   block (1) or unblock (2) whispers (c:0x824dd0)
##   S->C 0xB30D {u8 op, u8 result[, str name]}      (c:0x89c3a0)
##   S->C 0x00E0 {u8 n, n x str}                     OURS: the block list, 0x3013's section

const OP_READ := 0x7308
const OP_READ_RESULT := 0xB308
const OP_SEND := 0x7309
const OP_SEND_RESULT := 0xB309
const OP_DELETE := 0x730A
const OP_DELETE_RESULT := 0xB30A
const OP_LIST := 0x730B
const OP_LIST_RESULT := 0xB30B
const OP_MULTI := 0x730C
const OP_MULTI_RESULT := 0xB30C
const OP_BLOCK := 0x730D
const OP_BLOCK_RESULT := 0xB30D
const OP_BLOCK_LIST := 0x00E0

const PUSH_LETTER := 8
const PUSH_UNREAD := 9

const MAX_LETTERS := 20
const MAX_TEXT := 1000
const MAX_BLOCKED := 20

const MULTI_GUILD := 1
const MULTI_UNION := 2

const BLOCK_ADD := 1
const BLOCK_REMOVE := 2

## The letter codes with a line (category 0x14, c:0x7bacf6), shown on the
## system line; the others show nothing. MEASURED: a letter to a name no
## character has (0x640d) shows nothing at all.
const CODE_TEXTS := {
	0x6410: "UIIT_MSG_LETTERERR_SENDERR",
	0x6414: "UIIT_MSG_LETTERERR_FULLLETTERBOX",
}

## The block results' lines (c:0x89c3a0): 0 is the op's own line.
const BLOCK_TEXTS := {
	1: "UIIT_MSG_COSPETERR_PETNAME_SUMENESS",
	2: "UIIT_MSG_ALIAS_ACTION_ERR_NOTALLOW",
	3: "UIIT_STT_BLOCKMAN_DELETE_LISTFULL",
}
const BLOCK_OK_TEXTS := {
	1: "UIIT_MSG_CHAT_WHISPER_BLOCK",
	2: "UIIT_MSG_CHAT_WHISPER_ADMISSION",
}

## One letter of the list.
class Letter:
	var sender: String
	var ref_obj_id: int
	var date: int
	## 0 unread, 1 read.
	var status: int
	var text: String = ""

static func _str(s: String) -> PackedByteArray:
	return FriendNet._str(s)

static func _u8(v: int) -> PackedByteArray:
	return PackedByteArray([v & 0xff])

static func encode_list() -> PackedByteArray:
	return PackedByteArray()

static func encode_index(index: int) -> PackedByteArray:
	return _u8(index)

static func encode_send(to: String, text: String) -> PackedByteArray:
	var out := _str(to)
	out.append_array(_str(text))
	return out

static func encode_multi(kind: int, names: Array, text: String) -> PackedByteArray:
	var out := PackedByteArray([kind & 0xff, names.size() & 0xff])
	for n in names:
		out.append_array(_str(str(n)))
	out.append_array(_str(text))
	return out

static func encode_block(op: int, name: String) -> PackedByteArray:
	var out := _u8(op)
	out.append_array(_str(name))
	return out

## 0xB30B: the letters, or null for a failure or a short message.
static func decode_list(data: PackedByteArray) -> Variant:
	if data.size() < 2 or data[0] != 1:
		return null
	var out: Array = []
	var at := 2
	for i in data[1]:
		var s := FriendNet._read_str(data, at)
		if s.is_empty() or int(s[1]) + 9 > data.size():
			return out
		var l := Letter.new()
		l.sender = s[0]
		at = s[1]
		l.ref_obj_id = data.decode_u32(at)
		l.date = data.decode_u32(at + 4)
		l.status = data[at + 8]
		at += 9
		out.append(l)
	return out

## A {1, ...} | {2, u16 code} reply: [true, body offset] or [false, code], []
## when short.
static func _result(data: PackedByteArray) -> Array:
	if data.size() >= 1 and data[0] == 1:
		return [true, 1]
	if data.size() >= 3 and data[0] == 2:
		return [false, data.decode_u16(1)]
	return []

## 0xB308: {"ok": true, "index", "text"} or {"ok": false, "code"}.
static func decode_read(data: PackedByteArray) -> Dictionary:
	var r := _result(data)
	if r.is_empty():
		return {}
	if not r[0]:
		return {"ok": false, "code": r[1]}
	if data.size() < 2:
		return {}
	var s := FriendNet._read_str(data, 2)
	if s.is_empty():
		return {}
	return {"ok": true, "index": data[1], "text": s[0]}

## 0xB309 and 0xB30A: {"ok", "index" (0xB30A) | "code"}.
static func decode_simple(data: PackedByteArray) -> Dictionary:
	var r := _result(data)
	if r.is_empty():
		return {}
	if not r[0]:
		return {"ok": false, "code": r[1]}
	return {"ok": true, "index": data[1] if data.size() >= 2 else -1}

## 0xB30C: {"ok": true, "failed": [[name, code], ...]} or {"ok": false, "code"}.
static func decode_multi(data: PackedByteArray) -> Dictionary:
	var r := _result(data)
	if r.is_empty():
		return {}
	if not r[0]:
		return {"ok": false, "code": r[1]}
	var failed: Array = []
	if data.size() >= 2:
		var at := 2
		for i in data[1]:
			var s := FriendNet._read_str(data, at)
			if s.is_empty() or int(s[1]) + 2 > data.size():
				break
			failed.append([s[0], data.decode_u16(s[1])])
			at = int(s[1]) + 2
	return {"ok": true, "failed": failed}

## 0xB30D: {"op", "result", "name"}.
static func decode_block(data: PackedByteArray) -> Dictionary:
	if data.size() < 2:
		return {}
	var out := {"op": data[0], "result": data[1], "name": ""}
	if data[1] == 0:
		var s := FriendNet._read_str(data, 2)
		if not s.is_empty():
			out["name"] = s[0]
	return out

## OURS 0x00E0: the names.
static func decode_block_list(data: PackedByteArray) -> Array:
	var out: Array = []
	if data.is_empty():
		return out
	var at := 1
	for i in data[0]:
		var s := FriendNet._read_str(data, at)
		if s.is_empty():
			break
		out.append(s[0])
		at = s[1]
	return out

## 0x3B07 kind 8: a Letter (status 0), or null.
static func decode_new_letter(data: PackedByteArray) -> Letter:
	if data.size() < 1 or data[0] != PUSH_LETTER:
		return null
	var s := FriendNet._read_str(data, 1)
	if s.is_empty() or int(s[1]) + 8 > data.size():
		return null
	var l := Letter.new()
	l.sender = s[0]
	l.ref_obj_id = data.decode_u32(s[1])
	l.date = data.decode_u32(int(s[1]) + 4)
	l.status = 0
	return l

## The packed date's fields (sm:0x43f8c0): [year - 2000, month, day, hour,
## minute, second].
static func date_fields(d: int) -> Array:
	return [d & 63, (d >> 6) & 15, (d >> 10) & 31, (d >> 15) & 31, (d >> 20) & 63, (d >> 26) & 63]

## The list's date text (c:UI_LETTER::0x5c13d0): "YY-MM-DD <Forenoon /
## Afternoon> hh:mm"; an hour above 12 shows as h - 12 with the afternoon
## word, 12:xx as forenoon 12.
static func date_text(d: int, forenoon: String, afternoon: String) -> String:
	var f := date_fields(d)
	var hour: int = f[3]
	var word := forenoon
	if hour > 12:
		hour -= 12
		word = afternoon
	return "%02d-%02d-%02d %s %02d:%02d" % [f[0], f[1], f[2], word, hour, f[4]]

## The sort key (c:0x5c41f0): "YY-MM-DD hh:mm" without the morning word, so
## two letters of the same minute are equal and keep the list's order.
static func date_key(d: int) -> int:
	var f := date_fields(d)
	return (((f[0] * 16 + f[1]) * 32 + f[2]) * 32 + f[3]) * 64 + f[4]
