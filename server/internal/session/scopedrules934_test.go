package session

// Round 934: the scoped rules (scopedrules.go) over real sockets. Each
// action and each scope is refused where the rule's scope holds, with the
// answer the client words and a rule_refused event naming the rule and the
// place, and goes through where it does not. With no rule nothing changes
// (the whole suite runs with none). NEGATIVE: before round 934 every one of
// these requests goes through.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/safezone"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// withRules934 makes raw (a JSON array) the live rules for one test.
func withRules934(t *testing.T, raw string) {
	t.Helper()
	r, err := settings.ParseRules([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	withSettings(t, func(s *settings.Settings) { s.Rules = r })
}

// lineText934 is an OpServiceLine's text.
func lineText934(t *testing.T, b []byte) string {
	t.Helper()
	if len(b) < 2 || len(b) < 2+int(binary.LittleEndian.Uint16(b)) {
		t.Fatalf("service line % x", b)
	}
	return string(b[2 : 2+int(binary.LittleEndian.Uint16(b))])
}

func regionOf934(t *testing.T, e world.Entity) int {
	t.Helper()
	l, ok := entityLocal(e)
	if !ok {
		t.Fatalf("%s at %+v in %q has no region", e.Name, e.Pos, e.Zone)
	}
	return l.Region
}

func jobState934(t *testing.T, ids ...int64) {
	t.Helper()
	t.Cleanup(func() {
		for _, id := range ids {
			jobStates.Delete(id)
		}
	})
}

// With no rule nothing is refused and nothing is resolved; with rules the
// first one that refuses and holds answers.
func TestScoped934NoRulesAndOrder(t *testing.T) {
	ctx := context.Background()
	settings.Reset()
	e := world.Entity{CharacterID: 934001, Name: "Tia", Zone: "jangan"}
	if scopedRulesNow() != nil {
		t.Fatal("rules with none set")
	}
	for _, a := range settings.RuleActionNames() {
		if _, ok := scopedAction(ctx, a, e); ok {
			t.Fatalf("%s refused with no rule", a)
		}
		if refuseScopedAction(ctx, nil, a, "", "", e) {
			t.Fatalf("%s refused with no rule", a)
		}
	}
	if refused, err := refuseScopedSkillUse(ctx, nil, e, &UseSkillRequest{SkillID: 1}); refused || err != nil {
		t.Fatal("a skill refused with no rule")
	}
	withRules934(t, `[{"id":"stalls","what":{"actions":["stall"]}},{"id":"first-pk","what":{"actions":["pk"]}},`+
		`{"id":"second-pk","what":{"actions":["pk","exchange"]}}]`)
	if m, ok := scopedAction(ctx, settings.RuleActionPK, e); !ok || m.rule.rule.ID != "first-pk" || m.other {
		t.Fatalf("pk: %+v %v", m, ok)
	}
	if m, ok := scopedAction(ctx, settings.RuleActionExchange, e); !ok || m.rule.rule.ID != "second-pk" {
		t.Fatalf("exchange: %+v %v", m, ok)
	}
	if _, ok := scopedAction(ctx, settings.RuleActionTrade, e); ok {
		t.Fatal("trade refused by rules that do not name it")
	}
}

// The town scope: in a town region, outside one, and neither without the
// town table.
func TestScoped934Town(t *testing.T) {
	ctx := context.Background()
	in := world.Entity{CharacterID: 934002, Name: "Tia", Zone: "jangan"}
	out := in
	out.Pos.X += 1920 // the next region east
	withRules934(t, `[{"id":"town-stalls","what":{"actions":["stall"]},"where":{"town":true}},`+
		`{"id":"field-pk","what":{"actions":["pk"]},"where":{"town":false}}]`)
	SetSafeRegions(nil)
	for _, e := range []world.Entity{in, out} {
		if _, ok := scopedAction(ctx, settings.RuleActionStall, e); ok {
			t.Fatal("a town scope held without the town table")
		}
		if _, ok := scopedAction(ctx, settings.RuleActionPK, e); ok {
			t.Fatal("a field scope held without the town table")
		}
	}
	SetSafeRegions(safezone.New([]safezone.Region{{ID: regionOf934(t, in), Battlefield: false},
		{ID: regionOf934(t, out), Battlefield: true}}))
	t.Cleanup(func() { SetSafeRegions(nil) })
	if _, ok := scopedAction(ctx, settings.RuleActionStall, in); !ok {
		t.Fatal("the stall in town was not refused")
	}
	if _, ok := scopedAction(ctx, settings.RuleActionPK, in); ok {
		t.Fatal("a fight in town was refused by the field's rule")
	}
	if _, ok := scopedAction(ctx, settings.RuleActionStall, out); ok {
		t.Fatal("a stall in the field was refused by the town's rule")
	}
	if m, ok := scopedAction(ctx, settings.RuleActionPK, out); !ok || m.rule.rule.ID != "field-pk" {
		t.Fatal("the fight in the field was not refused")
	}
}

// startSkillWorld934 is startAmmo838World with its hub (the character is
// moved between regions).
func startSkillWorld934(t *testing.T) (*ammo838World, *world.Hub) {
	t.Helper()
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := ammo838Items()
	inv := inventory.NewMemStore(items)
	eq := equipment.NewMemStore(inv)
	skills := skill.NewMemStore()
	rows := ammo838Rows()
	for id := range rows {
		if err := skills.Learn(ctx, c.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	hub := world.NewHub()
	monsters := combat.NewHub()
	mp := mana.NewTracker()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub),
		UseSkillHandler(chars, eq, items, skills, hub, monsters, quest.NewMemStore(), inv, r785Ref{rows}, nil, mp, nil))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle, OnDisconnect: WorldDisconnectHandler(hub, nil)}
	sctx, cancel := context.WithCancel(context.Background())
	serveForTest(t, sctx, srv)
	t.Cleanup(cancel)
	conn := dialTestServer(t, srv.Addr)
	t.Cleanup(func() { conn.Close() })
	w := &ammo838World{healWorld: healWorld{aria: c.ID, mp: mp, skills: skills, conn: conn, r: bufio.NewReader(conn)},
		inv: inv, eq: eq, monsters: monsters}
	w.send(t, OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	w.next(t, OpLoginResult)
	w.send(t, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	w.next(t, OpEnterWorldResult)
	me, ok := hub.EntityByCharacterID(c.ID)
	if !ok {
		t.Fatal("not in the world")
	}
	w.me = me
	return w, hub
}

// A skill refused in one region and used in the next: the skill-use
// refusal (0x3044's key) and the rule's message, nothing cast, the event
// with the rule and the place. Its whole group is named by one level; a GM
// is not exempt; another skill is not refused.
func TestScoped934SkillByRegion(t *testing.T) {
	w, hub := startSkillWorld934(t)
	noLoginOnline913(t)
	withCatalog913(t, catalog913{skills: []settings.Ref{
		{ID: ammo838Plain, Code: "SKILL_CH_SWORD_TEST", Group: 77},
		{ID: 951004, Code: "SKILL_CH_SWORD_TEST_02", Group: 77},
		{ID: ammo838Single, Code: "SKILL_CH_BOW_TEST_SINGLE", Group: ammo838Single},
	}})
	SetStaffGate(func(string) bool { return true })
	t.Cleanup(func() { SetStaffGate(nil) })
	place := feed913(t)
	here := regionOf934(t, w.me)
	withRules934(t, fmt.Sprintf(`[{"id":"no-swords-here","what":{"skills":["skill_ch_sword_test_02"]},"where":{"regions":[%d]},`+
		`"message":"No swords in this region."}]`, here))
	cast := func(skillID int64, m *combat.Monster) []byte {
		t.Helper()
		w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: skillID, TargetMonsterID: m.ID}).Encode())
		return w.next(t, OpAttackResult).Data
	}
	m := w.monsters.Spawn(w.me.Zone, "Dummy", w.me.Pos.X+10, w.me.Pos.Y, w.me.Pos.Z, 100000, 0, 0, 0)
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: ammo838Plain, TargetMonsterID: m.ID}).Encode())
	if got := lineText934(t, w.next(t, OpServiceLine).Data); got != "No swords in this region." {
		t.Fatalf("the line %q", got)
	}
	req := &UseSkillRequest{CharacterName: "Aria", SkillID: ammo838Plain, TargetMonsterID: m.ID}
	if got, want := w.next(t, OpAttackResult).Data, echoed(req, &AttackResult{Error: BlockedSkillKey}).Encode(); !bytes.Equal(got, want) {
		t.Fatalf("the refusal % x, want % x", got, want)
	}
	if mon, _ := w.monsters.Get(m.ID); mon.HP != 100000 {
		t.Fatalf("a refused cast hit: HP %d", mon.HP)
	}
	e := oneEvent913(t, place, RuleCodeScoped)
	if e.Rule != "no-swords-here" || e.Action != RuleActionSkillUse || e.Character != "Aria" || e.Account != "alice" ||
		e.Subject != "SKILL_CH_SWORD_TEST" || e.SubjectID != ammo838Plain || e.MessageKey != BlockedSkillKey ||
		e.Message != "No swords in this region." || e.Local == nil || e.Local.Region != here || e.Zone != w.me.Zone {
		t.Fatalf("the event %+v (local %+v)", e, e.Local)
	}
	// Another skill is not named.
	if ar, err := DecodeAttackResult(cast(ammo838Single, m)); err != nil || ar.Error == BlockedSkillKey {
		t.Fatalf("an unnamed skill: %+v %v", ar, err)
	}
	// The next region east: the same skill is the engine's again.
	next := w.me.Pos
	next.X += 1920
	hub.Relocate(w.me.Session, next, world.MoveRelocate, 0)
	me, _ := hub.EntityByCharacterID(w.aria)
	if r := regionOf934(t, me); r == here {
		t.Fatalf("still in region %d", r)
	}
	m2 := w.monsters.Spawn(me.Zone, "Dummy", me.Pos.X+10, me.Pos.Y, me.Pos.Z, 100000, 0, 0, 0)
	if ar, err := DecodeAttackResult(cast(ammo838Plain, m2)); err != nil || ar.Error == BlockedSkillKey {
		t.Fatalf("in the next region: %+v %v", ar, err)
	}
}

