package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skilljob"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
)

// Round 1100: a premium comes and goes as one (premiumset.go). The rows are
// synthetic, with a premium's shape.
const (
	tidPremium    = 9301 // a premium: Gold Time, daily scroll, buff, stall
	tidGoldTime   = 9302
	tidDaily      = 9303
	tidBooth      = 9304
	tidPremRemove = 9305
	tidPackage    = 9306 // a package: the same without a Gold Time
	tidSpeed      = 9307 // an item with a bound skill, no composite
	sidPremium    = 9401
	sidPackage    = 9402
	sidSpeed      = 9403
)

type premiumFixture struct {
	*svcFixture
	keeper *CompositeKeeper
	jobs   *timedjob.MemStore
	refs   *refdata.MemStore
}

func setupPremium(t *testing.T) *premiumFixture {
	t.Helper()
	f := setupService(t)
	ctx := context.Background()
	refs := serviceRT.Load().Items.(*refdata.MemStore)
	row := func(id int64, code string, t3, t4 int, desc string) refdata.Item {
		return refdata.Item{ID: id, CodeName: code, TypeID1: 3, TypeID2: 3, TypeID3: t3, TypeID4: t4, MaxStack: 1, CanUse: true, CompositeDesc: desc}
	}
	const parts = "[UIL1:ITEM_T_DAILY, A, 86400, 1],[BFI1:ITEM_T_BOOTH,A,2419200]"
	prem := row(tidPremium, "ITEM_T_GOLD_SCROLL", 13, 14, "[UIU1:ITEM_T_GOLDTIME],"+parts+",[USU1:SKILL_MALL_PRE_T_01]")
	pack := row(tidPackage, "ITEM_T_EXPERT_PACKAGE", 13, 14, "[UIL1:ITEM_T_DAILY, A, 86400, 1],[USU1:SKILL_MALL_PRE_T_02]")
	prem.RestoreHP, pack.RestoreHP = 2419200, 2419200
	gold := row(tidGoldTime, "ITEM_T_GOLDTIME", 13, 4, "")
	gold.Param1, gold.ReinforceRate2, gold.ReinforceRate3, gold.Param5 = 2419200, 10800000, 50, 50
	if err := refs.ImportItems(ctx, []refdata.Item{prem, pack, gold, row(tidDaily, "ITEM_T_DAILY", 13, 6, ""),
		row(tidBooth, "ITEM_T_BOOTH", 3, 4, ""), row(tidPremRemove, "ITEM_REMOVEPREM", 3, 1, ""), row(tidSpeed, "ITEM_T_SPEED", 13, 1, "")}); err != nil {
		t.Fatal(err)
	}
	sk := func(id int64, code string) refdata.Skill {
		return refdata.Skill{ID: id, GroupID: id, BasicLevel: 1, BasicCode: code, DuraMs: 2419200 * 1000 / 4}
	}
	if err := refs.ImportSkills(ctx, []refdata.Skill{sk(sidPremium, "SKILL_MALL_PRE_T_01"), sk(sidPackage, "SKILL_MALL_PRE_T_02"),
		sk(sidSpeed, "SKILL_T_SPEED")}); err != nil {
		t.Fatal(err)
	}
	p := &premiumFixture{svcFixture: f, keeper: NewCompositeKeeper(), jobs: timedjob.NewMemStore(), refs: refs}
	p.keeper.SetStore(p.jobs)
	p.keeper.SetItems(refs)
	saved, savedKeeper, savedRefs := goldTimes.deps.Load(), compositeKeeperNow(), skillJobRefs.Load()
	goldTimes.deps.Store(&goldTimeDeps{store: p.jobs, items: refs, hub: f.hub})
	SetCompositeKeeper(p.keeper)
	noteSkillJobRefs(refs)
	d := *serviceRT.Load()
	d.Keeper, d.Zerk = p.keeper, berserk.NewTracker()
	serviceRT.Store(&d)
	t.Cleanup(func() {
		buffBooks.EndAll(f.ariaID)
		for _, s := range []int64{sidPremium, sidPackage, sidSpeed} {
			forgetSkillJob(f.ariaID, s)
		}
		goldTimes.mu.Lock()
		delete(goldTimes.m, f.ariaID)
		goldTimes.mu.Unlock()
		goldTimes.deps.Store(saved)
		SetCompositeKeeper(savedKeeper)
		skillJobRefs.Store(savedRefs)
	})
	return p
}

