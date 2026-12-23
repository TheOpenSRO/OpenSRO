package session

// The flag match (round 1040; READ s:0x6641e0..0x665bd0): the white flags
// stand on poles in the middle. A player pulls one off -- or off the enemy's
// pole -- in five seconds, carries it under a buff that forbids fighting, and
// sets it on a bare pole of the own side in five more. A death, or sixty
// seconds, drops it, and a flag on the ground is anybody's at a click.

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const (
	arenaPole     = "NPC_BATTLE_ARENA_FLAGWAR_FLAGPOLE_"
	arenaFullPole = "NPC_BATTLE_ARENA_FLAGWAR_FLAP_FLAGPOLE_"
	arenaLoose    = "NPC_BATTLE_ARENA_FLAGWAR_FLAG"
	arenaCarry    = "SKILL_BATTLE_ARENA_FLAG_GET_01"
	// arenaWhite is a pole of neither team.
	arenaWhite = 2
	// arenaWorkReach is how far a player may shift while working at a pole
	// (OURS: the original binds the character).
	arenaWorkReach = 5.0
)

var arenaColours = [3]string{"RED", "BLUE", "WHITE"}

// arenaPoleObj is one pole.
type arenaPoleObj struct {
	at    gameworld.WorldNPC
	owner int
	full  bool
	uid   uint32
	// worker is who is at it, done when the five seconds are over.
	worker int64
	from   world.Position
	done   time.Time
}

func (p *arenaPoleObj) code() string {
	if p.full {
		return arenaFullPole + arenaColours[p.owner]
	}
	return arenaPole + arenaColours[p.owner]
}

// poleOf reads a pole's codename.
func poleOf(code string) (owner int, full, ok bool) {
	rest, full := strings.CutPrefix(code, arenaFullPole)
	if !full {
		if rest, ok = strings.CutPrefix(code, arenaPole); !ok {
			return 0, false, false
		}
	}
	for i, c := range arenaColours {
		if rest == c {
			return i, full, true
		}
	}
	return 0, false, false
}

// arenaFlags is the flags of one match.
type arenaFlags struct {
	m  *arenaMatch
	mu sync.Mutex
	// poles by place; loose is the flags on the ground by uid; carriers since
	// when each carries.
	poles    []*arenaPoleObj
	loose    map[uint32]bool
	carriers map[int64]time.Time
}

func newArenaFlags(m *arenaMatch, ref *gameworld.WorldRef) *arenaFlags {
	f := &arenaFlags{m: m, loose: map[uint32]bool{}, carriers: map[int64]time.Time{}}
	for _, n := range ref.NPCs {
		if owner, full, ok := poleOf(n.Code); ok {
			f.poles = append(f.poles, &arenaPoleObj{at: n, owner: owner, full: full})
		}
	}
	return f
}

func (f *arenaFlags) carrying(id int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.carriers[id]
	return ok
}

// standing is how many poles of a team's own colour carry a flag.
func (f *arenaFlags) standing(team int) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.poles {
		if p.full && p.owner == team {
			n++
		}
	}
	return n
}

// stand puts the poles up.
func (f *arenaFlags) stand(context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.poles {
		f.renewLocked(p)
	}
}

// renewLocked swaps a pole's object for the one of its state.
func (f *arenaFlags) renewLocked(p *arenaPoleObj) {
	if p.uid != 0 {
		removeWorldNPC(f.m.w, p.uid)
	}
	p.uid = addWorldNPC(f.m.w, p.code(), p.at.Region, p.at.X, p.at.Y, p.at.Z)
}

// touch is a player's click on object uid. handled is false for anything that
// is no flag and no pole.
func (f *arenaFlags) touch(ctx context.Context, e world.Entity, uid uint32) (handled bool) {
	id := e.CharacterID
	team, ok := f.m.teamOf(id)
	f.m.mu.Lock()
	plays := f.m.phase == arenaPlays
	f.m.mu.Unlock()
	now := f.m.r.d.Now()
	f.mu.Lock()
	defer f.mu.Unlock()
	_, carries := f.carriers[id]
	if f.loose[uid] {
		switch {
		case !ok || !plays || e.Life == world.LifeDead:
		case carries:
			arenaSend(id, arena.NewsHasFlag())
		case arenaSafe(e):
			arenaSend(id, arena.NewsSafeZone())
		default:
			delete(f.loose, uid)
			removeWorldNPC(f.m.w, uid)
			f.takeLocked(id, team, now)
		}
		return true
	}
	for _, p := range f.poles {
		if p.uid != uid {
			continue
		}
		if !ok || !plays || e.Life == world.LifeDead {
			return true
		}
		switch {
		case carries && p.full:
			arenaSend(id, arena.NewsHasFlag())
		case carries && p.owner != int(team), !carries && (!p.full || p.owner == int(team)):
			// Another side's bare pole, or one's own flag: nothing happens.
		case p.worker == id:
		case p.worker != 0 && carries:
			arenaSend(id, arena.NewsBeingSet())
		case p.worker != 0:
			arenaSend(id, arena.NewsBeingTaken())
		default:
			f.quitLocked(id)
			p.worker, p.from, p.done = id, e.Pos, now.Add(arena.PlaceTime)
			arenaSend(id, arena.NewsPlacing())
		}
		return true
	}
	return false
}

