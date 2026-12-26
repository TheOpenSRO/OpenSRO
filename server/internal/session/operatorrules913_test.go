package session

// Round 913: the operator's blocked skills, items and job kinds and the job
// limits (operatorrules.go). Each refusal over a real socket with its answer
// and its rule_refused event; the job limits per address and per device (a
// GM exempt: neither refused nor counted), a suit already worn kept when
// the limit is lowered, and the test again when the 10-second change ends.
// NEGATIVE: before round 913 every one of these actions goes through.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// catalog913 is settings.Catalog over a few rows, synthetic or the tests'
// own fixtures'.
type catalog913 struct {
	skills, items []settings.Ref
}

func find913(rows []settings.Ref, e string) (settings.Ref, bool) {
	for _, r := range rows {
		if e == r.Code || e == strconv.FormatInt(r.ID, 10) {
			return r, true
		}
	}
	return settings.Ref{}, false
}

func (c catalog913) Skill(e string) (settings.Ref, bool) { return find913(c.skills, e) }
func (c catalog913) Item(e string) (settings.Ref, bool)  { return find913(c.items, e) }

func withCatalog913(t *testing.T, c catalog913) {
	t.Helper()
	settings.SetCatalog(c)
	t.Cleanup(func() { settings.SetCatalog(nil) })
}

// noLoginOnline913 takes the login's table away for one test (the address
// and device then come from the session itself).
func noLoginOnline913(t *testing.T) {
	t.Helper()
	old := loginOnline.Load()
	loginOnline.Store(nil)
	t.Cleanup(func() { loginOnline.Store(old) })
}

// feed913 makes every feed event a rate window after the last, so the rate
// limit holds none of a test's back, and returns the feed's place.
func feed913(t *testing.T) uint64 {
	t.Helper()
	var n atomic.Int64
	base := time.Now()
	events.Default.SetClock(func() time.Time { return base.Add(time.Duration(n.Add(1)) * 2 * events.RateWindow) })
	t.Cleanup(func() { events.Default.SetClock(time.Now) })
	return feedPlace908()
}

// ruleEvents913 are the feed's rule_refused events of code after place.
func ruleEvents913(place uint64, code string) []events.Event {
	p, _ := events.Default.Read(place, "", 10000)
	var out []events.Event
	for _, e := range p.Events {
		if e.Kind == events.KindRuleRefused && e.Code == code {
			out = append(out, e)
		}
	}
	return out
}

func oneEvent913(t *testing.T, place uint64, code string) events.Event {
	t.Helper()
	evs := ruleEvents913(place, code)
	if len(evs) != 1 {
		t.Fatalf("%s events: %+v", code, evs)
	}
	return evs[0]
}