// start runs a scroll's plan for Aria as its use does.
func (p *premiumFixture) start(scroll int64) {
	p.t.Helper()
	ctx, now := context.Background(), useItemClock()
	it, err := p.refs.GetItem(ctx, scroll)
	if err != nil {
		p.t.Fatal(err)
	}
	plan, refusal := planComposite(ctx, p.refs, p.keeper, berserk.NewTracker(), p.ariaID, it, now)
	if refusal != "" {
		p.t.Fatalf("the scroll %d is refused: %q", scroll, refusal)
	}
	for i, g := range plan.grants {
		p.keeper.put(p.ariaID, g, plan.grantFor[i])
	}
	if plan.premium != nil {
		startGoldTime(ctx, nil, p.ariaID, plan.premium, now)
	}
	for _, x := range plan.extras {
		p.keeper.putExtra(p.ariaID, x, now, true)
	}
	for i, ref := range plan.skills {
		if !startUsu1Buff(ctx, p.hub, ref, plan.skillFor[i], p.ariaID, scroll, now) {
			p.t.Fatalf("the buff %d did not start", ref.ID)
		}
	}
}

// left names what still runs: buffs, daily scrolls, grants, Gold Time, and
// the kept rows of both stores.
func (p *premiumFixture) left() [6]int {
	ctx := context.Background()
	var out [6]int
	out[0] = len(buffBooks.Active(p.ariaID))
	out[1] = len(p.keeper.running(p.ariaID, useItemClock()))
	out[2] = len(p.keeper.extrasOf(p.ariaID, useItemClock()))
	if goldTimeRunning(p.ariaID) {
		out[3] = 1
	}
	rows, _ := p.jobs.List(ctx, p.ariaID)
	out[4] = len(rows)
	jobs, _ := jobStore().List(ctx, p.ariaID)
	out[5] = len(jobs)
	return out
}

func (p *premiumFixture) want(what string, want [6]int) {
	p.t.Helper()
	if got := p.left(); got != want {
		p.t.Fatalf("%s: buffs, daily, grants, gold, rows, jobs = %v, want %v", what, got, want)
	}
}

func (p *premiumFixture) speedBuff() {
	p.t.Helper()
	ref, _ := p.refs.GetSkill(context.Background(), sidSpeed)
	if !startUsu1Buff(context.Background(), p.hub, ref, time.Hour, p.ariaID, tidSpeed, useItemClock()) {
		p.t.Fatal("the speed buff did not start")
	}
}

// The remover ends every part and nothing else, and the premium can be used
// again at once.
func TestPremiumRemoverEndsTheWholePremium(t *testing.T) {
	p := setupPremium(t)
	p.start(tidPremium)
	p.speedBuff()
	p.want("running", [6]int{2, 1, 1, 1, 3, 2})
	slot := p.give(tidPremRemove, 1)
	if r := p.use(slot); r.Error != "" {
		t.Fatalf("the remover: %q", r.Error)
	}
	p.want("removed", [6]int{1, 0, 0, 0, 0, 1})
	if !hasBuffOf(p.ariaID, sidSpeed) {
		t.Fatal("the speed item's buff ended too")
	}
	p.start(tidPremium)
	p.want("used again", [6]int{2, 1, 1, 1, 3, 2})
}

// The state the bug left behind (the buff gone, the Gold Time and the grants
// running) is removed too; with nothing running the scroll is kept.
func TestPremiumRemoverEndsWhatIsLeft(t *testing.T) {
	p := setupPremium(t)
	p.start(tidPremium)
	endNamedBuffs(p.hub, p.ariaID, func(r buff.Record) bool { return r.SkillID == sidPremium })
	p.keeper.end(p.ariaID, tidDaily)
	p.want("the broken premium", [6]int{0, 0, 1, 1, 2, 0})
	if r := p.use(p.give(tidPremRemove, 1)); r.Error != "" {
		t.Fatalf("the remover: %q", r.Error)
	}
	p.want("removed", [6]int{})
	slot := p.give(tidPremRemove, 1)
	if r := p.use(slot); r.Error == "" || p.slotOf(tidPremRemove) != slot {
		t.Fatalf("with no premium: %q, slot %d", r.Error, p.slotOf(tidPremRemove))
	}
}

