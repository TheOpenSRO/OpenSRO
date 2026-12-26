package session

// The Job Temple (round 1029, docs/protocol/job_temple.md): the hall behind
// the two desert gates, one world everybody shares, and the six rooms the
// schedule opens off it. READ unless marked: the hall's entry limits, the
// schedule, the rooms' gates, their life and warnings, Haroeris and Seth, the
// opening notice.
//
// Round 1144: Anubis' and Haroeris' open to the side with the greater
// reputation (templerep.go). OURS: the temple is not carried on a cluster. A
// server started while a pair is open opens it for what is left.

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/registry"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
)

// jobTemple is the running temple.
type jobTemple struct {
	logger *slog.Logger

	mu   sync.Mutex
	hall *gameworld.World
	// everyone opens every pair to all (the original has the switch too,
	// READ m:0x434d60's flag).
	everyone bool
	// tried is the opening each pair last acted on, rooms its open layers.
	tried map[string]time.Time
	rooms map[string][]*gameworld.World
}

var temple = &jobTemple{}

// OpenJobTemple opens the hall. It stays open as long as the server runs.
func OpenJobTemple(ctx context.Context, logger *slog.Logger) error {
	m := GameWorlds()
	if m == nil {
		return fmt.Errorf("no game-world data (-gameworld-dir)")
	}
	if clusterOn() {
		return fmt.Errorf("not carried on a cluster")
	}
	ref := m.Ref().WorldByCode(gameworld.TempleHall)
	if ref == nil || len(ref.Starts) == 0 {
		return fmt.Errorf("no world %s in the game-world data", gameworld.TempleHall)
	}
	w, err := m.OpenShared(ctx, ref.ID)
	if err != nil {
		return err
	}
	temple.mu.Lock()
	defer temple.mu.Unlock()
	temple.logger, temple.hall = logger, w
	temple.tried, temple.rooms = map[string]time.Time{}, map[string][]*gameworld.World{}
	return nil
}