// The skill's use: a blocked group refuses every level, with the one reply
// the client's queue waits for and nothing done; lifted live, the cast goes
// through again.
func TestOperator913SkillUse(t *testing.T) {
	w := startAmmo838World(t)
	noLoginOnline913(t)
	withCatalog913(t, catalog913{skills: []settings.Ref{
		{ID: ammo838Plain, Code: "SKILL_CH_SWORD_TEST", Group: 77},
		{ID: 951004, Code: "SKILL_CH_SWORD_TEST_02", Group: 77}, // another level of the same skill
		{ID: ammo838Single, Code: "SKILL_CH_BOW_TEST_SINGLE", Group: ammo838Single},
	}})
	place := feed913(t)
	withSettings(t, func(s *settings.Settings) { s.BlockedSkills = settings.RefList("skill_ch_sword_test_02") })
	m := w.monsters.Spawn(w.me.Zone, "Dummy", w.me.Pos.X+10, w.me.Pos.Y, w.me.Pos.Z, 100000, 0, 0, 0)
	req := &UseSkillRequest{CharacterName: "Aria", SkillID: ammo838Plain, TargetMonsterID: m.ID}
	w.send(t, OpUseSkill, req.Encode())
	got := w.next(t, OpAttackResult).Data
	if want := echoed(req, &AttackResult{Error: BlockedSkillKey}).Encode(); !bytes.Equal(got, want) {
		t.Fatalf("the refusal % x, want % x", got, want)
	}
	if mon, _ := w.monsters.Get(m.ID); mon.HP != 100000 {
		t.Fatalf("a refused cast hit: HP %d", mon.HP)
	}
	e := oneEvent913(t, place, RuleCodeBlockedSkill)
	if e.Action != RuleActionSkillUse || e.Character != "Aria" || e.Account != "alice" || e.Subject != "SKILL_CH_SWORD_TEST" ||
		e.SubjectID != ammo838Plain || e.MessageKey != BlockedSkillKey || e.IP != "127.0.0.1" {
		t.Fatalf("the event %+v", e)
	}
	// Another skill is not blocked.
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: ammo838Single, TargetMonsterID: m.ID}).Encode())
	if ar, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || ar.Error == BlockedSkillKey {
		t.Fatalf("an unblocked skill: %+v %v", ar, err)
	}
	// Lifted through the registry: the next cast is the engine's.
	if _, err := settings.Update(func(s *settings.Settings) { s.BlockedSkills = settings.List{} }); err != nil {
		t.Fatal(err)
	}
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: ammo838Plain, TargetMonsterID: m.ID}).Encode())
	if ar, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || ar.Error == BlockedSkillKey {
		t.Fatalf("after the lift: %+v %v", ar, err)
	}
}

// smashRef913 is smashA1Ref with the skill's second level.
type smashRef913 struct{ smashA1Ref }

// The learn: one reply for each request (the client's _pending_learns), the
// OURS line, nothing spent; lifted, the engine's own gate answers again.
func TestOperator913Learn(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	acct, _ := accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, acct.ID, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	skills := skill.NewMemStore()
	skills.AddSkillPoints(ctx, c.ID, 9)
	withCatalog913(t, catalog913{skills: []settings.Ref{
		{ID: smashA1ID, Code: "SKILL_CH_SWORD_SMASH_A_01", Group: 174},
		{ID: 4, Code: "SKILL_CH_SWORD_SMASH_A_02", Group: 174},
	}})
	place := feed913(t)
	withSettings(t, func(s *settings.Settings) { s.BlockedSkills = settings.RefList("4") })

	handle := gateway.Chain(LoginHandler(accounts), LearnSkillHandler(chars, skills, smashRef913{}))
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer conn.Close()
	cl := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	cl.send(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	cl.next(OpLoginResult)
	for i := 0; i < 2; i++ {
		cl.send(OpLearnSkill, (&LearnSkillRequest{CharacterName: "Aria", SkillID: smashA1ID}).Encode())
		line := cl.next(OpServiceLine).Data
		if n := int(binary.LittleEndian.Uint16(line)); string(line[2:2+n]) != BlockedLearnLine {
			t.Fatalf("the line %q", line)
		}
		got := cl.next(OpLearnSkillResult).Data
		if want := (&LearnSkillResult{Reason: BlockedLearnLine}).Encode(); !bytes.Equal(got, want) {
			t.Fatalf("learn %d: % x, want % x", i, got, want)
		}
	}
	if sp, _ := skills.SkillPoints(ctx, c.ID); sp != 9 {
		t.Fatalf("points %d after refused learns", sp)
	}
	if known, _ := skills.Knows(ctx, c.ID, smashA1ID); known {
		t.Fatal("a refused learn was recorded")
	}
	evs := ruleEvents913(place, RuleCodeBlockedSkill)
	if len(evs) != 2 {
		t.Fatalf("events %+v", evs)
	}
	if e := evs[0]; e.Action != RuleActionSkillLearn || e.Subject != "SKILL_CH_SWORD_SMASH_A_01" || e.SubjectID != smashA1ID ||
		e.Message != BlockedLearnLine || e.MessageKey != "" {
		t.Fatalf("the event %+v", e)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.BlockedSkills = settings.List{} }); err != nil {
		t.Fatal(err)
	}
	cl.send(OpLearnSkill, (&LearnSkillRequest{CharacterName: "Aria", SkillID: smashA1ID}).Encode())
	if lr, _ := DecodeLearnSkillResult(cl.next(OpLearnSkillResult).Data); lr.OK || lr.Reason != "mastery level too low" {
		t.Fatalf("after the lift: %+v", lr)
	}
}

