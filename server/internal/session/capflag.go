package session

// Capture the Flag (round 1041, docs/protocol/capture_the_flag.md): the event
// Event So-Ok signs players up for, not the battle arena's flag match. Two
// teams start in their camps, kill monsters until one drops the key, which
// opens the team's door to the white flag in the middle, and win by having the
// flag on their own pole when the time is up. Its rules are internal/ctf's;
// this file is the list and the start, capflag_match.go the match. Not carried
// on a cluster.

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/ctf"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The event's names in the data.
const (
	ctfWorld   = "INS_EVENT_RANDOMMATCH"
	ctfManager = "NPC_CH_EVENT_KISAENG1"
	// CtfPrizeCode is what a victory and a kill pay.
	CtfPrizeCode = "ITEM_ETC_E080723_ICETROPHY"
)

// CtfDeps is what the event needs of the server.
type CtfDeps struct {
	Times ctf.Times
	Regen RegenDeps
	Bag   inventory.Store
	Items ItemLookup
	// SkillRefs finds the carried flag's buff.
	SkillRefs SkillRefStore
	// PrizeID is the prize's item id, 0 to pay none.
	PrizeID int64
	Now     func() time.Time
	Logger  *slog.Logger
}

type ctfRun struct {
	d     CtfDeps
	ref   *gameworld.WorldRef
	clock *ctf.Clock
	dice  *rand.Rand

	mu      sync.Mutex
	open    bool
	signed  map[int64]bool
	playing map[int64]*ctfMatch
	matches map[*gameworld.World]*ctfMatch
}

var ctfRuntime atomic.Pointer[ctfRun]

// StartCaptureTheFlag starts the event. The error says what the data lacks.
func StartCaptureTheFlag(ctx context.Context, d CtfDeps) error {
	m := GameWorlds()
	switch {
	case m == nil:
		return fmt.Errorf("no game worlds")
	case clusterOn():
		return fmt.Errorf("the event is not carried on a cluster")
	case len(d.Times) == 0:
		return fmt.Errorf("no times")
	case gameWorldDeps().ArenaMonster == nil:
		return fmt.Errorf("no monsters")
	}
	ref := m.Ref().WorldByCode(ctfWorld)
	if ref == nil || !ref.Instanced() {
		return fmt.Errorf("the data has no world %s", ctfWorld)
	}
	ref.Starts = ctfCamps[:] // the table gives this world none
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	r := &ctfRun{d: d, ref: ref, clock: ctf.NewClock(d.Times), dice: rand.New(rand.NewSource(time.Now().UnixNano())),
		signed: map[int64]bool{}, playing: map[int64]*ctfMatch{}, matches: map[*gameworld.World]*ctfMatch{}}
	ctfRuntime.Store(r)
	go func() {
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
	}()
	d.Logger.Info("capture the flag open", "next", d.Times.Next(d.Now()).Format("2006-01-02 15:04"))
	return nil
}

func ctfPacket(data []byte) *proto.Packet { return &proto.Packet{Opcode: ctf.OpNews, Data: data} }

func ctfSend(id int64, data []byte) { eventSend(id, ctfPacket(data)) }

// ctfMenu is the byte of an NPC's select reply: what So-Ok offers.
func ctfMenu(code string, id int64) uint8 {
	r := ctfRuntime.Load()
	if r == nil || code != ctfManager {
		return ctf.MenuNone
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.signed[id]:
		return ctf.MenuCancel
	case r.open:
		return ctf.MenuJoin
	}
	return ctf.MenuNone
}

// CaptureTheFlagHandler serves So-Ok's line: the same request signs up and
// takes the name back.
func CaptureTheFlagHandler(hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != ctf.OpRequest {
			return nil
		}
		e, ok := hub.For(sess).EntityBySession(sess.ID())
		if !ok {
			return nil
		}
		code := ctf.CodeClosed
		// OURS: only in front of So-Ok, whom the original's client has to have
		// open to send it.
		if r := ctfRuntime.Load(); r != nil && talksTo(sess, e, ctfManager) {
			code = r.request(ctx, e)
		}
		return sess.Send(ctfPacket(ctf.News(code)))
	}
}

