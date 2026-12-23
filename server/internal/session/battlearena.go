package session

// The battle arena (round 1040, docs/protocol/battle_arena.md): sign-up at the
// arena manager, matches by the schedule, the score match and the flag match,
// results in coins and skill experience. The rules that need no world are
// internal/arena's; this file signs players up, moves them and runs the
// matches. Not carried on a cluster.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The arena's names in the data.
const (
	arenaManagerCode = "NPC_BATTLE_ARENA_MANAGER"
	arenaGateA       = "REF_TELEPORT_BATTLE_ARENA_A_GATE"
	arenaGateB       = "REF_TELEPORT_BATTLE_ARENA_B_GATE"
	arenaRewardWin   = "BATTLE_ARENA_REWARD_WIN"
	arenaRewardLose  = "BATTLE_ARENA_REWARD_LOSE"
	arenaRewardDraw  = "BATTLE_ARENA_REWARD_DRAW"
)

// ArenaCoinCode is the coin the arena pays in.
const ArenaCoinCode = "ITEM_ETC_ARENA_COIN"

// arenaCountdown is the ten seconds between the start news and the teleport.
const arenaCountdown = 10 * time.Second

// ArenaDeps is what the arena needs of the server.
type ArenaDeps struct {
	Schedule *arena.Schedule
	// Gates is the arrival point of a gate code (teleportdata).
	Gates   func(code string) (gameworld.StartPos, bool)
	Guilds  guild.Store
	Parties *party.Hub
	Regen   RegenDeps
	Bag     inventory.Store
	Items   ItemLookup
	// SkillRefs finds the carried flag's buff.
	SkillRefs SkillRefStore
	// CoinID is the coin's item id, 0 to pay none.
	CoinID int64
	// SkillExp is what a level's share of skill experience is counted in
	// (the level table's sixth column).
	SkillExp func(level int) int64
	Now      func() time.Time
	Logger   *slog.Logger
}

// arenaTeam is one name on the list: a single player, a party or a guild.
type arenaTeam struct {
	kind    arena.Kind
	goal    arena.Goal
	leader  int64
	members []int64
	// side is the job arena's list: 0 for traders and hunters, 1 for thieves.
	side int
}

// arenaRun is the running arena.
type arenaRun struct {
	d     ArenaDeps
	clock *arena.Clock
	dice  *rand.Rand

	mu      sync.Mutex
	teams   []*arenaTeam
	signed  map[int64]*arenaTeam
	playing map[int64]*arenaMatch
	matches map[*gameworld.World]*arenaMatch
	waiting []*arenaMatch
}

var arenaRuntime atomic.Pointer[arenaRun]

// StartBattleArena opens the arena. The error says what the data lacks.
func StartBattleArena(ctx context.Context, d ArenaDeps) error {
	m := GameWorlds()
	switch {
	case m == nil:
		return fmt.Errorf("no game worlds")
	case clusterOn():
		return fmt.Errorf("the arena is not carried on a cluster")
	case d.Schedule == nil || d.Schedule.Empty():
		return fmt.Errorf("the data has no arena schedule")
	case d.Gates == nil || gameWorldDeps().ArenaMonster == nil:
		return fmt.Errorf("no gates")
	}
	worlds := 0
	for _, g := range []arena.Goal{arena.GoalScore, arena.GoalFlag} {
		for size := arena.Size(1); size <= 3; size++ {
			ref := m.Ref().WorldByCode(arenaWorldCode(g, size))
			if ref == nil || !ref.Instanced() {
				continue
			}
			a, okA := d.Gates(arenaConfig(ref, arenaGateA))
			b, okB := d.Gates(arenaConfig(ref, arenaGateB))
			if !okA || !okB {
				continue
			}
			// The table gives these worlds no start: the two gates are.
			ref.Starts = []gameworld.StartPos{a, b}
			worlds++
		}
	}
	if worlds == 0 {
		return fmt.Errorf("the data has no arena world with its gates")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	r := newArenaRun(d)
	arenaRuntime.Store(r)
	go r.run(ctx)
	d.Logger.Info("battle arena open", "worlds", worlds)
	return nil
}

func newArenaRun(d ArenaDeps) *arenaRun {
	return &arenaRun{d: d, clock: arena.NewClock(d.Schedule), dice: rand.New(rand.NewSource(time.Now().UnixNano())),
		signed: map[int64]*arenaTeam{}, playing: map[int64]*arenaMatch{}, matches: map[*gameworld.World]*arenaMatch{}}
}

func arenaWorldCode(g arena.Goal, size arena.Size) string {
	goal := "SCORE"
	if g == arena.GoalFlag {
		goal = "FLAG"
	}
	return fmt.Sprintf("INS_ARENA_%s_%d", goal, 4<<size)
}

func arenaConfig(ref *gameworld.WorldRef, key string) string {
	if v := ref.Config.Raw[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func (r *arenaRun) run(ctx context.Context) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.tick(ctx, r.d.Now())
		}
	}
}