// arenaSafe reports a safe region of the layer.
func arenaSafe(e world.Entity) bool {
	if safeRegions.Load() == nil {
		return false
	}
	_, ok := safeRegionAt(e.Zone, e.Pos.X, e.Pos.Z)
	return ok
}

func (f *arenaFlags) quitLocked(id int64) {
	for _, p := range f.poles {
		if p.worker == id {
			p.worker, p.done = 0, time.Time{}
		}
	}
}

// takeLocked puts a flag in a player's hands.
func (f *arenaFlags) takeLocked(id int64, team uint8, now time.Time) {
	f.carriers[id] = now
	carryBuff(f.m.r.d.SkillRefs, arenaCarry, f.m.w.Hub, id, true)
	f.m.mu.Lock()
	who := f.m.names[id]
	sides := make(map[int64]uint8, len(f.m.team))
	for o, t := range f.m.team {
		sides[o] = t
	}
	f.m.mu.Unlock()
	for o, t := range sides {
		arenaSend(o, arena.NewsFlagTaken(t == team, who))
	}
}

// drop lets a player's flag fall where the player is, and ends any work.
func (f *arenaFlags) drop(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropLocked(id)
}

func (f *arenaFlags) dropLocked(id int64) {
	f.quitLocked(id)
	if _, ok := f.carriers[id]; !ok {
		return
	}
	delete(f.carriers, id)
	carryBuff(f.m.r.d.SkillRefs, arenaCarry, f.m.w.Hub, id, false)
	// OURS: with its carrier gone from the world the flag falls at the
	// middle, where a white pole stands, so that no flag is ever lost.
	var uid uint32
	if e, ok := f.m.w.Hub.EntityByCharacterID(id); ok {
		region, lx, lz := regionLocalOf(e.Zone, e.Pos)
		uid = addWorldNPC(f.m.w, arenaLoose, region, lx, e.Pos.Y, lz)
	} else {
		for _, p := range f.poles {
			if p.owner == arenaWhite {
				uid = addWorldNPC(f.m.w, arenaLoose, p.at.Region, p.at.X, p.at.Y, p.at.Z)
				break
			}
		}
	}
	if uid != 0 {
		f.loose[uid] = true
	}
	f.m.tell(arena.NewsDropped())
}

// tick ends the five seconds at the poles and the sixty of a carrier.
func (f *arenaFlags) tick(_ context.Context, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	scored := false
	for _, p := range f.poles {
		if p.worker == 0 {
			continue
		}
		id := p.worker
		e, ok := f.m.w.Hub.EntityByCharacterID(id)
		if !ok || e.Life == world.LifeDead || groundDistance(e.Pos, p.from) > arenaWorkReach {
			p.worker = 0
			continue
		}
		if now.Before(p.done) {
			continue
		}
		p.worker = 0
		team, _ := f.m.teamOf(id)
		_, carries := f.carriers[id]
		if carries == p.full {
			continue
		}
		p.full = carries
		f.renewLocked(p)
		scored = true
		if !carries {
			f.takeLocked(id, team, now)
			continue
		}
		delete(f.carriers, id)
		carryBuff(f.m.r.d.SkillRefs, arenaCarry, f.m.w.Hub, id, false)
		f.m.mu.Lock()
		who := f.m.names[id]
		f.m.mu.Unlock()
		f.m.tell(arena.NewsInstalled(team, who))
	}
	var tired []int64
	for id, since := range f.carriers {
		if now.Sub(since) > arena.CarryTime {
			tired = append(tired, id)
		}
	}
	sort.Slice(tired, func(i, j int) bool { return tired[i] < tired[j] })
	for _, id := range tired {
		f.dropLocked(id)
	}
	if scored {
		f.m.mu.Lock()
		f.m.newBoard = true
		f.m.mu.Unlock()
	}
}

// arenaTouch is a click on an object of a flag match.
func arenaTouch(ctx context.Context, hub *world.Hub, e world.Entity, uid uint32) bool {
	m := arenaMatchIn(hub)
	return m != nil && m.flags != nil && m.flags.touch(ctx, e, uid)
}

// arenaBusy reports a character who may neither strike nor cast: it carries a
// flag.
func arenaBusy(id int64) bool {
	m := arenaMatchOf(id)
	return m != nil && m.flags != nil && m.flags.carrying(id)
}
