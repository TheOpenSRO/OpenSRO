package session

// Round 894: the monster's threat table, wired. Every id and value below is
// synthetic.

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// threatStage is a Mangyang at the origin under -monster-battle, Aria and
// Bram standing where the test puts them, the brain hatched into IDLE.
type threatStage struct {
	f    *battleFixture
	m    combat.Monster
	bram int64
	now  time.Time
}

func startThreatStage(t *testing.T, seed int64, ariaX, ariaZ, bramX, bramZ float64) *threatStage {
	t.Helper()
	battleForTest(t, true)
	f := startBattleFixture(t, seed, ariaX, ariaZ)
	s := &threatStage{f: f}
	s.bram = s.addPlayer(t, "Bram", bramX, bramZ)
	s.m = *f.monsters.SpawnSpecies("jangan", chaseMangyang, 0, 0, 0, 100000, 0, 1, 0)
	s.now = aiT0
	s.tick() // the brain hatches into IDLE
	return s
}

// addPlayer creates a character and stands it in jangan at (x, z).
func (s *threatStage) addPlayer(t *testing.T, name string, x, z float64) int64 {
	t.Helper()
	c, err := s.f.chars.Create(context.Background(), 1, name)
	if err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	s.f.hub.Enter(gateway.NewTestSession(uint64(89400+c.ID)), c.ID, name, 1, "jangan", world.Position{X: x, Z: z})
	return c.ID
}

func (s *threatStage) blow(attacker int64, hate int) {
	noteBlow(s.f.monsters, s.m.ID, attacker, blowRecord{attacker: attacker, damage: max(hate, 0), hate: hate})
}

func (s *threatStage) tick() {
	monsterAITick(s.now)
	s.now = s.now.Add(MonsterAITick)
}

// seats reads the brain's threat table, target and attack interval.
func (s *threatStage) seats(t *testing.T) (ai.ThreatTable, int64, int) {
	t.Helper()
	s.f.a.mu.Lock()
	defer s.f.a.mu.Unlock()
	b := s.f.a.brains[s.m.ID]
	if b == nil {
		t.Fatal("the monster has no brain")
	}
	return b.threat, b.target, b.attackInterval
}

func (s *threatStage) setRule(t *testing.T, rule uint8) {
	t.Helper()
	s.f.a.mu.Lock()
	s.f.a.brains[s.m.ID].retarget = rule
	s.f.a.mu.Unlock()
}

// The engaging blow books ftol(raw x 1.15f) -- 20 books 22 -- and a blow in
// BATTLE books the raw hate.
func TestThreat894FirstBlowBooksX115ThenRaw(t *testing.T) {
	s := startThreatStage(t, 8941, 60, 0, -60, 0)
	s.blow(s.f.aria, 20)
	s.tick()
	tt, target, _ := s.seats(t)
	if st := stateOf(t, s.f.a, s.m.ID); st != ai.StateBattle || target != s.f.aria {
		t.Fatalf("after the first blow: %v targeting %d; want BATTLE on Aria %d", st, target, s.f.aria)
	}
	if tt.Target.ID != s.f.aria || tt.Target.Hate != 22 || tt.Target.Hits != 1 || tt.Target.Damage != 20 {
		t.Fatalf("the engaging blow's seat %+v; want Aria with hate 22 (20 x 1.15f, chopped), 1 hit, 20 damage", tt.Target)
	}
	s.blow(s.f.aria, 20)
	s.tick()
	if tt, _, _ = s.seats(t); tt.Target.Hate != 42 || tt.Target.Hits != 2 {
		t.Fatalf("a blow in BATTLE: seat %+v; want hate 22 + 20 = 42, 2 hits", tt.Target)
	}
}

