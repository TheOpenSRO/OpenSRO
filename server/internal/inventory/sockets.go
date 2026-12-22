package inventory

import "encoding/binary"

// The sockets of an equipment item (round 1036, docs/protocol/alchemy.md
// "Sockets"). READ: they are the binding options of type 1, one row per hole,
// keyed by the hole's number (AQ_BindOptionWithItem; the client's reader
// c:0x8bb070 keeps three of them at +0x74, eight bytes each). A row exists
// once its hole is made; an empty hole's option is 0, a filled one's is the
// skill the stone gave, with the skill's level and the stone's own ref id.

// MaxSockets is how many holes one item can have (READ, the client's three).
const MaxSockets = 3

// Socket is one hole. The zero value is a hole that has not been made.
type Socket struct {
	Made   bool
	Level  uint8  // the option's level in its group, 0 while empty
	Option uint32 // the skill the stone gives, 0 while empty
	Stone  uint32 // the stone's ref id, 0 while empty
}

// Filled reports whether a stone sits in the hole.
func (s Socket) Filled() bool { return s.Made && s.Option != 0 }

// Sockets are an item's holes by number.
type Sockets [MaxSockets]Socket

// Count is how many holes have been made.
func (s Sockets) Count() int {
	n := 0
	for _, h := range s {
		if h.Made {
			n++
		}
	}
	return n
}

// socketSize is one stored hole: number, level, option, stone.
const socketSize = 1 + 1 + 4 + 4

// EncodeSockets is the `sockets` column: the made holes, socketSize bytes
// each, little-endian. An item with none is the empty string, which is what
// every row from before the column holds.
func EncodeSockets(s Sockets) []byte {
	out := []byte{}
	for i, h := range s {
		if !h.Made {
			continue
		}
		out = append(out, byte(i), h.Level)
		out = binary.LittleEndian.AppendUint32(out, h.Option)
		out = binary.LittleEndian.AppendUint32(out, h.Stone)
	}
	return out
}

// DecodeSockets reads EncodeSockets' bytes; a hole number past the last is
// skipped.
func DecodeSockets(b []byte) Sockets {
	var s Sockets
	for ; len(b) >= socketSize; b = b[socketSize:] {
		if int(b[0]) >= MaxSockets {
			continue
		}
		s[b[0]] = Socket{Made: true, Level: b[1],
			Option: binary.LittleEndian.Uint32(b[2:]), Stone: binary.LittleEndian.Uint32(b[6:])}
	}
	return s
}