// RunJobTemple opens the rooms at their hours until ctx ends.
func RunJobTemple(ctx context.Context, everyone bool) {
	temple.mu.Lock()
	temple.everyone = everyone
	temple.mu.Unlock()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		temple.tick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// tick opens each pair whose hour has come.
func (t *jobTemple) tick(ctx context.Context, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hall == nil || t.hall.Closed() {
		return
	}
	for _, o := range gameworld.TempleOpenings {
		ref := GameWorlds().Ref().WorldByCode(o.Rooms[0])
		if ref == nil {
			continue
		}
		at, in := dailyOpening(o.Times, ref.Duration, now)
		if !in || at.Equal(t.tried[o.Name]) {
			continue
		}
		t.tried[o.Name] = at
		if t.openNow(o) {
			continue
		}
		if err := t.openLocked(ctx, o, t.sideAt(ctx, o, at), at.Add(ref.Duration).Sub(now)); err != nil && t.logger != nil {
			t.logger.Error("temple rooms not opened", "rooms", o.Name, "err", err)
		}
	}
}

// openNow reports a pair with a room still open.
func (t *jobTemple) openNow(o gameworld.TempleOpening) bool {
	for _, w := range t.rooms[o.Name] {
		if !w.Closed() {
			return true
		}
	}
	return false
}

// openLocked opens a pair to side for life: its layers, their gates, Haroeris,
// and the notice to everyone. Nobody's rooms (Haroeris' after a tie) run
// without a gate in the hall (READ s:0x67c6e0).
func (t *jobTemple) openLocked(ctx context.Context, o gameworld.TempleOpening, side uint8, life time.Duration) error {
	if ref := GameWorlds().Ref().WorldByCode(o.Rooms[0]); life <= 0 && ref != nil {
		life = ref.Duration
	}
	var open []*gameworld.World
	undo := func(err error) error {
		for _, w := range open {
			w.CloseManually()
		}
		return err
	}
	gate := gameworld.TempleGateCode
	if side == gameworld.TempleSideNone {
		gate = ""
	}
	for _, code := range o.Rooms {
		w, err := t.openRoom(ctx, t.hall, code, gate, gameworld.TempleAccess(side), life)
		if err != nil {
			return undo(err)
		}
		open = append(open, w)
		if code == gameworld.TempleHaroeris {
			w.StartActors(gameworld.TempleHaroerisScript(func() { t.openSeth(w) }))
		}
	}
	t.rooms[o.Name] = open
	payload := append(binary.LittleEndian.AppendUint16(nil, gameworld.NoticeTempleOpen), o.Notice, side)
	payload = appendOpenings(payload, o.Name, time.Now())
	pkt := noticePacket(payload)
	for _, e := range allEntitiesAnywhere(openHub(nil)) {
		if e.Session != nil {
			_ = e.Session.Send(pkt)
		}
	}
	if t.logger != nil {
		t.logger.Info("temple rooms opened", "rooms", o.Name, "side", side, "layers", len(open), "for", life.Round(time.Second))
	}
	return nil
}

// openRoom opens room code, its entrance in world from (none with no
// enterGate) and its way out into the hall.
func (t *jobTemple) openRoom(ctx context.Context, from *gameworld.World, code, enterGate string, access uint8, life time.Duration) (*gameworld.World, error) {
	m := GameWorlds()
	ref := m.Ref().WorldByCode(code)
	if ref == nil {
		return nil, fmt.Errorf("no world %s in the game-world data", code)
	}
	g, ok := gameworld.GatesOf(ref.Config.Raw)
	if !ok || !from.Ref.HasRegion(g.EnterAt.Region) || !ref.HasRegion(g.LeaveAt.Region) || !t.hall.Ref.HasRegion(g.LeaveTo.Region) {
		return nil, fmt.Errorf("%s has no gates in its config", code)
	}
	if life <= 0 {
		life = ref.Duration
	}
	w, err := m.OpenEvent(ctx, ref.ID, life, 0)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", code, err)
	}
	if (enterGate != "" && !standTempleGate(from, w, enterGate, g.EnterAt, g.EnterTo, access)) ||
		!standTempleGate(w, t.hall, gameworld.TempleGateCode, g.LeaveAt, g.LeaveTo, access) {
		w.CloseManually()
		return nil, fmt.Errorf("%s: a gate cannot stand", code)
	}
	return w, nil
}

// openSeth opens Seth's room off haro on Haroeris' death, to everyone (READ).
func (t *jobTemple) openSeth(haro *gameworld.World) {
	t.mu.Lock()
	defer t.mu.Unlock()
	w, err := t.openRoom(context.Background(), haro, gameworld.TempleSeth, gameworld.TempleSethGateCode, gameworld.AccessEveryone, 0)
	if t.logger == nil {
		return
	}
	if err != nil {
		t.logger.Error("seth's room not opened", "err", err)
		return
	}
	t.logger.Info("seth's room opened", "world", w.ID.String())
}

// standTempleGate stands a gate in world in, leading to a point of world to.
func standTempleGate(in, to *gameworld.World, code string, at, dest gameworld.StartPos, access uint8) bool {
	bucket, pos, ok := InstancePlace(in, at.Region, at.X, at.Y, at.Z)
	if !ok {
		return false
	}
	g := &fgwGate{UID: nextGateUID(), World: to, in: in, dest: &dest, Ref: gameworld.StructureRef(code, gameworld.GateRef()),
		Access: access, hub: in.Hub, zone: bucket, pos: pos, region: at.Region, lx: at.X, lz: at.Z, angle: gateYaw()}
	standGate(g, &Portal{UID: g.UID, World: to, Access: access, Destinations: 1, Dest: &dest, gate: g})
	return true
}

// sharedWorldAt is the running shared world teleport point p stands in (the
// temple's hall), nil for the open world's points and every closed world's.
func sharedWorldAt(p teleport.Point) *gameworld.World {
	m := GameWorlds()
	if m == nil || inOpenWorld(p) {
		return nil
	}
	w := m.Get(registry.InstanceID{World: uint16(p.WorldID), Layer: gameworld.OpenLayer})
	if w == nil || w.Ref.Instanced() || w.Closed() {
		return nil
	}
	return w
}

