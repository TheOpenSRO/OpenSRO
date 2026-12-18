package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func grant988(t *testing.T, id int64, vars map[skillparam.Code]int) {
	passives.Lock()
	passives.m[id] = passiveState{at: time.Now(), vars: vars}
	passives.Unlock()
	t.Cleanup(func() { invalidatePassives(id); buffBooks.EndAll(id); forgetRows(false, id) })
}
func get988(key string) []any { return run("getv", int(skillparamWord(key))) }

func TestPassiveInstances988(t *testing.T) {
	const id = 998880
	grant988(t, id, map[skillparam.Code]int{"CBRA": 6, "WIRU": 12, "STDU": 18, "STSP": 7, "DGAA": 35, "HLFS": 3, "HLMI": 2, "HLBP": 8, "HLSM": 9, "RPDU": 9, "RPTU": 4, "TRAA": 12, "DTDR": 25, "RPBU": 5, "SAAA": 80})
	weapon := func() int { return 70 }
	if passiveRange(id, &refdata.Skill{ParamWords: words(0, get988("CBRA"))}, weapon) != 76 || passiveRange(id, &refdata.Skill{Range: 40, ParamWords: words(0, get988("WIRU"))}, weapon) != 52 || passiveRange(id, nil, weapon) != 0 {
		t.Fatal("reach")
	}
	hide := &refdata.Skill{ID: 1, GroupID: 1, DuraMs: 10000, ParamWords: words(3, run("hide", 1, 3, 50), get988("STDU"), get988("STSP"))}
	spec := buffSpec(hide, id)
	if spec.DuraMs != 10018 || spec.HideSlow != 43 || hide.DuraMs != 10000 {
		t.Fatal(spec)
	}
	strike := &refdata.Skill{ParamWords: words(0, get988("DGAA"))}
	if stealthAttackBonus(id, strike) != 0 {
		t.Fatal("opener while visible")
	}
	buffBooks.Start(id, spec, time.Now())
	if stealthAttackBonus(id, strike) != 35 {
		t.Fatal("hidden opener")
	}
	for k, want := range map[string]int{"DTDR": 12500, "RPBU": 10005} {
		if got := buffSpec(&refdata.Skill{DuraMs: 10000, ParamWords: words(3, get988(k))}, id); got.DuraMs != want {
			t.Fatal(k, got.DuraMs)
		}
	}
	stats := buffSpec(&refdata.Skill{ActionKind: 3, ParamWords: words(3, run("stri", 10, 50), run("inti", 20, 50), run("defp", 20, 30, 100), get988("HLFS"), get988("HLMI"), get988("HLBP"), get988("HLSM"))}, id)
	expect := map[int]float64{buff.ParamStr: 13, buff.ParamInt: 22, buff.ParamPhysDefFlat: 28, buff.ParamMagDefFlat: 39}
	for _, c := range stats.Stats {
		if c.Value == expect[c.Param] {
			delete(expect, c.Param)
		}
	}
	if len(expect) > 0 {
		t.Fatalf("missing %v, got %v", expect, stats.Stats)
	}
	row := &refdata.Skill{ParamWords: words(0, get988("TRAA"), get988("RPDU"), get988("RPTU"))}
	runs := statuseffect.ParseRuns("ps:40,100,20;tb:3,90,8,200")
	var target statuseffect.Target
	applyStatusPassives(id, row, runs, &target)
	if target.PoisonStrength != 4 || runs[0].Value(2) != 29 || runs[1].Value(3) != 212 {
		t.Fatal(target, runs)
	}
	row = &refdata.Skill{ParamWords: words(3, run("pdmg", 90), get988("SAAA"))}
	if periodicTerms(context.Background(), combatDeps{}, id, row).pureDamage != 170 {
		t.Fatal("pulse bonus")
	}
}