// The item's use: 0x183e and its key, nothing spent.
func TestOperator913ItemUse(t *testing.T) {
	h := newPillHarness(t, curePillRows())
	withCatalog913(t, catalog913{items: []settings.Ref{
		{ID: pillUniversal, Code: "ITEM_ETC_CURE_ALL_01"}, {ID: pillPet, Code: "ITEM_COS_P_CURE_ALL_01"},
	}})
	place := feed913(t)
	withSettings(t, func(s *settings.Settings) { s.BlockedItems = settings.RefList("item_etc_cure_all_01") })
	slot, _ := h.qty(pillUniversal)
	got := h.send(OpUseItem, (&UseItemRequest{CharacterName: "Aria", InventorySlot: int32(slot)}).Encode())
	if want := (&UseItemResult{Error: BlockedItemKey, Code: BlockedItemCode}).Encode(); got.Opcode != OpUseItemResult || !bytes.Equal(got.Data, want) {
		t.Fatalf("the refusal %#04x % x, want % x", got.Opcode, got.Data, want)
	}
	if r, _ := DecodeUseItemResult(got.Data); r.Code != 0x183e || r.Error != "UIIT_MSG_STRGERR_CANNOT_BE_USED" {
		t.Fatalf("decoded %+v", r)
	}
	if _, n := h.qty(pillUniversal); n != 5 {
		t.Fatalf("a refused use spent one: %d left", n)
	}
	e := oneEvent913(t, place, RuleCodeBlockedItem)
	if e.Action != RuleActionItemUse || e.Subject != "ITEM_ETC_CURE_ALL_01" || e.SubjectID != pillUniversal || e.MessageKey != BlockedItemKey {
		t.Fatalf("the event %+v", e)
	}
	// Another item is not blocked.
	if r := h.use(pillPurification); r.Error == BlockedItemKey {
		t.Fatalf("an unblocked item refused: %+v", r)
	}
}

