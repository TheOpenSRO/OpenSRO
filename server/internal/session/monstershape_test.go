package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// Round 1031: a boss that changes shape (Summon_C), on a synthetic species.

const (
	skFirst1031  = 8301 // the first shape's attack
	skChange1031 = 8302 // at 60 % HP: the second shape
	skSecond1031 = 8303 // the second shape's attack
	skTimed1031  = 8304 // the second shape's own trigger, every second
)

func shapeBoss1031(monsters *combat.Hub, x, z float64) combat.Monster {
	atk := func(id int64, form uint8) combat.MonsterSkill {
		return combat.MonsterSkill{ID: id, ReuseMs: 300, HoldMs: int(id - 8000), Range: 200, AttMin: 1, AttMax: 1, Chance: 100, Form: form}
	}
	change := combat.MonsterSkill{ID: skChange1031, Range: 200, Chance: 100, Shape: nest.ShapeSecond}
	sp := combat.Species{Name: "Mask", CodeName: "MOB_TEST_MASK", RefObjID: 990001, Level: 100, Rarity: 3, BCRadius: 10,
		Skills:   []combat.MonsterSkill{atk(skFirst1031, 0), atk(skSecond1031, nest.ShapeSecond)},
		Summon:   &combat.SummonAI{Kind: combat.SummonKindC},
		Triggers: []combat.AITrigger{{Skill: change, Type: 0, Data: 60}, {Skill: atk(skTimed1031, nest.ShapeSecond), Type: 1, Data: 1000}},
	}
	return *monsters.SpawnHatched("jangan", sp, x, 0, z, 1000, 1, 1, 0, combat.Hatch{HomeX: x, HomeZ: z,
		Tactics: &combat.Tactics{ID: 38670, SightRange: 140, TraceBoundary: 1, TraceData: 500, RoamRadius: 1000}})
}

func TestBossChangesShape(t *testing.T) {
	battleForTest(t, true)
	f := startBattleFixture(t, 1031, 0, 0)
	var shapes []*MonsterShape
	push := f.a.push
	f.a.push = func(zone string, p *proto.Packet) {
		if p.Opcode == OpMonsterShape {
			m, err := DecodeMonsterShape(p.Data)
			if err != nil {
				t.Error(err)
			}
			shapes = append(shapes, m)
		}
		if push != nil {
			push(zone, p)
		}
	}
	m := shapeBoss1031(f.monsters, 40, 0)
	now := engage661(t, f, m.ID)
	drawn := map[int64]int{}
	run := func(d time.Duration) {
		for end := now.Add(d); now.Before(end); now = now.Add(MonsterAITick) {
			monsterAITick(now)
			f.a.mu.Lock()
			if b := f.a.brains[m.ID]; b != nil && b.machine.State() == ai.StateBattle && b.lastSwing.Equal(now) {
				drawn[int64(b.swungReuseMs)+8000]++ // each skill's hold is its id
			}
			f.a.mu.Unlock()
		}
	}
	run(4 * time.Second)
	if drawn[skFirst1031] == 0 || drawn[skSecond1031]+drawn[skTimed1031] > 0 || len(shapes) != 0 {
		t.Fatalf("in its first shape it drew %v and changed %d times", drawn, len(shapes))
	}
	if p := monsterShapePacket(m); p != nil {
		t.Fatal("a monster in its first shape needs no shape message")
	}
	f.monsters.ApplyDamage(m.ID, m.MaxHP/2)
	clear(drawn)
	run(6 * time.Second)
	if len(shapes) != 1 || shapes[0].MonsterID != m.ID || shapes[0].Shape != nest.ShapeSecond || shapes[0].SkillID != skChange1031 {
		t.Fatalf("shape messages %+v, want one change by skill %d", shapes, skChange1031)
	}
	if drawn[skFirst1031] > 1 || drawn[skSecond1031]+drawn[skTimed1031] == 0 {
		t.Fatalf("in its second shape it still drew the first's attack: %v", drawn)
	}
	got, _ := f.monsters.Get(m.ID)
	if got.Shape != nest.ShapeSecond {
		t.Fatalf("shape %d, want 5", got.Shape)
	}
	late, err := DecodeMonsterShape(monsterShapePacket(got).Data)
	if err != nil || late.Shape != nest.ShapeSecond || late.SkillID != 0 || late.MonsterID != m.ID {
		t.Fatalf("a player who arrives later is told %+v, %v", late, err)
	}
}

// A boss that cannot walk swings at a player who stands inside its radius
// instead of trying to back off for ever.
func TestStandingBossSwingsUpClose(t *testing.T) {
	battleForTest(t, true)
	f := startBattleFixture(t, 10312, 0, 0)
	m := shapeBoss1031(f.monsters, 5, 0)
	now := engage661(t, f, m.ID)
	for range 20 {
		monsterAITick(now)
		now = now.Add(MonsterAITick)
	}
	f.a.mu.Lock()
	defer f.a.mu.Unlock()
	if b := f.a.brains[m.ID]; b == nil || b.lastSwing.IsZero() {
		t.Fatal("no swing in two seconds at a player 5 units away")
	}
}

// The draw keeps to the shape's own list, prefers what reaches, and falls back
// to the whole list so the boss walks up.
func TestDrawInShape(t *testing.T) {
	f := startBattleFixture(t, 1031, 0, 0)
	b := &brain{m: combat.Monster{BCRadius: 10, Summon: &combat.SummonAI{Kind: combat.SummonKindC}, Skills: []combat.MonsterSkill{
		{ID: 1, Range: 50, Chance: 100}, {ID: 2, Range: 300, Chance: 100}, {ID: 3, Range: 300, Chance: 0},
		{ID: 4, Range: 300, Chance: 100, Form: nest.ShapeSecond}}}}
	seen := func(dist float64) map[int]bool {
		out := map[int]bool{}
		for range 200 {
			out[f.a.drawInShape(b, dist)] = true
		}
		return out
	}
	if got := seen(20); len(got) != 2 || !got[0] || !got[1] {
		t.Errorf("near: %v, want skills 0 and 1", got)
	}
	if got := seen(200); len(got) != 1 || !got[1] {
		t.Errorf("at 200: %v, want only the long one", got)
	}
	if got := seen(2000); len(got) != 2 {
		t.Errorf("out of reach of both: %v, want either", got)
	}
	b.m.Shape = nest.ShapeSecond
	if got := seen(20); len(got) != 1 || !got[3] {
		t.Errorf("second shape: %v, want skill 3", got)
	}
	b.m.Shape = nest.ShapeThird
	if got := seen(20); !got[-1] {
		t.Errorf("a shape with no skills: %v, want none", got)
	}
}
