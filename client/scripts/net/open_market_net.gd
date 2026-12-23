extends RefCounted
class_name OpenMarketNet

## Round 1046: the consignment market on the wire, mirroring
## server/internal/session/openmarket.go (docs/protocol/open_market.md; c:
## the client's addresses, READ unless marked).
##
##   C->S 0x7506 {u8 kind, str seller, u32 pid, u32 ref}      an entry's item (c:0x5f5870, 0x5f4710)
##   S->C 0xB506 {1, u8 kind, str seller, u32 pid, item}      (c:0x89ab50)
##   C->S 0x7507 {}                                           close
##   C->S 0x7508 {u8 n, n x {u8 slot, u32 qty, u32 ref, u32 group, u64 price}}
##   S->C 0xB508 {1, u8 n, n x {u8 slot, u8 status, u32 pid, u32 ref, u64 deposit, u64 fee, u32 end}}  (c:0x8a31d0)
##   C->S 0x7509 {u8 mode, [u32 pid]}                         take back: 1 one, 0 every expired one
##   S->C 0xB509 {1, u8 n, n x {u32 pid, u8 slot, item}}      (c:0x89aa00)
##   C->S 0x750A {str seller, u32 pid, u32 ref}               buy
##   S->C 0xB50A {1, u32 pid, u8 slot, item}                  (c:0x89ac00)
##   C->S 0x750B {u8 n, n x u32 pid}                          settle (c:0x5d92e0)
##   S->C 0xB50B {1, u8 n, n x u32 pid}                       (c:0x89ad90)
##   C->S 0x750C {u8 mode, u8 page, u32 group, u8 class, str name}
##   S->C 0xB50C {1, u8 n, u8 pages, n x {u32 pid, str seller, u8 status, u32 ref, u32 qty, u64 price, u32 end}}  (c:0x89a820)
##   C->S 0x750E {}                                           my entries
##   S->C 0xB50E {1, u8 n, n x {u32 pid, u8 status, u32 ref, u32 qty, u64 price, u64 deposit, u64 fee, u32 end}}  (c:0x8a38a0)
##   S->C 0x350D {u8 n, n x {u32 pid, u32 ref, u8 status, u32 end}}  (c:0x8a3470)
##   S->C 0x3530 / 0x3531 {u32 ref, u32 seconds}, 0x3532 {u32 ref}   the ticket (c:0x89ae80, 0x89afa0, 0x89b000)
##
## A refusal is {2, u16 code}. The slot counts from the first worn slot: 13 is
## the bag's first.

const OP_DETAIL := 0x7506
const OP_DETAIL_RESULT := 0xB506
const OP_CLOSE := 0x7507
const OP_CLOSE_RESULT := 0xB507
const OP_REGISTER := 0x7508
const OP_REGISTER_RESULT := 0xB508
const OP_TAKE_BACK := 0x7509
const OP_TAKE_BACK_RESULT := 0xB509
const OP_BUY := 0x750A
const OP_BUY_RESULT := 0xB50A
const OP_SETTLE := 0x750B
const OP_SETTLE_RESULT := 0xB50B
const OP_SEARCH := 0x750C
const OP_SEARCH_RESULT := 0xB50C
const OP_MINE := 0x750E
const OP_MINE_RESULT := 0xB50E
const OP_NOTICE := 0x350D
const OP_TICKET_BEGIN := 0x3530
const OP_TICKET_TIME := 0x3531
const OP_TICKET_END := 0x3532

const ON_SALE := 0
const SOLD := 1
const EXPIRED := 2
const GONE := 0xFF

const MODE_FIRST := 1
const MODE_SEARCH := 2
const MODE_PAGE := 3
const KIND_SEARCH := 0
const KIND_MINE := 1

## Ten rows a page, ten places without a ticket.
const ROWS := 10
const BAG_OFFSET := 13
const MAX_PRICE := 9999999999
## The fee: 1 % of each price of at least a million (c:0x5e34c0).
const FEE_MIN_PRICE := 1000000
const FEE_DIVISOR := 100

