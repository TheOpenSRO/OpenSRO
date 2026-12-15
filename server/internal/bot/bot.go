// Package bot is a client's declaration that a bot plays its session, and
// the operator's policy on that (round 907, OURS throughout;
// docs/protocol/bot_hello.md): the hello a bot sends, the answer the server
// gives, the kinds of bot and the three policies.
//
// It is whatever the client says. A bot that declares itself is known to the
// server and falls under the operator's policy; a bot that does not say so is
// not detected by this, and nothing here tries to. A client that is refused
// and plays on with its bot is such an undeclared bot.
package bot

import (
	"errors"
	"fmt"
)

// Version is the first byte of the hello and of the answer: the layouts
// below.
const Version = 1

// Size is the length of a hello and of an answer: three bytes each.
const Size = 3

// Kind is what kind of bot declares itself.
type Kind uint8

const (
	// KindNone is no bot: a session that declared none, or declared it off.
	// It is never on the wire in a hello the server reads.
	KindNone Kind = 0
	// KindExternal is a program of its own with no game client: it speaks
	// the wire itself.
	KindExternal Kind = 1
	// KindBesideClient is a program beside a running client, acting through
	// the client.
	KindBesideClient Kind = 2
	// KindBuiltin is the client's built-in bot.
	KindBuiltin Kind = 3
)

// Kinds are the kinds a hello may carry, in wire order.
var Kinds = []Kind{KindExternal, KindBesideClient, KindBuiltin}

// Valid reports whether k is a kind a hello may carry.
func (k Kind) Valid() bool { return k >= KindExternal && k <= KindBuiltin }

// String is the kind's name: what the login line logs after "bot=", the
// opensro_bots_online label, the GM console's and the control API's word.
// "-" is no bot.
func (k Kind) String() string {
	switch k {
	case KindNone:
		return "-"
	case KindExternal:
		return "external"
	case KindBesideClient:
		return "beside-client"
	case KindBuiltin:
		return "builtin"
	}
	return fmt.Sprintf("kind-%d", uint8(k))
}

// Verdict is the server's answer to one hello.
type Verdict uint8

const (
	// VerdictAccepted: the state is recorded.
	VerdictAccepted Verdict = 1
	// VerdictRefused: this server allows no bots.
	VerdictRefused Verdict = 2
	// VerdictBuiltinOnly: this server allows only the built-in bot.
	VerdictBuiltinOnly Verdict = 3
	// VerdictAddressLimit: too many bots from this address.
	VerdictAddressLimit Verdict = 4
)

// Accepted reports whether v is the acceptance.
func (v Verdict) Accepted() bool { return v == VerdictAccepted }

// Label is the verdict's name in a log line and in
// opensro_bot_hellos_total's label.
func (v Verdict) Label() string {
	switch v {
	case VerdictAccepted:
		return "accepted"
	case VerdictRefused:
		return "refused"
	case VerdictBuiltinOnly:
		return "builtin_only"
	case VerdictAddressLimit:
		return "address_limit"
	}
	return fmt.Sprintf("verdict-%d", uint8(v))
}

// Text is the verdict in words, for a tool that prints it.
func (v Verdict) Text() string {
	switch v {
	case VerdictAccepted:
		return "accepted"
	case VerdictRefused:
		return "refused: this server allows no bots"
	case VerdictBuiltinOnly:
		return "refused: this server allows only the built-in bot"
	case VerdictAddressLimit:
		return "refused: too many bots from this address"
	}
	return fmt.Sprintf("unknown verdict %d", uint8(v))
}

// Policy is the operator's setting (-bot-policy).
type Policy uint8

const (
	// PolicyAllowed: any declared bot is accepted. The default.
	PolicyAllowed Policy = 1
	// PolicyBuiltin: only the client's built-in bot is accepted.
	PolicyBuiltin Policy = 2
	// PolicyRefused: no declared bot is accepted.
	PolicyRefused Policy = 3
)

// The policies' names: -bot-policy's values and the control API's.
const (
	PolicyNameAllowed = "allowed"
	PolicyNameBuiltin = "builtin"
	PolicyNameRefused = "refused"
)

