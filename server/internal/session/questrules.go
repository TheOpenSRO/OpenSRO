package session

import (
	"context"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The quests with a behaviour of their own (round 1035; quest/rules.go has
// the shapes and where each was READ): an item used at a place or on a
// monster, a captive led to its NPC against the clock, a guardian called, a
// wait, and the conversations that are whole quests. Also the quest log's
// clocks: a time limit, a captive's hold, the day and night quests.

// UseOptionMonster marks a use request whose Target is the monster the
// player has selected (OURS: retail's server keeps the selection itself).
const UseOptionMonster byte = 0xC8

// The rest of the numbers of the handlers (rules.go cites them).
const (
	questSummonNear  = 20.0
	questSummonFar   = 100.0
	questSummonLife  = 300 * time.Second // s:0x8c7910
	questRandHundred = 101               // rand() % 0x65
	captiveMissing   = 3                 // seconds without its captive before it is set beside the player again (OURS)
)

type questUse struct {
	quest *quest.Quest
	spot  quest.Spot
	until time.Time
}

type questRules struct {
	mu      sync.Mutex
	uses    map[int64]questUse
	missing map[int64]int
	called  map[int64]time.Time // called monsters and when each leaves
	job     map[int64]byte
}

// questPeriods counts the starts of the day and night quests in the running
// day or night (LuaStartDayLimit; OURS: in memory, so a restart starts anew).
var questPeriods struct {
	mu    sync.Mutex
	day   bool
	taken map[int64]int
}

func questDay() bool {
	c := GameClock()
	return c == nil || quest.IsDay(int(c.At(time.Now()).Hour))
}

func questPeriodTaken(id int64) int {
	day := questDay()
	questPeriods.mu.Lock()
	defer questPeriods.mu.Unlock()
	if questPeriods.day != day {
		questPeriods.day, questPeriods.taken = day, nil
	}
	return questPeriods.taken[id]
}

func notePeriod(q *quest.Quest) {
	if q.PeriodLimit <= 0 {
		return
	}
	questPeriodTaken(q.ID)
	questPeriods.mu.Lock()
	defer questPeriods.mu.Unlock()
	if questPeriods.taken == nil {
		questPeriods.taken = map[int64]int{}
	}
	questPeriods.taken[q.ID]++
}

func (rt *questRuntime) intn(n int) int {
	if rt.deps.Intn != nil {
		return rt.deps.Intn(n)
	}
	return rand.Intn(n)
}

func questNotice(sess *gateway.Session, key string) {
	if sess != nil && key != "" {
		sess.Send(&proto.Packet{Opcode: quest.OpEventMessage, Data: quest.EncodeEventMessage(key)})
	}
}

// hiddenByRule reports a mission the character is not shown: the way of a
// RuleWait quest that was not picked.
func hiddenByRule(q *quest.Quest, s *quest.State, m quest.Mission) bool {
	if q.Rule != nil && q.Rule.Kind == quest.RuleRelay {
		return m.Index != quest.Relay(q, s) // one at a time
	}
	if q.Rule == nil || q.Rule.Kind != quest.RuleWait {
		return false
	}
	return (m.Type == quest.MissionTimeCheck) != (s.Held != 0)
}

// ruleMenu is q's line for key at npc. QNO_RM_OLDWOMAN_2's are its own, by
// the way picked (s:0x89e050).
func ruleMenu(q *quest.Quest, s *quest.State, npc, key string) string {
	if q.Rule != nil && q.Rule.Kind == quest.RuleWait {
		waits := s != nil && s.Held != 0
		n := ""
		switch strings.TrimPrefix(key, "BASIC_MENUSTRING_") {
		case "AT_ACCEPT":
			n = map[bool]string{false: "03", true: "07"}[waits]
		case "NOT_ACHIEVED":
			n = map[bool]string{false: "04", true: "08"}[waits]
		case "ACHIEVED":
			n = map[bool]string{false: "10", true: "11"}[waits]
		}
		if n != "" {
			return "SN_TALK_" + q.Code + "_" + n
		}
	}
	return q.MenuText(npc, key)
}

// --- an item's use ------------------------------------------------------------

// useQuestItem uses an item some quest's behaviour is for: false when the
// item is no such one. A use that is refused says why and keeps the item; a
// failed roll spends it.
func useQuestItem(ctx context.Context, sess *gateway.Session, hub *world.Hub, inv inventory.Store, characterID int64,
	it *refdata.Item, held inventory.Slot, have int, req *UseItemRequest, fail func(string) error) (bool, error) {
	rt := questRT.Load()
	if rt == nil || len(rt.cat.ByUse[it.CodeName]) == 0 {
		return false, nil
	}
	refuse := func(key string) (bool, error) {
		questNotice(sess, key)
		return true, fail("the quest item was not used")
	}
	ql, err := rt.logOf(ctx, characterID)
	if err != nil || hub == nil {
		return refuse(quest.NoticeCannotUse)
	}
	me, in := hub.For(sess).EntityBySession(sess.ID())
	if !in || me.CharacterID != characterID {
		return refuse(quest.NoticeCannotUse)
	}
	if me.Move != nil {
		me.Pos, _ = me.Move.At(time.Now())
	}
	var q *quest.Quest
	var st quest.State
	ql.mu.Lock()
	for _, c := range rt.cat.ByUse[it.CodeName] {
		if ql.log.Achieving(c.ID) {
			q, st = c, ql.log[c.ID].Clone()
			break
		}
	}
	ql.mu.Unlock()
	if q == nil {
		return refuse(quest.NoticeCannotUse)
	}
	var target int64
	if req.Option == UseOptionMonster {
		target = int64(req.Target)
	}
	act, why := rt.planUse(ctx, sess, me, ql, q, st, target)
	if act == nil {
		return refuse(why)
	}
	left := have
	if q.Rule.World == nil || !q.Rule.World.ByItem { // a world's key is kept until the win
		if err := inv.RemoveItem(ctx, characterID, held.Index, 1); err != nil {
			return refuse(quest.NoticeCannotUse)
		}
		left--
	}
	if err := sendUseOK(sess, left, it.ID); err != nil {
		return true, err
	}
	act()
	return true, nil
}

// planUse is what a use of q's item would do now, or the notice it is
// refused with.
func (rt *questRuntime) planUse(ctx context.Context, sess *gateway.Session, me world.Entity, ql *questLog, q *quest.Quest, st quest.State, target int64) (func(), string) {
	r := q.Rule
	id := me.CharacterID
	busy := r.Text(quest.TextBusy)
	if busy == "" {
		busy = quest.NoticeCannotUse
	}
	rt.rules.mu.Lock()
	_, using := rt.rules.uses[id]
	rt.rules.mu.Unlock()
	if using {
		return nil, busy
	}
	made := rt.countItem(ctx, id, r.Give)
	if r.Need > 0 && made >= r.Need {
		if k := r.Text(quest.TextEnough); k != "" && r.Kind == quest.RulePlace {
			return nil, k
		}
		return nil, busy
	}
	room := rt.roomFor(ctx, id, 1)
	full := r.Text(quest.TextFull)
	if full == "" {
		full = "UIIT_MSG_STRGERR_INVENTORY_FULL"
	}
	switch r.Kind {
	case quest.RuleWorld:
		if !r.World.ByItem {
			return rt.trapSoldier(me, r, target)
		}
		if why, no := rt.worldRefusal(ctx, sess, me, q); no {
			return nil, why
		}
		if _, ok := spotAt(me, r, 0); !ok {
			return nil, r.Text(quest.TextFar)
		}
		return func() { rt.openWorld(ctx, sess, me, q) }, ""
	case quest.RulePlace:
		spot, ok := spotAt(me, r, made)
		if !ok {
			return nil, r.Text(quest.TextFar)
		}
		if !room {
			return nil, full
		}
		return func() {
			rt.rules.mu.Lock()
			if rt.rules.uses == nil {
				rt.rules.uses = map[int64]questUse{}
			}
			rt.rules.uses[id] = questUse{quest: q, spot: spot, until: time.Now().Add(time.Duration(spot.Seconds) * time.Second)}
			rt.rules.mu.Unlock()
			sess.Send(&proto.Packet{Opcode: quest.OpUseBar, Data: quest.EncodeUseBar(uint32(q.ID), byte(spot.Seconds))})
		}, ""
	case quest.RuleRoll:
		if r.From != "" && rt.countItem(ctx, id, r.From) < 1 {
			return nil, quest.NoticeCannotUse
		}
		if !room {
			return nil, full
		}
		return func() {
			if rt.intn(100) < r.Chance {
				rt.make(ctx, sess, id, ql, q, quest.MissionChangeItem)
				return
			}
			if r.Junk != "" {
				rt.addItem(ctx, id, r.Junk, 1)
			}
			questNotice(sess, r.Text(quest.TextFail))
		}, ""
	case quest.RuleSummon:
		if _, ok := spotAt(me, r, 0); !ok {
			return nil, r.Text(quest.TextFar)
		}
		if !rt.divideOK(id, q) {
			return nil, busy
		}
		if rt.deps.Monsters == nil || rt.deps.Specs == nil || rt.deps.Specs(r.Targets[0]) == nil {
			return nil, quest.NoticeCannotUse
		}
		return func() { rt.callMonsters(me, q) }, ""
	case quest.RuleTarget, quest.RuleCatch, quest.RuleTrap:
		if r.Kind != quest.RuleTarget && st.Held != 0 {
			return nil, busy
		}
		m, why := rt.targetOf(me, r, target)
		if why != "" {
			return nil, why
		}
		if r.Kind != quest.RuleCatch && !room {
			return nil, full
		}
		if r.Kind == quest.RuleTarget {
			return func() { rt.make(ctx, sess, id, ql, q, quest.MissionChangeItem) }, ""
		}
		return func() { rt.catch(ctx, sess, me, ql, q, m) }, ""
	}
	return nil, quest.NoticeCannotUse
}

// spotAt is the rule's place the player stands in: any of them, or the
// made'th of a rule that goes through them in turn.
func spotAt(me world.Entity, r *quest.Rule, made int) (quest.Spot, bool) {
	region, _, _ := regionLocalOf(me.Zone, me.Pos)
	for i, s := range r.Spots {
		if r.InTurn && i != made {
			continue
		}
		if (region|s.Region)&0x8000 != 0 && region != s.Region {
			continue
		}
		x, z := worldOfRegionLocal(me.Zone, s.Region, s.X, s.Z)
		if math.Hypot(x-me.Pos.X, z-me.Pos.Z) <= s.Radius {
			return s, true
		}
	}
	return quest.Spot{}, false
}

// targetOf is the selected monster, when the rule may take it.
func (rt *questRuntime) targetOf(me world.Entity, r *quest.Rule, target int64) (combat.Monster, string) {
	return targetIn(rt.deps.Monsters, me, r, target)
}

// make turns the rule's From (if any) into its Give and advances the
// quest's mission of type t. The item comes first, and goes again when the
// quest no longer takes it.
func (rt *questRuntime) make(ctx context.Context, sess *gateway.Session, id int64, ql *questLog, q *quest.Quest, t int) bool {
	r := q.Rule
	if r.From != "" && rt.countItem(ctx, id, r.From) < 1 {
		return false
	}
	if !rt.addItem(ctx, id, r.Give, 1) {
		questNotice(sess, r.Text(quest.TextFull))
		return false
	}
	if !rt.stepRule(ctx, sess, id, ql, q, t) {
		rt.takeItem(ctx, id, r.Give, 1)
		return false
	}
	if r.From != "" {
		rt.takeItem(ctx, id, r.From, 1)
	}
	questNotice(sess, r.Text(quest.TextOK))
	return true
}

// ruleGives is what q's rule makes, "" for a quest without one.
func ruleGives(q *quest.Quest) string {
	if q.Rule == nil {
		return ""
	}
	return q.Rule.Give
}

// stepRule advances q's mission of type t and tells the player.
func (rt *questRuntime) stepRule(ctx context.Context, sess *gateway.Session, id int64, ql *questLog, q *quest.Quest, t int) bool {
	ql.mu.Lock()
	pr, ok := quest.StepType(ql.log, q, t)
	ql.mu.Unlock()
	if !ok {
		return false
	}
	st, _ := rt.persist(ctx, id, ql, q.ID)
	rt.sendUpdate(sess, quest.UpdateChange, q, &st)
	rt.deps.Logger.Info("quest: progress", "character_id", id, "quest", q.Code, "mission", pr.Mission, "count", pr.Count,
		"of", quest.Required(q.Missions[pr.Mission]), "item", ruleGives(q), "finished", pr.Finished)
	if pr.Finished {
		rt.refreshMarks(ctx, sess, id, 0)
	}
	return true
}

// change edits q's state while it is under way, saves it and shows it.
func (rt *questRuntime) change(ctx context.Context, sess *gateway.Session, id int64, ql *questLog, q *quest.Quest, f func(s *quest.State)) bool {
	ql.mu.Lock()
	if !ql.log.Achieving(q.ID) {
		ql.mu.Unlock()
		return false
	}
	f(ql.log[q.ID])
	ql.mu.Unlock()
	st, _ := rt.persist(ctx, id, ql, q.ID)
	rt.sendUpdate(sess, quest.UpdateChange, q, &st)
	return true
}

// catch rolls a capture (s:0x89d0e0, 0x8f5f80).
func (rt *questRuntime) catch(ctx context.Context, sess *gateway.Session, me world.Entity, ql *questLog, q *quest.Quest, m combat.Monster) {
	r, id := q.Rule, me.CharacterID
	n, chance := rt.intn(questRandHundred), r.CatchChance(m.Level, me.Level)
	if r.Junk != "" {
		// A spirit: one of two, the wanted one the rarer.
		chance = r.Chance
		if n >= chance && n < 30 {
			if rt.addItem(ctx, id, r.Junk, 1) {
				rt.removeMonster(m.ID)
				questNotice(sess, r.Text(quest.TextEnough))
			}
			return
		}
	}
	if n >= chance {
		questNotice(sess, r.Text(quest.TextFail))
		return
	}
	if !rt.removeMonster(m.ID) {
		questNotice(sess, quest.NoticeNoTarget)
		return
	}
	if r.Kind == quest.RuleTrap && !rt.addItem(ctx, id, r.Give, 1) {
		questNotice(sess, r.Text(quest.TextFull))
		return
	}
	rt.change(ctx, sess, id, ql, q, func(s *quest.State) { s.Held, s.Left = 1, 60*r.Minutes })
	if r.Kind == quest.RuleCatch {
		spawnCaptive(me, r.Pet)
	}
	questNotice(sess, r.Text(quest.TextOK))
	rt.deps.Logger.Info("quest: caught", "character_id", id, "quest", q.Code, "monster", m.CodeName, "roll", n, "under", chance)
}

func (rt *questRuntime) removeMonster(id int64) bool {
	if a := monsterAIRuntime.Load(); a != nil {
		return a.removeNow(id)
	}
	_, ok := rt.deps.Monsters.Remove(id)
	return ok
}

// callMonsters spawns the rule's monsters 20..100 from the player.
func (rt *questRuntime) callMonsters(me world.Entity, q *quest.Quest) {
	for _, code := range q.Rule.Targets {
		spec := rt.deps.Specs(code)
		if spec == nil {
			continue
		}
		a := rand.Float64() * 2 * math.Pi
		near := max(questSummonNear, q.Rule.Radius)
		d := near + rand.Float64()*(questSummonFar-near)
		m := rt.deps.Monsters.SpawnSpecies(me.Zone, spec.Species, me.Pos.X+d*math.Cos(a), me.Pos.Y, me.Pos.Z+d*math.Sin(a),
			spec.MaxHP, spec.Defense, spec.Attack, spec.Gold)
		rt.rules.mu.Lock()
		if rt.rules.called == nil {
			rt.rules.called = map[int64]time.Time{}
		}
		rt.rules.called[m.ID] = time.Now().Add(questSummonLife)
		rt.rules.mu.Unlock()
		BroadcastMonsterSpawned(world.HubOf(rt.deps.Hub, me.CharacterID), rt.deps.Monsters, m.ID)
		rt.deps.Logger.Info("quest: called", "character_id", me.CharacterID, "quest", q.Code, "monster", code, "id", m.ID)
	}
}

// --- a captive ------------------------------------------------------------------

// spawnCaptive sets a quest's captive beside its player: a COS with no
// record and no item.
func spawnCaptive(me world.Entity, code string) {
	row, ok := cosRowByCode(code)
	if !ok {
		return
	}
	rec := cos.Record{OwnerCharID: me.CharacterID, RefCharID: row.ID, HP: row.MaxHP, Level: row.Level, State: cos.StateAlive | cos.StateSummoned}
	spawnCOS(me, rec, row, 0, -1, cosSpawnTypeSummoned, time.Now())
}

func captiveOf(characterID int64) *cosObj {
	for _, o := range cosWorld.owned(characterID) {
		if o.kind == cos.KindCaptive {
			return o
		}
	}
	return nil
}

// questCaptiveDied loses the captive a blow killed.
func questCaptiveDied(ctx context.Context, owner int64) {
	rt := questRT.Load()
	if rt == nil {
		return
	}
	ql, err := rt.logOf(ctx, owner)
	if err != nil {
		return
	}
	for _, h := range rt.clocks(ql) {
		if h.st.Held != 0 && h.q.Rule != nil && h.q.Rule.Kind == quest.RuleCatch {
			e, _ := world.HubOf(rt.deps.Hub, owner).EntityByCharacterID(owner)
			rt.lose(ctx, e.Session, owner, ql, h.q, quest.TextPetDead)
		}
	}
}

// lose lets q's captive go and says why.
func (rt *questRuntime) lose(ctx context.Context, sess *gateway.Session, id int64, ql *questLog, q *quest.Quest, why string) {
	if !rt.change(ctx, sess, id, ql, q, func(s *quest.State) { s.Held, s.Left = 0, 0 }) {
		return
	}
	rt.dropRule(ctx, id)
	if q.Rule.Kind == quest.RuleTrap {
		rt.takeItem(ctx, id, q.Rule.Give, -1)
	}
	questNotice(sess, q.Rule.Text(why))
	rt.deps.Logger.Info("quest: captive lost", "character_id", id, "quest", q.Code, "why", why)
}

// dropRule ends what a quest's behaviour holds in the world for the
// character: its captive and a use under way.
func (rt *questRuntime) dropRule(ctx context.Context, id int64) {
	rt.rules.mu.Lock()
	delete(rt.rules.uses, id)
	delete(rt.rules.missing, id)
	rt.rules.mu.Unlock()
	if o := captiveOf(id); o != nil {
		releaseCOS(ctx, o, releaseDelete)
	}
}

// --- the clocks -----------------------------------------------------------------

type questClock struct {
	q  *quest.Quest
	st quest.State
}

// clocks lists the quests under way that hold a captive or have time left.
func (rt *questRuntime) clocks(ql *questLog) []questClock {
	ql.mu.Lock()
	defer ql.mu.Unlock()
	var out []questClock
	for id, s := range ql.log {
		if q := rt.cat.ByID[id]; q != nil && (s.Status == quest.StatusAchieving && (s.Left > 0 || s.Held != 0) || spoiling(q, s)) {
			out = append(out, questClock{q, s.Clone()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].q.ID < out[j].q.ID })
	return out
}

// spoiling reports a finished RuleSpoil quest whose clock runs.
func spoiling(q *quest.Quest, s *quest.State) bool {
	return q.Rule != nil && q.Rule.Kind == quest.RuleSpoil && s.Status == quest.StatusAchievedButNotPaid && s.Left > 0
}

// RunQuestRules runs the quests' clocks, a second a step, until ctx ends.
func RunQuestRules(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if rt := questRT.Load(); rt != nil {
				rt.tickRules(ctx, now)
			}
		}
	}
}

// stopUse calls off the use of a quest's item (0x70DB, the bar's cancel). The
// item is spent (OPEN: whether the original gives it back).
func (rt *questRuntime) stopUse(id, questID int64) {
	rt.rules.mu.Lock()
	defer rt.rules.mu.Unlock()
	if u, ok := rt.rules.uses[id]; ok && u.quest.ID == questID {
		delete(rt.rules.uses, id)
	}
}

func (rt *questRuntime) tickRules(ctx context.Context, now time.Time) {
	rt.mu.Lock()
	logs := make(map[int64]*questLog, len(rt.logs))
	for id, l := range rt.logs {
		logs[id] = l
	}
	rt.mu.Unlock()
	rt.rules.mu.Lock()
	done := map[int64]questUse{}
	for id, u := range rt.rules.uses {
		if !now.Before(u.until) {
			done[id] = u
			delete(rt.rules.uses, id)
		}
	}
	var leaving []int64
	for id, at := range rt.rules.called {
		if !now.Before(at) {
			leaving = append(leaving, id)
			delete(rt.rules.called, id)
		}
	}
	rt.rules.mu.Unlock()
	rt.tickWorlds(ctx, now)
	for _, id := range leaving {
		rt.removeMonster(id)
	}
	for id, ql := range logs {
		e, in := world.HubOf(rt.deps.Hub, id).EntityByCharacterID(id)
		if !in {
			continue // a clock runs only in the world
		}
		if u, ok := done[id]; ok {
			if rt.intn(questRandHundred) < u.spot.Chance {
				rt.make(ctx, e.Session, id, ql, u.quest, quest.MissionChangeItem)
			} else {
				questNotice(e.Session, u.quest.Rule.Text(quest.TextFail))
			}
		}
		for _, c := range rt.clocks(ql) {
			rt.tickClock(ctx, e, ql, c)
		}
		rt.tickMarks(ctx, e)
	}
}

// tickClock is one second of one quest.
func (rt *questRuntime) tickClock(ctx context.Context, e world.Entity, ql *questLog, c questClock) {
	q, id := c.q, e.CharacterID
	if q.Rule != nil && q.Rule.Kind == quest.RuleWorld {
		rt.tickWorldClock(ctx, e, ql, q)
		return
	}
	held := c.st.Held != 0 && q.Rule != nil && (q.Rule.Kind == quest.RuleCatch || q.Rule.Kind == quest.RuleTrap)
	if held && e.Life == world.LifeDead {
		rt.lose(ctx, e.Session, id, ql, q, quest.TextDead)
		return
	}
	if held && q.Rule.Kind == quest.RuleCatch {
		rt.keepCaptive(e, q)
	}
	if c.st.Left <= 0 {
		return
	}
	left := 0
	ql.mu.Lock()
	if s := ql.log[q.ID]; s != nil && (s.Status == quest.StatusAchieving && s.Left > 0 || spoiling(q, s)) {
		s.Left--
		left = s.Left
	} else {
		ql.mu.Unlock()
		return
	}
	ql.mu.Unlock()
	switch {
	case left == 0 && q.Rule != nil && q.Rule.Kind == quest.RuleSpoil:
		rt.spoiled(ctx, e, ql, q)
	case left == 0 && held:
		rt.lose(ctx, e.Session, id, ql, q, quest.TextOver)
	case left == 0 && q.Rule != nil && q.Rule.Kind == quest.RuleWait:
		if rt.stepRule(ctx, e.Session, id, ql, q, quest.MissionTimeCheck) {
			questNotice(e.Session, q.Rule.Text(quest.TextOver))
		}
	case left == 0:
		rt.timeOut(ctx, e, ql, q)
	default:
		if held && left == 600 {
			questNotice(e.Session, q.Rule.Text(quest.TextTen))
		}
		if held && left == 300 {
			questNotice(e.Session, q.Rule.Text(quest.TextFive))
		}
		if left%60 == 0 {
			st, _ := rt.persist(ctx, id, ql, q.ID)
			rt.sendUpdate(e.Session, quest.UpdateChange, q, &st)
		}
	}
}

// keepCaptive sets the captive beside its player again after an arrival (a
// COS leaves the world with its owner, and this one has no record).
func (rt *questRuntime) keepCaptive(e world.Entity, q *quest.Quest) {
	rt.rules.mu.Lock()
	if rt.rules.missing == nil {
		rt.rules.missing = map[int64]int{}
	}
	if captiveOf(e.CharacterID) != nil {
		delete(rt.rules.missing, e.CharacterID)
		rt.rules.mu.Unlock()
		return
	}
	rt.rules.missing[e.CharacterID]++
	due := rt.rules.missing[e.CharacterID] >= captiveMissing
	rt.rules.mu.Unlock()
	if due {
		spawnCaptive(e, q.Rule.Pet)
	}
}

// timeOut gives up a quest whose time limit ran out (s:0x9219a0).
func (rt *questRuntime) timeOut(ctx context.Context, e world.Entity, ql *questLog, q *quest.Quest) {
	id := e.CharacterID
	ql.mu.Lock()
	take := quest.Abandon(ql.log, q)
	ql.mu.Unlock()
	rt.dropRule(ctx, id)
	for _, it := range take {
		rt.takeItem(ctx, id, it.Code, -1)
	}
	_, _ = rt.persist(ctx, id, ql, q.ID)
	key := ""
	for _, npc := range q.StartNPCs {
		if key == "" {
			key = q.MenuText(npc, "BASIC_MENUSTRING_TIME_LIMIT_AUTO_ABORT")
		}
	}
	questNotice(e.Session, key)
	rt.sendUpdate(e.Session, quest.UpdateRemove, q, nil)
	rt.refreshMarks(ctx, e.Session, id, e.Level)
	rt.deps.Logger.Info("quest: out of time", "character_id", id, "quest", q.Code)
}

// tickMarks works the NPC marks out again when a job suit went on or off or
// the day turned: both open and close quests.
func (rt *questRuntime) tickMarks(ctx context.Context, e world.Entity) {
	sig := jobStateNow(ctx, e.CharacterID)
	if questDay() {
		sig |= 0x80
	}
	rt.rules.mu.Lock()
	if rt.rules.job == nil {
		rt.rules.job = map[int64]byte{}
	}
	was, had := rt.rules.job[e.CharacterID]
	rt.rules.job[e.CharacterID] = sig
	rt.rules.mu.Unlock()
	if had && was != sig {
		rt.refreshMarks(ctx, e.Session, e.CharacterID, e.Level)
	}
}

// --- kills ------------------------------------------------------------------------

// convertKill turns one item over for a kill of a RuleConvert quest's
// monster (s:0x8c0860).
func (rt *questRuntime) convertKill(ctx context.Context, sess *gateway.Session, id int64, monster combat.Monster) {
	rt.killRules(ctx, sess, id, monster, quest.RuleConvert, quest.MissionChangeItem)
}

func (rt *questRuntime) killRules(ctx context.Context, sess *gateway.Session, id int64, monster combat.Monster, kind string, mission int) {
	ql, err := rt.logOf(ctx, id)
	if err != nil {
		return
	}
	var due []*quest.Quest
	ql.mu.Lock()
	for qid := range ql.log {
		q := rt.cat.ByID[qid]
		if q == nil || q.Rule == nil || q.Rule.Kind != kind || !ql.log.Achieving(qid) {
			continue
		}
		targets := q.Rule.Targets
		for _, m := range q.Missions {
			if kind == quest.RuleConvert && m.Type == quest.MissionKillMonster {
				targets = append(targets[:len(targets):len(targets)], m.Targets...)
			}
		}
		for _, t := range targets {
			if strings.EqualFold(t, monster.CodeName) {
				due = append(due, q)
				break
			}
		}
	}
	ql.mu.Unlock()
	for _, q := range due {
		rt.make(ctx, sess, id, ql, q, mission)
	}
}

// uniqueKill is the Pharaoh's Tomb quests' unique death: everyone in its
// zone who carries the seal.
func (rt *questRuntime) uniqueKill(ctx context.Context, sess *gateway.Session, monster combat.Monster) {
	if monster.Rarity != RarityUnique {
		return
	}
	hub := sessionHub(sess)
	if hub == nil {
		return
	}
	for _, e := range hub.EntitiesInZone(monster.Zone) {
		rt.killRules(ctx, e.Session, e.CharacterID, monster, quest.RuleUnique, quest.MissionGatherFromMonster)
	}
}

// questOnPlayerKill counts a job kill for the killer's quests (s:0x91c130):
// the victim's job state, its level and the region it fell in.
func questOnPlayerKill(ctx context.Context, killer, victim world.Entity, victimJob byte) {
	rt := questRT.Load()
	if rt == nil {
		return
	}
	ql, err := rt.logOf(ctx, killer.CharacterID)
	if err != nil {
		return
	}
	region, _, _ := regionLocalOf(victim.Zone, victim.Pos)
	var due []*quest.Quest
	ql.mu.Lock()
	for id := range ql.log {
		q := rt.cat.ByID[id]
		if q == nil || !ql.log.Achieving(id) {
			continue
		}
		for _, m := range q.Missions {
			if m.Type == quest.MissionKillPlayer && m.Kill.Counts(region, victim.Level, int(victimJob)) {
				due = append(due, q)
				break
			}
		}
	}
	ql.mu.Unlock()
	for _, q := range due {
		ql.mu.Lock()
		pr, ok := quest.StepType(ql.log, q, quest.MissionKillPlayer)
		ql.mu.Unlock()
		if !ok {
			continue
		}
		st, _ := rt.persist(ctx, killer.CharacterID, ql, q.ID)
		rt.sendUpdate(killer.Session, quest.UpdateChange, q, &st)
		rt.deps.Logger.Info("quest: progress", "character_id", killer.CharacterID, "quest", q.Code, "mission", pr.Mission, "count", pr.Count,
			"of", quest.Required(q.Missions[pr.Mission]), "victim", victim.CharacterID, "finished", pr.Finished)
		if pr.Finished {
			rt.refreshMarks(ctx, killer.Session, killer.CharacterID, killer.Level)
		}
	}
}

// --- at the NPC -------------------------------------------------------------------

// ruleAtNPC settles a rule's business at t's NPC: a captive brought in, or
// more of its item. True when it showed a page.
func (rt *questRuntime) ruleAtNPC(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, q *quest.Quest) bool {
	r, id := q.Rule, e.CharacterID
	if r == nil {
		return false
	}
	st := ql.snapshot(q.ID)
	if st.Status != quest.StatusAchieving {
		return false
	}
	if rt.oldAtNPC(ctx, sess, e, t, q, st) {
		return true
	}
	if rt.worldPage(ctx, sess, e, t, q, st) {
		return true
	}
	if (r.Kind == quest.RuleCatch || r.Kind == quest.RuleTrap) && t.npc == q.CompleteNPC() {
		brought := st.Held != 0 && captiveOf(id) != nil
		if r.Kind == quest.RuleTrap {
			brought = rt.countItem(ctx, id, r.Give) > 0
		}
		if brought {
			rt.change(ctx, nil, id, ql, q, func(s *quest.State) { s.Held, s.Left = 0, 0 })
			if rt.stepRule(ctx, sess, id, ql, q, quest.MissionCatchMonster) {
				rt.dropRule(ctx, id)
				if r.Kind == quest.RuleTrap {
					rt.takeItem(ctx, id, r.Give, -1)
				}
			}
			return false // done: the reward window follows
		}
	}
	page := func(key string) bool {
		t.pending, t.stage = q.ID, talkDone
		okPage(sess, r.Text(key))
		return true
	}
	if r.Supply == 0 || r.Text(quest.TextUsedUp) == "" || st.Held != 0 ||
		r.SupplyNPC == "" && t.npc != q.CompleteNPC() || r.SupplyNPC != "" && t.npc != r.SupplyNPC {
		return false
	}
	switch {
	case rt.countItem(ctx, id, r.Use) > 0:
		if r.SupplyNPC == "" {
			return false
		}
		return page(quest.TextHas)
	case r.Kind == quest.RuleSummon && rt.countItem(ctx, id, r.Give) > 0:
		return false
	case r.Daily && st.Supplied == questToday():
		return page(quest.TextNoMore)
	}
	t.pending, t.stage = q.ID, talkRefill
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, r.Text(quest.TextUsedUp), []string{r.Text(quest.TextReceive)})})
	return true
}

