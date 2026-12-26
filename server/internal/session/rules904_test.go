package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// Round 904: the server's own rules (serverrules.go, internal/settings).

// withSettings sets the live settings for one test and puts the defaults
// and the delays' memory back after it.
func withSettings(t *testing.T, fn func(*settings.Settings)) {
	t.Helper()
	forgetActions() // an earlier test's stall or logout, by the same id
	if _, err := settings.Update(fn); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		settings.Reset()
		forgetActions()
		ruleClock = time.Now
	})
}

// forgetActions drops everything kept for the delays.
func forgetActions() {
	lastActions.mu.Lock()
	lastActions.m = map[int64]*[actionCount]time.Time{}
	lastActions.mu.Unlock()
}

// serviceText reads the next OpServiceLine's text.
func serviceText(t *testing.T, f *tradeTestFixture, who string) string {
	t.Helper()
	b := f.next(t, who, OpServiceLine)
	if len(b) < 2 {
		t.Fatalf("service line % x", b)
	}
	n := int(binary.LittleEndian.Uint16(b))
	return string(b[2 : 2+n])
}

func refused(code uint16) []byte { return append([]byte{2}, u16(code)...) }

// TestRules904Defaults: nothing set is today's behaviour (the existing
// exchange, stall, chat and party suites run under these defaults).
func TestRules904Defaults(t *testing.T) {
	d := settings.Default()
	if d.PartyCreateMinLevel != party.MinCreatorLevel {
		t.Fatalf("party creator level %d, the engine's is %d", d.PartyCreateMinLevel, party.MinCreatorLevel)
	}
	if d.MaxPlus != alchemy.MaxPlus {
		t.Fatalf("max plus %d, the engine's is %d", d.MaxPlus, alchemy.MaxPlus)
	}
	if belowLevel(1, 0) || actionWait(1, actionExchange) != 0 {
		t.Fatal("a rule is on with nothing set")
	}
}

// TestRules904ExchangeLevelBothSides: below the minimum the asker is refused
// (its own line), an asked character below it refuses the asker too (the
// other's name), and at the minimum the request goes through.
func TestRules904ExchangeLevelBothSides(t *testing.T) {
	f := setupTradeTest(t)
	withSettings(t, func(s *settings.Settings) { s.ExchangeMinLevel = 3 })
	ask := func() {
		f.send(t, "A", OpExchangeRequest, binary.LittleEndian.AppendUint32(nil, uint32(f.bramID)))
	}
	ask()
	if got := serviceText(t, f, "A"); got != "You must be level 3 or higher to exchange." {
		t.Fatalf("asker's line %q", got)
	}
	if got := f.next(t, "A", OpExchangeRequestResult); !bytes.Equal(got, refused(RuleErrLevel)) {
		t.Fatalf("asker below: % x", got)
	}
	f.none(t, "B", OpRequestBox)
	f.hub.SetLevel(f.ariaID, 3)
	ask()
	if got := serviceText(t, f, "A"); got != "Bram must be level 3 or higher to exchange." {
		t.Fatalf("asked below: %q", got)
	}
	f.next(t, "A", OpExchangeRequestResult)
	f.none(t, "B", OpRequestBox)
	f.hub.SetLevel(f.bramID, 4)
	requestTrade(t, f)
}

// TestRules904ExchangeDelay: a second request inside the delay is refused
// with the seconds left; once it has passed the request is taken.
func TestRules904ExchangeDelay(t *testing.T) {
	f := setupTradeTest(t)
	now := time.Now()
	withSettings(t, func(s *settings.Settings) { s.ExchangeDelay = 30 * time.Second })
	ruleClock = func() time.Time { return now }
	requestTrade(t, f)
	f.send(t, "A", OpExchangeCancel, nil)
	f.next(t, "A", OpExchangeCancelResult)
	now = now.Add(10 * time.Second)
	f.send(t, "A", OpExchangeRequest, binary.LittleEndian.AppendUint32(nil, uint32(f.bramID)))
	if got := serviceText(t, f, "A"); got != "You can request an exchange again in 20 seconds." {
		t.Fatalf("delay line %q", got)
	}
	if got := f.next(t, "A", OpExchangeRequestResult); !bytes.Equal(got, refused(RuleErrDelay)) {
		t.Fatalf("inside the delay: % x", got)
	}
	now = now.Add(20 * time.Second)
	requestTrade(t, f)
}

