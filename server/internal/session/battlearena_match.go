package session

// One match of the battle arena (round 1040).

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/ctf"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// arenaPhase is where a match stands.
type arenaPhase uint8

const (
	arenaCalled  arenaPhase = iota // told to come, not moved yet
	arenaGathers                   // at the gates
	arenaPlays
	arenaOver // results given, waiting to go home
)

// arenaPrey is one monster place of a score match.
type arenaPrey struct {
	at     gameworld.WorldNPC
	points int
	delay  time.Duration
	due    time.Time
	alive  bool
}

// arenaMatch is one match and its layer.
type arenaMatch struct {
	r    *arenaRun
	kind arena.Kind
	goal arena.Goal
	band uint8
	w    *gameworld.World

	mu       sync.Mutex
	phase    arenaPhase
	names    map[int64]string
	team     map[int64]uint8
	called   time.Time
	started  time.Time
	until    time.Time
	over     time.Time
	noRevive bool
	board    arena.Board
	newBoard bool
	boardAt  time.Time
	clockAt  time.Time
	dead     map[int64]time.Time
	prey     []*arenaPrey
	bodies   map[int64]*arenaPrey
	kills    [2]int
	flags    *arenaFlags
}

// prepare opens a match's layer and calls its players.
func (r *arenaRun) prepare(ctx context.Context, k arena.Kind, g arena.Goal, am arena.Match, now, until time.Time) error {
	mgr := GameWorlds()
	ref := mgr.Ref().WorldByCode(arenaWorldCode(g, am.Size))
	if ref == nil || len(ref.Starts) < 2 {
		return errArenaNoWorld
	}
	w, err := mgr.OpenEvent(ctx, ref.ID, until.Sub(now)+time.Minute, until.Sub(now)+time.Minute)
	if err != nil {
		return err
	}
	m := &arenaMatch{r: r, kind: k, goal: g, band: am.Band, w: w, names: map[int64]string{}, team: map[int64]uint8{},
		called: now, until: until, dead: map[int64]time.Time{}, bodies: map[int64]*arenaPrey{}}
	for side, ps := range am.Teams {
		for _, p := range ps {
			m.team[p.ID] = uint8(side)
		}
	}
	for _, n := range ref.NPCs {
		if g == arena.GoalScore && n.Params[0] == int64(am.Band) && n.Params[2] > 0 {
			for i := int64(0); i < n.Params[2]; i++ {
				m.prey = append(m.prey, &arenaPrey{at: n, points: int(n.Params[1]), delay: time.Duration(n.Params[3]) * time.Second})
			}
		}
	}
	if g == arena.GoalFlag {
		m.flags = newArenaFlags(m, ref)
	}
	r.mu.Lock()
	r.waiting = append(r.waiting, m)
	for id := range m.team {
		r.playing[id] = m
	}
	r.mu.Unlock()
	m.tell(arena.NewsStart(k, g))
	r.d.Logger.Info("arena match made", "world", w.ID.String(), "code", ref.Code, "kind", k, "goal", g, "band", am.Band,
		"red", len(am.Teams[0]), "blue", len(am.Teams[1]))
	return nil
}

func (m *arenaMatch) players() []int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]int64, 0, len(m.team))
	for id := range m.team {
		out = append(out, id)
	}
	return out
}

func (m *arenaMatch) tell(data []byte) {
	for _, id := range m.players() {
		arenaSend(id, data)
	}
}

func (m *arenaMatch) teamOf(id int64) (uint8, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.team[id]
	return t, ok
}

func (m *arenaMatch) attackCode(attacker, target int64) uint16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, okA := m.team[attacker]
	b, okB := m.team[target]
	switch {
	case !okA || !okB || m.phase != arenaPlays:
		return jobs.ErrNoBattleField
	case a == b:
		return jobs.ErrPartyMember
	case m.flags != nil && m.flags.carrying(attacker):
		return jobs.ErrWrongTarget
	}
	return 0
}

// tick moves the match along.
func (m *arenaMatch) tick(ctx context.Context, now time.Time) {
	m.mu.Lock()
	phase, called, started := m.phase, m.called, m.started
	m.mu.Unlock()
	switch phase {
	case arenaCalled:
		if now.Sub(called) >= arenaCountdown {
			m.gather(ctx, now)
		}
	case arenaGathers:
		if now.Sub(started) >= arena.GateTime {
			m.begin(now)
		}
	case arenaPlays:
		m.play(ctx, now)
	case arenaOver:
		// A match that ended before its time (OURS: one side gone) sends the
		// others home as long after its results as any match does.
		m.mu.Lock()
		if m.over.IsZero() {
			m.over = now
		}
		over := m.over
		m.mu.Unlock()
		if now.Sub(over) >= arena.EndBefore {
			m.home(ctx)
		}
	}
	if phase != arenaCalled && m.w.Closed() {
		m.forget()
	}
}

