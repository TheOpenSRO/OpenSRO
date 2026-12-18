package session

import (
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// READ 0x58dff4..0x58e005 and 0x5843df..0x584402: a dance checks
// the performer's music bit before casting and again while active.
// Listener copies of a dance do not check their own books.
const musicRefusal = "UIIT_STT_SKILL_USE_FAIL_MUSICAL_RANGE"

func danceNeedsMusic(row *refdata.Skill) bool {
	return row.HasParams() && row.Runs().Value("reqc", 0)&0x20 != 0
}

// The bit is set by class 1 in any byte of scls (0x58429c, 0x59de00).
// Read active records so a cancelled song cannot leave the bit set.
func hasMusic(id int64) bool {
	for _, rec := range buffBooks.Active(id) {
		if !rec.Efr2 {
			continue
		}
		v := uint32(rowOf(false, id, rec.SkillID).Runs().Value("scls", 0))
		for ; v != 0; v >>= 8 {
			if byte(v) == 1 {
				return true
			}
		}
	}
	return false
}

// Timed movement songs choose the party once. Toggle songs follow the
// performer, so their listeners must be reconciled throughout the cast.
func isMarch(row *refdata.Skill) bool {
	if !row.HasParams() || row.Efr2 {
		return false
	}
	_, ok := row.Runs().GetvValue("MUER")
	return ok
}

// READ 0x584167 and 0x58418f.
func songRangeBonus(id int64, row *refdata.Skill) int {
	r := row.Runs()
	return skillVar(id, r, "MUER") + skillVar(id, r, "DSER")
}

type performance struct {
	caster    world.Entity
	ref       *refdata.Skill
	token     uint32
	radius    float64
	listeners map[int64]uint32
}

func songRecord(id, caster, skill int64, at time.Time) uint32 {
	for _, rec := range buffBooks.Active(id) {
		if rec.SkillID == skill && rec.CasterID == caster && rec.Start.Equal(at) {
			return rec.Token
		}
	}
	return 0
}

func startSong(d combatDeps, id int64, row *refdata.Skill, now time.Time) {
	if d.parties == nil || d.hub == nil || !row.HasParams() {
		return
	}
	r := row.Runs()
	if !r.Has("onff") {
		return
	}
	for _, v := range r.All("efr") {
		if len(v) < 6 || v[0] != 2 || v[1] != 1 || v[5] != 5 {
			continue
		}
		caster, ok := d.hub.EntityByCharacterID(id)
		token := songRecord(id, id, row.ID, now)
		if !ok || token == 0 {
			return
		}
		song := performance{caster: caster, ref: row, token: token, radius: float64(int(v[2]) + songRangeBonus(id, row)), listeners: map[int64]uint32{}}
		var next func()
		next = func() {
			if song.update(d, time.Now()) {
				time.AfterFunc(500*time.Millisecond, next)
			}
		}
		next()
		return
	}
}

func hasBuffToken(id int64, token uint32) bool {
	for _, rec := range buffBooks.Active(id) {
		if rec.Token == token {
			return true
		}
	}
	return false
}

// No overlapping ticks. Only ever lock one character, and end only the
// tokens we issued. Recasting while someone walks out must not end a
// replacement from another bard.
func (s *performance) update(d combatDeps, now time.Time) bool {
	id := s.caster.CharacterID
	caster, ok := d.hub.EntityByCharacterID(id)
	playing := ok && caster.Arrival == s.caster.Arrival && caster.Life == world.LifeAlive && hasBuffToken(id, s.token)
	if playing && danceNeedsMusic(s.ref) {
		l := buffLock(id)
		l.Lock()
		if !hasMusic(id) {
			ended, sp := buffBooks.EndToken(id, s.token)
			if len(ended) > 0 {
				broadcastBuffEnd(zoneOf(d.hub, id), id, ended, sp)
			}
			playing = false // clear listener copies in this same update
		}
		l.Unlock()
	}
	near := map[int64]bool{}
	if playing {
		if p, in := d.parties.Get(id); in {
			for _, m := range p.Members {
				other := m.CharacterID
				if other == id {
					continue
				}
				if e, live := d.hub.EntityByCharacterID(other); live && e.Life == world.LifeAlive && e.Zone == caster.Zone && dist3(e.Pos, caster.Pos) <= s.radius {
					near[other] = true
				}
			}
		}
	}
	for other, token := range s.listeners {
		if near[other] && hasBuffToken(other, token) {
			delete(near, other)
			continue
		}
		l := buffLock(other)
		l.Lock()
		ended, sp := buffBooks.EndToken(other, token)
		if len(ended) > 0 {
			broadcastBuffEnd(zoneOf(d.hub, other), other, ended, sp)
		}
		delete(s.listeners, other)
		l.Unlock()
	}
	for other := range near {
		l := buffLock(other)
		l.Lock()
		// Don't trade the same group back and forth between two performers.
		occupied := false
		for _, rec := range buffBooks.Active(other) {
			if rec.SkillID == s.ref.ID || (s.ref.GroupID != 0 && rec.GroupID == s.ref.GroupID && rec.Level >= s.ref.BasicLevel) {
				occupied = true
				break
			}
		}
		if !occupied && hasBuffToken(id, s.token) && startBuffOnLocked(d.hub, s.ref, id, other, now) == startDone {
			if t := songRecord(other, id, s.ref.ID, now); t != 0 {
				s.listeners[other] = t
			}
		}
		l.Unlock()
	}
	return playing
}

// READ 0x5a160a..0x5a1676: the interrupt roll is 100 minus the base
// stability and the applicable passive. The second lookup really is
// +0x54c (DSER), even though the parser also has a DSCR slot at +0x550.
func songInterruptChance(id int64, row *refdata.Skill) int {
	r := row.Runs()
	return max(0, 100-int(r.Value("skc", 2))-skillVar(id, r, "MUCR")-skillVar(id, r, "DSER"))
}

func interruptSong(hub *world.Hub, id int64) {
	for _, rec := range buffBooks.Active(id) {
		if !rec.SelfCast() || !rec.HasOnff || !rec.Efr2 {
			continue
		}
		row := rowOf(false, id, rec.SkillID)
		if !row.HasParams() || row.Runs().Value("skc", 0)&15 == 0 {
			continue
		}
		chance := songInterruptChance(id, row)
		if chance <= 0 || !statusRoller(id)(chance, 75) {
			continue
		}
		l := buffLock(id)
		l.Lock()
		ended, sp := buffBooks.EndToken(id, rec.Token)
		if len(ended) > 0 {
			broadcastBuffEnd(zoneOf(hub, id), id, ended, sp)
		}
		l.Unlock()
	}
}