// THE RED: Aria (60 east) engages the monster with 20 (22 booked); Bram (60
// west) hits for 10 -- a challenger with less hate, kept out -- then 15 more,
// 25 > 22: the seats swap, the monster faces Bram, and the leg it is sent next
// runs west, to the stop distance from Bram. Before round 894 the monster
// kept its first attacker whatever the second did.
func TestThreat894ChallengerOutHatesAndTheNextLegAimsAtIt(t *testing.T) {
	s := startThreatStage(t, 8942, 60, 0, -60, 0)
	s.blow(s.f.aria, 20)
	s.tick()
	if _, _, iv := s.seats(t); iv != 3000 {
		t.Fatalf("the attack interval after BATTLE's first draw is %d; want the ReuseDelay 3000 (no jitter generator)", iv)
	}
	s.blow(s.bram, 10)
	s.tick()
	tt, target, _ := s.seats(t)
	if target != s.f.aria || tt.Challenger.ID != s.bram || tt.Challenger.Hate != 10 {
		t.Fatalf("a weaker challenger: target %d, challenger %+v; want Aria kept, Bram seated with 10", target, tt.Challenger)
	}
	before := len(s.f.rec.of(s.m.ID))
	s.blow(s.bram, 15)
	s.tick()
	tt, target, _ = s.seats(t)
	if target != s.bram || tt.Target.Hate != 25 || tt.Challenger.ID != s.f.aria || tt.Challenger.Hate != 22 {
		t.Fatalf("after Bram's 25 > Aria's 22: target %d, seats %+v; want Bram (25) facing, Aria (22) the challenger", target, tt)
	}
	moves := s.f.rec.of(s.m.ID)[before:]
	if len(moves) == 0 {
		t.Fatal("no leg was sent on the retarget tick")
	}
	cur, _ := s.f.monsters.Get(s.m.ID)
	last := moves[len(moves)-1]
	if float64(last.DestX) >= cur.X {
		t.Fatalf("the leg after the retarget runs to x %.1f from x %.1f; want west, toward Bram at -60", last.DestX, cur.X)
	}
	if d := math.Hypot(float64(last.DestX)+60, float64(last.DestZ)); math.Abs(d-10) > 1.5 {
		t.Errorf("the leg ends %.1f from Bram; want about 10 (the stop distance)", d)
	}
}

// The idle window: with an attack interval of 3000 the target may go 2 x
// 3000 ms without hitting; a challenger with LESS hate hitting 5900 ms after
// the target's last hit is kept out, at 6000 ms it swaps in (unsigned,
// inclusive).
func TestThreat894IdleWindowSwapsAtTwoIntervals(t *testing.T) {
	s := startThreatStage(t, 8943, 60, 0, -60, 0)
	engaged := s.now
	s.blow(s.f.aria, 50)
	s.tick()
	for s.now.Before(engaged.Add(5900 * time.Millisecond)) {
		s.tick()
	}
	if _, target, iv := s.seats(t); target != s.f.aria || iv != 3000 {
		t.Fatalf("setup: target %d interval %d; want Aria and 3000", target, iv)
	}
	s.blow(s.bram, 1)
	s.tick() // 5900 ms after Aria's blow
	if _, target, _ := s.seats(t); target != s.f.aria {
		t.Fatalf("at 5900 ms the target is %d; want Aria kept (the window is 6000)", target)
	}
	s.blow(s.bram, 1)
	s.tick() // 6000 ms
	if tt, target, _ := s.seats(t); target != s.bram || tt.Challenger.ID != s.f.aria {
		t.Fatalf("at 6000 ms: target %d, challenger %d; want Bram facing, Aria the challenger", target, tt.Challenger.ID)
	}
}

