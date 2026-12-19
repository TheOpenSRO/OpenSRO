package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestMonsterAreaShapes(t *testing.T) {
	m := combat.Monster{Zone: "field", BCRadius: 6}
	primary := world.Entity{CharacterID: 1, Zone: m.Zone, Life: world.LifeAlive, Pos: world.Position{X: 40}}
	for _, tc := range []struct {
		kind int
		p    world.Position
		want bool
	}{
		{1, world.Position{Y: 20}, true}, {1, world.Position{Y: 21}, false},
		{2, world.Position{X: 60}, true}, {2, world.Position{X: 61}, false},
		{3, world.Position{X: 60, Z: 13}, true}, {3, world.Position{X: 60, Z: 14}, false},
		{3, world.Position{X: -55}, true}, {4, world.Position{X: 60}, false},
		{4, world.Position{X: 50}, true}, {4, world.Position{X: 51}, false},
		{6, world.Position{X: 50}, true}, {6, world.Position{X: 51}, false},
		{7, world.Position{}, false}, {0, world.Position{}, false},
	} {
		a := monsterAI{players: map[combat.Cell][]world.Entity{
			combat.CellOf(m.Zone, 0, 0): {primary, {CharacterID: 2, Life: world.LifeAlive, Pos: tc.p}},
		}}
		sk := combat.MonsterSkill{Range: 60, Area: combat.SkillArea{Kind: tc.kind, Radius: 10, Limit: 5, Falloff: 35}}
		got := a.monsterAreaTargets(m, sk, primary)
		if tc.want && (len(got) != 1 || got[0].id != 2 || got[0].share != 65) || !tc.want && len(got) != 0 {
			t.Errorf("kind %d point %+v: %+v, want hit %v", tc.kind, tc.p, got, tc.want)
		}
	}
}

func areaPlayer(t *testing.T, f *battleFixture, name, zone string, x float64) int64 {
	t.Helper()
	c, err := f.chars.Create(context.Background(), int64(len(f.hub.AllEntities())+1), name)
	if err != nil {
		t.Fatal(err)
	}
	// Like a normal world entry, seed the new character's combat stats.
	c.CacheBaseStats()
	sess := gateway.NewRemoteSession(uint64(210000+c.ID), &honorSink{}, nil)
	f.hub.Enter(sess, c.ID, name, 1, zone, world.Position{X: x})
	return c.ID
}

// The real battle tick must hand off one cast, even if a bystander dies.
// The next tick keeps the primary. The extra victims keep their own HP,
// death and per-hit shares, and inactive characters use none of the cap.
func TestMonsterAreaSwing(t *testing.T) {
	battleForTest(t, true)
	deadStateForTest(t, true)
	f := startBattleFixture(t, 44, 16, 0)
	ctx := context.Background()
	distant := areaPlayer(t, f, "East", "jangan", 35)
	near := areaPlayer(t, f, "South", "jangan", 12)
	capped := areaPlayer(t, f, "West", "jangan", 42)
	other := areaPlayer(t, f, "North", "other", 10)
	dead := areaPlayer(t, f, "Fallen", "jangan", 8)
	f.hub.SetLifeState(dead, world.LifeAlive, world.LifeDead, aiT0)
	if _, _, err := f.chars.ApplyDamage(ctx, near, character.StartingMaxHP-1); err != nil {
		t.Fatal(err)
	}
	sp := testMangyang
	sp.Skills = []combat.MonsterSkill{{ID: 911, Chance: 100, ReuseMs: 2500, Range: 20, AttMin: 21, AttMax: 21, AttType: 9, Hits: 2,
		Area: combat.SkillArea{Kind: 2, Radius: 50, Limit: 3, Falloff: 35}}}
	m := f.monsters.SpawnSpecies("jangan", sp, 0, 0, 0, 100, 0, 1, 0)
	monsterAITick(aiT0)
	noteStruck(f.monsters, m.ID, f.aria)
	monsterAITick(aiT0.Add(MonsterAITick))
	if !waitFor(t, 2*time.Second, func() bool { return len(f.rec.strikesOf(m.ID)) >= 3 }) {
		t.Fatalf("missing strikes: %+v", f.rec.strikesOf(m.ID))
	}
	got := f.rec.strikesOf(m.ID)
	if len(got) != 3 {
		t.Fatalf("target cap: %+v", got)
	}
	for i, id := range []int64{f.aria, near, distant} {
		msg := got[i]
		d := int32(areaShare(int(got[0].Hits.Blows[0].Damage), []int{100, 65, 42}[i]))
		if msg.TargetCharacterID != id || msg.Secondary != (i > 0) || msg.SkillID != 911 ||
			msg.Hits.N != 2 || msg.Damage != 2*d || d <= 0 || msg.Hits.Blows[0].Damage != d || msg.Hits.Blows[1].Damage != d || msg.TargetDied != (id == near) {
			t.Errorf("victim %d, want target %d and two hits of %d, got %+v", i, id, d, msg)
		}
		if c, err := f.chars.GetByID(ctx, id); err != nil || c.HP != int(msg.TargetHP) {
			t.Errorf("HP disagrees for target %d", id)
		}
	}
	for _, id := range []int64{capped, other, dead} {
		if c, err := f.chars.GetByID(ctx, id); err != nil || c.HP != character.StartingMaxHP {
			t.Errorf("unexpected damage on %d", id)
		}
	}
	monsterAITick(aiT0.Add(2 * MonsterAITick))
	if got := stateOf(t, f.a, m.ID); got != ai.StateBattle {
		t.Errorf("bystander death ended battle: %v", got)
	}
}

func TestMonsterAreaRechecksArrival(t *testing.T) {
	f := startBattleFixture(t, 47, 0, 0)
	other := areaPlayer(t, f, "East", "jangan", 10)
	e, _ := f.hub.EntityByCharacterID(other)
	m := f.monsters.SpawnSpecies("jangan", testMangyang, 0, 0, 0, 100, 0, 1, 0)
	job := strikeJob{m: *m, target: f.aria, extra: []monsterVictim{{id: other, arrival: e.Arrival, share: 100}}}
	f.hub.ChangeZone(e.Session, e.Zone, world.Position{X: 900})
	f.a.runStrike(m.ID, job)
	if got := f.rec.strikesOf(m.ID); len(got) != 1 || got[0].TargetCharacterID != f.aria {
		t.Fatalf("stale hit: %+v", got)
	}
}