func TestBardParty988(t *testing.T) {
	const a, b = 998881, 998882
	grant988(t, a, map[skillparam.Code]int{"MUER": 25, "MUCR": 6})
	grant988(t, b, nil)
	d := combatDeps{hub: world.NewHub(), monsters: combat.NewHub(), parties: party.NewHub()}
	d.hub.Enter(gateway.NewRemoteSession(a, recoverySink{}, nil), a, "A", 1, "garden", world.Position{})
	d.hub.Enter(gateway.NewRemoteSession(b, recoverySink{}, nil), b, "B", 1, "garden", world.Position{X: 110})
	if _, err := d.parties.Form(party.Member{CharacterID: a}, party.Member{CharacterID: b}, 0); err != nil {
		t.Fatal(err)
	}
	caster, _ := d.hub.EntityByCharacterID(a)
	march := &refdata.Skill{ActionKind: 3, ParamWords: words(3, run("efr", 1, 1, 100, 8, 0, 5), get988("MUER"))}
	if n := len(supportTargets(d.hub, d.parties, march, caster, nil, false)); n != 2 {
		t.Fatal("march", n)
	}
	song := &refdata.Skill{ID: 18, GroupID: 18, BasicLevel: 1, ActionKind: 3, Efr2: true, BuffParams: "onff:5000,45", ParamWords: words(3, run("onff", 5000, 45), run("efr", 2, 1, 100, 8, 0, 5), run("hr", 20, 0), get988("MUER"), get988("MUCR"), run("skc", 15, 0, 80))}
	if songInterruptChance(a, song) != 14 {
		t.Fatal("wrong interrupt chance")
	}
	now := time.Now()
	rec, _, _, _ := buffBooks.Start(a, buffSpec(song, a), now)
	if !rec.HasOnff {
		t.Fatal("missing owner drain")
	}
	s := performance{caster: caster, ref: song, token: rec.Token, radius: 125, listeners: map[int64]uint32{}}
	if !s.update(d, now) {
		t.Fatal("failed to engage")
	}
	active := buffBooks.Active(b)
	if len(active) != 1 || active[0].HasOnff || active[0].CasterID != a {
		t.Fatal(active)
	}
	if !s.update(d, now.Add(time.Second)) || s.listeners[b] != active[0].Token {
		t.Fatal("restarted")
	}
	s.radius = 90
	s.update(d, now.Add(2*time.Second))
	if len(buffBooks.Active(b)) != 0 {
		t.Fatal("retained after exit")
	}
	s.radius = 125
	s.update(d, now.Add(3*time.Second))
	if len(buffBooks.Active(b)) != 1 {
		t.Fatal("no re-entry")
	}
	buffBooks.EndToken(a, rec.Token)
	if s.update(d, now.Add(4*time.Second)) || len(buffBooks.Active(b)) != 0 {
		t.Fatal("orphaned party buff")
	}
	mp := mana.NewTracker()
	mp.Set(a, 44)
	if _, ok := mp.SpendIfAtLeast(a, 50, 45, 39); ok {
		t.Fatal("discount bypassed threshold")
	}
	mp.Set(a, 45)
	if left, ok := mp.SpendIfAtLeast(a, 50, 45, 39); !ok || left != 6 {
		t.Fatal(left)
	}
}

func TestPulse988(t *testing.T) {
	row := testFireTrap()
	row.Trap = false
	row.Lnks = false
	row.Efr1 = false
	row.Efr3 = false
	row.Efr2 = true
	row.ZeroDamage = true
	row.StatusParams = "puls:500"
	row.ParamWords = words(3, run("dura", 4000), run("puls", 500), run("efr", 2, 1, 50, 5, 35, 24), run("pdmg", 100), get988("SAAA"))
	w := startR785World(t, row)
	grant988(t, w.aria, map[skillparam.Code]int{"SAAA": 100})
	a, b, c := w.spawn(5, 0, 10000), w.spawn(35, 0, 10000), w.spawn(150, 0, 10000)
	if res := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetNone, HasTargetType: true}); res.Error != "" {
		t.Fatal(res.Error)
	}
	hp := func(id int64) int { m, _ := w.monsters.Get(id); return m.HP }
	if !waitFor(t, 2*time.Second, func() bool { return hp(b) < 10000 }) || hp(a) != 9800 || hp(b) != 9870 || hp(c) != 10000 {
		t.Fatal(hp(a), hp(b), hp(c))
	}
}

