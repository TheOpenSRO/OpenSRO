package session

// Round 936 (OURS): the game side of the control API's region reads
// (internal/control regions936.go, docs/CONTROL_API.md "Regions"). Each
// answer is built from what the running server holds: the town table
// (-regions-csv), the world's characters (one walk of the hub), the live
// scoped rules and -player-killing. Nothing is written and no store is read.

import (
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// ControlRegions is the region reads over hub's world.
func ControlRegions(hub *world.Hub) *control.Regions {
	return &control.Regions{
		Get: func(id int) control.Region {
			return regionView(id&0xFFFF, regionCounts(hub), scopedRulesNow(), scopedClock())
		},
		List: func() []control.Region {
			counts, rules, now := regionCounts(hub), scopedRulesNow(), scopedClock()
			ids := map[int]bool{}
			if t := safeRegions.Load(); t != nil {
				for _, r := range t.Rows() {
					ids[r.ID&0xFFFF] = true
				}
			}
			for id := range counts {
				ids[id] = true
			}
			for _, r := range rules {
				for id := range r.regions {
					ids[id] = true
				}
				for id := range r.toRegions {
					ids[id] = true
				}
			}
			out := make([]control.Region, 0, len(ids))
			for id := range ids {
				out = append(out, regionView(id, counts, rules, now))
			}
			return out
		},
	}
}

// regionCounts is how many characters stand in each region now: every
// character in the open world and its dungeons (an instance's layers are
// left out), by the region its position names.
func regionCounts(hub *world.Hub) map[int]int {
	out := map[int]int{}
	for _, e := range allEntitiesAnywhere(hub) {
		if e.Session == nil || instanceOf(entityHub(e)) != nil {
			continue
		}
		if l, ok := entityLocal(e); ok {
			out[l.Region&0xFFFF]++
		}
	}
	return out
}

// regionZone is the zone label a character teleported into region id is
// kept under: a dungeon's own label, else teleportZoneFor's zone in its hub
// bucket (worldmap.WorldBucket under -single-frame).
func regionZone(id int) string {
	if worldmap.IsDungeonRegion(id) {
		return worldmap.DungeonZone(id)
	}
	rx, ry := worldmap.RegionXY(id)
	return ZoneBucket(teleportZoneFor(rx, ry))
}

// regionView is one region's answer.
func regionView(id int, counts map[int]int, rules []*compiledRule, now time.Time) control.Region {
	r := control.Region{ID: id, Dungeon: worldmap.IsDungeonRegion(id), Zone: regionZone(id), Players: counts[id]}
	if !r.Dungeon {
		x, y := worldmap.RegionXY(id)
		r.X, r.Y = &x, &y
	}
	if t := safeRegions.Load(); t != nil {
		town, _ := townRegion(id)
		r.Town = &town
		key := id
		if key >= worldmap.DungeonFlag {
			key -= 0x10000
		}
		if row, ok := t.Region(key); ok {
			bf := row.Battlefield
			r.Known, r.Continent, r.Area, r.PvP.Battlefield = true, row.Continent, row.Area, &bf
		}
	}
	r.PvP.PlayerKilling = playerKilling.Load()
	d := ruleDest{zone: r.Zone, region: id, hasRegion: true}
	for _, c := range rules {
		// A teleport rule with a destination and no "where" refuses from
		// everywhere: it is listed where it arrives ("to"), not as a "where"
		// in every region.
		if c.to != nil && whereEmpty(c.rule.Where) {
			// only the "to" test below
		} else if needs, ok := c.whereAtRegion(id, r.Zone); ok {
			r.Rules = append(r.Rules, control.RegionRule{ID: c.rule.ID, As: "where", Now: c.whenAt(now), Needs: needs})
		}
		if c.to != nil && c.toHolds(d) {
			r.Rules = append(r.Rules, control.RegionRule{ID: c.rule.ID, As: "to", Now: c.whenAt(now)})
		}
	}
	return r
}

// whereAtRegion reports whether the rule's "where" holds for a character
// standing in region id, kept under zone, and what it cannot tell without
// one (its job suit). A rule naming instance worlds never holds in an
// open-world region.
func (c *compiledRule) whereAtRegion(id int, zone string) (needs []string, ok bool) {
	w := c.rule.Where
	if len(c.worlds) > 0 {
		return nil, false
	}
	if len(c.regions) > 0 && !c.regions[id] {
		return nil, false
	}
	if len(c.zones) > 0 && !c.zones[strings.ToLower(zone)] {
		return nil, false
	}
	if w.Town != nil {
		in, known := townRegion(id)
		if !known || in != *w.Town {
			return nil, false
		}
	}
	if w.JobMode != nil {
		needs = append(needs, "job_mode")
	}
	return needs, true
}

// whereEmpty reports a rule with no "where" scope.
func whereEmpty(w settings.RuleWhere) bool {
	return len(w.Regions)+len(w.Zones)+len(w.Worlds) == 0 && w.Town == nil && w.JobMode == nil
}
