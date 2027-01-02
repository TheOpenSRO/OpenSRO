package session

import (
	"sort"

	"github.com/TrueSRO/TrueSRO/server/internal/combat"
	"github.com/TrueSRO/TrueSRO/server/internal/skillparam"
	"github.com/TrueSRO/TrueSRO/server/internal/world"
)

// A bystander's arrival number prevents an old swing hitting the same
// character after a teleport or a relog during the hand-off.
type monsterVictim struct {
	id      int64
	arrival uint64
	share   int
}

// monsterAreaTargets runs on the AI tick against its existing cell index.
// Only the extra targets are returned. The primary takes the first place
// and a full share even when outside the circle (docs/protocol/skill_targets).
// OURS: like player attacks we use distance then id for stable ordering.
func (a *monsterAI) monsterAreaTargets(m combat.Monster, sk combat.MonsterSkill, primary world.Entity) []monsterVictim {
	area := sk.Area
	if area.Kind == 0 || area.Limit == 1 || area.Radius < 0 || area.Limit < 0 {
		return nil
	}
	from := world.Position{X: m.X, Y: m.Y, Z: m.Z}
	centre := from
	bc, radius := float64(m.BCRadius), float64(area.Radius)
	search := efrCellRadius + combat.PlayerBCRadius
	var ax, ay, az float64
	switch area.Kind {
	case skillparam.EfrKindAreaCaster:
	case skillparam.EfrKindAreaTarget:
		centre = primary.Pos
	case skillparam.EfrKindLineCaster, skillparam.EfrKindLineTarget:
		ax, ay, az = lineAim(area.Kind, from, primary.Pos, sk.Range, m.AttackRange)
	case skillparam.EfrKindChain:
		if area.Limit == 0 {
			return nil
		}
		centre = primary.Pos
		search = min(efrChainCap, radius*float64(area.Limit+1))
	default:
		return nil // no player targets for the monster-group collector
	}
	type candidate struct {
		id      int64
		arrival uint64
		d       float64
	}
	var list []candidate
	home := combat.CellOf(m.Zone, m.X, m.Z)
	reach := combat.CellsWithin(search)
	for x := home.X - reach; x <= home.X+reach; x++ {
		for z := home.Z - reach; z <= home.Z+reach; z++ {
			for _, e := range a.players[combat.Cell{Zone: home.Zone, X: x, Z: z}] {
				id := e.CharacterID
				if id == primary.CharacterID || outOfMobsReach(m, id) || e.Held || e.Life != world.LifeAlive || dist3(e.Pos, from) > search {
					continue
				}
				d := dist3(e.Pos, centre)
				switch area.Kind {
				case skillparam.EfrKindAreaCaster, skillparam.EfrKindAreaTarget:
					if d > bc+radius+combat.PlayerBCRadius {
						continue
					}
				case skillparam.EfrKindLineCaster, skillparam.EfrKindLineTarget:
					if !withinLine(from, ax, ay, az, e.Pos, bc, combat.PlayerBCRadius, radius) {
						continue
					}
				case skillparam.EfrKindChain:
					if d > radius {
						continue
					}
				}
				if _, no := a.untouchable[id]; no || downedTargetWaits(id, sk, a.now) || !jobMobMayTarget(m.CodeName, id) {
					continue
				}
				if !dungeonLineClear(a.world, m.Zone, from, e.Pos) {
					continue
				}
				list = append(list, candidate{id, e.Arrival, d})
			}
		}
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].d == list[j].d {
			return list[i].id < list[j].id
		}
		return list[i].d < list[j].d
	})
	if area.Limit > 0 && len(list) >= area.Limit {
		list = list[:area.Limit-1]
	}
	shares := newEfrShares(area.Falloff)
	out := make([]monsterVictim, len(list))
	for i, c := range list {
		out[i] = monsterVictim{c.id, c.arrival, shares.take()}
	}
	return out
}
