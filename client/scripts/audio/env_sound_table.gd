extends RefCounted
class_name EnvSoundTable

## The zone -> music and ambient table, effectenvsnd.txt, and option.txt's
## title music (round 612). READ from sro_client.exe unless marked
## (audio_spec 2.1 and 6, sec_A A.1): the parser is the second half of
## CGEffSoundBody::vslot_008 (0xa75020).
##
## Media.pk2 server_dep\silkroad\textdata\effectenvsnd.txt, CP949, CRLF:
##   <1> ZoneName              opens a zone (a later duplicate REPLACES it)
##       "Jangan_Town.ogg" [n] the NEXT non-comment line: the zone's music,
##                             then a repeat count; 0 or absent is -1, loop
##                             for ever (no line in the data sets one)
##   <2> 낮 | 밤                day (CP949 B3 B7) or night (B9 E3) list
##   <3> "day_bird01.wav" a~b  an ambient entry, file under prim\snd\env\
## `//` and `/* */` are comments; tokens split on = " , space and tab. Any
## other `<2>` label or line token is an assert in retail; here it is one log
## line and skipped. Zone names are compared exactly (INFERRED
## case-sensitive, a std::map<std::string>).
## The resinfo\ copy is an older UTF-8 file with Korean zone names that the
## client does not load (INFERRED from its <2> byte compare).

const PATH := "server_dep\\silkroad\\textdata\\effectenvsnd.txt"
const OPTION_PATH := "config\\option.txt"
const ENV_PREFIX := "prim\\snd\\env\\"

## The CP949 day and night labels, as the Latin-1 text SoundTable.latin1
## makes of their bytes.
static var DAY_LABEL := String.chr(0xB3) + String.chr(0xB7)
static var NIGHT_LABEL := String.chr(0xB9) + String.chr(0xE3)

class Entry:
	var file: String = ""
	## `a~b`: seconds (INFERRED from the 2 s tick's arithmetic, AmbientBeds).
	## a == 0 is a looping bed.
	var a: int = 0
	var b: int = 0

class Zone:
	var name: String = ""
	var bgm: String = ""
	## Alternate town tracks in the comments next to the normal BGM.
	var event_tracks := {}
	## -1 = loop for ever.
	var repeat: int = -1
	var day: Array = []
	var night: Array = []

	func list_for(night_time: bool) -> Array:
		return night if night_time else day

## CP949 keys shared by the compact region and sound tables. Only the
## seasonal metadata needs a bridge to the sectioned pack's English names.
const EVENT_NAMES := {
	"c0e5bec8": "Jangan",
	"b5b7c8b2": "Donwhang",
	"c8a3c5ba": "Hotan",
	"c4dcbdbac5bac6bcb3ebc7c3": "Constantinople",
	"bbe7b8b6b8a3c4adc6ae": "Samarkand",
	"becbb7babbeab5e5b8aebec6": "Alexandria",
	"b9d9b1d7b4d9b5e5": "Baghdad",
}

## Only fill missing compact keys when the visible file is sectioned.
## A custom compact table remains a complete replacement.
static func parse(bytes: PackedByteArray, base: PackedByteArray = PackedByteArray()) -> Dictionary:
	var lines := SoundTable.text_lines(bytes, true)
	var sectioned := false
	for line in lines:
		if line.begins_with("<1>"):
			sectioned = true
			break
	if not sectioned:
		return _compact(lines)
	var zones := _sections(lines)
	if not base.is_empty() and base != bytes:
		var extra := _compact(SoundTable.text_lines(base))
		for hex_key: String in EVENT_NAMES:
			var key := hex_key.hex_decode().get_string_from_ascii()
			var legacy: Zone = zones.get(EVENT_NAMES[hex_key])
			if legacy != null and extra.has(key):
				extra[key].event_tracks = legacy.event_tracks.duplicate()
		zones.merge(extra, false)
	return zones

