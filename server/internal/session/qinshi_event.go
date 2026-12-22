package session

// The Qin-Shi Tomb's event (round 1025, docs/protocol/qinshi_event.md): twice
// a day the B4 snake opens for ten minutes onto a fresh layer of B5, whose
// guardians and Flame Master open the way to a fresh layer of B6 and Medusa.
// READ unless marked: the schedule, the layers and their times, both floors'
// scripts (gameworld/qinshi.go, run by gameworld/actors.go), the two notices.
//
// OURS: outside those ten minutes the snake keeps round 1010's link to the
// open world's quiet B5; the event needs a server that runs its own layers
// (it is not placed on a cluster's other hosts); a server started inside the
// ten minutes opens the event for what is left of them.

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// snakeGateCode is the B4 snake's building.
const snakeGateCode = "STORE_TQ_SNAKEGATE"

// QinShiEventConfig is the event's schedule: the daily openings after
// midnight in the server's own time zone, and how long each lasts.
type QinShiEventConfig struct {
	Times  []time.Duration
	Window time.Duration
	Logger *slog.Logger
}

// qinShiEvent is the running schedule and its open gate.
type qinShiEvent struct {
	cfg QinShiEventConfig

	mu sync.Mutex
	// tried is the opening the schedule last acted on.
	tried time.Time
	// until is when the open gate closes, zero while it is closed.
	until  time.Time
	b5, b6 *gameworld.World
}

var qinShi = &qinShiEvent{cfg: QinShiEventConfig{Times: gameworld.QinShiTimes, Window: gameworld.QinShiWindow}}

// ParseQinShiTimes reads "10:59:12,13:59:12"; "off" (or "") is no opening.
func ParseQinShiTimes(s string) ([]time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "off") {
		return nil, nil
	}
	var out []time.Duration
	for _, f := range strings.Split(s, ",") {
		t, err := time.Parse("15:04:05", strings.TrimSpace(f))
		if err != nil {
			return nil, fmt.Errorf("opening %q is not HH:MM:SS", strings.TrimSpace(f))
		}
		out = append(out, time.Duration(t.Hour())*time.Hour+time.Duration(t.Minute())*time.Minute+time.Duration(t.Second())*time.Second)
	}
	return out, nil
}

// RunQinShiEvent runs the schedule until ctx ends.
func RunQinShiEvent(ctx context.Context, cfg QinShiEventConfig) {
	if cfg.Window <= 0 {
		cfg.Window = gameworld.QinShiWindow
	}
	qinShi.mu.Lock()
	qinShi.cfg = cfg
	qinShi.mu.Unlock()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		qinShi.tick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// opening is the scheduled opening now falls in. Yesterday's is looked at
// too: a window may run over midnight.
func (q *qinShiEvent) opening(now time.Time) (time.Time, bool) {
	y, m, d := now.Date()
	for _, day := range []int{0, -1} {
		for _, t := range q.cfg.Times {
			// By the wall clock, so a day of 23 or 25 hours keeps the times.
			at := time.Date(y, m, d+day, int(t/time.Hour), int(t/time.Minute)%60, int(t/time.Second)%60, 0, now.Location())
			if !now.Before(at) && now.Before(at.Add(q.cfg.Window)) {
				return at, true
			}
		}
	}
	return time.Time{}, false
}

// tick opens the gate when an opening has come and closes it when its time
// is over.
func (q *qinShiEvent) tick(ctx context.Context, now time.Time) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.until.IsZero() && !now.Before(q.until) {
		q.closeLocked()
	}
	at, in := q.opening(now)
	if !in || at.Equal(q.tried) {
		return
	}
	q.tried = at
	if !q.until.IsZero() {
		return
	}
	if err := q.openLocked(ctx, at.Add(q.cfg.Window)); err != nil && q.cfg.Logger != nil {
		q.cfg.Logger.Error("qin-shi event not opened", "opening", at, "err", err)
	}
}

// openLocked opens the two layers, starts their scripts, leads the snake
// into B5 and tells everyone (READ, in this order).
func (q *qinShiEvent) openLocked(ctx context.Context, until time.Time) error {
	m := GameWorlds()
	if m == nil {
		return fmt.Errorf("no game-world data (-gameworld-dir)")
	}
	if clusterOn() {
		return fmt.Errorf("not carried on a cluster")
	}
	var fl [2]*gameworld.World
	for i, code := range []string{gameworld.QinShiFloor5, gameworld.QinShiFloor6} {
		ref := m.Ref().WorldByCode(code)
		if ref == nil {
			fl[0].CloseManually()
			return fmt.Errorf("no world %s in the game-world data", code)
		}
		w, err := m.OpenEvent(ctx, ref.ID, gameworld.QinShiDuration, gameworld.QinShiEmptyRemain)
		if err != nil {
			fl[0].CloseManually()
			return fmt.Errorf("opening %s: %w", code, err)
		}
		fl[i] = w
	}
	fl[0].StartActors(gameworld.QinShiScript5(fl[1], rand.Intn))
	fl[1].StartActors(gameworld.QinShiScript6())
	q.b5, q.b6, q.until = fl[0], fl[1], until
	q.notice(gameworld.NoticeQinShiOpen)
	if q.cfg.Logger != nil {
		q.cfg.Logger.Info("qin-shi event opened", "b5", fl[0].ID.String(), "b6", fl[1].ID.String(), "gate_until", until)
	}
	return nil
}