// arenaSend sends news to a character, wherever it is.
func arenaSend(id int64, data []byte) {
	if hub := hubOfChar(openHub(nil), id); hub != nil {
		if e, ok := hub.EntityByCharacterID(id); ok && e.Session != nil {
			_ = e.Session.Send(&proto.Packet{Opcode: arena.OpNews, Data: data})
		}
	}
}

func (r *arenaRun) sendAll(data []byte) {
	m := GameWorlds()
	if m == nil {
		return
	}
	pkt := &proto.Packet{Opcode: arena.OpNews, Data: data}
	told := map[*world.Hub]bool{} // the list holds the open world too, and its layers share a hub
	for _, w := range append([]*gameworld.World{m.OpenWorld()}, m.List()...) {
		if w == nil || w.Hub == nil || told[w.Hub] {
			continue
		}
		told[w.Hub] = true
		for _, e := range w.Hub.AllEntities() {
			if e.Session != nil {
				_ = e.Session.Send(pkt)
			}
		}
	}
}

// menuWord is the word the manager's select carries: the kind whose sign-up is
// open and the goals that are on, or that the character is on a list already.
// Of two open at once the one opened last is offered, as in the original;
// OURS: when that one closes the other is offered again.
func (r *arenaRun) menuWord(id int64) uint16 {
	r.mu.Lock()
	signed := r.signed[id] != nil
	r.mu.Unlock()
	if signed {
		return arena.MenuSignedUp
	}
	now := r.d.Now()
	kind := arena.MenuNone
	var last time.Time
	for k := arena.Kind(0); int(k) < arena.Kinds; k++ {
		if at, ok := r.d.Schedule.SigningUp(k, now); ok && !at.Before(last) {
			kind, last = uint16(k), at
		}
	}
	if kind == arena.MenuNone {
		return kind
	}
	return r.d.Schedule.Goals(now) | kind
}

// arenaMenuWord is menuWord of the running arena, 0 without one.
func arenaMenuWord(id int64) uint16 {
	if r := arenaRuntime.Load(); r != nil {
		return r.menuWord(id)
	}
	return 0
}

// ArenaHandler serves the arena manager's sign-up and cancel.
func ArenaHandler(hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != arena.OpRequest {
			return nil
		}
		e, ok := hub.For(sess).EntityBySession(sess.ID())
		if !ok {
			return nil
		}
		answer := func(b []byte) error { return sess.Send(&proto.Packet{Opcode: arena.OpNews, Data: b}) }
		req, err := arena.DecodeRequest(p.Data)
		r := arenaRuntime.Load()
		if err != nil || r == nil {
			return answer(arena.NewsRefused(arena.RefuseClosed))
		}
		// OURS: the request is only taken in front of the manager, whom the
		// original's client has to have open to send it.
		if !arenaAtManager(sess, e) {
			return answer(arena.NewsRefused(arena.RefusePlace))
		}
		var code arena.Refusal
		switch req.Action {
		case arena.ActionJoin:
			code = r.join(ctx, e, req)
		case arena.ActionCancel:
			var k arena.Kind
			if k, code = r.cancel(e.CharacterID); code == 0 {
				req.Kind = k
			}
		default:
			return nil
		}
		if code != 0 {
			return answer(arena.NewsRefused(code))
		}
		return answer(arena.NewsDone(req.Action, req.Kind))
	}
}

func arenaAtManager(sess *gateway.Session, e world.Entity) bool {
	st := npcInteractionOf(sess.ID())
	npcInteractions.mu.Lock()
	entity := st.entity
	npcInteractions.mu.Unlock()
	pl, code := npcTarget(e, entity)
	return code == 0 && pl.npc != nil && pl.npc.Code == arenaManagerCode
}

