package session

// The quests' own worlds (round 1037, docs/protocol/quests.md 7b): a player,
// or a party's leader, enters one from the quest's NPC or by using its item;
// the leader's fellows are asked along. The script is gameworld.QuestFight;
// this is the entry, the invitation, and what the script acts on. READ unless
// marked. A world opens on this process, also on a cluster.

import (
	"context"
	"encoding/binary"
	"math"
	"math/rand"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const (
	// questInviteKind is 0x3080's kind (c:0x88aa60 case 7).
	questInviteKind byte = 7
	// questInviteWait is how long an invitation stands (OURS: the other
	// kinds' 30 s).
	questInviteWait = 30 * time.Second
	// questWorldEmpty is how long an empty world waits (s:0x8df434).
	questWorldEmpty = time.Minute
	// questWorldReach is how near the leader a fellow must be (s:0x9277c0).
	questWorldReach = 1000.0
	questWorldMost  = 8

	// questTrapHold is what a trap holds a soldier for (s:0x9024d0).
	questTrapHold = 10 * time.Second

	noticeQuestCondition = "UIIT_MSG_QUEST_INS_CONDITION"
	noticeQuestDeath     = "UIIT_MSG_QUEST_INS_DEATH"

	// ChatNPC is a monster's or an NPC's words (0x3026 kind 0xd): here its
	// code name and a text's key, which the client puts in words.
	ChatNPC byte = 0x0d
)

// questWorld is one open world.
type questWorld struct {
	rt     *questRuntime
	q      *quest.Quest
	w      *gameworld.World
	leader int64
	escort atomic.Pointer[cosObj]
	stage  int              // of a boss's worlds
	from   *gameworld.World // the world this one is entered from
	// gateTo is where the leader came from: the way out's name.
	gateTo gameworld.StartPos

	mu    sync.Mutex
	fight *gameworld.QuestFight
	// seen is the boss as last found; gone counts the passes without it.
	seen combat.Monster
	gone int
	dead map[int64]bool
	// trail is where players have stood in it, the ground known to be good
	// where no mesh tells (a dungeon).
	trail []questStep
}

type questStep struct {
	zone string
	at   world.Position
}

const (
	questTrailStep = 10.0 // between two kept steps
	questTrailMost = 512
)

// walked keeps e's place, when it is a new one; mu is held.
func (qw *questWorld) walked(e world.Entity) {
	if e.Move != nil {
		e.Pos, _ = e.Move.At(time.Now())
	}
	for _, s := range qw.trail {
		if s.zone == e.Zone && math.Hypot(s.at.X-e.Pos.X, s.at.Z-e.Pos.Z) < questTrailStep {
			return
		}
	}
	if len(qw.trail) < questTrailMost {
		qw.trail = append(qw.trail, questStep{e.Zone, e.Pos})
	}
}

// nearest is the kept step whose way from at is nearest to d; at itself
// when there is none.
func (qw *questWorld) nearest(zone string, at world.Position, d float64) world.Position {
	best, off := at, math.Inf(1)
	for _, s := range qw.trail {
		if s.zone != zone {
			continue
		}
		if o := math.Abs(math.Hypot(s.at.X-at.X, s.at.Z-at.Z) - d); o < off {
			best, off = s.at, o
		}
	}
	return best
}

type questInvite struct {
	qw    *questWorld
	until time.Time
}

var questWorlds struct {
	mu      sync.Mutex
	byWorld map[*gameworld.World]*questWorld
	invites map[int64]questInvite
}

func questWorldOf(w *gameworld.World) *questWorld {
	if w == nil {
		return nil
	}
	questWorlds.mu.Lock()
	defer questWorlds.mu.Unlock()
	return questWorlds.byWorld[w]
}

// questWorldWith is the open world characterID is in.
func questWorldWith(characterID int64) *questWorld {
	questWorlds.mu.Lock()
	defer questWorlds.mu.Unlock()
	for w, qw := range questWorlds.byWorld {
		if _, in := w.Hub.EntityByCharacterID(characterID); in {
			return qw
		}
	}
	return nil
}

// --- the entry --------------------------------------------------------------------

// worldRefusal is why e may not enter q's world now: a text key's text.
func (rt *questRuntime) worldRefusal(ctx context.Context, sess *gateway.Session, e world.Entity, q *quest.Quest) (string, bool) {
	r, id := q.Rule, e.CharacterID
	switch {
	case e.Life == world.LifeDead || instanceOf(sessionHub(sess)) != nil || GameWorlds() == nil:
		return quest.NoticeCannotUse, true
	case inJobMode(ctx, id) || ownsTransport(id):
		if t := r.Text(quest.TextTransport); t != "" {
			return t, true
		}
		return quest.NoticeCannotUse, true
	case r.World.Party && !rt.divideOK(id, q):
		return r.Text(quest.TextNotParty), true
	}
	if r.World.Party {
		if p, in := rt.deps.Parties.Get(id); !in || p.LeaderID != id {
			return r.Text(quest.TextNotLeader), true
		}
	}
	if r.From != "" && rt.countItem(ctx, id, r.From) < 1 || r.World.Toll != "" && rt.countItem(ctx, id, r.World.Toll) < 1 {
		if t := r.Text(quest.TextLost); t != "" {
			return t, true
		}
		return quest.NoticeCannotUse, true
	}
	return "", false
}

// openWorld opens q's world, takes e in and asks its fellows.
func (rt *questRuntime) openWorld(ctx context.Context, sess *gateway.Session, e world.Entity, q *quest.Quest) bool {
	return rt.openStage(ctx, sess, e, q, 0, nil)
}

// stageWorld is the world of q's stage and its life.
func stageWorld(q *quest.Quest, stage int) (string, int) {
	w := q.Rule.World
	if stage < len(w.Stages) && w.Stages[stage].World != "" {
		return w.Stages[stage].World, w.Stages[stage].Millis
	}
	return w.World, w.Millis
}

// openStage is openWorld for one of q's stages, entered from prev's world
// when that is not nil.
func (rt *questRuntime) openStage(ctx context.Context, sess *gateway.Session, e world.Entity, q *quest.Quest, stage int, prev *questWorld) bool {
	r, m := q.Rule, GameWorlds()
	code, millis := stageWorld(q, stage)
	log := rt.deps.Logger.With("character_id", e.CharacterID, "quest", q.Code)
	ref := m.Ref().WorldByCode(code)
	if ref == nil {
		log.Warn("quest: no such world in the game-world data", "world", code)
		return false
	}
	w, err := m.OpenEvent(ctx, ref.ID, time.Duration(millis)*time.Millisecond, questWorldEmpty)
	if err != nil {
		log.Warn("quest: its world did not open", "err", err)
		return false
	}
	qw := &questWorld{rt: rt, q: q, w: w, leader: e.CharacterID, dead: map[int64]bool{}, stage: stage}
	region, x, z := regionLocalOf(e.Zone, e.Pos)
	qw.gateTo = gameworld.StartPos{Region: region, X: x, Y: e.Pos.Y, Z: z}
	if prev != nil {
		qw.from, qw.gateTo = prev.w, prev.gateTo
	}
	if o := r.World.Out; o != nil {
		qw.gateTo = gameworld.StartPos{Region: o.Region, X: o.X, Y: o.Y, Z: o.Z}
	}
	qw.fight = gameworld.NewQuestFight(questScript(q, stage), (*questHost)(qw))
	questWorlds.mu.Lock()
	if questWorlds.byWorld == nil {
		questWorlds.byWorld, questWorlds.invites = map[*gameworld.World]*questWorld{}, map[int64]questInvite{}
	}
	questWorlds.byWorld[w] = qw
	questWorlds.mu.Unlock()
	fellows := rt.fellows(ctx, sess, e, q)
	if err := EnterInstance(ctx, sess, w, "quest world"); err != nil {
		log.Warn("quest: the entry failed", "err", err)
		w.CloseAsync(gameworld.CloseManual)
		return false
	}
	if r.World.Toll != "" {
		rt.takeItem(ctx, e.CharacterID, r.World.Toll, 1)
	}
	rt.enteredWorld(ctx, e.CharacterID, q)
	for _, f := range fellows {
		askMu.Lock()
		open := questionOpen(f.CharacterID) // round 1142
		if !open {
			questWorlds.mu.Lock()
			questWorlds.invites[f.CharacterID] = questInvite{qw: qw, until: time.Now().Add(questInviteWait)}
			questWorlds.mu.Unlock()
		}
		askMu.Unlock()
		if open {
			continue
		}
		_ = f.Session.Send(&proto.Packet{Opcode: OpRequestBox, Data: encodeQuestInvite(w, millis)})
	}
	log.Info("quest: world opened", "world", w.ID.String(), "asked", len(fellows))
	return true
}

// enteredWorld marks a once-a-day world's day.
func (rt *questRuntime) enteredWorld(ctx context.Context, id int64, q *quest.Quest) {
	if ql, err := rt.logOf(ctx, id); err == nil && q.Rule.Daily {
		rt.change(ctx, nil, id, ql, q, func(s *quest.State) { s.Supplied = questToday() })
	}
}

// fellows are the leader's party members who may come: the quest under way,
// alive, near the leader.
func (rt *questRuntime) fellows(ctx context.Context, sess *gateway.Session, e world.Entity, q *quest.Quest) []world.Entity {
	hub := sessionHub(sess)
	if !q.Rule.World.Party || rt.deps.Parties == nil || hub == nil {
		return nil
	}
	p, in := rt.deps.Parties.Get(e.CharacterID)
	if !in {
		return nil
	}
	var out []world.Entity
	for _, m := range p.Members {
		o, ok := hub.EntityByCharacterID(m.CharacterID)
		if !ok || o.CharacterID == e.CharacterID || o.Session == nil || o.Zone != e.Zone || o.Life == world.LifeDead ||
			math.Hypot(o.Pos.X-e.Pos.X, o.Pos.Z-e.Pos.Z) > questWorldReach || !rt.achieving(ctx, o.CharacterID, q) ||
			inJobMode(ctx, o.CharacterID) || ownsTransport(o.CharacterID) {
			continue
		}
		out = append(out, o)
	}
	return out
}

func (rt *questRuntime) achieving(ctx context.Context, id int64, q *quest.Quest) bool {
	ql, err := rt.logOf(ctx, id)
	if err != nil {
		return false
	}
	ql.mu.Lock()
	defer ql.mu.Unlock()
	return ql.log.Achieving(q.ID)
}

// encodeQuestInvite is 0x3080 kind 7: the world's entry record (read at
// c:0x889cc0; written at s:0x8df3a0: the world and its layer, kind 6, 0, 2,
// 1, its life, its empty time, and a list, here empty).
func encodeQuestInvite(w *gameworld.World, millis int) []byte {
	b := binary.LittleEndian.AppendUint16([]byte{questInviteKind}, w.ID.World)
	b = binary.LittleEndian.AppendUint16(b, uint16(w.ID.Layer))
	b = append(b, 6, 0, 0, 0, 0, 2, 1)
	b = binary.LittleEndian.AppendUint32(b, uint32(millis))
	b = binary.LittleEndian.AppendUint32(b, uint32(questWorldEmpty/time.Millisecond))
	return binary.LittleEndian.AppendUint16(b, 0)
}

// questInviteAnswer takes a 0x3080 answer to an invitation; false when none
// waits for me.
func questInviteAnswer(ctx context.Context, sess *gateway.Session, me world.Entity, data []byte) bool {
	questWorlds.mu.Lock()
	inv, ok := questWorlds.invites[me.CharacterID]
	delete(questWorlds.invites, me.CharacterID)
	questWorlds.mu.Unlock()
	if !ok || time.Now().After(inv.until) {
		return false
	}
	if accept, _ := guild.DecodeAnswer(data); !accept {
		return true
	}
	qw, rt := inv.qw, inv.qw.rt
	if why := qw.lateRefusal(ctx, sess, me); why != "" {
		questNotice(sess, why)
		return true
	}
	if err := EnterInstance(ctx, sess, qw.w, "quest world"); err != nil {
		rt.deps.Logger.Warn("quest: the entry failed", "character_id", me.CharacterID, "quest", qw.q.Code, "err", err)
		return true
	}
	rt.enteredWorld(ctx, me.CharacterID, qw.q)
	return true
}

// lateRefusal is why an invited fellow may not follow any more: out of the
// party, or the boss stands already.
func (qw *questWorld) lateRefusal(ctx context.Context, sess *gateway.Session, me world.Entity) string {
	rt := qw.rt
	p, in := rt.deps.Parties.Get(me.CharacterID)
	with := in && p.Has(qw.leader)
	qw.mu.Lock()
	begun := qw.fight.Over() || qw.fight.Boss() != 0
	qw.mu.Unlock()
	in1 := instanceOf(sessionHub(sess))
	if !with || begun || qw.w.Closed() || me.Life == world.LifeDead || in1 != nil && in1 != qw.from ||
		len(qw.w.Members()) >= questWorldMost || !rt.divideOK(me.CharacterID, qw.q) || !rt.achieving(ctx, me.CharacterID, qw.q) {
		return noticeQuestCondition
	}
	if inJobMode(ctx, me.CharacterID) || ownsTransport(me.CharacterID) {
		return qw.q.Rule.Text(quest.TextTransport)
	}
	return ""
}

// worldPage is the NPC's page of a world quest under way, with the line that
// enters; false when the rule has none, or its item is to be given again.
func (rt *questRuntime) worldPage(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, q *quest.Quest, st quest.State) bool {
	r := q.Rule
	if r.World == nil {
		return false
	}
	if key := r.Text(quest.TextStranded); key != "" && t.npc == q.CompleteNPC() {
		// Its world is gone, and nothing leads into it (s:0x8ebe30).
		t.pending, t.stage = q.ID, talkWorld
		okPage(sess, key)
		return true
	}
	door := q.CompleteNPC()
	if r.World.Door != "" {
		door = r.World.Door
	}
	if r.World.ByItem || r.Text(quest.TextPage) == "" || t.npc != door ||
		r.Supply > 0 && rt.countItem(ctx, e.CharacterID, r.Use) < 1 {
		return false
	}
	if r.Daily && st.Supplied == questToday() {
		t.pending, t.stage = q.ID, talkDone
		okPage(sess, r.Text(quest.TextNoMore))
		return true
	}
	t.pending, t.stage = q.ID, talkWorld
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, r.Text(quest.TextPage), []string{r.Text(quest.TextEnter)})})
	return true
}

