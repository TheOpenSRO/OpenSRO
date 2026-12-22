package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func defenseWorld(t *testing.T) (*strikeZone, combatDeps) {
	t.Helper()
	statusFXForTest(t)
	z := startStrikeZone(t)
	d := combatDeps{chars: z.chars, eq: z.eq, items: z.items, hub: z.hub, monsters: z.monsters, inv: z.inv, skills: skill.NewMemStore(), quests: quest.NewMemStore(), mp: mana.NewTracker(), parties: party.NewHub()}
	to, _ := z.hub.EntityByCharacterID(z.ariaChar)
	from, _ := z.hub.EntityByCharacterID(z.bramChar)
	if _, ok := z.hub.Relocate(from.Session, to.Pos, world.MoveRelocate, 0); !ok {
		t.Fatal("setup positions")
	}
	for _, id := range []int64{z.ariaChar, z.bramChar} {
		buffBooks.EndAll(id)
		t.Cleanup(func() { buffBooks.EndAll(id); forgetRows(false, id); invalidatePassives(id) })
	}
	return z, d
}

func defenseRecord(t *testing.T, id, owner, caster int64, row ...[]any) {
	t.Helper()
	ref := &refdata.Skill{ID: id, GroupID: id, BasicLevel: 1, Activity: 2, ActionKind: 3, DuraMs: 60000, TargetRequired: owner != caster, ParamWords: words(3, row...)}
	ref.Lnks = ref.Runs().Has("lnks")
	if ref.Runs().Has("abnb") {
		ref.StatusParams = "st:5000,100,3"
	}
	_, _, refusal, _ := buffBooks.Start(owner, buffSpec(ref, caster), time.Now())
	if refusal != buff.NotRefused {
		t.Fatalf("record refused %v", refusal)
	}
	rememberRow(false, owner, ref)
}

func TestGuardPassiveRange(t *testing.T) {
	z, d := defenseWorld(t)
	id := z.ariaChar
	e, _ := d.hub.EntityByCharacterID(id)
	ctx := context.Background()
	passives.Lock()
	passives.m[id] = passiveState{at: time.Now(), reflect: &refdata.Skill{ID: 98811, ParamWords: words(4, run("dmgr", 100, 20, 0, 100))}}
	passives.Unlock()
	pos := e.Pos
	pos.X += 100
	s := defenseFor(ctx, d, id, pos, nil)
	s.hit(100, false)
	if s.reflected != 0 {
		t.Fatal("passive range should be strict")
	}
	pos.X -= 1
	s = defenseFor(ctx, d, id, pos, nil)
	s.hit(100, false)
	s.hit(100, true)
	if s.reflected != 20 {
		t.Fatalf("passive reflection %d", s.reflected)
	}
	defenseRecord(t, 98812, id, id, run("dmgr", 100, 90, 90, 150))
	s = defenseFor(ctx, d, id, pos, nil)
	s.hit(100, false)
	if s.reflected != 90 {
		t.Fatalf("active over passive reflection %d", s.reflected)
	}
}