// closeLocked takes the snake off the event and says so; the layers and
// everyone in them stay (READ).
func (q *qinShiEvent) closeLocked() {
	q.until = time.Time{}
	q.notice(gameworld.NoticeQinShiClose)
	if q.cfg.Logger != nil {
		q.cfg.Logger.Info("qin-shi event gate closed", "b5", q.b5.ID.String(), "b6", q.b6.ID.String())
	}
}

// notice sends a 0x300C word with no payload to every player of every world.
func (q *qinShiEvent) notice(word uint16) {
	pkt := noticePacket(binary.LittleEndian.AppendUint16(nil, word))
	for _, e := range allEntitiesAnywhere(openHub(nil)) {
		if e.Session != nil {
			_ = e.Session.Send(pkt)
		}
	}
}

// snakeGateLayer is the event's B5 while the snake leads there, else nil.
func snakeGateLayer(gateCode string) *gameworld.World {
	if gateCode != snakeGateCode {
		return nil
	}
	qinShi.mu.Lock()
	defer qinShi.mu.Unlock()
	if qinShi.until.IsZero() || qinShi.b5.Closed() {
		return nil
	}
	return qinShi.b5
}

// worldActorWave spawns a script's wave, each monster within ActorSpread of
// the point, announced as any other spawn (READ: a unique's too).
func worldActorWave(w *gameworld.World, st gameworld.ActorStep) ([]int64, bool) {
	d := gameWorldDeps()
	bucket, pos, ok := InstancePlace(w, st.Region, st.X, st.Y, st.Z)
	if d.SpawnActor == nil || !ok {
		return nil, false
	}
	var ids []int64
	for i := 0; i < st.Count; i++ {
		a, r := rand.Float64()*2*math.Pi, rand.Float64()*gameworld.ActorSpread
		id, ok := d.SpawnActor(w, st.Monster, bucket, pos.X+math.Cos(a)*r, pos.Y, pos.Z+math.Sin(a)*r)
		if !ok {
			return nil, false
		}
		ids = append(ids, id)
		BroadcastMonsterSpawned(w.Hub, w.Monsters, id)
		if m, ok := w.Monsters.Get(id); ok {
			AnnounceUniqueSpawn(w.Hub, m, false)
		}
	}
	return ids, true
}

// worldActorPortal stands a script's gate: open to everyone (READ: no owner
// and no access rule), one destination, gone with the layer it stands in or
// the one it leads to.
func worldActorPortal(w *gameworld.World, st gameworld.ActorStep) bool {
	bucket, pos, ok := InstancePlace(w, st.Region, st.X, st.Y, st.Z)
	if !ok {
		return false
	}
	to := st.ToWorld
	if to == nil {
		to = w
	}
	dest := st.To
	g := &fgwGate{UID: nextGateUID(), World: to, in: w, dest: &dest, hub: w.Hub, zone: bucket, pos: pos,
		region: st.Region, lx: st.X, lz: st.Z, angle: gateYaw()}
	standGate(g, &Portal{UID: g.UID, World: to, Destinations: 1, Dest: &dest, gate: g})
	return true
}

// eventGateReach is a scripted gate's own test of who may use it (OURS: the
// server's authority; the original's client asks only from beside it).
func eventGateReach(g *fgwGate, from *world.Hub, e world.Entity) bool {
	dx, dy, dz := g.pos.X-e.Pos.X, g.pos.Y-e.Pos.Y, g.pos.Z-e.Pos.Z
	return g.hub == from && g.zone == e.Zone && e.Life != world.LifeDead &&
		math.Sqrt(dx*dx+dy*dy+dz*dz) <= gameworld.GateRange
}

// qinShiCommand is the GM aid /instance qinshi open [minutes] | close | status
// (OURS): the event at any hour.
func qinShiCommand(ctx context.Context, f []string, now time.Time) gm.Result {
	q := qinShi
	q.mu.Lock()
	defer q.mu.Unlock()
	verb := "status"
	if len(f) > 0 {
		verb = strings.ToLower(f[0])
	}
	switch verb {
	case "open":
		if !q.until.IsZero() {
			return gm.Result{Refused: true, Text: "the event gate is open already"}
		}
		window := q.cfg.Window
		if len(f) > 1 {
			var min int
			if _, err := fmt.Sscanf(f[1], "%d", &min); err != nil || min < 1 || min > 300 {
				return gm.Result{Refused: true, Text: "usage: /instance qinshi open [minutes 1-300]"}
			}
			window = time.Duration(min) * time.Minute
		}
		if err := q.openLocked(ctx, now.Add(window)); err != nil {
			return gm.Result{Refused: true, Text: err.Error()}
		}
		return gm.Result{Text: fmt.Sprintf("qin-shi event open: B5 %s, B6 %s, the snake until %s", q.b5.ID, q.b6.ID, q.until.Format("15:04:05"))}
	case "close":
		if q.until.IsZero() {
			return gm.Result{Refused: true, Text: "the event gate is closed"}
		}
		q.closeLocked()
		return gm.Result{Text: "qin-shi event gate closed; its layers stay"}
	case "status":
		if q.until.IsZero() {
			return gm.Result{Text: "the event gate is closed"}
		}
		return gm.Result{Text: fmt.Sprintf("the event gate leads to %s until %s", q.b5.ID, q.until.Format("15:04:05"))}
	}
	return gm.Result{Refused: true, Text: "usage: /instance qinshi open [minutes] | close | status"}
}
