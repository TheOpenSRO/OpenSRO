package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

type recoverySink struct{}

func (recoverySink) SendRemote([]*proto.Packet) error { return nil }
func (recoverySink) CloseRemote() error               { return nil }

func TestWeaponHealing985(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	caster, _ := chars.Create(ctx, 1, "Mica")
	target, _ := chars.Create(ctx, 2, "Elm")
	eq := &wornEq882{worn: map[equipment.Slot]equipment.Equipped{}}
	items := items882()
	rod := items[weapon882(15)]
	rod.MagAttackMin, rod.MagAttackMax, rod.PlusIncMagAtk = 12.5, 18.5, 2
	rod.PhysAttackMin, rod.PhysAttackMax = 200, 400
	eq.worn[equipment.SlotWeapon] = equipment.Equipped{Slot: equipment.SlotWeapon, ItemID: rod.ID, Durability: 30, OptLevel: 2}
	d := combatDeps{chars: chars, eq: eq, items: items, hub: world.NewHub(), monsters: combat.NewHub(), parties: party.NewHub()}
	for _, c := range []*character.Character{caster, target} {
		d.hub.Enter(gateway.NewRemoteSession(uint64(c.ID), recoverySink{}, nil), c.ID, c.Name, 1, "garden", world.Position{})
	}
	targetEntity, _ := d.hub.EntityByCharacterID(target.ID)
	row := &refdata.Skill{ParamWords: words(0, run("heal", 11, 0, 9, 0), run("mwhh", 150), run("mwmh", 105))}
	want := healBonus{hp: 18, mp: 12}
	if got := casterHealing(ctx, d, caster.ID, row); got != want {
		t.Fatalf("caster terms %+v want %+v", got, want)
	}
	hp, mp := healAmounts(ctx, d, row, charTarget{e: targetEntity, share: 50}, true, want)
	if hp != 6+want.hp || mp != 5+want.mp {
		t.Fatalf("chain %d/%d", hp, mp)
	}
	chars.ApplyDamage(ctx, target.ID, 70)
	applySupport(ctx, d, caster.ID, row, &targetEntity)
	check := func(missing int) {
		t.Helper()
		c, _ := chars.GetByID(ctx, target.ID)
		if c.MaxHP()-c.HP != missing {
			t.Fatalf("missing HP %d want %d", c.MaxHP()-c.HP, missing)
		}
	}
	check(70 - 11 - want.hp)
	tickHP, _ := hotAmounts(d, target.ID, caster.ID, row)
	eq.SetDurability(ctx, caster.ID, equipment.SlotWeapon, 0)
	if got := casterHealing(ctx, d, caster.ID, row); got.hp != 0 || got.mp != 0 {
		t.Fatalf("broken rod: %+v", got)
	}
	eq.put(equipment.SlotWeapon, 0)
	hotTick(d, target.ID, tickHP, 0)
	check(70 - 2*(11+want.hp))
	if _, err := d.parties.Form(party.Member{CharacterID: caster.ID}, party.Member{CharacterID: target.ID}, 0); err != nil {
		t.Fatal(err)
	}
	chars.ApplyDamage(ctx, target.ID, 30)
	recoveryPulse(d, caster.ID, row, 50)
	check(100 - 2*(11+want.hp) - 11)
	chars.ApplyDamage(ctx, caster.ID, 60)
	recoveryPulse(d, caster.ID, row, 50)
	check(100 - 2*(11+want.hp) - 11)
}

func TestPassiveCastBonuses985(t *testing.T) {
	const id int64 = 97874
	passives.Lock()
	passives.m[id] = passiveState{at: time.Now(), vars: map[skillparam.Code]int{"DGHR": 9, "DGAT": 8, "FIAT": 12, "COAT": 24, "WIMD": 6, "HLRU": 3}}
	passives.Unlock()
	defer invalidatePassives(id)
	get := func(key string) []any { return run("getv", int(skillparamWord(key))) }
	dagger := &refdata.Skill{ParamWords: words(0, get("DGHR"), get("DGAT"))}
	if getvAccuracy(id, dagger) != 9 || applyGetvDamage(id, dagger, 100) != 108 {
		t.Error("dagger accuracy and damage must be independent")
	}
	fire := &refdata.Skill{ConsumeMP: 71, ParamWords: words(0, get("WIMD"), get("FIAT"))}
	if passiveSkillCost(id, fire) != 66 || applyGetvDamage(id, fire, 100) != 112 {
		t.Error("wizard cost and fire damage")
	}
	heal := &refdata.Skill{ParamWords: words(0, get("HLRU"))}
	if b := casterHealing(context.Background(), combatDeps{}, id, heal); b.pct != 3 {
		t.Fatalf("healing passive: %+v", b)
	}
}
