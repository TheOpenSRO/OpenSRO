package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

func TestContactWithoutDamage(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	victim := pcTarget(entity(t, d.hub, z.ariaChar))
	caster := entity(t, d.hub, z.bramChar)
	id := victim.char
	sleep := &refdata.Skill{StatusParams: "se:4000,100,11;rt:4000,100,11"}
	hold := func() {
		t.Helper()
		playerStates(ctx, d, caster.CharacterID, victim, sleep)
		if got := statusFX.characterMask(id); got != 0xc0 {
			t.Fatalf("initial mask %#x", got)
		}
	}
	mask := func(want uint32) {
		t.Helper()
		if got := statusFX.characterMask(id); got != want {
			t.Fatalf("mask %#x want %#x", got, want)
		}
	}
	// Starting a link is not a blow. A resisted hostile action is.
	hold()
	effectOnPlayer(ctx, d, caster.CharacterID, victim, &refdata.Skill{Offensive: true, ActionKind: 3})
	mask(0xc0)
	effectOnPlayer(ctx, d, caster.CharacterID, victim, &refdata.Skill{Offensive: true, StatusParams: "st:4000,0,11"})
	mask(0x80)
	// An absorbed attack cannot apply fresh sleep or break root.
	hold()
	spec := buff.Spec{CasterID: id, HasWall: true, Wall: buff.Wall{HP: 1000, Mask: 11}}
	if _, _, why, _ := buffBooks.Start(id, spec, time.Now()); why != buff.NotRefused {
		t.Fatal(why)
	}
	sd := strikeDeps{chars: d.chars, eq: d.eq, items: d.items, hub: d.hub}
	strike := func(power int, state string) monsterStrikeOutcome {
		t.Helper()
		got, err := monsterStrike(ctx, sd, combat.Monster{ID: 123, Level: 1}, combat.MonsterSkill{ID: 2001, AttMin: power, AttMax: power, AttType: 9, Chance: 100, Status: state}, id, 1)
		if err != nil || got.damage != 0 {
			t.Fatalf("strike %+v %v", got, err)
		}
		return got
	}
	if out := strike(5, "se:4000,100,11"); !out.wall.Absorbed {
		t.Fatalf("unabsorbed %+v", out)
	}
	mask(0x80)
	buffBooks.EndAll(id)
	hold()
	strike(0, "st:4000,100,11")
	mask(0x80 | 1<<statuseffect.SlotStun)
}

func TestContactFullGuard(t *testing.T) {
	ctx := context.Background()
	w := chainFighters(t, lifeDrainRow())
	guard := newAreaEnemy(t, w, "Celia", jobs.StateHunter)
	caster := entity(t, w.hub, w.aria.id)
	id := w.bram.id
	victim := pcTarget(areaPlace(t, w, id, 6, 0))
	areaPlace(t, w, guard.id, 7, 0)
	d := combatDeps{chars: w.chars, hub: w.hub, eq: fixedEquipment{}, items: stubCombatItems{}, skills: skill.NewMemStore()}
	playerStates(ctx, d, caster.CharacterID, victim, &refdata.Skill{StatusParams: "se:4000,100,11;rt:4000,100,11"})
	if got := statusFX.characterMask(id); got != 0xc0 {
		t.Fatalf("initial mask %#x", got)
	}
	defenseRecord(t, 100501, id, guard.id, run("lnks", 1, 1500, 2, 1), run("lkdr", 8, 100, 0))
	before := areaHP(t, w, guard.id)
	// The guard intercepts the damage after the magical component lands.
	o := pvpApply(ctx, d, caster, victim, []pvpHit{{damage: 3, componentsKnown: true, magicPart: 3}})
	if o.total != 0 || o.blocked || areaHP(t, w, guard.id) != before-3 {
		t.Fatalf("guard %+v", o)
	}
	if got := statusFX.characterMask(id); got != 0 {
		t.Fatalf("protected player mask %#x", got)
	}
}

func TestContactStatusArea(t *testing.T) {
	for _, state := range []string{"fe", "fb"} {
		t.Run(state, func(t *testing.T) {
			row := &refdata.Skill{ID: 100502, GroupID: 100502, BasicCode: "SKILL_TEST_AREA_01", BasicLevel: 1, ReqLearnSP: 1, ReqLearnRace: 3, Mastery1: 257, ZeroDamage: true, Offensive: true, ReqCastWeapon1: 255, ReqCastWeapon2: 255, StatusParams: state + ":4000,100,11", ParamWords: words(0, run("efr", 1, 1, 50, 2, 0, 24), run(state, 4000, 100, 11))}
			w := startR785World(t, row)
			first, second, far := w.spawn(10, 0, 1000), w.spawn(16, 0, 1000), w.spawn(500, 0, 1000)
			d := combatDeps{chars: w.chars, hub: w.hub, monsters: w.monsters}
			for _, id := range []int64{first, second, far} {
				// Each new world starts numbering monsters from one.
				statusFX.forgetMonster(id)
				t.Cleanup(func() { statusFX.forgetMonster(id) })
				if statusFX.applyToMonster(d, w.aria, &refdata.Skill{StatusParams: "se:4000,100,11"}, id, time.Now()) != 0x40 {
					t.Fatal("initial sleep")
				}
			}
			w.cast(t, &UseSkillRequest{SkillID: row.ID, HasTargetType: true, TargetType: TargetNone})
			want := uint32(1 << statuseffect.SlotFear)
			if state == "fb" {
				want = 1 << statuseffect.SlotFrostbite
			}
			// The cast reply precedes both monster state updates.
			if !waitFor(t, 2*time.Second, func() bool { return statusFX.monsterMask(second) == want }) {
				t.Fatalf("secondary mask %#x, want %#x", statusFX.monsterMask(second), want)
			}
			for _, id := range []int64{first, second, far} {
				m, _ := w.monsters.Get(id)
				mask := statusFX.monsterMask(id)
				if m.HP != 1000 || (id == far && mask != 0x40) || (id != far && mask != want) {
					t.Fatalf("id %d hp %d mask %#x", id, m.HP, mask)
				}
			}
		})
	}
}