// The job's join: 0x4817 for a blocked kind, before the fee; another kind
// still joins.
func TestOperator913JobJoin(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	chars := character.NewMemStore()
	accounts.Add("Tara", "pw")
	c0, err := chars.Create(ctx, 1, "Tara")
	if err != nil {
		t.Fatal(err)
	}
	cid := c0.ID
	hub := world.NewHub()
	st := jobs.NewMemStore()
	SetJobDeps(JobDeps{Store: st, Chars: chars, Hub: hub})
	t.Cleanup(func() {
		jobRT.Store(nil)
		jobRecs.Range(func(k, _ any) bool { jobRecs.Delete(k); return true })
	})
	trader := npcAt(5, 100, 0, npcspawn.FromNest)
	trader.Code = "NPC_CH_DOCTOR"
	trader.Flags, trader.Interact = npcspawn.FlagInteractions, []byte{1, 2, 0x14}
	hunter := npcAt(6, 120, 0, npcspawn.FromNest)
	hunter.Code = "NPC_CH_GENARAL_SW"
	hunter.Flags, hunter.Interact = npcspawn.FlagInteractions, []byte{2, 0x16}
	installNPCsForTest(t, trader, hunter)
	t.Cleanup(func() { ForgetNPCInteraction(1) })
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, hub), NPCTalkHandler(hub, trade.NewHub()), JobGuildHandler(hub))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	serveForTest(t, sctx, srv)
	conn := dialTestServer(t, srv.Addr)
	t.Cleanup(func() { conn.Close() })
	c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	c.send(OpLogin, (&LoginRequest{Username: "Tara", Password: "pw"}).Encode())
	c.next(OpLoginResult)
	c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Tara"}).Encode())
	c.next(OpEnterWorldResult)
	e, ok := hub.FindByName("Tara")
	if !ok {
		t.Fatal("Tara not in the world")
	}
	if e.Zone != "jangan" {
		t.Skipf("the test NPCs stand in the jangan frame; the world put Tara in %q", e.Zone)
	}
	hub.Relocate(e.Session, world.Position{X: 110, Z: 0}, world.MoveRelocate, 0)
	if err := chars.SetLeveling(ctx, cid, 30, 0, 0, 20, 20); err != nil {
		t.Fatal(err)
	}
	_ = chars.AddGold(ctx, cid, 60000)
	before, _ := chars.GetByID(ctx, cid)

	place := feed913(t)
	withSettings(t, func(s *settings.Settings) { s.BlockedJobs = settings.JobList("trader", "thief") })
	c.send(npctalk.OpSelect, npctalk.EncodeEntity(trader.UID))
	c.next(npctalk.OpSelectResult)
	c.send(jobs.OpJoin, jobReq(trader.UID, 1))
	if got := c.next(jobs.OpJoinResult).Data; !bytes.Equal(got, []byte{2, 0x17, 0x48}) || !bytes.Equal(got, jobs.Fail(jobs.ErrRequestBlocked)) {
		t.Fatalf("a blocked kind's join: % x", got)
	}
	if ch, _ := chars.GetByID(ctx, cid); ch.Gold != before.Gold {
		t.Fatalf("the fee was taken: %d -> %d", before.Gold, ch.Gold)
	}
	if r, _ := st.Get(ctx, cid); r.HasJob() {
		t.Fatalf("a refused join recorded %+v", r)
	}
	ev := oneEvent913(t, place, RuleCodeBlockedJob)
	if ev.Action != RuleActionJobJoin || ev.Subject != "trader" || ev.Character != "Tara" || ev.MessageKey != BlockedJobKey {
		t.Fatalf("the event %+v", ev)
	}
	// The hunters are not blocked.
	c.send(npctalk.OpSelect, npctalk.EncodeEntity(hunter.UID))
	c.next(npctalk.OpSelectResult)
	c.send(jobs.OpJoin, jobReq(hunter.UID, 3))
	if got := c.next(jobs.OpJoinResult).Data; !bytes.Equal(got, jobs.JoinOK(jobs.KindHunter, 1, 0)) {
		t.Fatalf("the hunters' join: % x", got)
	}
}

// suit913 is a trader's suit, its level requirement off.
const suit913 = 9130001

func suitItems913() stubCombatItems {
	return stubCombatItems{suit913: {ID: suit913, CodeName: "ITEM_TEST_TRADER_SUIT", TypeID1: 3, TypeID2: 1, TypeID3: 7, TypeID4: 1,
		ReqLevelType2: -1, MaxStack: 1}}
}

type suitWorld913 struct {
	*deadWorldFixture
	d            suitDeps
	slot         int
	ariaS, bramS *gateway.Session
}