// An item refused in a zone, nothing spent; in a rule for another zone it
// is used.
func TestScoped934ItemByZone(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, curePillRows()); err != nil {
		t.Fatal(err)
	}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, pillUniversal, 5); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		statusFX.mu.Lock()
		delete(statusFX.pcs, c.ID)
		statusFX.mu.Unlock()
	})
	hub := world.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, hub),
		UseItemHandler(chars, inv, items, mana.NewTracker(), nil, nil, hub, nil, nil, nil, nil))
	addr, cleanup := startTestServer(t, handle)
	t.Cleanup(cleanup)
	conn := dialTestServer(t, addr)
	t.Cleanup(func() { conn.Close() })
	cl := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	cl.send(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	cl.next(OpLoginResult)
	cl.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	cl.next(OpEnterWorldResult)
	me, ok := hub.FindByName("Aria")
	if !ok {
		t.Fatal("not in the world")
	}
	qty := func() (int, int) {
		slots, _ := inv.List(ctx, c.ID)
		for _, s := range slots {
			if s.ItemID == pillUniversal {
				return s.Index, s.Quantity
			}
		}
		return -1, 0
	}
	withCatalog913(t, catalog913{items: []settings.Ref{{ID: pillUniversal, Code: "ITEM_ETC_CURE_ALL_01"}}})
	place := feed913(t)
	withRules934(t, `[{"id":"no-cures-here","what":{"items":["item_etc_cure_all_01"]},"where":{"zones":["`+strings.ToUpper(me.Zone)+`"]}}]`)
	slot, _ := qty()
	cl.send(OpUseItem, (&UseItemRequest{CharacterName: "Aria", InventorySlot: int32(slot)}).Encode())
	if got, want := cl.next(OpUseItemResult).Data, (&UseItemResult{Error: BlockedItemKey, Code: BlockedItemCode}).Encode(); !bytes.Equal(got, want) {
		t.Fatalf("the refusal % x, want % x", got, want)
	}
	if _, n := qty(); n != 5 {
		t.Fatalf("a refused use spent one: %d left", n)
	}
	e := oneEvent913(t, place, RuleCodeScoped)
	if e.Rule != "no-cures-here" || e.Action != RuleActionItemUse || e.Subject != "ITEM_ETC_CURE_ALL_01" || e.SubjectID != pillUniversal ||
		e.MessageKey != BlockedItemKey || e.Message != "" || e.Zone != me.Zone {
		t.Fatalf("the event %+v", e)
	}
	withRules934(t, `[{"id":"no-cures-there","what":{"items":["ITEM_ETC_CURE_ALL_01"]},"where":{"zones":["no_such_zone"]}}]`)
	cl.send(OpUseItem, (&UseItemRequest{CharacterName: "Aria", InventorySlot: int32(slot)}).Encode())
	if r, err := DecodeUseItemResult(cl.next(OpUseItemResult).Data); err != nil || r.Error == BlockedItemKey {
		t.Fatalf("out of the zone: %+v %v", r, err)
	}
}