func questToday() int64 { return time.Now().Unix() / 86400 }

// offerRule shows the offer of a quest that is a conversation.
func (rt *questRuntime) offerRule(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, q *quest.Quest) bool {
	if q.Rule == nil {
		return false
	}
	switch q.Rule.Kind {
	case quest.RuleTalk:
		t.pending, t.stage, t.page = q.ID, talkPages, 0
		talkPageAt(sess, q, 0)
		return true
	case quest.RuleDrinks:
		t.pending, t.stage = q.ID, talkDrinks
		t.game = drinksGame{target: 10 * (15 + rt.intn(6))}
		rt.drinksPage(ctx, sess, e.CharacterID, t, "01", "02")
		return true
	}
	return false
}

func talkPageAt(sess *gateway.Session, q *quest.Quest, i int) {
	text, line, _ := strings.Cut(q.Rule.Pages[i], "|")
	lines := []string{line}
	if line == "?" {
		lines = []string{quest.LineAccept, quest.LineDeny}
	}
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, text, lines)})
}

// answerRule is the answer to a page of this file's.
func (rt *questRuntime) answerRule(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, resp int) {
	q := rt.cat.ByID[t.pending]
	if q == nil || q.Rule == nil {
		return
	}
	r, id := q.Rule, e.CharacterID
	switch t.stage {
	case talkRefill:
		if resp != quest.RespListBase {
			return
		}
		t.stage = talkDone
		if !rt.roomFor(ctx, id, 1) {
			okPage(sess, r.Text(quest.TextNoRoom))
			return
		}
		if rt.countItem(ctx, id, r.Use) > 0 || !rt.change(ctx, nil, id, ql, q, func(s *quest.State) { s.Supplied = questToday() }) {
			return
		}
		rt.addItem(ctx, id, r.Use, r.Supply)
		okPage(sess, r.Text(quest.TextGiven))
	case talkPages:
		_, line, _ := strings.Cut(r.Pages[t.page], "|")
		if line == "?" && resp == quest.RespDeny {
			t.stage = talkDone
			okPage(sess, r.Text(quest.TextDeny))
			return
		}
		if resp != quest.RespListBase {
			return
		}
		if r.Kind == quest.RuleWorld {
			t.page++
			rt.atNPC(ctx, sess, e, t, ql, q)
			return
		}
		if line == "?" && !rt.roomFor(ctx, id, len(q.Reward.Items)) {
			t.stage = talkDone
			okPage(sess, r.Text(quest.TextFull))
			return
		}
		if t.page++; t.page < len(r.Pages) {
			talkPageAt(sess, q, t.page)
			return
		}
		t.stage = talkDone
		if rt.payTalk(ctx, sess, e, t, ql, q, true) {
			t.notice = r.Text(quest.TextOK)
		}
		rt.terminate(ctx, sess, e, t)
	case talkWorld:
		rt.answerWorld(ctx, sess, e, t, q, resp)
	case talkDrinks:
		rt.answerDrinks(ctx, sess, e, t, q, resp)
	case talkBook:
		rt.answerBook(ctx, sess, e, t, ql, q, resp)
	}
}