// A third, untracked attacker takes the target seat only when it stands
// FARTHER than the target (the old target becomes the challenger, the
// newcomer starts with one hit and no hate); a nearer one is ignored.
func TestThreat894ThirdAttackerFartherTakesTheSeat(t *testing.T) {
	for _, c := range []struct {
		name      string
		cassZ     float64
		wantCass  bool
		challenge string
	}{{"farther", 50, true, "Aria"}, {"nearer", 10, false, "Bram"}} {
		t.Run(c.name, func(t *testing.T) {
			s := startThreatStage(t, 8944, 30, 0, -20, 0)
			cass := s.addPlayer(t, "Cass", 0, c.cassZ)
			s.blow(s.f.aria, 50)
			s.tick()
			s.blow(s.bram, 10)
			s.tick()
			s.blow(cass, 5)
			s.tick()
			tt, target, _ := s.seats(t)
			if c.wantCass {
				if target != cass || tt.Target.Hits != 1 || tt.Target.Hate != 0 || tt.Challenger.ID != s.f.aria {
					t.Fatalf("a farther third attacker: target %d, seats %+v; want Cass (1 hit, 0 hate), Aria the challenger", target, tt)
				}
				return
			}
			if target != s.f.aria || tt.Challenger.ID != s.bram {
				t.Fatalf("a nearer third attacker: target %d, seats %+v; want Aria and Bram kept", target, tt)
			}
		})
	}
}

// Rule 0 keeps the first attacker whatever the hate; rule 1 follows the
// latest; the brain takes its rule from its tactics row's column 9, rule 2
// without a row.
func TestThreat894RetargetRules(t *testing.T) {
	s := startThreatStage(t, 8945, 60, 0, -60, 0)
	s.setRule(t, ai.RetargetKeepFirst)
	s.blow(s.f.aria, 20)
	s.tick()
	s.blow(s.bram, 100)
	s.tick()
	if tt, target, _ := s.seats(t); target != s.f.aria || tt.Challenger.ID != s.bram || tt.Challenger.Hate != 100 {
		t.Fatalf("rule 0: target %d, challenger %+v; want Aria kept with Bram (100) credited", target, tt.Challenger)
	}
	s.setRule(t, ai.RetargetLatest)
	s.blow(s.bram, 1)
	s.tick()
	if _, target, _ := s.seats(t); target != s.bram {
		t.Fatalf("rule 1: target %d; want the latest attacker Bram", target)
	}
	if b := s.f.a.buildBrain(combat.Monster{ID: 894999, Tactics: &combat.Tactics{ChangeTarget: 0}}, false); b.retarget != 0 {
		t.Errorf("a row's column 9 of 0 gives rule %d", b.retarget)
	}
	if b := s.f.a.buildBrain(combat.Monster{ID: 894998}, false); b.retarget != ai.RetargetByHate {
		t.Errorf("no tactics row gives rule %d; want RetargetByHate (OURS)", b.retarget)
	}
}

// A blow that leaves the target's hate below 1 drops it: BATTLE goes to IDLE
// and both seats are cleared; the attack interval stays.
func TestThreat894ZeroHateGoesIdle(t *testing.T) {
	s := startThreatStage(t, 8946, 60, 0, -60, 0)
	s.blow(s.f.aria, 20)
	s.tick()
	s.blow(s.bram, 5)
	s.tick()
	s.blow(s.f.aria, -100)
	s.tick()
	tt, target, iv := s.seats(t)
	if st := stateOf(t, s.f.a, s.m.ID); st == ai.StateBattle {
		t.Fatalf("after the target's hate fell below 1 the monster is still in BATTLE (target %d)", target)
	}
	if target != 0 || tt != (ai.ThreatTable{}) {
		t.Fatalf("after the drop: target %d, seats %+v; want both cleared", target, tt)
	}
	if iv != 3000 {
		t.Fatalf("the attack interval is %d after the fight; want 3000 kept", iv)
	}
}

// Two blows drained on one tick are both credited, in order: Aria's 20 on her
// seat and Bram's 10 on the challenger's.
func TestThreat894TwoBlowsInOneTickBothCredited(t *testing.T) {
	s := startThreatStage(t, 8947, 60, 0, -60, 0)
	s.blow(s.f.aria, 20)
	s.tick()
	s.blow(s.f.aria, 20)
	s.blow(s.bram, 10)
	s.tick()
	tt, target, _ := s.seats(t)
	if target != s.f.aria || tt.Target.Hate != 42 || tt.Target.Hits != 2 || tt.Challenger.ID != s.bram || tt.Challenger.Hate != 10 {
		t.Fatalf("two blows on one tick: target %d, seats %+v; want Aria 42 (2 hits), Bram 10", target, tt)
	}
}