// The exchange: refused 0x181f where the asker stands (a region) and where
// the one asked stands (a job suit), the event naming the other; out of
// scope the request box goes out.
func TestScoped934Exchange(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	f := setupTradeTest(t)
	jobState934(t, f.ariaID, f.bramID)
	a, _ := f.hub.EntityByCharacterID(f.ariaID)
	here := regionOf934(t, a)
	place := feed913(t)
	ask := func() {
		f.send(t, "A", OpExchangeRequest, binary.LittleEndian.AppendUint32(nil, uint32(f.bramID)))
	}
	withRules934(t, fmt.Sprintf(`[{"id":"no-deals","what":{"actions":["exchange"]},"where":{"regions":[%d]}}]`, here))
	ask()
	if got := f.next(t, "A", OpExchangeRequestResult); !bytes.Equal(got, refused(ScopedExchangeCode)) || ScopedExchangeCode != 0x181f {
		t.Fatalf("in the region: % x", got)
	}
	f.none(t, "B", OpRequestBox)
	e := oneEvent913(t, place, RuleCodeScoped)
	if e.Rule != "no-deals" || e.Action != settings.RuleActionExchange || e.Character != "Aria" || e.MessageKey != ScopedExchangeKey ||
		e.Subject != "" || e.Local == nil || e.Local.Region != here {
		t.Fatalf("the event %+v", e)
	}

	place = feed913(t)
	withRules934(t, `[{"id":"no-deals-in-a-suit","what":{"actions":["exchange"]},"where":{"job_mode":true}}]`)
	jobStates.Store(f.ariaID, jobs.StateNone)
	jobStates.Store(f.bramID, jobs.StateTrader)
	ask()
	if got := f.next(t, "A", OpExchangeRequestResult); !bytes.Equal(got, refused(ScopedExchangeCode)) {
		t.Fatalf("the one asked in a suit: % x", got)
	}
	f.none(t, "B", OpRequestBox)
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-deals-in-a-suit" || e.Character != "Aria" || e.Subject != "Bram" {
		t.Fatalf("the event %+v", e)
	}
	// Out of the suit: out of scope.
	jobStates.Store(f.bramID, jobs.StateNone)
	requestTrade(t, f)
}

