package session

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The counters' wire (round 897, docs/protocol/pvp.md 6).
func TestPKWire(t *testing.T) {
	if OpPKPenalty != 0x30CD || OpPKDaily != 0x30CE || OpPKTotal != 0x30D3 {
		t.Fatal("opcodes")
	}
	if got := EncodePKPenalty(2400); !bytes.Equal(got, []byte{0x60, 0x09, 0, 0}) {
		t.Fatalf("penalty % x", got)
	}
	if got := EncodePKDaily(7); !bytes.Equal(got, []byte{7}) {
		t.Fatalf("daily % x", got)
	}
	if got := EncodePKTotal(3); !bytes.Equal(got, []byte{3, 0}) {
		t.Fatalf("total % x", got)
	}
}

// pkFixture is two characters in a memory store with their books, outside
// any hub.
func pkFixture(t *testing.T) (*character.MemStore, int64, int64) {
	t.Helper()
	ctx := context.Background()
	chars := character.NewMemStore()
	a, _ := chars.Create(ctx, 1, "Attacker")
	v, _ := chars.Create(ctx, 2, "Victim")
	t.Cleanup(func() {
		for _, id := range []int64{a.ID, v.ID} {
			pkLeft(id)
			jobStates.Delete(id)
		}
		SetPlayerKilling(false)
	})
	for _, id := range []int64{a.ID, v.ID} {
		jobStates.Store(id, jobs.StateNone)
	}
	return chars, a.ID, v.ID
}

// A login reads the record and starts a murderer as a murderer, with no
// keeper while the penalty lasts (s:0x4e1120; round 945); a TotalPK with no
// penalty and no keeper gets one (OURS, for the original's "record
// empty"); a logout saves it.
func TestPKLoginAndSave(t *testing.T) {
	ctx := context.Background()
	chars, a, v := pkFixture(t)
	if err := chars.SetPK(ctx, a, character.PK{Daily: 3, Total: 2, Penalty: 1200}); err != nil {
		t.Fatal(err)
	}
	if err := chars.SetPK(ctx, v, character.PK{Total: 1}); err != nil {
		t.Fatal(err)
	}
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: a})
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: v})
	if s := pkStateOf(a); s != pvp.StateMurderer {
		t.Fatalf("state %d, want a murderer", s)
	}
	pks.mu.Lock()
	keeper, vKeeper := pks.m[a].keeper, pks.m[v].keeper
	pks.mu.Unlock()
	if keeper != 0 || vKeeper != pvp.KeeperSeconds {
		t.Fatalf("keepers %d and %d, want none for the murderer and a new one without a penalty", keeper, vKeeper)
	}
	// A second arrival (a warp) keeps the book it has.
	pks.mu.Lock()
	pks.m[a].c.Penalty = 600
	pks.mu.Unlock()
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: a})
	if c := pkCountersOf(a); c.Penalty != 600 {
		t.Fatalf("a warp reloaded the book: %+v", c)
	}
	pkLeft(a)
	got, _ := chars.PK(ctx, a)
	if got != (character.PK{Daily: 3, Total: 2, Penalty: 600}) {
		t.Fatalf("saved %+v", got)
	}
	if pkStateOf(a) != pvp.StateNeutral {
		t.Fatal("the book outlived the logout")
	}
}

// A murder attack makes an assaulter and holds the victim (s:0x4e25c0); the
// kill's credit makes a murderer (s:0x4e1f60, s:0x4eae70); the fight's end
// is the tick's (s:0x52aa90); off, no blow makes an assaulter.
func TestPKAssaultKillAndDecay(t *testing.T) {
	ctx := context.Background()
	chars, a, v := pkFixture(t)
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: a})
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: v})
	ea := world.Entity{CharacterID: a, Level: 40}
	ev := world.Entity{CharacterID: v, Level: 30}

	pkBlow(ctx, nil, ea, ev)
	if pkStateOf(a) != pvp.StateNeutral || pkHolds(a, v) {
		t.Fatal("with -player-killing off a blow made an assaulter")
	}
	SetPlayerKilling(true)
	pkBlow(ctx, nil, ea, ev)
	if pkStateOf(a) != pvp.StateAssaulter || !pkHolds(a, v) {
		t.Fatalf("state %d holds %v, want an assaulter holding the victim", pkStateOf(a), pkHolds(a, v))
	}
	// The victim is no assaulter, so he holds nobody.
	if pkHolds(v, a) {
		t.Fatal("a neutral victim held his attacker")
	}

	// The kill: level 40 on 30 (gap 10) -> TotalPK 1, 1200, DailyPK 1+2*2.
	pkChange(ctx, nil, a, func(c *pvp.Counters) pvp.Changed { return c.KillCredit(ea.Level, ev.Level) })
	if c := pkCountersOf(a); c != (pvp.Counters{Daily: 5, Total: 1, Penalty: 1200}) {
		t.Fatalf("counters %+v", c)
	}
	if pkStateOf(a) != pvp.StateMurderer {
		t.Fatalf("state %d, want a murderer", pkStateOf(a))
	}

	// The relation ages out; a murderer stays one while the penalty lasts.
	now := time.Now()
	for i := 0; i < pvp.RelationSeconds+1; i++ {
		pkTick(nil, now)
	}
	if pkHolds(a, v) || pkStateOf(a) != pvp.StateMurderer {
		t.Fatalf("after the fight: holds %v state %d", pkHolds(a, v), pkStateOf(a))
	}

	// Monster kills work the penalty off by the level gap (s:0x4eb6b0).
	pkWorkOff(ctx, nil, a, 40, 45)
	if c := pkCountersOf(a); c.Penalty != 1190 {
		t.Fatalf("work-off left %d, want 1190", c.Penalty)
	}

	// A revive empties the map; an assaulter is neutral again.
	pks.mu.Lock()
	pks.m[v].state = pvp.StateAssaulter
	pks.m[v].rel.Put(uint32(a))
	pks.mu.Unlock()
	pkRevived(nil, v)
	if pkStateOf(v) != pvp.StateNeutral || pkHolds(v, a) {
		t.Fatal("the revive kept the assault")
	}
}

