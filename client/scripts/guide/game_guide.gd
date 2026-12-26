class_name GameGuide
extends RefCounted

## Round 1158: the chapters of the Help window's Help and Quest tabs
## (gameguidedata.txt, CIFGGMenu's lists). docs/protocol/event_guide.md has the
## reading. A row is a chapter (column 3 is 0) or a page of the chapter column
## 4 names; a page past 100000 is a quest's, whose code column 7 has.

const TABLE := "server_dep\\silkroad\\textdata\\gameguidedata.txt"
## Chapters below are the Help tab's, from QUEST_FIRST on the Quest tab's
## (READ c:0x7675a0, c:0x7678d0); the event guide's lies between.
const HELP_END := 50000
const QUEST_FIRST := 100000

## Quests this many levels above the character are listed (READ c:0x7678d0: the
## level + 10 handed to c:0x93fef0).
const LEVELS_AHEAD := 10
## Listed only once the character has their level (READ c:0x93fef0): a prefix
## and single quests.
const AT_LEVEL_PREFIX := "QSP"
const AT_LEVEL := ["QNO_TRADE_CH_SPECIAL2_1", "QNO_TRADE_WC_SPECIAL2_1", "QNO_TRADE_TK_SPECIAL_1",
	"QNO_TRADE_RM_SPECIAL_1", "QNO_TRADE_AM_SPECIAL_1", "QNO_CH_HWAN_1_1", "QNO_EU_HWAN_1_1",
	"QNO_CH_HWAN_2_1", "QNO_EU_HWAN_2_1"]
## The one quest that any of the quests before it opens; the others need all
## (READ c:0x7678d0).
const ANY_BEFORE := "QSP_KT_EXINVENTORY_3"

## READ c:0x7678d0's four: the character's own level, above it, below it, done.
const COLOR_DUE := Color8(0xff, 0xd9, 0x53)
const COLOR_AHEAD := Color8(0xfd, 0x3b, 0x3b)
const COLOR_OPEN := Color8(0xff, 0xff, 0xff)
const COLOR_DONE := Color8(0x99, 0x99, 0x99)

class Slot:
	var id := 0
	var parent := 0
	var text := ""
	var caption := ""
	var quest := ""

## Chapters in the table's order, and each one's pages.
var chapters: Array[Slot] = []
var _pages := {}

func load_table(archive) -> void:
	var entry = ObjectLoader.find_file(archive, TABLE) if archive != null else null
	if entry != null:
		parse(TextDecode.utf16(archive.read_file(entry)))

func parse(source: String) -> void:
	chapters.clear()
	_pages.clear()
	for line in source.split("\n"):
		var c := line.strip_edges(false).split("\t")
		if c.size() < 7 or not c[0].strip_edges() in ["0", "1"]:
			continue
		# OURS: a quest's page out of service is kept, and shown when the quest
		# table has the quest. An archive whose guide is of another release than
		# its quests has the pages of its own quests switched off (MEASURED).
		var off := c[0].strip_edges() == "0"
		if off and (int(c[1]) < QUEST_FIRST or int(c[3]) == 0):
			continue
		var s := Slot.new()
		s.id = int(c[1])
		s.text = c[5].strip_edges()
		s.caption = c[6].strip_edges()
		s.quest = c[7].strip_edges() if c.size() > 7 else ""
		if int(c[3]) == 0:
			chapters.append(s)
			continue
		s.parent = int(c[4])
		if not _pages.has(s.parent):
			_pages[s.parent] = []
		(_pages[s.parent] as Array).append(s)

func help_chapters() -> Array:
	return chapters.filter(func(s: Slot) -> bool: return s.id < HELP_END)

func quest_chapters() -> Array:
	return chapters.filter(func(s: Slot) -> bool: return s.id >= QUEST_FIRST)

func pages_of(chapter: int) -> Array:
	return _pages.get(chapter, [])

## Whether the Quest tab lists `q`: one the character has taken, or one within
## its levels whose quests before it are done (READ c:0x7678d0, c:0x93fef0).
static func lists(q: QuestTables.Quest, level: int, active: Dictionary, done: Dictionary) -> bool:
	if active.has(q.id):
		return true
	if q.level > level + LEVELS_AHEAD:
		return false
	if q.level > level and (q.code.begins_with(AT_LEVEL_PREFIX) or q.code in AT_LEVEL):
		return false
	if q.needs.is_empty():
		return true
	var had := 0
	for id in q.needs:
		if done.has(id):
			had += 1
	return had > 0 if q.code == ANY_BEFORE else had == q.needs.size()

static func color_of(q: QuestTables.Quest, level: int, done: Dictionary) -> Color:
	if done.has(q.id):
		return COLOR_DONE
	if q.level == level or (q.level == 0 and level == 1):
		return COLOR_DUE
	return COLOR_AHEAD if q.level > level else COLOR_OPEN