func TestActiveReuse988(t *testing.T) {
	row := &refdata.Skill{Activity: 2, PreparingTimeMs: 500, CastingTimeMs: 800, ActionDurationMs: 900, ReuseDelayMs: 1500}
	if skillReuse(row) != 2200*time.Millisecond {
		t.Fatal("short action timer")
	}
	row.ReuseDelayMs = 0
	if skillReuse(row) != 0 {
		t.Fatal("untimed link")
	}
	row.ReuseDelayMs = 5000
	if skillReuse(row) != 5*time.Second {
		t.Fatal("shortened timer")
	}
}

func TestDirectDamage988(t *testing.T) {
	row := &refdata.Skill{ID: 980077, GroupID: 980077, BasicCode: "SKILL_TEST_TAKE_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257, Activity: 2, TargetRequired: true, ZeroDamage: true, Range: 150, ReqCastWeapon1: 255, ReqCastWeapon2: 255, ParamWords: words(0, run("pdmg", 20), run("dmgt", 0, 100))}
	w := startR785World(t, row)
	w.mp.Set(w.aria, 1)
	id := w.spawn(10, 0, 1000)
	ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetEntity, TargetMonsterID: id, HasTargetType: true})
	m, _ := w.monsters.Get(id)
	if ar.Error != "" || m.HP != 980 || w.mp.Current(w.aria, 100) != 21 {
		t.Fatalf("cast=%+v hp=%d mp=%d", ar, m.HP, w.mp.Current(w.aria, 100))
	}
}
func TestLinkedPlayer988(t *testing.T) {
	row := testFireTrap()
	row.Trap = false
	row.Efr1 = false
	row.Efr3 = false
	row.TargetRequired = true
	row.Offensive = true
	row.Range = 150
	row.Nbuf = true
	row.Lks2 = true
	row.StatusParams = "puls:400"
	row.ParamWords = words(3, run("lnks", 9, 0, 2, 0), run("lks2"), run("dura", 4000), run("puls", 400), run("att", 8, 110, 50, 50, 0), get988("DTDR"))
	w := startFriendWorld(t, row)
	a, b := w.aria.id, w.bram.id
	grant988(t, a, map[skillparam.Code]int{"DTDR": 25})
	ctx := context.Background()
	for _, id := range []int64{a, b} {
		if err := w.chars.SetLeveling(ctx, id, 50, 0, 0, 60, 60); err != nil {
			t.Fatal(err)
		}
		w.hub.SetLevel(id, 50)
		if err := w.chars.ResetHP(ctx, id); err != nil {
			t.Fatal(err)
		}
		forgetPlayerKnock(id)
		t.Cleanup(func() { dropCape(id); statusFX.endCharacter(w.hub, id) })
	}
	caster, _ := w.hub.EntityByCharacterID(a)
	victim, _ := w.hub.EntityByCharacterID(b)
	pos := caster.Pos
	pos.X += 8
	w.hub.Relocate(victim.Session, pos, world.MoveRelocate, 0)
	capes.mu.Lock()
	capes.worn[a] = 1
	capes.worn[b] = 2
	capes.mu.Unlock()
	hp := func() int { c, _ := w.chars.GetByID(ctx, b); return c.HP }
	before := hp()
	if ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetCharacter, TargetMonsterID: b, HasTargetType: true}); ar.Error != "" {
		t.Fatal(ar.Error)
	}
	active := buffBooks.Active(b)
	if hp() != before || len(active) != 1 || active[0].Dura != 5*time.Second {
		t.Fatalf("link at cast: %v hp=%d", active, hp())
	}
	if !waitFor(t, 2*time.Second, func() bool { return hp() < before }) {
		t.Fatal("no pulse")
	}
	after := hp()
	// Even on a PK-enabled server the link cannot initiate a murder.
	prev := playerKilling.Swap(true)
	defer playerKilling.Store(prev)
	dropCape(b)
	if !waitFor(t, 2*time.Second, func() bool { return len(buffBooks.Active(b)) == 0 }) || hp() != after {
		t.Fatal("link continued after PvP ended")
	}
}