// TestRules904StallLevelAndDelay: the stall's level minimum and delay.
func TestRules904StallLevelAndDelay(t *testing.T) {
	f := setupStallTest(t)
	now := time.Now()
	withSettings(t, func(s *settings.Settings) { s.StallMinLevel = 2; s.StallDelay = time.Minute })
	ruleClock = func() time.Time { return now }
	f.send(t, "A", OpStallOpen, stallStr("Aria's stall"))
	if got := serviceText(t, f.tradeTestFixture, "A"); got != "You must be level 2 or higher to open a stall." {
		t.Fatalf("level line %q", got)
	}
	if got := f.next(t, "A", OpStallOpenResult); !bytes.Equal(got, refused(RuleErrLevel)) {
		t.Fatalf("below: % x", got)
	}
	f.none(t, "B", OpStallAppear)
	f.hub.SetLevel(f.ariaID, 2)
	f.openStall(t)
	f.send(t, "A", OpStallClose, nil)
	f.next(t, "A", OpStallCloseResult)
	now = now.Add(59 * time.Second)
	f.send(t, "A", OpStallOpen, stallStr("Aria's stall"))
	if got := serviceText(t, f.tradeTestFixture, "A"); got != "You can open a stall again in 1 second." {
		t.Fatalf("delay line %q", got)
	}
	if got := f.next(t, "A", OpStallOpenResult); !bytes.Equal(got, refused(RuleErrDelay)) {
		t.Fatalf("inside the delay: % x", got)
	}
	now = now.Add(time.Second)
	f.openStall(t)
}

// TestRules904GlobalChat: the global's level minimum (the item-use refusal's
// code, nothing spent, nobody hears it) and its delay.
func TestRules904GlobalChat(t *testing.T) {
	w := newChatWorld(t)
	ctx := context.Background()
	id := ec(w, "Aria")
	if err := w.inv.AddItem(ctx, id, globalItemID, 5); err != nil {
		t.Fatal(err)
	}
	// held is the global items Aria has; slotNow one slot holding them.
	held := func() (n int) {
		slots, _ := w.inv.List(ctx, id)
		for _, s := range slots {
			if s.ItemID == globalItemID {
				n += s.Quantity
			}
		}
		return n
	}
	slotNow := func() int32 {
		slots, _ := w.inv.List(ctx, id)
		for _, s := range slots {
			if s.ItemID == globalItemID && s.Quantity > 0 {
				return int32(s.Index)
			}
		}
		t.Fatal("no global item left")
		return 0
	}
	slot := slotNow()
	now := time.Now()
	withSettings(t, func(s *settings.Settings) { s.GlobalChatMinLevel = 2; s.GlobalChatDelay = 10 * time.Second })
	ruleClock = func() time.Time { return now }
	w.a.send(OpChatGlobal, (&ChatGlobalRequest{InventorySlot: slot, Message: "hi"}).Encode())
	if r := w.a.result(); r.OK || r.Code != ChatErrLevelTooLow {
		t.Fatalf("below the level: %+v", r)
	}
	w.b.none(OpChatUpdate)
	w.hub.SetLevel(id, 2)
	w.a.send(OpChatGlobal, (&ChatGlobalRequest{InventorySlot: slot, Message: "hi"}).Encode())
	w.b.update()
	if r := w.a.result(); !r.OK {
		t.Fatalf("at the level: %+v", r)
	}
	now = now.Add(4 * time.Second)
	slot = slotNow()
	w.a.send(OpChatGlobal, (&ChatGlobalRequest{InventorySlot: slot, Message: "again"}).Encode())
	line := w.a.next(OpServiceLine).Data
	if !strings.Contains(string(line), "send a global message again in 6 seconds") {
		t.Fatalf("delay line %q", line)
	}
	if r := w.a.result(); r.OK || r.Code != RuleErrDelay {
		t.Fatalf("inside the delay: %+v", r)
	}
	w.b.none(OpChatUpdate)
	if n := held(); n != 4 {
		t.Fatalf("items left %d, want 4: a refusal spent one", n)
	}
	now = now.Add(6 * time.Second)
	w.a.send(OpChatGlobal, (&ChatGlobalRequest{InventorySlot: slot, Message: "again"}).Encode())
	w.b.update()
	if r := w.a.result(); !r.OK {
		t.Fatalf("after the delay: %+v", r)
	}
}