// gather moves the teams to their gates.
func (m *arenaMatch) gather(ctx context.Context, now time.Time) {
	m.mu.Lock()
	m.phase, m.started = arenaGathers, now
	m.mu.Unlock()
	r := m.r
	r.mu.Lock()
	for i, x := range r.waiting {
		if x == m {
			r.waiting = append(r.waiting[:i], r.waiting[i+1:]...)
			break
		}
	}
	r.matches[m.w] = m
	r.mu.Unlock()
	for _, id := range m.players() {
		hub := hubOfChar(openHub(nil), id)
		if hub == nil {
			m.leave(id)
			continue
		}
		e, ok := hub.EntityByCharacterID(id)
		if !ok || e.Session == nil {
			m.leave(id)
			continue
		}
		if code := arenaFit(ctx, e, m.kind); code != 0 {
			arenaSend(id, arena.NewsRefused(code))
			m.leave(id)
			continue
		}
		side, _ := m.teamOf(id)
		at := m.w.Ref.Starts[side]
		eventTeams.Store(id, side) // round 1041: in the records of those who see it arrive
		if err := enterInstanceAt(ctx, e.Session, m.w, &at, "battle arena"); err != nil {
			r.d.Logger.Warn("arena entry failed", "character_id", id, "err", err)
			arenaSend(id, arena.NewsRefused(arena.RefuseEntry))
			m.leave(id)
			continue
		}
		m.mu.Lock()
		m.names[id] = e.Name
		m.mu.Unlock()
		ctfSend(id, ctf.NewsTeamElsewhere(side)) // round 1041: who is an enemy
	}
	if m.flags != nil {
		m.flags.stand(ctx)
	}
}

// begin starts play.
func (m *arenaMatch) begin(now time.Time) {
	m.mu.Lock()
	m.phase, m.clockAt, m.newBoard = arenaPlays, now, true
	left := m.until.Sub(now)
	m.mu.Unlock()
	m.tell(arena.NewsBegin(left))
	m.r.d.Logger.Info("arena match begins", "world", m.w.ID.String(), "left", left.Round(time.Second))
}

func (m *arenaMatch) play(ctx context.Context, now time.Time) {
	m.hatch(now)
	m.reviveDue(ctx, now)
	if m.flags != nil {
		m.flags.tick(ctx, now)
	}
	m.mu.Lock()
	var clock, board []byte
	if now.Sub(m.clockAt) >= arena.ClockEvery {
		m.clockAt = now
		clock = arena.NewsClock(m.until.Sub(m.started), now.Sub(m.started), m.kind, m.goal)
		for id, t := range m.team {
			ctfSend(id, ctf.NewsTeamElsewhere(t))
		}
	}
	if m.newBoard && now.Sub(m.boardAt) >= arena.BoardEvery {
		m.newBoard, m.boardAt = false, now
		if m.goal == arena.GoalScore {
			var rows []arena.Named
			for _, x := range m.board.Top() {
				rows = append(rows, arena.Named{Team: x.Team, Name: m.names[x.Player], Points: x.Points})
			}
			board = arena.NewsBoard(m.board.Total, rows)
		} else {
			board = arena.NewsFlagScore(m.totalLocked(0), m.totalLocked(1))
		}
	}
	m.mu.Unlock()
	for _, b := range [][]byte{clock, board} {
		if b != nil {
			m.tell(b)
		}
	}
	// A player who left the layer -- a return scroll -- is out of the match.
	for _, id := range m.players() {
		if _, ok := m.w.Hub.EntityByCharacterID(id); !ok {
			m.leave(id)
		}
	}
	var here [2]int
	m.mu.Lock()
	for _, t := range m.team {
		here[t]++
	}
	m.mu.Unlock()
	// OURS: a team that has left altogether ends the match.
	if here[0] == 0 || here[1] == 0 {
		m.finish(ctx)
	}
}

func (m *arenaMatch) totalLocked(team int) int {
	if m.goal == arena.GoalScore {
		return m.board.Total[team]
	}
	n := m.kills[team]
	if m.flags != nil {
		n += arena.FlagPoints * m.flags.standing(team)
	}
	return n
}

