package session

import (
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// READ ApplySkillParamsToChar. Trap concealment (bit 4) belongs to the
// placed object and must never hide or slow its owner.
func sightSpec(s *buff.Spec, row *refdata.Skill) {
	if !row.Trap {
		if v, ok := row.BuffParam("hide"); ok && len(v) >= 3 {
			s.Sight.Hide, s.Sight.Rank, s.HideSlow = uint32(v[0]), uint32(v[1]), v[2]
		}
	}
	if row.HasParams() {
		r := row.Runs()
		if v, ok := r.Values("hide"); !row.Trap && ok && len(v) >= 3 {
			s.Sight.Hide, s.Sight.Rank, s.HideSlow = uint32(v[0]), uint32(v[1]), int(v[2])
		}
		if v, ok := r.Values("pola"); ok && len(v) >= 2 {
			s.Sight.CalmMask, s.Sight.CalmLevel = uint32(v[0]), uint32(v[1])
		}
		if v, ok := r.Values("dtt"); ok && len(v) >= 2 {
			s.Dtt = true
			s.Sight.Detect, s.Sight.DetectRank = uint32(v[0]), uint32(v[1])
		}
	}
	if s.Sight.BodyMode() == 0 {
		s.Sight.Hide = 0
	}
}

// READ 0x540de0. Tactics flag 0x200 lets a monster target both hidden modes.
func concealedFromMob(m combat.Monster, id int64) bool {
	return (m.Tactics == nil || m.Tactics.Flags&0x200 == 0) && buffBooks.Sight(id).Hide != 0
}

// READ CGObjMob::vslot_356 (0x5298c0). The party nibble does
// not change the class test. Noise is not invisibility. It prevents
// unsolicited attacks without erasing an existing threat record.
func quietForMob(m combat.Monster, id int64) bool {
	s := buffBooks.Sight(id)
	if s.CalmMask == 0 || m.Level > int(s.CalmLevel) {
		return false
	}
	switch m.Rarity & 15 {
	case 0:
		return s.CalmMask&1 != 0
	case 1:
		return s.CalmMask&2 != 0
	case 3:
		return s.CalmMask&4 != 0
	case 6:
		return s.CalmMask&8 != 0
	}
	return false
}

// A change in a target's hide or reveal affects every viewer. Personal
// detection affects only its owner's view. Reconcile the same known sets
// used for crossings, without zone notices. Re-read the window after the
// book change so a crossing during a cast cannot strand a stale body.
func refreshSight(id int64, records ...buff.Record) {
	var subject, viewer, mode bool
	for _, r := range records {
		mode = mode || r.Sight.Hide != 0
		subject = subject || mode || (r.HasDttp && !r.SelfCast())
		viewer = viewer || r.Sight.Detect != 0
	}
	if !subject && !viewer {
		return
	}
	v := playerViewOf(id)
	if v == nil {
		return
	}
	v.mu.Lock()
	d := v.deps
	v.mu.Unlock()
	if d.hub == nil {
		return
	}
	e, ok := d.hub.EntityByCharacterID(id)
	if !ok || e.Session != v.sess {
		return
	}
	others := othersInView(d.hub, e)
	if subject {
		// Whoever loses sight of a hiding player is told the mode with the
		// despawn (INFERRED, round 1178: the client's despawn asks a player's
		// body mode, c:0x9daf10, and lets a hidden one go without the fade).
		var told []*gateway.Frame
		if m := buffBooks.Sight(id).BodyMode(); mode && m != 0 {
			told = append(told, gateway.MustFrame(&proto.Packet{Opcode: OpStateChange,
				Data: (&StateChange{ObjectID: uint32(id), Kind: StateKindBodyMode, Value: m}).Encode()}))
		}
		despawnPlayerFromOthers(d, e, others, told...)
		if mode {
			b := buffBooks.Sight(id).BodyMode()
			if b == 0 && d.zerk != nil && d.zerk.Active(id) {
				b = bodyModeBerserk
			}
			if protectedNow(id, time.Now()) {
				b = bodyModeInvincible
			}
			broadcastBodyMode(d.hub, id, b)
		}
		spawnPlayerToOthers(d, e, others)
	}
	if viewer {
		despawnPlayersFrom(d, e, others)
		spawnPlayersTo(d, e, others)
	}
}

func breakHide(hub *world.Hub, id int64, mask uint8) {
	if buffBooks.Sight(id).Hide == 0 {
		return
	}
	l := buffLock(id)
	l.Lock()
	defer l.Unlock()
	if ended, speed := buffBooks.EndHide(id, mask); len(ended) > 0 {
		broadcastBuffEnd(zoneOf(hub, id), id, ended, speed)
	}
}

// Spread a wizard's party invisibility or a reveal pulse after releasing
// the caster's lock. Never take a second buff lock while holding the first.
// OURS: apply a pulse only to matching hidden players in its area. As with
// other support effects, collect once at cast time.
func spreadSight(hub *world.Hub, parties *party.Hub, caster world.Entity, row *refdata.Skill, now time.Time) {
	if _, ok := efrRun(row); !ok || (!row.HasDttp && !row.Hide) || row.Trap {
		return
	}
	s := buffSpec(row, caster.CharacterID)
	if !s.HasDttp && s.Sight.Hide == 0 {
		return
	}
	for _, t := range supportTargets(hub, parties, row, caster, nil, false) {
		id := t.e.CharacterID
		if id == caster.CharacterID {
			continue
		}
		if s.HasDttp {
			h := buffBooks.Sight(id)
			if h.Hide&s.Dttp0 == 0 || h.Rank > s.Dttp1 {
				continue
			}
		}
		func() {
			l := buffLock(id)
			l.Lock()
			defer l.Unlock()
			if e, ok := hub.EntityByCharacterID(id); ok && e.Zone == caster.Zone && e.Session == t.e.Session {
				startBuffOnLocked(hub, row, caster.CharacterID, id, now)
			}
		}()
	}
}

func breakHideOnAttack(hub *world.Hub, id int64) {
	breakHide(hub, id, buff.CategorySkillUse)
}
