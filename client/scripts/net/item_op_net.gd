extends RefCounted
class_name ItemOpNet

## The retail item operation (round 728, after its review), mirroring
## server/internal/session/itemop.go. READ: the client's serializer
## c:0x7923a0 and record parser c:0x87eb50 (docs/rounds/r728_review.md, "The
## retail layouts"). Bag slots on the wire are the bag index + 13.
##
##   0x7034 type 0 (split):   u8 src, u8 dst, u16 count
##   0x7034 type 9 (sell):    u8 src, u16 count, u32 NPC uid
##   0x7034 type 2 (deposit): u8 src, u8 dst (warehouse), u32 NPC uid
##   0x7168 (buy back):       u32 NPC uid, u8 index (0 = the oldest)
##   0x7034 type 7 (drop):    u8 src (round 893: the whole stack on the ground)
##   0x7034 type 0x0A (drop gold): u64 amount
##   0xB034: u8 1, u8 type, the record -- or u8 2, u16 code
##   0xB168: u8 2, u16 code (a buy back's failure; success is 0xB034 0x22)
##
## The other item moves stay on OpenSRO's own messages for now.

const OP_MOVE := 0x7034
const OP_MOVE_RESULT := 0xB034
const OP_BUYBACK := 0x7168
const OP_BUYBACK_FAIL := 0xB168

const TYPE_BAG_TO_BAG := 0
const TYPE_DEPOSIT := 2
const TYPE_SELL := 9
const TYPE_BUYBACK := 0x22
## Round 893: a bag slot's whole stack, and gold, put down on the ground.
## MEASURED: 0x7034 `07 18` answered `01 07 18`; `0a` + u64 1 answered `01 0a`
## + the same u64. READ: the world's drop asks first (CGInterface::vslot_028
## c:0x78abe0, UIIT_MSG_DROP_WARNING_1/2); the bag's gold button with no
## warehouse open is purpose 9 (c:0x6b2e74 -> c:0x6b2620), whose OK sends
## 0x825f50(0x46, 0, amount) = type 0x0A, only for an amount above 0
## (c:0x6b4a26, c:0x6b4b51).
const TYPE_DROP_ITEM := 7
const TYPE_DROP_GOLD := 0x0A
## Round 869: an item the server took from the bag (the Dimension hole spent
## by its use: 0xB034 {01, 0x0F, slot + 13, 02}, MEASURED). READ: the parser
## NetProcessInInner::FUN_0087eb50's case 0x0f (with 0x16) reads u8 +3 (the
## slot) and, for a plain reply, u8 +8 (2 here); the apply FUN_0087ba20's
## case 0x0f takes the item out of that slot. Not an answer to a request of
## this client's: no pending item operation is taken by it.
const TYPE_ITEM_TAKEN := 0x0F
const BAG_OFFSET := 13
## The sell result's book byte when the sale was not booked.
const NOT_BOOKED := 0xFF

## The refusal codes the client shows a line for, and the line (READ:
## r728_review.md F10 and the deposit's 0x180f).
const ERR_NOT_ENOUGH_GOLD := 0x180f
const ERR_BAG_FULL := 0x1807
const ERR_NO_SUCH_ENTRY := 0x18d3
const ERROR_TEXT := {
	0x180f: "UIIT_MSG_STRGERR_NOT_ENOUGH_GOLD",
	0x1807: "UIIT_MSG_STRGERR_INVENTORY_FULL",
	0x18d3: "UIIT_MSG_ERROR_RE_BUY_OBJECT_CANT",
	0x183b: "UIIT_MSG_STRGERR_CANNOT_DEAL_AT_SHOP",
	0x1843: "UIIT_MSG_STRGERR_INVALID_TARGET_STORAGE",
	# Round 893, the drop's (s:0x4b2ab0 0x1838 for CanDrop 0, MEASURED as
	# this line; s:0x5264e0 0x186d for a worn slot; s:0x526b00 0x1829 for
	# no amount, the storage switch's own line, error_text.gd).
	0x1838: "UIIT_MSG_STRGERR_CANNOT_BE_DROPPED",
	0x186d: "UIIT_MSG_STRGERR_CANT_DROP_EQUIPED_ITEM_DIRECTLY",
	0x1829: "UIIT_MSG_STRGERR_SPECIFY_POSITIVE_NUMBER_ONLY",
}

static func encode_split(src: int, dst: int, count: int) -> PackedByteArray:
	var out := PackedByteArray([TYPE_BAG_TO_BAG, src + BAG_OFFSET, dst + BAG_OFFSET, 0, 0])
	out.encode_u16(3, count)
	return out

static func encode_sell(src: int, count: int, npc: int) -> PackedByteArray:
	var out := PackedByteArray([TYPE_SELL, src + BAG_OFFSET, 0, 0, 0, 0, 0, 0])
	out.encode_u16(2, count)
	out.encode_u32(4, npc)
	return out

static func encode_deposit(src: int, dst: int, npc: int) -> PackedByteArray:
	var out := PackedByteArray([TYPE_DEPOSIT, src + BAG_OFFSET, dst, 0, 0, 0, 0])
	out.encode_u32(3, npc)
	return out

## Round 893: drops bag slot src's whole stack (0x7034 type 7).
static func encode_drop_item(src: int) -> PackedByteArray:
	return PackedByteArray([TYPE_DROP_ITEM, src + BAG_OFFSET])

## Round 893: drops amount gold (0x7034 type 0x0A, a signed 64-bit amount).
static func encode_drop_gold(amount: int) -> PackedByteArray:
	var out := PackedByteArray([TYPE_DROP_GOLD, 0, 0, 0, 0, 0, 0, 0, 0])
	out.encode_s64(1, amount)
	return out