// hatch stands the monsters that are due.
func (m *arenaMatch) hatch(now time.Time) {
	m.mu.Lock()
	var due []*arenaPrey
	for _, p := range m.prey {
		if !p.alive && !now.Before(p.due) {
			p.alive = true
			due = append(due, p)
		}
	}
	m.mu.Unlock()
	var ids []int64
	for _, p := range due {
		id, ok := gameWorldDeps().ArenaMonster(m.w, p.at, int(p.at.Params[4]))
		if !ok {
			continue // stays marked: a species the table lacks is not retried
		}
		m.mu.Lock()
		m.bodies[id] = p
		m.mu.Unlock()
		ids = append(ids, id)
	}
	worldSpawned(m.w, ids)
}

// monsterKilled credits a monster's points to its killer.
func (m *arenaMatch) monsterKilled(dead combat.Monster, killer int64) {
	m.mu.Lock()
	p := m.bodies[dead.ID]
	delete(m.bodies, dead.ID)
	if p != nil {
		p.alive, p.due = false, m.r.d.Now().Add(p.delay)
	}
	m.mu.Unlock()
	if p != nil {
		m.score(killer, p.points)
	}
}

func (m *arenaMatch) score(id int64, points int) {
	m.mu.Lock()
	t, ok := m.team[id]
	ok = ok && m.phase == arenaPlays && points > 0
	if ok {
		m.board.Add(id, t, points)
		m.newBoard = true
	}
	m.mu.Unlock()
	if ok {
		arenaSend(id, arena.NewsPoints(points))
	}
}

// playerDied books a death: the killer's points, the flag dropped, and the
// ten seconds to the revival. killer is 0 for a monster's.
func (m *arenaMatch) playerDied(id, killer int64) {
	now := m.r.d.Now()
	m.mu.Lock()
	t, in := m.team[id]
	_, waits := m.dead[id]
	if in && !waits {
		m.dead[id] = now.Add(arena.ReviveAfter)
	}
	kt, kin := m.team[killer]
	kill := in && !waits && kin && kt != t && m.phase == arenaPlays
	if kill && m.goal == arena.GoalFlag {
		m.kills[kt]++
		m.newBoard = true
	}
	m.mu.Unlock()
	if !in || waits {
		return
	}
	arenaSend(id, arena.NewsRevive())
	if kill && m.goal == arena.GoalScore {
		m.score(killer, arena.KillPoints)
	}
	if m.flags != nil {
		m.flags.drop(id)
	}
}

// reviveDue stands the dead up at their gate, whole.
func (m *arenaMatch) reviveDue(ctx context.Context, now time.Time) {
	m.mu.Lock()
	var due []int64
	if !m.noRevive {
		for id, at := range m.dead {
			if !now.Before(at) {
				due = append(due, id)
				delete(m.dead, id)
			}
		}
	}
	m.mu.Unlock()
	for _, id := range due {
		m.revive(ctx, id, true)
	}
}

func (m *arenaMatch) revive(ctx context.Context, id int64, toGate bool) {
	var at *gameworld.StartPos
	if toGate {
		side, _ := m.teamOf(id)
		p := m.w.Ref.Starts[side]
		at = &p
	}
	reviveInMatch(ctx, m.r.d.Regen, m.r.d.Logger, m.w, id, at)
}

// reviveInMatch stands a dead player of an event's match up, whole, and moves
// it to at when one is given.
func reviveInMatch(ctx context.Context, regen RegenDeps, log *slog.Logger, w *gameworld.World, id int64, at *gameworld.StartPos) {
	deps := gameWorldDeps()
	e, ok := w.Hub.EntityByCharacterID(id)
	if !ok || e.Life != world.LifeDead || deps.Chars == nil {
		return
	}
	c, _, err := revivePlayer(ctx, deps.Chars, regen.Mana, w.Hub, id)
	if err != nil {
		log.Warn("event revive failed", "character_id", id, "err", err)
		return
	}
	if hp, err := deps.Chars.Heal(ctx, id, c.MaxHP(), c.MaxHP()); err == nil {
		c.HP = hp
	}
	mp := c.MaxMP()
	if regen.Mana != nil {
		regen.Mana.Refill(id, mp)
	}
	endBerserk(w.Hub, regen.Berserk, id)
	_ = sendRevived(ctx, e.Session, c, mp, regen)
	if at == nil {
		return
	}
	_, zone, bucket, pos, frame, err := instanceArrivalAt(w, nil, at)
	if err == nil {
		_, err = warpVia(ctx, e.Session, deps.Equipment, deps.Chars, w.Hub, deps.Zerk, zone, bucket, pos, frame, "event revive")
	}
	if err != nil {
		log.Warn("event camp not reached", "character_id", id, "err", err)
	}
}