// answerWorld is that line's.
func (rt *questRuntime) answerWorld(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, q *quest.Quest, resp int) {
	if resp != quest.RespListBase || !rt.achieving(ctx, e.CharacterID, q) {
		return
	}
	t.stage = talkDone
	if q.Rule.Text(quest.TextStranded) != "" {
		rt.terminate(ctx, sess, e, t)
		rt.giveUp(ctx, sess, e, q)
		return
	}
	if why, no := rt.worldRefusal(ctx, sess, e, q); no {
		if q.Rule.World.Party {
			okPage(sess, why)
			return
		}
		t.notice = why
		rt.terminate(ctx, sess, e, t)
		return
	}
	rt.terminate(ctx, sess, e, t)
	rt.openWorld(ctx, sess, e, q)
}

// trapSoldier holds the selected soldier of the player's world.
func (rt *questRuntime) trapSoldier(me world.Entity, r *quest.Rule, target int64) (func(), string) {
	qw := questWorldWith(me.CharacterID)
	if qw == nil || qw.q.Rule != r {
		return nil, quest.NoticeCannotUse
	}
	m, why := targetIn(qw.w.Monsters, me, r, target)
	if why != "" {
		return nil, why
	}
	return func() { qw.w.Monsters.HoldStill(m.ID, time.Now().Add(questTrapHold), false) }, ""
}

