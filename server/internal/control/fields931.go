package control

// Round 931 (OURS): more of a character in GET /v1/characters/{name} and
// GET /v1/players -- its title (the engine's hwan level), its berserk, its
// murder (PK) record and PvP state, the job suit it wears and its active
// buffs. Each is what the server already keeps, read as it is: nothing is
// worked out for the read, and a value the server does not keep is null
// rather than made up. docs/CONTROL_API.md, "Reads".

import (
	"context"
	"errors"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// TitleReader is character.TitleStore's read: the title byte (the engine's
// _CHAR.HwanLevel, 0 none) and a custom title's text.
type TitleReader interface {
	Title(ctx context.Context, characterID int64) (level uint8, custom string, err error)
}

// PKReader is character.PKStore's read: the stored murder record.
type PKReader interface {
	PK(ctx context.Context, characterID int64) (character.PK, error)
}

// SkillReader names a buff's skill (the skill table's code).
type SkillReader interface {
	GetSkill(ctx context.Context, id int64) (*refdata.Skill, error)
}

// LiveBerserk is the berserk tracker's state of a character in the world.
type LiveBerserk struct {
	// Orbs are the orbs held, 0..5 (the engine's RemainHwanCount).
	Orbs int
	// Unseen is a character whose count the tracker does not hold yet (it
	// is seeded from the store the first time the game changes or uses the
	// orbs): Orbs is then not known here, and the answer gives the stored
	// count (round 945).
	Unseen bool
	// Active is a berserk running now; Remaining its time left.
	Active    bool
	Remaining time.Duration
}

// LivePK is the murder book a character in the world carries (loaded from
// the store at its first arrival, saved as it changes and at logout).
type LivePK struct {
	// State is the PvP state: pvp.StateNeutral, StateAssaulter or
	// StateMurderer.
	State                 byte
	Daily, Total, Penalty int
	// Keeper is the PenaltyKeeper's seconds left, 0 for none.
	Keeper int
}

// LiveBuff is one record of a character's buff book.
type LiveBuff struct {
	SkillID int64
	Level   int
	// Timed is a buff that ends on its own; Remaining is its time left.
	Timed     bool
	Remaining time.Duration
}

// BerserkJSON is a character's berserk in the world.
type BerserkJSON struct {
	Orbs        int   `json:"orbs"`
	Active      bool  `json:"active"`
	RemainingMs int64 `json:"remaining_ms"`
}

// PKJSON is a character's murder record: the counters and the keeper are
// kept (stored, or the world's book for a character in the world); the
// state only in the world (null for a character that is not).
type PKJSON struct {
	State         *string `json:"state"`
	Daily         int     `json:"daily"`
	Total         int     `json:"total"`
	Penalty       int     `json:"penalty"`
	KeeperSeconds int     `json:"keeper_seconds"`
}

// BuffJSON is one active buff.
type BuffJSON struct {
	SkillID int64 `json:"skill_id"`
	// Code is the skill table's code, absent when the table has no row.
	Code  string `json:"code,omitempty"`
	Level int    `json:"level"`
	// RemainingMs is the time left, null for a buff with no duration.
	RemainingMs *int64 `json:"remaining_ms"`
}

// PKStateName is a PvP state's name: neutral, assaulter or murderer.
func PKStateName(state byte) string {
	switch state {
	case pvp.StateAssaulter:
		return "assaulter"
	case pvp.StateMurderer:
		return "murderer"
	}
	return "neutral"
}

// JobSuitName is a job state's name: the worn suit's TypeID4 (1 trader,
// 2 thief, 3 hunter) or none (pcspawn.JobStateNone, 4).
func JobSuitName(state byte) string { return jobKindName(jobs.Kind(state)) }

// fields931 fills the round's fields of out: the title and the stored PK
// record from the stores; for a character in the world (live) the berserk,
// the PK book and its state, the suit and the buffs from the running world.
func (s *Server) fields931(ctx context.Context, ch *character.Character, out *CharacterJSON, lv LiveCharacter, live bool) error {
	r := s.reads()
	if r.Titles != nil {
		level, custom, err := r.Titles.Title(ctx, ch.ID)
		switch {
		case errors.Is(err, character.ErrNotFound):
		case err != nil:
			return err
		default:
			n := int(level)
			out.HwanLevel, out.CustomTitle = &n, custom
		}
	}
	switch {
	case live && lv.PK != nil:
		st := PKStateName(lv.PK.State)
		out.PK = &PKJSON{State: &st, Daily: lv.PK.Daily, Total: lv.PK.Total, Penalty: lv.PK.Penalty, KeeperSeconds: lv.PK.Keeper}
	case r.PK != nil:
		rec, err := r.PK.PK(ctx, ch.ID)
		switch {
		case errors.Is(err, character.ErrNotFound):
		case err != nil:
			return err
		default:
			out.PK = &PKJSON{Daily: rec.Daily, Total: rec.Total, Penalty: rec.Penalty, KeeperSeconds: rec.Keeper}
		}
	}
	if !live {
		return nil
	}
	if b := lv.Berserk; b != nil {
		orbs := b.Orbs
		if b.Unseen {
			// Round 945: not seeded yet, so the stored count is the live
			// one (clamped as the seeding clamps it).
			orbs = min(max(ch.HwanCount, 0), 5)
		}
		out.Berserk = &BerserkJSON{Orbs: orbs, Active: b.Active, RemainingMs: b.Remaining.Milliseconds()}
		out.BerserkOrbs = orbs
	}
	if lv.JobSuit != 0 {
		n := JobSuitName(lv.JobSuit)
		out.JobSuit = &n
	}
	if lv.Buffs != nil {
		codes := map[int64]string{}
		out.Buffs = make([]BuffJSON, 0, len(lv.Buffs))
		for _, b := range lv.Buffs {
			bj := BuffJSON{SkillID: b.SkillID, Level: b.Level, Code: s.skillCode(ctx, b.SkillID, codes)}
			if b.Timed {
				ms := b.Remaining.Milliseconds()
				bj.RemainingMs = &ms
			}
			out.Buffs = append(out.Buffs, bj)
		}
	}
	return nil
}

// skillCode is the skill table's code for id, "" without a table or a row.
func (s *Server) skillCode(ctx context.Context, id int64, cache map[int64]string) string {
	if code, ok := cache[id]; ok {
		return code
	}
	code := ""
	if t := s.reads().Skills; t != nil {
		if sk, err := t.GetSkill(ctx, id); err == nil && sk != nil {
			code = sk.BasicCode
		}
	}
	cache[id] = code
	return code
}