// scheduled is the end of the window drawing near.
func (m *arenaMatch) scheduled(ctx context.Context, e arena.Event) {
	switch e {
	case arena.StopRevive:
		m.mu.Lock()
		m.noRevive = true
		m.mu.Unlock()
	case arena.EndPlay:
		m.finish(ctx)
	case arena.RoundOver:
		m.home(ctx)
	}
}

// finish gives everyone the result and the reward.
func (m *arenaMatch) finish(ctx context.Context) {
	m.mu.Lock()
	if m.phase == arenaOver {
		m.mu.Unlock()
		return
	}
	played := m.phase == arenaPlays
	m.phase, m.noRevive = arenaOver, true
	a, b := m.totalLocked(0), m.totalLocked(1)
	m.mu.Unlock()
	m.r.d.Logger.Info("arena match over", "world", m.w.ID.String(), "red", a, "blue", b)
	if played {
		for _, id := range m.players() {
			t, _ := m.teamOf(id)
			m.reward(ctx, id, arena.OutcomeOf(int(t), a, b))
		}
	}
}

func (m *arenaMatch) reward(ctx context.Context, id int64, o arena.Outcome) {
	d := m.r.d
	e, ok := m.w.Hub.EntityByCharacterID(id)
	if !ok {
		return
	}
	key := map[arena.Outcome]string{arena.Win: arenaRewardWin, arena.Lose: arenaRewardLose, arena.Draw: arenaRewardDraw}[o]
	exp := int64(0)
	if d.SkillExp != nil {
		exp = int64(float64(d.SkillExp(e.Level))*arenaFactor(m.w.Ref, key) + 0.5)
	}
	coins, full := arena.Coins(m.kind, o), false
	if d.Bag != nil && d.CoinID != 0 {
		if err := d.Bag.AddItem(ctx, id, d.CoinID, coins); err != nil {
			full = true
			d.Logger.Info("arena coins not given", "character_id", id, "coins", coins, "err", err)
		} else if slots, err := d.Bag.List(ctx, id); err == nil {
			sendToPeer(e.Session, bagListPacket(ctx, d.Bag, id, slots, d.Items))
		}
	}
	arenaSend(id, arena.NewsResult(m.kind, o, coins, exp))
	if full {
		arenaSend(id, arena.NewsBagFull())
	}
	if exp > 0 && d.Regen.Skills != nil {
		if _, _, err := d.Regen.Skills.AddSkillExp(ctx, id, skillExpGain(id, exp)); err != nil {
			d.Logger.Warn("arena skill experience not given", "character_id", id, "err", err)
		} else if c, err := gameWorldDeps().Chars.GetByID(ctx, id); err == nil {
			pushStats(ctx, strikeDeps{hub: m.w.Hub, chars: gameWorldDeps().Chars, mp: d.Regen.Mana, eq: d.Regen.Equipment, items: d.Regen.Items}, d.Regen, c.ID)
		}
	}
	d.Logger.Info("arena reward", "character_id", id, "outcome", o, "coins", coins, "skill_exp", exp)
}

// home ends the match: everyone up and back to where they came from.
func (m *arenaMatch) home(ctx context.Context) {
	m.finish(ctx)
	for _, id := range m.players() {
		m.revive(ctx, id, false)
		arenaSend(id, arena.NewsEnded(m.kind))
		ctfSend(id, ctf.NewsTeamElsewhere(ctf.TeamNone))
	}
	m.forget()
	m.w.CloseManually()
}

func (m *arenaMatch) forget() {
	r := m.r
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, x := range r.playing {
		if x == m {
			delete(r.playing, id)
			eventTeams.Delete(id)
		}
	}
	delete(r.matches, m.w)
}

// leave takes a player out of the match.
func (m *arenaMatch) leave(id int64) {
	if m.flags != nil {
		m.flags.drop(id)
	}
	m.mu.Lock()
	delete(m.team, id)
	delete(m.dead, id)
	m.mu.Unlock()
	m.r.mu.Lock()
	if m.r.playing[id] == m {
		delete(m.r.playing, id)
		eventTeams.Delete(id)
	}
	m.r.mu.Unlock()
	ctfSend(id, ctf.NewsTeamElsewhere(ctf.TeamNone))
}

// arenaLeft is a character that left the world or its layer.
func arenaLeft(id int64) {
	r := arenaRuntime.Load()
	if r == nil {
		return
	}
	if m := arenaMatchOf(id); m != nil {
		m.leave(id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.signed[id]; t != nil && t.leader == id {
		r.dropTeamLocked(t)
	}
}