// Before its first skill draw a monster's attack interval is 0, and the
// unsigned idle test 0 <= now - lastHit lets ANY challenger in: Aria's 50
// engages and Bram's 1 on the same tick takes the target.
func TestThreat894IntervalZeroBeforeTheFirstDraw(t *testing.T) {
	s := startThreatStage(t, 8948, 60, 0, -60, 0)
	if _, _, iv := s.seats(t); iv != 0 {
		t.Fatalf("a new brain's interval is %d; want 0", iv)
	}
	s.blow(s.f.aria, 50)
	s.blow(s.bram, 1)
	s.tick()
	tt, target, iv := s.seats(t)
	if target != s.bram || tt.Challenger.ID != s.f.aria || tt.Challenger.Hate != 57 {
		t.Fatalf("interval 0: target %d, seats %+v; want Bram facing, Aria (57 = 50 x 1.15f) the challenger", target, tt)
	}
	if iv != 3000 {
		t.Fatalf("after BATTLE's first tick the interval is %d; want 3000", iv)
	}
}

// Leaving BATTLE clears both seats (ResetThreat at BATTLE::OnLeave, then
// IDLE's SetTarget(0)), and the interval persists.
func TestThreat894LeavingBattleClears(t *testing.T) {
	s := startThreatStage(t, 8949, 60, 0, -60, 0)
	s.blow(s.f.aria, 20)
	s.tick()
	s.blow(s.bram, 5)
	s.tick()
	if tt, _, _ := s.seats(t); tt.Challenger.ID != s.bram {
		t.Fatalf("setup: seats %+v", tt)
	}
	// Aria leaves the world: the 0x23 exit.
	e, ok := s.f.hub.EntityByCharacterID(s.f.aria)
	if !ok {
		t.Fatal("Aria is not in the world")
	}
	s.f.hub.Leave(e.Session)
	s.tick()
	tt, target, iv := s.seats(t)
	if st := stateOf(t, s.f.a, s.m.ID); st == ai.StateBattle {
		t.Fatal("the monster is still in BATTLE with its target gone")
	}
	if target != 0 || tt != (ai.ThreatTable{}) || iv != 3000 {
		t.Fatalf("after leaving BATTLE: target %d, seats %+v, interval %d; want cleared seats and the interval 3000", target, tt, iv)
	}
}

// A damage-over-time tick (OURS, status.go) engages an idle monster but is
// ignored by one in BATTLE: no credit, no retarget.
func TestThreat894ADotTickDoesNotCreditInBattle(t *testing.T) {
	s := startThreatStage(t, 8950, 60, 0, -60, 0)
	s.blow(s.f.aria, 20)
	s.tick()
	noteBlow(s.f.monsters, s.m.ID, s.bram, blowRecord{attacker: s.bram, damage: 500, hate: 500, dotTick: true})
	s.tick()
	if tt, target, _ := s.seats(t); target != s.f.aria || tt.Challenger.ID != 0 {
		t.Fatalf("a tick in BATTLE: target %d, challenger %+v; want Aria and no challenger", target, tt.Challenger)
	}
}

// A record with no damage, hate or percent -- a fully blocked blow -- is not
// posted (s:0x593800): the monster is not engaged.
func TestThreat894AnEmptyRecordEngagesNothing(t *testing.T) {
	s := startThreatStage(t, 8951, 60, 0, -60, 0)
	s.blow(s.f.aria, 0)
	s.tick()
	if st := stateOf(t, s.f.a, s.m.ID); st == ai.StateBattle {
		t.Fatal("an empty record engaged the monster")
	}
}