// arenaFit is the entry test of one character (READ s:0x669480, s:0x668080):
// alive, out of a fight and not trading, in a town, and in a job suit for the
// job arena and out of one for the others.
func arenaFit(ctx context.Context, e world.Entity, k arena.Kind) arena.Refusal {
	if e.Level < arena.MinLevel {
		return arena.RefuseLevel
	}
	if e.Life == world.LifeDead || inBattle(e.CharacterID, time.Now()) || instanceOf(hubOfChar(openHub(nil), e.CharacterID)) != nil || !inTownAt(e) {
		return arena.RefusePlace
	}
	if (jobStateNow(ctx, e.CharacterID) != jobs.StateNone) != (k == arena.KindJob) {
		return arena.RefuseCondition
	}
	if ownsTransportCOS(e.CharacterID) {
		return arena.RefusePlace
	}
	return 0
}

func (r *arenaRun) join(ctx context.Context, e world.Entity, req arena.Request) arena.Refusal {
	now := r.d.Now()
	if e.Level < arena.MinLevel {
		return arena.RefuseLevel
	}
	if int(req.Kind) >= arena.Kinds || int(req.Goal) >= arena.Goals || r.d.Schedule.Goals(now)&req.Goal.Bit() == 0 {
		return arena.RefuseClosed
	}
	if _, ok := r.d.Schedule.SigningUp(req.Kind, now); !ok {
		return arena.RefuseClosed
	}
	t := &arenaTeam{kind: req.Kind, goal: req.Goal, leader: e.CharacterID, members: []int64{e.CharacterID}}
	switch req.Kind {
	case arena.KindParty:
		p, ok := r.partyOf(e.CharacterID)
		if !ok || p.LeaderID != e.CharacterID {
			return arena.RefuseParty
		}
		if len(p.Members) < arena.MinParty {
			return arena.RefusePartySize
		}
		t.members = t.members[:0]
		for _, m := range p.Members {
			t.members = append(t.members, m.CharacterID)
		}
	case arena.KindGuild:
		if r.d.Guilds == nil {
			return arena.RefuseGuild
		}
		g, err := r.d.Guilds.GetByCharacter(ctx, e.CharacterID)
		if err != nil || g == nil {
			return arena.RefuseGuild
		}
		master := false
		of := map[int64]bool{}
		for _, m := range g.Members {
			of[m.CharacterID] = true
			master = master || m.CharacterID == e.CharacterID && m.Role == guild.RoleLeader
		}
		if !master {
			return arena.RefuseGuild
		}
		seen := map[int64]bool{e.CharacterID: true}
		for _, g := range req.Guests {
			if id := int64(g); of[id] && !seen[id] {
				seen[id] = true
				t.members = append(t.members, id)
			}
		}
		if len(t.members)-1 < arena.MinGuildNames {
			return arena.RefuseGuildSize
		}
	case arena.KindJob:
		if jobStateNow(ctx, e.CharacterID) == jobs.StateThief {
			t.side = 1
		}
	}
	if code := arenaFit(ctx, e, req.Kind); code != 0 {
		return code
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range t.members {
		if r.signed[id] != nil || r.playing[id] != nil {
			return arena.RefuseAlready
		}
	}
	for _, id := range t.members {
		r.signed[id] = t
	}
	r.teams = append(r.teams, t)
	r.d.Logger.Info("arena sign-up", "character_id", e.CharacterID, "kind", req.Kind, "goal", req.Goal, "members", len(t.members))
	return 0
}

func (r *arenaRun) partyOf(id int64) (*party.Party, bool) {
	if r.d.Parties == nil {
		return nil, false
	}
	return r.d.Parties.Get(id)
}

// cancel takes a team off the list; only the one who signed it up can.
func (r *arenaRun) cancel(id int64) (arena.Kind, arena.Refusal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.signed[id]
	if t == nil || t.leader != id {
		return 0, arena.RefuseUnknown
	}
	r.dropTeamLocked(t)
	return t.kind, 0
}

func (r *arenaRun) dropTeamLocked(t *arenaTeam) {
	for _, id := range t.members {
		if r.signed[id] == t {
			delete(r.signed, id)
		}
	}
	for i, x := range r.teams {
		if x == t {
			r.teams = append(r.teams[:i], r.teams[i+1:]...)
			return
		}
	}
}

// tick runs the schedule and every match.
func (r *arenaRun) tick(ctx context.Context, now time.Time) {
	goals := r.d.Schedule.Goals(now)
	for _, h := range r.clock.Tick(now) {
		k := h.Kind
		switch h.Event {
		case arena.SignUpOpens:
			r.sendAll(arena.NewsSignUp(k, goals))
		case arena.SignUpReminder:
			r.sendAll(arena.NewsReminder(k, goals))
		case arena.SignUpCloses:
			r.sendAll(arena.NewsClosed(k, goals))
		case arena.FiveMinutes, arena.OneMinute:
			for _, id := range r.signedFor(k) {
				arenaSend(id, arena.NewsSoon(k, goals, h.Event == arena.FiveMinutes))
			}
		case arena.Go:
			r.makeMatches(ctx, k, now, now.Add(h.Length))
		case arena.StopRevive, arena.EndPlay, arena.RoundOver:
			for _, m := range r.running(k) {
				m.scheduled(ctx, h.Event)
			}
		}
	}
	for _, m := range r.running(arena.Kind(arena.Kinds)) {
		m.tick(ctx, now)
	}
}

func (r *arenaRun) signedFor(k arena.Kind) (out []int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.teams {
		if t.kind == k {
			out = append(out, t.members...)
		}
	}
	return out
}

// running is the matches of a kind, or all of them.
func (r *arenaRun) running(k arena.Kind) (out []*arenaMatch) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.waiting {
		if m.kind == k || int(k) == arena.Kinds {
			out = append(out, m)
		}
	}
	for _, m := range r.matches {
		if m.kind == k || int(k) == arena.Kinds {
			out = append(out, m)
		}
	}
	return out
}

