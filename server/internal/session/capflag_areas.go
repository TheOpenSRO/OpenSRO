package session

import (
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/ctf"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The flag map's five parts (round 1043): each team's camp, each team's hall
// with its monsters and its pole, and the court of the white pole. Between two
// parts stands a door or solid wall, so a blow, a skill, a pet or a monster's
// eye passes only between a hall and the court, once that hall's door is open.
// Nothing passes a camp's door at any time: it is left and never entered.
type ctfArea uint8

const (
	ctfCourt ctfArea = iota
	ctfRedHall
	ctfBlueHall
	ctfRedCamp
	ctfBlueCamp
)

// ctfHall is a team's hall.
func ctfHall(team uint8) ctfArea { return ctfRedHall + ctfArea(team) }

// ctfThing is a key on the ground.
type ctfThing struct {
	is   bool
	team uint8
	at   world.Position
}

// MEASURED on the map's floors, x and z of the world: the camps' doors, which
// the floors themselves let through one way only, the line of the two halls'
// doors, and the wall between the halls.
var ctfCampDoors = [2]float64{1921.3, -2}

const (
	ctfDoorLine = 102.0
	ctfHallWall = 970.0
)

func ctfAreaOf(p world.Position) ctfArea {
	switch {
	case p.X > ctfCampDoors[ctf.Red]:
		return ctfRedCamp
	case p.X < ctfCampDoors[ctf.Blue]:
		return ctfBlueCamp
	case p.Z > ctfDoorLine:
		return ctfCourt
	case p.X > ctfHallWall:
		return ctfRedHall
	}
	return ctfBlueHall
}

// apart reports two places with a closed door or a wall between them. It takes
// no lock: the doors are made before anyone is in.
func (m *ctfMatch) apart(a, b world.Position) bool {
	x, y := ctfAreaOf(a), ctfAreaOf(b)
	if x == y {
		return false
	}
	if x > y {
		x, y = y, x
	}
	if x != ctfCourt || y > ctfBlueHall {
		return true
	}
	d := m.doors[y-ctfRedHall]
	return d != nil && !d.Opened()
}

// doorBetween reports a monster that a door of the flag map, or a fortress's
// shut gate, keeps from id, a character or a COS.
func doorBetween(id int64, mob combat.Monster) bool {
	owner, pos, known := id, world.Position{}, false
	if isCOSUID(id) {
		o := cosWorld.get(uint32(id))
		if o == nil {
			return false
		}
		cosWorld.mu.Lock()
		owner = o.owner
		cosWorld.mu.Unlock()
		if e, ok := cosTargetEntity(id); ok {
			pos, known = e.Pos, true
		}
	}
	var m *ctfMatch
	if _, in := eventTeams.Load(owner); in {
		m = ctfMatchOf(owner)
	}
	if m == nil {
		return fortressGateBetween(owner, pos, known, mob)
	}
	if !known {
		e, ok := m.w.Hub.EntityByCharacterID(owner)
		if !ok {
			return false
		}
		pos = e.Pos
	}
	return m.apart(pos, world.Position{X: mob.X, Y: mob.Y, Z: mob.Z})
}

// maySwingAt is whether characterID's plain attack may hurt m at all.
func maySwingAt(characterID int64, m combat.Monster) bool {
	if m.Structure {
		return fortressStrikeCode(characterID, m) == 0 && !doorBetween(characterID, m)
	}
	return mayStrikeMonster(characterID, m)
}

// mayStrikeMonster is the same for a skill, a trap, a summon and a pet: a paired
// unique's build, a closed door, and a fortress's structure, which only the
// plain attack is for (READ s:0x52bf90: 0x3006, s:0x52bdc0).
func mayStrikeMonster(characterID int64, m combat.Monster) bool {
	if m.Structure {
		return false
	}
	if guardStrikeCode(characterID, m.ID) != 0 {
		return false
	}
	return uniqueBuildAllows(characterID, m) && !doorBetween(characterID, m)
}

// monsterStrikeRefusal is why maySwingAt said no. READ: 0x3010 is the
// original's answer to a target with the way to it blocked.
func monsterStrikeRefusal(characterID int64, m combat.Monster) string {
	if m.Structure {
		if code := fortressStrikeCode(characterID, m); code != 0 {
			return fortressRefusalText(code)
		}
		return pvpRefusalText(jobs.ErrPathBlocked)
	}
	if code := guardStrikeCode(characterID, m.ID); code != 0 {
		return fortressRefusalText(code)
	}
	if uniqueBuildAllows(characterID, m) {
		return pvpRefusalText(jobs.ErrPathBlocked)
	}
	return uniqueBuildRefusal(m)
}

// outOfMobsReach is a target a monster neither notices, keeps nor strikes: one
// that is hidden, or behind a closed door.
func outOfMobsReach(m combat.Monster, id int64) bool {
	return concealedFromMob(m, id) || doorBetween(id, m) || !guardMinds(m.ID, id)
}