// The stall: the open refused in a zone (the OURS line, a code no table
// words), allowed out of scope; the visit refused everywhere with the rule's
// message.
func TestScoped934Stall(t *testing.T) {
	f := setupStallTest(t)
	a, _ := f.hub.EntityByCharacterID(f.ariaID)
	place := feed913(t)
	withRules934(t, `[{"id":"no-stalls","what":{"actions":["stall"]},"where":{"zones":["`+a.Zone+`"]}}]`)
	f.send(t, "A", OpStallOpen, stallStr("Aria's stall"))
	if got := serviceText(t, f.tradeTestFixture, "A"); got != ScopedStallOpenLine {
		t.Fatalf("the line %q", got)
	}
	if got := f.next(t, "A", OpStallOpenResult); !bytes.Equal(got, refused(RuleErrScoped)) {
		t.Fatalf("the open in scope: % x", got)
	}
	f.none(t, "B", OpStallAppear)
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-stalls" || e.Action != settings.RuleActionStall ||
		e.Message != ScopedStallOpenLine || e.MessageKey != "" || e.Zone != a.Zone {
		t.Fatalf("the event %+v", e)
	}
	withRules934(t, `[{"id":"no-stalls-in-a-suit","what":{"actions":["stall"]},"where":{"job_mode":true}}]`)
	f.openStall(t)

	place = feed913(t)
	withRules934(t, `[{"id":"no-visits","what":{"actions":["stall"]},"where":{},"message":"Stalls are closed today."}]`)
	f.send(t, "B", OpStallEnter, binary.LittleEndian.AppendUint32(nil, uint32(f.ariaID)))
	if got := serviceText(t, f.tradeTestFixture, "B"); got != "Stalls are closed today." {
		t.Fatalf("the visitor's line %q", got)
	}
	if got := f.next(t, "B", OpStallEnterResult); !bytes.Equal(got, refused(RuleErrScoped)) {
		t.Fatalf("the visit: % x", got)
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-visits" || e.Character != "Bram" || e.Message != "Stalls are closed today." {
		t.Fatalf("the event %+v", e)
	}
}

