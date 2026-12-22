extends RefCounted
class_name SceneScript

## Round 1034: a scene script's text (Media.pk2 script\q_script\<name>.txt),
## read into timed commands (READ, docs/protocol/scenes.md; the reader is
## c:0x52cdb0 / c:0x52d030). A line is `<seconds> S_<Command> <arguments>`;
## the time is kept as round(seconds * 1000) ms, `//` starts a comment, a
## quoted argument may hold spaces, and `#rand(a,b)` is a number drawn from
## [a, b) once, when the script is read. The commands run in time order,
## those of one time in the file's.
##
## OURS: the bounds (a file is data, not trusted), as IntroScript's.

const MAX_LINES := 10000
const MAX_TIME_MS := 3600000

class Command:
	var time_ms := 0
	var name := ""
	var args := PackedStringArray()

	func text(i: int) -> String:
		return args[i] if i < args.size() else ""

	func number(i: int) -> float:
		return IntroScript._wtof(text(i))

	func whole(i: int) -> int:
		return IntroScript._wtoi(text(i))

## The script's commands in the order they run. `rand` (() -> int) draws for
## `#rand`; the engine's own when invalid.
static func parse(bytes: PackedByteArray, rand: Callable = Callable()) -> Array[Command]:
	var out: Array[Command] = []
	var n := 0
	for raw in IntroScript.decode_text(bytes).split("\n"):
		n += 1
		if n > MAX_LINES:
			break
		var cmd := parse_line(raw, rand)
		if cmd != null:
			out.append(cmd)
	var order := range(out.size())
	order.sort_custom(func(a: int, b: int) -> bool:
		return out[a].time_ms < out[b].time_ms or (out[a].time_ms == out[b].time_ms and a < b))
	var sorted: Array[Command] = []
	for i in order:
		sorted.append(out[i])
	return sorted

static func parse_line(raw: String, rand: Callable = Callable()) -> Command:
	var line := raw.replace("\r", "")
	var cut := line.find("//")
	if cut >= 0:
		line = line.substr(0, cut)
	var tokens := split(fill_rand(line, rand))
	if tokens.size() < 2 or not tokens[1].begins_with("S_"):
		return null
	var cmd := Command.new()
	cmd.time_ms = roundi(IntroScript._wtof(tokens[0]) * 1000.0)
	if cmd.time_ms < 0 or cmd.time_ms > MAX_TIME_MS:
		return null
	cmd.name = tokens[1]
	cmd.args = tokens.slice(2)
	return cmd

## The words of a line: tabs and blanks part them, quotes hold one together.
static func split(line: String) -> PackedStringArray:
	var out := PackedStringArray()
	var parts := line.split("\"")
	for i in parts.size():
		if i % 2 == 1:
			out.append(parts[i])
		else:
			out.append_array(IntroScript.tokens_of(parts[i]))
	return out

## `#rand(a,b)` drawn: a + rand() % round(b - a), one decimal (READ).
static func fill_rand(line: String, rand: Callable = Callable()) -> String:
	var at := line.find("#rand(")
	while at >= 0:
		var end := line.find(")", at)
		if end < 0:
			break
		var ab := line.substr(at + 6, end - at - 6).split(",")
		var a := IntroScript._wtof(ab[0].strip_edges())
		var b := IntroScript._wtof(ab[1].strip_edges()) if ab.size() > 1 else a
		var span := maxi(roundi(b - a), 1)
		var draw: int = int(rand.call()) if rand.is_valid() else randi()
		line = line.substr(0, at) + "%0.1f" % (a + float(posmod(draw, span))) + line.substr(end + 1)
		at = line.find("#rand(")
	return line