// --- the script's world ---------------------------------------------------------------

func questScript(q *quest.Quest, stage int) *gameworld.QuestScript {
	r, w := q.Rule, q.Rule.World
	s := &gameworld.QuestScript{Shape: w.Shape, Boss: w.Boss, Add: w.Add, AddEvery: time.Duration(w.AddEvery) * time.Second,
		AddAfterDeath: w.AddAfterDeath, Fight: time.Duration(w.Fight) * time.Minute, Begin: r.Text(quest.TextBegin),
		Ten: r.Text(quest.TextTen), Five: r.Text(quest.TextFive), Pass: r.Text(quest.TextPass), Fail: r.Text(quest.TextFail)}
	s.Scene, s.After = time.Duration(w.SceneSecs)*time.Second, time.Duration(w.AfterSecs)*time.Second
	s.Escort, s.Hello, s.Onward = w.Escort, w.Hello, w.Next != ""
	for _, l := range w.Lines {
		s.Lines = append(s.Lines, gameworld.QuestLine{Key: l.Key, Stays: time.Duration(l.Secs) * time.Second})
	}
	for i, st := range w.Stages {
		if st.World != "" { // one world a stage
			if i != stage {
				continue
			}
			s.Fight, s.Onward = time.Duration(st.Fight)*time.Minute, i+1 < len(w.Stages)
		}
		s.Stages = append(s.Stages, gameworld.QuestStage{Monster: st.Monster, Says: st.Says, Dies: st.Dies, Wins: st.Wins})
	}
	return s
}

