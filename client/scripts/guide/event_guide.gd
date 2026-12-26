class_name EventGuide
extends RefCounted

## Round 1157: the new player's guide, CEventGuideManager. A first time in the
## game -- the first login, the first step, a level, a skill point, an NPC --
## has a page of the Help window's Guide tab; the page is shown once per
## character. docs/protocol/event_guide.md has the reading.
##
## eventguidedata.txt (READ c:0x978140): service, name, note, kind, key (a
## quest's or an NPC's code for kinds 2 and 3, else a number), whether the page
## comes again although it was shown, page.
## gameguidedata.txt: service, id, name, whether it is a page, its chapter, the
## text's key, the caption's key.

signal page_due(page: int)
## The pages shown changed (the Guide tab's list).
signal changed

const TABLE := "server_dep\\silkroad\\textdata\\eventguidedata.txt"
const PAGES := "server_dep\\silkroad\\textdata\\gameguidedata.txt"

## The page ids' base: page 50001 is bit 0 (READ c:0x977140).
const BASE := 50000
const MAX_PAGES := 64

## {u64 bits} asked; {u8 1, u64 bits} or {u8 2, u16 code} answered; {u64 bits}
## every page shown, told when no bit is asked for (OURS).
const OP_SEEN := 0x70EA
const OP_SEEN_RESULT := 0xB0EA
const OP_STATE := 0x30EB

const LEVEL := 1
const QUEST := 2
const NPC := 3
const ITEM := 4
const STATE := 6
const ACTION := 7
const WINDOW := 8
const FIRST := 9

const ITEM_EQUIPMENT := 1
const ITEM_VEHICLE := 2

const STATE_BERSERK := 1
const STATE_HP := 2
const STATE_ABNORMAL := 3
const STATE_SKILL_POINTS := 4

const FIRST_LOGIN := 1
const FIRST_MOVE := 2
const FIRST_FIELD := 3
const FIRST_RETURN := 4
const FIRST_STALL := 5
const FIRST_GUARDIAN := 6

## The windows' ids of kind 8: GDR_PARTY and the academy's.
const WINDOWS := {"party": 72, "academy": 77}

## The towns, as regions x0, x1, z0, z1 (READ c:0x979160): not a field.
const TOWNS := [[0xa7, 0xa9, 0x61, 0x62], [0x4d, 0x50, 0x67, 0x6b], [0x6b, 0x6c, 0x6a, 0x6b],
	[0x86, 0x88, 0x5b, 0x5e], [0x98, 0x99, 0x66, 0x67]]

## The pages with another text for a European character (READ c:0x766340).
const EUROPE_TEXT := {"SRO_GGW_MENU_EVE_WELCOME": "SRO_GGW_EVE_WELCOME_EUROPE",
	"SRO_GGW_MENU_EVE_JOBCHOICE": "SRO_GGW_EVE_JOBCHOICE_EUROPE",
	"SRO_GGW_MENU_EVE_BANDIT": "SRO_GGW_EVE_BANDIT_EUROPE",
	"SRO_GGW_MENU_EVE_ACTION": "SRO_GGW_EVE_ACTION_EUROPE"}

## (op, payload) to the server.
var send := Callable()
## kind -> {key: [page, again]}.
var _rows := {}
## page -> [chapter, text key, caption key], in the table's order.
var _pages := {}
var _seen := 0
## Whether the server told the pages shown: until then none is due.
var known := false
var _state_asked := false
## The page asked for and not answered yet. OURS: one at a time; what happens
## meanwhile waits in `_waiting`.
var _asked := 0
var _waiting: Array = []
const MAX_WAITING := 8
## text key -> its English, read at the first page shown.
var _texts := {}
var _texts_read := false

func load_tables(archive) -> void:
	for path in [TABLE, PAGES]:
		var entry = ObjectLoader.find_file(archive, path) if archive != null else null
		if entry == null:
			continue
		var text := TextDecode.utf16(archive.read_file(entry))
		if path == TABLE:
			parse_rows(text)
		else:
			parse_pages(text)

func parse_rows(text: String) -> void:
	_rows.clear()
	for line in text.split("\n"):
		var c := line.strip_edges(false).split("\t")
		if c.size() < 7 or c[0].strip_edges() != "1":
			continue
		var kind := int(c[3])
		if not _rows.has(kind):
			_rows[kind] = {}
		var key := c[4].strip_edges()
		if not (_rows[kind] as Dictionary).has(key):
			_rows[kind][key] = [int(c[6]), int(c[5]) != 0]

func parse_pages(text: String) -> void:
	_pages.clear()
	for line in text.split("\n"):
		var c := line.strip_edges(false).split("\t")
		if c.size() >= 7 and c[0].strip_edges() == "1" and int(c[1]) > BASE and int(c[1]) <= BASE + MAX_PAGES:
			_pages[int(c[1])] = [int(c[4]), c[5].strip_edges(), c[6].strip_edges()]

const TEXT_LIST := "server_dep\\silkroad\\textdata\\texthelp.txt"
const TEXT_DIR := "server_dep\\silkroad\\textdata\\"
## texthelp's columns: service, a number that some archives lack, the key, the
## original, then the languages: English is the seventh after the key.
const TEXT_ENGLISH := 7
const TEXT_PREFIX := "SRO_GGW_"

## The pages' texts: texthelp.txt itself, or the files it lists.
func load_texts(archive) -> void:
	if _texts_read or archive == null:
		return
	_texts_read = true
	var list = ObjectLoader.find_file(archive, TEXT_LIST)
	if list == null:
		return
	var listed := TextDecode.utf16(archive.read_file(list))
	parse_texts(listed)
	if not _texts.is_empty():
		return
	for file in listed.split("\n", false):
		var entry = ObjectLoader.find_file(archive, TEXT_DIR + file.strip_edges().to_lower())
		if entry != null:
			parse_texts(TextDecode.utf16(archive.read_file(entry)))

