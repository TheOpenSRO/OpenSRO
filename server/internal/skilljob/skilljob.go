// Package skilljob keeps the item-started skill jobs (round 838): the buffs
// an item's use starts as a type-0 timed job, CTJ_SkillKeeper in
// SR_GameServer.exe -- a composite scroll's USU1 entry (GObjPC::FUN_0049f590)
// and a 3/3/13/1..3 item's bound skill (CGItemExpendable::UseByKind 0x0049c2b0
// cases 1-3 -> FUN_0059b8d0 -> GObjPC::FUN_0049a390(0, skill, dura / 1000)).
//
// READ: the engine's timed jobs outlive the character object -- the job's
// start (CTJ_SkillKeeper slot 12, 0x650e70) rebuilds the buff from the
// job's own __time32_t end stamp, so a relog finds the buff running with
// what is left of it. OpenSRO's buff book goes with the character
// (WorldDisconnectHandler), so the job is what remembers the buff: one row
// per (character, skill) with the moment it ends.
//
// OURS: the storage (retail keeps its timed jobs in its own tables, which
// were not read), and that a row stays after its end until the character's
// next entry drops it.
//
// Round 893: a job is paused while its owner is offline. MEASURED: an
// item's speed buff of 1,800 s with 29:35 left at a logout came back 241 s
// later with 28:41 left (54 s used, the time online); a 3,600 s one the
// same way. A cast war cry with 13:43 left did not come back.
// READ: the job's row keeps the seconds left (_ADDTIMEDJOB's TimeToKeep,
// s:0x650980), and the login's restore (s:0x4eae70 -> the factory s:0x655be0
// -> slot 12 s:0x650e70) starts the buff on them. A cast skill's buff never
// has a job (only FUN_0059b8d0 for a skill with both a buff and a duration,
// reached from an item's use and system grants, adds one, s:0x59b916), so it
// ends at the logout.
package skilljob

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Job is one running item-started skill job.
type Job struct {
	CharacterID int64
	SkillID     int64
	// ItemID is the item whose use started it (logs; 0 when unknown).
	ItemID int64
	// Until is when the job, and its buff, ends.
	Until time.Time
	// Left, when above 0, is the time the job had left when its owner
	// logged out (round 893): the job is paused and Until is not its end
	// any more; the next entry restarts it with Left to run (Resume).
	Left time.Duration
}

// Paused reports whether the job waits for its owner's next entry.
func (j Job) Paused() bool { return j.Left > 0 }

// Pause is the job at its owner's logout at now: paused with what was left
// of it. ok is false when it had already ended (nothing to keep). A job
// already paused is paused again from its Until, so a late second pause
// (a stale session's leaving) keeps the right time.
func (j Job) Pause(now time.Time) (Job, bool) {
	left := j.Until.Sub(now)
	if left <= 0 {
		return j, false
	}
	j.Left = left.Truncate(time.Millisecond)
	if j.Left <= 0 {
		j.Left = time.Millisecond
	}
	return j, true
}

// Resume is a paused job restarted at now with its Left to run.
func (j Job) Resume(now time.Time) Job {
	if j.Left > 0 {
		j.Until = now.Add(j.Left)
		j.Left = 0
	}
	return j
}

// Store keeps the jobs.
type Store interface {
	// Put records a job, replacing the character's job of the same skill.
	Put(ctx context.Context, j Job) error
	// List returns the character's jobs, every one, oldest end first.
	List(ctx context.Context, characterID int64) ([]Job, error)
	// Delete drops the character's job of a skill (none is not an error).
	Delete(ctx context.Context, characterID, skillID int64) error
	// DeleteEnded drops the character's jobs that ended at or before now
	// (a paused job has not ended).
	DeleteEnded(ctx context.Context, characterID int64, now time.Time) error
}

// MemStore is the in-memory Store (a server with no database).
type MemStore struct {
	mu   sync.Mutex
	jobs map[int64]map[int64]Job
}

// NewMemStore returns an empty MemStore.
func NewMemStore() *MemStore { return &MemStore{jobs: map[int64]map[int64]Job{}} }

// Put implements Store.
func (s *MemStore) Put(_ context.Context, j Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.jobs[j.CharacterID]
	if m == nil {
		m = map[int64]Job{}
		s.jobs[j.CharacterID] = m
	}
	m[j.SkillID] = j
	return nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, characterID int64) ([]Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Job
	for _, j := range s.jobs[characterID] {
		out = append(out, j)
	}
	sortJobs(out)
	return out, nil
}

// Delete implements Store.
func (s *MemStore) Delete(_ context.Context, characterID, skillID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.jobs[characterID]; m != nil {
		delete(m, skillID)
		if len(m) == 0 {
			delete(s.jobs, characterID)
		}
	}
	return nil
}

// DeleteEnded implements Store.
func (s *MemStore) DeleteEnded(_ context.Context, characterID int64, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.jobs[characterID]
	for id, j := range m {
		if !j.Paused() && !now.Before(j.Until) {
			delete(m, id)
		}
	}
	if m != nil && len(m) == 0 {
		delete(s.jobs, characterID)
	}
	return nil
}

func sortJobs(js []Job) {
	sort.Slice(js, func(i, k int) bool {
		if !js[i].Until.Equal(js[k].Until) {
			return js[i].Until.Before(js[k].Until)
		}
		return js[i].SkillID < js[k].SkillID
	})
}
