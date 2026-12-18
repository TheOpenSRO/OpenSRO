package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func testFireTrap() *refdata.Skill {
	return &refdata.Skill{ID: 980005, GroupID: 980005, BasicCode: "SKILL_TEST_TRAP_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257,
		ActionKind: 3, Activity: 2, Trap: true, Lnks: true, Efr3: true, Efr1: true, LnksGroup: 17, LnksMax: 1, DuraMs: 4000,
		AttackType: 8, DamageMin: 80, DamageMax: 80, AttackPercent: 150, ReqCastWeapon1: 255, ReqCastWeapon2: 255,
		ParamWords: words(3, run("dura", 4000), run("lnks", 17, 300, 1, 1), run("trap"), run("efr", 3, 1, 30, 1, 0, 24), run("att", 8, 150, 80, 80, 0), run("efr", 1, 1, 80, 2, 35, 24), run("hide", 4, 1, 50))}
}

func TestTrap985(t *testing.T) {
	row := testFireTrap()
	w := startR785World(t, row)
	w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetNone, HasTargetType: true})
	if buffBooks.Sight(w.aria).Hide != 0 {
		t.Fatal("trap hid its caster")
	}
	outer := w.spawn(65, 0, 10000)
	time.Sleep(2 * buffPoll)
	if m, _ := w.monsters.Get(outer); m.HP != 10000 {
		t.Fatal("damage circle triggered the trap")
	}
	far := w.spawn(130, 0, 10000)
	inner := w.spawn(5, 0, 10000)
	if !waitFor(t, time.Second, func() bool { m, _ := w.monsters.Get(outer); return m.HP < 10000 }) {
		t.Fatalf("no area damage, records: %+v", buffBooks.Active(w.aria))
	}
	one, _ := w.monsters.Get(inner)
	two, _ := w.monsters.Get(outer)
	three, _ := w.monsters.Get(far)
	if one.HP >= two.HP || three.HP != 10000 {
		t.Fatalf("trap health %d %d %d", one.HP, two.HP, three.HP)
	}
	time.Sleep(2 * buffPoll)
	if m, _ := w.monsters.Get(inner); m.HP != one.HP {
		t.Fatal("trap triggered twice")
	}
}

func TestTrapCapeEnemy(t *testing.T) {
	ctx := context.Background()
	row := testFireTrap()
	w := startFriendWorld(t, row)
	for _, id := range []int64{w.aria.id, w.bram.id} {
		if err := w.chars.SetLeveling(ctx, id, 50, 0, 0, 60, 60); err != nil {
			t.Fatal(err)
		}
		w.hub.SetLevel(id, 50)
		if err := w.chars.ResetHP(ctx, id); err != nil {
			t.Fatal(err)
		}
		forgetPlayerKnock(id)
		t.Cleanup(func() { dropCape(id) })
	}
	a, _ := w.hub.EntityByCharacterID(w.aria.id)
	b, _ := w.hub.EntityByCharacterID(w.bram.id)
	move := func(e world.Entity, x float64) {
		pos := a.Pos
		pos.X += x
		if _, ok := w.hub.Relocate(e.Session, pos, world.MoveRelocate, 0); !ok {
			t.Fatal("relocate")
		}
	}
	hp := func() int {
		c, err := w.chars.GetByID(ctx, b.CharacterID)
		if err != nil {
			t.Fatal(err)
		}
		return c.HP
	}
	capes.mu.Lock()
	capes.worn[a.CharacterID] = 1
	capes.worn[b.CharacterID] = 1
	capes.mu.Unlock()
	move(b, 10)
	d := combatDeps{chars: w.chars, hub: w.hub, monsters: combat.NewHub(), parties: w.parties}
	if targets := trapTargets(d, a, a, row, 30); len(targets) != 0 {
		t.Fatal("same cape consumed trap")
	}
	capes.mu.Lock()
	capes.worn[b.CharacterID] = 2
	capes.mu.Unlock()
	m := d.monsters.Spawn(a.Zone, "Dummy", a.Pos.X+25, a.Pos.Y, a.Pos.Z, 1000, 0, 0, 0)
	d.monsters.Spawn(a.Zone, "Dummy", a.Pos.X+55, a.Pos.Y, a.Pos.Z, 1000, 0, 0, 0)
	targets := trapTargets(d, a, a, row, 30)
	if len(targets) != 2 || targets[0].ID != b.CharacterID || !targets[0].player || targets[0].Share != 100 || targets[1].player || targets[1].ID != m.ID || targets[1].Share != 65 {
		t.Fatalf("shared cap and falloff: %+v", targets)
	}
	move(b, 65)
	before := hp()
	if ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetNone, HasTargetType: true}); ar.Error != "" {
		t.Fatal(ar.Error)
	}
	move(a, 120)
	time.Sleep(2 * buffPoll)
	if hp() != before {
		t.Fatalf("outer ring test: hp=%d want=%d active=%d", hp(), before, len(buffBooks.Active(a.CharacterID)))
	}
	move(b, 10)
	if !waitFor(t, time.Second, func() bool { return hp() < before }) {
		t.Fatal("enemy on original trap took no damage")
	}
	after := hp()
	time.Sleep(2 * buffPoll)
	if hp() != after || len(buffBooks.Active(a.CharacterID)) != 0 {
		t.Fatal("did not consume trap once")
	}
}

func TestPlayerBomb988(t *testing.T) {
	ctx := context.Background()
	row := &refdata.Skill{ID: 980026, GroupID: 980026, BasicCode: "SKILL_TEST_FUSE_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257, Activity: 2, TargetRequired: true, ZeroDamage: true, Range: 150, ReqCastWeapon1: 255, ReqCastWeapon2: 255, StatusParams: "tb:5,100,10,100", ParamWords: words(0, run("tb", 5, 100, 10, 100), get988("TRAA"))}
	w := startFriendWorld(t, row)
	a, b := w.aria.id, w.bram.id
	grant988(t, a, map[skillparam.Code]int{"TRAA": 25})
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
	c, _ := w.chars.GetByID(ctx, b)
	before := c.HP
	if ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetType: TargetCharacter, TargetMonsterID: b, HasTargetType: true}); ar.Error != "" {
		t.Fatal(ar.Error)
	}
	if !waitFor(t, time.Second, func() bool {
		var armed bool
		statusFX.holderRead(b, func(h *statuseffect.Holder) { armed = h.Holds(statuseffect.SlotTimeBomb) })
		return armed
	}) {
		t.Fatal("no bomb")
	}
	statusFX.step(ctx, time.Now().Add(time.Second))
	c, _ = w.chars.GetByID(ctx, b)
	if c.HP != before {
		t.Fatal("early hit")
	}
	statusFX.step(ctx, time.Now().Add(6*time.Second))
	statusFX.step(ctx, time.Now().Add(7*time.Second))
	c, _ = w.chars.GetByID(ctx, b)
	if c.HP != before-125 {
		t.Fatalf("lost %d hp, expected one 125 hit", before-c.HP)
	}
}