## Category 34's texts (c:0x7b8b40).
const CODE_TEXTS := {
	0x7007: "UIIT_STT_OPEN_MARKET_ENTER_PAGE_ERROR",
	0x7008: "UIIT_STT_OPEN_MARKET_ENTER_ERROR",
	0x700a: "UIIT_STT_OPEN_MARKET_SELL_IMPOSSIBLE",
	0x700b: "UIIT_STT_OPEN_MARKET_SELL_IMPOSSIBLE",
	0x700d: "UIIT_MSG_GUILD_LACK_GOLD",
	0x700e: "UIIT_MSG_STRGERR_INVENTORY_FULL",
	0x7019: "UIIT_STT_OPEN_MARKET_BUYING_ERROR",
	0x701a: "UIIT_STT_OPEN_MARKET_BUYING_ERROR",
	0x701b: "UIIT_STT_OPEN_MARKET_FIND_ERROR",
	0x701c: "UIIT_STT_OPEN_MARKET_COST_OVER_ERROR",
	0x701d: "UIIT_STT_OPEN_MARKET_TEXT_ERROR",
	0x701e: "UIIT_STT_OPEN_MARKET_RECEIPTED_ITEM_ERROR",
	0x701f: "UIIT_STT_OPEN_MARKET_CANCEL_ITEM_ERROR",
	0x7020: "UIIT_STT_OPEN_MARKET_CANCEL_ITEM_ERROR",
	0x7021: "UIIT_STT_OPEN_MARKET_MIN_TEXT_ERROR",
	0x7022: "UIIT_STT_OPEN_MARKET_ENTERD_PET_ERROR",
}
const CODE_ITEM_KIND := 0x700a

## One entry, of a search or of the player's own.
class Entry:
	var pid := 0
	var seller := ""
	var status := ON_SALE
	var ref := 0
	var count := 1
	var price := 0
	var deposit := 0
	var fee := 0
	## Unix seconds of the server.
	var ends := 0
	## The Number column.
	var number := 0
	## The bag slot of a fresh registration (0xB508), -1 otherwise.
	var bag_slot := -1
	## Its item, once asked for (0xB506).
	var item: ItemInstance = null

	func minutes_left(now: int) -> int:
		return maxi(ends - now, 0) / 60

## An item put on the registration page and not sent yet.
class Waiting:
	var bag_slot := -1
	var ref := 0
	var count := 1
	var price := 1
	var group := 0
	var item: ItemInstance = null

static func fee_of(price: int) -> int:
	return price / FEE_DIVISOR if price >= FEE_MIN_PRICE else 0

# --- requests ---------------------------------------------------------------------

static func _str(s: String) -> PackedByteArray:
	var b := s.to_utf8_buffer()
	var out := _u16(b.size())
	out.append_array(b)
	return out

static func _u16(v: int) -> PackedByteArray:
	var b := PackedByteArray([0, 0])
	b.encode_u16(0, v)
	return b

static func _u32(v: int) -> PackedByteArray:
	var b := PackedByteArray([0, 0, 0, 0])
	b.encode_u32(0, v)
	return b

static func _u64(v: int) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(8)
	b.encode_u64(0, v)
	return b

static func encode_detail(kind: int, seller: String, pid: int, ref: int) -> PackedByteArray:
	return PackedByteArray([kind]) + _str(seller) + _u32(pid) + _u32(ref)

static func encode_register(list: Array) -> PackedByteArray:
	var out := PackedByteArray([list.size()])
	for w in list:
		out.append((w as Waiting).bag_slot + BAG_OFFSET)
		out += _u32(w.count) + _u32(w.ref) + _u32(w.group) + _u64(w.price)
	return out

static func encode_take_back(pid: int = -1) -> PackedByteArray:
	return PackedByteArray([0]) if pid < 0 else PackedByteArray([1]) + _u32(pid)

static func encode_buy(e: Entry) -> PackedByteArray:
	return _str(e.seller) + _u32(e.pid) + _u32(e.ref)

static func encode_settle(pids: Array) -> PackedByteArray:
	var out := PackedByteArray([pids.size()])
	for p in pids:
		out += _u32(int(p))
	return out

static func encode_search(mode: int, page: int, group: int, degree: int, item_name: String) -> PackedByteArray:
	return PackedByteArray([mode, page]) + _u32(group) + PackedByteArray([degree]) + _str(item_name)

# --- answers ----------------------------------------------------------------------

## A cursor over a packet; `bad` once it ran past the end.
class Cursor:
	var data: PackedByteArray
	var at := 0
	var bad := false

	func _init(d: PackedByteArray, start: int = 0) -> void:
		data = d
		at = start

	func _take(n: int) -> int:
		if bad or at + n > data.size():
			bad = true
			return -1
		at += n
		return at - n

	func u8() -> int:
		var i := _take(1)
		return data[i] if i >= 0 else 0

	func u16() -> int:
		var i := _take(2)
		return data.decode_u16(i) if i >= 0 else 0

	func u32() -> int:
		var i := _take(4)
		return data.decode_u32(i) if i >= 0 else 0

	func u64() -> int:
		var i := _take(8)
		return data.decode_s64(i) if i >= 0 else 0

	func text() -> String:
		var n := u16()
		var i := _take(n)
		return data.slice(i, i + n).get_string_from_utf8() if i >= 0 else ""

	func item() -> ItemInstance:
		if bad:
			return null
		var r := ItemInstance.read_record(data, at)
		if r[0] == null:
			bad = true
			return null
		at = int(r[1])
		return r[0]

