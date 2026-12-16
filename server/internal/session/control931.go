package session

// Round 931 (OURS): the session layer's half of the control API's round-931
// fields (internal/control fields931.go, docs/CONTROL_API.md "Reads"): for a
// character in the world, the berserk tracker's orbs and running berserk,
// the murder book and its PvP state, the job suit it wears, its title and
// its buff book. Each is read under its own short lock (the tracker's, the
// PK book's, the buff book's) or from a sync.Map, never the game loop's,
// and nothing of the game is changed for the read.

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
)

// controlZerk is the berserk tracker the reads take the orbs and a running
// berserk from (SetControlBerserk); nil leaves them out.
var controlZerk atomic.Pointer[berserk.Tracker]

// SetControlBerserk installs the berserk tracker the control API reads
// (cmd/server).
func SetControlBerserk(t *berserk.Tracker) { controlZerk.Store(t) }

// jobSuitOf is characterID's job state as the game reads it (jobStateNow:
// the cache every suit change sets, else the worn suit, read once and
// cached as any of the game's own checks would).
func jobSuitOf(characterID int64) byte { return jobStateNow(context.Background(), characterID) }

// liveFields931 adds the round's world state to lv.
func liveFields931(lv *control.LiveCharacter, characterID int64, now time.Time) {
	if t := controlZerk.Load(); t != nil {
		// Round 945: a character the tracker has not seeded yet reads its
		// stored count (control fills it in); before, it read 0.
		n, seen := t.Peek(characterID)
		b := control.LiveBerserk{Orbs: n, Unseen: !seen}
		if until := t.ActiveUntil(characterID); now.Before(until) {
			b.Active, b.Remaining = true, until.Sub(now)
		}
		lv.Berserk = &b
	}
	// The book exists from the character's first arrival (pkArrived);
	// before it, the read falls back to the stored record.
	pks.mu.Lock()
	if r := pks.m[characterID]; r != nil {
		lv.PK = &control.LivePK{State: r.state, Daily: r.c.Daily, Total: r.c.Total, Penalty: r.c.Penalty, Keeper: r.keeper}
	}
	pks.mu.Unlock()
	lv.JobSuit = jobSuitOf(characterID)
	recs := buffBooks.Active(characterID)
	lv.Buffs = make([]control.LiveBuff, 0, len(recs))
	for _, r := range recs {
		// Past its end by the engine's own test, not yet reaped: over.
		if r.Expired(now) {
			continue
		}
		b := control.LiveBuff{SkillID: r.SkillID, Level: r.Level, Timed: r.Timed()}
		if b.Timed {
			b.Remaining = r.Remaining(now)
		}
		lv.Buffs = append(lv.Buffs, b)
	}
}

// playerFields931 adds the cheap ones to a GET /v1/players row: the title's
// hwan level (the spawn record's cache), the suit, the PvP state and a
// running berserk.
func playerFields931(p *control.Player, characterID int64) {
	p.HwanLevel = int(hwanLevelOf(characterID))
	p.JobSuit = control.JobSuitName(jobSuitOf(characterID))
	p.PKState = control.PKStateName(pkStateOf(characterID))
	if t := controlZerk.Load(); t != nil {
		p.Berserk = t.Active(characterID)
	}
}