// tickWorlds is a second of every open world.
func (rt *questRuntime) tickWorlds(ctx context.Context, now time.Time) {
	questWorlds.mu.Lock()
	var open []*questWorld
	for w, qw := range questWorlds.byWorld {
		if w.Closed() {
			delete(questWorlds.byWorld, w)
			go qw.dropEscort(ctx)
			continue
		}
		open = append(open, qw)
	}
	for id, inv := range questWorlds.invites {
		if now.After(inv.until) || inv.qw.w.Closed() {
			delete(questWorlds.invites, id)
		}
	}
	questWorlds.mu.Unlock()
	for _, qw := range open {
		qw.tick(ctx, now)
	}
}

func (qw *questWorld) tick(ctx context.Context, now time.Time) {
	rt, here := qw.rt, false
	var out []world.Entity
	for _, e := range qw.w.Hub.AllEntities() {
		if e.Session == nil || arrivalHeld(e.CharacterID) {
			continue
		}
		here = true
		qw.mu.Lock()
		qw.walked(e)
		was := qw.dead[e.CharacterID]
		qw.dead[e.CharacterID] = e.Life == world.LifeDead
		over := qw.fight.Over() || qw.fight.Leaving()
		qw.mu.Unlock()
		if e.Life == world.LifeDead && !was {
			questNotice(e.Session, noticeQuestDeath)
		}
		// The quest given up, or the party left: out (s:0x8dbcf0's fellows).
		if !over && (qw.q.Rule.World.Party && !rt.divideOK(e.CharacterID, qw.q) || !rt.achieving(ctx, e.CharacterID, qw.q)) {
			out = append(out, e)
		}
	}
	for _, e := range out {
		questNotice(e.Session, noticeQuestCondition)
		if err := returnFromInstance(ctx, e.Session, qw.w.Hub, "quest world left"); err != nil {
			rt.deps.Logger.Warn("quest: the way out failed", "character_id", e.CharacterID, "err", err)
		}
	}
	if !here {
		qw.dropEscort(ctx)
		return // nobody has arrived, or everyone left: the empty time runs
	}
	qw.mu.Lock()
	defer qw.mu.Unlock()
	if id := qw.fight.Boss(); id != 0 {
		// A boss can die of a wound with nobody's blow to tell of it.
		if m, ok := qw.w.Monsters.Get(id); ok {
			qw.seen, qw.gone = m, 0
		} else if qw.gone++; qw.gone > 2 {
			qw.fight.Died(id, now, qw.anyBerserk())
		}
	}
	qw.fight.Tick(now)
}

