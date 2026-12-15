// Package device is a client's device identity (round 905, OURS throughout;
// docs/protocol/device_id.md): an opaque 32-byte id a current client sends
// just before its login, and the device bans the server keeps against it.
//
// The id is a SHA-256 the client derives from a random value it made and
// stored once per server (the character lock's "remembered PC" token,
// client/scripts/ui/character_lock_device.gd). No hardware fact goes into it,
// so nothing about the machine can be read back out of it, and two servers
// see two unrelated ids for one PC. It is whatever the client says: an
// unmodified client reports it faithfully, a modified one reports anything.
// It raises the cost of running many accounts from one PC and of coming back
// after a ban; it does not prevent either.
package device

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Size is an id's length in bytes.
const Size = 32

// Version is the hello's first byte: the layout and the derivation below.
const Version = 1

// TagLen is how many hex characters of an id a log line or the GM console
// shows (the first 6 bytes): enough to tell devices apart in a log, short
// enough to read out.
const TagLen = 12

// domain is what the client hashes ahead of its token (FromToken).
const domain = "opensro-device-id-v1:"

// ID is a device id. The zero value is "no device": a client that sent none
// (an older OpenSRO client, or the original client on the retail listener).
type ID [Size]byte

// IsZero reports whether id is the zero id, "no device".
func (id ID) IsZero() bool { return id == ID{} }

// Hex is the id as 64 lower-case hex characters.
func (id ID) Hex() string { return hex.EncodeToString(id[:]) }

// Tag is the id's first TagLen hex characters, "-" for no device: what the
// login line logs and the GM console shows.
func (id ID) Tag() string {
	if id.IsZero() {
		return "-"
	}
	return id.Hex()[:TagLen]
}

// FromToken is the id a client derives from its per-server token: SHA-256 of
// "opensro-device-id-v1:" followed by the token's text (the client's token is
// 64 lower-case hex characters). One-way: the id does not give the token,
// which unlocks a remembered PC's character lock, away.
func FromToken(token string) ID {
	return ID(sha256.Sum256([]byte(domain + token)))
}

// ParseHex reads 64 hex characters (either case) as an id. The zero id is
// refused: it means "no device".
func ParseHex(s string) (ID, error) {
	b, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return ID{}, fmt.Errorf("device: %w", err)
	}
	if len(b) != Size {
		return ID{}, fmt.Errorf("device: %d bytes, want %d", len(b), Size)
	}
	id := ID(b)
	if id.IsZero() {
		return ID{}, errors.New("device: the zero id means no device")
	}
	return id, nil
}

// ErrVersion is DecodeHello's answer for a hello of another version: the
// server treats the connection as having no device (a newer client on an
// older server).
var ErrVersion = errors.New("device: unknown hello version")

// EncodeHello is the hello's payload: u8 Version, then the 32 bytes.
func EncodeHello(id ID) []byte {
	return append([]byte{Version}, id[:]...)
}

// DecodeHello reads a hello: exactly 1+Size bytes, version 1, not the zero
// id.
func DecodeHello(data []byte) (ID, error) {
	if len(data) == 0 {
		return ID{}, errors.New("device: empty hello")
	}
	if data[0] != Version {
		return ID{}, fmt.Errorf("%w %d", ErrVersion, data[0])
	}
	if len(data) != 1+Size {
		return ID{}, fmt.Errorf("device: hello of %d bytes, want %d", len(data), 1+Size)
	}
	id := ID(data[1:])
	if id.IsZero() {
		return ID{}, errors.New("device: the zero id means no device")
	}
	return id, nil
}
