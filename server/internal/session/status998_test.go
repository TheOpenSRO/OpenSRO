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

// A Warlock's disease should make later effects easier to land on the
// same monster. Zero chance makes the transition observable with the
// suite's deterministic dice. Verify both a curse and an elemental roll.
func TestMonsterDisease998(t *testing.T) {
	fx := statusFXForTest(t)
	z, d := defenseWorld(t)
	m := z.monsters.SpawnSpecies("jangan", strikeMangyang, z.aria.x, 0, z.aria.z, 10000, 0, 15, 0)
	at := time.Now()
	cast := func(source int64, params string, now time.Time) uint32 {
		return fx.applyToMonster(d, source, &refdata.Skill{StatusParams: params}, m.ID, now)
	}
	const probe = "cssr:15000,0,9,35;es:20,0,50"
	if got := cast(z.ariaChar, probe, at); got != 0 {
		t.Fatalf("healthy target: %#x", got)
	}
	if got := cast(z.ariaChar, "ds:2000,100,9,20", at); got != 1<<15 {
		t.Fatalf("disease: %#x", got)
	}
	if got := cast(z.bramChar, probe, at); got != 1<<19|1<<2 {
		t.Fatalf("follow-up: %#x", got)
	}
	if got := monsterDefence(*m).parry; got != combat.MonsterParryRate(*m)*0.5 {
		t.Fatalf("shocked parry %v", got)
	}
	// Read past the status broadcasts queued by the two attackers.
	z.aria.write(t, OpAttack, (&AttackRequest{CharacterName: z.aria.name, TargetMonsterID: m.ID}).Encode())
	_, packet := z.aria.readUntil(t, OpAttackResult, time.Second)
	if packet == nil {
		t.Fatal("missing attack result")
	}
	res, err := DecodeAttackResult(packet.Data)
	if err != nil || res.Error != "" {
		t.Fatalf("attack: %+v %v", res, err)
	}
	if got, want := int(res.PlayerDamageTaken), int(nakedBlow)*65/100; got != want {
		t.Fatalf("powerless monster dealt %d, want %d", got, want)
	}
	fx.step(context.Background(), at.Add(time.Minute))
	if got := cast(z.bramChar, probe, at.Add(time.Minute)); got != 0 || fx.monsterDealtFactor(m.ID) != 1 || monsterDefence(*m).parry != combat.MonsterParryRate(*m) {
		t.Fatalf("stale modifiers after expiry: %#x", got)
	}
}

func TestMonsterCurses998(t *testing.T) {
	fx := statusFXForTest(t)
	strike := func(id int64, at int) *refdata.Skill {
		row := r785Rows()[r785Link]
		row.ID, row.GroupID, row.AttackType = id, id, at
		row.DamageMin, row.DamageMax = 500, 500
		row.ParamWords = words(0, run("att", at, 100, 500, 500, 100))
		return row
	}
	phys, mag := strike(998001, 5), strike(998002, 9)
	curse := r785Rows()[r785Link]
	curse.ID, curse.GroupID = 998003, 998003
	curse.StatusParams = "cspd:60000,100,9,200"
	curse.ParamWords = words(0, run("cspd", 60000, 100, 9, 200))
	curse.NoCombatParam, curse.ZeroDamage = true, true
	w := startR785World(t, phys, mag, curse)
	m := w.monsters.Spawn(w.me.Zone, "Dummy", w.me.Pos.X+10, w.me.Pos.Y, w.me.Pos.Z, 100000, 100, 0, 0)
	cast := func(row *refdata.Skill) int {
		result := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: m.ID})
		if row == curse {
			return 0
		}
		if result.Action == nil || len(result.Action.Targets) == 0 || len(result.Action.Targets[0].Hits) == 0 {
			t.Fatalf("missing damage from skill %d", row.ID)
		}
		return int(result.Action.Targets[0].Hits[0].Damage)
	}
	// 505 raw, 100 defense. At level 1 the two balances are 36/48
	// and 20/32. Truncate only after the final damage multiplier.
	a, b := cast(phys), cast(mag)
	if a != 303 || b != 253 {
		t.Fatalf("baseline %d/%d", a, b)
	}
	cast(curse)
	if p, q := cast(phys), cast(mag); p != 356 || q != b {
		t.Fatalf("decay: %d/%d -> %d/%d", a, b, p, q)
	}
	d := combatDeps{hub: w.hub, monsters: w.monsters, chars: w.chars}
	fx.applyToMonster(d, w.aria, &refdata.Skill{StatusParams: "csmd:60000,100,9,25"}, m.ID, time.Now())
	if p, q := cast(phys), cast(mag); p != 356 || q != 268 {
		t.Fatalf("both cuts: %d/%d -> %d/%d", a, b, p, q)
	}
	fx.applyToMonster(d, w.aria, &refdata.Skill{StatusParams: "csit:60000,100,9,35"}, m.ID, time.Now())
	if p, q := cast(phys), cast(mag); p != 480 || q != 362 {
		t.Fatalf("dissociation: %d/%d -> %d/%d", a, b, p, q)
	}
	fx.forgetMonster(m.ID)
	if p, q := cast(phys), cast(mag); p != a || q != b {
		t.Fatalf("cleared: %d/%d -> %d/%d", a, b, p, q)
	}
}

