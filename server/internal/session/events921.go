package session

// Round 921 (OURS): the game's facts in the event feed (internal/events,
// docs/CONTROL_API.md "The kinds"), each published at the one place the
// game decides it: a unique's spawn and death (uniquenotice.go), a player
// killed by a player (jobpvp.go pvpApplyBy), an exchange dealt (exchange.go
// approve), a stall sale (stall.go sellFor), a reinforce that reaches a plus
// (alchemy.go), and a level-up message (combat_levelup.go announceLevelUp).
// The game holds no opinion about any of them: no ranking, no reward, no
// rate limit. A tool reads them and keeps its own rules.

import (
	"context"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// DefaultEventsPlusMin is -events-plus-min's default: plus_reached is
// published for a successful reinforce to this plus or higher.
const DefaultEventsPlusMin = 5

var eventsPlusMin atomic.Int32

func init() { eventsPlusMin.Store(DefaultEventsPlusMin) }

// SetEventsPlusMin sets the lowest plus a successful reinforce publishes
// plus_reached for (cmd/server's -events-plus-min).
func SetEventsPlusMin(n int) { eventsPlusMin.Store(int32(n)) }

// The pvp_kill codes: the death's cause as the death path settles it
// (ResolveDeathCause's order, s:0x4e6590; jobpvp.go pvpApplyBy).
const (
	// PvPKillFreePvP: killed by a cape enemy (Free PvP, cause 2).
	PvPKillFreePvP = "free_pvp"
	// PvPKillJob: a job death (trader, thief, hunter; cause 1).
	PvPKillJob = "job"
	// PvPKillWar: killed by a member of a guild at war (cause 5).
	PvPKillWar = "guild_war"
	// PvPKillMurder: any other player kill, a murder (PK, cause 3).
	PvPKillMurder = "murder"
)

// regionIDAt is the 16-bit region id of a point in a zone's frame, 0 when the
// zone has no frame (a dungeon, an instance). Round 927: worldmap.LocalOf's
// region, the dungeon's left at 0 as round 921 reported it.
func regionIDAt(zone string, x, z float64) int {
	if l, ok := worldmap.LocalOf(zone, "", x, 0, z); ok && !worldmap.IsDungeonRegion(l.Region) {
		return l.Region
	}
	return 0
}

// eventLocal is a point in hub's zone as the control API's "local" (round
// 927): worldmap.LocalOf, what PATCH /v1/characters/{name} takes back as its
// position. nil inside an instance (the write sends a character into the
// open world only) and for a zone with no frame; no y when hasY is false
// (a field monster's height is the client's terrain, not kept here).
func eventLocal(hub *world.Hub, zone string, x, y, z float64, hasY bool) *worldmap.Local {
	if instanceOf(hub) != nil {
		return nil
	}
	l, ok := worldmap.LocalOf(zone, "", x, y, z)
	if !ok {
		return nil
	}
	if !hasY {
		l.Y = nil
	}
	return &l
}

// playerLocal is a player's eventLocal, in the hub its session is in.
func playerLocal(e world.Entity) *worldmap.Local {
	return eventLocal(sessionHub(e.Session), e.Zone, e.Pos.X, e.Pos.Y, e.Pos.Z, true)
}

// monsterLocal is a monster's eventLocal: its height only where it stands
// on a surface the server knows (combat.Monster.HasHeight).
func monsterLocal(hub *world.Hub, m combat.Monster) *worldmap.Local {
	return eventLocal(hub, m.Zone, m.X, m.Y, m.Z, m.HasHeight)
}

// whoOf is a character in an event: its name, and its account when the
// character is in the world here.
func whoOf(hub *world.Hub, characterID int64) events.Who {
	if e, ok := entityOf(hub, characterID); ok {
		return whoOfEntity(e)
	}
	return events.Who{}
}

func whoOfEntity(e world.Entity) events.Who {
	w := events.Who{Character: e.Name}
	if e.Session != nil {
		w.Account, _ = AuthenticatedUsername(e.Session)
	}
	return w
}

// whoOfID is whoOf with the character store for one not in the world (the
// stall network's seller): the name only.
func whoOfID(ctx context.Context, hub *world.Hub, chars character.Store, characterID int64) events.Who {
	if w := whoOf(hub, characterID); w.Character != "" {
		return w
	}
	if chars != nil {
		if c, err := chars.GetByID(ctx, characterID); err == nil && c != nil {
			return events.Who{Character: c.Name}
		}
	}
	return events.Who{}
}

// itemOf is an item in an event, by the item table's code name.
func itemOf(ctx context.Context, items ItemLookup, itemID int64, count int, inst inventory.Instance) events.Item {
	it := events.Item{ID: itemID, Plus: int(inst.OptLevel), Count: count}
	if items != nil {
		if ref, err := items.GetItem(ctx, itemID); err == nil && ref != nil {
			it.Code = ref.CodeName
		}
	}
	return it
}

func eventMonster(m combat.Monster) *events.Monster {
	return &events.Monster{ID: m.ID, RefID: m.RefObjID, Code: m.CodeName, Name: m.Name}
}

// publishUniqueSpawned is a unique's appearance (code: nest for a nest's
// hatch, gm for the console's spawn).
func publishUniqueSpawned(hub *world.Hub, m combat.Monster, fromNest bool) {
	code := "gm"
	if fromNest {
		code = "nest"
	}
	e := events.Event{Kind: events.KindUniqueSpawned, Code: code, Monster: eventMonster(m)}
	e.SetPos(m.Zone, regionIDAt(m.Zone, m.X, m.Z), m.X, m.Z)
	e.Local = monsterLocal(hub, m)
	events.Publish(e)
}

// publishUniqueKilled is a unique's death: code kill with the killer the
// notice names (UniqueKiller), its party and whether the party took the
// kill; no_killer when no player on the damage list is left in the world;
// gm for a console /kill that no player struck.
func publishUniqueKilled(hub *world.Hub, parties *party.Hub, m combat.Monster, killer int64, haveKiller bool, code string) {
	e := events.Event{Kind: events.KindUniqueKilled, Code: code, Monster: eventMonster(m)}
	e.SetPos(m.Zone, regionIDAt(m.Zone, m.X, m.Z), m.X, m.Z)
	e.Local = monsterLocal(hub, m)
	if haveKiller {
		w := whoOf(hub, killer)
		if w.Character == "" {
			w.Character = UnknownKiller
		}
		e.Killer = &w
		took := false
		if parties != nil {
			if pt, in := parties.Get(killer); in && pt != nil && len(pt.Members) > 1 {
				for _, mb := range pt.Members {
					e.Party = append(e.Party, mb.Name)
				}
				took = partyGroupOf(parties)(killer) != 0
			}
		}
		e.PartyKill = &took
	}
	events.Publish(e)
}

// publishPvPKill is a player killed by a player.
func publishPvPKill(killer, victim world.Entity, code string, victimMurderer bool) {
	k, v := whoOfEntity(killer), whoOfEntity(victim)
	e := events.Event{Kind: events.KindPvPKill, Code: code, Killer: &k, Victim: &v}
	e.SetPos(victim.Zone, regionIDAt(victim.Zone, victim.Pos.X, victim.Pos.Z), victim.Pos.X, victim.Pos.Z)
	// Round 927: the victim's point, else the killer's (one in a place a
	// write cannot send a character to).
	if e.Local = playerLocal(victim); e.Local == nil {
		e.Local = playerLocal(killer)
	}
	if victimMurderer {
		e.Action = "victim_murderer"
	}
	events.Publish(e)
}

// publishLevelUp is one level-up message: from and to (a gain of several
// levels at once is one event).
func publishLevelUp(hub *world.Hub, characterID int64, from, to int) {
	w := whoOf(hub, characterID)
	if w.Character == "" {
		return
	}
	events.Publish(events.Event{Kind: events.KindLevelUp, Code: "level", Character: w.Character, Account: w.Account,
		From: from, To: to})
}

// publishPlusReached is a successful reinforce to the threshold or above.
// adv is the advanced elixir's plus the item carries (0: none).
func publishPlusReached(hub *world.Hub, characterID int64, it events.Item, adv int) {
	if it.Plus < int(eventsPlusMin.Load()) {
		return
	}
	w := whoOf(hub, characterID)
	it.Count = 0
	it.AdvElixir = &adv
	events.Publish(events.Event{Kind: events.KindPlusReached, Code: "reinforce", Character: w.Character, Account: w.Account,
		Item: &it})
}