func (r *ctfRun) request(ctx context.Context, e world.Entity) ctf.Code {
	r.mu.Lock()
	if r.signed[e.CharacterID] {
		delete(r.signed, e.CharacterID)
		r.mu.Unlock()
		return ctf.CodeDone
	}
	open := r.open && r.playing[e.CharacterID] == nil
	r.mu.Unlock()
	if !open {
		return ctf.CodeClosed
	}
	if code := ctfFit(ctx, e); code != 0 {
		return code
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signed[e.CharacterID] = true
	r.d.Logger.Info("capture the flag sign-up", "character_id", e.CharacterID, "level", e.Level, "names", len(r.signed))
	return ctf.CodeDone
}

// ctfFit is the entry test (READ s:0x645c90, s:0x648270): the arena's of a
// player alone.
func ctfFit(ctx context.Context, e world.Entity) ctf.Code {
	switch arenaFit(ctx, e, arena.KindRandom) {
	case arena.RefuseNone:
		return 0
	case arena.RefuseLevel:
		return ctf.CodeLevel
	}
	return ctf.CodeUnfit
}

// tick runs the clock and every match.
func (r *ctfRun) tick(ctx context.Context, now time.Time) {
	for _, e := range r.clock.Tick(now) {
		if e == ctf.Start {
			r.start(ctx, now)
			continue
		}
		r.mu.Lock()
		r.open = true
		r.mu.Unlock()
		eventSendAll(ctfPacket(ctf.NewsSoon(e)))
	}
	r.mu.Lock()
	running := make([]*ctfMatch, 0, len(r.matches))
	for _, m := range r.matches {
		running = append(running, m)
	}
	r.mu.Unlock()
	for _, m := range running {
		m.tick(ctx, now)
	}
}

// start closes the list, tests everyone again and opens the matches.
func (r *ctfRun) start(ctx context.Context, now time.Time) {
	r.mu.Lock()
	r.open = false
	signed := r.signed
	r.signed = map[int64]bool{}
	r.mu.Unlock()
	var ps []arena.Player
	for id := range signed {
		hub := hubOfChar(openHub(nil), id)
		if hub == nil {
			continue
		}
		e, ok := hub.EntityByCharacterID(id)
		if !ok {
			continue
		}
		if code := ctfFit(ctx, e); code != 0 {
			ctfSend(id, ctf.News(code))
			continue
		}
		ps = append(ps, arena.Player{ID: id, Level: e.Level})
	}
	r.dice.Shuffle(len(ps), func(i, j int) { ps[i], ps[j] = ps[j], ps[i] })
	matches, left := ctf.Pair(ps, r.dice)
	for _, p := range left {
		ctfSend(p.ID, ctf.News(ctf.CodeTooFew))
	}
	r.d.Logger.Info("capture the flag starts", "names", len(signed), "matches", len(matches), "left", len(left))
	if len(matches) == 0 {
		return
	}
	eventSendAll(ctfPacket(ctf.NewsStarted()))
	for _, m := range matches {
		if err := r.openMatch(ctx, m, now); err != nil {
			r.d.Logger.Warn("capture the flag match not opened", "err", err)
			for _, side := range m.Teams {
				for _, p := range side {
					ctfSend(p.ID, ctf.News(ctf.CodeTooFew))
				}
			}
		}
	}
}

// ctfMatchOf is the match a character plays in, nil for none.
func ctfMatchOf(id int64) *ctfMatch {
	r := ctfRuntime.Load()
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.playing[id]
}

// ctfMatchIn is the match of a layer.
func ctfMatchIn(hub *world.Hub) *ctfMatch {
	r, w := ctfRuntime.Load(), instanceOf(hub)
	if r == nil || w == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.matches[w]
}

// ctfLeft is a character that left the world or its layer.
func ctfLeft(id int64) {
	r := ctfRuntime.Load()
	if r == nil {
		return
	}
	if m := ctfMatchOf(id); m != nil {
		m.leave(id)
	}
	r.mu.Lock()
	delete(r.signed, id)
	r.mu.Unlock()
}

// eventMatch is a match of either event, the arena's or the flag's.
type eventMatch interface {
	attackCode(attacker, target int64) uint16
	playerDied(id, killer int64)
}

// eventMatchOf is the match a character plays in, nil for none.
func eventMatchOf(id int64) eventMatch {
	if m := arenaMatchOf(id); m != nil {
		return m
	}
	if m := ctfMatchOf(id); m != nil {
		return m
	}
	return nil
}

// eventAttack is the attack rule in a match: ok false outside one, else 0
// against the other team and a refusal for one's own.
func eventAttack(attacker, target int64) (code uint16, ok bool) {
	m := eventMatchOf(attacker)
	if m == nil || m != eventMatchOf(target) {
		return 0, false
	}
	return m.attackCode(attacker, target), true
}

// eventTeams is the team of every character in a match of either event. Kept
// apart from the matches: a spawn record is made under other locks, which a
// match may wait for while it holds its own.
var eventTeams sync.Map // int64 -> uint8

// eventTeam is the team byte of a character's spawn record, by which a client
// tells an opponent (c:0x9de780). That the original fills it for the arena as
// it does for the flag event is INFERRED.
func eventTeam(id int64) byte {
	if t, ok := eventTeams.Load(id); ok {
		return t.(uint8)
	}
	return pcspawn.TeamNone
}