// payTalk completes a conversation's quest: started, done and paid at once,
// against the catalogue's gates and the store as a taken reward is. items
// is whether its reward items are given (the innkeeper's book is a trade).
func (rt *questRuntime) payTalk(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, q *quest.Quest, items bool) bool {
	id := e.CharacterID
	p := playerOf(ctx, rt.deps.Chars, id, e.Level)
	ql.wmu.Lock()
	ql.mu.Lock()
	if rt.cat.CanStart(p, ql.log, q, t.npc) != quest.OK {
		ql.mu.Unlock()
		ql.wmu.Unlock()
		return false
	}
	prev := ql.log[q.ID]
	s, _ := quest.Start(ql.log, q)
	s.Status = quest.StatusAchievedButNotPaid
	view := s.Clone()
	quest.Claim(ql.log, q, "")
	ql.mu.Unlock()
	if _, err := rt.persistLocked(ctx, id, ql, q.ID); err != nil {
		ql.mu.Lock()
		if prev == nil {
			delete(ql.log, q.ID)
		} else {
			ql.log[q.ID] = prev
		}
		ql.mu.Unlock()
		ql.wmu.Unlock()
		return false
	}
	ql.wmu.Unlock()
	rt.sendUpdate(sess, quest.UpdateAdd, q, &view)
	var give []quest.RewardItem
	if items {
		give = q.Reward.Items
	}
	rt.pay(ctx, sess, e, q, give)
	rt.sendUpdate(sess, quest.UpdateDropped, q, nil)
	return true
}

