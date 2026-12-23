package arena

import (
	"encoding/binary"
	"errors"
	"time"
)

// The arena's two messages (READ c:0x89f860, c:0x89c940, s:0x669350).
const (
	// OpRequest signs up, {u8 1, u8 kind, u8 goal} and, for a guild, the uids
	// of the members who come along, or takes the name back, {u8 2} alone.
	OpRequest uint16 = 0x74D3
	// OpNews is everything the arena tells a player.
	OpNews uint16 = 0x34D2
)

// The request's actions.
const (
	ActionJoin   uint8 = 1
	ActionCancel uint8 = 2
)

// Refusal is why a sign-up, a cancel or an entry failed.
type Refusal uint8

// The refusals, with the client's text of each (c:0x89c940).
const (
	RefuseNone      Refusal = 0
	RefuseAlready   Refusal = 2    // UIIT_MGS_ARENA_ALREADY_JOIN_ERR
	RefuseUnknown   Refusal = 3    // UIIT_MGS_ARENA_UNKNOWN_USER
	RefuseClosed    Refusal = 4    // UIIT_MGS_ARENA_CANT_PARTICIPATE_RIGHT_NOW
	RefuseLevel     Refusal = 5    // UIIT_MSG_FLAGWAR_GAME_JOIN_LEVEL_ERORR
	RefuseTooFew    Refusal = 6    // UIIT_MSG_FLAGWAR_GAME_CANCEL
	RefuseEntry     Refusal = 8    // UIIT_MGS_ARENA_ENTRANCE_FAIL
	RefusePlace     Refusal = 9    // UIIT_MSG_ARENA_GAME_ENTERD_ERORR
	RefuseParty     Refusal = 0x0B // UIIT_MGS_ARENA_CANT_PARTICIPATE_ENTRANCE_CONDITION_PARTY
	RefuseGuild     Refusal = 0x0C // ..._GUILD
	RefuseCondition Refusal = 0x0D // UIIT_MGS_ARENA_CANT_PARTICIPATE_ENTRANCE_CONDITION
	RefusePartySize Refusal = 0x0E
	RefuseGuildSize Refusal = 0x0F
)

// The news' first byte.
const (
	newsSignUp    = 2
	newsClosed    = 3
	newsStart     = 4
	newsEnded     = 5
	newsBegin     = 8
	newsResult    = 9
	newsFive      = 0x0D
	newsOne       = 0x0E
	newsReminder  = 0x0F
	newsPersonal  = 0xFF
	subPoints     = 0x40
	subBoard      = 0x41
	subFlagOurs   = 0x80
	subFlagTheirs = 0x81
	subPlacing    = 0x82
	subDropped    = 0x83
	subInstalled  = 0x84
	subBeingTaken = 0x85
	subBeingSet   = 0x86
	subSafeZone   = 0x87
	subFlagScore  = 0x88
	subHasFlag    = 0x89
	subClock      = 0xF0
	subRevive     = 0xF1
	subBagFull    = 0xF2
)

var errShort = errors.New("arena: short request")

// Request is a decoded OpRequest.
type Request struct {
	Action uint8
	Kind   Kind
	Goal   Goal
	Guests []uint32
}

// DecodeRequest reads an OpRequest.
func DecodeRequest(b []byte) (Request, error) {
	if len(b) > 0 && b[0] == ActionCancel {
		return Request{Action: ActionCancel}, nil
	}
	if len(b) < 3 {
		return Request{}, errShort
	}
	r := Request{Action: b[0], Kind: Kind(b[1]), Goal: Goal(b[2])}
	for b = b[3:]; len(b) >= 4 && len(r.Guests) < MaxGuildNames; b = b[4:] {
		r.Guests = append(r.Guests, binary.LittleEndian.Uint32(b))
	}
	return r, nil
}

// EncodeRequest is the inverse, for tests and bots.
func EncodeRequest(r Request) []byte {
	if r.Action == ActionCancel {
		return []byte{ActionCancel}
	}
	b := []byte{r.Action, byte(r.Kind), byte(r.Goal)}
	for _, id := range r.Guests {
		b = binary.LittleEndian.AppendUint32(b, id)
	}
	return b
}

func kindWord(what byte, k Kind, goals uint16) []byte {
	return binary.LittleEndian.AppendUint16([]byte{what, byte(k)}, goals)
}

func millis(d time.Duration) uint32 { return uint32(max(0, d.Milliseconds())) }

func name(b []byte, s string) []byte {
	return append(binary.LittleEndian.AppendUint16(b, uint16(len(s))), s...)
}

func personal(sub byte) []byte { return []byte{newsPersonal, sub} }