func startSuitWorld913(t *testing.T) *suitWorld913 {
	t.Helper()
	ctx := context.Background()
	f := startDeadWorldFixture(t)
	items := suitItems913()
	inv := inventory.NewMemStore(items)
	eq := equipment.NewMemStore(inv)
	js := jobs.NewMemStore()
	SetJobDeps(JobDeps{Store: js, Chars: f.chars, Inv: inv, Hub: f.hub})
	if err := js.Save(ctx, jobs.Record{CharID: f.aria, Kind: jobs.KindTrader, Level: 1}); err != nil {
		t.Fatal(err)
	}
	if err := js.SetAlias(ctx, f.aria, "Ari"); err != nil {
		t.Fatal(err)
	}
	if err := inv.AddItem(ctx, f.aria, suit913, 1); err != nil {
		t.Fatal(err)
	}
	slots, _ := inv.List(ctx, f.aria)
	noLoginOnline913(t)
	t.Cleanup(func() {
		jobRT.Store(nil)
		for _, id := range []int64{f.aria, f.bram} {
			cancelJobChange(f.hub, id)
			jobStates.Delete(id)
			jobRecs.Delete(id)
			jobWearLocks.Delete(id)
		}
	})
	jobStates.Store(f.aria, jobs.StateNone)
	jobStates.Store(f.bram, jobs.StateNone)
	ea, _ := f.hub.EntityByCharacterID(f.aria)
	eb, _ := f.hub.EntityByCharacterID(f.bram)
	return &suitWorld913{deadWorldFixture: f, d: suitDeps{ctx: ctx, store: eq, inv: inv, items: items, hub: f.hub},
		slot: slots[0].Index, ariaS: ea.Session, bramS: eb.Session}
}

// wear is Aria's request to put the suit on: the refusal's bytes, or nil
// when the 10-second change began (cancelled again at once).
func (w *suitWorld913) wear(t *testing.T) []byte {
	t.Helper()
	handled, err := jobSuitEquip(context.Background(), w.ariaS, w.d, w.aria, w.slot)
	if !handled || err != nil {
		t.Fatalf("not taken as a suit: %v %v", handled, err)
	}
	if jobChangePending(w.aria) {
		cancelJobChange(w.hub, w.aria)
		w.drain(t)
		return nil
	}
	return w.untilEquip(t)
}

// untilEquip reads Aria's frames to the equipment reply.
func (w *suitWorld913) untilEquip(t *testing.T) []byte {
	t.Helper()
	for i := 0; i < 20; i++ {
		p := w.read(t, w.connA, w.rA)
		if p.Opcode == OpEquipmentResult {
			return p.Data
		}
	}
	t.Fatal("no equipment reply")
	return nil
}

// drain reads both sides' strip frames.
func (w *suitWorld913) drain(t *testing.T) {
	t.Helper()
	for _, s := range []struct {
		c net.Conn
		r *bufio.Reader
	}{{w.connA, w.rA}, {w.connB, w.rB}} {
		for {
			s.c.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
			if _, err := proto.Read(s.r, nil, nil); err != nil {
				break
			}
		}
	}
}

var wearLimit913 = (&EquipmentResult{Error: "UIIT_MSG_JOBITEM_WEAR_ERR_WEARLIMIT"}).Encode()

// Per address (both test clients come from 127.0.0.1): the second suit is
// refused 0x18a3 at the limit and taken under it. GM accounts are exempt
// (the user's decision): neither refused nor counted.
func TestOperator913JobLimitIP(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	w := startSuitWorld913(t)
	place := feed913(t)
	if got := w.wear(t); got != nil {
		t.Fatalf("no limit: refused % x", got)
	}
	withSettings(t, func(s *settings.Settings) { s.MaxJobsPerIP = 1 })
	if got := w.wear(t); got != nil {
		t.Fatalf("alone under 1: refused % x", got)
	}
	jobStates.Store(w.bram, jobs.StateThief)
	if got := w.wear(t); !bytes.Equal(got, wearLimit913) {
		t.Fatalf("at the limit: % x, want % x", got, wearLimit913)
	}
	e := oneEvent913(t, place, RuleCodeJobLimitIP)
	if e.Action != RuleActionJobSuit || e.Subject != "trader" || e.Limit != 1 || e.IP != "127.0.0.1" || e.Character != "Aria" ||
		e.MessageKey != "UIIT_MSG_JOBITEM_WEAR_ERR_WEARLIMIT" {
		t.Fatalf("the event %+v", e)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.MaxJobsPerIP = 2 }); err != nil {
		t.Fatal(err)
	}
	if got := w.wear(t); got != nil {
		t.Fatalf("under 2: refused % x", got)
	}
	// Back to 1, and Bram's suit off: Aria's goes on.
	if _, err := settings.Update(func(s *settings.Settings) { s.MaxJobsPerIP = 1 }); err != nil {
		t.Fatal(err)
	}
	jobStates.Store(w.bram, jobs.StateNone)
	if got := w.wear(t); got != nil {
		t.Fatalf("nobody else in a suit: % x", got)
	}

	// GM accounts are exempt (the user's decision). Bram in a suit again:
	// with Bram a GM, his suit does not count against Aria.
	jobStates.Store(w.bram, jobs.StateThief)
	t.Cleanup(func() { SetStaffGate(nil) })
	SetStaffGate(func(u string) bool { return u == "bob" })
	if got := w.wear(t); got != nil {
		t.Fatalf("a GM's suit counted: % x", got)
	}
	// With Aria the GM, she is not refused past the limit.
	SetStaffGate(func(u string) bool { return u == "alice" })
	if got := w.wear(t); got != nil {
		t.Fatalf("a GM limited: % x", got)
	}
	if evs := ruleEvents913(place, RuleCodeJobLimitIP); len(evs) != 1 {
		t.Fatalf("events past the first: %+v", evs)
	}
	// Nobody staff: the limit holds again.
	SetStaffGate(nil)
	if got := w.wear(t); !bytes.Equal(got, wearLimit913) {
		t.Fatalf("the gate gone: % x", got)
	}
}