func (qw *questWorld) anyBerserk() bool {
	z := gameWorldDeps().Zerk
	for _, e := range qw.w.Hub.AllEntities() {
		if z != nil && z.Active(e.CharacterID) {
			return true
		}
	}
	return false
}

// questWorldKill tells the world's script of a kill in it.
func questWorldKill(sess *gateway.Session, characterID int64, m combat.Monster) {
	qw := questWorldOf(instanceOf(sessionHub(sess)))
	if qw == nil {
		return
	}
	z := gameWorldDeps().Zerk
	qw.mu.Lock()
	defer qw.mu.Unlock()
	if m.ID == qw.fight.Boss() {
		qw.seen = m
		qw.fight.Died(m.ID, time.Now(), z != nil && z.Active(characterID))
	}
}

// tickWorldClock counts a world quest's time down; outside its world it has
// none.
func (rt *questRuntime) tickWorldClock(ctx context.Context, e world.Entity, ql *questLog, q *quest.Quest) {
	qw := questWorldWith(e.CharacterID)
	in := qw != nil && qw.q == q
	ql.mu.Lock()
	s := ql.log[q.ID]
	if s == nil || s.Status != quest.StatusAchieving || s.Left <= 0 {
		ql.mu.Unlock()
		return
	}
	if s.Left--; !in {
		s.Left = 0
	}
	show := s.Left%60 == 0
	ql.mu.Unlock()
	if show {
		st, _ := rt.persist(ctx, e.CharacterID, ql, q.ID)
		rt.sendUpdate(e.Session, quest.UpdateChange, q, &st)
	}
}

// questHost is a world as its script's host; qw.mu is held.
type questHost questWorld

func (h *questHost) players() []world.Entity {
	var out []world.Entity
	for _, e := range h.w.Hub.AllEntities() {
		if e.Session != nil {
			out = append(out, e)
		}
	}
	return out
}

// place is where code comes: Near to Far from its point or from a player, on
// ground that can be walked to from there.
func (h *questHost) place(code string) (zone string, at world.Position, ok bool) {
	r := h.q.Rule.World
	from := r.BossAt
	if code == r.Add && r.AddAt != nil {
		from = r.AddAt
	}
	if from != nil {
		y := from.Y
		if zone, at, ok = InstancePlace(h.w, from.Region, from.X, y, from.Z); !ok {
			return "", at, false
		}
		if s, on := navArrivalHeight(zone, at); on {
			at.Y = s
		}
	} else {
		list := h.players()
		if len(list) == 0 {
			return "", at, false
		}
		e := list[rand.Intn(len(list))]
		zone, at = e.Zone, e.Pos
	}
	if r.Far <= 0 {
		return zone, at, true
	}
	// OURS: a wall between shortens the way; the farthest of a few tries is
	// taken (the original asks the mesh for a free place by itself).
	best, far := at, -1.0
	for range 8 {
		a, d := rand.Float64()*2*math.Pi, r.Near+rand.Float64()*(r.Far-r.Near)
		if len(r.Stages) > 0 && code == r.Stages[0].Monster {
			d += r.First
		}
		tx, tz := at.X+d*math.Cos(a), at.Z+d*math.Sin(a)
		end, clipped := navLegEnd(zone, at, tx, tz)
		x, y, z := end.X, end.Y, end.Z
		if math.IsNaN(y) { // no mesh here: a wall could stand anywhere
			if from != nil {
				return zone, at, true
			}
			return zone, (*questWorld)(h).nearest(zone, at, d), true
		}
		got := math.Hypot(x-at.X, z-at.Z)
		if got > far {
			best, far = world.Position{X: x, Y: y, Z: z}, got
		}
		if !clipped {
			break
		}
	}
	return zone, best, true
}

