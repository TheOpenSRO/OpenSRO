package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

// Multiple casters protect one target. Across groups the elemental stats
// add and 'real' uses the best probability at the highest rank. A recast
// in one group must replace both parts and leave the other groups alone.
func TestResistStacksRecastAndExpiry(t *testing.T) {
	const owner = 710021
	at := time.Unix(100, 0)
	t.Cleanup(func() { buffBooks.EndAll(owner) })
	cast := func(group int64, level, prob, percent, flat, ms int, want buff.Refusal) {
		t.Helper()
		runs := runs881(t, 3, word881("bgra"), 16, int32(percent), word881("reat"), 16, int32(flat), word881("real"), 64, int32(prob), int32(level))
		spec := buff.Spec{GroupID: group, SkillID: group*100 + int64(level), CasterID: group, Level: level, DuraMs: ms, TargetRequired: true,
			Stats: buff.StatContributions(runs, 3, 2), Resists: buff.StateResists(runs)}
		if _, _, refused, _ := buffBooks.Start(owner, spec, at); refused != want {
			t.Fatalf("group %d level %d refusal %v, want %v", group, level, refused, want)
		}
	}
	check := func(level, prob, percent, flat, poisonMs, sleepChance int) {
		t.Helper()
		target := statusTargetOf(context.Background(), owner, 80, nil, nil)
		if r := target.Resist[statuseffect.ResistCatSleep]; r.Level != level || r.Prob != prob || target.ResistPercent[4] != percent || target.ResistFlat[4] != flat {
			t.Fatalf("got %+v, want sleep %d/%d and poison %d%% + %d", target, level, prob, percent, flat)
		}
		var rolled []int
		effects := statuseffect.ResolveAll(statuseffect.ParseRuns("ps:40,100,10;se:4000,100,8"), target, 0, func(chance, kind int) bool { rolled = append(rolled, chance); return true })
		if len(rolled) != 2 || rolled[0] != 100 || rolled[1] != sleepChance {
			t.Fatalf("rolls %v, want poison 100, sleep %d", rolled, sleepChance)
		}
		var duration int
		for _, r := range effects {
			if r.Slot == statuseffect.SlotPoison {
				duration = int(r.DurationMs)
			}
		}
		if duration != poisonMs {
			t.Fatalf("poison duration %d ms, want %d", duration, poisonMs)
		}
	}
	cast(1, 7, 80, 25, 1, 0, buff.NotRefused)
	cast(2, 7, 60, 10, 2, 1000, buff.NotRefused)
	check(7, 80, 35, 3, 23000, 60)
	cast(2, 8, 40, 25, 3, 1000, buff.NotRefused)
	cast(2, 7, 100, 90, 40, 0, buff.RefusedOverlap)
	check(8, 40, 50, 4, 16000, 60)
	cast(3, 8, 55, 60, 1, 500, buff.NotRefused)
	check(8, 55, 100, 5, 0, 45)
	buffBooks.ExpireOwner(owner, at.Add(500*time.Millisecond))
	check(8, 55, 100, 5, 0, 45)
	buffBooks.ExpireOwner(owner, at.Add(501*time.Millisecond))
	check(8, 40, 50, 4, 16000, 60)
	buffBooks.ExpireOwner(owner, at.Add(1001*time.Millisecond))
	check(7, 80, 25, 1, 29000, 60)
}

func TestStatusCasterLevelInBothDirections(t *testing.T) {
	z, d := defenseWorld(t)
	fx := statusFX
	z.hub.SetLevel(z.ariaChar, 97)
	m := z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x, 0, z.aria.z, 10000, 0, 15, 0)
	if got := fx.applyToMonster(d, z.ariaChar, &refdata.Skill{StatusParams: "st:4000,100,0"}, m.ID, time.Now()); got != 1<<14 {
		t.Fatalf("stun mask %#x", got)
	}
	fx.mu.Lock()
	stun, _ := fx.mobs[m.ID].Get(statuseffect.SlotStun)
	fx.mu.Unlock()
	if stun.Level != 9 {
		t.Fatalf("player stun rank %d, want 9", stun.Level)
	}
	sd := strikeDeps{chars: z.chars, hub: z.hub}
	fx.applyToCharacter(context.Background(), sd, combat.Monster{ID: m.ID, Level: 86}, combat.MonsterSkill{Status: "sl:4000,100,0"}, z.bramChar)
	fx.mu.Lock()
	defer fx.mu.Unlock()
	if fx.pcs[z.bramChar] == nil {
		t.Fatal("missing slow")
	}
	if slow, _ := fx.pcs[z.bramChar].Get(statuseffect.SlotSlow); slow.Level != 8 {
		t.Fatalf("monster slow rank %d, want 8", slow.Level)
	}
}