## A record ends with CR LF; its texts may hold bare LFs.
func parse_texts(text: String) -> void:
	if not text.contains(TEXT_PREFIX):
		return
	for record in text.split("\r\n", false):
		if not record.contains(TEXT_PREFIX):
			continue
		var c := record.split("\t")
		var at := 1 if c.size() > 1 and c[1].begins_with(TEXT_PREFIX) else 2
		if c.size() > at + TEXT_ENGLISH and c[0].strip_edges() == "1" and c[at].begins_with(TEXT_PREFIX):
			var key := c[at].strip_edges()
			if not _texts.has(key):
				_texts[key] = c[at + TEXT_ENGLISH].strip_edges()

func text_of(key: String) -> String:
	return String(_texts.get(key, ""))

func row_count() -> int:
	var n := 0
	for k in _rows:
		n += (_rows[k] as Dictionary).size()
	return n

static func bit_of(page: int) -> int:
	return 1 << (page - BASE - 1) if page > BASE and page <= BASE + MAX_PAGES else 0

func is_seen(page: int) -> bool:
	return (_seen & bit_of(page)) != 0

## The pages shown so far, in the table's order (READ c:0x767730).
func seen_pages() -> Array:
	var out := []
	for page in _pages:
		if is_seen(page):
			out.append(page)
	return out

func chapter_of(page: int) -> int:
	return int(_pages[page][0]) if _pages.has(page) else 0

func caption_key(page: int) -> String:
	return String(_pages[page][2]) if _pages.has(page) else ""

func text_key(page: int, europe: bool) -> String:
	if not _pages.has(page):
		return ""
	return String(EUROPE_TEXT.get(_pages[page][2], _pages[page][1])) if europe else String(_pages[page][1])

## The page for the first of `keys` that has one to show, else 0 (READ
## c:0x979720, 0x979600): a page shown is not due again unless its row says so,
## and an item brings none before the first page of all (c:0x977040).
func page_for(kind: int, keys: Array) -> int:
	if kind == ITEM and _seen == 0:
		return 0
	var rows: Dictionary = _rows.get(kind, {})
	for key in keys:
		var row = rows.get(str(key))
		if row != null and (row[1] or not is_seen(row[0])):
			return row[0]
	return 0

## Something happened: asks the server to note the page due, if any.
func fire(kind: int, keys: Array) -> int:
	if not known:
		return 0
	if _asked != 0:
		if _waiting.size() < MAX_WAITING:
			_waiting.append([kind, keys])
		return 0
	var page := page_for(kind, keys)
	if bit_of(page) == 0 or not send.is_valid():
		return 0
	_asked = page
	var data := PackedByteArray()
	data.resize(8)
	data.encode_u64(0, bit_of(page))
	send.call(OP_SEEN, data)
	return page

## Asks which pages were shown. An older server does not answer, and then no
## page is ever due.
func ask_state() -> void:
	if known or _state_asked or not send.is_valid():
		return
	_state_asked = true
	var data := PackedByteArray()
	data.resize(8)
	send.call(OP_SEEN, data)

func busy() -> bool:
	return _asked != 0

func _next() -> void:
	while _asked == 0 and not _waiting.is_empty():
		var w: Array = _waiting.pop_front()
		fire(w[0], w[1])

## What a character's state brings, in the order it is asked (READ c:0x9794e0:
## five orbs, unspent skill points, HP at 99 % or below, an abnormal state).
static func state_keys(orbs: int, skill_points: int, hp: int, max_hp: int, abnormal: bool) -> Array:
	var out := []
	if orbs == 5:
		out.append(STATE_BERSERK)
	if skill_points != 0:
		out.append(STATE_SKILL_POINTS)
	if max_hp > 0 and float(hp) / float(max_hp) <= 0.99:
		out.append(STATE_HP)
	if abnormal:
		out.append(STATE_ABNORMAL)
	return out

## Whether a region is a field: every one but the towns, for kind 9's key 3.
static func is_field(region: Vector2i) -> bool:
	for t in TOWNS:
		if region.x >= t[0] and region.x <= t[1] and region.y >= t[2] and region.y <= t[3]:
			return false
	return true

## The key of kind 4 for an item, 0 for none (READ c:0x979360: worn equipment,
## and the scroll of a pet that is ridden). INFERRED: such a scroll by its code.
static func item_key(types: PackedInt32Array, code: String) -> int:
	if types.size() >= 2 and types[0] == 3 and types[1] == 1:
		return ITEM_EQUIPMENT
	return ITEM_VEHICLE if code.begins_with("ITEM_COS_C_") else 0

## The server's messages.
func handle(data: PackedByteArray, op: int) -> void:
	if op == OP_STATE and data.size() >= 8:
		_seen = data.decode_u64(0)
		known = true
		_asked = 0
		changed.emit()
	elif op == OP_SEEN_RESULT and data.size() >= 1:
		var asked := _asked
		_asked = 0
		if data[0] != 1 or data.size() < 9:
			# OURS: a refused page is not asked for again this session.
			_seen |= bit_of(asked)
			_next()
			return
		var bits := data.decode_u64(1)
		_seen |= bits
		changed.emit()
		for i in MAX_PAGES:
			if bits & (1 << i):
				page_due.emit(BASE + 1 + i)
		_next()

## Out of the world: nothing is known until the next entry asks.
func reset() -> void:
	known = false
	_state_asked = false
	_seen = 0
	_asked = 0
	_waiting.clear()