// The keeper lowers TotalPK by 1 when it runs out and starts again while any
// is left; DailyPK goes to 0 when the server's day changes.
func TestPKKeeperAndDailyReset(t *testing.T) {
	ctx := context.Background()
	chars, a, _ := pkFixture(t)
	if err := chars.SetPK(ctx, a, character.PK{Daily: 4, Total: 2, Keeper: 2}); err != nil {
		t.Fatal(err)
	}
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: a})
	day := time.Date(2026, 3, 1, 23, 59, 58, 0, time.Local)
	pks.mu.Lock()
	pks.day = day
	pks.mu.Unlock()
	pkTick(nil, day)
	pkTick(nil, day.Add(time.Second))
	c := pkCountersOf(a)
	pks.mu.Lock()
	keeper := pks.m[a].keeper
	pks.mu.Unlock()
	if c.Total != 1 || keeper != pvp.KeeperSeconds {
		t.Fatalf("total %d keeper %d, want 1 and a new keeper", c.Total, keeper)
	}
	if c.Daily != 4 {
		t.Fatalf("daily %d before midnight", c.Daily)
	}
	pkTick(nil, day.Add(2*time.Second))
	if c := pkCountersOf(a); c.Daily != 0 {
		t.Fatalf("daily %d after midnight", c.Daily)
	}
	// The change is saved.
	if got, _ := chars.PK(ctx, a); got.Daily != 0 || got.Total != 1 {
		t.Fatalf("saved %+v", got)
	}
}

// OnDeath's SP and tail (s:0x4e6980): a flagged victim above level 10 loses
// 20 SP to a player, 60 to a monster; the penalty falls 200 / 600 and
// DailyPK by 1.
func TestPKDeathCost(t *testing.T) {
	ctx := context.Background()
	chars, a, _ := pkFixture(t)
	sp := skill.NewMemStore()
	SetPKSkills(sp)
	t.Cleanup(func() { SetPKSkills(nil) })
	if _, err := sp.AddSkillPoints(ctx, a, 100); err != nil {
		t.Fatal(err)
	}
	if err := chars.SetPK(ctx, a, character.PK{Daily: 2, Total: 1, Penalty: 1200}); err != nil {
		t.Fatal(err)
	}
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: a})
	victim := &character.Character{ID: a, Level: 30}
	pkDeathCost(ctx, nil, victim, pvp.CausePK, pvp.Flagged(pvp.CausePK, 1200))
	if c := pkCountersOf(a); c.Penalty != 1000 || c.Daily != 1 {
		t.Fatalf("after a PK death %+v", c)
	}
	if left, _ := sp.AddSkillPoints(ctx, a, 0); left != 80 {
		t.Fatalf("SP %d, want 80", left)
	}
	pkDeathCost(ctx, nil, victim, pvp.CauseMonster, true)
	if c := pkCountersOf(a); c.Penalty != 400 || c.Daily != 0 {
		t.Fatalf("after a monster death %+v", c)
	}
	if left, _ := sp.AddSkillPoints(ctx, a, 0); left != 20 {
		t.Fatalf("SP %d, want 20", left)
	}
	// A war death is not flagged and its tail changes nothing.
	if pvp.Flagged(pvp.CauseWar, 400) {
		t.Fatal("a war death flagged")
	}
	pkDeathCost(ctx, nil, victim, pvp.CauseWar, false)
	if c := pkCountersOf(a); c.Penalty != 400 {
		t.Fatalf("a war death changed the penalty: %+v", c)
	}
}

