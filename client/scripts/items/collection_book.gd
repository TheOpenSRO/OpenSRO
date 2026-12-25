class_name CollectionBook
extends RefCounted

## Round 1095: the collection book's tables and what this character has filed.
## collectionbook_theme.txt: service, id, code, name, the title's and the
## description's text id, how many slots. collectionbook_item.txt: service,
## item, name, theme, the theme's number, slot (from 1), the story's text id,
## the picture.

const OP_BOOK := 0x00E1
const DIR := "server_dep\\silkroad\\textdata\\"
const THEME_TABLE := "collectionbook_theme.txt"
const ITEM_TABLE := "collectionbook_item.txt"

## In the file's order: {id, code, name, desc, slots}.
var themes: Array[Dictionary] = []
## Item code -> {code, theme (its id), slot, story, picture}.
var items := {}

func load_tables(archive) -> void:
	var texts := []
	for f in [THEME_TABLE, ITEM_TABLE]:
		var entry = ObjectLoader.find_file(archive, DIR + f) if archive != null else null
		texts.append(TextDecode.utf16(archive.read_file(entry)) if entry != null else "")
	parse(texts[0], texts[1])

func parse(theme_text: String, item_text: String) -> void:
	themes.clear()
	items.clear()
	var ids := {}
	for line in theme_text.split("\n"):
		var c := line.strip_edges(false).split("\t")
		if c.size() >= 7 and c[0] == "1":
			ids[c[2]] = int(c[1])
			themes.append({"id": int(c[1]), "code": c[2], "name": c[4], "desc": c[5], "slots": int(c[6])})
	for line in item_text.split("\n"):
		var c := line.strip_edges(false).split("\t")
		if c.size() >= 8 and c[0] == "1" and ids.has(c[3]):
			items[c[1]] = {"code": c[1], "theme": ids[c[3]], "slot": int(c[5]), "story": c[6], "picture": c[7].strip_edges()}

## A theme's talismans by slot.
func of_theme(id: int) -> Dictionary:
	var out := {}
	for code in items:
		if items[code]["theme"] == id:
			out[items[code]["slot"]] = items[code]
	return out

## What a character has filed: theme id -> {word of 32 slots: bits}, as the
## server tells it at the world's entry: {u32 count, count x {u32 theme, u32
## word, u32 bits}}.
static func decode(data: PackedByteArray) -> Dictionary:
	var out := {}
	if data.size() < 4:
		return out
	for i in mini(data.decode_u32(0), (data.size() - 4) / 12):
		var at := 4 + i * 12
		var words: Dictionary = out.get_or_add(int(data.decode_u32(at)), {})
		words[int(data.decode_u32(at + 4))] = int(data.decode_u32(at + 8))
	return out

static func filed(book: Dictionary, theme: int, slot: int) -> bool:
	return slot > 0 and (int((book.get(theme, {}) as Dictionary).get((slot - 1) >> 5, 0)) >> ((slot - 1) & 31)) & 1 == 1

static func file(book: Dictionary, theme: int, slot: int) -> void:
	if slot > 0:
		var words: Dictionary = book.get_or_add(theme, {})
		words[(slot - 1) >> 5] = int(words.get((slot - 1) >> 5, 0)) | (1 << ((slot - 1) & 31))

## A talisman's item types (3/3/12/5).
static func is_talisman(types: PackedInt32Array) -> bool:
	return types.size() >= 4 and types[0] == 3 and types[1] == 3 and types[2] == 12 and types[3] == 5