// payTitle gives the title of a quest's reward (LuaSetHwanLevel), never a
// lower one than the character has.
func (rt *questRuntime) payTitle(ctx context.Context, id int64, level uint8) {
	st, ok := rt.deps.Chars.(character.TitleStore)
	if !ok {
		return
	}
	if cur, _, err := st.Title(ctx, id); err != nil || cur >= level {
		return
	}
	if err := st.SetTitle(ctx, id, level, ""); err != nil {
		rt.deps.Logger.Warn("quest: giving the title failed", "character_id", id, "err", err)
		return
	}
	noteTitle(id, level, "")
	sendAboutOwner(equipObservers(world.HubOf(rt.deps.Hub, id), id), id, OpHwanLevel, encodeHwanLevel(id, level))
}

// --- the innkeeper's game (QNO_CH_BIGMAN_1, s:0x893c20) -----------------------------

// The guard of the gambling house drinks what he is handed; when the
// strength of it all is exactly what he can take (150 to 200, rolled each
// time) he talks about the account book, past it he is lost. OURS: a game
// that failed gives its drinks back -- the original keeps them, and a
// player out of drinks could never finish the line.
type drinksGame struct {
	target, total int
	given         []int
	lines         []int // the drink of each line shown, -1 for the question
}

type drink struct {
	item     string
	strength int
}

