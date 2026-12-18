package main

import (
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

type uniqueVariant struct {
	build combat.UniqueBuild
	// The paired skills share a selector even where the twin's individual
	// tactics ID has no registered summon selector.
	selector *nest.TacticsRow
}

// pairUniqueRotations handles the one exception to the custom-species
// filter. MEASURED in the catalog: seven [INT] rotations have an explicit
// _STR counterpart with a separate capped field hive but no npcpos row.
// Keep the usual join intact. Only add a matched twin on its own unused
// nests. A lone tag, a custom name or a missing hive restricts nobody.
func pairUniqueRotations(joined []nest.Joined, table *species.Table, db *nest.DB, report *nest.JoinReport) ([]nest.Joined, map[int64]uniqueVariant) {
	if db == nil || len(report.UniqueSpots) == 0 {
		return joined, nil
	}
	used := make(map[*nest.NestRow]bool, len(joined))
	bases := map[string]nest.Joined{}
	for _, j := range joined {
		if j.Nest != nil {
			used[j.Nest] = true
		}
		if !j.Rotation || j.Spot.Region >= nest.DungeonRegion {
			continue
		}
		row, ok := table.ByID(j.Spot.ObjectID)
		if ok && strings.HasSuffix(strings.TrimSpace(row.Name), "[INT]") {
			bases[row.CodeName+"_STR"] = j
		}
	}
	variants := map[int64]uniqueVariant{}
	for i := range db.Nests {
		n := &db.Nests[i]
		if used[n] || n.Region >= nest.DungeonRegion || n.Type != 0 || n.MaxCount <= 0 {
			continue
		}
		h, t := db.Hives[n.HiveID], db.Tactics[n.TacticsID]
		if h == nil || h.WorldID != nest.FieldWorldID || h.OverwriteMax != 1 || t == nil {
			continue
		}
		row, ok := table.ByID(t.ObjID)
		if !ok || row.Rarity != combat.RarityUnique || !strings.HasSuffix(strings.TrimSpace(row.Name), "[STR]") {
			continue
		}
		base, ok := bases[row.CodeName]
		if !ok || h.ID == base.Hive.ID {
			continue
		}
		spot := nest.Spot{ObjectID: row.ID, Region: n.Region, X: n.X, Y: n.Y, Z: n.Z}
		joined = append(joined, nest.Joined{Spot: spot, Cat: nest.Matched, Nest: n, Hive: h, Tactics: t, Rotation: true})
		report.UniqueSpots[row.ID]++
		report.Placed++
		report.Matched++
		report.Unjoined--
		variants[base.Spot.ObjectID] = uniqueVariant{build: combat.UniqueINT}
		variants[row.ID] = uniqueVariant{build: combat.UniqueSTR, selector: base.Tactics}
	}
	return joined, variants
}
