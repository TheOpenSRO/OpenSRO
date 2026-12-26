package session

import (
	"math/rand"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A companion that fights (round 1139): TypeID4 8, CGObjCOS_Assaulter. The one
// row of the kind is ShinMoo's, NPC_CH_QT_FLAMEMASTER_COS.
//
// READ, SR_GameServer.exe: its slot 401 (0x4d95d0) posts AI command 0xb in mode
// 2, whose CTactics slot 19 (0x547200) installs an acquire of its own,
// 0x547c70, and an IDLE of its own, 0x5487b0. (An escort's mode 3 empties every
// fighting handler instead, 0x547240.) The acquire scans the monsters with
// selector 7 (0x546e60), which lets one candidate through: the one its owner's
// +0xa28 names, within ctx+0x15c. CGObjChar slots 317 and 318 (0x52a240,
// 0x52d460) write that field, the last to strike it, and Revive (0x4df290)
// clears it. So it fights what struck its owner and starts nothing itself.
//
// MEASURED: its own tactics row has sight 130 and trace 500. The radius is
// BCRadius + sight (BindSkillsAndRanges 0x53f780).
const (
	fighterSight = 130
	fighterTrace = 500
	// fighterIdleLeave is IDLE's way to FOLLOW, 0x5487b0: 200.0 (0xb45d68)
	// from a player, against a ride's 65. It does not step out of its owner.
	fighterIdleLeave = 200
	// fighterScan is how often it looks: timer 1. OURS: the 100 ms tick's
	// fifth, not the engine's rolled period.
	fighterScan = 500 * time.Millisecond
)

// fighterRNG draws the skill (under cosWorld.mu).
var fighterRNG = rand.New(rand.NewSource(time.Now().UnixNano()))

// noteOwnerStruck tells a character's fighter who struck it; 0 forgets it.
func noteOwnerStruck(characterID, monsterID int64) {
	for _, o := range cosWorld.owned(characterID) {
		if o.kind == cos.KindFighter {
			cosWorld.mu.Lock()
			o.ownerFoe = monsterID
			cosWorld.mu.Unlock()
		}
	}
}

// fighterAcquireLocked takes the monster that last struck its owner for a
// target, when it is near enough. IDLE only, as the engine's scan.
func (o *cosObj) fighterAcquireLocked(cd combatDeps, pos world.Position, now time.Time) {
	if o.kind != cos.KindFighter || o.target != 0 || o.following || o.ownerFoe == 0 || cd.monsters == nil || now.Before(o.scanAt) {
		return
	}
	o.scanAt = now.Add(fighterScan)
	m, ok := cd.monsters.Get(o.ownerFoe)
	if !ok || m.HP <= 0 {
		o.ownerFoe = 0
		return
	}
	at := world.Position{X: m.X, Y: m.Y, Z: m.Z}
	if m.Zone != o.zone || !mayStrikeMonster(o.owner, m) || cosDistance(pos, at) > float64(o.row.BCRadius+fighterSight) {
		return
	}
	o.target, o.targetKind, o.stalls = m.ID, 0, 0
}

// armLocked is the skill o's next swing uses. A fighter draws from its row's
// list by the monsters' rule (ai.PickSkill) and keeps the draw until it
// swings; every other kind has its first.
func (o *cosObj) armLocked(targetBC int, dist float64) {
	if o.kind != cos.KindFighter || o.armed != nil {
		return
	}
	l := cosWorld.deps.Load()
	if l == nil || l.skillLookup == nil {
		return
	}
	skills := o.row.Attacks(l.skillLookup).Skills
	choices := make([]ai.AttackSkill, len(skills))
	for i, s := range skills {
		choices[i] = ai.AttackSkill{Chance: s.Chance, Range: s.Range}
	}
	if i := ai.PickSkill(fighterRNG, choices, o.row.BCRadius, targetBC, dist); i >= 0 {
		o.armed = &skills[i]
	}
}

// attackRangeLocked and attackReuseLocked are the armed skill's, else the
// row's first one's.
func (o *cosObj) attackRangeLocked() float64 {
	if o.armed != nil && o.armed.Range > 0 {
		return float64(o.armed.Range)
	}
	return cosAttackRange(o.row)
}

func (o *cosObj) attackReuseLocked() time.Duration {
	if o.armed != nil && o.armed.ReuseMs > 0 {
		return time.Duration(o.armed.ReuseMs) * time.Millisecond
	}
	return cosAttackReuse(o.row)
}

// takeArmed is the skill of the swing under way, spent.
func (o *cosObj) takeArmed() (combat.MonsterSkill, bool) {
	cosWorld.mu.Lock()
	defer cosWorld.mu.Unlock()
	if o.armed == nil {
		return combat.MonsterSkill{}, false
	}
	sk := *o.armed
	o.armed = nil
	return sk, true
}