func (h *questHost) Spawn(code string, asleep bool) (int64, bool) {
	d := gameWorldDeps()
	zone, at, ok := h.place(code)
	if !ok || d.SpawnActor == nil {
		return 0, false
	}
	id, ok := d.SpawnActor(h.w, code, zone, at.X, at.Y, at.Z)
	if !ok {
		return 0, false
	}
	if asleep {
		h.w.Monsters.HoldStill(id, time.Now().Add(time.Hour), true)
	}
	BroadcastMonsterSpawned(h.w.Hub, h.w.Monsters, id)
	h.rt.deps.Logger.Info("quest: monster", "quest", h.q.Code, "world", h.w.ID.String(), "monster", code, "id", id)
	return id, true
}

func (h *questHost) Wake(id int64) { h.w.Monsters.Release(id) }

func (h *questHost) Alive(id int64) bool { _, ok := h.w.Monsters.Get(id); return ok }

func (h *questHost) Remove(id int64) {
	if rt := runtimeOfWorld(h.w); rt != nil && rt.ai != nil {
		rt.ai.removeNow(id)
		return
	}
	h.w.Monsters.Remove(id)
}

// speaker is a monster's or a companion's name as the client looks it up: its
// text key less the "SN_". Several share another's name (round 1038).
func speaker(code string) string {
	key := ""
	if row, ok := cosRowByCode(code); ok {
		key = row.NameKey
	} else if d := gameWorldDeps(); d.NameKey != nil {
		key = d.NameKey(code)
	}
	if name, ok := strings.CutPrefix(key, "SN_"); ok {
		return name
	}
	return code
}

func (h *questHost) Say(id int64, key string) {
	code := h.seen.CodeName
	if m, ok := h.w.Monsters.Get(id); ok {
		code = m.CodeName
	}
	for _, e := range h.players() {
		_ = sendChatUpdate(e.Session, &ChatUpdate{Type: ChatNPC, Sender: speaker(code), Message: key})
	}
}

func (h *questHost) Notice(key string) {
	for _, e := range h.players() {
		questNotice(e.Session, key)
	}
}

func (h *questHost) Clock(left time.Duration) {
	ctx := context.Background()
	for _, e := range h.players() {
		if ql, err := h.rt.logOf(ctx, e.CharacterID); err == nil {
			h.rt.change(ctx, e.Session, e.CharacterID, ql, h.q, func(s *quest.State) { s.Left = int(left / time.Second) })
		}
	}
}

func (h *questHost) Safe(d time.Duration) {
	for _, e := range h.players() {
		playScene(h.w.Hub, e.CharacterID, e.Session, h.q.Rule.World.Scene, d)
	}
}

// Hold keeps everyone from harm and from harming while a boss speaks (READ:
// character state 0xd). OURS: they can still walk.
func (h *questHost) Hold(on bool) {
	for _, e := range h.players() {
		if on {
			protectFor(h.w.Hub, e.CharacterID, e.Session, "a boss speaks", time.Minute)
		} else {
			endProtectionGen(h.w.Hub, e.CharacterID, 0, "the boss has spoken")
		}
	}
}

func (h *questHost) Living() int {
	n := 0
	for _, e := range h.players() {
		if e.Life != world.LifeDead {
			n++
		}
	}
	return n
}

// Passed gives the quest to everyone here who has it under way and holds what
// it asks for, and turns those items into the one it gives.
func (h *questHost) Passed() {
	ctx, rt, r := context.Background(), h.rt, h.q.Rule
	for _, e := range h.players() {
		id := e.CharacterID
		ql, err := rt.logOf(ctx, id)
		if err != nil || r.From != "" && rt.countItem(ctx, id, r.From) < 1 {
			continue
		}
		ql.mu.Lock()
		won := quest.Win(ql.log, h.q)
		ql.mu.Unlock()
		if !won {
			continue
		}
		for _, code := range []string{r.From, r.Use} {
			if code != "" {
				rt.takeItem(ctx, id, code, -1)
			}
		}
		if r.Give != "" {
			rt.addItem(ctx, id, r.Give, 1)
		}
		st, _ := rt.persist(ctx, id, ql, h.q.ID)
		rt.sendUpdate(e.Session, quest.UpdateChange, h.q, &st)
		if t := r.Text(quest.TextOK); t != "" {
			questNotice(e.Session, t)
		}
		if r.World.Auto {
			rt.payNow(ctx, e, ql, h.q)
		}
		rt.refreshMarks(ctx, e.Session, id, e.Level)
		rt.deps.Logger.Info("quest: world won", "character_id", id, "quest", h.q.Code)
	}
}