// The control API: the premium's buff named takes its own premium with it; a
// clear ends everything, a premium without its buff too.
func TestControlBuffsEndTheWholePremium(t *testing.T) {
	ctx := context.Background()
	p := setupPremium(t)
	p.start(tidPremium)
	p.speedBuff()
	endBuffsByControl(ctx, p.hub, p.ariaID, &control.BuffsChange{Remove: []int64{sidSpeed}})
	p.want("the speed buff removed", [6]int{1, 1, 1, 1, 3, 1})
	endBuffsByControl(ctx, p.hub, p.ariaID, &control.BuffsChange{Remove: []int64{sidPremium}})
	p.want("the premium's buff removed", [6]int{})

	p.start(tidPremium)
	endNamedBuffs(p.hub, p.ariaID, func(r buff.Record) bool { return true })
	endBuffsByControl(ctx, p.hub, p.ariaID, &control.BuffsChange{Clear: true})
	p.want("cleared without its buff", [6]int{})
}

// A Gold Time used by itself is not the package's: removing the package's
// buff leaves it.
func TestControlBuffKeepsAnotherItemsGoldTime(t *testing.T) {
	ctx := context.Background()
	p := setupPremium(t)
	gold, _ := p.refs.GetItem(ctx, tidGoldTime)
	startGoldTime(ctx, nil, p.ariaID, gold, useItemClock())
	p.start(tidPackage)
	endBuffsByControl(ctx, p.hub, p.ariaID, &control.BuffsChange{Remove: []int64{sidPackage}})
	p.want("the package removed", [6]int{0, 0, 0, 1, 1, 0})
}

// A premium's buff runs by the clock while its owner is away (READ
// s:0x49f82e, s:0x6511d0); an item's own bound skill waits (round 893).
func TestPremiumBuffRunsByTheClock(t *testing.T) {
	ctx := context.Background()
	p := setupPremium(t)
	now := time.Now().Truncate(time.Millisecond)
	put := func(skill, item int64, until time.Time, left time.Duration) {
		if err := jobStore().Put(ctx, skilljob.Job{CharacterID: p.ariaID, SkillID: skill, ItemID: item, Until: until, Left: left}); err != nil {
			t.Fatal(err)
		}
	}
	job := func(skill int64) (skilljob.Job, bool) {
		jobs, _ := jobStore().List(ctx, p.ariaID)
		for _, j := range jobs {
			if j.SkillID == skill {
				return j, true
			}
		}
		return skilljob.Job{}, false
	}
	end := now.Add(10 * time.Hour)
	put(sidPremium, tidPremium, end, 0)
	put(sidSpeed, tidSpeed, end, 0)
	pauseSkillJobs(ctx, p.ariaID, now)
	resumeSkillJobs(ctx, p.ariaID, now.Add(3*time.Hour))
	if j, _ := job(sidPremium); !j.Until.Equal(end) || j.Paused() {
		t.Fatalf("the premium's buff ends %v, want %v", j.Until, end)
	}
	if j, _ := job(sidSpeed); !j.Until.Equal(end.Add(3 * time.Hour)) {
		t.Fatalf("the speed buff ends %v, want 3 h later than %v", j.Until, end)
	}
	// Away past its end: gone at the entry.
	pauseSkillJobs(ctx, p.ariaID, now)
	restoreSkillJobs(ctx, p.ariaID, end.Add(time.Minute))
	if _, ok := job(sidPremium); ok || hasBuffOf(p.ariaID, sidPremium) {
		t.Fatal("the premium's buff outlived its end")
	}
	// A row paused before round 1100 goes back on its scroll's grants' end.
	if err := p.jobs.Put(ctx, timedjob.Job{CharID: p.ariaID, Type: timedjob.TypeComposite, Sub: "BFI1", Ref: tidBooth, Key: tidPremium,
		Start: now, End: end}); err != nil {
		t.Fatal(err)
	}
	put(sidPremium, tidPremium, now, 30*time.Hour)
	resumeSkillJobs(ctx, p.ariaID, now)
	if j, _ := job(sidPremium); !j.Until.Equal(end) || j.Paused() {
		t.Fatalf("the old row ends %v, want its grants' %v", j.Until, end)
	}
}

// An early end is not undone by the tick's own write of the row.
func TestGoldTimeEndedStaysEnded(t *testing.T) {
	ctx := context.Background()
	p := setupPremium(t)
	p.start(tidPremium)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 1; i < 200; i++ {
			goldTimeTick(time.Now().Add(time.Duration(i) * goldTimeSavePeriod))
		}
	}()
	time.Sleep(time.Millisecond)
	endGoldTime(ctx, p.hub, p.ariaID, tidGoldTime)
	<-done
	rows, _ := p.jobs.List(ctx, p.ariaID)
	for _, r := range rows {
		if r.Type == timedjob.TypePremium {
			t.Fatal("the ended Gold Time's row is back")
		}
	}
}