## MEASURED. One tab-separated row per sound. Column 1 is the same raw
## name as regioninfo.txt, including spaces. 0 begins a track, 1 and 2
## carry the day and night sounds. A repeated track replaces the record.
static func _compact(lines: PackedStringArray) -> Dictionary:
	var zones := {}
	for line in lines:
		if line.begins_with("//"):
			continue
		var fields := line.split("\t")
		if fields.size() != 4 or fields[0].is_empty():
			continue
		var file := String(_quoted(fields[2])[0])
		if file.is_empty():
			continue
		var key := fields[0]
		match fields[1]:
			"0":
				var zone := Zone.new()
				zone.name = key
				zone.bgm = file
				zones[key] = zone
			"1", "2":
				var zone: Zone = zones.get(key)
				if zone != null:
					zone.list_for(fields[1] == "2").append(_entry(file, fields[3]))
	return zones

static func _entry(file: String, interval: String) -> Entry:
	var entry := Entry.new()
	entry.file = file
	var span := interval.split("~")
	entry.a = SoundTable._atoi(span[0]) if span.size() > 0 else 0
	entry.b = SoundTable._atoi(span[1]) if span.size() > 1 else entry.a
	return entry

static func _sections(lines: PackedStringArray) -> Dictionary:
	var zones := {}
	var zone: Zone = null
	var want_bgm := false
	var list_index := -1
	for line in lines:
		if line.begins_with("//"):
			# OURS. Read only named seasonal alternatives in the BGM
			# section. The normal parser still ignores commented lines.
			if zone != null and list_index < 0:
				var alternative := String(_quoted(line)[0]).to_lower()
				if alternative.match("event_carol_??.ogg"):
					zone.event_tracks["christmas"] = alternative
				elif alternative == "halloween_bgm.ogg":
					zone.event_tracks["halloween"] = alternative
			continue
		if want_bgm:
			want_bgm = false
			var quoted := _quoted(line)
			if quoted[0] != "":
				zone.bgm = quoted[0]
				var rest := _tokens(quoted[1])
				var n := SoundTable._atoi(rest[0]) if rest.size() > 0 else 0
				zone.repeat = n if n != 0 else -1
				continue
			# No quoted name on the next line: the zone has no music; fall
			# through and read the line as an ordinary one.
		var tokens := _tokens(line)
		if tokens.is_empty():
			continue
		match tokens[0]:
			"<1>":
				zone = Zone.new()
				zone.name = tokens[1] if tokens.size() > 1 else ""
				zones[zone.name] = zone
				want_bgm = true
				list_index = -1
			"<2>":
				var label: String = tokens[1] if tokens.size() > 1 else ""
				if label == DAY_LABEL:
					list_index = 0
				elif label == NIGHT_LABEL:
					list_index = 1
				else:
					list_index = -1
					print("AUDIO: effectenvsnd <2> label %s is neither day nor night -- its entries are skipped" % label.to_utf8_buffer().hex_encode())
			"<3>":
				if zone == null or list_index < 0:
					continue
				var quoted := _quoted(line)
				if quoted[0] == "":
					continue
				var rest := _tokens(quoted[1])
				zone.list_for(list_index == 1).append(_entry(quoted[0], rest[0] if rest.size() > 0 else ""))
			_:
				pass
	return zones

## option.txt's `IntroBGM = "maintheme_cut.ogg"` (the title music; parsed by
## the exe at 0x84762d into CGame+0x8cc, READ), or "".
static func parse_intro_bgm(bytes: PackedByteArray) -> String:
	for line in SoundTable.text_lines(bytes):
		var tokens := _tokens(line)
		if tokens.size() >= 2 and tokens[0] == "IntroBGM":
			return tokens[1]
	return ""

## Splits on the tokenizer's delimiters: = " , space and tab.
static func _tokens(line: String) -> PackedStringArray:
	var t := line
	for sep in ["=", "\"", ",", "\t"]:
		t = t.replace(sep, " ")
	return t.split(" ", false)

## [the first "quoted" string on the line, the text after its closing quote].
## A file name with a space in it (ENV\bell towel 3.wav exists) stays whole.
static func _quoted(line: String) -> Array:
	var open := line.find("\"")
	if open < 0:
		return ["", line]
	var close := line.find("\"", open + 1)
	if close < 0:
		return [line.substr(open + 1).strip_edges(), ""]
	return [line.substr(open + 1, close - open - 1).strip_edges(), line.substr(close + 1)]