var drinks = []drink{
	{"ITEM_QNO_CH_EUROPE_3_04", 10}, {"ITEM_QNO_CH_EUROPE_3_05", 20}, {"ITEM_QNO_CH_EUROPE_3_06", 30},
	{"ITEM_QNO_CH_POTION_5_04", 40}, {"ITEM_QNO_CH_POTION_5_05", 50}, {"ITEM_QNO_CH_POTION_5_06", 60},
}

const bigmanText = "SN_TALK_QNO_CH_BIGMAN_1_"

func bigman(n int) string { return bigmanText + string([]byte{'0' + byte(n/10), '0' + byte(n%10)}) }

// drinksPage shows a page with the drinks held, first naming the first
// drink's line.
func (rt *questRuntime) drinksPage(ctx context.Context, sess *gateway.Session, id int64, t *questTalk, page, first string) {
	base := int(first[0]-'0')*10 + int(first[1]-'0')
	t.game.lines = nil
	var lines []string
	for i, d := range drinks {
		if rt.countItem(ctx, id, d.item) > 0 {
			t.game.lines = append(t.game.lines, i)
			lines = append(lines, bigman(base+i))
		}
	}
	t.game.lines = append(t.game.lines, -1)
	lines = append(lines, bigman(15))
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, bigmanText+page, lines)})
}

