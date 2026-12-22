package session

// Legendary Roc (round 1033, docs/protocol/roc.md): the summit the mountain's
// gate leads to while its hour runs. The fight itself is gameworld.RocFight;
// this is the schedule, the gate, the entry and what the fight acts on. READ
// unless marked. Not carried on a cluster. A server started within the ten
// minutes opens the summit for what is left of them (OURS).

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// RocTime is one opening: a weekday (or every day) and a time of day.
type RocTime struct {
	Daily bool
	Day   time.Weekday
	At    time.Duration
}

// ParseRocTimes reads -roc-times: "[mon|tue|...] HH:MM[:SS]", comma separated,
// a time without a day every day; "off" or "" none.
func ParseRocTimes(s string) ([]RocTime, error) {
	if s = strings.TrimSpace(s); s == "" || strings.EqualFold(s, "off") {
		return nil, nil
	}
	var out []RocTime
	for _, part := range strings.Split(s, ",") {
		f := strings.Fields(part)
		if len(f) == 0 || len(f) > 2 {
			return nil, fmt.Errorf("opening %q is not \"[day] HH:MM\"", strings.TrimSpace(part))
		}
		rt := RocTime{Daily: len(f) == 1}
		if !rt.Daily {
			found := false
			for d := time.Sunday; d <= time.Saturday; d++ {
				if name := d.String(); strings.EqualFold(f[0], name) || strings.EqualFold(f[0], name[:3]) {
					rt.Day, found = d, true
				}
			}
			if !found {
				return nil, fmt.Errorf("opening %q: no such day", strings.TrimSpace(part))
			}
		}
		clock := f[len(f)-1]
		t, err := time.Parse("15:04:05", clock)
		if err != nil {
			t, err = time.Parse("15:04", clock)
		}
		if err != nil {
			return nil, fmt.Errorf("opening %q is not HH:MM", strings.TrimSpace(part))
		}
		rt.At = time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second
		out = append(out, rt)
	}
	return out, nil
}

// rocOpening is the opening now falls in.
func rocOpening(times []RocTime, now time.Time) (time.Time, bool) {
	for _, rt := range times {
		at, in := dailyOpening([]time.Duration{rt.At}, gameworld.RocWindow, now)
		if in && (rt.Daily || at.Weekday() == rt.Day) {
			return at, true
		}
	}
	return time.Time{}, false
}

// rocSummit is the running event.
type rocSummit struct {
	mu     sync.Mutex
	logger *slog.Logger
	times  []RocTime
	tried  time.Time
	w      *gameworld.World
	fight  *gameworld.RocFight
	// gate is whether the mountain's gate leads to w.
	gate bool
	// seen is Roc as the last pass found him: where the way out stands.
	seen combat.Monster
}

var roc = &rocSummit{}

