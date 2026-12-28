package session

// Round 1040: whole matches of the battle arena on a live gateway, the clock
// in the test's hand.

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const arenaTestSchedule = `Name,DateStart,DateEnd,Interval,DayOfWeek,Hour,Minute,Second,Duration
SCHEDULE_DEF_BATTLE_ARENA_MATCH_POINT,2020-01-01,2040-01-01,1,0,0,0,0,86400
SCHEDULE_DEF_BATTLE_ARENA_MATCH_FLAG,2020-01-01,2040-01-01,1,0,0,0,0,86400
SCHEDULE_DEF_BATTLE_ARENA_RANDOM_PARTICIPATION,2020-01-01,2040-01-01,1,0,9,30,0,300
SCHEDULE_DEF_BATTLE_ARENA_RANDOM,2020-01-01,2040-01-01,1,0,9,35,1,600
`

type arenaRig struct {
	skills *skill.MemStore
	*gwRig
	t   *testing.T
	r   *arenaRun
	now time.Time
}

func (a *arenaRig) id(n string) int64 { return a.players[n].charID }

// to moves the clock on, a quarter second at a time, as the server does.
func (a *arenaRig) to(hms string) {
	a.t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04:05", "2030-05-07 "+hms, time.Local)
	if err != nil {
		a.t.Fatal(err)
	}
	for a.now.Before(at) {
		a.now = a.now.Add(250 * time.Millisecond)
		a.r.tick(context.Background(), a.now)
	}
}

// news waits for a news of this kind: its first byte, or 0xff and the second.
func (a *arenaRig) news(n string, first, sub byte) []byte {
	a.t.Helper()
	for i := 0; i < 400; i++ {
		b := a.until(n, arena.OpNews).Data
		if b[0] == first && (first != 0xff || b[1] == sub) {
			return b
		}
	}
	a.t.Fatalf("%s never heard %#x %#x", n, first, sub)
	return nil
}

func newArenaRig(t *testing.T, players ...string) *arenaRig {
	t.Helper()
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		npc := reftable.New(strings.Split("WorldCodeName128,NPCCodeName128,RegionID,PosX,PosY,PosZ,Param1,Param2,Param3,Param4,Param5", ",")...)
		c := tabs[gameworld.TableWorldConfig]
		for i, code := range []string{"INS_ARENA_SCORE_8", "INS_ARENA_FLAG_8"} {
			id, group := fmt.Sprint(48-3*i), "T_ARENA_"+fmt.Sprint(i)
			tabs[gameworld.TableWorld].Append(id, code, "1", "200", "30", "0", "0", "0", "0", "0", group)
			tabs[gameworld.TableRegion].Append(id, "29631")
			for k, v := range map[string]string{arenaGateA: "T_GATE_A", arenaGateB: "T_GATE_B", arenaRewardWin: "15", arenaRewardLose: "3", arenaRewardDraw: "5"} {
				row := make([]string, len(c.Columns))
				for j, name := range c.Columns {
					row[j] = map[string]string{"Service": "1", "GroupCodeName128": group, "ValueCodeName128": k, "Value": v}[name]
				}
				c.Append(row...)
			}
		}
		npc.Append("INS_ARENA_SCORE_8", "MOB_T_BUG", "29631", "900", "0", "900", "1", "3", "2", "20", "1")
		npc.Append("INS_ARENA_SCORE_8", "MOB_T_OTHER", "29631", "900", "0", "900", "2", "3", "2", "20", "1")
		npc.Append("INS_ARENA_FLAG_8", "NPC_BATTLE_ARENA_FLAGWAR_FLAGPOLE_RED", "29631", "400", "0", "900", "0", "0", "0", "0", "0")
		npc.Append("INS_ARENA_FLAG_8", "NPC_BATTLE_ARENA_FLAGWAR_FLAGPOLE_BLUE", "29631", "1400", "0", "900", "0", "0", "0", "0", "0")
		npc.Append("INS_ARENA_FLAG_8", "NPC_BATTLE_ARENA_FLAGWAR_FLAP_FLAGPOLE_WHITE", "29631", "900", "0", "900", "0", "0", "0", "0", "0")
		tabs[gameworld.TableWorldNPC] = npc
	}
	defer func() { gwRefExtra = nil }()
	levels := map[string]int{}
	for _, p := range players {
		levels[p] = 30
	}
	rig := newGWRig(t, nil, levels)
	a := &arenaRig{gwRig: rig, skills: skill.NewMemStore(), t: t, now: time.Date(2030, 5, 7, 9, 29, 0, 0, time.Local)}
	d := gameWorldDeps()
	uid, mob := uint32(0x7f500000), int64(0)
	d.NPCAt = func(code string, region uint16, x, y, z float64) (npcspawn.NPC, bool) {
		uid++
		return npcspawn.NPC{Record: npcspawn.Record{RefID: 26783, UID: uid, Region: region, X: float32(x), Y: float32(y), Z: float32(z)}, Code: code}, true
	}
	d.ArenaMonster = func(w *gameworld.World, p gameworld.WorldNPC, rank int) (int64, bool) {
		if p.Code != "MOB_T_BUG" || rank != 1 {
			t.Errorf("a monster of another band: %+v rank %d", p, rank)
		}
		mob++
		return mob, true
	}
	SetGameWorldDeps(d)
	s, err := arena.ReadSchedule(strings.NewReader(arenaTestSchedule))
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop() // the test ticks
	err = StartBattleArena(ctx, ArenaDeps{Schedule: s, Now: func() time.Time { return a.now },
		Regen:    RegenDeps{Skills: a.skills},
		SkillExp: func(level int) int64 { return int64(level) * 10 },
		Gates: func(code string) (gameworld.StartPos, bool) {
			x := map[string]float64{"T_GATE_A": 300, "T_GATE_B": 1500}[code]
			return gameworld.StartPos{Region: 29631, X: x, Z: 900}, x != 0
		}})
	if err != nil {
		t.Fatal(err)
	}
	a.r = arenaRuntime.Load()
	t.Cleanup(func() { arenaRuntime.Store(nil) })
	return a
}

