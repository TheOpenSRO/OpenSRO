package siege

import "time"

// Coming in by an entrance during the war (round 1072, READ s:0x61d3d0).

// EntryWait is how long the attackers stay out after a capture (READ
// s:0x601036).
const EntryWait = 300 * time.Second

// ClearWait is how long after the war's end the ground is cleared (READ
// s:0x600fcb).
const ClearWait = 5 * time.Second

// Why an entrance refuses, in the interaction category.
const (
	ErrEntryJobSuit uint16 = 0x1c1a
	ErrEntryFull    uint16 = 0x1c1b
	ErrEntryNoPart  uint16 = 0x1c1c
	ErrEntryClosed  uint16 = 0x1c1e
)

// CloseEntry keeps the attackers out from now on, for EntryWait.
func (b *Battle) CloseEntry(now time.Time) { b.closed = now }

// EntryLeft is what is left of the attackers' wait, 0 for none.
func (b *Battle) EntryLeft(now time.Time) time.Duration { return left(b.closed, EntryWait, now) }

// SealLeft is what is left of the heart's seal once it comes off, 0 for none.
func (b *Battle) SealLeft(now time.Time) time.Duration { return left(b.unsealed, SealTime, now) }

func left(since time.Time, wait time.Duration, now time.Time) time.Duration {
	if since.IsZero() {
		return 0
	}
	return max(0, wait-now.Sub(since))
}

// Enter is why a member of guild may not come in, 0 when it may. defenders and
// attackers are inside already; users is what the fortress holds, half of it
// for each side, and all of it for the attackers of a fortress nobody owns.
func (b *Battle) Enter(guild int64, defenders, attackers, users int, now time.Time) uint16 {
	inside, room := attackers, users/2
	switch b.SideOf(guild) {
	case Outsider:
		return ErrEntryNoPart
	case Defender:
		inside = defenders
	default:
		if b.EntryLeft(now) > 0 {
			return ErrEntryClosed
		}
		if b.Owner == 0 {
			room = users
		}
	}
	if users > 0 && inside >= room {
		return ErrEntryFull
	}
	return 0
}
