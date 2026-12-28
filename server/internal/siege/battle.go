package siege

import (
	"slices"
	"time"
)

// Round 1058: a fortress's battle, its rules alone (docs/protocol/siege.md,
// "The battle"). One goroutine at a time uses a Battle.

// StructKind is a structure's TypeID4 (type 1,2,5).
type StructKind uint8

const (
	Heart        StructKind = 1
	GuardTower   StructKind = 2
	Gate         StructKind = 3
	Position     StructKind = 4 // a defensive position
	Headquarters StructKind = 5
	Barricade    StructKind = 6
	// Flag is a guild's flag, TypeID4 2 of type 1,2,4 in the original; OURS: a
	// kind here, since it is hit as the structures are.
	Flag StructKind = 7
)

// StateBroken is a structure's state bit at 0 health.
const StateBroken uint16 = 1

// Struct is one structure of a fortress. ID is its event zone's.
type Struct struct {
	ID        int
	Kind      StructKind
	Level     int // of the codes that end in _00.._04
	Guild     int64
	HP, MaxHP int
	State     uint16
}

// lowest is a kind's first upgrade level: a defensive position starts as its
// bare place, with no health.
func (k StructKind) lowest() int {
	if k == Position {
		return 0
	}
	return 1
}

// Broken reports a structure at 0 health.
func (s *Struct) Broken() bool { return s.State&StateBroken != 0 }

// Side is where a guild stands in a war.
type Side uint8

const (
	Outsider Side = iota
	Defender
	Attacker
)

// Battle is one fortress's war. Holder is the guild that holds it now: the
// owner until the heart first breaks, then the guild that took it. The owner
// changes only at the end.
type Battle struct {
	Fortress      int64
	Owner, Holder int64
	Structs       []*Struct
	// MaxHP is a kind's health at an upgrade level.
	MaxHP func(StructKind, int) int
	// Allied reports two guilds of one union.
	Allied func(a, b int64) bool

	signed  []int64 // the guilds that signed up to attack
	union   []int64 // and those to defend beside the holder
	heart   []guildDamage
	records map[int64]*Record
	// unsealed is when the last guard tower fell, zero while one stands.
	unsealed time.Time
	// closed is when a capture shut the attackers out (entry.go).
	closed time.Time
}

type guildDamage struct {
	guild int64
	sum   int64
}

// NewBattle starts a war over a fortress with its sign-ups.
func NewBattle(f Fortress, structs []*Struct, requests []Request, maxHP func(StructKind, int) int, allied func(a, b int64) bool) *Battle {
	b := &Battle{Fortress: f.ID, Owner: f.GuildID, Holder: f.Holder(), Structs: structs, MaxHP: maxHP, Allied: allied, records: map[int64]*Record{}}
	for _, r := range requests {
		switch {
		case r.Fortress != f.ID:
		case r.AsUnion:
			b.union = append(b.union, r.GuildID)
		default:
			b.signed = append(b.signed, r.GuildID)
		}
	}
	return b
}

func (b *Battle) friends(x, y int64) bool {
	return x != 0 && y != 0 && (x == y || b.Allied != nil && b.Allied(x, y))
}

// Standing is a copy of b that only answers SideOf, for a caller that must
// not ask Allied under b's lock (round 1252).
func (b *Battle) Standing() *Battle {
	return &Battle{Owner: b.Owner, Holder: b.Holder, signed: slices.Clone(b.signed), Allied: b.Allied}
}

// SideOf is where a guild stands (READ s:0x61ee70, s:0x61d300): the holder
// and its union defend; the guilds that signed up, their unions and an owner
// that lost its fortress attack; the rest have no business in there.
func (b *Battle) SideOf(guild int64) Side {
	switch {
	case guild == 0:
		return Outsider
	case b.friends(guild, b.Holder):
		return Defender
	case guild == b.Owner:
		return Attacker
	}
	for _, g := range b.signed {
		if b.friends(guild, g) {
			return Attacker
		}
	}
	return Outsider
}

// HasPart reports the fortress's owner or holder, or a guild that signed up.
func (b *Battle) HasPart(guild int64) bool {
	return guild != 0 && (guild == b.Owner || guild == b.Holder || slices.Contains(b.signed, guild) || slices.Contains(b.union, guild))
}

// SealTime is how long the heart's seal takes to come off once every guard
// tower is down (READ s:0x601081).
const SealTime = 180 * time.Second

// HeartSealed is why the heart cannot be hit yet (READ s:0x52bf90), 0 when it
// can.
func (b *Battle) HeartSealed(now time.Time) int {
	towers := false
	for _, s := range b.Structs {
		if s.Kind == GuardTower {
			if !s.Broken() {
				return ErrTowersStand
			}
			towers = true
		}
	}
	if towers && now.Sub(b.unsealed) < SealTime {
		return ErrSealOpening
	}
	return 0
}

// Unseal starts the seal's time when fallen, just broken, was the last guard
// tower. A war that starts without one standing has no such time (READ
// s:0x600cbf, s:0x600ffb: it is 0 then).
func (b *Battle) Unseal(fallen *Struct, now time.Time) bool {
	if fallen.Kind != GuardTower || !b.unsealed.IsZero() || b.HeartSealed(now) != 0 {
		return false
	}
	b.unsealed = now
	return true
}

