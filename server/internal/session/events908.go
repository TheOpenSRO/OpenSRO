package session

// Round 908 (OURS): the session layer's events for the control API's feed
// (internal/events, GET /v1/events): who a player is, as the feed names
// them -- the account, the address and the device tag -- and the kicks the
// GM console and the control API make (GMSessions). Each rule publishes at
// its own refusal point: LoginService.Login, restricted (the chat and trade
// bans), refuseRule (round 904's minimums and delays), the stall's
// out-of-place leave.

import (
	"strconv"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// playerEvent is an event of kind for the player on sess: its account, its
// character's name, its address and its device tag (from the logged-in
// table when online, else from the session).
func playerEvent(kind, code string, sess *gateway.Session, online *OnlineAccounts, charName string) events.Event {
	e := events.Event{Kind: kind, Code: code, Character: charName}
	if sess == nil {
		return e
	}
	e.AccountID, _ = AuthenticatedAccountID(sess)
	e.Account, _ = AuthenticatedUsername(sess)
	if info, ok := online.Info(e.AccountID); ok && e.AccountID != 0 {
		e.IP = info.IP
		if !info.Device.IsZero() {
			e.Device = info.Device.Tag()
		}
	}
	if e.IP == "" && !sess.Remote() {
		e.IP = ipOf(sess.RemoteAddr())
	}
	if e.Device == "" {
		if dev, ok := SessionDevice(sess); ok {
			e.Device = dev.Tag()
		}
	}
	return e
}

// publishKicked is the kicked event for the connection sess, ended for why.
func publishKicked(sess *gateway.Session, online *OnlineAccounts, charName string, why events.Cause) {
	e := playerEvent(events.KindKicked, why.Code, sess, online, charName)
	e.By, e.Reason = why.By, why.Reason
	events.Publish(e)
}

// accountKey is a rate limit's key part for the player on sess: its account,
// else its connection.
func accountKey(sess *gateway.Session) string {
	if id, ok := AuthenticatedAccountID(sess); ok {
		return "a" + strconv.FormatInt(id, 10)
	}
	if sess == nil {
		return "-"
	}
	return "s" + strconv.FormatUint(sess.ID(), 10)
}
