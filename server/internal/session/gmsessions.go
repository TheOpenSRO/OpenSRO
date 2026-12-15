package session

import (
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// GMSessions is the GM console's hold on live connections (gm.Sessions,
// round 788): /ban ends an in-world character's, /block its account's. The
// connection is closed as a stale arrival's is (arrival_hold.go): the
// gateway's OnDisconnect then saves and removes the character as for any
// disconnect, and the client shows its own "disconnected" box -- retail's
// kicked player is sent nothing first either (INFERRED, RESEARCH section 2).
type GMSessions struct {
	Hub *world.Hub
	// Online finds an account at character select too; nil: only the world.
	Online *OnlineAccounts
}

// KickCharacter implements gm.Sessions. The name is matched exactly, then
// without case (OURS; retail's lookup by name is the game server's). The
// event feed gets a kicked event for why (round 908).
func (g GMSessions) KickCharacter(name string, why events.Cause) (string, bool) {
	e, ok := g.findCharacter(name)
	if !ok {
		return "", false
	}
	publishKicked(e.Session, g.Online, e.Name, why)
	_ = e.Session.Close()
	return e.Name, true
}

// findCharacter is the in-world character named name, exactly and then
// without case, with a session.
func (g GMSessions) findCharacter(name string) (world.Entity, bool) {
	if g.Hub == nil {
		return world.Entity{}, false
	}
	e, ok := findByNameCluster(g.Hub, name)
	if !ok {
		for _, x := range everyoneCluster(g.Hub) {
			if strings.EqualFold(x.Name, name) {
				e, ok = x, true
				break
			}
		}
	}
	if !ok || e.Session == nil {
		return world.Entity{}, false
	}
	return e, true
}

// CharacterDevice implements gm.DeviceControl (round 905): the in-world
// character's name, account and its login's device id -- the logged-in
// table's, which follows the login across processes, else its session's.
func (g GMSessions) CharacterDevice(name string) (string, int64, device.ID, bool) {
	e, ok := g.findCharacter(name)
	if !ok {
		return "", 0, device.ID{}, false
	}
	acc, _ := AuthenticatedAccountID(e.Session)
	dev, has := g.Online.Device(acc)
	if !has {
		dev, _ = SessionDevice(e.Session)
	}
	return e.Name, acc, dev, true
}

// DeviceAccounts implements gm.DeviceControl: the accounts logged in with
// dev now.
func (g GMSessions) DeviceAccounts(dev device.ID) []int64 {
	return g.Online.OnDevice(dev)
}

// KickAccount implements gm.Sessions; the event feed gets a kicked event
// for why (round 908), with the character's name when it is in the world.
func (g GMSessions) KickAccount(accountID int64, why events.Cause) bool {
	if sess, ok := g.Online.Session(accountID); ok {
		charName := ""
		if g.Hub != nil {
			if e, in := g.Hub.For(sess).EntityBySession(sess.ID()); in {
				charName = e.Name
			}
		}
		publishKicked(sess, g.Online, charName, why)
		_ = sess.Close()
		return true
	}
	if g.Hub == nil {
		return false
	}
	for _, e := range allEntitiesAnywhere(g.Hub) {
		if id, in := AuthenticatedAccountID(e.Session); in && id == accountID {
			publishKicked(e.Session, g.Online, e.Name, why)
			_ = e.Session.Close()
			return true
		}
	}
	return false
}