// Blow is what a hit on a structure did.
type Blow struct {
	Refusal int // an Err code, 0 for a hit
	Damage  int
	Broke   bool
	// Taken is the guild that has the fortress now, 0 for none.
	Taken int64
}

// MayHit is why a guild's member cannot hit a structure, 0 when it can (READ
// s:0x52bf90). A gate is anybody's to hit, its own guild's too, while it is
// whole and shut.
func (b *Battle) MayHit(s *Struct, guild int64) int {
	own := b.friends(guild, s.Guild)
	switch {
	case s.Guild == 0:
	case s.Kind == Flag:
		if own {
			return ErrCannotAttackAlly
		}
	case s.Kind == Headquarters:
		if own {
			return ErrOnlyDefenders
		}
		if s.HP <= 0 {
			return ErrCampEmpty
		}
	case s.Kind == Gate:
		if s.State != 0 {
			return ErrWrongTarget
		}
	case own:
		return ErrOnlyAttackers
	}
	return 0
}

// Hit is a guild member's blow (READ s:0x52bf90, s:0x52d920): only the
// weapon's plain attack harms a structure. basic says it was that.
func (b *Battle) Hit(s *Struct, guild int64, damage int, basic bool) Blow {
	if code := b.MayHit(s, guild); code != 0 {
		return Blow{Refusal: code}
	}
	if !basic || damage <= 0 || s.HP <= 0 {
		return Blow{}
	}
	out := Blow{Damage: min(damage, s.HP)}
	s.HP -= out.Damage
	if s.Kind == Heart && guild != 0 {
		b.hurtHeart(guild, int64(out.Damage))
	}
	if s.HP > 0 {
		return out
	}
	out.Broke = true
	if s.Kind == Headquarters {
		s.Unbuild()
		return out
	}
	s.State |= StateBroken
	if s.Kind == Heart {
		if out.Taken = b.taker(); out.Taken != 0 {
			b.capture(out.Taken)
		}
	}
	return out
}

// Unbuild leaves a headquarters' bare place, nobody's (READ s:0x634fd0: a broken
// one goes back to its first object, without a guild).
func (s *Struct) Unbuild() { s.Guild, s.Level, s.HP, s.MaxHP, s.State = 0, 0, 0, 0, 0 }

func (b *Battle) hurtHeart(guild, damage int64) {
	for i := range b.heart {
		if b.heart[i].guild == guild {
			b.heart[i].sum += damage
			return
		}
	}
	b.heart = append(b.heart, guildDamage{guild, damage})
}

// taker is the guild that hurt the heart most, the first of equals; not the
// one that broke it (READ s:0x62a5b0).
func (b *Battle) taker() int64 {
	var best guildDamage
	for _, g := range b.heart {
		if g.sum > best.sum {
			best = g
		}
	}
	return best.guild
}

// capture gives the fortress to guild and the war goes on: barricades go,
// headquarters are nobody's again, and the heart, towers, gates and positions
// stand whole under the new holder, an upgrade level lower (READ, the
// original's procedure for it).
func (b *Battle) capture(guild int64) {
	b.Holder = guild
	b.clearField()
	for _, s := range b.Structs {
		if s.Kind <= Position {
			b.restore(s, guild, max(s.Kind.lowest(), s.Level-1))
		}
	}
}

func (b *Battle) clearField() {
	b.heart, b.unsealed = nil, time.Time{}
	b.Structs = slices.DeleteFunc(b.Structs, func(s *Struct) bool { return s.Kind == Barricade })
	for _, s := range b.Structs {
		if s.Kind == Headquarters {
			s.Unbuild()
		}
	}
}

func (b *Battle) restore(s *Struct, guild int64, level int) {
	s.Guild, s.Level, s.State = guild, level, 0
	s.MaxHP = b.MaxHP(s.Kind, level)
	s.HP = s.MaxHP
}

// Finish ends the war and is the guild that owns the fortress from now on. A
// new owner starts at the lowest upgrade level; an owner that kept its
// fortress keeps its structures as the war left them.
func (b *Battle) Finish() (owner int64, changed bool) {
	b.clearField()
	changed = b.Holder != 0 && b.Holder != b.Owner
	if changed {
		b.Owner = b.Holder
		for _, s := range b.Structs {
			if s.Kind <= Position {
				b.restore(s, b.Owner, s.Kind.lowest())
			}
		}
	}
	b.signed, b.records = nil, map[int64]*Record{}
	return b.Owner, changed
}

// Rank is a battle rank: the kills it takes and the skill it puts on.
type Rank struct {
	Kills int
	Skill int64
}

// Kill counts a character's kill. rank is its rank now, 0 for none; up says
// this kill earned it (READ s:0x61f580).
func (b *Battle) Kill(character int64, ranks []Rank) (rank int, up bool) {
	own := b.record(character)
	own.Kills++
	n := own.Kills
	for _, r := range ranks {
		if n >= r.Kills {
			rank++
			up = n == r.Kills
		}
	}
	return rank, up
}