// RunRoc runs the schedule and the fight until ctx ends.
func RunRoc(ctx context.Context, times []RocTime, logger *slog.Logger) {
	roc.mu.Lock()
	roc.times, roc.logger = times, logger
	roc.mu.Unlock()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		roc.tick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (r *rocSummit) log(msg string, args ...any) {
	if r.logger != nil {
		r.logger.Info("roc: "+msg, args...)
	}
}

func (r *rocSummit) running() bool { return r.w != nil && !r.w.Closed() }

func (r *rocSummit) tick(ctx context.Context, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if at, in := rocOpening(r.times, now); in && !at.Equal(r.tried) {
		r.tried = at
		if !r.running() {
			if err := r.openLocked(ctx, now); err != nil {
				if r.logger != nil {
					r.logger.Error("roc: the summit did not open", "err", err)
				}
			} else {
				r.fight.Skip(now.Sub(at))
			}
		}
	}
	r.passLocked(now)
}

// passLocked is the fight's pass.
func (r *rocSummit) passLocked(now time.Time) {
	if r.w == nil {
		return
	}
	if r.w.Closed() {
		r.w, r.fight, r.gate = nil, nil, false
		return
	}
	before := r.fight.Stage()
	r.fight.Tick(now)
	if s := r.fight.Stage(); s != before {
		r.log("stage", "stage", s.String(), "inside", len(r.w.Members()))
	}
}

// openLocked opens the summit, stands the stones and tells everyone.
func (r *rocSummit) openLocked(ctx context.Context, now time.Time) error {
	m := GameWorlds()
	if m == nil {
		return fmt.Errorf("no game-world data (-gameworld-dir)")
	}
	if clusterOn() {
		return fmt.Errorf("not carried on a cluster")
	}
	ref := m.Ref().WorldByCode(gameworld.RocTop)
	if ref == nil {
		return fmt.Errorf("no world %s in the game-world data", gameworld.RocTop)
	}
	w, err := m.OpenEvent(ctx, ref.ID, ref.Duration, ref.EmptyRemain)
	if err != nil {
		return fmt.Errorf("opening %s: %w", ref.Code, err)
	}
	r.w, r.gate = w, true
	r.fight = gameworld.NewRocFight((*rocHost)(r))
	r.fight.Tick(now)
	if r.fight.Stage() == gameworld.RocStageOver {
		r.w, r.fight = nil, nil
		return fmt.Errorf("the seal stones cannot stand")
	}
	tellEveryone(gameworld.EncodeRocText(gameworld.RocAppearKey))
	r.log("the summit is open", "world", w.ID.String())
	return nil
}

// tellEveryone sends a 0x300C payload to every player of every world.
func tellEveryone(payload []byte) {
	pkt := noticePacket(payload)
	for _, e := range allEntitiesAnywhere(openHub(nil)) {
		if e.Session != nil {
			_ = e.Session.Send(pkt)
		}
	}
}

// rocHost is the summit as its fight's host; r.mu is held.
type rocHost rocSummit

func (h *rocHost) Spawn(st gameworld.ActorStep) (int64, bool) {
	d := gameWorldDeps()
	bucket, pos, ok := InstancePlace(h.w, st.Region, st.X, st.Y, st.Z)
	if d.SpawnActor == nil || !ok {
		return 0, false
	}
	id, ok := d.SpawnActor(h.w, st.Monster, bucket, pos.X, pos.Y, pos.Z)
	if !ok {
		return 0, false
	}
	BroadcastMonsterSpawned(h.w.Hub, h.w.Monsters, id)
	if m, ok := h.w.Monsters.Get(id); ok {
		AnnounceUniqueSpawn(h.w.Hub, m, false)
		if m.CodeName == gameworld.RocCode {
			h.seen = m
		}
	}
	return id, true
}

func (h *rocHost) Alive(id int64) bool {
	m, ok := h.w.Monsters.Get(id)
	if ok && m.CodeName == gameworld.RocCode {
		h.seen = m
	}
	return ok
}

func (h *rocHost) Notice(payload []byte) {
	pkt := noticePacket(payload)
	for _, e := range h.w.Hub.AllEntities() {
		if e.Session != nil {
			_ = e.Session.Send(pkt)
		}
	}
}

func (h *rocHost) Scene(script string, length time.Duration) {
	n := 0
	for _, e := range h.w.Hub.AllEntities() {
		if e.Session != nil {
			playScene(h.w.Hub, e.CharacterID, e.Session, script, length)
			n++
		}
	}
	(*rocSummit)(h).log("scene", "script", script, "players", n)
}

func (h *rocHost) CloseGate() {
	h.gate = false
	tellEveryone(gameworld.EncodeRocText(gameworld.RocDisappearKey))
	(*rocSummit)(h).log("the mountain's gate is closed", "inside", len(h.w.Members()))
}

func (h *rocHost) Frenzy(id int64, n int) {
	(*rocSummit)(h).log("frenzy", "growth", n, "percent", n*gameworld.RocFrenzyPercent)
	startRocFrenzy(h.w, id, n)
}

func (h *rocHost) ExitGate() {
	g := &fgwGate{UID: nextGateUID(), World: h.w, in: h.w, Ref: gameworld.StructureRef(gameworld.RocExitGate, gameworld.GateRef()),
		hub: h.w.Hub, zone: h.seen.Zone, angle: gateYaw()}
	g.pos = world.Position{X: h.seen.X, Y: h.seen.Y, Z: h.seen.Z}
	g.region, g.lx, g.lz = regionLocalOf(g.zone, g.pos)
	// The gate's window names the place it leads to; the way out itself is
	// the player's own return point, which is that gate.
	g.dest = &gameworld.StartPos{Region: 23406, X: 1382, Y: 4056, Z: 1558}
	standGate(g, &Portal{UID: g.UID, World: h.w, Destinations: 1, Dest: g.dest, Out: true, gate: g})
}

func (h *rocHost) End(why string) {
	(*rocSummit)(h).log("the summit closes", "why", why, "inside", len(h.w.Members()))
	h.w.CloseAsync(gameworld.CloseManual)
}

// sealStoneBroke tells the running fight what stone brought.
func sealStoneBroke(w *gameworld.World, stone int64, ids []int64) {
	roc.mu.Lock()
	defer roc.mu.Unlock()
	if roc.w == w && roc.fight != nil {
		roc.fight.Brought(stone, ids)
	}
}

// startRocFrenzy starts (or grows) Roc's frenzy on his own book: n x 10 % on
// the damage he deals, both defences, the parry and the hit rate, the last two
// with the same number again flat (READ s:0x5846e2..0x5847a2).
func startRocFrenzy(w *gameworld.World, id int64, n int) {
	d, ok := skillDeps()
	m, alive := w.Monsters.Get(id)
	if !alive {
		return
	}
	v := float64(n * gameworld.RocFrenzyPercent)
	spec := buff.Spec{CasterID: monsterKey(id)}
	if lookup, has := d.skills.(skillByCode); ok && has {
		if row, err := lookup.GetSkillByCode(context.Background(), gameworld.RocFrenzy); err == nil && row != nil {
			spec = buffSpec(row, monsterKey(id))
			spec.DuraMs = 0
			rememberRow(true, id, row)
		}
	}
	spec.Stats = rocFrenzyWrites(v)
	d.hub, d.monsters = w.Hub, w.Monsters
	for _, r := range monsterBooks.Active(id) {
		if r.CasterID == monsterKey(id) && r.SkillID == spec.SkillID {
			ended, _ := monsterBooks.EndToken(id, r.Token)
			pushMonsterBuffEnd(d, m, ended)
		}
	}
	rec, _, refused, _ := monsterBooks.Start(id, spec, time.Now())
	if refused != buff.NotRefused || spec.SkillID == 0 {
		return
	}
	p := &proto.Packet{Opcode: OpBuffStart, Data: (&BuffStart{OwnerID: id, SkillID: rec.SkillID, Token: rec.Token,
		DurationMs: -1, RemainingMs: -1, OwnerKind: OwnerMonster}).Encode()}
	for _, e := range monsterWatchers(d.hub, d.monsters, m) {
		if e.Session != nil {
			sendMonsterPush(e.Session, p)
		}
	}
}

func rocFrenzyWrites(v float64) []buff.Contribution {
	var out []buff.Contribution
	add := func(slot skillparam.Slot, params ...int) {
		for _, p := range params {
			out = append(out, buff.Contribution{Param: p, Slot: slot, Value: v})
		}
	}
	add(0, buff.ParamDamagePhysA, buff.ParamDamagePhysB, buff.ParamDamageMagA, buff.ParamDamageMagB, buff.ParamParry, buff.ParamHitRate)
	add(1, buff.ParamPhysDefFlat, buff.ParamMagDefFlat, buff.ParamParry, buff.ParamHitRate)
	return out
}

// The gate.

// isRocGate reports the link's end on the summit.
func isRocGate(p teleport.Point) bool { return p.Code == gameworld.RocGatePoint }

// rocLink is link with the summit's level rule open upward: 80 to 102 in the
// table, 80 and up here (OURS, the user's decision: OpenSRO's cap is 110).
func rocLink(link teleport.Link, dest teleport.Point) teleport.Link {
	if !isRocGate(dest) {
		return link
	}
	rules := append([]teleport.Rule(nil), link.Rules...)
	for i := range rules {
		if rules[i].Type == 1 {
			rules[i].D2 = 255
		}
	}
	link.Rules = rules
	return link
}

// holdsGateItem reports whether the character holds what the gate to dest asks
// for. The rule's number is another data set's for the same item, so the item
// is known by its code.
func holdsGateItem(ctx context.Context, characterID int64, dest teleport.Point) bool {
	rt := questRT.Load()
	return isRocGate(dest) && rt != nil && rt.countItem(ctx, characterID, gameworld.RocKeyItem) > 0
}

// rocLayer is the summit while the mountain's gate is open, else nil.
func rocLayer() *gameworld.World {
	roc.mu.Lock()
	defer roc.mu.Unlock()
	if !roc.gate || !roc.running() {
		return nil
	}
	return roc.w
}

// rocClosedText is the gate's refusal while it is shut (OURS).
func rocClosedText() string {
	roc.mu.Lock()
	defer roc.mu.Unlock()
	if len(roc.times) == 0 {
		return "Roc's gate is closed"
	}
	var when []string
	for _, rt := range roc.times {
		day := "every day"
		if !rt.Daily {
			day = rt.Day.String() + "s"
		}
		when = append(when, fmt.Sprintf("%s at %02d:%02d", day, int(rt.At.Hours()), int(rt.At.Minutes())%60))
	}
	return "Roc's gate is closed. It opens " + strings.Join(when, ", ") + " (server time) for ten minutes."
}

// takeRocKey uses the key up; giveRocKey hands it back when the entry failed.
func takeRocKey(ctx context.Context, characterID int64) {
	if rt := questRT.Load(); rt != nil {
		rt.takeItem(ctx, characterID, gameworld.RocKeyItem, 1)
	}
}

func giveRocKey(ctx context.Context, characterID int64) {
	if rt := questRT.Load(); rt != nil {
		rt.addItem(ctx, characterID, gameworld.RocKeyItem, 1)
	}
}

const rocUsage = "usage: /instance roc open | close | status | scene | skip <duration, e.g. 10m>"

// rocCommand is the GM aid /instance roc (OURS): the event at any hour.
func rocCommand(ctx context.Context, f []string, now time.Time) gm.Result {
	r := roc
	r.mu.Lock()
	defer r.mu.Unlock()
	verb := "status"
	if len(f) > 0 {
		verb = strings.ToLower(f[0])
	}
	if verb == "open" {
		if r.running() {
			return gm.Result{Refused: true, Text: "the summit is open already"}
		}
		if err := r.openLocked(ctx, now); err != nil {
			return gm.Result{Refused: true, Text: err.Error()}
		}
		return gm.Result{Text: "Roc's summit is open: " + r.w.ID.String()}
	}
	if !r.running() {
		return gm.Result{Refused: verb != "status", Text: "the summit is closed"}
	}
	switch verb {
	case "close":
		(*rocHost)(r).End("a GM closed it")
		return gm.Result{Text: "closing " + r.w.ID.String()}
	case "scene":
		(*rocHost)(r).Scene(gameworld.RocArrival, gameworld.RocScene)
		return gm.Result{Text: "playing Roc's arrival to everyone on " + r.w.ID.String()}
	case "skip":
		var d time.Duration
		var err error
		if len(f) == 2 {
			d, err = time.ParseDuration(f[1])
		}
		if d <= 0 || err != nil {
			return gm.Result{Refused: true, Text: rocUsage}
		}
		r.fight.Skip(d)
		r.passLocked(now)
		fallthrough
	case "status":
		if r.fight == nil {
			return gm.Result{Text: "the summit is closed"}
		}
		out := fmt.Sprintf("%s: %s, %d inside, %d monsters alive, gate open %t", r.w.ID, r.fight.Stage(), len(r.w.Members()), r.w.Monsters.Count(), r.gate)
		if n := r.fight.Next(); !n.IsZero() {
			out += ", next in " + n.Sub(now).Round(time.Second).String()
		}
		return gm.Result{Text: out}
	}
	return gm.Result{Refused: true, Text: rocUsage}
}