func TestGuardResponses(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	victim, guard := z.ariaChar, z.bramChar
	e, _ := d.hub.EntityByCharacterID(victim)
	defenseRecord(t, 98801, victim, guard, run("lnks", 1, 1500, 2, 1), run("lkdr", 4, 29, 0))
	defenseRecord(t, 98802, victim, guard, run("lnks", 2, 1500, 2, 1), run("lkdr", 8, 33, 0))
	defenseRecord(t, 98803, victim, guard, run("lnks", 3, 1500, 2, 1), run("lkag", 36, 0))
	defenseRecord(t, 98804, victim, guard, run("lnks", 0, 1500, 2, 1), run("lkdd", 25))
	s := defenseFor(ctx, d, victim, e.Pos, nil)
	if got := s.hit(100, false); got != 71 || s.physical.amount != 29 || len(s.party) != 0 {
		t.Fatalf("physical guard %d (%+v)", got, s.physical)
	}
	if got := s.hit(100, true); got != 67 || s.magical.amount != 33 {
		t.Fatalf("magical guard %d", got)
	}
	rec := blowRecord{attacker: victim, hate: 100, damage: 100}
	if award := transferHate(d.hub, &rec); award.attacker != guard || award.hate != 36 || award.damage != 0 || rec.hate != 64 || rec.damage != 100 {
		t.Fatalf("link changed damage credit: %+v / %+v", rec, award)
	}
	_, err := d.parties.Form(party.Member{CharacterID: victim, Session: gateway.NewTestSession(801), Level: party.MinCreatorLevel}, party.Member{CharacterID: guard, Session: gateway.NewTestSession(802)}, party.FlagExpShare)
	if err != nil {
		t.Fatal(err)
	}
	s = defenseFor(ctx, d, victim, e.Pos, nil)
	if got := s.hit(100, false); got != 53 || len(s.party) != 1 || s.party[0].amount != 18 {
		t.Fatalf("divide after guard %d, members %d", got, len(s.party))
	}
	var payments []int
	s.settleShares(func(m world.Entity, n int) bool { payments = append(payments, n); return true })
	if len(payments) != 1 || payments[0] != 47 {
		t.Fatalf("guard plus party payments %v", payments)
	}
	g, _ := d.hub.EntityByCharacterID(guard)
	pos := e.Pos
	pos.X += 1001
	d.hub.Relocate(g.Session, pos, world.MoveRelocate, 0)
	s = defenseFor(ctx, d, victim, e.Pos, nil)
	if got := s.hit(100, true); got != 67 {
		t.Fatalf("distant party member changed damage %d", got)
	}
	pos.X += 500
	d.hub.Relocate(g.Session, pos, world.MoveRelocate, 0)
	s = defenseFor(ctx, d, victim, e.Pos, nil)
	if got := s.hit(100, true); got != 100 || transferHate(d.hub, &rec).posted() {
		t.Fatal("broken links still apply")
	}
}

func TestGuardMultiHit(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	defenseRecord(t, 98805, z.ariaChar, z.bramChar, run("lnks", 1, 1500, 2, 1), run("lkdr", 4, 29, 0))
	sd := strikeDeps{retaliation: &d, hub: d.hub, chars: d.chars, eq: d.eq, items: d.items}
	before, _ := d.chars.GetByID(ctx, z.bramChar)
	m := z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x, 0, z.aria.z, 100, 0, 0, 0)
	var hits StrikeHits
	hits.add(StrikeHit{Damage: 10})
	hits.add(StrikeHit{Blocked: true})
	hits.add(StrikeHit{Damage: 10})
	got, _ := defendMonster(ctx, sd, z.ariaChar, *m, false, &hits, 20, 0)
	after, _ := d.chars.GetByID(ctx, z.bramChar)
	if got != 16 || hits.Blows[0].Damage != 8 || hits.Blows[2].Damage != 8 || before.HP-after.HP != 4 {
		t.Fatalf("two separate 29%% guards: %d, %v, HP lost %d", got, hits.List(), before.HP-after.HP)
	}
	for _, client := range []*strikeClient{z.aria, z.bram} {
		if n := opcodeCount(client.barrier(t), OpMonsterAttacked); n != 1 {
			t.Fatalf("shared HP push count %d", n)
		}
	}
}