// --- a companion, and the way on ----------------------------------------------------

func escortOf(characterID int64) *cosObj {
	for _, o := range cosWorld.owned(characterID) {
		if o.kind == cos.KindEscort || o.kind == cos.KindFighter {
			return o
		}
	}
	return nil
}

// dropEscort sends this world's companion away, and no other's: the quest
// before it still has a world for a while.
func (qw *questWorld) dropEscort(ctx context.Context) {
	if o := qw.escort.Swap(nil); o != nil {
		releaseCOS(ctx, o, releaseDelete)
	}
}

func (h *questHost) Escort(code string) {
	if e, ok := h.w.Hub.EntityByCharacterID(h.leader); ok {
		spawnCaptive(e, code)
		h.escort.Store(escortOf(h.leader))
	}
}

func (h *questHost) EscortSays(key string) {
	for _, e := range h.players() {
		_ = sendChatUpdate(e.Session, &ChatUpdate{Type: ChatNPC, Sender: speaker(h.q.Rule.World.Escort), Message: key})
	}
}

func (h *questHost) There() bool {
	for _, s := range h.q.Rule.Spots {
		zone, at, ok := InstancePlace(h.w, s.Region, s.X, s.Y, s.Z)
		if !ok {
			continue
		}
		for _, e := range h.players() {
			if e.Move != nil {
				e.Pos, _ = e.Move.At(time.Now())
			}
			if e.Life != world.LifeDead && e.Zone == zone && math.Hypot(e.Pos.X-at.X, e.Pos.Z-at.Z) <= s.Radius {
				return true
			}
		}
	}
	return false
}

func (h *questHost) Failed() {
	for _, e := range h.players() {
		h.rt.giveUp(context.Background(), e.Session, e, h.q)
	}
}

func (h *questHost) Onward() {
	qw := (*questWorld)(h)
	go qw.onward(context.Background())
}

// onward sends the world's players to the next stage's world, or into the
// next quest's.
func (qw *questWorld) onward(ctx context.Context) {
	rt, r := qw.rt, qw.q.Rule
	qw.dropEscort(ctx)
	if r.World.Next != "" {
		q := rt.cat.ByCode[r.World.Next]
		for _, e := range (*questHost)(qw).players() {
			if q == nil || !rt.startNow(ctx, e, q) {
				continue
			}
			if q.Rule != nil && q.Rule.World != nil {
				rt.openStage(ctx, e.Session, e, q, 0, qw)
			}
		}
		return
	}
	lead := qw.leader
	if rt.deps.Parties != nil {
		if p, in := rt.deps.Parties.Get(lead); in {
			lead = p.LeaderID
		}
	}
	e, ok := qw.w.Hub.EntityByCharacterID(lead)
	if !ok || e.Session == nil || e.Life == world.LifeDead {
		rt.deps.Logger.Info("quest: nobody leads on", "quest", qw.q.Code, "stage", qw.stage)
		return
	}
	rt.openStage(ctx, e.Session, e, qw.q, qw.stage+1, qw)
}

// startNow starts q for e with no NPC (READ s:0x8e51a0).
func (rt *questRuntime) startNow(ctx context.Context, e world.Entity, q *quest.Quest) bool {
	ql, err := rt.logOf(ctx, e.CharacterID)
	if err != nil {
		return false
	}
	ql.mu.Lock()
	if s := ql.log[q.ID]; s != nil && s.Status != quest.StatusNoData {
		again := s.Status == quest.StatusAchieving
		ql.mu.Unlock()
		return again
	}
	s, give := quest.Start(ql.log, q)
	st := s.Clone()
	ql.mu.Unlock()
	for _, it := range give {
		rt.addItem(ctx, e.CharacterID, it.Code, max(it.Count, 1))
	}
	_, _ = rt.persist(ctx, e.CharacterID, ql, q.ID)
	rt.sendUpdate(e.Session, quest.UpdateAdd, q, &st)
	rt.refreshMarks(ctx, e.Session, e.CharacterID, e.Level)
	rt.deps.Logger.Info("quest: started by itself", "character_id", e.CharacterID, "quest", q.Code)
	return true
}