func (rt *questRuntime) answerDrinks(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, q *quest.Quest, resp int) {
	g, id := &t.game, e.CharacterID
	i := resp - quest.RespListBase
	if i < 0 || i >= len(g.lines) {
		return
	}
	failed := func(page int) {
		for _, d := range g.given {
			rt.addItem(ctx, id, drinks[d].item, 1)
		}
		g.given = nil
		t.stage, t.notice = talkDone, bigman(34)
		okPage(sess, bigman(page))
	}
	if g.lines[i] < 0 {
		if g.total != g.target {
			failed(16)
			return
		}
		t.stage = talkBook
		text, lines := 28, []string{bigman(29), bigman(31)}
		if rt.countItem(ctx, id, q.Rule.From) > 0 {
			text, lines = 25, []string{bigman(26), bigman(27)}
		}
		sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, bigman(text), lines)})
		return
	}
	d := g.lines[i]
	if rt.countItem(ctx, id, drinks[d].item) < 1 {
		return
	}
	rt.takeItem(ctx, id, drinks[d].item, 1)
	g.given = append(g.given, d)
	g.total += drinks[d].strength
	switch {
	case g.total > g.target:
		failed(32)
	case g.total == g.target:
		rt.drinksPage(ctx, sess, id, t, "17", "18")
	case len(g.given) == 1:
		rt.drinksPage(ctx, sess, id, t, "08", "09")
	default:
		rt.drinksPage(ctx, sess, id, t, bigman(36 + d)[len(bigmanText):], "09")
	}
}