func TestReflectedKillPaysOnce(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	defenseRecord(t, 98806, z.ariaChar, z.ariaChar, run("dmgr", 100, 100, 0, 150))
	sd := strikeDeps{retaliation: &d, hub: d.hub, chars: d.chars, eq: d.eq, items: d.items}
	before, _ := d.chars.GetByID(ctx, z.ariaChar)
	e, _ := d.hub.EntityByCharacterID(z.ariaChar)
	m := z.monsters.SpawnSpecies("jangan", strikeMangyang, e.Pos.X, e.Pos.Y, e.Pos.Z, 10, 0, 0, 77)
	for range 2 {
		got, _ := defendMonster(ctx, sd, z.ariaChar, *m, false, &StrikeHits{}, 10, 0)
		if got != 10 {
			t.Fatalf("reflection reduced the blow %d", got)
		}
	}
	after, _ := d.chars.GetByID(ctx, z.ariaChar)
	if after.Gold-before.Gold != 77 {
		t.Fatalf("reflected kill paid %d", after.Gold-before.Gold)
	}
	for _, cl := range []*strikeClient{z.aria, z.bram} {
		if n := opcodeCount(cl.barrier(t), OpMonsterDied); n != 1 {
			t.Fatalf("death events %d", n)
		}
	}
}

func TestPvPReflectDoesNotRecurse(t *testing.T) {
	z, d := defenseWorld(t)
	ctx := context.Background()
	a, _ := d.hub.EntityByCharacterID(z.ariaChar)
	b, _ := d.hub.EntityByCharacterID(z.bramChar)
	defenseRecord(t, 98807, z.ariaChar, z.ariaChar, run("dmgr", 100, 100, 100, 150))
	defenseRecord(t, 98808, z.bramChar, z.bramChar, run("dmgr", 100, 50, 25, 150))
	defenseRecord(t, 98809, z.bramChar, z.ariaChar, run("abnb", 150), run("st", 5000, 100, 3))
	before, _ := d.chars.GetByID(ctx, z.ariaChar)
	beforeB, _ := d.chars.GetByID(ctx, z.bramChar)
	out := pvpApply(ctx, d, a, pcTarget(b), []pvpHit{{damage: 8}, {damage: 8, magical: true}, {blocked: true}})
	after, _ := d.chars.GetByID(ctx, z.ariaChar)
	afterB, _ := d.chars.GetByID(ctx, z.bramChar)
	if out.total != 16 || before.HP-after.HP != 6 || beforeB.HP-afterB.HP != 16 {
		t.Fatalf("reflected %d vs %d, outcome %+v", before.HP-after.HP, beforeB.HP-afterB.HP, out)
	}
	if statusFX.characterCanMove(z.ariaChar) {
		t.Fatal("stun link failed to stun the attacker")
	}
	for _, cl := range []*strikeClient{z.aria, z.bram} {
		if n := opcodeCount(cl.barrier(t), OpPlayerStruck); n != 2 {
			t.Fatalf("expected primary plus reflection pushes, got %d", n)
		}
	}
}

func TestBardRecoveryLink(t *testing.T) {
	z, d := defenseWorld(t)
	defenseRecord(t, 98810, z.ariaChar, z.bramChar, run("lnks", 15, 700, 0, 0), run("lkdh", 0, 50, 8))
	d.mp.Set(z.bramChar, 0)
	recoverLinks(context.Background(), d, z.ariaChar, 10)
	if mp := d.mp.Current(z.bramChar, 100); mp != 5 {
		t.Fatalf("link paid %d", mp)
	}
	recoverLinks(context.Background(), d, z.ariaChar, 100)
	if mp := d.mp.Current(z.bramChar, 100); mp != 13 {
		t.Fatalf("cap paid %d", mp)
	}
}

func TestGuardTypeSelectors(t *testing.T) {
	for _, tc := range []struct {
		mask, percent     int32
		physical, magical bool
	}{
		{4, 29, true, false}, {8, 33, false, true}, {12, 20, true, true},
		{1, 40, true, true}, {2, 40, true, true}, {3, 40, true, true},
		{5, 40, true, false}, {10, 40, false, true}, {8, 100, true, true},
	} {
		kinds := guardTypes(tc.mask, tc.percent)
		if kinds.IsPhysical() != tc.physical || kinds.IsMagical() != tc.magical {
			t.Errorf("guard %+v selected %d", tc, kinds)
		}
	}
}
