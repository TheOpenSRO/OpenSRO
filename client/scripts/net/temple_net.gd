extends RefCounted
class_name TempleNet

## Round 1145: the Job Temple's reputation on the wire
## (docs/protocol/job_temple.md; READ c:0x89a310, c:0x89a4c0, c:0x89a540). The
## server's twin is internal/temple.

const OP_BOARD := 0x74DF
const OP_BOARD_ACK := 0xB4DF
const OP_POINTS := 0x74E0
const OP_POINTS_ACK := 0xB4E0
const OP_ICON := 0x34E1
## Round 1173, OURS: the two sides' players inside, for the desert gates.
const OP_SIDES := 0x00CC        # client -> server, empty
const OP_SIDES_RESULT := 0x00CD # server -> client: u16 merchants and hunters, u16 thieves
## Fewer players than this and the gates say nothing (READ c:0x700d9c).
const SIDES_FROM := 30
## Seth's gate's line (c:0x6fac20).
const SETH_KEY := "UIIT_STT_EGYPT_SHRINE_SETH_ENTRANCE_NUMBER"

const TEMPLES := 2
const SIDE_NOBODY := 0
const SIDE_MERCHANT_HUNTERS := 1
const SIDE_THIEVES := 2
const SIDE_ALL := 3
## The one refusal the client has a line for: the other side's associate
## (c:0x89a310: category 0xd, 0x1c26).
const REFUSE_SIDE := 1
const REFUSE_SIDE_CODE := 0x1c26

const _BOARD_ROW := 17

## The window asked for at an associate.
static func encode_npc(uid: int) -> PackedByteArray:
	var out := PackedByteArray([0, 0, 0, 0, 0])
	out.encode_u32(1, uid)
	return out

## The window asked for by the icon.
static func encode_icon() -> PackedByteArray:
	return PackedByteArray([1])

## [merchants and hunters, thieves], [] for other bytes.
static func decode_sides(data: PackedByteArray) -> Array:
	return [data.decode_u16(0), data.decode_u16(2)] if data.size() == 4 else []

## The desert gates' two lines (READ c:0x700d9c..0x700e40): the merchants' and
## hunters' share in whole per cent, cut off, and the thieves' the rest of 100.
static func side_lines(merchant_hunters: int, thieves: int, text: Callable) -> PackedStringArray:
	var all := merchant_hunters + thieves
	if all < SIDES_FROM:
		return PackedStringArray()
	@warning_ignore("integer_division")
	var share := merchant_hunters * 100 / all
	return PackedStringArray([
		"%s / %s %d%%" % [text.call("UIIT_PAG_COMPANY_MERCHANT"), text.call("UIIT_PAG_COMPANY_HENTER"), share],
		"%s %d%%" % [text.call("UIIT_PAG_COMPANY_THIEF"), 100 - share]])

## The lines of Seth's gate: a blank and "inside / most" ([] with no count).
static func seth_lines(reply: Dictionary, text: Callable) -> Array:
	if int(reply.get("inside", -1)) < 0:
		return []
	var fmt := String(text.call(SETH_KEY))
	if fmt.count("%d") != 2:
		return []
	return [{"text": "", "colour": Color.WHITE, "bold": false},
		{"text": fmt % [int(reply["inside"]), int(reply["most"])], "colour": GameWorldNet.GATE_NOTE_COLOUR, "bold": false}]

## {"temples": [{side, last, next, merchant_hunters, thieves}]} with the times
## as [month, day, hour, minute], {"refused": n}, or {} for bytes that are
## neither.
static func decode_board(data: PackedByteArray) -> Dictionary:
	if data.size() == 2 and data[0] == 1:
		return {"refused": int(data[1])}
	if data.size() != 1 + TEMPLES * _BOARD_ROW or data[0] != 0:
		return {}
	var out: Array = []
	for i in TEMPLES:
		var p := 1 + i * _BOARD_ROW
		out.append({"side": int(data[p]), "last": decode_times(data, p + 1)[0], "next": decode_times(data, p + 1)[1],
			"merchant_hunters": data.decode_u32(p + 9), "thieves": data.decode_u32(p + 13)})
	return {"temples": out}

## The last and the next opening at `p`, each [month, day, hour, minute].
static func decode_times(data: PackedByteArray, p: int) -> Array:
	return [Array(data.slice(p, p + 4)), Array(data.slice(p + 4, p + 8))]

## [[merchants' and hunters', thieves'], ...], [] for other bytes.
static func decode_points(data: PackedByteArray) -> Array:
	if data.size() != TEMPLES * 8:
		return []
	return range(TEMPLES).map(func(i: int) -> Array: return [data.decode_u32(i * 8), data.decode_u32(i * 8 + 4)])