// Per device: the same id counts across addresses, another does not, and a
// client without one is never limited by it.
func TestOperator913JobLimitDevice(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	w := startSuitWorld913(t)
	place := feed913(t)
	withSettings(t, func(s *settings.Settings) { s.MaxJobsPerDevice = 1 })
	jobStates.Store(w.bram, jobs.StateHunter)
	if got := w.wear(t); got != nil {
		t.Fatalf("no device ids: refused % x", got)
	}
	devA, devB := device.ID{0x91, 1}, device.ID{0x91, 2}
	w.ariaS.Set(deviceIDKey, devA)
	w.bramS.Set(deviceIDKey, devB)
	if got := w.wear(t); got != nil {
		t.Fatalf("two devices: refused % x", got)
	}
	w.bramS.Set(deviceIDKey, devA)
	if got := w.wear(t); !bytes.Equal(got, wearLimit913) {
		t.Fatalf("one device: % x", got)
	}
	e := oneEvent913(t, place, RuleCodeJobLimitDevice)
	if e.Limit != 1 || e.Device != devA.Tag() || e.Action != RuleActionJobSuit {
		t.Fatalf("the event %+v", e)
	}
	if evs := ruleEvents913(place, RuleCodeJobLimitIP); len(evs) != 0 {
		t.Fatalf("the address limit (0) refused: %+v", evs)
	}
	// GM accounts are exempt (the user's decision): a GM's suit on the same
	// device does not count, and a GM is not refused.
	t.Cleanup(func() { SetStaffGate(nil) })
	SetStaffGate(func(u string) bool { return u == "bob" })
	if got := w.wear(t); got != nil {
		t.Fatalf("a GM's suit counted on the device: % x", got)
	}
	SetStaffGate(func(u string) bool { return u == "alice" })
	if got := w.wear(t); got != nil {
		t.Fatalf("a GM limited by the device: % x", got)
	}
}

// A limit lowered under the suits already worn: nobody is told anything and
// both keep their suits (the same as a character that enters the world in a
// suit past the limit: the world entry has no test); a suit taken off then
// cannot go back on.
func TestOperator913JobLimitLowered(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	w := startSuitWorld913(t)
	jobStates.Store(w.aria, jobs.StateTrader)
	jobStates.Store(w.bram, jobs.StateThief)
	withSettings(t, func(s *settings.Settings) { s.MaxJobsPerIP = 1 })
	if !w.nothing(t, w.connA, w.rA) || !w.nothing(t, w.connB, w.rB) {
		t.Fatal("a lowered limit sent something")
	}
	ctx := context.Background()
	if jobStateNow(ctx, w.aria) != jobs.StateTrader || jobStateNow(ctx, w.bram) != jobs.StateThief {
		t.Fatal("a suit came off")
	}
	jobStates.Store(w.aria, jobs.StateNone) // Aria takes hers off
	if got := w.wear(t); !bytes.Equal(got, wearLimit913) {
		t.Fatalf("back on past the limit: % x", got)
	}
}