static func encode_buyback(npc: int, index: int) -> PackedByteArray:
	var out := PackedByteArray([0, 0, 0, 0, index])
	out.encode_u32(0, npc)
	return out

## A decoded 0xB034 (or 0xB168): ok, the type, and the record's fields --
## "src", "dst" (bag indexes, the +13 removed, except a deposit's warehouse
## "dst"), "count", "npc", "book", "index"; or "code" on a failure. Empty
## when truncated.
static func decode_result(data: PackedByteArray) -> Dictionary:
	if data.size() < 1:
		return {}
	if data[0] != 1:
		return {"ok": false, "code": data.decode_u16(1) if data.size() >= 3 else 0}
	if data.size() < 2:
		return {}
	var t: int = data[1]
	var r := {"ok": true, "type": t}
	match t:
		TYPE_BAG_TO_BAG:
			if data.size() < 6:
				return {}
			r["src"] = data[2] - BAG_OFFSET
			r["dst"] = data[3] - BAG_OFFSET
			r["count"] = data.decode_u16(4)
		TYPE_SELL:
			if data.size() < 10:
				return {}
			r["src"] = data[2] - BAG_OFFSET
			r["count"] = data.decode_u16(3)
			r["npc"] = data.decode_u32(5)
			r["book"] = data[9]
		TYPE_ITEM_TAKEN:
			if data.size() < 4:
				return {}
			r["src"] = data[2] - BAG_OFFSET
			r["reason"] = data[3]
		TYPE_DEPOSIT:
			if data.size() < 4:
				return {}
			r["src"] = data[2] - BAG_OFFSET
			r["dst"] = data[3]
		TYPE_BUYBACK:
			if data.size() < 6:
				return {}
			r["dst"] = data[2] - BAG_OFFSET
			r["index"] = data[3]
			r["count"] = data.decode_u16(4)
		TYPE_DROP_ITEM:
			if data.size() < 3:
				return {}
			r["src"] = data[2] - BAG_OFFSET
		TYPE_DROP_GOLD:
			if data.size() < 10:
				return {}
			r["amount"] = data.decode_s64(2)
	return r

## The client's buy-back list (c:0x78d900, READ): on a booked sale -- the
## result's book byte not 0xFF -- the oldest entry is dropped when five are
## held and the sold item appended at the back. `book` is the list of
## {"item_id", "quantity", "inst"} dictionaries, oldest first (`inst` the sold
## ItemInstance, null when the client has none); returns it changed.
static func book_sale(book: Array, item_id: int, quantity: int, book_byte: int, inst: Object = null) -> Array:
	if book_byte == NOT_BOOKED:
		return book
	var out := book.duplicate()
	if out.size() > 4:
		out.pop_front()
	out.append({"item_id": item_id, "quantity": quantity, "inst": inst})
	return out

## Whether a sale of this item is never booked (gs:0x6b2950 / 0x61b820,
## READ): TypeID 3/3/8 unless bionic, any 3/2/x, 3/1/13, or a CodeName
## starting ITEM_QNO, ITEM_QTUTORIAL, ITEM_QSP, ITEM_QCX, ITEM_ETC_E,
## SN_ITEM_EVENT, or equal to SN_ITEM_ETC_TAIWAN_50000_GOLD. The Ctrl+sell
## warning (UIIT_MSG_CANNOT_BUYBACK_ITEM_SELL) asks for these.
static func never_booked(type_ids: Array, bionic: bool, code_name: String) -> bool:
	if type_ids.size() >= 3 and int(type_ids[0]) == 3:
		var t2 := int(type_ids[1])
		var t3 := int(type_ids[2])
		if (t2 == 3 and t3 == 8 and not bionic) or t2 == 2 or (t2 == 1 and t3 == 13):
			return true
	if code_name == "SN_ITEM_ETC_TAIWAN_50000_GOLD":
		return true
	for p in ["ITEM_QNO", "ITEM_QTUTORIAL", "ITEM_QSP", "ITEM_QCX", "ITEM_ETC_E", "SN_ITEM_EVENT"]:
		if code_name.begins_with(p):
			return true
	return false

# --- Round 910 (OURS): the request read back -----------------------------------
# The bot bridge (docs/protocol/bot_bridge.md) takes a program's requests in
# the layouts above and carries each out through the client's own functions;
# nothing is forwarded. A decoder answers {} for a payload that is not exactly
# the encoder's.

## 0x7034 read back: {"type"} and, for the two forms the bot bridge takes,
## TYPE_SELL {"src", "count", "npc"} (8 bytes) and TYPE_DEPOSIT {"src",
## "dst", "npc"} (7 bytes); src is the bag index (the wire's slot less
## BAG_OFFSET). {} for an empty payload or one of those two of another size.
static func decode_move_request(data: PackedByteArray) -> Dictionary:
	if data.is_empty():
		return {}
	var type := int(data[0])
	match type:
		TYPE_SELL:
			if data.size() != 8 or int(data[1]) < BAG_OFFSET:
				return {}
			return {"type": type, "src": int(data[1]) - BAG_OFFSET, "count": int(data.decode_u16(2)), "npc": int(data.decode_u32(4))}
		TYPE_DEPOSIT:
			if data.size() != 7 or int(data[1]) < BAG_OFFSET:
				return {}
			return {"type": type, "src": int(data[1]) - BAG_OFFSET, "dst": int(data[2]), "npc": int(data.decode_u32(3))}
	return {"type": type}