// The aggro link forwards the RAW hate down its ladder: a neighbour already
// in BATTLE is only credited (Aria seated as its challenger with 40, its
// target kept though 40 > 1), the next is engaged with half, 20; the victim
// books 40 x 1.15f = 45 with the damage the link zeroed.
func TestThreat894LinkedNeighbourInBattleOnlyCredits(t *testing.T) {
	battleForTest(t, true)
	s := startLinkStage(t, 8952, 2, 0, 500, standardSpots)
	cass, err := s.f.chars.Create(context.Background(), 1, "Cass")
	if err != nil {
		t.Fatalf("creating Cass: %v", err)
	}
	s.f.hub.Enter(gateway.NewTestSession(89452), cass.ID, "Cass", 1, "jangan", world.Position{X: 30, Z: 60})
	now := aiT0
	monsterAITick(now)
	now = now.Add(MonsterAITick)
	noteStruck(s.f.monsters, s.ids[1], cass.ID) // B fights Cass (hate 1); solo, nothing links
	monsterAITick(now)
	now = now.Add(MonsterAITick)
	noteBlow(s.f.monsters, s.ids[0], s.f.aria, blowRecord{attacker: s.f.aria, damage: 40, hate: 40})
	monsterAITick(now)
	if got := s.battling(t); got != "ABC" {
		t.Fatalf("in BATTLE %q; want ABC", got)
	}
	seat := func(id int64) ai.ThreatTable {
		s.f.a.mu.Lock()
		defer s.f.a.mu.Unlock()
		return s.f.a.brains[id].threat
	}
	if b := seat(s.ids[1]); b.Target.ID != cass.ID || b.Challenger.ID != s.f.aria || b.Challenger.Hate != 40 {
		t.Fatalf("B (in BATTLE) after the link: %+v; want Cass kept, Aria credited 40 as the challenger", b)
	}
	if c := seat(s.ids[2]); c.Target.ID != s.f.aria || c.Target.Hate != 20 {
		t.Fatalf("C (linked second) %+v; want Aria with the halved 20", c)
	}
	if a := seat(s.ids[0]); a.Target.ID != s.f.aria || a.Target.Hate != 45 || a.Target.Damage != 0 {
		t.Fatalf("A (the victim) %+v; want Aria with 45 (40 x 1.15f chopped) and the damage the link zeroed", a)
	}
}

// The hate of a cast's hits, per hit (READ s:0x5903ec..0x590589): every hit
// that resolved damage adds it and then tant's terms on the running total, the
// multiplications chopped; a blocked hit adds nothing.
func TestThreat894SkillHatePerHitCompounds(t *testing.T) {
	row := func(words ...int32) *castContext {
		return &castContext{casterID: 894101, row: &refdata.Skill{ParamWords: append([]int32{4}, words...)}}
	}
	hit := func(d uint32) ActionHit { return ActionHit{Kind: HitKindDamage, Damage: d} }
	tant := row(word881("tant"), 10, 50)
	// 100 -> 150 + 10 = 160; 260 -> 390 + 10 = 400; 500 -> 750 + 10 = 760.
	// Once on the total (round 785's reading) it would be 460.
	if got := skillHate(tant, []ActionHit{hit(100), hit(100), hit(100)}); got != 760 {
		t.Errorf("three tant hits: %d; want 760", got)
	}
	blocked := ActionHit{Kind: HitKindBlocked}
	if got := skillHate(tant, []ActionHit{hit(100), blocked, hit(100)}); got != 400 {
		t.Errorf("a blocked hit between two: %d; want 400", got)
	}
	// Chopped, not rounded: 7 x 1.5 = 10.5 -> 10.
	if got := skillHate(row(word881("tant"), 0, 50), []ActionHit{hit(7)}); got != 10 {
		t.Errorf("7 x 1.5: %d; want 10 (chop)", got)
	}
	if got := skillHate(row(), []ActionHit{hit(100), hit(100)}); got != 200 {
		t.Errorf("no tant: %d; want the sum 200", got)
	}
	// dtnt: the record's hate less dtnt[0], its percent -dtnt[1].
	rec := row(word881("dtnt"), 30, 20, 0).blowRecordFor(targetOutcome{total: 100, hits: []ActionHit{hit(100)}})
	if rec.hate != 70 || rec.pct != -20 || rec.damage != 100 || rec.attacker != 894101 {
		t.Errorf("dtnt record %+v; want hate 70, pct -20, damage 100", rec)
	}
}
