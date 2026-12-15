package session

// Round 906 (OURS): the session layer's half of the control API
// (internal/control, docs/CONTROL_API.md): who is in the world, the counts,
// and the devices logged in. The API's kick, mute and bans go through the GM
// console's rules (gm.Deps with GMSessions), its notice through
// BroadcastNotice.

import (
	"sort"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/bot"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// ControlPlayers lists the characters in this process's world (the default
// hub and every game world's), by name: account, level, zone, region and
// position, address, device tag, when the account logged in and (round 907)
// the bot its client declared, if its bot state is on. A
// character playing on another process of a cluster is listed by that
// process.
func ControlPlayers(hub *world.Hub, online *OnlineAccounts) []control.Player {
	var out []control.Player
	for _, e := range allEntitiesAnywhere(hub) {
		if e.Session == nil {
			continue
		}
		p := control.Player{Name: e.Name, CharacterID: e.CharacterID, Level: e.Level, Zone: zoneLabelOf(e),
			Region: regionOf(e), X: e.Pos.X, Z: e.Pos.Z, Device: "-"}
		p.AccountID, _ = AuthenticatedAccountID(e.Session)
		p.Account, _ = AuthenticatedUsername(e.Session)
		if info, ok := online.Info(p.AccountID); ok {
			p.IP = info.IP
			p.Device = info.Device.Tag()
			if !info.Since.IsZero() {
				since := info.Since.UTC()
				p.ConnectedSince = &since
			}
		}
		if p.IP == "" && !e.Session.Remote() {
			p.IP = ipOf(e.Session.RemoteAddr())
		}
		if p.Device == "-" {
			if dev, ok := SessionDevice(e.Session); ok {
				p.Device = dev.Tag()
			}
		}
		if k := SessionBot(e.Session); k != bot.KindNone {
			p.Bot = k.String()
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// regionOf is the 16-bit region id e stands in, 0 when its zone has no
// frame (a dungeon, an instance).
func regionOf(e world.Entity) int {
	var ox, oy int
	switch fx, fy, ok := worldmap.FrameFor(e.Zone); {
	case e.Zone == worldmap.WorldBucket:
		ox, oy = worldmap.WorldOrigin[0], worldmap.WorldOrigin[1]
	case ok:
		ox, oy = fx, fy
	default:
		return 0
	}
	rx, ry, _, _ := worldmap.FromWorld(e.Pos.X, e.Pos.Z, ox, oy)
	return worldmap.RegionID(rx, ry)
}

// ControlCounts are the characters in the world and the accounts logged in.
func ControlCounts(hub *world.Hub, online *OnlineAccounts) (characters, accounts int) {
	if hub != nil {
		characters = hub.Count()
	}
	return characters, online.Count()
}

// ControlDeviceOwner is an account logged in with dev, and its in-world
// character's name when it has one in the world (a device ban's record).
func ControlDeviceOwner(hub *world.Hub, online *OnlineAccounts) func(dev device.ID) (string, int64, bool) {
	return func(dev device.ID) (string, int64, bool) {
		accs := online.OnDevice(dev)
		if len(accs) == 0 {
			return "", 0, false
		}
		sort.Slice(accs, func(i, j int) bool { return accs[i] < accs[j] })
		for _, acc := range accs {
			if sess, ok := online.Session(acc); ok && hub != nil {
				if e, in := hub.EntityBySession(sess.ID()); in {
					return e.Name, acc, true
				}
			}
		}
		return "", accs[0], true
	}
}
