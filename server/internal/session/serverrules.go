package session

// Round 904: the server's own rules from internal/settings -- the level
// minimums and per-action delays a private server usually offers, and the
// level cap. Each is read from settings.Get() where it is enforced, so a
// change made while the server runs applies to the next action. Defaults are
// off (0), so a server that sets none behaves as before.
//
// What the player is told (each rule's own call site says which):
//   - where the original has a message for the refusal, its code: the party
//     creator's 0x2c0a UIIT_MSG_PARTYERR_TOO_LOW_CREATOR_LEVEL, party
//     matching's 0x2c1e UIIT_MSG_PARTYMATCH_JOIN_ERROR_LEVEL, and the global
//     chatting item's level refusal, the item use's 0x186c
//     UIIT_MSG_STRGERR_HIGHER_LEVEL_REQUIRED_TO_USE_THISITEM (a global is an
//     item use; on OpenSRO's global opcode it is OpChatResult's
//     ChatErrLevelTooLow, which the client shows with that text);
//   - otherwise (the exchange and stall levels, every delay) OURS: the
//     request's reply carries a code outside every client table, which the
//     client shows nothing for, and OpServiceLine carries the line.

import (
	"fmt"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// The OURS refusal codes (outside every code the client's tables name, so
// the reply itself shows nothing and the service line says why).
const (
	RuleErrLevel uint16 = 0xf904 // below an operator's level minimum
	RuleErrDelay uint16 = 0xf905 // inside an operator's per-action delay
)

// advanceExp is leveldata.Table.Advance under the operator's level cap
// (settings.LevelCap; 0 is the table's own): every EXP gain goes through it.
func advanceExp(level int, exp, gained int64) (int, int64, int) {
	return levelTable.AdvanceCapped(level, exp, gained, settings.Get().LevelCap)
}

// belowLevel reports whether level is under a minimum (0 = none).
func belowLevel(level, min int) bool {
	return min > 0 && level < min
}

// The per-action delays' kinds.
type ruleAction int

const (
	actionGlobalChat ruleAction = iota
	actionExchange
	actionStall
	actionCount
)

func (a ruleAction) verb() string {
	switch a {
	case actionGlobalChat:
		return "send a global message"
	case actionExchange:
		return "request an exchange"
	case actionStall:
		return "open a stall"
	}
	return "do that"
}

func (a ruleAction) delay(s settings.Settings) time.Duration {
	switch a {
	case actionGlobalChat:
		return s.GlobalChatDelay
	case actionExchange:
		return s.ExchangeDelay
	case actionStall:
		return s.StallDelay
	}
	return 0
}

// ruleClock is the delays' clock (tests move it).
var ruleClock = time.Now

// lastActions is each character's last accepted action of each kind. It is
// in memory: a restart forgets it, a relog does not.
var lastActions = struct {
	mu sync.Mutex
	m  map[int64]*[actionCount]time.Time
}{m: map[int64]*[actionCount]time.Time{}}

// actionWait is how long characterID must still wait before a of its kind
// is taken again: 0 when it may act now (or no delay is set).
func actionWait(characterID int64, a ruleAction) time.Duration {
	d := a.delay(settings.Get())
	if d <= 0 {
		return 0
	}
	lastActions.mu.Lock()
	defer lastActions.mu.Unlock()
	t, ok := lastActions.m[characterID]
	if !ok || t[a].IsZero() {
		return 0
	}
	if left := t[a].Add(d).Sub(ruleClock()); left > 0 {
		return left
	}
	return 0
}

// actionDone records an accepted action of kind a.
func actionDone(characterID int64, a ruleAction) {
	lastActions.mu.Lock()
	defer lastActions.mu.Unlock()
	t, ok := lastActions.m[characterID]
	if !ok {
		t = new([actionCount]time.Time)
		lastActions.m[characterID] = t
	}
	t[a] = ruleClock()
}

// waitLine is the delay's refusal line (OURS): the seconds left, rounded up.
func waitLine(a ruleAction, left time.Duration) string {
	s := int((left + time.Second - 1) / time.Second)
	if s < 1 {
		s = 1
	}
	unit := "seconds"
	if s == 1 {
		unit = "second"
	}
	return fmt.Sprintf("You can %s again in %d %s.", a.verb(), s, unit)
}

// refuseWait tells sess its action is inside the delay and reports whether
// it was (the caller then sends its own reply with RuleErrDelay).
func refuseWait(sess *gateway.Session, characterID int64, a ruleAction) bool {
	left := actionWait(characterID, a)
	if left <= 0 {
		return false
	}
	serviceLine(sess, waitLine(a, left))
	return true
}

// levelLine is a level minimum's refusal line (OURS).
func levelLine(what string, min int) string {
	return fmt.Sprintf("You must be level %d or higher to %s.", min, what)
}
