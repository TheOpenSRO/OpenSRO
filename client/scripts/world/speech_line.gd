extends RefCounted

## Round 1169: what a player, a monster or an NPC says, over its head for ten
## seconds. READ from sro_client.exe unless marked:
##
## - The chat display (c:0x876810) hands lines of types 1, 3, 6 and 0xd to
##   the speaker's object (c:0x8770c9..0x8771a6 -> 0x9c77c0): the message
##   alone, without the name, in the line's own colour. The speaker is the
##   object of the line's id, or, for a line that has only a name, the first
##   object of that name that is no pet.
## - c:0x9c77c0: nothing over a player with a stall's booth (+0x78c). Else the
##   text goes into the plate item +0x474 -- the one a stall's title is drawn
##   in -- with its 0x40000000 box, and timer 10 is started anew at 10,000 ms;
##   when it ends (c:0x9ca2af) the item is emptied. A new line takes the old
##   one's place.
## - The item is 200 px wide at most (c:0x9d2ddc) and breaks at the letter
##   that would pass that, or at a line break (c:0x8b3910); a row is 14 px;
##   the rows start at the block's left edge and one box is behind them all
##   (c:0x8b48b0).
## - It is centred over the name's point (c:0x9d0d4d..0x9d0d78): half its
##   height plus 10 px up, over the 20 px the guild line's place takes
##   (c:0x9df0a3..0x9df0cd: a player out of a job suit, with guild names
##   on). It shows with the names switched off too, and within the names'
##   range.

const NODE := "Speech"
const SECONDS := 10.0
const WRAP_PX := 200.0
const ROW_PX := 14.0
const OVER_PX := 10.0
const GUILD_ROW_PX := 20.0
const RAISE_META := &"speech_raise_px"

## 0x8770c9..0x8770d7: the chat types that are spoken aloud.
const TYPES: Array[int] = [0x01, 0x03, 0x06, 0x0d]

## The labels up, {holder's instance id: [label, when it goes (ms)]}.
var _up := {}

## The rows `text` is drawn in: `width_of` gives a letter's width, `limit` the
## widest row.
static func rows(text: String, limit: float, width_of: Callable) -> PackedStringArray:
	var out := PackedStringArray()
	var row := ""
	var wide := 0.0
	for i in text.length():
		var c := text[i]
		if c == "\n":
			out.append(row)
			row = ""
			wide = 0.0
			continue
		var w := float(width_of.call(c))
		if wide + w > limit and row != "":
			out.append(row)
			row = ""
			wide = 0.0
		row += c
		wide += w
	out.append(row)
	return out

## How far over the name's point a block of `n` rows stands, in plate pixels.
static func raise_px(n: int, over_guild: bool) -> float:
	return (GUILD_ROW_PX if over_guild else 0.0) + ROW_PX * n * 0.5 + OVER_PX

## Places a laid out label over the name's point, whose plate is `name_plate`.
static func place(label: Label3D, name_plate: Label3D, n: int, over_guild: bool, fk: float) -> void:
	var px := raise_px(n, over_guild)
	label.offset.y = (name_plate.offset.y if name_plate != null else 0.0) + px * fk
	label.set_meta(RAISE_META, px)

## What the state bars over `holder` are lifted by: the text item moves the
## name's point up (c:0x9d0d72), and the bars are drawn from it after
## (c:0x9d0e06). The guild line's place counts without a text as well.
static func lift_of(holder: Node, over_guild: bool) -> float:
	for n in [NODE, &"StallTitle"]:
		var label := holder.get_node_or_null(NodePath(n))
		if label != null and label.has_meta(RAISE_META):
			return float(label.get_meta(RAISE_META))
	return GUILD_ROW_PX if over_guild else 0.0

## Sets `text` on a plate label as the item draws it: broken into rows, the
## rows 14 px apart, their left edges in line, the block centred. `fk` is the
## label's font pixels per pixel. Returns the number of rows.
static func lay(label: Label3D, text: String, fk: float) -> int:
	var font: Font = label.font if label.font != null else ThemeDB.fallback_font
	var size := label.font_size
	var width_of := func(c: String) -> float:
		return font.get_string_size(c, HORIZONTAL_ALIGNMENT_LEFT, -1, size).x
	var r := rows(text, WRAP_PX * fk, width_of)
	label.text = "\n".join(r)
	if r.size() < 2:
		label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		label.offset.x = 0.0
		label.remove_meta(NamePlates.BOX_ROWS_META)
		return 1
	var wide := 0.0
	for row in r:
		wide = maxf(wide, font.get_string_size(row, HORIZONTAL_ALIGNMENT_LEFT, -1, size).x)
	label.horizontal_alignment = HORIZONTAL_ALIGNMENT_LEFT
	label.offset.x = -wide * 0.5
	label.line_spacing = ROW_PX * fk - (font.get_ascent(size) + font.get_descent(size))
	label.set_meta(NamePlates.BOX_ROWS_META, Vector3(wide, r.size(), ROW_PX * fk))
	return r.size()

func label_of(holder: Node) -> Label3D:
	return holder.get_node_or_null(NODE) as Label3D

## `label` is up on `holder` from `now` (ms) for ten seconds.
func put(holder: Node3D, label: Label3D, now: int) -> void:
	take(holder)
	label.name = NODE
	holder.add_child(label)
	_up[holder.get_instance_id()] = [label, now + int(SECONDS * 1000.0)]

func take(holder: Node) -> void:
	_up.erase(holder.get_instance_id())
	var old := label_of(holder)
	if old != null:
		holder.remove_child(old)
		old.queue_free()

func any() -> bool:
	return not _up.is_empty()

## Takes down what has been up its time or stands over a stall, and keeps the
## rest at its name's height (a mount, a new shape). `stalls` answers whether
## a holder has a booth.
func step(now: int, stalls: Callable) -> void:
	for id in _up.keys():
		var label = _up[id][0]
		var holder: Node3D = null
		if is_instance_valid(label) and not (label as Node).is_queued_for_deletion():
			holder = (label as Node).get_parent() as Node3D
		if holder == null:
			_up.erase(id)
			continue
		if now >= int(_up[id][1]) or bool(stalls.call(holder)):
			take(holder)
			continue
		var plate := holder.get_node_or_null("Name") as Label3D
		if plate != null and not is_equal_approx((label as Label3D).position.y, plate.position.y):
			(label as Label3D).position.y = plate.position.y
