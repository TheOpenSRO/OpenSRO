extends RefCounted
class_name RtlText

## Text that runs from right to left (round 1298, Arabic). Godot shapes and
## orders a string drawn whole, in a Label or by draw_string; what draws letter
## by letter or puts pieces beside each other asks here first.
##
## READ in the current client: no window is mirrored for Arabic. Only its text
## parts ask for the direction: a text is ordered from right to left, the lines
## of a longer one end at its right edge. (A text list that makes its own scroll
## bar has it on the left there; our lists have their windows' bars, which stay.)

## Before a text that starts with other letters: it still runs right to left.
const MARK := "\u200f"

static func is_rtl_char(code: int) -> bool:
	return (code >= 0x0590 and code <= 0x08FF) or (code >= 0xFB1D and code <= 0xFDFF) \
		or (code >= 0xFE70 and code <= 0xFEFC) or code == 0x200F

## Whether `s` has a letter that runs from right to left.
static func any(s: String) -> bool:
	for i in s.length():
		var c := s.unicode_at(i)
		if c >= 0x0590 and is_rtl_char(c):
			return true
	return false

## Whether `s` as a whole runs from right to left: its first letter does.
static func runs_rtl(s: String) -> bool:
	for i in s.length():
		var c := s.unicode_at(i)
		if c >= 0x0590 and is_rtl_char(c):
			return true
		if (c >= 65 and c <= 90) or (c >= 97 and c <= 122) or (c >= 0xC0 and c < 0x0590) or c >= 0x3040:
			return false
	return false

## A text ready to be drawn: marked so that it runs right to left although it
## starts otherwise, its /commands kept whole.
static func marked(s: String) -> String:
	if not any(s):
		return s
	if s.contains("/"):
		s = _command.sub(s, LEFT_MARK + "/", true)
	return s if runs_rtl(s) else MARK + s

## Keeps the sign after it with the letters that run from left to right.
const LEFT_MARK := "\u200e"
## Made with the class: tables are read on worker threads too.
static var _command := RegEx.create_from_string("(?<![A-Za-z0-9/\\x{200E}])/(?=[A-Za-z])")

## A text of the game's Arabic column. About one in four of its round brackets were
## typed as they look, not as they are read (MEASURED: ")text(" 133 times,
## "(text)" 437): those are turned round.
static func of_table(s: String) -> String:
	if s.begins_with("<") or not any(s):
		return s
	for pair: String in ["()", "[]", "<>"]:
		var opens := s.find(pair[0])
		var closes := s.find(pair[1])
		if closes >= 0 and closes < opens and s.count(pair[0]) == s.count(pair[1]) and not (pair == "<>" and s.contains("</")):
			s = s.replace(pair[0], "\u0001").replace(pair[1], pair[0]).replace("\u0001", pair[1])
	return marked(s)

## `s` with what follows its letter `at` running from right to left by itself
## (round 1314): behind "Dora:" the words' own signs and Latin words stand where
## they do without a speaker in front.
static func turned_from(s: String, at: int) -> String:
	return s if at >= s.length() else s.left(at) + TURN + marked(s.substr(at)) + TURN_END

## A part that runs from right to left by itself, and its end.
const TURN := "\u2067"
const TURN_END := "\u2069"

## `s` without the marks, as it is typed.
static func plain(s: String) -> String:
	return s.replace(MARK, "").replace(LEFT_MARK, "").replace(TURN, "").replace(TURN_END, "")

## `s`'s width drawn whole.
static func width(font: Font, s: String, px: int) -> float:
	return font.get_string_size(s, HORIZONTAL_ALIGNMENT_LEFT, -1, px).x if font != null else 0.0
