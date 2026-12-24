package gameworld

import (
	"cmp"
	"slices"

	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// TableFortressStructures is the export's file of the characterdata rows of
// TypeID 1/2/5 (OURS file name, round 1058): a fortress's structures at each
// upgrade level.
const TableFortressStructures = "fortressstructures"

// FortressGuardsFile is the export's file of the guards a tablet calls, in the
// monsters' columns (internal/species, round 1064).
const FortressGuardsFile = "fortressguards.csv"

// FortressStructureColumns are its columns, in order.
// Those past MaxHP came with round 1062, the last with round 1064.
var FortressStructureColumns = []string{"ID", "Code", "TypeID4", "MaxHP", "RepairGold", "ReqLevel", "Gold", "GP", "Minutes", "Skill"}

// FortressObject is one structure at one upgrade level.
type FortressObject struct {
	ID    uint32
	Code  string
	Kind  uint8 // TypeID4; 7 for a flag (OURS)
	MaxHP int
	// RepairGold is a full repair's price, ReqLevel the level of who builds it.
	RepairGold int64
	ReqLevel   int
	// Gold, GP and Minutes are what its own upgrade costs, and how long after it
	// was built.
	Gold, GP int64
	Minutes  int
	// Skill is what a flag or a headquarters does for its guild.
	Skill int64
	// Up are the objects it upgrades to, "" for none; Down the one before it.
	Up   [4]string
	Down string
}

// TableFortressUpgrades is the export's file of siegestructupgradedata (OURS
// file name, round 1062).
const TableFortressUpgrades = "fortressupgrades"

// FortressUpgradeColumns are its columns, in order.
var FortressUpgradeColumns = []string{"Code", "Up1", "Up2", "Up3", "Up4"}

func buildFortressObjects(ref *Ref, t, ups *reftable.Table) {
	ref.FortressObjects = map[string]FortressObject{}
	if t == nil {
		return
	}
	for _, r := range t.Rows {
		o := FortressObject{ID: uint32(t.Int(r, "ID")), Code: t.Get(r, "Code"), Kind: uint8(t.Int(r, "TypeID4")), MaxHP: int(t.Int(r, "MaxHP")),
			RepairGold: t.Int(r, "RepairGold"), ReqLevel: int(t.Int(r, "ReqLevel")), Gold: t.Int(r, "Gold"), GP: t.Int(r, "GP"), Skill: t.Int(r, "Skill"), Minutes: int(t.Int(r, "Minutes"))}
		if o.ID != 0 && o.Code != "" {
			ref.FortressObjects[o.Code] = o
		}
	}
	if ups == nil {
		return
	}
	for _, r := range ups.Rows {
		o, ok := ref.FortressObjects[ups.Get(r, "Code")]
		if !ok {
			continue
		}
		for i, col := range FortressUpgradeColumns[1:] {
			if next, ok := ref.FortressObjects[ups.Get(r, col)]; ok {
				o.Up[i], next.Down = next.Code, o.Code
				ref.FortressObjects[next.Code] = next
			}
		}
		ref.FortressObjects[o.Code] = o
	}
}

// FortressZone is an event zone that holds a structure of a fortress (round
// 1058, READ eventzonedata: strParam1 the structure's object, strParam2 the
// fortress's world).
type FortressZone struct {
	*EventZone
	Place ZonePlace
}

// Structure is the object that stands in the zone at the lowest upgrade level.
func (z FortressZone) Structure() string { return z.Str[0] }

// ofFortress reports a zone that names a fortress's world.
func (z *EventZone) ofFortress() bool { return z.Str[1] != "" && z.Str[1] != "xxx" }

// FortressZones is the zones of the fortress whose world is named world, by
// id, and the names of those without a place in the map.
func (r *Ref) FortressZones(world string) (placed []FortressZone, lost []string) {
	if r == nil || world == "" {
		return nil, nil
	}
	for name, z := range r.EventZones {
		if z.Str[1] != world {
			continue
		}
		if p, ok := r.ZonePlaces[name]; ok {
			placed = append(placed, FortressZone{z, p})
		} else {
			lost = append(lost, name)
		}
	}
	slices.SortFunc(placed, func(a, b FortressZone) int { return cmp.Compare(a.ID, b.ID) })
	slices.Sort(lost)
	return placed, lost
}

// TableFortressRanks is the export's file of the battle ranks (OURS file name,
// round 1058; READ siegefortressbattlerank: service, rank, name, kills, skill).
const TableFortressRanks = "fortressranks"

// FortressRankColumns are its columns, in order.
var FortressRankColumns = []string{"Rank", "Kills", "SkillID"}

// FortressRank is the kills a battle rank takes and the skill it puts on.
type FortressRank struct {
	Rank, Kills int
	Skill       int64
}

func buildFortressRanks(ref *Ref, t *reftable.Table) {
	if t == nil {
		return
	}
	for _, r := range t.Rows {
		k := FortressRank{Rank: int(t.Int(r, "Rank")), Kills: int(t.Int(r, "Kills")), Skill: t.Int(r, "SkillID")}
		if k.Rank > 0 && k.Kills > 0 {
			ref.FortressRanks = append(ref.FortressRanks, k)
		}
	}
	slices.SortFunc(ref.FortressRanks, func(a, b FortressRank) int { return cmp.Compare(a.Rank, b.Rank) })
}

// TableFortressRewards is what a war's end pays (round 1061).
const TableFortressRewards = "_RefSiegeFortressRewards"

// FortressReward is one row of it. Type 1 is Count of item Value, 5 is Value
// times the receiver's experience unit.
type FortressReward struct {
	Fortress int64
	Type     int
	Value    int64
	Count    int
}

func buildFortressRewards(ref *Ref, t *reftable.Table) {
	if t == nil {
		return
	}
	for _, r := range t.Rows {
		if t.Int(r, "Service") == 1 {
			ref.FortressRewards = append(ref.FortressRewards, FortressReward{Fortress: t.Int(r, "FortressID"),
				Type: int(t.Int(r, "RewardTypeID")), Value: t.Int(r, "RewardValue"), Count: int(t.Int(r, "RewardCount"))})
		}
	}
}

// The siege quests, what a war's kills pay, and their rewards (round 1076).
const (
	TableFortressQuests       = "_RefSiegeQuest"
	TableFortressQuestRewards = "_RefSiegeQuestReward"
)

func buildFortressQuests(ref *Ref, quests, rewards *reftable.Table) {
	if quests == nil || rewards == nil {
		return
	}
	for _, q := range quests.Rows {
		for _, r := range rewards.Rows {
			if quests.Int(q, "Service") == 1 && rewards.Int(r, "Service") == 1 && quests.Int(q, "QuestID") == rewards.Int(r, "QuestID") {
				ref.FortressQuests = append(ref.FortressQuests, siege.QuestReward{Kind: siege.QuestKind(quests.Int(q, "QuestType")),
					Target: int(quests.Int(q, "RewardConditionTargetCount")), GoesOn: quests.Int(q, "IsAccumulation") != 0,
					Type: int(rewards.Int(r, "RewardType")), Item: rewards.Int(r, "RewardRefID"), Value: rewards.Int(r, "RewardValue")})
			}
		}
	}
}

// TableFortressForge is the export's file of siegefortressitemforge (OURS file
// name, round 1063): what each fortress's blacksmith and trainer make.
const TableFortressForge = "fortressforge"

// FortressForgeColumns are its columns, in order; Gold, GP and Minutes are one
// piece's.
var FortressForgeColumns = []string{"FortressID", "ItemID", "Gold", "GP", "Minutes"}

// FortressMade is one row of it.
type FortressMade struct {
	Fortress, Item, Gold, GP int64
	Minutes                  int
}

func buildFortressForge(ref *Ref, t *reftable.Table) {
	if t == nil {
		return
	}
	for _, r := range t.Rows {
		ref.FortressForge = append(ref.FortressForge, FortressMade{Fortress: t.Int(r, "FortressID"), Item: t.Int(r, "ItemID"),
			Gold: t.Int(r, "Gold"), GP: t.Int(r, "GP"), Minutes: int(t.Int(r, "Minutes"))})
	}
}

// The export's files of refsiegeblessbuff and refsiegedungeon (OURS file names,
// round 1067).
const (
	TableFortressBlessings = "fortressblessings"
	TableFortressCaves     = "fortresscaves"
)

// Their columns, in order.
var (
	FortressBlessingColumns = []string{"ID", "FortressID", "SkillID", "Gold", "GP"}
	FortressCaveColumns     = []string{"FortressID", "WorldID", "PerDay", "Gold", "GP"}
)

// FortressBlessing is one row of the first.
type FortressBlessing struct {
	ID, Fortress, Skill, Gold, GP int64
}

// FortressCave is one row of the second.
type FortressCave struct {
	Fortress int64
	World    uint16
	PerDay   int
	Gold, GP int64
}

func buildFortressServices(ref *Ref, blessings, caves *reftable.Table) {
	if t := blessings; t != nil {
		for _, r := range t.Rows {
			ref.FortressBlessings = append(ref.FortressBlessings, FortressBlessing{ID: t.Int(r, "ID"), Fortress: t.Int(r, "FortressID"),
				Skill: t.Int(r, "SkillID"), Gold: t.Int(r, "Gold"), GP: t.Int(r, "GP")})
		}
	}
	if t := caves; t != nil {
		for _, r := range t.Rows {
			ref.FortressCaves = append(ref.FortressCaves, FortressCave{Fortress: t.Int(r, "FortressID"), World: uint16(t.Int(r, "WorldID")),
				PerDay: int(t.Int(r, "PerDay")), Gold: t.Int(r, "Gold"), GP: t.Int(r, "GP")})
		}
	}
}
