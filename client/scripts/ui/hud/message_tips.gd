class_name MessageTips
extends RefCounted

## Round 1094: the guide messages (READ c:0x789820's timer of 60000 ms, option
## +0x00; c:0x814120, 0x813f90): once a minute one of messagetipdata.txt's
## hints, drawn at random among those for the character's race and level, as a
## guide line of the system window.
## Columns: service, id, race (0 Chinese, 1 European, 3 both), the lowest and
## the highest level, a kind nothing reads, the text's id.

const TABLE := "server_dep\\silkroad\\textdata\\messagetipdata.txt"
const EVERY_SECONDS := 60.0
const BOTH := 3

var _rows: Array = []

func load_table(archive) -> void:
	var entry = ObjectLoader.find_file(archive, TABLE) if archive != null else null
	if entry != null:
		parse(TextDecode.utf16(archive.read_file(entry)))

func parse(text: String) -> void:
	_rows.clear()
	for line in text.split("\n"):
		var c := line.strip_edges(false).split("\t")
		if c.size() >= 7 and c[0] == "1":
			_rows.append([int(c[2]), int(c[3]), int(c[4]), c[6].strip_edges()])

## The text ids for a character.
func ids_for(race: int, level: int) -> Array:
	var out := []
	for r in _rows:
		if (r[0] == BOTH or r[0] == race) and level >= r[1] and level <= r[2]:
			out.append(r[3])
	return out

func pick(race: int, level: int) -> String:
	var ids := ids_for(race, level)
	return "" if ids.is_empty() else String(ids[randi() % ids.size()])