// The murderer's restrictions (decision D10): the stall (0x3c39), the
// return scrolls (0x1875), the resurrection scroll's halved EXP.
func TestPKMurdererRestrictions(t *testing.T) {
	ctx := context.Background()
	chars, a, _ := pkFixture(t)
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: a})
	if stallMurderer(world.Entity{CharacterID: a}) {
		t.Fatal("a neutral refused a stall")
	}
	setPKState(nil, a, pvp.StateMurderer)
	if !stallMurderer(world.Entity{CharacterID: a}) {
		t.Fatal("a murderer opened a stall")
	}
	if ScrollErrMurderer != 0x1875 {
		t.Fatal("the scroll's code")
	}
	if got := resurrectionExpFor(1001, 100, true); got != 501 {
		t.Fatalf("a murderer's scroll gave %d, want 501", got)
	}
	if got := resurrectionExpFor(1001, 100, false); got != 1001 {
		t.Fatalf("a scroll gave %d, want 1001", got)
	}
}

// The battle state's start and end (decision D8): 0x30BF {uid, 8, 1 / 0} to
// the player and the view, told by the tick; row 25 while it lasts.
func TestPKBattleStateBroadcast(t *testing.T) {
	f := startDeadWorldFixture(t)
	t.Cleanup(func() {
		battleStates.Delete(f.aria)
		battleTold.Delete(f.aria)
	})
	now := time.Now()
	// Earlier tests' fighters (the same ids) are no part of this one.
	battleStates.Range(func(k, _ any) bool { battleStates.Delete(k); return true })
	battleTold.Range(func(k, _ any) bool { battleTold.Delete(k); return true })
	markBattle(f.hub, f.aria, now)
	if !f.nothing(t, f.connA, f.rA) {
		t.Fatal("the blow itself told the battle state")
	}
	both := func(v byte) {
		t.Helper()
		want := (&StateChange{ObjectID: uint32(f.aria), Kind: StateKindBattle, Value: v}).Encode()
		for _, got := range [][]byte{f.read(t, f.connA, f.rA).Data, f.read(t, f.connB, f.rB).Data} {
			if !bytes.Equal(got, want) {
				t.Fatalf("got % x, want % x", got, want)
			}
		}
	}
	battleTick(f.hub, now)
	both(1)
	e, _ := f.hub.EntityByCharacterID(f.aria)
	rec, _, err := pcspawn.Decode(playerRecord(viewDeps{ctx: context.Background(), hub: f.hub, chars: f.chars}, e, now), nil)
	if err != nil || rec.BattleState != 1 {
		t.Fatalf("row 25: %d (err %v)", rec.BattleState, err)
	}
	battleTick(f.hub, now.Add(time.Second))
	if !f.nothing(t, f.connA, f.rA) {
		t.Fatal("the start was told twice")
	}
	battleTick(f.hub, now.Add((battleSeconds+1)*time.Second))
	both(0)
}

// Row 23 is the PvP state; a cape enemy's kill revives in place whatever the
// option (GObjPC_HandleResurrectMsg_053's cause-2 arm).
func TestPKSpawnRowAndCapeRevive(t *testing.T) {
	f := startDeadWorldFixture(t)
	t.Cleanup(func() {
		noteCapeDeath(f.aria, false)
		pkLeft(f.aria)
		pkLeft(f.bram)
	})
	setPKState(f.hub, f.aria, pvp.StateMurderer)
	// The state's 0x30BF kind 7 reaches Aria and Bram.
	for _, c := range []struct {
		who string
		p   func() []byte
	}{
		{"Aria", func() []byte { return f.read(t, f.connA, f.rA).Data }},
		{"Bram", func() []byte { return f.read(t, f.connB, f.rB).Data }},
	} {
		want := (&StateChange{ObjectID: uint32(f.aria), Kind: StateKindPvP, Value: pvp.StateMurderer}).Encode()
		if got := c.p(); !bytes.Equal(got, want) {
			t.Fatalf("%s got % x, want % x", c.who, got, want)
		}
	}
	e, _ := f.hub.EntityByCharacterID(f.aria)
	rec, _, err := pcspawn.Decode(playerRecord(viewDeps{ctx: context.Background(), hub: f.hub, chars: f.chars}, e, time.Now()), nil)
	if err != nil || rec.PVPState != pvp.StateMurderer {
		t.Fatalf("row 23: %d (err %v)", rec.PVPState, err)
	}

	f.setLevel(t, f.aria, 50)
	f.kill(t, f.aria, time.Now())
	noteCapeDeath(f.aria, true)
	f.send(t, f.connA, OpRevive, []byte{ReviveOptionReturnPoint})
	p := f.read(t, f.connA, f.rA)
	if p.Opcode != OpReviveResult {
		t.Fatalf("got %#04x, want the revive in place", p.Opcode)
	}
	if res, err := DecodeReviveResult(p.Data); err != nil || res.Error != "" {
		t.Fatalf("revive %+v (err %v)", res, err)
	}
}
