package session

import (
	"testing"
	"time"

	"github.com/TrueSRO/TrueSRO/server/internal/ai"
	"github.com/TrueSRO/TrueSRO/server/internal/combat"
	"github.com/TrueSRO/TrueSRO/server/internal/navmesh"
	"github.com/TrueSRO/TrueSRO/server/internal/world"
)

const caveZone = "dungeon/32769"

// Two adjoining rooms with a solid dividing wall and a third upstairs.
func caveRooms(t *testing.T) {
	t.Helper()
	mesh := roomMesh(20)
	w := navmesh.NewWorld(nil, nil)
	w.SetDungeons(&navmesh.DungeonSet{
		Rooms: map[int][]navmesh.DungeonRoom{0x8001: {
			{Path: "room", X: 100, Z: -100}, {Path: "room", X: 141, Z: -100}, {Path: "room", X: 100, Y: 30, Z: -100},
		}}, Meshes: map[string]*navmesh.CollisionMesh{"room": mesh}})
	old := navWorld.Swap(w)
	t.Cleanup(func() { navWorld.Store(old) })
}

func TestCaveMonsterBlockedSwing(t *testing.T) {
	for _, tc := range []struct {
		name string
		pos  world.Position
	}{
		{"wall", world.Position{X: 125, Z: 100}},
		{"ceiling", world.Position{X: 110, Y: 30, Z: 100}},
		{"outside", world.Position{X: 115, Z: 130}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caveRooms(t)
			battleForTest(t, true)
			aggroForTest(t, true)
			f := startBattleFixture(t, 240, 0, 0)
			f.hub.ChangeZone(f.ariaSession(t), caveZone, tc.pos)
			sp := standingMangyang
			sp.Skills = []combat.MonsterSkill{{ID: 301, Chance: 100, ReuseMs: 3000, Range: 50, AttMin: 15, AttMax: 15, AttType: 9, Hits: 1}}
			m := f.monsters.SpawnHatched(caveZone, sp, 110, 0, 100, 1000, 0, 15, 0, combat.Hatch{HomeX: 110, HomeZ: 100, HasHeight: true})
			now := aiT0
			monsterAITick(now)
			if stateOf(t, f.a, m.ID) == ai.StateBattle {
				t.Errorf("noticed a player through %s", tc.name)
			}
			// A hit or linked aggression can put the monster in battle without a scan.
			noteStruck(f.monsters, m.ID, f.aria)
			now = now.Add(MonsterAITick)
			monsterAITick(now)
			if !f.a.brains[m.ID].lastSwing.IsZero() {
				t.Fatal("started a blocked swing")
			}
			// The same player steps into the room. No wasted cooldown.
			f.hub.Relocate(f.ariaSession(t), world.Position{X: 90, Z: 100}, world.MoveRelocate, 0)
			noteStruck(f.monsters, m.ID, f.aria)
			monsterAITick(now.Add(MonsterAITick))
			if !waitFor(t, time.Second, func() bool { return len(f.rec.strikesOf(m.ID)) == 1 }) {
				t.Fatal("clear swing did not land")
			}
		})
	}
}

func TestCaveMonsterKnockStopsInsideRoom(t *testing.T) {
	caveRooms(t)
	f := startBattleFixture(t, 241, 0, 0)
	m := f.monsters.SpawnHatched(caveZone, standingMangyang, 110, 0, 100, 1000, 0, 15, 0, combat.Hatch{HasHeight: true})
	cc := castContext{attacker: world.Entity{Zone: caveZone, Pos: world.Position{X: 100, Z: 100}}, d: combatDeps{monsters: f.monsters, hub: f.hub}}
	var h ActionHit
	cc.place(&h, *m, HitKindKnockback, 30, knockState{until: time.Now().Add(time.Second)})
	defer forgetKnock(m.ID)
	got, _ := f.monsters.Get(m.ID)
	if got.X < 118 || got.X > 120 || float64(h.X) != got.X || h.Region != 0x8001 || h.Z != -100 {
		t.Fatalf("knocked to x=%v hit=%+v", got.X, h)
	}
}

func TestCaveMonsterQueuedAndArea(t *testing.T) {
	caveRooms(t)
	f := startBattleFixture(t, 242, 0, 0)
	here := world.Position{X: 92, Z: 100}
	behind := world.Position{X: 125, Z: 100}
	f.hub.ChangeZone(f.ariaSession(t), caveZone, here)
	primary, _ := f.hub.EntityByCharacterID(f.aria)
	m := f.monsters.SpawnHatched(caveZone, standingMangyang, 110, 0, 100, 1000, 0, 15, 0, combat.Hatch{HasHeight: true})
	if dungeonTargetBlocked(f.hub, f.aria, *m) {
		t.Fatal("clear player attack blocked")
	}
	sk := combat.MonsterSkill{Area: combat.SkillArea{Kind: 1, Radius: 60, Limit: 2}}
	a := monsterAI{world: f.hub, players: map[combat.Cell][]world.Entity{
		combat.CellOf(caveZone, 110, 100): {
			{CharacterID: 10001, Life: world.LifeAlive, Zone: caveZone, Pos: behind},
			{CharacterID: 10002, Life: world.LifeAlive, Zone: caveZone, Pos: here},
		}}}
	if got := a.monsterAreaTargets(*m, sk, primary); len(got) != 1 || got[0].id != 10002 {
		t.Fatalf("blocked bystander took area slot: %+v", got)
	}
	job := strikeJob{m: *m, skill: sk, target: f.aria, arrival: primary.Arrival}
	f.hub.Relocate(f.ariaSession(t), behind, world.MoveRelocate, 0)
	if !dungeonTargetBlocked(f.hub, f.aria, *m) {
		t.Fatal("player can attack through wall")
	}
	if f.a.runStrikeTarget(m.ID, job, monsterVictim{id: f.aria, share: 100}) {
		t.Fatal("hit after moving behind wall")
	}
}

func TestCaveMonsterOpenSeam(t *testing.T) {
	a, b := roomMesh(20), roomMesh(20)
	a.Outline[1].Flags, b.Outline[3].Flags = 8, 8
	w := navmesh.NewWorld(nil, nil)
	w.SetDungeons(&navmesh.DungeonSet{Rooms: map[int][]navmesh.DungeonRoom{0x8001: {
		{Path: "a", X: 100, Z: -100, Neighbours: []int32{1}},
		{Path: "b", X: 140.04, Z: -100, Neighbours: []int32{0}},
	}}, Meshes: map[string]*navmesh.CollisionMesh{"a": a, "b": b}})
	old := navWorld.Swap(w)
	t.Cleanup(func() { navWorld.Store(old) })
	from, to := world.Position{X: 110, Z: 100}, world.Position{X: 125, Z: 100}
	if !dungeonLineClear(nil, caveZone, from, to) || !dungeonLineClear(nil, caveZone, to, from) {
		t.Fatal("open seam blocked")
	}
	off := world.Position{X: 100, Z: 150}
	if end, blocked := navLegEnd(caveZone, off, 110, 100); !blocked || end != off {
		t.Fatal("walked from outside the rooms")
	}
	navWorld.Store(nil)
	if !dungeonLineClear(nil, caveZone, off, to) {
		t.Fatal("missing mesh treated as a wall")
	}
}