func twoWords(b []byte, x, y int) []byte {
	return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(b, uint32(x)), uint32(y))
}

// NewsSignUp says the sign-up for k is open; goals are the goal bits.
func NewsSignUp(k Kind, goals uint16) []byte { return kindWord(newsSignUp, k, goals) }

// NewsReminder says it still is.
func NewsReminder(k Kind, goals uint16) []byte { return kindWord(newsReminder, k, goals) }

// NewsClosed says it closed.
func NewsClosed(k Kind, goals uint16) []byte { return kindWord(newsClosed, k, goals) }

// NewsSoon warns of the match: five minutes ahead, or one.
func NewsSoon(k Kind, goals uint16, five bool) []byte {
	if five {
		return kindWord(newsFive, k, goals)
	}
	return kindWord(newsOne, k, goals)
}

// NewsStart sends a player to the match: ten seconds more.
func NewsStart(k Kind, g Goal) []byte { return []byte{newsStart, byte(k), byte(g)} }

// NewsBegin starts play, with what is left on the clock.
func NewsBegin(left time.Duration) []byte {
	return binary.LittleEndian.AppendUint32([]byte{newsBegin}, millis(left))
}

// NewsEnded closes the match for a player.
func NewsEnded(k Kind) []byte { return []byte{newsEnded, byte(k)} }

// NewsResult is a player's result and reward.
func NewsResult(k Kind, o Outcome, coins int, skillExp int64) []byte {
	return binary.LittleEndian.AppendUint32([]byte{newsResult, byte(k), byte(o), byte(coins)}, uint32(skillExp))
}

// NewsDone says a request went through.
func NewsDone(action uint8, k Kind) []byte { return append(personal(0), action, byte(k)) }

// NewsRefused says why it did not.
func NewsRefused(r Refusal) []byte { return personal(byte(r)) }

// NewsPoints is a player's own points as they come in.
func NewsPoints(n int) []byte {
	return binary.LittleEndian.AppendUint32(personal(subPoints), uint32(n))
}

// NewsClock is the match clock.
func NewsClock(total, elapsed time.Duration, k Kind, g Goal) []byte {
	b := binary.LittleEndian.AppendUint32(personal(subClock), millis(total))
	return append(binary.LittleEndian.AppendUint32(b, millis(elapsed)), byte(k), byte(g))
}

// NewsRevive says the dead stand up in ten seconds.
func NewsRevive() []byte { return personal(subRevive) }

// NewsBagFull says there was no room for the coins.
func NewsBagFull() []byte { return personal(subBagFull) }

// Named is a board row with its player's name.
type Named struct {
	Team   uint8
	Name   string
	Points int
}

// NewsBoard is the score board.
func NewsBoard(total [2]int, rows []Named) []byte {
	rows = rows[:min(len(rows), BoardRows)]
	b := append(twoWords(personal(subBoard), total[0], total[1]), byte(len(rows)))
	for _, r := range rows {
		b = binary.LittleEndian.AppendUint32(name(append(b, r.Team), r.Name), uint32(r.Points))
	}
	return b
}

// NewsFlagScore is the flag match's score.
func NewsFlagScore(a, b int) []byte { return twoWords(personal(subFlagScore), a, b) }

// NewsFlagTaken says who has a flag: a team mate by name, or the other side.
func NewsFlagTaken(ours bool, who string) []byte {
	if ours {
		return name(personal(subFlagOurs), who)
	}
	return personal(subFlagTheirs)
}

// NewsPlacing starts the five-second bar of taking or setting a flag.
func NewsPlacing() []byte { return personal(subPlacing) }

// NewsDropped says a carried flag fell to the ground.
func NewsDropped() []byte { return personal(subDropped) }

// NewsInstalled says who set a team's flag.
func NewsInstalled(team uint8, who string) []byte {
	return name(append(personal(subInstalled), team), who)
}

// NewsBeingTaken says another player is already at this flag, NewsBeingSet
// that another is already at this pole.
func NewsBeingTaken() []byte { return personal(subBeingTaken) }

// NewsBeingSet: see NewsBeingTaken.
func NewsBeingSet() []byte { return personal(subBeingSet) }

// NewsSafeZone refuses a flag in a safe zone.
func NewsSafeZone() []byte { return personal(subSafeZone) }

// NewsHasFlag refuses a second flag.
func NewsHasFlag() []byte { return personal(subHasFlag) }

// The manager's menu word beside the goal bits: the number of the kind whose
// sign-up is open, MenuNone for none (s:0x667760, s:0x6682a0), or, for a
// character on a list, MenuSignedUp alone (s:0x669dd0).
const (
	MenuNone     uint16 = 4
	MenuSignedUp uint16 = 0x8000
)
