package session

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// fortressAt sets the timetable and its clock for one test.
func fortressAt(t *testing.T, clock string) func(string) {
	t.Helper()
	s, err := siege.ParseSchedule(siege.DefaultTimes)
	if err != nil {
		t.Fatal(err)
	}
	set := func(clock string) {
		now, err := time.ParseInLocation("2006-01-02 15:04", "2026-03-02 "+clock, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		fortressNow = func() time.Time { return now }
	}
	set(clock)
	fortressTimes.Store(s)
	t.Cleanup(func() { fortressTimes.Store(nil); fortressNow = time.Now })
	return set
}

func TestFortress1055SignUp(t *testing.T) {
	f := startFortress1055(t)
	clock := fortressAt(t, "10:00")
	ctx := context.Background()
	official := npcAt(9, 100, 0, npcspawn.FromNest)
	official.Code = "NPC_CH_FORTRESS_OFFICIAL"
	official.Flags, official.Interact = npcspawn.FlagInteractions, []byte{siege.OfficialInteraction}
	installNPCsForTest(t, official)
	*f.store = *siege.NewMemStore()
	refused := func(what string, got []byte, cmd byte, code uint16) {
		t.Helper()
		if w := siege.EncodeRefusal(cmd, code); !bytes.Equal(got, w) {
			t.Errorf("%s: % x, want % x", what, got, w)
		}
	}
	sign := func(id uint32, union byte) []byte {
		t.Helper()
		return f.ask(t, f.connA, f.rA, official.UID, siege.CmdRequest, id, union)
	}
	leave := func(id uint32) []byte {
		t.Helper()
		return f.ask(t, f.connA, f.rA, official.UID, siege.CmdUnrequest, id, 0)
	}
	refused("a stranger's sign-up", f.ask(t, f.connB, f.rB, official.UID, siege.CmdRequest, 1, 0), siege.CmdRequest, siege.ErrNotInGuild)
	refused("a stranger's question", f.ask(t, f.connB, f.rB, official.UID, siege.CmdRequestInfo, 1), siege.CmdRequestInfo, siege.ErrNotInGuild)
	refused("no such fortress", sign(2, 0), siege.CmdRequest, siege.ErrNotFound)
	refused("another official's fortress", sign(3, 0), siege.CmdRequest, siege.ErrRequestElsewhere)
	refused("beside a union nobody has", sign(1, 1), siege.CmdRequest, siege.ErrWrongAlliance)
	refused("a level 1 guild", sign(1, 0), siege.CmdRequest, siege.ErrGuildLevelTooLow)
	refused("nothing to withdraw", leave(1), siege.CmdUnrequest, siege.ErrNoRequest)

	// The rules after the guild's size are asked of signUp with a guild that
	// has it.
	g := *guildOfCharacter(ctx, f.aria)
	g.Level = 3
	for len(g.Members) < siege.MinGuildMembers {
		g.Members = append(g.Members, g.Members[0])
	}
	rt := fortressRT.Load()
	fee := int64(500_000)
	c, _ := f.chars.GetByID(ctx, f.aria)
	if err := f.chars.DeductGold(ctx, f.aria, c.Gold); err != nil {
		t.Fatal(err)
	}
	want := siege.Request{Fortress: 6, GuildID: g.ID}
	if _, code := rt.signUp(ctx, &g, f.aria, official.Code, want); code != siege.ErrNotEnoughMoney {
		t.Errorf("no gold: %#x", code)
	}
	if err := f.chars.AddGold(ctx, f.aria, fee+7); err != nil {
		t.Fatal(err)
	}
	if got, code := rt.signUp(ctx, &g, f.aria, official.Code, siege.Request{Fortress: 6}); code != 0 || got != want {
		t.Fatalf("signing up: %+v, %#x", got, code)
	}
	if c, _ := f.chars.GetByID(ctx, f.aria); c.Gold != 7 {
		t.Errorf("gold after the fee: %d, want 7", c.Gold)
	}
	if err := f.chars.AddGold(ctx, f.aria, 10*fee); err != nil {
		t.Fatal(err)
	}
	if _, code := rt.signUp(ctx, &g, f.aria, official.Code, siege.Request{Fortress: 1}); code != siege.ErrAlreadyApplied {
		t.Errorf("a second sign-up: %#x", code)
	}
	info := f.ask(t, f.connA, f.rA, official.UID, siege.CmdRequestInfo, 1)
	if w := fortressTimes.Load().EncodeRequestInfo(fortressNow(), &want); !bytes.Equal(info, w) {
		t.Errorf("info % x, want % x", info, w)
	}
	refused("withdrawing from another", leave(1), siege.CmdUnrequest, siege.ErrNotFound)
	clock("12:00")
	refused("withdrawing too late", leave(6), siege.CmdUnrequest, siege.ErrRequestClosed)
	refused("signing up too late", sign(6, 0), siege.CmdRequest, siege.ErrRequestClosed)
	clock("11:59")
	if got := leave(6); !bytes.Equal(got, []byte{siege.CmdUnrequest, 1, 6, 0, 0, 0, 0}) {
		t.Errorf("withdrawing: % x", got)
	}
	if got := nextOp(t, f.connA, f.rA, siege.OpInfo).Data; !bytes.Equal(got, []byte{siege.InfoRequestRemoved, 6, 0, 0, 0, 0}) {
		t.Errorf("the guild is told % x", got)
	}
	if all, _ := f.store.Requests(ctx); len(all) != 0 {
		t.Errorf("sign-ups left: %v", all)
	}
	// The guild that holds a fortress cannot attack another.
	*f.store = *siege.NewMemStore(siege.Fortress{ID: 1, GuildID: g.ID})
	refused("a holder", sign(6, 0), siege.CmdRequest, siege.ErrAlreadyPossessFort)
}

func TestFortress1055Clock(t *testing.T) {
	f := startFortress1055(t)
	clock := fortressAt(t, "23:59")
	ctx := context.Background()
	if err := f.store.AddRequest(ctx, siege.Request{Fortress: 1, GuildID: 99}); err != nil {
		t.Fatal(err)
	}
	c := &fortressClock{}
	c.start(ctx)
	if all, _ := f.store.Requests(ctx); len(all) != 0 {
		t.Errorf("sign-ups of a war long over stay: %v", all)
	}
	for _, step := range []struct {
		clock string
		kinds []byte
	}{{"0:00", []byte{siege.InfoRequestStart}}, {"12:00", []byte{siege.InfoRequestEnd}},
		{"13:30", []byte{siege.InfoWarStart}}, {"15:30", []byte{siege.InfoWarEnd}}} {
		clock(step.clock)
		if step.clock == "13:30" {
			if err := f.store.AddRequest(ctx, siege.Request{Fortress: 1, GuildID: 99}); err != nil {
				t.Fatal(err)
			}
		}
		c.tick(ctx)
		c.tick(ctx)
		got := nextOp(t, f.connA, f.rA, siege.OpInfo).Data
		for step.clock == "15:30" && !bytes.Equal(got, step.kinds) {
			got = nextOp(t, f.connA, f.rA, siege.OpInfo).Data // the list the war's start sends
		}
		if !bytes.Equal(got, step.kinds) {
			t.Errorf("%s: news % x, want % x", step.clock, got, step.kinds)
		}
	}
	if all, _ := f.store.Requests(ctx); len(all) != 0 {
		t.Errorf("after the war: %v", all)
	}
}