// answerBook is the bargain: the flute for the book, or 50,000 gold.
func (rt *questRuntime) answerBook(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, q *quest.Quest, resp int) {
	id, r := e.CharacterID, q.Rule
	t.stage = talkDone
	giveBack := func() {
		for _, d := range t.game.given {
			rt.addItem(ctx, id, drinks[d].item, 1)
		}
		t.game.given = nil
	}
	if resp != quest.RespListBase {
		giveBack()
		t.notice = bigman(34)
		rt.terminate(ctx, sess, e, t)
		return
	}
	flute := rt.countItem(ctx, id, r.From) > 0
	if !flute && !rt.roomFor(ctx, id, 1) {
		giveBack()
		okPage(sess, bigman(35))
		return
	}
	if flute {
		rt.takeItem(ctx, id, r.From, 1)
	} else {
		if err := rt.deps.Chars.DeductGold(ctx, id, int64(r.Need)); err != nil {
			giveBack()
			okPage(sess, bigman(30))
			return
		}
		tellGold(ctx, rt.deps.Chars, rt.deps.Hub, id, true)
	}
	if !rt.payTalk(ctx, sess, e, t, ql, q, true) {
		if flute {
			rt.addItem(ctx, id, r.From, 1)
		} else if err := rt.deps.Chars.AddGold(ctx, id, int64(r.Need)); err == nil {
			tellGold(ctx, rt.deps.Chars, rt.deps.Hub, id, true)
		}
		giveBack()
		return
	}
	for _, d := range drinks {
		rt.takeItem(ctx, id, d.item, -1)
	}
	if open := rt.cat.ByCode[q.UnderWay[0]]; open != nil && open.Rule != nil {
		rt.stepRule(ctx, sess, id, ql, open, quest.MissionDifferentQuest)
	}
	t.notice = bigman(33)
	okPage(sess, bigman(42))
}