// The party: the formation refused in a zone with the rule's message
// (0x2c0c), refused when the one invited is in scope, formed out of scope;
// the invitation to a formed party refused; the matching entry and the
// request to join one refused.
func TestScoped934Party(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	w := newPartyWorld(t)
	jobState934(t, w.ids["Aria"], w.ids["Bram"], w.ids["Cato"])
	a, _ := w.hub.FindByName("Aria")
	place := feed913(t)
	withRules934(t, `[{"id":"solo-zone","what":{"actions":["party"]},"where":{"zones":["`+a.Zone+`"]},"message":"No parties here."}]`)
	w.c["Aria"].send(party.OpCreate, party.EncodeCreate(w.jid("Bram"), 0))
	if got := lineText934(t, w.c["Aria"].next(OpServiceLine).Data); got != "No parties here." {
		t.Fatalf("the line %q", got)
	}
	if c := refusal(t, w.c["Aria"], party.OpCreateAck); c != ScopedPartyCode || ScopedPartyCode != 0x2c0c {
		t.Fatalf("the formation in scope: %#x", c)
	}
	w.c["Bram"].none(party.OpInvitation)
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "solo-zone" || e.Action != settings.RuleActionParty ||
		e.MessageKey != ScopedPartyKey || e.Message != "No parties here." {
		t.Fatalf("the event %+v", e)
	}

	place = feed913(t)
	withRules934(t, `[{"id":"no-party-in-a-suit","what":{"actions":["party"]},"where":{"job_mode":true}}]`)
	jobStates.Store(w.ids["Aria"], jobs.StateNone)
	jobStates.Store(w.ids["Bram"], jobs.StateHunter)
	w.c["Aria"].send(party.OpCreate, party.EncodeCreate(w.jid("Bram"), 0))
	if c := refusal(t, w.c["Aria"], party.OpCreateAck); c != ScopedPartyCode {
		t.Fatalf("the one invited in scope: %#x", c)
	}
	w.c["Bram"].none(party.OpInvitation)
	if e := oneEvent913(t, place, RuleCodeScoped); e.Subject != "Bram" || e.Character != "Aria" {
		t.Fatalf("the event %+v", e)
	}
	jobStates.Store(w.ids["Bram"], jobs.StateNone)
	w.form(t, "Aria", "Bram", 0)

	withRules934(t, `[{"id":"solo-zone","what":{"actions":["party"]},"where":{"zones":["`+a.Zone+`"]}}]`)
	w.c["Aria"].send(party.OpInvite, party.EncodeTarget(w.jid("Cato")))
	if c := refusal(t, w.c["Aria"], party.OpInviteAck); c != ScopedPartyCode {
		t.Fatalf("the invitation in scope: %#x", c)
	}
	w.c["Cato"].none(party.OpInvitation)
}

