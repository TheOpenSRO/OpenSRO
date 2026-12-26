package session

// Round 940: the scoped rules' seven new actions (scopedrules940.go) over
// real sockets. Each is refused where the rule's scope holds, with the
// answer the client words (or the OURS code and a line), nothing spent or
// changed and a rule_refused event, and goes through out of scope. With no
// rule nothing changes (every suite runs with none; TestScoped934NoRulesAndOrder
// walks the whole vocabulary). NEGATIVE: before round 940 each of these
// requests goes through, and the actions are unknown to the rules.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// zoneRule940 is one rule refusing action in zone.
func zoneRule940(id, action, zone, message string) string {
	msg := ""
	if message != "" {
		msg = fmt.Sprintf(`,"message":%q`, message)
	}
	return fmt.Sprintf(`[{"id":%q,"what":{"actions":[%q]},"where":{"zones":[%q]}%s}]`, id, action, zone, msg)
}

// The vocabulary: the seven are known, a rule naming them parses and
// passes, and the list stays sorted.
func TestScoped940Vocabulary(t *testing.T) {
	names := settings.RuleActionNames()
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("not sorted: %v", names)
		}
	}
	for _, a := range []string{"berserk", "trace", "ride", "restart", "exit", "drop", "alchemy"} {
		found := false
		for _, n := range names {
			found = found || n == a
		}
		if !found {
			t.Fatalf("%s is not in %v", a, names)
		}
		r, err := settings.ParseRules([]byte(`[{"id":"x","what":{"actions":["` + a + `"]}}]`))
		if err != nil {
			t.Fatal(err)
		}
		s := settings.Default()
		s.Rules = r
		if err := s.Validate(); err != nil {
			t.Fatalf("%s: %v", a, err)
		}
	}
	// A teleport rule's "to" still refuses them.
	r, _ := settings.ParseRules([]byte(`[{"id":"x","what":{"actions":["drop"]},"to":{"town":true}}]`))
	s := settings.Default()
	s.Rules = r
	if err := s.Validate(); err == nil {
		t.Fatal("a drop rule with a destination passed")
	}
}