// String is the policy's name.
func (p Policy) String() string {
	switch p {
	case PolicyAllowed:
		return PolicyNameAllowed
	case PolicyBuiltin:
		return PolicyNameBuiltin
	case PolicyRefused:
		return PolicyNameRefused
	}
	return fmt.Sprintf("policy-%d", uint8(p))
}

// ParsePolicy reads a policy's name: allowed, builtin or refused.
func ParsePolicy(s string) (Policy, error) {
	switch s {
	case PolicyNameAllowed:
		return PolicyAllowed, nil
	case PolicyNameBuiltin:
		return PolicyBuiltin, nil
	case PolicyNameRefused:
		return PolicyRefused, nil
	}
	return 0, fmt.Errorf("bot policy %q: want %s, %s or %s", s, PolicyNameAllowed, PolicyNameBuiltin, PolicyNameRefused)
}

// Check is the policy's verdict on a bot of kind k turning on: accepted, or
// the refusal that names the policy. The per-address limit comes after it
// (the session layer's).
func (p Policy) Check(k Kind) Verdict {
	switch p {
	case PolicyRefused:
		return VerdictRefused
	case PolicyBuiltin:
		if k != KindBuiltin {
			return VerdictBuiltinOnly
		}
	}
	return VerdictAccepted
}

// Hello is what a client declares: a bot of Kind plays, or is about to play,
// this session (On), or no longer does.
type Hello struct {
	Kind Kind
	On   bool
}

// ErrVersion is DecodeHello's and DecodeAnswer's error for another version:
// the server ignores such a hello (a newer client on an older server is not
// a fault).
var ErrVersion = errors.New("bot: unknown version")

// EncodeHello is the hello's payload: u8 Version, u8 kind, u8 state (1 on,
// 0 off).
func EncodeHello(h Hello) []byte {
	state := byte(0)
	if h.On {
		state = 1
	}
	return []byte{Version, byte(h.Kind), state}
}

// DecodeHello reads a hello: exactly Size bytes, version 1, a kind of the
// list, a state of 0 or 1.
func DecodeHello(data []byte) (Hello, error) {
	if len(data) == 0 {
		return Hello{}, errors.New("bot: empty hello")
	}
	if data[0] != Version {
		return Hello{}, fmt.Errorf("%w %d", ErrVersion, data[0])
	}
	if len(data) != Size {
		return Hello{}, fmt.Errorf("bot: hello of %d bytes, want %d", len(data), Size)
	}
	k := Kind(data[1])
	if !k.Valid() {
		return Hello{}, fmt.Errorf("bot: hello with kind %d, want 1..3", data[1])
	}
	if data[2] > 1 {
		return Hello{}, fmt.Errorf("bot: hello with state %d, want 0 or 1", data[2])
	}
	return Hello{Kind: k, On: data[2] == 1}, nil
}

// Answer is the server's reply to one hello: its verdict, and the server's
// policy now, so the client can say it.
type Answer struct {
	Verdict Verdict
	Policy  Policy
}

// EncodeAnswer is the answer's payload: u8 Version, u8 verdict, u8 policy.
func EncodeAnswer(a Answer) []byte {
	return []byte{Version, byte(a.Verdict), byte(a.Policy)}
}

// DecodeAnswer reads an answer: exactly Size bytes, version 1, a verdict of
// 1..4, a policy of 1..3.
func DecodeAnswer(data []byte) (Answer, error) {
	if len(data) == 0 {
		return Answer{}, errors.New("bot: empty answer")
	}
	if data[0] != Version {
		return Answer{}, fmt.Errorf("%w %d", ErrVersion, data[0])
	}
	if len(data) != Size {
		return Answer{}, fmt.Errorf("bot: answer of %d bytes, want %d", len(data), Size)
	}
	if data[1] < byte(VerdictAccepted) || data[1] > byte(VerdictAddressLimit) {
		return Answer{}, fmt.Errorf("bot: answer with verdict %d, want 1..4", data[1])
	}
	if data[2] < byte(PolicyAllowed) || data[2] > byte(PolicyRefused) {
		return Answer{}, fmt.Errorf("bot: answer with policy %d, want 1..3", data[2])
	}
	return Answer{Verdict: Verdict(data[1]), Policy: Policy(data[2])}, nil
}
