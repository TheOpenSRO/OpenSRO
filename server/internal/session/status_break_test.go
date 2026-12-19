package session

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

func TestStatusBreakFromMonster(t *testing.T) {
	z, d := defenseWorld(t)
	id := z.ariaChar
	deps := strikeDeps{chars: d.chars, eq: d.eq, items: d.items, hub: d.hub}
	m := combat.Monster{ID: 123, Level: 1}
	hit := func(at int, status string) {
		t.Helper()
		sk := combat.MonsterSkill{ID: 2001, AttMin: 5, AttMax: 5, AttType: at, Chance: 100, Status: status}
		out, err := monsterStrike(context.Background(), deps, m, sk, id, 1)
		if err != nil || out.damage <= 0 {
			t.Fatalf("hit %+v %v", out, err)
		}
	}
	check := func(mask uint32) {
		t.Helper()
		if got := statusFX.characterMask(id); got != mask {
			t.Fatalf("mask %#x want %#x", got, mask)
		}
		states := statusesIn(t, z.aria.barrier(t))
		if len(states) == 0 || states[len(states)-1].Mask != mask {
			t.Fatalf("missing owner update %#x", mask)
		}
	}
	// The same hit must leave its new sleep and root in force.
	hit(9, "se:4000,100,11;rt:4000,100,11")
	check(0xc0)
	hit(5, "")
	check(0x80)
	hit(9, "")
	check(0)
}

func TestStatusBreakFromPlayer(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	target := pcTarget(entity(t, d.hub, z.ariaChar))
	from := entity(t, d.hub, z.bramChar)
	hold := &refdata.Skill{StatusParams: "se:4000,100,11;rt:4000,100,11"}
	playerStates(ctx, d, from.CharacterID, target, hold)
	check := func(mask uint32) {
		t.Helper()
		if got := statusFX.characterMask(z.ariaChar); got != mask {
			t.Fatalf("player mask %#x want %#x", got, mask)
		}
	}
	check(0xc0)
	pvpApply(ctx, d, from, target, []pvpHit{{blocked: true, magical: true}})
	check(0x80)
	pvpApply(ctx, d, from, target, []pvpHit{{damage: 1}})
	check(0x80)
	pvpApply(ctx, d, from, target, []pvpHit{{damage: 2, imbued: true}})
	check(0)
	m := z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x, 0, z.aria.z, 10000, 0, 15, 0)
	if got := statusFX.applyToMonster(d, from.CharacterID, hold, m.ID, time.Now()); got != 0xc0 {
		t.Fatalf("initial states %#x", got)
	}
	for _, tc := range []struct {
		at   combat.AttackType
		want uint32
	}{{5, 1 << statuseffect.SlotRoot}, {9, 0}} {
		row := &refdata.Skill{ID: 2050, ParamWords: words(0, run("att", int(tc.at), 100, 0, 0, 0))}
		c := newCastContext(ctx, d, from.CharacterID, from, row, skillBlowTerms{attackType: tc.at, damagePercent: 100, hits: 1})
		out, err := c.strike(skillTarget{ID: m.ID, Share: 100})
		if err != nil || out.total < 1 {
			t.Fatalf("monster hit %+v %v", out, err)
		}
		c.apply([]targetOutcome{out}, &ActionBlock{})
		if got := statusFX.monsterMask(m.ID); got != tc.want {
			t.Fatalf("monster mask %#x want %#x", got, tc.want)
		}
	}
}

func TestStatusBreakRollBelongsToDefender(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	target := pcTarget(entity(t, d.hub, z.ariaChar))
	from := entity(t, d.hub, z.bramChar)
	stun := &refdata.Skill{StatusParams: "st:4000,100,11"}
	playerStates(ctx, d, from.CharacterID, target, stun)
	if statusFX.characterMask(target.char)&(1<<statuseffect.SlotStun) == 0 {
		t.Fatal("missing initial stun")
	}
	damageRollMu.Lock()
	old := damageRollNG
	damageRollNG = rand.New(rand.NewSource(1003))
	damageRollMu.Unlock()
	t.Cleanup(func() {
		damageRollMu.Lock()
		damageRollNG = old
		damageRollMu.Unlock()
	})
	kind := combat.ChanceStatus(16)
	pvpApply(ctx, d, from, target, []pvpHit{{blocked: true}, {blocked: true}})
	first, ok := statusFX.recovery.Accumulated(target.char, kind)
	if !ok || (first != -50 && first != 50) {
		t.Fatalf("expected one recovery roll on defender, got %d, %v", first, ok)
	}
	if _, ok := statusFX.recovery.Accumulated(from.CharacterID, kind); ok {
		t.Fatal("attacker rolled recovery")
	}
	// A monster can have the same numeric ID. Its recovery and removal
	// must leave the player's recovery dice untouched.
	m := combat.Monster{ID: target.char}
	h := &statuseffect.Holder{}
	h.Put(statuseffect.Record{Slot: statuseffect.SlotStun})
	statusFX.mu.Lock()
	statusFX.mobs[m.ID] = h
	statusFX.mu.Unlock()
	statusFX.hitMonster(d, m, false)
	if _, ok := statusFX.recovery.Accumulated(monsterKey(m.ID), kind); !ok {
		t.Fatal("missing monster roll")
	}
	statusFX.forgetMonster(m.ID)
	if _, ok := statusFX.recovery.Accumulated(monsterKey(m.ID), kind); ok {
		t.Fatal("lost monster retained its recovery dice")
	}
	if got, ok := statusFX.recovery.Accumulated(target.char, kind); !ok || got != first {
		t.Fatal("monster shared recovery dice with player")
	}
}
