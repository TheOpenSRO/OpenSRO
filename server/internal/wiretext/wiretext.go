// Package wiretext is the one way a text that came over a connection becomes
// a Go string (round 1313, OURS).
//
// A client can send any bytes where a text belongs. Unchecked they reach
// other players' screens, the logs and the database: PostgreSQL refuses a
// text that is not UTF-8 or holds a zero byte, a direction override shows a
// line back to front, an invisible character makes two names look like one,
// and a letter under hundreds of accents covers the screen. So every decoder
// reads its texts with String, which returns text that is safe everywhere;
// the package's census test finds a decoder that does not.
//
// Ordinary text of every language passes unchanged: Hangul, Arabic with its
// vowel signs and direction marks, emoji.
package wiretext

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxMarks is how many combining marks may follow one another. A pointed
// Arabic or Hebrew letter bears up to four.
const MaxMarks = 6

// String is a received text, cleaned.
func String(b []byte) string {
	if plainBytes(b) {
		return string(b)
	}
	return clean(string(b))
}

// Clean is s without what no text needs: bytes that are not UTF-8, control
// characters other than tab and line ends, invisible and direction-forcing
// characters, code points that are no characters, and marks beyond MaxMarks
// in a row. It is s itself when there is nothing to take out.
func Clean(s string) string {
	if plain(s) {
		return s
	}
	return clean(s)
}

// Line is Clean for a text of one line: line ends and tabs become spaces.
func Line(s string) string {
	s = Clean(s)
	if !strings.ContainsAny(s, "\r\n\t") {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		return r
	}, s)
}

// IsClean reports a text Clean would leave alone. What decides about rights,
// an account's name or a GM's command, is refused when it is not: whoever
// stands between the client and the server (a filter with a list of banned
// names) must have read the same name the server reads.
func IsClean(s string) bool { return Clean(s) == s }

// Cut is s, at most limit bytes of it, never ending inside a character.
func Cut(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:max(limit, 0)]
}

// CutRunes is s, at most limit characters of it.
func CutRunes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	n := 0
	for i := range s {
		if n == limit {
			return s[:i]
		}
		n++
	}
	return s
}

// Append adds s with its u16 length. A text the length cannot express is cut:
// a wrapped length would have the reader take the text for the fields after
// it.
func Append(out []byte, s string) []byte {
	s = Cut(s, math.MaxUint16)
	out = binary.LittleEndian.AppendUint16(out, uint16(len(s)))
	return append(out, s...)
}

// ForDatabase is s as PostgreSQL takes it: UTF-8 without a zero byte. It is
// the last guard, for a text that reached a query some other way; it changes
// nothing else.
func ForDatabase(s string) string {
	if utf8.ValidString(s) && strings.IndexByte(s, 0) < 0 {
		return s
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

func plainByte(c byte) bool {
	return c >= ' ' && c < 0x7f || c == '\n' || c == '\r' || c == '\t'
}

func plain(s string) bool {
	for i := 0; i < len(s); i++ {
		if !plainByte(s[i]) {
			return false
		}
	}
	return true
}

func plainBytes(b []byte) bool {
	for _, c := range b {
		if !plainByte(c) {
			return false
		}
	}
	return true
}

func clean(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	marks := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		if r == utf8.RuneError && n == 1 || refused(r) {
			continue
		}
		if r >= 0x300 && (unicode.In(r, unicode.Mn, unicode.Me) || joiner(r)) {
			if marks++; marks > MaxMarks {
				continue
			}
		} else {
			marks = 0
		}
		out.WriteRune(r)
	}
	return out.String()
}

// joiner is the invisible characters some scripts need: the (non-)joiners
// and the direction marks, which move no other character.
func joiner(r rune) bool { return r >= 0x200c && r <= 0x200f || r == 0x061c }

func refused(r rune) bool {
	switch {
	case r < 0x20:
		return r != '\n' && r != '\r' && r != '\t'
	case r < 0x7f:
		return false
	case r <= 0x9f, r == 0xad: // C1, the soft hyphen
		return true
	case r == 0x115f, r == 0x1160, r == 0x3164, r == 0xffa0: // the blank Hangul letters
		return true
	case r == 0x180e, r == 0x200b, r == 0xfeff: // no width
		return true
	case r >= 0x2028 && r <= 0x202e: // separators, embeddings, overrides
		return true
	case r >= 0x2060 && r <= 0x206f: // no width, isolates, old format codes
		return true
	case r >= 0xfdd0 && r <= 0xfdef, r&0xfffe == 0xfffe: // no characters
		return true
	case r >= 0xfff9 && r <= 0xfffb: // interlinear notes
		return true
	case r >= 0xe0000 && r <= 0xe0fff: // tags
		return true
	}
	return false
}