// templeCounts is how many merchants and hunters, and thieves, the worlds
// that count them hold (USER_COUNTING_ON_TEMPLE_ASSOCIATION).
func templeCounts(ctx context.Context) (mh, th int) {
	m := GameWorlds()
	if m == nil {
		return 0, 0
	}
	for _, w := range m.List() {
		if w.Ref == nil || !w.Ref.Config.CountAssociation {
			continue
		}
		for _, id := range w.Members() {
			switch jobStateNow(ctx, id) {
			case gameworld.JobThief:
				th++
			case gameworld.JobMerchant, gameworld.JobHunter:
				mh++
			}
		}
	}
	return mh, th
}

// dailyOpening is the opening of times now falls in, each lasting window.
// Yesterday's are looked at too: a window may run over midnight.
func dailyOpening(times []time.Duration, window time.Duration, now time.Time) (time.Time, bool) {
	y, m, d := now.Date()
	for _, day := range []int{0, -1} {
		for _, t := range times {
			// By the wall clock, so a day of 23 or 25 hours keeps the times.
			at := time.Date(y, m, d+day, int(t/time.Hour), int(t/time.Minute)%60, int(t/time.Second)%60, 0, now.Location())
			if !now.Before(at) && now.Before(at.Add(window)) {
				return at, true
			}
		}
	}
	return time.Time{}, false
}

const templeUsage = "usage: /instance temple open <selkis|anubis|haroeris> [all|merchants|thieves] | close | status"

// templeSides are the sides a GM may open rooms to; the reputation is neither
// asked nor spent.
var templeSides = map[string]uint8{"all": gameworld.TempleSideAll, "merchants": gameworld.TempleSideMerchantHunters,
	"thieves": gameworld.TempleSideThieves}

// templeCommand is the GM aid /instance temple (OURS): a pair of rooms at any
// hour.
func templeCommand(ctx context.Context, f []string) gm.Result {
	t := temple
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hall == nil {
		return gm.Result{Refused: true, Text: "the temple is not open on this server"}
	}
	verb := "status"
	if len(f) > 0 {
		verb = strings.ToLower(f[0])
	}
	switch verb {
	case "open":
		for _, o := range gameworld.TempleOpenings {
			if len(f) < 2 || !strings.EqualFold(o.Name, f[1]) {
				continue
			}
			side, ok := gameworld.TempleSideAll, len(f) == 2
			if len(f) == 3 {
				side, ok = templeSides[strings.ToLower(f[2])]
			}
			if !ok {
				break
			}
			if t.openNow(o) {
				return gm.Result{Refused: true, Text: "those rooms are open already"}
			}
			if err := t.openLocked(ctx, o, side, 0); err != nil {
				return gm.Result{Refused: true, Text: err.Error()}
			}
			return gm.Result{Text: "temple rooms open: " + o.Name}
		}
	case "close":
		n := 0
		for _, ws := range t.rooms {
			for _, w := range ws {
				if !w.Closed() {
					w.CloseAsync(gameworld.CloseManual)
					n++
				}
			}
		}
		return gm.Result{Text: fmt.Sprintf("closing %d temple rooms", n)}
	case "status":
		out := fmt.Sprintf("hall %s, %d inside", t.hall.ID, len(t.hall.Members()))
		for _, o := range gameworld.TempleOpenings {
			for _, w := range t.rooms[o.Name] {
				if !w.Closed() {
					out += fmt.Sprintf("; %s %s, %d inside", w.Ref.Code, w.ID, len(w.Members()))
				}
			}
		}
		return gm.Result{Text: out}
	}
	return gm.Result{Refused: true, Text: templeUsage}
}

// installStructureRefs takes the gates' and doors' numbers from the network's
// building table.
func installStructureRefs(network *teleport.Table) {
	if network == nil {
		gameworld.SetStructureRefs(nil)
		return
	}
	refs := make(map[string]uint32, len(network.Buildings))
	for _, b := range network.Buildings {
		refs[b.Code] = uint32(b.ID)
	}
	gameworld.SetStructureRefs(refs)
}