// payNow pays a finished quest where its player stands.
func (rt *questRuntime) payNow(ctx context.Context, e world.Entity, ql *questLog, q *quest.Quest) {
	ql.wmu.Lock()
	ql.mu.Lock()
	var prev quest.State
	if s := ql.log[q.ID]; s != nil {
		prev = s.Clone()
	}
	ok, take := quest.Claim(ql.log, q, "")
	ql.mu.Unlock()
	if !ok {
		ql.wmu.Unlock()
		return
	}
	if _, err := rt.persistLocked(ctx, e.CharacterID, ql, q.ID); err != nil {
		ql.mu.Lock()
		ql.log[q.ID] = &prev
		ql.mu.Unlock()
		ql.wmu.Unlock()
		return
	}
	ql.wmu.Unlock()
	for _, it := range take {
		rt.takeItem(ctx, e.CharacterID, it.Code, -1)
	}
	rt.pay(ctx, e.Session, e, q, q.Reward.Items)
	rt.sendUpdate(e.Session, quest.UpdateDropped, q, nil)
	questNotice(e.Session, quest.NoticeEnd)
}

// giveUp takes a quest under way from e, and the one before it back.
func (rt *questRuntime) giveUp(ctx context.Context, sess *gateway.Session, e world.Entity, q *quest.Quest) {
	ql, err := rt.logOf(ctx, e.CharacterID)
	if err != nil {
		return
	}
	ql.mu.Lock()
	active := ql.log.Active(q.ID)
	take := quest.Abandon(ql.log, q)
	ql.mu.Unlock()
	if !active {
		return
	}
	for _, it := range take {
		rt.takeItem(ctx, e.CharacterID, it.Code, -1)
	}
	_, _ = rt.persist(ctx, e.CharacterID, ql, q.ID)
	rt.sendUpdate(sess, quest.UpdateRemove, q, nil)
	rt.undoBack(ctx, e, ql, q)
	rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
	rt.deps.Logger.Info("quest: lost", "character_id", e.CharacterID, "quest", q.Code)
}

// undoBack has the quest before q done again.
func (rt *questRuntime) undoBack(ctx context.Context, e world.Entity, ql *questLog, q *quest.Quest) {
	if q.Rule == nil || q.Rule.World == nil || q.Rule.World.Back == "" {
		return
	}
	b := rt.cat.ByCode[q.Rule.World.Back]
	if b == nil {
		return
	}
	ql.mu.Lock()
	quest.Undo(ql.log, b)
	ql.mu.Unlock()
	_, _ = rt.persist(ctx, e.CharacterID, ql, b.ID)
}

func (h *questHost) Gate() {
	g := &fgwGate{UID: nextGateUID(), World: h.w, in: h.w, Ref: gameworld.StructureRef(gameworld.RocExitGate, gameworld.GateRef()),
		hub: h.w.Hub, zone: h.seen.Zone, angle: gateYaw(), pos: world.Position{X: h.seen.X, Y: h.seen.Y, Z: h.seen.Z}}
	g.region, g.lx, g.lz = regionLocalOf(g.zone, g.pos)
	g.dest = &h.gateTo
	standGate(g, &Portal{UID: g.UID, World: h.w, Destinations: 1, Dest: g.dest, Out: true, gate: g})
}

func (h *questHost) End(why string) {
	h.rt.deps.Logger.Info("quest: world closes", "quest", h.q.Code, "world", h.w.ID.String(), "why", why, "inside", len(h.w.Members()))
	(*questWorld)(h).dropEscort(context.Background())
	h.w.CloseAsync(gameworld.CloseManual)
}

// targetIn is the selected monster of monsters, when the rule may take it.
func targetIn(monsters *combat.Hub, me world.Entity, r *quest.Rule, target int64) (combat.Monster, string) {
	if target == 0 || monsters == nil {
		return combat.Monster{}, quest.NoticeNoTarget
	}
	m, ok := monsters.Get(target)
	if !ok || m.Zone != me.Zone || m.HP <= 0 {
		return combat.Monster{}, quest.NoticeNoTarget
	}
	hit := false
	for _, t := range r.Targets {
		hit = hit || strings.EqualFold(t, m.CodeName)
	}
	if !hit {
		if k := r.Text(quest.TextFar); k != "" {
			return m, k
		}
		return m, quest.NoticeCannotUse
	}
	if math.Hypot(m.X-me.Pos.X, m.Z-me.Pos.Z) > r.Radius {
		return m, quest.NoticeTooFar
	}
	return m, ""
}