func TestScoped934PartyMatching(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	w, _ := newMatchWorld(t)
	jobState934(t, w.ids["Bram"])
	withRules934(t, `[{"id":"no-matching","what":{"actions":["party"]},"where":{}}]`)
	w.c["Aria"].send(party.OpMatchRegister, matchEntry(0, 1, 110, 0, "t"))
	if c := refusal(t, w.c["Aria"], party.OpMatchRegAck); c != ScopedPartyCode {
		t.Fatalf("the entry in scope: %#x", c)
	}
	withRules934(t, `[{"id":"no-matching-in-a-suit","what":{"actions":["party"]},"where":{"job_mode":true}}]`)
	e := register(t, w, "Aria", party.PurposeHunting, 1, 110, 0)
	jobStates.Store(w.ids["Bram"], jobs.StateHunter)
	w.c["Bram"].send(party.OpMatchJoin, party.EncodeTarget(e.Number))
	if c := refusal(t, w.c["Bram"], party.OpMatchJoinAck); c != ScopedPartyCode {
		t.Fatalf("the request in scope: %#x", c)
	}
	jobStates.Store(w.ids["Bram"], jobs.StateNone)
	request(t, w, "Bram", "Aria", e.Number)
}

// A player fight across a region line: refused (0x3025's key) where the one
// struck stands, where the attacker stands, and landing out of scope. The
// pair is a thief and a trader, whose fight is otherwise allowed.
func TestScoped934PK(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("thief", "pw")
	accounts.Add("trader", "pw")
	chars := character.NewMemStore()
	a, _ := chars.Create(ctx, 1, "Robin")
	b, _ := chars.Create(ctx, 2, "Mercer")
	for _, id := range []int64{a.ID, b.ID} {
		if err := chars.SetLeveling(ctx, id, 50, 5000, 0, 60, 60); err != nil {
			t.Fatal(err)
		}
	}
	hub := world.NewHub()
	js := jobs.NewMemStore()
	SetJobDeps(JobDeps{Store: js, Chars: chars, Hub: hub})
	t.Cleanup(func() { jobRT.Store(nil) })
	_ = js.Save(ctx, jobs.Record{CharID: a.ID, Kind: jobs.KindThief, Level: 1})
	_ = js.Save(ctx, jobs.Record{CharID: b.ID, Kind: jobs.KindTrader, Level: 1})
	t.Cleanup(func() {
		for _, id := range []int64{a.ID, b.ID} {
			jobStates.Delete(id)
			jobRecs.Delete(id)
			pvpKeepUp.cancel(id)
		}
	})
	jobStates.Store(a.ID, jobs.StateThief)
	jobStates.Store(b.ID, jobs.StateTrader)
	inv := inventory.NewMemStore(nil)
	eq := equipment.NewMemStore(inv)
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub),
		CombatHandler(chars, eq, stubCombatItems{}, hub, combat.NewHub(), nil, inv, nil, nil, nil, nil))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	serveForTest(t, sctx, srv)
	login := func(user, name string) *chatClient {
		conn := dialTestServer(t, srv.Addr)
		t.Cleanup(func() { conn.Close() })
		c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
		c.send(OpLogin, (&LoginRequest{Username: user, Password: "pw"}).Encode())
		c.next(OpLoginResult)
		c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: name}).Encode())
		c.next(OpEnterWorldResult)
		return c
	}
	ca := login("thief", "Robin")
	login("trader", "Mercer")
	ea, _ := hub.FindByName("Robin")
	eb, _ := hub.FindByName("Mercer")
	// Either side of the line between two regions, 4 apart.
	hub.Relocate(ea.Session, world.Position{X: 958, Z: 100}, world.MoveRelocate, 0)
	hub.Relocate(eb.Session, world.Position{X: 962, Z: 100}, world.MoveRelocate, 0)
	ea, _ = hub.FindByName("Robin")
	eb, _ = hub.FindByName("Mercer")
	ra, rb := regionOf934(t, ea), regionOf934(t, eb)
	if ra == rb {
		t.Fatalf("both in region %d", ra)
	}
	attack := func() *AttackResult {
		t.Helper()
		ca.send(OpAttack, (&AttackRequest{CharacterName: "Robin", TargetMonsterID: b.ID, TargetKind: PvPTargetCharacter}).Encode())
		r, err := DecodeAttackResult(ca.next(OpAttackResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	place := feed913(t)
	withRules934(t, fmt.Sprintf(`[{"id":"safe-east","what":{"actions":["pk"]},"where":{"regions":[%d]}}]`, rb))
	if r := attack(); r.Error != ScopedPKKey || r.MonsterDamage != 0 {
		t.Fatalf("the one struck in scope: %+v", r)
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "safe-east" || e.Action != settings.RuleActionPK || e.Character != "Robin" ||
		e.Subject != "Mercer" || e.MessageKey != ScopedPKKey || e.Local == nil || e.Local.Region != rb {
		t.Fatalf("the event %+v", e)
	}
	place = feed913(t)
	withRules934(t, fmt.Sprintf(`[{"id":"safe-west","what":{"actions":["pk"]},"where":{"regions":[%d]}}]`, ra))
	if r := attack(); r.Error != ScopedPKKey {
		t.Fatalf("the attacker in scope: %+v", r)
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "safe-west" || e.Subject != "" || e.Local == nil || e.Local.Region != ra {
		t.Fatalf("the event %+v", e)
	}
	// A rule for neither region: the blow lands.
	withRules934(t, fmt.Sprintf(`[{"id":"safe-elsewhere","what":{"actions":["pk"]},"where":{"regions":[%d]}}]`, ra+512))
	if r := attack(); r.Error != "" || r.MonsterDamage < 1 {
		t.Fatalf("out of scope: %+v", r)
	}
}

// The trade at a specialty shop: refused 0x181f for a trader in its suit
// (job_mode), and on to the engine's own checks out of scope (no transport).
func TestScoped934Trade(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	ctx := context.Background()
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{{ID: fxGood, CodeName: "ITEM_ETC_TRADE_CH_01", MaxStack: 5000,
		TypeID1: 3, TypeID2: 3, TypeID3: 8, TypeID4: 1, Price: 4000, SellPrice: 4000, CanSell: true, CanPick: true}}); err != nil {
		t.Fatal(err)
	}
	accounts := account.NewMemStore()
	accounts.Add("trader", "pw")
	chars := character.NewMemStore()
	c0, err := chars.Create(ctx, 1, "Tess")
	if err != nil {
		t.Fatal(err)
	}
	cid := c0.ID
	jobState934(t, cid)
	hub := world.NewHub()
	buyer := npcAt(7, 100, 0, npcspawn.FromNest)
	buyer.Code, buyer.RefID, buyer.Shop = "NPC_CH_SPECIAL", 2010, true
	buyer.Flags, buyer.Interact = npcspawn.FlagInteractions, []byte{1, 0x0c}
	installNPCsForTest(t, buyer)
	inv := inventory.NewMemStore(items)
	trades := trade.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, hub), NPCTalkHandler(hub, trades),
		ItemOpHandler(ItemOpDeps{Hub: hub, Inv: inv, Items: items, Chars: chars, Trades: trades}))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	serveForTest(t, sctx, srv)
	conn := dialTestServer(t, srv.Addr)
	t.Cleanup(func() { conn.Close() })
	c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	c.send(OpLogin, (&LoginRequest{Username: "trader", Password: "pw"}).Encode())
	c.next(OpLoginResult)
	c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Tess"}).Encode())
	c.next(OpEnterWorldResult)
	e, ok := hub.FindByName("Tess")
	if !ok {
		t.Fatal("not in the world")
	}
	if e.Zone != "jangan" {
		t.Skipf("the test NPC stands in the jangan frame; the world put Tess in %q", e.Zone)
	}
	hub.Relocate(e.Session, world.Position{X: 110, Z: 0}, world.MoveRelocate, 0)
	buy := func() []byte {
		b := []byte{ItemMoveBuyToCOS, 0, 0, 0, 0, 0, 0}
		b = binary.LittleEndian.AppendUint16(b, 10)
		b = binary.LittleEndian.AppendUint32(b, buyer.UID)
		c.send(OpItemMove, b)
		return c.next(OpItemMoveResult).Data
	}
	place := feed913(t)
	withRules934(t, `[{"id":"no-trade-in-a-suit","what":{"actions":["trade"]},"where":{"job_mode":true}}]`)
	jobStates.Store(cid, byte(jobs.KindTrader))
	if got := buy(); !bytes.Equal(got, EncodeItemFail(ScopedTradeCode)) {
		t.Fatalf("in scope: % x", got)
	}
	if ev := oneEvent913(t, place, RuleCodeScoped); ev.Rule != "no-trade-in-a-suit" || ev.Action != settings.RuleActionTrade ||
		ev.MessageKey != ScopedTradeKey || ev.Character != "Tess" {
		t.Fatalf("the event %+v", ev)
	}
	jobStates.Store(cid, jobs.StateNone)
	if got := buy(); !bytes.Equal(got, EncodeItemFail(tradeErrNoTransport)) {
		t.Fatalf("out of scope: % x, want the engine's no-transport refusal", got)
	}
}

// An instance world's code: the rule holds inside the layer and nowhere
// else.
func TestScoped934InstanceWorld(t *testing.T) {
	ctx := context.Background()
	rig := newGWRig(t, nil, map[string]int{"Aria": 40})
	w := rig.open(t)
	aria := rig.players["Aria"]
	RegisterPortal(&Portal{UID: 0x7d00f934, World: w, Access: 6, Owner: aria.charID, Destinations: 1})
	defer UnregisterPortal(0x7d00f934)
	outside, ok := rig.hub.EntityByCharacterID(aria.charID)
	if !ok {
		t.Fatal("not in the open world")
	}
	withRules934(t, `[{"id":"in-the-layer","what":{"actions":["pk"]},"where":{"worlds":["`+strings.ToLower(w.Ref.Code)+`"]}}]`)
	if _, ok := scopedAction(ctx, settings.RuleActionPK, outside); ok {
		t.Fatal("held in the open world")
	}
	rig.portalReplies("Aria", 0x7d00f934, 0, 2)
	rig.until("Aria", OpChangeZoneResult)
	inside, ok := w.Hub.EntityByCharacterID(aria.charID)
	if !ok {
		t.Fatal("not in the layer")
	}
	if m, ok := scopedAction(ctx, settings.RuleActionPK, inside); !ok || m.rule.rule.ID != "in-the-layer" {
		t.Fatalf("inside: %+v %v", m, ok)
	}
	withRules934(t, `[{"id":"another-layer","what":{"actions":["pk"]},"where":{"worlds":["INS_NOT_THIS_ONE"]}}]`)
	if _, ok := scopedAction(ctx, settings.RuleActionPK, inside); ok {
		t.Fatal("another world's rule held")
	}
}