// TestRules904PartyMatchLevel: below the minimum an entry is refused 0x2c0a
// (in a party or not) and a join 0x2c1e; the creator level is a setting
// whose default is the engine's 5.
func TestRules904PartyMatchLevel(t *testing.T) {
	w, _ := newMatchWorld(t) // Aria 10, the rest 7
	withSettings(t, func(s *settings.Settings) { s.PartyMatchMinLevel = 8 })
	w.c["Bram"].send(party.OpMatchRegister, matchEntry(0, 1, 110, 0, "t"))
	if c := refusal(t, w.c["Bram"], party.OpMatchRegAck); c != party.CodeTooLowCreator {
		t.Fatalf("register below: %#x", c)
	}
	e := register(t, w, "Aria", party.PurposeHunting, 1, 110, 0)
	w.c["Bram"].send(party.OpMatchJoin, party.EncodeTarget(e.Number))
	if c := refusal(t, w.c["Bram"], party.OpMatchJoinAck); c != party.CodeJoinLevel {
		t.Fatalf("join below: %#x", c)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.PartyMatchMinLevel = 7 }); err != nil {
		t.Fatal(err)
	}
	request(t, w, "Bram", "Aria", e.Number)

	// The creator level: the engine's 5 refuses Eli at 4; 1 lets him.
	w.hub.SetLevel(w.ids["Eli"], 4)
	w.c["Eli"].send(party.OpMatchRegister, matchEntry(0, 1, 110, 0, "t"))
	if c := refusal(t, w.c["Eli"], party.OpMatchRegAck); c != party.CodeTooLowCreator {
		t.Fatalf("level 4 at the default: %#x", c)
	}
	if _, err := settings.Update(func(s *settings.Settings) { s.PartyMatchMinLevel = 0; s.PartyCreateMinLevel = 1 }); err != nil {
		t.Fatal(err)
	}
	register(t, w, "Eli", 0, 1, 110, 0)
}

// TestRules904MaxPlus: the reinforce slot refuses an item at the operator's
// highest plus with the engine's own code, and takes one below it.
func TestRules904MaxPlus(t *testing.T) {
	sword := &refdata.Item{ID: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6}
	if !isEquipment(sword) {
		t.Fatal("the test item is not equipment")
	}
	if _, code := alchemyLoadSlot(AlchemyOpReinforce, sword, &inventory.Slot{OptLevel: 249}); code != alchemy.Success {
		t.Fatalf("+249 at the default: %#x", code)
	}
	if _, code := alchemyLoadSlot(AlchemyOpReinforce, sword, &inventory.Slot{OptLevel: 250}); code != alchemy.ErrTargetCannotBeReinforced {
		t.Fatalf("+250 at the default: %#x", code)
	}
	withSettings(t, func(s *settings.Settings) { s.MaxPlus = 12 })
	if _, code := alchemyLoadSlot(AlchemyOpReinforce, sword, &inventory.Slot{OptLevel: 11}); code != alchemy.Success {
		t.Fatalf("+11 under 12: %#x", code)
	}
	if _, code := alchemyLoadSlot(AlchemyOpReinforce, sword, &inventory.Slot{OptLevel: 12}); code != alchemy.ErrTargetCannotBeReinforced {
		t.Fatalf("+12 at 12: %#x", code)
	}
}

// TestRules904WaitLine rounds up and says "second" for one.
func TestRules904WaitLine(t *testing.T) {
	if got := waitLine(actionStall, 1500*time.Millisecond); got != "You can open a stall again in 2 seconds." {
		t.Fatal(got)
	}
	if got := waitLine(actionExchange, time.Millisecond); got != "You can request an exchange again in 1 second." {
		t.Fatal(got)
	}
}
