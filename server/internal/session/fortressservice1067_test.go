package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skilljob"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
)

type blessingRows struct {
	SkillRefStore
	rows map[int64]*refdata.Skill
}

func (b blessingRows) GetSkill(_ context.Context, id int64) (*refdata.Skill, error) {
	return b.rows[id], nil
}

// Aria's guild holds fortress 1 with a blessing and a cave.
func startService1067(t *testing.T) *fortress1055 {
	f := startFortress1055(t)
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		tabs[gameworld.TableWorld].Append("61", "INS_SIEGE_DUNGEON", "1", "8", "1", "8", "4", "0", "1200000", "1200000", "G61")
		tabs[gameworld.TableRegion].Append("61", "32484")
		tabs[gameworld.TableStartPos].Append("61", "32484", "1063", "693", "1125", "0")
	}
	mgr := gameworld.NewManager(gameworld.ManagerConfig{Ref: gwRef(t), Clock: gameworld.NewFakeClock(time.Now()), Hooks: SessionWorldHooks()})
	gwRefExtra = nil
	mgr.AttachOpenWorld(f.hub, combat.NewHub(), grounditem.NewHub())
	SetGameWorlds(mgr)
	SetGameWorldDeps(GameWorldDeps{Chars: f.chars, Equipment: equipment.NewMemStore(inventory.NewMemStore(nil)), Timed: timedjob.NewMemStore(), Instances: gameworld.NewMemCharStore()})
	oldRefs, oldJobs, oldTimes := skillJobRefs.Load(), skillJobs.Load(), fortressTimes.Load()
	skillJobRefs.Store(&skillRefHolder{r: blessingRows{rows: map[int64]*refdata.Skill{
		900: {ID: 900, GroupID: 9, ActionKind: 3, Cbuf: true, DuraMs: 1800000, ReuseDelayMs: 3600000}}}})
	SetSkillJobStore(skilljob.NewMemStore())
	fortressTimes.Store(nil)
	fortressStanding.Store(&fortressField{hub: f.hub, monsters: combat.NewHub(), battles: map[int64]*siege.Battle{},
		blessings: map[int64]siege.Blessing{1: {ID: 1, Fortress: 1, Skill: 900, Gold: 300, GP: 5}, 2: {ID: 2, Fortress: 3, Skill: 900}, 3: {ID: 3, Fortress: 1, Skill: 901}},
		caves:     map[int64]siege.Cave{1: {Fortress: 1, World: 61, PerDay: 2, Gold: 200, GP: 3}}})
	t.Cleanup(func() {
		for _, w := range mgr.List() {
			if !w.Open() {
				w.CloseAsync(gameworld.CloseManual)
			}
		}
		SetGameWorlds(nil)
		SetGameWorldDeps(GameWorldDeps{})
		fortressStanding.Store(nil)
		skillJobRefs.Store(oldRefs)
		skillJobs.Store(oldJobs)
		fortressTimes.Store(oldTimes)
	})
	return f
}

func (f *fortress1055) worth(t *testing.T) (gold, gp int64) {
	t.Helper()
	c, err := f.chars.GetByID(context.Background(), f.aria)
	if err != nil {
		t.Fatal(err)
	}
	return c.Gold, int64(guildOfCharacter(context.Background(), f.aria).GatheredSP)
}

