package ctf

import (
	"encoding/binary"
	"time"
)

const (
	// OpRequest, sent with no body, signs up or, for one who has, takes the
	// name back (READ c:0x703767).
	OpRequest uint16 = 0x74B2
	// OpNews is everything the event tells a player (READ c:0x4f8890).
	OpNews uint16 = 0x34B1
)

// The byte the select reply carries for an NPC: what So-Ok's line offers
// (READ s:0x645790, c:0x6f8560).
const (
	MenuNone   uint8 = 0
	MenuJoin   uint8 = 1
	MenuCancel uint8 = 2
)

// Code is the second byte of a personal message that is one line of text.
type Code uint8

// The lines.
const (
	CodeDone       Code = 0    // signed up, or taken back: the client knows which
	CodeClosed     Code = 4    // UIIT_MSG_FLAGWAR_GAME_START_NOT_ENTER
	CodeLevel      Code = 5    // ..._GAME_JOIN_LEVEL_ERORR
	CodeTooFew     Code = 6    // ..._GAME_CANCEL
	CodeDoor       Code = 8    // ..._FLAGZONE_CANNOT_ENTER
	codeFlagOurs   Code = 9    // name
	CodeFlagTheirs Code = 0x0A //
	codeKey        Code = 0x0B // door, team, name
	CodeRevive     Code = 0x0C // the thirty seconds to the camp
	codeClock      Code = 0x0E // milliseconds played
	CodeDropped    Code = 0x0F
	codePlanted    Code = 0x10 // team, name
	CodeWin        Code = 0x11
	CodeBusy       Code = 0x12 // somebody is at that pole
	CodeUnfit      Code = 0x14 // ..._GAME_ENTERD_ERORR
	CodeLose       Code = 0x16
	CodeDraw       Code = 0x17
	CodeHidden     Code = 0x18
	// codeTeam is OURS: the player's own team, 0xff outside a match, and
	// whether the map has the event's doors. The
	// original's client has it from its own character record.
	codeTeam Code = 0xF0
)

const personal = 0xFF

func text(b []byte, s string) []byte {
	return append(binary.LittleEndian.AppendUint16(b, uint16(len(s))), s...)
}

// NewsSoon is the sign-up opening and its two reminders.
func NewsSoon(e Event) []byte {
	return []byte{map[Event]byte{SignUpOpens: 0x02, FiveLeft: 0x0D, OneLeft: 0x0E}[e]}
}

// NewsStarted is the matches being made, told to everybody.
func NewsStarted() []byte { return []byte{0x04} }

// NewsClosed takes the clock away.
func NewsClosed() []byte { return []byte{0x05} }

// NewsBegin is the monsters standing in world.
func NewsBegin(world uint16) []byte { return binary.LittleEndian.AppendUint16([]byte{0x08}, world) }

// NewsEnded is the match being over.
func NewsEnded() []byte { return []byte{0x09} }

// NewsWorking is the five seconds of player uid at a pole.
func NewsWorking(uid uint32) []byte { return binary.LittleEndian.AppendUint32([]byte{0x0A}, uid) }

// News is a line without values.
func News(c Code) []byte { return []byte{personal, byte(c)} }

// NewsFlagTaken is a flag taken, by one of the reader's own team or not.
func NewsFlagTaken(ours bool, name string) []byte {
	if !ours {
		return News(CodeFlagTheirs)
	}
	return text(News(codeFlagOurs), name)
}

// NewsKey is the key found and the team's door open.
func NewsKey(door uint32, team uint8, name string) []byte {
	return text(append(binary.LittleEndian.AppendUint32(News(codeKey), door), team), name)
}

// NewsPlanted is the flag on a team's pole.
func NewsPlanted(team uint8, name string) []byte { return text(append(News(codePlanted), team), name) }

// NewsClock is how long the match has been played.
func NewsClock(played time.Duration) []byte {
	return binary.LittleEndian.AppendUint32(News(codeClock), uint32(max(played, 0)/time.Millisecond))
}

// TeamNone is no team.
const TeamNone uint8 = 0xFF

// NewsTeam is the reader's own team (OURS), on this event's map with its two
// locked doors.
func NewsTeam(team uint8) []byte { return append(News(codeTeam), team, 1) }

// NewsTeamElsewhere is NewsTeam in a match without them, the battle arena's.
func NewsTeamElsewhere(team uint8) []byte { return append(News(codeTeam), team, 0) }
