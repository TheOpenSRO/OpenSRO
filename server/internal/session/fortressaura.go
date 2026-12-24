package session

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The skill a flag or a headquarters keeps on its own guild (READ s:0x48cea0,
// s:0x5a1bb0: every 300 ms, whoever of the guild is nearer than the row's
// radius, as many as the row takes; who walks off loses it at once).

const fortressAuraEvery = 300 * time.Millisecond

type fortressAura struct {
	row       *refdata.Skill
	radius    float64
	most      int
	listeners map[int64]uint32 // the buff's token by character
	pulse     time.Duration
	pulsed    time.Time
}

// auraOf reads s's skill, nil without one.
func (f *fortressField) auraOf(s *fortressStruct) *fortressAura {
	h, id := skillJobRefs.Load(), f.objects[s.codeName].Skill
	if h == nil || id == 0 {
		return nil
	}
	row, err := h.r.GetSkill(context.Background(), id)
	if err != nil || row == nil || !row.HasParams() {
		slog.Warn("fortress: an object without its skill", "code", s.codeName, "skill", id, "err", err)
		return nil
	}
	for _, v := range row.Runs().All("efr") {
		if len(v) >= 6 && v[0] == 3 && v[1] == 1 {
			return &fortressAura{row: row, radius: float64(v[2]), most: int(v[3]), listeners: map[int64]uint32{},
				pulse: time.Duration(pulsMs(row)) * time.Millisecond, pulsed: time.Now()}
		}
	}
	return nil
}

// stop ends the buffs. f.mu is held; the buffs' locks are taken after it is
// free again.
func (a *fortressAura) stop(f *fortressField) {
	if a == nil {
		return
	}
	left := a.listeners
	a.listeners, a.row = nil, nil
	if len(left) > 0 {
		go func() {
			for id, token := range left {
				endAura(f.hub, id, token)
			}
		}()
	}
}

func endAura(hub *world.Hub, id int64, token uint32) {
	l := buffLock(id)
	l.Lock()
	defer l.Unlock()
	if ended, sp := buffBooks.EndToken(id, token); len(ended) > 0 {
		broadcastBuffEnd(zoneOf(hub, id), id, ended, sp)
	}
}

// auraWork is one aura's pass, off f.mu.
type auraWork struct {
	a     *fortressAura
	row   *refdata.Skill
	uid   uint32
	guild int64
	zone  string
	pos   world.Position
	have  map[int64]uint32
	heal  bool
}

// tend takes away what has stood its time and brings the auras up to who
// stands in them. One caller at a time.
func (f *fortressField) tend(ctx context.Context, now time.Time) {
	f.mu.Lock()
	var work []auraWork
	for _, s := range append([]*fortressStruct(nil), f.flags...) {
		if !now.Before(s.until) {
			f.takeFlag(s)
		}
	}
	for _, s := range f.standing() {
		a := s.aura
		if a == nil || a.row == nil {
			continue
		}
		w := auraWork{a: a, row: a.row, uid: s.uid, guild: s.Guild, zone: s.zone, pos: s.pos, have: a.listeners}
		if a.pulse > 0 && now.Sub(a.pulsed) >= a.pulse {
			w.heal, a.pulsed = true, now
		}
		work = append(work, w)
	}
	var guards []int64
	for id, g := range f.guards {
		if _, alive := f.monsters.Get(id); !alive || !g.posted() && !now.Before(g.until) {
			guards = append(guards, id)
		}
	}
	pulses := f.duePulses(now)
	f.mu.Unlock()
	f.dismiss(guards)
	for _, p := range pulses {
		f.pulse(ctx, p)
	}
	if len(work) == 0 {
		return
	}
	all := f.hub.AllEntities()
	for _, w := range work {
		next := f.auraPass(ctx, w, all, now)
		f.mu.Lock()
		if w.a.row == nil { // it went meanwhile, and ended what it knew of
			f.mu.Unlock()
			for id, token := range next {
				endAura(f.hub, id, token)
			}
			continue
		}
		w.a.listeners = next
		f.mu.Unlock()
	}
}

func (f *fortressField) auraPass(ctx context.Context, w auraWork, all []world.Entity, now time.Time) map[int64]uint32 {
	type near struct {
		e    world.Entity
		dist float64
	}
	var in []near
	for _, e := range all {
		if e.Zone != w.zone || e.Life != world.LifeAlive || e.Session == nil {
			continue
		}
		d := dist3(e.Pos, w.pos)
		if d >= w.a.radius {
			continue
		}
		if g := guildOfCharacter(ctx, e.CharacterID); g != nil && g.ID == w.guild {
			in = append(in, near{e, d})
		}
	}
	// Who has it keeps it; the nearest of the others fill what is left.
	slices.SortStableFunc(in, func(a, b near) int {
		_, x := w.have[a.e.CharacterID]
		_, y := w.have[b.e.CharacterID]
		if x != y {
			if x {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.dist, b.dist)
	})
	if w.a.most > 0 && len(in) > w.a.most {
		in = in[:w.a.most]
	}
	next := map[int64]uint32{}
	for _, n := range in {
		id := n.e.CharacterID
		token, had := w.have[id]
		if !had || !hasBuffToken(id, token) {
			if token = f.wearAura(w, id, now); token == 0 {
				continue
			}
		}
		next[id] = token
	}
	for id, token := range w.have {
		if next[id] != token {
			endAura(f.hub, id, token)
		}
	}
	if w.heal {
		d := f.combatDeps()
		for id := range next {
			if hp, mp := hotAmounts(d, id, id, w.row); hp > 0 || mp > 0 {
				hotTick(d, id, hp, mp)
			}
		}
	}
	return next
}

// wearAura puts the skill on one character, 0 when it has one of the kind.
func (f *fortressField) wearAura(w auraWork, id int64, now time.Time) uint32 {
	l := buffLock(id)
	l.Lock()
	defer l.Unlock()
	for _, rec := range buffBooks.Active(id) {
		if rec.SkillID == w.row.ID || w.row.GroupID != 0 && rec.GroupID == w.row.GroupID {
			return 0
		}
	}
	if startBuffOnLocked(f.hub, w.row, int64(w.uid), id, now) != startDone {
		return 0
	}
	return songRecord(id, int64(w.uid), w.row.ID, now)
}

// tendFortressItems is the war's quick tick.
func tendFortressItems(ctx context.Context) {
	if f := fortressStanding.Load(); f != nil && fortressPeriods()&siege.PeriodWar != 0 {
		f.tend(ctx, time.Now())
	}
}

// A heart and a tower past its first level hurt whoever attacks the fortress:
// every 'puls' of their skill's row, all its states on the enemies near it
// (READ, the characterdata rows' skills; that only a war sets them off is
// INFERRED from s:0x52cd50).

type towerPulse struct {
	row    *refdata.Skill
	every  time.Duration
	radius float64
	most   int
	uid    uint32
	level  int
	holder int64
	zone   string
	pos    world.Position
}

// duePulses are the ones whose time has come. f.mu is held.
func (f *fortressField) duePulses(now time.Time) []towerPulse {
	var due []towerPulse
	for _, s := range f.structs {
		b := f.battles[s.fortress]
		if b == nil || s.gone || s.Kind != siege.Heart && s.Kind != siege.GuardTower || s.Broken() || now.Before(s.pulseAt) {
			continue
		}
		p, ok := f.pulseOf(s.codeName)
		if !ok {
			s.pulseAt = now.Add(time.Minute)
			continue
		}
		s.pulseAt = now.Add(p.every)
		p.uid, p.level, p.holder, p.zone, p.pos = s.uid, s.Level, b.Holder, s.zone, s.pos
		due = append(due, p)
	}
	return due
}

func (f *fortressField) pulseOf(code string) (towerPulse, bool) {
	h, id := skillJobRefs.Load(), f.objects[code].Skill
	if h == nil || id == 0 {
		return towerPulse{}, false
	}
	row, err := h.r.GetSkill(context.Background(), id)
	if err != nil || row == nil || row.StatusParams == "" || pulsMs(row) <= 0 {
		return towerPulse{}, false
	}
	for _, v := range row.Runs().All("efr") {
		if len(v) >= 6 && v[5]&efrHostile != 0 {
			return towerPulse{row: row, every: time.Duration(pulsMs(row)) * time.Millisecond, radius: float64(v[2]), most: int(v[3])}, true
		}
	}
	return towerPulse{}, false
}

func (f *fortressField) pulse(ctx context.Context, p towerPulse) {
	type near struct {
		id   int64
		dist float64
	}
	var in []near
	for _, e := range f.hub.ViewAt(p.zone, p.pos) {
		if e.Zone != p.zone || e.Life != world.LifeAlive || e.Session == nil {
			continue
		}
		if d := dist3(e.Pos, p.pos); d <= p.radius {
			if g := guildOfCharacter(ctx, e.CharacterID); g == nil || p.holder == 0 || g.ID != p.holder && !guildsAllied(g.ID, p.holder) {
				in = append(in, near{e.CharacterID, d})
			}
		}
	}
	slices.SortFunc(in, func(a, b near) int { return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.id, b.id)) })
	if p.most > 0 && len(in) > p.most {
		in = in[:p.most]
	}
	d := f.combatDeps()
	sd := strikeDeps{chars: d.chars, eq: d.eq, items: d.items, mp: d.mp, hub: d.hub, potions: d.potions}
	for _, n := range in {
		statusFX.applyStateToPlayer(ctx, sd, int64(p.uid), p.level, true, p.row.ID, p.row.StatusParams, n.id, p.row)
	}
}