// The test again when the change ends: a suit that went on elsewhere during
// Aria's 10 seconds refuses hers, and nothing is worn.
func TestOperator913JobLimitAtTheChangesEnd(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	w := startSuitWorld913(t)
	withSettings(t, func(s *settings.Settings) { s.MaxJobsPerIP = 1 })
	if handled, err := jobSuitEquip(context.Background(), w.ariaS, w.d, w.aria, w.slot); !handled || err != nil || !jobChangePending(w.aria) {
		t.Fatalf("the change did not begin: %v %v", handled, err)
	}
	jobChanges.mu.Lock()
	ch := jobChanges.m[w.aria]
	jobChanges.mu.Unlock()
	ch.timer.Stop()
	jobStates.Store(w.bram, jobs.StateHunter)
	finishJobChange(w.ariaS, w.d, w.aria, ch)
	if got := w.untilEquip(t); !bytes.Equal(got, wearLimit913) {
		t.Fatalf("at the end: % x", got)
	}
	if jobStateNow(context.Background(), w.aria) != jobs.StateNone || wornIn(context.Background(), w.d.store, w.aria, equipment.SlotJobSuit) != 0 {
		t.Fatal("the suit went on")
	}
}

// A blocked kind's suit: refused 0x18a3 with a blocked_job event.
func TestOperator913BlockedJobSuit(t *testing.T) {
	w := startSuitWorld913(t)
	place := feed913(t)
	withSettings(t, func(s *settings.Settings) { s.BlockedJobs = settings.JobList("thief") })
	if got := w.wear(t); got != nil {
		t.Fatalf("another kind blocked: % x", got)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.BlockedJobs = settings.JobList("trader") }); err != nil {
		t.Fatal(err)
	}
	if got := w.wear(t); !bytes.Equal(got, wearLimit913) {
		t.Fatalf("the trader's suit: % x", got)
	}
	if e := oneEvent913(t, place, RuleCodeBlockedJob); e.Action != RuleActionJobSuit || e.Subject != "trader" {
		t.Fatalf("the event %+v", e)
	}
}

// Without a catalog an entry blocks the id it spells; with one, a group.
func TestOperator913SkillGroups(t *testing.T) {
	withSettings(t, func(s *settings.Settings) { s.BlockedSkills = settings.RefList("902") })
	if _, b := skillBlocked(902); !b {
		t.Fatal("no catalog: the id itself")
	}
	if _, b := skillBlocked(901); b {
		t.Fatal("no catalog: another id")
	}
	withCatalog913(t, catalog913{skills: []settings.Ref{
		{ID: 901, Code: "SKILL_TEST_A_01", Group: 40}, {ID: 902, Code: "SKILL_TEST_A_02", Group: 40},
		{ID: 950, Code: "SKILL_TEST_MOB"}, {ID: 951, Code: "SKILL_TEST_MOB_2"},
	}})
	for id, want := range map[int64]bool{901: true, 902: true, 950: false, 951: false, 12345: false} {
		if _, b := skillBlocked(id); b != want {
			t.Errorf("skill %d blocked %v", id, b)
		}
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.BlockedSkills = settings.RefList("SKILL_TEST_MOB") }); err != nil {
		t.Fatal(err)
	}
	if code, b := skillBlocked(950); !b || code != "SKILL_TEST_MOB" {
		t.Fatalf("a group-less row: %q %v", code, b)
	}
	if _, b := skillBlocked(951); b {
		t.Fatal("group 0 is not one group")
	}
	if _, b := skillBlocked(901); b {
		t.Fatal("the old list still blocks")
	}
}