func (a *arenaRig) join(g arena.Goal, players ...string) {
	a.t.Helper()
	for _, p := range players {
		forgetBattle(a.id(p)) // a fight of another test's character with this id
		e, ok := hubOfChar(a.hub, a.id(p)).EntityByCharacterID(a.id(p))
		if !ok {
			a.t.Fatal(p, "is not in the world")
		}
		if code := a.r.join(context.Background(), e, arena.Request{Action: arena.ActionJoin, Kind: arena.KindRandom, Goal: g}); code != 0 {
			a.t.Fatalf("%s refused %d", p, code)
		}
	}
}

func (a *arenaRig) sides(m *arenaMatch) (out [2][]string) {
	for n := range a.players {
		if s, ok := m.teamOf(a.id(n)); ok {
			out[s] = append(out[s], n)
		}
	}
	return out
}

// closes waits for a match's layer to close, which its own loop does.
func (a *arenaRig) closes(m *arenaMatch) bool {
	for i := 0; i < 200 && !m.w.Closed(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	return m.w.Closed()
}

func TestArenaScoreMatch(t *testing.T) {
	a := newArenaRig(t, "Aria", "Bran", "Cora", "Dain", "Edda")
	ctx := context.Background()
	entity := func(n string) world.Entity {
		e, _ := hubOfChar(a.hub, a.id(n)).EntityByCharacterID(a.id(n))
		return e
	}
	if c := a.r.join(ctx, entity("Aria"), arena.Request{Goal: arena.GoalScore}); c != arena.RefuseClosed {
		t.Errorf("before the hour: %d", c)
	}
	a.to("09:30:01")
	if b := a.news("Aria", 2, 0); b[1] != 0 || binary.LittleEndian.Uint16(b[2:]) != 0x60 {
		t.Errorf("the call %x", b)
	}
	if w := arenaMenuWord(a.id("Aria")); w != 0x60 {
		t.Errorf("the open random arena's word %#x", w)
	}
	a.join(arena.GoalScore, "Aria", "Bran", "Cora", "Dain", "Edda")
	if c := a.r.join(ctx, entity("Aria"), arena.Request{Goal: arena.GoalFlag}); c != arena.RefuseAlready {
		t.Errorf("twice: %d", c)
	}
	if w := arenaMenuWord(a.id("Aria")); w != 0x8000 {
		t.Errorf("menu word %#x", w)
	}
	if _, c := a.r.cancel(a.id("Edda")); c != 0 {
		t.Errorf("cancel: %d", c)
	}
	if _, c := a.r.cancel(a.id("Edda")); c != arena.RefuseUnknown {
		t.Errorf("cancel again: %d", c)
	}
	a.to("09:40:02")
	a.news("Aria", 4, 0)
	m := arenaMatchOf(a.id("Aria"))
	if m == nil || arenaMatchOf(a.id("Edda")) != nil || m.band != 1 {
		t.Fatalf("match %+v", m)
	}
	s := a.sides(m)
	if len(s[0]) != 2 || len(s[1]) != 2 {
		t.Fatalf("sides %v", s)
	}
	a.to("09:40:13")
	for n := range a.players {
		if in := instanceOf(hubOfChar(a.hub, a.id(n))) == m.w; in != (n != "Edda") {
			t.Fatalf("%s in the arena: %v", n, in)
		}
	}
	red, mate, blue := a.id(s[0][0]), a.id(s[0][1]), a.id(s[1][0])
	if c, in := eventAttack(red, blue); !in || c != jobs.ErrNoBattleField {
		t.Errorf("a blow at the gates: %#x %v", c, in)
	}
	a.to("09:40:28")
	a.news(s[0][0], 8, 0)
	if c, _ := eventAttack(red, blue); c != 0 {
		t.Errorf("an enemy: %#x", c)
	}
	if c, _ := eventAttack(red, mate); c != jobs.ErrPartyMember {
		t.Errorf("a team mate: %#x", c)
	}
	if eventTeam(red) != 0 || eventTeam(blue) != 1 || eventTeam(a.id("Edda")) != 0xff {
		t.Error("teams in the spawn records", eventTeam(red), eventTeam(blue))
	}
	if _, in := eventAttack(red, a.id("Edda")); in {
		t.Error("someone outside")
	}
	// Two monsters stand; one killed is worth three, and comes again.
	if len(m.bodies) != 2 {
		t.Fatalf("%d monsters", len(m.bodies))
	}
	m.monsterKilled(combat.Monster{ID: 1}, red)
	if b := a.news(s[0][0], 0xff, 0x40); binary.LittleEndian.Uint32(b[2:]) != 3 {
		t.Errorf("points %x", b)
	}
	a.to("09:40:40")
	if len(m.bodies) != 1 {
		t.Errorf("%d monsters twelve seconds later", len(m.bodies))
	}
	a.to("09:40:50")
	if len(m.bodies) != 2 {
		t.Errorf("%d monsters after twenty", len(m.bodies))
	}
	// A kill is six, once.
	m.w.Hub.SetLifeState(blue, world.LifeAlive, world.LifeDead, time.Now())
	m.playerDied(blue, red)
	m.playerDied(blue, red)
	a.news(s[1][0], 0xff, 0xf1)
	if m.board.Total != [2]int{9, 0} {
		t.Errorf("total %v", m.board.Total)
	}
	a.to("09:40:55")
	if e, _ := m.w.Hub.EntityByCharacterID(blue); e.Life != world.LifeDead {
		t.Error("up after five seconds")
	}
	a.to("09:41:02")
	if e, _ := m.w.Hub.EntityByCharacterID(blue); e.Life == world.LifeDead {
		t.Error("still down after ten seconds")
	}
	if b := a.news(s[1][1], 0xff, 0x41); b[10] > 1 {
		t.Errorf("board %x", b)
	}
	a.to("09:44:47")
	if b := a.news(s[0][1], 9, 0); b[2] != byte(arena.Win) || b[3] != 5 || binary.LittleEndian.Uint32(b[4:]) != 30*10*15 {
		t.Errorf("the winner's result %x", b)
	} // What the news says is what is paid (round 1076).
	if points, err := a.skills.SkillPoints(ctx, a.id(s[0][1])); err != nil || points != 30*10*15/leveldata.SkillExpPerPoint {
		t.Errorf("the winner has %d skill points (%v)", points, err)
	}

	if b := a.news(s[1][1], 9, 0); b[2] != byte(arena.Lose) || b[3] != 1 || binary.LittleEndian.Uint32(b[4:]) != 30*10*3 {
		t.Errorf("the loser's result %x", b)
	}
	a.to("09:45:02")
	a.news(s[0][0], 5, 0)
	if arenaMatchOf(red) != nil || !a.closes(m) {
		t.Error("the match is not over")
	}
	for n := range a.players {
		for i := 0; i < 200 && instanceOf(hubOfChar(a.hub, a.id(n))) != nil; i++ {
			time.Sleep(10 * time.Millisecond) // the layer takes them home itself
		}
		if instanceOf(hubOfChar(a.hub, a.id(n))) != nil {
			t.Errorf("%s was left in the arena", n)
		}
	}
}

func TestArenaFlagMatch(t *testing.T) {
	a := newArenaRig(t, "Aria", "Bran", "Cora", "Dain")
	ctx := context.Background()
	a.to("09:30:01")
	a.join(arena.GoalFlag, "Aria", "Bran", "Cora", "Dain")
	a.to("09:40:28")
	m := arenaMatchOf(a.id("Aria"))
	if m == nil || m.flags == nil || len(m.flags.poles) != 3 {
		t.Fatalf("match %+v", m)
	}
	s := a.sides(m)
	red, mate, blue := a.id(s[0][0]), a.id(s[0][1]), a.id(s[1][0])
	e := func(id int64) world.Entity { e, _ := m.w.Hub.EntityByCharacterID(id); return e }
	pole := func(i int) uint32 { return m.flags.poles[i].uid }
	click := func(id int64, uid uint32) {
		t.Helper()
		if !m.flags.touch(ctx, e(id), uid) {
			t.Fatal("not an object of the match")
		}
	}
	const redPole, bluePole, white = 0, 1, 2
	first := pole(white)
	click(red, first)
	a.news(s[0][0], 0xff, 0x82)
	click(mate, first)
	a.news(s[0][1], 0xff, 0x85)
	a.to("09:40:32")
	if m.flags.carrying(red) {
		t.Error("four seconds were enough")
	}
	a.to("09:40:34")
	if !m.flags.carrying(red) || m.flags.poles[white].full || pole(white) == first {
		t.Fatal("the flag was not taken")
	}
	a.news(s[0][1], 0xff, 0x80)
	a.news(s[1][0], 0xff, 0x81)
	if c, _ := eventAttack(red, blue); c == 0 {
		t.Error("a carrier strikes")
	}
	if !arenaBusy(red) || arenaBusy(blue) {
		t.Error("who carries")
	}
	// Onto the own pole only.
	click(red, pole(bluePole))
	click(red, pole(redPole))
	a.to("09:40:40")
	if m.flags.standing(0) != 1 || m.flags.standing(1) != 0 || m.flags.carrying(red) {
		t.Fatal("the flag does not stand")
	}
	a.news(s[1][0], 0xff, 0x84)
	if b := a.news(s[1][0], 0xff, 0x88); binary.LittleEndian.Uint32(b[2:]) != 1000 {
		t.Errorf("score %x", b)
	}
	// The other side takes it from there, dies with it, and it lies about.
	click(blue, pole(redPole))
	a.to("09:40:47")
	if !m.flags.carrying(blue) || m.flags.standing(0) != 0 {
		t.Fatal("not taken from the enemy")
	}
	m.w.Hub.SetLifeState(blue, world.LifeAlive, world.LifeDead, time.Now())
	m.playerDied(blue, red)
	a.news(s[0][0], 0xff, 0x83)
	if len(m.flags.loose) != 1 || m.kills != [2]int{1, 0} {
		t.Fatalf("loose %v, kills %v", m.flags.loose, m.kills)
	}
	for uid := range m.flags.loose {
		click(mate, uid)
	}
	if !m.flags.carrying(mate) || len(m.flags.loose) != 0 {
		t.Fatal("a flag on the ground is taken at a click")
	}
	a.to("09:41:46")
	if !m.flags.carrying(mate) {
		t.Error("dropped before the minute")
	}
	a.to("09:41:49")
	if m.flags.carrying(mate) || len(m.flags.loose) != 1 {
		t.Error("a flag is carried for a minute")
	}
	// Everyone of one side gone: over.
	arenaLeft(a.id(s[1][0]))
	arenaLeft(a.id(s[1][1]))
	a.to("09:41:51")
	if b := a.news(s[0][0], 9, 0); b[2] != byte(arena.Win) {
		t.Errorf("result %x", b)
	}
}

// One side gone (their games closed): the match ends at once, the others have
// their result and are home fifteen seconds later, not at the schedule's end.
func TestArenaEndsWhenASideLeaves(t *testing.T) {
	a := newArenaRig(t, "Aria", "Bran", "Cora", "Dain")
	a.to("09:30:01")
	a.join(arena.GoalScore, "Aria", "Bran", "Cora", "Dain")
	a.to("09:40:30")
	m := arenaMatchOf(a.id("Aria"))
	if m == nil {
		t.Fatal("no match")
	}
	s := a.sides(m)
	for _, n := range s[1] {
		a.players[n].conn.Close()
	}
	for i := 0; i < 300; i++ {
		if _, b := m.w.Hub.EntityByCharacterID(a.id(s[1][0])); !b {
			if _, b := m.w.Hub.EntityByCharacterID(a.id(s[1][1])); !b {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.to("09:40:31")
	if b := a.news(s[0][0], 9, 0); b[0] != 9 {
		t.Fatalf("result %x", b)
	}
	a.to("09:40:44")
	if m.w.Closed() {
		t.Error("home before the results could be read")
	}
	a.to("09:40:47")
	a.news(s[0][0], 5, 0)
	if arenaMatchOf(a.id(s[0][0])) != nil {
		t.Error("the others are still in the match")
	}
	for i := 0; i < 200 && !m.w.Closed(); i++ {
		time.Sleep(10 * time.Millisecond) // the layer closes on its own time
	}
	if !m.w.Closed() {
		t.Error("the arena stays open until the schedule's end")
	}
}