## The body of an answer after its result byte: {"code"} for a refusal, {}
## when it does not parse, else what `read` makes of it, with "code" 1.
static func _answer(data: PackedByteArray, read: Callable) -> Dictionary:
	if data.size() >= 3 and data[0] == 2:
		return {"code": data.decode_u16(1)}
	if data.size() < 1 or data[0] != 1:
		return {}
	var c := Cursor.new(data, 1)
	var d: Dictionary = read.call(c)
	if c.bad:
		return {}
	d["code"] = 1
	return d

static func decode_detail(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(c: Cursor) -> Dictionary:
		return {"kind": c.u8(), "seller": c.text(), "pid": c.u32(), "item": c.item()})

static func decode_close(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(_c: Cursor) -> Dictionary: return {})

static func decode_register(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(c: Cursor) -> Dictionary:
		var list: Array = []
		for i in c.u8():
			var e := Entry.new()
			e.bag_slot = c.u8() - BAG_OFFSET
			e.status = c.u8()
			e.pid = c.u32()
			e.ref = c.u32()
			e.deposit = c.u64()
			e.fee = c.u64()
			e.ends = c.u32()
			list.append(e)
		return {"entries": list})

static func decode_take_back(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(c: Cursor) -> Dictionary:
		var list: Array = []
		for i in c.u8():
			list.append({"pid": c.u32(), "slot": c.u8() - BAG_OFFSET, "item": c.item()})
		return {"items": list})

static func decode_buy(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(c: Cursor) -> Dictionary:
		return {"pid": c.u32(), "slot": c.u8() - BAG_OFFSET, "item": c.item()})

static func decode_settle(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(c: Cursor) -> Dictionary:
		var pids: Array = []
		for i in c.u8():
			pids.append(c.u32())
		return {"pids": pids})

static func decode_search(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(c: Cursor) -> Dictionary:
		var n := c.u8()
		var pages := c.u8()
		var list: Array = []
		for i in n:
			var e := Entry.new()
			e.pid = c.u32()
			e.seller = c.text()
			e.status = c.u8()
			e.ref = c.u32()
			e.count = c.u32()
			e.price = c.u64()
			e.ends = c.u32()
			list.append(e)
		return {"pages": pages, "entries": list})

static func decode_mine(data: PackedByteArray) -> Dictionary:
	return _answer(data, func(c: Cursor) -> Dictionary:
		var list: Array = []
		for i in c.u8():
			var e := Entry.new()
			e.pid = c.u32()
			e.status = c.u8()
			e.ref = c.u32()
			e.count = c.u32()
			e.price = c.u64()
			e.deposit = c.u64()
			e.fee = c.u64()
			e.ends = c.u32()
			list.append(e)
		return {"entries": list})

## 0x350D: an Array of {pid, ref, status, ends}, empty when it does not parse.
static func decode_notice(data: PackedByteArray) -> Array:
	var c := Cursor.new(data)
	var out: Array = []
	for i in c.u8():
		out.append({"pid": c.u32(), "ref": c.u32(), "status": c.u8(), "ends": c.u32()})
	return [] if c.bad else out

## 0x3530 / 0x3531 / 0x3532: {ref, seconds}; seconds -1 when none is sent.
static func decode_ticket(data: PackedByteArray) -> Dictionary:
	if data.size() < 4:
		return {}
	return {"ref": data.decode_u32(0), "seconds": data.decode_u32(4) if data.size() >= 8 else -1}

## A text of the client with its printf holes (%s, %d, %I64d, %lld) filled in order.
static func fill(text: String, args: Array) -> String:
	var out := ""
	var i := 0
	var k := 0
	while i < text.length():
		if text[i] == "%" and k < args.size():
			var hole := ""
			for h in ["%I64d", "%lld", "%d", "%s"]:
				if text.substr(i, h.length()) == h:
					hole = h
			if hole != "":
				out += str(args[k])
				k += 1
				i += hole.length()
				continue
		out += text[i]
		i += 1
	return out

## Any packet the server sends for the market: its dictionary, {} when it does
## not parse.
static func decode(op: int, data: PackedByteArray) -> Dictionary:
	match op:
		OP_DETAIL_RESULT:
			return decode_detail(data)
		OP_CLOSE_RESULT:
			return decode_close(data)
		OP_REGISTER_RESULT:
			return decode_register(data)
		OP_TAKE_BACK_RESULT:
			return decode_take_back(data)
		OP_BUY_RESULT:
			return decode_buy(data)
		OP_SETTLE_RESULT:
			return decode_settle(data)
		OP_SEARCH_RESULT:
			return decode_search(data)
		OP_MINE_RESULT:
			return decode_mine(data)
		OP_NOTICE:
			return {"entries": decode_notice(data)}
		OP_TICKET_BEGIN, OP_TICKET_TIME, OP_TICKET_END:
			return decode_ticket(data)
	return {}