func (f *fortress1055) give(t *testing.T, gold, gp int64) {
	t.Helper()
	ctx := context.Background()
	have, points := f.worth(t)
	if err := f.chars.AddGold(ctx, f.aria, gold-have); err != nil {
		t.Fatal(err)
	}
	if gp > points {
		if err := guildOps.Load().guilds.AddPoints(ctx, guildOfCharacter(ctx, f.aria).ID, f.aria, int(gp-points)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFortressBlessing1067(t *testing.T) {
	f := startService1067(t)
	ctx := context.Background()
	aria := func(what string, fortress, blessing uint32, want []byte) {
		t.Helper()
		if got := f.ask(t, f.connA, f.rA, f.npc, siege.CmdBless, fortress, binary.LittleEndian.AppendUint32(nil, blessing)...); !bytes.Equal(got, want) {
			t.Errorf("%s: % x, want % x", what, got, want)
		}
	}
	no := func(code uint16) []byte { return siege.EncodeRefusal(siege.CmdBless, code) }
	if got := f.ask(t, f.connB, f.rB, f.npc, siege.CmdBless, 1, 1, 0, 0, 0); !bytes.Equal(got, no(siege.ErrNotInGuild)) {
		t.Errorf("without a guild: % x", got)
	}
	f.give(t, 299, 5)
	aria("a fortress nobody holds", 3, 2, no(siege.ErrNotOwner))
	aria("no such blessing", 1, 9, no(siege.ErrBlessingUnknown))
	aria("another fortress's", 1, 2, no(siege.ErrNotFound))
	aria("one without its skill", 1, 3, no(siege.ErrBlessingFailed))
	aria("too little gold", 1, 1, no(siege.ErrNotEnoughMoney))
	f.give(t, 700, 5)
	aria("blessed", 1, 1, []byte{siege.CmdBless, 1})
	if gold, gp := f.worth(t); gold != 400 || gp != 0 || !hasBuffOf(f.aria, 900) {
		t.Errorf("after it: gold %d, GP %d, buff %v", gold, gp, hasBuffOf(f.aria, 900))
	}
	if jobs, _ := jobStore().List(ctx, f.aria); len(jobs) != 1 || jobs[0].SkillID != 900 {
		t.Errorf("a relog would lose it: %+v", jobs)
	}
	aria("again at once", 1, 1, no(siege.ErrBlessingWait))
	st := gameWorldDeps().Timed
	jobs, _ := st.List(ctx, f.aria)
	if len(jobs) != 1 {
		t.Fatalf("the wait: %+v", jobs)
	}
	jobs[0].End = time.Now()
	if err := st.Put(ctx, jobs[0]); err != nil {
		t.Fatal(err)
	}
	aria("while it is on", 1, 1, no(siege.ErrBlessed))
	buffBooks.EndAll(f.aria)
	aria("too few points", 1, 1, no(siege.ErrNotEnoughGP))
}

func TestFortressCave1067(t *testing.T) {
	f := startService1067(t)
	ctx := context.Background()
	aria := func(what string, cmd byte, want []byte) {
		t.Helper()
		if got := f.ask(t, f.connA, f.rA, f.npc, cmd, 1); !bytes.Equal(got, want) {
			t.Errorf("%s: % x, want % x", what, got, want)
		}
	}
	no := siege.EncodeRefusal
	const info, open, enter = siege.CmdCaveInfo, siege.CmdCaveOpen, siege.CmdCaveEnter
	news := func(kind byte) {
		t.Helper()
		for {
			if d := nextOp(t, f.connA, f.rA, siege.OpInfo).Data; d[0] == kind {
				return
			}
		}
	}
	if got := f.ask(t, f.connB, f.rB, f.npc, info, 1); !bytes.Equal(got, no(info, siege.ErrNotInGuild)) {
		t.Errorf("without a guild: % x", got)
	}
	aria("none open", info, siege.EncodeCaveInfo(0, false, 0, false))
	aria("into none", enter, no(enter, siege.ErrCaveShut))
	now := time.Now()
	s, err := siege.ParseSchedule(now.Add(2*time.Hour).Format("15:04") + "-" + now.Add(3*time.Hour).Format("15:04") + " " +
		now.Add(10*time.Minute).Format("15:04") + "-" + now.Add(time.Hour).Format("15:04"))
	if err == nil {
		fortressTimes.Store(s)
		aria("just before the war", open, no(open, siege.ErrCaveNotNow))
		fortressTimes.Store(nil)
	}
	f.send(t, f.connA, siege.OpCommand, append(binary.LittleEndian.AppendUint32(nil, f.npc), open, 1, 0, 0, 0))
	news(siege.InfoCaveOpened)
	if got := nextOp(t, f.connA, f.rA, siege.ResponseOpcode).Data; !bytes.Equal(got, []byte{open, 1}) {
		t.Errorf("opened: % x", got)
	}
	aria("open already", open, no(open, siege.ErrCaveOpen))
	aria("the open one", info, siege.EncodeCaveInfo(1, true, 0, false))
	f.give(t, 199, 3)
	aria("too little gold", enter, no(enter, siege.ErrNotEnoughMoney))
	f.give(t, 500, 3)

	rt := fortressRT.Load()
	e, _ := f.hub.FindByName("Aria")
	if _, code := rt.cave(ctx, e.Session, e, enter, 1); code != 0 {
		t.Fatalf("entering: %#x", code)
	}
	w := rt.caves.of(1).w
	in, ok := w.Hub.EntityByCharacterID(f.aria)
	if gold, gp := f.worth(t); !ok || gold != 300 || gp != 0 {
		t.Fatalf("inside %v, gold %d, GP %d", ok, gold, gp)
	}
	guilds := guildOps.Load().guilds
	allies, err := guilds.Create(ctx, "Allies", f.bram, "Bram")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := f.hub.FindByName("Bram")
	if _, code := rt.cave(ctx, b.Session, b, info, 1); code != siege.ErrNotHolders {
		t.Errorf("another guild's: %#x", code)
	}
	if _, err := guilds.(guild.UnionStore).JoinUnion(ctx, allies.ID, guildOfCharacter(ctx, f.aria).ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := rt.cave(ctx, b.Session, b, info, 1); !bytes.Equal(got, siege.EncodeCaveInfo(1, true, 1, false)) {
		t.Errorf("an ally sees % x", got)
	}
	if _, code := rt.cave(ctx, b.Session, b, open, 1); code != siege.ErrNotOwner {
		t.Errorf("an ally opening: %#x", code)
	}
	if _, code := rt.cave(ctx, b.Session, b, enter, 1); code != siege.ErrCaveFull {
		t.Errorf("into a full one: %#x", code)
	}
	if code := rt.leaveCave(ctx, in.Session, in); code != 0 {
		t.Fatalf("leaving: %#x", code)
	}
	if e, ok = f.hub.EntityByCharacterID(f.aria); !ok || e.Zone != "jangan" {
		t.Fatalf("not back: %v %q", ok, e.Zone)
	}
	if got, _ := rt.cave(ctx, e.Session, e, info, 1); !bytes.Equal(got, siege.EncodeCaveInfo(1, true, 0, true)) {
		t.Errorf("after leaving: % x", got)
	}
	if err := f.chars.AddGold(ctx, f.bram, 1000); err != nil {
		t.Fatal(err)
	}
	if err := guilds.AddPoints(ctx, allies.ID, f.bram, 3); err != nil {
		t.Fatal(err)
	}
	if _, code := rt.cave(ctx, b.Session, b, enter, 1); code != 0 {
		t.Errorf("an ally's way in: %#x", code)
	}
	if left := guildOfCharacter(ctx, f.bram).GatheredSP; left != 0 {
		t.Errorf("the ally's guild has %d points left", left)
	}
	if in, ok := w.Hub.EntityByCharacterID(f.bram); !ok || rt.leaveCave(ctx, in.Session, in) != 0 {
		t.Fatalf("the ally inside %v", ok)
	}
	if _, code := rt.cave(ctx, e.Session, e, enter, 1); code != 0 {
		t.Errorf("back in for nothing: %#x", code)
	}
	w.CloseAsync(gameworld.CloseManual)
	news(siege.InfoCaveClosed)
	e, _ = f.hub.EntityByCharacterID(f.aria)
	if _, code := rt.cave(ctx, e.Session, e, open, 1); code != 0 {
		t.Errorf("the day's second: %#x", code)
	}
	rt.caves.of(1).w.CloseAsync(gameworld.CloseManual)
	news(siege.InfoCaveClosed)
	if _, code := rt.cave(ctx, e.Session, e, open, 1); code != siege.ErrCaveSpent {
		t.Errorf("a third: %#x", code)
	}
}