// makeMatches takes a kind's list, tests everyone again and pairs them.
func (r *arenaRun) makeMatches(ctx context.Context, k arena.Kind, now, until time.Time) {
	r.mu.Lock()
	var teams []*arenaTeam
	for _, t := range append([]*arenaTeam(nil), r.teams...) {
		if t.kind == k {
			teams = append(teams, t)
			r.dropTeamLocked(t)
		}
	}
	r.mu.Unlock()
	refuse := func(ps []arena.Player, why arena.Refusal) {
		for _, p := range ps {
			arenaSend(p.ID, arena.NewsRefused(why))
		}
	}
	for g := arena.Goal(0); int(g) < arena.Goals; g++ {
		var single []arena.Player
		var groups [][]arena.Player
		var sides [2][]arena.Player
		for _, t := range teams {
			if t.goal != g {
				continue
			}
			var fit []arena.Player
			for _, id := range t.members {
				hub := hubOfChar(openHub(nil), id)
				if hub == nil {
					continue
				}
				e, ok := hub.EntityByCharacterID(id)
				if !ok {
					continue
				}
				if code := arenaFit(ctx, e, k); code != 0 {
					arenaSend(id, arena.NewsRefused(code))
					continue
				}
				fit = append(fit, arena.Player{ID: id, Level: e.Level})
			}
			single = append(single, fit...)
			groups = append(groups, fit)
			sides[t.side] = append(sides[t.side], fit...)
		}
		var matches []arena.Match
		var left []arena.Player
		switch k {
		case arena.KindRandom:
			matches, left = arena.PairRandom(single, r.dice)
		case arena.KindJob:
			matches, left = arena.PairJobs(sides[0], sides[1], r.dice)
		default:
			matches, left = arena.PairGroups(k, groups, r.dice)
		}
		refuse(left, arena.RefuseTooFew)
		for _, m := range matches {
			if err := r.prepare(ctx, k, g, m, now, until); err != nil {
				r.d.Logger.Warn("arena match not opened", "kind", k, "goal", g, "err", err)
				refuse(append(append([]arena.Player(nil), m.Teams[0]...), m.Teams[1]...), arena.RefuseEntry)
			}
		}
	}
}

// arenaMatchOf is the match a character plays in, nil for none.
func arenaMatchOf(id int64) *arenaMatch {
	r := arenaRuntime.Load()
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.playing[id]
}

// arenaMatchIn is the match of a layer.
func arenaMatchIn(hub *world.Hub) *arenaMatch {
	r := arenaRuntime.Load()
	w := instanceOf(hub)
	if r == nil || w == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.matches[w]
}

// arenaAttack is the attack rule in a match: ok false outside one, else 0
// against the other team and a refusal for one's own.
func arenaAttack(attacker, target int64) (code uint16, ok bool) {
	m := arenaMatchOf(attacker)
	if m == nil || m != arenaMatchOf(target) {
		return 0, false
	}
	return m.attackCode(attacker, target), true
}

var errArenaNoWorld = errors.New("the data has no world of this size")