// Immunity from one monster's records cannot leak to the next.
func TestMonsterResistRecords(t *testing.T) {
	z, d := defenseWorld(t)
	spawn := func() int64 {
		return z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x, 0, z.aria.z, 10000, 0, 15, 0).ID
	}
	protected, other := spawn(), spawn()
	t.Cleanup(func() { monsterBooks.EndAll(protected) })
	now := time.Now()
	cast := func(target int64) uint32 {
		return statusFX.applyToMonster(d, z.ariaChar, &refdata.Skill{StatusParams: "ps:30,100,8;se:4000,100,11"}, target, now)
	}
	for _, run := range [][]int32{{word881("real"), 64, 100, 11}, {word881("bgra"), 16, 100}} {
		runs := runs881(t, append([]int32{3}, run...)...)
		spec := buff.Spec{GroupID: 1, Level: 1, CasterID: z.ariaChar, Stats: buff.StatContributions(runs, 3, 2), Resists: buff.StateResists(runs)}
		if _, _, refused, _ := monsterBooks.Start(protected, spec, now); refused != buff.NotRefused {
			t.Fatal(refused)
		}
		want := uint32(1 << 4)
		if run[0] == word881("bgra") {
			want = 1 << 6
		}
		if got := cast(protected); got != want {
			t.Fatalf("protected monster gets %#x, want %#x", got, want)
		}
	}
	if got := cast(other); got != 1<<4|1<<6 {
		t.Fatalf("other monster: %#x", got)
	}
	monsterBooks.EndAll(protected)
	if got := cast(protected); got != 1<<4|1<<6 {
		t.Fatalf("after removal: %#x", got)
	}
}

// A physical hit through Fire Wall still deals damage. A mixed skill
// gets its poison roll, but not its stun roll.
func TestStatusThroughProtectionWall(t *testing.T) {
	z, _ := defenseWorld(t)
	id := z.ariaChar
	spec := buff.Spec{CasterID: id, HasWall: true, Wall: buff.Wall{HP: 100, Mask: 11}}
	if _, _, refused, _ := buffBooks.Start(id, spec, time.Now()); refused != buff.NotRefused {
		t.Fatal(refused)
	}
	d := strikeDeps{chars: z.chars, eq: z.eq, items: z.items, hub: z.hub}
	probe := func(states string) uint32 {
		t.Helper()
		m := combat.Monster{ID: 123, Level: 1, AttackMin: 5, AttackMax: 5}
		skill := combat.MonsterSkill{AttMin: 5, AttMax: 5, Chance: 100, Status: states}
		out, err := monsterStrike(context.Background(), d, m, skill, id, 1)
		if err != nil || out.wall.Absorbed || out.damage < 1 {
			t.Fatalf("physical blow: %+v %v", out, err)
		}
		statusFX.mu.Lock()
		defer statusFX.mu.Unlock()
		if h := statusFX.pcs[id]; h != nil {
			return h.Mask()
		}
		return 0
	}
	if got := probe("ps:30,100,8"); got != 0 {
		t.Fatalf("poison through Fire Wall: %#x", got)
	}
	if got := probe("ps:30,100,8;st:4000,100,11"); got != 1<<4 {
		t.Fatalf("mixed spell: %#x", got)
	}
	buffBooks.EndAll(id)
	if got := probe("st:4000,100,11"); got&(1<<14) == 0 {
		t.Fatalf("stun suppressed after wall ended: %#x", got)
	}
}