// Berserk: a full gauge's activation refused where the rule holds -- the
// request's reply with the orbs kept and the OURS code after its six bytes,
// the line, no body mode to anyone, the event; out of scope it goes berserk.
// An empty gauge is not a request the rule answers.
func TestScoped940Berserk(t *testing.T) {
	f, zerk := berserkFixture(t, time.Hour)
	noLoginOnline913(t)
	a, _ := f.hub.EntityByCharacterID(f.aria)
	place := feed913(t)
	withRules934(t, zoneRule940("no-zerk", settings.RuleActionBerserk, a.Zone, ""))
	f.send(t, f.connA, OpBerserk, (&CharacterNameRequest{Name: "Aria"}).Encode())
	if p := f.read(t, f.connA, f.rA); p.Opcode != OpServiceLine || lineText934(t, p.Data) != ScopedBerserkLine {
		t.Fatalf("the line: %#04x % x", p.Opcode, p.Data)
	}
	p := f.read(t, f.connA, f.rA)
	r, err := DecodeBerserkResult(p.Data)
	if p.Opcode != OpBerserkResult || err != nil || r.Activated || r.Active || r.Gauge != berserk.Max || r.Code != RuleErrScoped || len(p.Data) != 8 {
		t.Fatalf("the reply %#04x % x (%+v)", p.Opcode, p.Data, r)
	}
	if zerk.Active(f.aria) || zerk.Charges(f.aria) != berserk.Orbs {
		t.Fatal("the refusal spent the orbs or went berserk")
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-zerk" || e.Action != settings.RuleActionBerserk ||
		e.Character != "Aria" || e.Message != ScopedBerserkLine || e.Zone != a.Zone {
		t.Fatalf("the event %+v", e)
	}
	// Out of scope: berserk, and Bram heard nothing of the refusal before.
	withRules934(t, zoneRule940("no-zerk", settings.RuleActionBerserk, "elsewhere", ""))
	f.goBerserk(t)
	if !zerk.Active(f.aria) {
		t.Fatal("not berserk out of scope")
	}
	// The reply without a code is the six bytes it always was.
	if got := (&BerserkResult{Activated: true, Gauge: 0, Active: true}).Encode(); len(got) != 6 {
		t.Fatalf("a reply without a code is %d bytes", len(got))
	}
}

// The trace: refused where the tracer stands, and where the one traced
// stands (the event names him), with the handler's silent {3, 0x4004} and
// the line; started out of scope.
func TestScoped940Trace(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	f := traceFixture(t)
	noLoginOnline913(t)
	jobState934(t, f.aria, f.bram)
	a, _ := f.hub.EntityByCharacterID(f.aria)
	refusal := ActionResult{Result: ActionResultError, Code: ActionErrRefused}

	place := feed913(t)
	withRules934(t, zoneRule940("no-trace", settings.RuleActionTrace, a.Zone, "No following here."))
	f.send(t, f.connA, OpCharacterActionRequest, encodeTraceRequest(uint32(f.bram)))
	if p := nextOp(t, f.connA, f.rA, OpServiceLine); lineText934(t, p.Data) != "No following here." {
		t.Fatalf("the line % x", p.Data)
	}
	expectResults(t, "in scope", actionResults(t, f.connA, f.rA, 1, time.Second), refusal)
	if _, ok := traces.running(f.aria); ok {
		t.Fatal("a refused trace runs")
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-trace" || e.Action != settings.RuleActionTrace ||
		e.Character != "Aria" || e.Subject != "" {
		t.Fatalf("the event %+v", e)
	}

	place = feed913(t)
	withRules934(t, `[{"id":"no-trace-in-a-suit","what":{"actions":["trace"]},"where":{"job_mode":true}}]`)
	jobStates.Store(f.aria, jobs.StateNone)
	jobStates.Store(f.bram, jobs.StateTrader)
	f.send(t, f.connA, OpCharacterActionRequest, encodeTraceRequest(uint32(f.bram)))
	if p := nextOp(t, f.connA, f.rA, OpServiceLine); lineText934(t, p.Data) != ScopedTraceLine {
		t.Fatalf("the line % x", p.Data)
	}
	expectResults(t, "the one traced in scope", actionResults(t, f.connA, f.rA, 1, time.Second), refusal)
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-trace-in-a-suit" || e.Subject != "Bram" {
		t.Fatalf("the event %+v", e)
	}
	jobStates.Store(f.bram, jobs.StateNone)
	f.send(t, f.connA, OpCharacterActionRequest, encodeTraceRequest(uint32(f.bram)))
	expectResults(t, "out of scope", actionResults(t, f.connA, f.rA, 1, time.Second), started)
}

// Riding: a ride's scroll refused in scope (the item's refusal, the scroll
// kept, nothing summoned); out of scope it is summoned and mounted. Off it
// (kept out), the mount is refused 12 in scope -- and a summon's own mount
// answers nothing --, and goes out of scope.
func TestScoped940Ride(t *testing.T) {
	rig := newCOSRig(t, 7)
	noLoginOnline913(t)
	me, _ := cosOwnerEntity(rig.charID)
	place := feed913(t)
	withRules934(t, zoneRule940("no-rides", settings.RuleActionRide, me.Zone, "Walk, please."))
	res, got := rig.use(fxTigerScroll)
	if res.Code != BlockedItemCode || res.Error != BlockedItemKey {
		t.Fatalf("the scroll in scope: %+v", res)
	}
	if rig.slot(fxTigerScroll).Quantity != 3 || len(cosWorld.owned(rig.charID)) != 0 || len(got[cos.OpCOSRideAck]) != 0 {
		t.Fatalf("the refused scroll spent %d or summoned %d", 3-rig.slot(fxTigerScroll).Quantity, len(cosWorld.owned(rig.charID)))
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-rides" || e.Action != settings.RuleActionRide ||
		e.Subject != "ITEM_COS_C_TIGER_SCROLL" || e.SubjectID != fxTigerScroll || e.Message != "Walk, please." {
		t.Fatalf("the event %+v", e)
	}

	withRules934(t, zoneRule940("no-rides", settings.RuleActionRide, "elsewhere", ""))
	res, got = rig.use(fxTigerScroll)
	if res.Error != "" || len(got[cos.OpCOSRideAck]) == 0 || riderMount(rig.charID) == nil {
		t.Fatalf("out of scope: %+v %x", res, got[cos.OpCOSRideAck])
	}
	tiger := riderMount(rig.charID)
	// Off, the ride kept out (a release's dismount leaves it).
	dismountCOS(rig.charID, tiger, true)
	rig.drain()

	place = feed913(t)
	withRules934(t, zoneRule940("no-mounts", settings.RuleActionRide, me.Zone, ""))
	rig.send(cos.OpCOSRide, cos.RideAck(0, true, tiger.uid)[5:])
	ack := rig.until(cos.OpCOSRideAck)
	if !bytes.Equal(ack.Data, cos.Refusal(ScopedRideCode)) || ScopedRideCode != 12 {
		t.Fatalf("the mount in scope: % x", ack.Data)
	}
	if riderMount(rig.charID) != nil {
		t.Fatal("mounted in scope")
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "no-mounts" || e.Subject != "COS_C_TIGER_5" || e.MessageKey != ScopedRideKey {
		t.Fatalf("the event %+v", e)
	}
	// A summon's own mount: refused, nothing sent.
	if code := mountCOS(context.Background(), nil, rig.charID, tiger, true); code != ScopedRideCode {
		t.Fatalf("the auto mount: %d", code)
	}
	if got := rig.drain(); len(got[cos.OpCOSRideAck]) != 0 {
		t.Fatalf("the auto mount answered %x", got[cos.OpCOSRideAck])
	}
	withRules934(t, zoneRule940("no-rides", settings.RuleActionRide, "elsewhere", ""))
	rig.send(cos.OpCOSRide, cos.RideAck(0, true, tiger.uid)[5:])
	if ack := rig.until(cos.OpCOSRideAck); ack.Data[0] != 1 || riderMount(rig.charID) != tiger {
		t.Fatalf("the mount out of scope: % x", ack.Data)
	}
}

// Restart and exit: each refused by its own action with {2, 0xf934} and its
// line, no countdown; the other mode still counts. A request while a count
// runs stays unanswered.
func TestScoped940Logout(t *testing.T) {
	f := setupLogoutTest(t)
	noLoginOnline913(t)
	withSettings(t, func(s *settings.Settings) { s.LogoutSeconds = 50 })
	a, _ := f.hub.EntityByCharacterID(f.ariaID)
	place := feed913(t)
	withRules934(t, zoneRule940("stay", settings.RuleActionExit, a.Zone, ""))
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	if got := serviceText(t, f, "A"); got != ScopedExitLine {
		t.Fatalf("the line %q", got)
	}
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, refused(RuleErrScoped)) {
		t.Fatalf("exit in scope: % x", got)
	}
	if loggingOut(f.ariaID) {
		t.Fatal("a refused exit counts")
	}
	if e := oneEvent913(t, place, RuleCodeScoped); e.Rule != "stay" || e.Action != settings.RuleActionExit {
		t.Fatalf("the event %+v", e)
	}
	// The restart is another action: it counts. An exit asked while it
	// counts is not answered (nor refused).
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeRestart})
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, []byte{1, 50, LogoutModeRestart}) {
		t.Fatalf("restart: % x", got)
	}
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	f.none(t, "A", proto.OpLogoutResponse)
	f.send(t, "A", OpLogoutCancel, nil)
	if got := f.next(t, "A", OpLogoutCancelResponse); !bytes.Equal(got, []byte{1}) {
		t.Fatalf("cancel: % x", got)
	}

	withRules934(t, zoneRule940("stay", settings.RuleActionRestart, a.Zone, "Not from here."))
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeRestart})
	if got := serviceText(t, f, "A"); got != "Not from here." {
		t.Fatalf("the restart's line %q", got)
	}
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, refused(RuleErrScoped)) {
		t.Fatalf("restart in scope: % x", got)
	}
	withRules934(t, zoneRule940("stay", settings.RuleActionExit, "elsewhere", ""))
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, []byte{1, 50, LogoutModeExit}) {
		t.Fatalf("exit out of scope: % x", got)
	}
	f.send(t, "A", OpLogoutCancel, nil)
	f.next(t, "A", OpLogoutCancelResponse)
}

