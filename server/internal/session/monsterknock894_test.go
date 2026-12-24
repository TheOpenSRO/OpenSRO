package session

import (
	"bytes"
	"context"
	"math"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 894: monsters knock players down and back (monsterknock.go). Every id
// and number here is synthetic unless the comment says which retail row it
// mirrors.

// forceKnock makes both rolls land (the QA override, OPENSRO_QA_KNOCK_PERCENT)
// for one test.
func forceKnock(t *testing.T, percent int) {
	t.Helper()
	was := qaKnockPercent
	qaKnockPercent = percent
	t.Cleanup(func() { qaKnockPercent = was })
}

// knockSkill is a synthetic attack skill with a knockdown ('ko' [40, 10], the
// shape of a level-40 monster's row) and a knockback ('kb' [50, 50]).
func knockSkill(da int) combat.MonsterSkill {
	return combat.MonsterSkill{ID: 9894001, ReuseMs: 3000, Range: 10, AttMin: 15, AttMax: 15, Chance: 100, ActionMs: 2500,
		Knock: combat.SkillKnock{KO: [2]int{40, 10}, HasKO: true, KB: [2]int{50, 50}, HasKB: true, Da: da, ActionDurationMs: 900}}
}

// The knockdown's chance (FUN_0040fcb0, READ): min(75, round(ko1 x 2 ko0 /
// (targetLevel + ko0))). A level-17 'ko' [17, 20] (the shape of the lion
// clone's row) on a level-17 player is 20 %; [1, 30] on level 1 is 30 %, on
// level 50 1 %; a strong row is capped at 75.
func TestRound894KnockdownChanceTable(t *testing.T) {
	for _, c := range []struct{ ko0, ko1, lv, want int }{
		{17, 20, 17, 20}, {1, 30, 1, 30}, {1, 30, 50, 1}, {100, 100, 1, 75}, {40, 10, 20, 13},
	} {
		if got := knockdownChance(c.ko0, c.ko1, c.lv); got != c.want {
			t.Errorf("ko [%d %d] on level %d: %d %%, want %d", c.ko0, c.ko1, c.lv, got, c.want)
		}
	}
}

// The push: dist units along the line from the monster through the player,
// at the player's height -- 20 for a knockdown, kb[1] for a knockback.
func TestRound894KnockDestination(t *testing.T) {
	mon := world.Position{X: 10, Y: 99, Z: 0}
	at := world.Position{X: 0, Y: 3, Z: 0}
	if got := pushAlong(mon, at, knockdownPush); got != (world.Position{X: -20, Y: 3, Z: 0}) {
		t.Errorf("knockdown from (10, 0) on (0, 0): %+v, want (-20, 3, 0)", got)
	}
	got := pushAlong(world.Position{X: 0, Z: 0}, world.Position{X: 3, Z: 4}, 50)
	if math.Abs(got.X-33) > 1e-9 || math.Abs(got.Z-44) > 1e-9 {
		t.Errorf("knockback of 50 from the origin on (3, 4): %+v, want (33, 44)", got)
	}
	if got := pushAlong(at, at, 20); got != at {
		t.Errorf("a target on its attacker moved to %+v", got)
	}
}

// The rolls' order and holds (READ): a knockdown holds KO_RecoverTime (3000
// for every player) + the skill's ActionDuration + 500 ms and pushes 20; a
// knockback only when no knockdown landed, kb[1] units, 2 s.
func TestRound894RollsAndHolds(t *testing.T) {
	sk := knockSkill(0)
	var chances []int
	kind, dist, hold := rollPlayerKnock(sk, 20, func(c int, _ combat.ChanceKind) bool { chances = append(chances, c); return true })
	if kind != HitKindKnockdown || dist != 20 || hold != 4400*time.Millisecond {
		t.Errorf("knockdown: kind %d dist %g hold %v, want 4, 20, 3000+900+500 ms", kind, dist, hold)
	}
	if len(chances) != 1 || chances[0] != 13 {
		t.Errorf("knockdown rolled %v, want once at 13 %%", chances)
	}
	chances = nil
	kind, dist, hold = rollPlayerKnock(sk, 20, func(c int, k combat.ChanceKind) bool {
		chances = append(chances, c)
		return k == chanceMobKnockback
	})
	if kind != HitKindKnockback || dist != 50 || hold != 2*time.Second {
		t.Errorf("knockback: kind %d dist %g hold %v, want 5, 50, 2 s", kind, dist, hold)
	}
	if len(chances) != 2 || chances[1] != 50 {
		t.Errorf("rolled %v, want the knockdown and then kb[0] 50", chances)
	}
	sk.Knock.ActionDurationMs = 0
	if _, _, hold = rollPlayerKnock(sk, 20, func(int, combat.ChanceKind) bool { return true }); hold != 3500*time.Millisecond {
		t.Errorf("a skill with no ActionDuration holds %v, want 3.5 s", hold)
	}
	if kind, _, _ = rollPlayerKnock(combat.MonsterSkill{}, 20, func(int, combat.ChanceKind) bool { return true }); kind != 0 {
		t.Errorf("a skill with no ko or kb knocked: kind %d", kind)
	}
}

// knockPlayer on Aria (battle fixture, at the origin) from a monster 10 units
// east: a knockdown puts her 20 units west and records her down for 4.4 s; a
// blocked or killing blow, a sitter, and one already down are not knocked.
func TestRound894KnockPlayerGate(t *testing.T) {
	forceKnock(t, 100)
	f := startBattleFixture(t, 894, 0, 0)
	t.Cleanup(func() { forgetPlayerKnock(f.aria); motions.clear(f.aria) })
	forgetPlayerKnock(f.aria)
	mon := combat.Monster{ID: 9894100, Zone: "jangan", X: 10, Level: 40}
	sk := knockSkill(0)
	if k := knockPlayer(f.a.deps, mon, sk, f.aria, 20, 100, true); k.Kind != 0 {
		t.Fatalf("a blocked blow knocked: %+v", k)
	}
	if k := knockPlayer(f.a.deps, mon, sk, f.aria, 20, 0, false); k.Kind != 0 {
		t.Fatalf("a killing blow knocked: %+v", k)
	}
	if _, ok := motions.request(f.aria, MotionSit, time.Now()); !ok {
		t.Fatal("setup: the sit was refused")
	}
	if k := knockPlayer(f.a.deps, mon, sk, f.aria, 20, 100, false); k.Kind != 0 {
		t.Fatalf("a sitter (in the change) was knocked: %+v", k)
	}
	motions.clear(f.aria)
	start := time.Now()
	k := knockPlayer(f.a.deps, mon, sk, f.aria, 20, 100, false)
	if k.Kind != HitKindKnockdown {
		t.Fatalf("knockPlayer at 100 %%: %+v, want a knockdown", k)
	}
	e, _ := f.hub.EntityByCharacterID(f.aria)
	if math.Abs(e.Pos.X+20) > 1 || math.Abs(e.Pos.Z) > 1 {
		t.Errorf("Aria stands at (%g, %g) after the knockdown, want (-20, 0) give or take the truncation", e.Pos.X, e.Pos.Z)
	}
	d, ok := playerKnockOf(f.aria, time.Now())
	if !ok || !d.down {
		t.Fatalf("no knockdown recorded: %+v %v", d, ok)
	}
	if left := d.until.Sub(start); left < 4300*time.Millisecond || left > 4500*time.Millisecond {
		t.Errorf("down for %v, want 4.4 s (3000 + 900 + 500 ms)", left)
	}
	if k := knockPlayer(f.a.deps, mon, sk, f.aria, 20, 100, false); k.Kind != 0 {
		t.Errorf("a player already down was knocked again: %+v", k)
	}
	if !seatedCastRefused(refdata.SitGateActionOff, f.aria, time.Now()) {
		t.Error("an 'ao' cast by a knocked-down player was not refused (Skill_CheckUseConditions, READ)")
	}
	if seatedCastRefused(0, f.aria, time.Now()) {
		t.Error("a plain cast by a knocked-down player was refused: only 'ao' / 'pw' are (READ)")
	}
	if playerKnockedDown(f.aria, time.Now().Add(5*time.Second)) {
		t.Error("still down 5 s later")
	}
}

// monsterStrike carries the knock to the zone's message: a swing of a
// knocking skill at 100 % puts the knockdown on OpMonsterAttacked.
func TestRound894MonsterStrikeCarriesTheKnock(t *testing.T) {
	forceKnock(t, 100)
	f := startBattleFixture(t, 8942, 0, 0)
	t.Cleanup(func() { forgetPlayerKnock(f.aria) })
	forgetPlayerKnock(f.aria)
	mon := combat.Monster{ID: 9894200, Zone: "jangan", X: 0, Z: 10, Level: 40, AttackMin: 15, AttackMax: 15}
	out, err := monsterStrike(context.Background(), f.a.deps, mon, knockSkill(0), f.aria, 20)
	if err != nil || out.knock.Kind != HitKindKnockdown || out.blocked || out.died {
		t.Fatalf("the swing: %+v (err %v), want a knockdown", out, err)
	}
	msg := out.message(mon.ID, f.aria)
	got, err := DecodeMonsterAttacked(msg.Encode())
	if err != nil || got.Knock != out.knock {
		t.Fatalf("the push decodes knock %+v (err %v), want %+v", got.Knock, err, out.knock)
	}
	if e, _ := f.hub.EntityByCharacterID(f.aria); math.Abs(e.Pos.Z+20) > 1 {
		t.Errorf("Aria at z %g, want -20 (pushed south from the monster at z 10)", e.Pos.Z)
	}
}

// The AI waits on a downed target (INFERRED from FUN_0058d7a0, READ for a
// skill's use): a monster whose skill has no 'da' swings once -- the knock --
// and then not again while she is down; up again, it swings. A skill with
// 'da' does not wait.
func TestRound894AIWaitsOnADownedTarget(t *testing.T) {
	battleForTest(t, true)
	forceKnock(t, 100)
	for _, c := range []struct {
		da        int
		wantWhile int
		name      string
	}{{0, 1, "no 'da'"}, {50, 2, "'da' 50"}} {
		f := startBattleFixture(t, 8943+int64(c.da), 0, 0)
		forgetPlayerKnock(f.aria)
		t.Cleanup(func() { forgetPlayerKnock(f.aria) }) // the next test's player has her id
		sp := chaseMangyang
		sp.Skills = []combat.MonsterSkill{knockSkill(c.da)}
		m := f.monsters.SpawnSpecies("jangan", sp, 8, 0, 0, 100000, 0, 15, 0)
		now := aiT0
		monsterAITick(now)
		now = now.Add(MonsterAITick)
		noteStruck(f.monsters, m.ID, f.aria)
		f.rec.reset()
		// 12 s of ticks: at least two swings' worth (the hold after a swing
		// is D + rand % D, D the 3000 ms ReuseDelay: at most 6 s apart).
		for i := 0; i < 120; i++ {
			monsterAITick(now)
			now = now.Add(MonsterAITick)
			time.Sleep(time.Millisecond)
		}
		waitFor(t, time.Second, func() bool { return len(f.rec.strikesOf(m.ID)) >= c.wantWhile })
		time.Sleep(50 * time.Millisecond)
		strikes := f.rec.strikesOf(m.ID)
		if c.da == 0 && len(strikes) != 1 {
			t.Fatalf("%s: %d blows while she lay down, want the knocking one alone", c.name, len(strikes))
		}
		if c.da != 0 && len(strikes) < 2 {
			t.Fatalf("%s: %d blows, want the skill to go on swinging at a downed target", c.name, len(strikes))
		}
		if strikes[0].Knock.Kind != HitKindKnockdown {
			t.Fatalf("%s: the first blow carried knock %+v, want a knockdown", c.name, strikes[0].Knock)
		}
		if c.da != 0 {
			forgetPlayerKnock(f.aria)
			continue
		}
		// Up again: the next swing comes.
		forgetPlayerKnock(f.aria)
		forceKnock(t, 0)
		for i := 0; i < 60; i++ {
			monsterAITick(now)
			now = now.Add(MonsterAITick)
		}
		if !waitFor(t, 2*time.Second, func() bool { return len(f.rec.strikesOf(m.ID)) >= 2 }) {
			t.Fatalf("%s: no blow after she stood up", c.name)
		}
		// A blow still on its way would knock the next case's player down.
		for n := -1; n != len(f.rec.strikesOf(m.ID)); {
			n = len(f.rec.strikesOf(m.ID))
			time.Sleep(200 * time.Millisecond)
		}
		forceKnock(t, 100)
	}
}

// The wire: the knock is a strict suffix after the blow list. It round-trips;
// a decoder from before this round (wallFrom / skillFrom / hitsFrom, which
// DecodeMonsterAttacked was) reads every other field of the same payload as
// it was; and a blow without a knock is byte for byte what it was.
func TestRound894WireRoundTripAndOldDecoder(t *testing.T) {
	knock := PlayerKnock{Kind: HitKindKnockback, Region: 0x61a8, X: 1002, Y: -32, Z: 1020}
	var hits StrikeHits
	hits.add(StrikeHit{Damage: 11})
	hits.add(StrikeHit{Damage: 12, Critical: true})
	hits.add(StrikeHit{Damage: 0, Blocked: true})
	for _, base := range []MonsterAttacked{
		{MonsterID: 9894300, TargetCharacterID: 7, Damage: 20, TargetHP: 80},
		{MonsterID: 9894301, TargetCharacterID: 7, Damage: 20, TargetHP: 80, SkillID: 9894001},
		{MonsterID: 9894302, TargetCharacterID: 7, Damage: 23, TargetHP: 77, SkillID: 9894001, Hits: hits},
		{MonsterID: 9894303, TargetCharacterID: 7, Damage: 5, TargetHP: 95, Wall: WallInfo{Damage: 3, HP: 10, Max: 50}},
	} {
		plain := base.Encode()
		with := base
		with.Knock = knock
		data := with.Encode()
		got, err := DecodeMonsterAttacked(data)
		if err != nil || *got != with {
			t.Fatalf("round trip: %+v (err %v), want %+v", got, err, with)
		}
		if !bytes.Equal(data[:len(plain)], plain) {
			t.Errorf("monster %d: the payload's head changed under the knock", base.MonsterID)
		}
		if wallFrom(data[MonsterAttackedSize:]) != base.Wall || skillFrom(data) != base.SkillID || hitsFrom(data) != base.Hits {
			t.Errorf("monster %d: an older decoder reads wall %+v skill %d hits %+v, want %+v %d %+v", base.MonsterID,
				wallFrom(data[MonsterAttackedSize:]), skillFrom(data), hitsFrom(data), base.Wall, base.SkillID, base.Hits)
		}
		if old, err := DecodeMonsterAttacked(plain); err != nil || old.Knock.Kind != 0 {
			t.Errorf("monster %d: a payload without the knock decodes knock %+v (err %v)", base.MonsterID, old.Knock, err)
		}
	}
	if n := len((&MonsterAttacked{MonsterID: 1}).Encode()); n != MonsterAttackedSize {
		t.Errorf("a plain blow is %d bytes, want %d", n, MonsterAttackedSize)
	}
	bad := (&MonsterAttacked{MonsterID: 1, Knock: knock}).Encode()
	bad[len(bad)-PlayerKnockSize] = 9
	if got, _ := DecodeMonsterAttacked(bad); got.Knock.Kind != 0 {
		t.Errorf("a suffix of kind 9 decoded as a knock: %+v", got.Knock)
	}
}