func TestShockRefresh998(t *testing.T) {
	fx, z, _ := startStatusEnds847(t)
	ctx := context.Background()
	d := strikeDeps{chars: z.chars, eq: z.eq, items: z.items, hub: z.hub}
	parry := func() float64 { return playerEra(ctx, z.ariaChar, 1, d.eq, d.items) }
	before := parry()
	check := func(expected float64) {
		t.Helper()
		_, p := z.aria.readUntil(t, OpCharacterStatsResult, time.Second)
		if p == nil {
			t.Fatal("missing stat refresh")
		}
		res, err := DecodeCharacterStatsResult(p.Data)
		if err != nil || res.ParryRate != int32(expected) || parry() != expected {
			t.Fatalf("panel %+v err %v, combat %v want %v", res, err, parry(), expected)
		}
	}
	// Percent first, then flat. The combination leaves zero strength:
	// 20 * (1 - 50/100) - 10. The same strike must work once it ends.
	runs := runs881(t, 3, word881("bgra"), 4, 50, word881("reat"), 4, 10)
	spec := buff.Spec{SkillID: 99883, GroupID: 99883, CasterID: z.ariaChar, DuraMs: 30000,
		Stats: buff.StatContributions(runs, 3, 2)}
	if _, _, refusal, _ := buffBooks.Start(z.ariaChar, spec, time.Now()); refusal != 0 {
		t.Fatalf("resist buff refused: %v", refusal)
	}
	t.Cleanup(func() { buffBooks.EndAll(z.ariaChar) })
	shock := func() {
		fx.applyToCharacter(ctx, d, combat.Monster{ID: 99880}, combat.MonsterSkill{ID: 99881, Status: "es:20,100,50"}, z.ariaChar)
	}
	shock()
	if fx.characterMask(z.ariaChar) != 0 || parry() != before {
		t.Fatal("fully resisted shock reduced parry")
	}
	buffBooks.EndAll(z.ariaChar)
	apply := func() {
		t.Helper()
		shock()
		check(before * 0.5)
	}
	apply()
	fx.cureCharacter(z.hub, z.ariaChar, statuseffect.CureRule{HasCurt: true, CurtMask: 1 << 2, CurtStrength: 21})
	check(before)
	apply()
	fx.step(ctx, time.Now().Add(time.Minute))
	check(before)
}

// The control TestYeohaDrawsItsLongSkillAndSwingsFromAfar uses the same
// seed and distance. Myopia cuts the 100-unit skill to 41, putting the
// player just beyond reach. Neither collision radius is reduced.
func TestMyopiaChase998(t *testing.T) {
	fx := statusFXForTest(t)
	battleForTest(t, true)
	f := startBattleFixture(t, 2, 0, 0)
	m := f.monsters.SpawnSpecies("jangan", testYeoha, 60, 0, 0, 1000, 0, 15, 0)
	monsterAITick(aiT0)
	d := combatDeps{hub: f.hub, monsters: f.monsters, chars: f.chars}
	if bit := fx.applyToMonster(d, f.aria, &refdata.Skill{StatusParams: "my:30000,100,11,59"}, m.ID, time.Now()); bit != 1<<10 {
		t.Fatalf("myopia: %#x", bit)
	}
	noteStruck(f.monsters, m.ID, f.aria)
	f.rec.reset()
	monsterAITick(aiT0.Add(MonsterAITick))
	armed, _ := armedSkillOf(t, f.a, m.ID)
	moves := f.rec.of(m.ID)
	if armed.Range != 100 || len(moves) != 1 || moves[0].DestX != 44 || len(f.rec.strikesOf(m.ID)) != 0 {
		t.Fatalf("expected a chase to 11 + 4 + round(41 * 0.7), skill %+v moves %+v", armed, moves)
	}
	fx.step(context.Background(), time.Now().Add(time.Minute))
	if got := fx.monsterRange(m.ID, 100); got != 100 {
		t.Fatalf("after expiry range %g", got)
	}
}

func TestPlayerMyopia998(t *testing.T) {
	z, _ := defenseWorld(t)
	d := strikeDeps{chars: z.chars, eq: z.eq, items: z.items, hub: z.hub}
	id := z.ariaChar
	statusFX.applyToCharacter(context.Background(), d, combat.Monster{ID: 99880}, combat.MonsterSkill{ID: 99889, Status: "my:30000,100,9,53"}, id)
	if got := statusFX.playerRange(id, 200); got != 94 {
		t.Fatalf("myopia range %v", got)
	}
	_, pkt := z.aria.readUntil(t, OpObjectStatus, time.Second)
	if pkt == nil {
		t.Fatal("missing status update")
	}
	msg, err := DecodeObjectStatus(pkt.Data)
	if err != nil || msg.MyopiaPercent != 53 || len(msg.Levels) != 1 || msg.Levels[0] != 9 {
		t.Fatalf("status %+v, %v", msg, err)
	}
	old, err := DecodeObjectStatus(pkt.Data[:len(pkt.Data)-1])
	if err != nil || old.MyopiaPercent != 0 {
		t.Fatalf("legacy %+v, %v", old, err)
	}
	statusFX.step(context.Background(), time.Now().Add(time.Minute))
	if got := statusFX.playerRange(id, 200); got != 200 {
		t.Fatalf("after expiry %v", got)
	}
}