// dropRig940 is a character with a stack and gold, the item ops served.
type dropRig940 struct {
	t      *testing.T
	conn   *bufio.Reader
	write  func(op uint16, data []byte)
	read   func() *proto.Packet
	inv    *inventory.MemStore
	chars  *character.MemStore
	ground *grounditem.Hub
	hub    *world.Hub
	id     int64
}

func newDropRig940(t *testing.T) *dropRig940 {
	t.Helper()
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if err := chars.AddGold(ctx, c.ID, 5000); err != nil {
		t.Fatal(err)
	}
	items := stubShopItems{
		100: {ID: 100, CodeName: "ITEM_TEST_DROP_940", MaxStack: 50, CanDrop: true, CanTrade: true, CanPick: true, TypeID1: 3, TypeID2: 3, TypeID3: 1},
	}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 100, 7); err != nil {
		t.Fatal(err)
	}
	hub := world.NewHub()
	ground := grounditem.NewHub()
	deps := ItemOpDeps{Hub: hub, Inv: inv, Items: items, Chars: chars, Ground: ground}
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, hub), ItemOpHandler(deps))
	addr, cleanup := startTestServer(t, handle)
	t.Cleanup(cleanup)
	conn := dialTestServer(t, addr)
	t.Cleanup(func() { conn.Close() })
	r := bufio.NewReader(conn)
	rig := &dropRig940{t: t, conn: r, inv: inv, chars: chars, ground: ground, hub: hub, id: c.ID}
	rig.read = func() *proto.Packet {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return p
	}
	rig.write = func(op uint16, data []byte) {
		t.Helper()
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	rig.write(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	if lr, err := DecodeLoginResult(rig.read().Data); err != nil || !lr.OK {
		t.Fatalf("login: %+v %v", lr, err)
	}
	rig.write(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	for rig.read().Opcode != OpEnterWorldResult {
	}
	return rig
}

// drop sends a 0x7034 and returns the service lines before its 0xB034, and
// the 0xB034's body.
func (rig *dropRig940) drop(body []byte) ([]string, []byte) {
	rig.t.Helper()
	rig.write(OpItemMove, body)
	var lines []string
	for {
		p := rig.read()
		switch p.Opcode {
		case OpItemMoveResult:
			return lines, p.Data
		case OpServiceLine:
			lines = append(lines, lineText934(rig.t, p.Data))
		}
	}
}

func (rig *dropRig940) gold() int64 {
	c, _ := rig.chars.GetByID(context.Background(), rig.id)
	return c.Gold
}

// Drops: an item and gold refused in scope with the drop's own refusal,
// nothing taken, nothing on the ground, the rule's message as a line and
// the events; out of scope both go down.
func TestScoped940Drop(t *testing.T) {
	rig := newDropRig940(t)
	noLoginOnline913(t)
	me, _ := rig.hub.EntityByCharacterID(rig.id)
	itemDrop := []byte{ItemMoveDropItem, ItemWireBagOffset}
	goldDrop := binary.LittleEndian.AppendUint64([]byte{ItemMoveDropGold}, 100)
	purse := rig.gold()

	place := feed913(t)
	withRules934(t, zoneRule940("clean-town", settings.RuleActionDrop, me.Zone, "Keep the town clean."))
	lines, got := rig.drop(itemDrop)
	if !bytes.Equal(got, EncodeItemFail(ScopedDropCode)) || ScopedDropCode != 0x1838 || len(lines) != 1 || lines[0] != "Keep the town clean." {
		t.Fatalf("the item in scope: % x %q", got, lines)
	}
	lines, got = rig.drop(goldDrop)
	if !bytes.Equal(got, EncodeItemFail(ScopedDropCode)) || len(lines) != 1 {
		t.Fatalf("the gold in scope: % x %q", got, lines)
	}
	if list, _ := rig.inv.List(context.Background(), rig.id); len(list) != 1 || list[0].Quantity != 7 {
		t.Fatalf("the bag after the refusals %+v", list)
	}
	if rig.gold() != purse || rig.ground.Count() != 0 {
		t.Fatalf("gold %d, %d on the ground", rig.gold(), rig.ground.Count())
	}
	evs := ruleEvents913(place, RuleCodeScoped)
	if len(evs) != 2 || evs[0].Action != settings.RuleActionDrop || evs[0].Subject != "ITEM_TEST_DROP_940" || evs[0].SubjectID != 100 ||
		evs[0].MessageKey != ScopedDropKey || evs[1].Subject != ScopedGoldSubject {
		t.Fatalf("the events %+v", evs)
	}

	withRules934(t, zoneRule940("clean-town", settings.RuleActionDrop, "elsewhere", ""))
	if lines, got := rig.drop(itemDrop); !bytes.Equal(got, EncodeDropItemResult(ItemWireBagOffset)) || len(lines) != 0 {
		t.Fatalf("the item out of scope: % x %q", got, lines)
	}
	if _, got := rig.drop(goldDrop); !bytes.Equal(got, EncodeDropGoldResult(100)) || rig.gold() != purse-100 {
		t.Fatalf("the gold out of scope: % x (gold %d)", got, rig.gold())
	}
}

// Alchemy: a start refused in scope on the operation's own reply, the
// line, nothing spent; a cancel is not refused; out of scope it runs.
func TestScoped940Alchemy(t *testing.T) {
	f := newAlchemyFixture(t, nil)
	noLoginOnline913(t)
	place := feed913(t)
	withRules934(t, zoneRule940("no-alchemy", settings.RuleActionAlchemy, "jangan", ""))
	req := &AlchemyRequest{Action: AlchemyActionStart, Op: AlchemyOpReinforce, Slots: []int{f.wire(alcSword), f.wire(alcElixir)}}
	if p := f.send(OpAlchemy, req.Encode()); p.Opcode != OpServiceLine || lineText934(t, p.Data) != ScopedAlchemyLine {
		t.Fatalf("the line %#04x % x", p.Opcode, p.Data)
	}
	if res := f.recvResult(true); res.OK || res.Code != RuleErrScoped {
		t.Fatalf("in scope: %+v", res)
	}
	if f.slot(alcElixir).Quantity != 5 || f.slot(alcSword).OptLevel != 0 {
		t.Fatal("the refusal spent the elixir or changed the sword")
	}
	stone := &AlchemyRequest{Action: AlchemyActionStart, Op: AlchemyOpMagic, Slots: []int{f.wire(alcSword), f.wire(alcStone)}}
	f.send(OpAlchemy, stone.Encode())
	if res := f.recvResult(false); res.OK || res.Code != RuleErrScoped {
		t.Fatalf("a magic stone in scope: %+v", res)
	}
	evs := ruleEvents913(place, RuleCodeScoped)
	if len(evs) != 2 || evs[0].Rule != "no-alchemy" || evs[0].Action != settings.RuleActionAlchemy || evs[0].Subject != "reinforce" ||
		evs[1].Subject != "magic_stone" {
		t.Fatalf("the events %+v", evs)
	}
	// A cancel with nothing pending: nothing, as ever (not a refusal).
	f.sendNo(OpAlchemy, (&AlchemyRequest{Action: AlchemyActionCancel}).Encode())

	withRules934(t, zoneRule940("no-alchemy", settings.RuleActionAlchemy, "elsewhere", ""))
	f.rng.vals = []int{0}
	if res := f.start(AlchemyOpReinforce, alcSword, alcElixir); !res.OK || !res.Success {
		t.Fatalf("out of scope: %+v", res)
	}
	if f.slot(alcElixir).Quantity != 4 {
		t.Fatal("the elixir was not spent out of scope")
	}
}

// With no rule none of the seven checks reads anything or refuses.
func TestScoped940NoRules(t *testing.T) {
	settings.Reset()
	t.Cleanup(settings.Reset)
	ctx := context.Background()
	me := world.Entity{CharacterID: 940001, Name: "Tia", Zone: "jangan"}
	if refuseScopedBerserk(ctx, nil, world.NewHub(), me.CharacterID) || refuseScopedTrace(ctx, nil, world.NewHub(), me, 1) ||
		refuseScopedRide(ctx, nil, me, nil) || refuseScopedRideSummon(ctx, nil, me, &refdata.Item{}) ||
		refuseScopedLogout(ctx, nil, me, LogoutModeExit) || refuseScopedLogout(ctx, nil, me, LogoutModeRestart) ||
		refuseScopedDrop(ctx, nil, me, ScopedGoldSubject, 0) || refuseScopedAlchemy(ctx, nil, me, alchemyOpName(AlchemyOpReinforce)) {
		t.Fatal("refused with no rule")
	}
	// A rule everywhere refuses each, and a mode that is neither exit nor
	// restart is never refused.
	withRules934(t, `[{"id":"all","what":{"actions":["berserk","trace","ride","restart","exit","drop","alchemy"]}}]`)
	if !refuseScopedLogout(ctx, nil, me, LogoutModeExit) || !refuseScopedLogout(ctx, nil, me, LogoutModeRestart) ||
		refuseScopedLogout(ctx, nil, me, 9) || !refuseScopedDrop(ctx, nil, me, ScopedGoldSubject, 0) ||
		!refuseScopedAlchemy(ctx, nil, me, alchemyOpName(AlchemyOpAttr)) || !refuseScopedRide(ctx, nil, me, nil) {
		t.Fatal("a rule everywhere did not refuse")
	}
}
