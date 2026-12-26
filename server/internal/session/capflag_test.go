package session

// Round 1041: a whole Capture the Flag on a live gateway, the clock in the
// test's hand.

import (
	"context"
	"encoding/binary"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/ctf"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

type ctfRig struct {
	*gwRig
	t   *testing.T
	r   *ctfRun
	now time.Time
	mob int64
}

func (c *ctfRig) id(n string) int64 { return c.players[n].charID }

func (c *ctfRig) entity(n string) world.Entity {
	c.t.Helper()
	e, ok := hubOfChar(c.hub, c.id(n)).EntityByCharacterID(c.id(n))
	if !ok {
		c.t.Fatal(n, "is not in the world")
	}
	return e
}

// to moves the clock on, a quarter second at a time, as the server does.
func (c *ctfRig) to(hms string) {
	c.t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04:05", "2030-05-07 "+hms, time.Local)
	if err != nil {
		c.t.Fatal(err)
	}
	for c.now.Before(at) {
		c.now = c.now.Add(250 * time.Millisecond)
		c.r.tick(context.Background(), c.now)
	}
}

// news waits for a news of this kind: its first byte, or 0xff and the second.
func (c *ctfRig) news(n string, first byte, sub ctf.Code) []byte {
	c.t.Helper()
	for i := 0; i < 400; i++ {
		b := c.until(n, ctf.OpNews).Data
		if b[0] == first && (first != 0xff || b[1] == byte(sub)) {
			return b
		}
	}
	c.t.Fatalf("%s never heard %#x %#x", n, first, sub)
	return nil
}

func newCtfRig(t *testing.T, players ...string) *ctfRig {
	t.Helper()
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		tabs[gameworld.TableWorld].Append("29", ctfWorld, "1", "400", "16", "0", "0", "0", "0", "0", "xxx")
		tabs[gameworld.TableRegion].Append("29", "32777")
		z := reftable.New("Service", "ID", "ZoneName", "EventName", "Param1", "strParam1")
		z.Append("1", "232", ctfDoors[1], "STEP", "0", "xxx")
		z.Append("1", "233", ctfDoors[0], "STEP", "0", "xxx")
		tabs[gameworld.TableEventZone] = z
		o := reftable.New(gameworld.ObjectStringColumns...)
		o.Append("32777", "1300", "0", "-102", "0", strings.ToLower(ctfDoors[0]))
		o.Append("32777", "620", "0", "-102", "-1.57", ctfDoors[1])
		tabs[gameworld.TableObjectString] = o
	}
	defer func() { gwRefExtra = nil }()
	levels := map[string]int{}
	for i, p := range players {
		levels[p] = 30 + i
	}
	rig := newGWRig(t, nil, levels)
	c := &ctfRig{gwRig: rig, t: t, now: time.Date(2030, 5, 7, 7, 49, 0, 0, time.Local)}
	d := gameWorldDeps()
	uid := uint32(0x7f500000)
	d.NPCAt = func(code string, region uint16, x, y, z float64) (npcspawn.NPC, bool) {
		uid++
		return npcspawn.NPC{Record: npcspawn.Record{RefID: 24136, UID: uid, Region: region, X: float32(x), Y: float32(y), Z: float32(z)}, Code: code}, true
	}
	d.ArenaMonster = func(w *gameworld.World, p gameworld.WorldNPC, rank int) (int64, bool) {
		if p.Code != "MOB_EV_BEAR_25" || p.Region != ctfRegion {
			t.Errorf("monster %+v", p)
		}
		c.mob++
		return c.mob, true
	}
	SetGameWorldDeps(d)
	ctx, stop := context.WithCancel(context.Background())
	stop() // the test ticks
	if err := StartCaptureTheFlag(ctx, CtfDeps{Times: ctf.Times{8 * time.Hour}, Now: func() time.Time { return c.now }}); err != nil {
		t.Fatal(err)
	}
	c.r = ctfRuntime.Load()
	t.Cleanup(func() { ctfRuntime.Store(nil) })
	return c
}

func (c *ctfRig) request(n string) ctf.Code {
	c.t.Helper()
	// A delayed blow of an earlier test's fight can still land on this id.
	battleStates.Delete(c.id(n))
	return c.r.request(context.Background(), c.entity(n))
}

// match signs everyone up, starts, and gives the match and its teams.
func (c *ctfRig) match(players ...string) (*ctfMatch, [2][]string) {
	c.t.Helper()
	c.to("07:50:01")
	for _, p := range players {
		if code := c.request(p); code != ctf.CodeDone {
			c.t.Fatal(p, "refused", code)
		}
	}
	c.to("08:00:01")
	m := ctfMatchOf(c.id(players[0]))
	if m == nil {
		c.t.Fatal("no match")
	}
	var s [2][]string
	for _, p := range players {
		side, _ := m.teamOf(c.id(p))
		s[side] = append(s[side], p)
	}
	return m, s
}

func TestCaptureTheFlagSignUp(t *testing.T) {
	c := newCtfRig(t, "Aria", "Bran", "Cora")
	if code := c.request("Aria"); code != ctf.CodeClosed {
		t.Error("signed up before the time", code)
	}
	if b := ctfMenu(ctfManager, c.id("Aria")); b != ctf.MenuNone {
		t.Error("offered", b)
	}
	c.to("07:50:01")
	c.news("Aria", 0x02, 0)
	if ctfMenu(ctfManager, c.id("Aria")) != ctf.MenuJoin || ctfMenu("NPC_CH_SMITH", c.id("Aria")) != ctf.MenuNone {
		t.Error("the line")
	}
	low := c.entity("Bran")
	low.Level = 19
	if code := c.r.request(context.Background(), low); code != ctf.CodeLevel {
		t.Error("level 19", code)
	}
	for _, n := range []string{"Aria", "Bran", "Cora"} {
		c.request(n)
	}
	if ctfMenu(ctfManager, c.id("Aria")) != ctf.MenuCancel {
		t.Error("no way back")
	}
	c.to("07:55:01")
	c.news("Aria", 0x0d, 0)
	c.to("07:59:01")
	c.news("Aria", 0x0e, 0)
	// Three are too few.
	c.to("08:00:01")
	c.news("Aria", 0xff, ctf.CodeTooFew)
	if ctfMatchOf(c.id("Aria")) != nil || len(c.r.signed) != 0 {
		t.Error("a match of three")
	}
	// Taken back.
	c.now = time.Date(2030, 5, 7, 23, 0, 0, 0, time.Local)
	c.r.open = true
	c.request("Aria")
	if c.request("Aria"); c.r.signed[c.id("Aria")] {
		t.Error("the second request takes the name back")
	}
}

func TestCaptureTheFlagMatch(t *testing.T) {
	c := newCtfRig(t, "Aria", "Bran", "Cora", "Dain")
	m, s := c.match("Aria", "Bran", "Cora", "Dain")
	if len(s[0]) != 2 || len(s[1]) != 2 {
		t.Fatal("teams", s)
	}
	red, mate, blue := c.id(s[0][0]), c.id(s[0][1]), c.id(s[1][0])
	at := func(id int64) world.Position { e, _ := m.w.Hub.EntityByCharacterID(id); return e.Pos }
	if p := at(red); p.X != 2104 || p.Z != 8 {
		t.Error("red's camp", p)
	}
	if p := at(blue); p.X != -183 || p.Z != -5 {
		t.Error("blue's camp", p)
	}
	if b := c.news(s[1][0], 0xff, 0xf0); b[2] != ctf.Blue || eventTeam(blue) != ctf.Blue || eventTeam(red) != ctf.Red {
		t.Error("teams told", b)
	}
	if code, in := eventAttack(red, blue); !in || code == 0 {
		t.Error("a fight before the start")
	}
	c.to("08:00:12")
	if b := c.news(s[0][0], 0x08, 0); binary.LittleEndian.Uint16(b[1:]) != 29 {
		t.Errorf("begin %x", b)
	}
	if c.mob != 20 || len(m.keyMobs) != 2 {
		t.Fatal("monsters", c.mob, m.keyMobs)
	}
	if code, _ := eventAttack(red, blue); code != jobs.ErrPathBlocked { // each in its camp yet
		t.Error("an enemy in its camp", code)
	}
	if code, _ := eventAttack(red, mate); code == 0 {
		t.Error("the own team is not")
	}
	// The doors stop everybody until a key opens them, each for itself.
	dun := worldmap.DungeonZone(int(ctfRegion))
	shut := func(x float64) bool { _, _, b := m.w.DoorStop(dun, x, 80, x, 130); return b }
	if !shut(1300) || !shut(620) || shut(960) {
		t.Error("doors", shut(1300), shut(620), shut(960))
	}
	m.lockedDoor(red)
	c.news(s[0][0], 0xff, ctf.CodeDoor)
	for id := int64(1); id <= 20; id++ {
		x, _, z := worldmap.DungeonToWorld(1300, 0, 200)
		m.monsterKilled(combat.Monster{ID: id, Zone: dun, X: x, Z: z})
	}
	if len(m.keys) != 2 || len(m.keyMobs) != 0 {
		t.Fatal("keys", m.keys)
	}
	put := func(id int64, x, z float64) { // region points
		e, _ := m.w.Hub.EntityByCharacterID(id)
		wx, _, wz := worldmap.DungeonToWorld(x, 0, z)
		m.w.Hub.ChangeZone(e.Session, dun, world.Position{X: wx, Z: wz})
	}
	put(red, 1300, 180)
	click := func(id int64, uid uint32) {
		t.Helper()
		e, _ := m.w.Hub.EntityByCharacterID(id)
		if !eventTouch(context.Background(), m.w.Hub, e, uid) {
			t.Fatal("not the event's", uid)
		}
	}
	// Red cannot take blue's key, not even beside it; its own is its own.
	for uid, k := range m.keys {
		if k.team == ctf.Blue {
			put(red, 607, 200)
			click(red, uid)
		}
	}
	if len(m.keys) != 2 || !shut(1300) || !shut(620) {
		t.Fatal("red took blue's key", m.keys)
	}
	for uid, k := range m.keys {
		if k.team == ctf.Red {
			click(red, uid) // from the other hall
			if len(m.keys) != 2 {
				t.Fatal("a key taken through the wall")
			}
			put(red, 1300, 180)
			click(red, uid)
		}
	}
	if shut(1300) || !shut(620) || len(m.keys) != 1 {
		t.Error("red's key opens red's door alone")
	}
	if b := c.news(s[1][0], 0xff, 0x0b); binary.LittleEndian.Uint32(b[2:]) != 233 || b[6] != ctf.Red {
		t.Errorf("key %x", b)
	}
	// Five seconds at the white pole, and a second player has to wait.
	white := m.poles[ctfWhite].uid
	click(red, white)
	c.news(s[1][0], 0x0a, 0)
	click(mate, white)
	c.news(s[0][1], 0xff, ctf.CodeBusy)
	c.to("08:00:16")
	if m.carrier != 0 {
		t.Error("four seconds were enough")
	}
	c.to("08:00:18")
	if m.carrier != red || !carriesFlag(red) || carriesFlag(mate) || m.poles[ctfWhite].full {
		t.Fatal("the flag was not taken")
	}
	c.news(s[0][1], 0xff, 0x09)
	c.news(s[1][0], 0xff, ctf.CodeFlagTheirs)
	// Not onto the enemy's pole, only onto the own.
	click(red, m.poles[1].uid)
	c.to("08:00:24")
	if m.carrier != red {
		t.Fatal("planted on the enemy's pole")
	}
	click(red, m.poles[0].uid)
	c.to("08:00:30")
	if m.carrier != 0 || !m.poles[0].full {
		t.Fatal("not planted")
	}
	c.news(s[1][0], 0xff, 0x10)
	// Blue fetches it, dies with it, and it lies about.
	click(red, m.poles[0].uid) // one's own flag stays
	click(blue, m.poles[0].uid)
	c.to("08:00:36")
	if m.carrier != blue {
		t.Fatal("not taken from the enemy", m.carrier)
	}
	m.w.Hub.SetLifeState(blue, world.LifeAlive, world.LifeDead, time.Now())
	m.playerDied(blue, red)
	c.news(s[0][0], 0xff, ctf.CodeDropped)
	if m.carrier != 0 || m.loose == 0 {
		t.Fatal("the flag did not fall")
	}
	click(blue, m.loose) // the dead take nothing
	click(mate, m.loose)
	if m.carrier != 0 {
		t.Fatal("a flag taken through a door")
	}
	put(mate, -183, 5)
	click(mate, m.loose)
	if m.carrier != mate || m.loose != 0 {
		t.Fatal("a flag on the ground is taken at a click")
	}
	// The dead stand up half a minute after asking.
	m.askRevive(blue)
	c.news(s[1][0], 0xff, ctf.CodeRevive)
	c.to("08:01:05")
	if _, waits := m.waits[blue]; !waits {
		t.Error("up too soon")
	}
	c.to("08:01:07")
	if _, waits := m.waits[blue]; waits {
		t.Error("not stood up")
	}
	c.to("08:01:35")
	if m.carrier != mate {
		t.Error("dropped before the minute")
	}
	c.to("08:01:38")
	if m.carrier != 0 || m.loose == 0 {
		t.Error("a flag is carried for a minute")
	}
	click(mate, m.loose)
	click(mate, m.poles[0].uid)
	c.to("08:20:09")
	if m.phase != ctfPlays {
		t.Error("over too soon")
	}
	c.to("08:20:11")
	c.news(s[0][0], 0x09, 0)
	c.news(s[0][0], 0xff, ctf.CodeWin)
	c.news(s[1][1], 0xff, ctf.CodeLose)
	c.to("08:21:12")
	c.news(s[0][0], 0x05, 0)
	if ctfMatchOf(red) != nil || eventTeam(red) != 0xff {
		t.Error("still in the match")
	}
	for i := 0; i < 200 && !m.w.Closed(); i++ {
		time.Sleep(10 * time.Millisecond) // the layer closes on its own time
	}
	if !m.w.Closed() {
		t.Error("the layer stays open")
	}
}

// A side that has gone has lost, and the flag of a carrier who left is not.
func TestCaptureTheFlagEnds(t *testing.T) {
	c := newCtfRig(t, "Aria", "Bran", "Cora", "Dain")
	m, s := c.match("Aria", "Bran", "Cora", "Dain")
	c.to("08:00:12")
	m.mu.Lock()
	m.poles[ctfWhite].full = false
	m.takeLocked(c.id(s[0][0]), c.now)
	m.mu.Unlock()
	c.players[s[0][0]].conn.Close()
	for i := 0; i < 300; i++ {
		if ctfMatchOf(c.id(s[0][0])) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.to("08:00:13")
	m.mu.Lock()
	if m.carrier != 0 || m.loose == 0 && !m.poles[ctfWhite].full {
		t.Error("the flag is lost", m.carrier, m.loose)
	}
	m.mu.Unlock()
	ctfLeft(c.id(s[0][1]))
	c.to("08:00:14")
	c.news(s[1][0], 0xff, ctf.CodeWin)
	c.to("08:01:16")
	c.news(s[1][0], 0x05, 0)
}

func TestCaptureTheFlagDraw(t *testing.T) {
	c := newCtfRig(t, "Aria", "Bran", "Cora", "Dain")
	_, s := c.match("Aria", "Bran", "Cora", "Dain")
	c.to("08:20:12")
	c.news(s[0][0], 0xff, ctf.CodeDraw)
	c.news(s[1][0], 0xff, ctf.CodeDraw)
}

// Round 1043: nothing passes a closed door: no blow either way, no monster's
// eye; and nothing ever passes a camp's.
func TestCaptureTheFlagDoorsShield(t *testing.T) {
	c := newCtfRig(t, "Aria", "Bran", "Cora", "Dain")
	m, s := c.match("Aria", "Bran", "Cora", "Dain")
	c.to("08:00:12")
	red, blue := c.id(s[0][0]), c.id(s[1][0])
	dun := worldmap.DungeonZone(int(ctfRegion))
	at := func(x, z float64) world.Position {
		wx, _, wz := worldmap.DungeonToWorld(x, 0, z)
		return world.Position{X: wx, Z: wz}
	}
	put := func(id int64, p world.Position) {
		e, _ := m.w.Hub.EntityByCharacterID(id)
		m.w.Hub.ChangeZone(e.Session, dun, p)
	}
	redCamp, redHall, redOutside, blueOutside, blueHall, blueCamp := at(1940, 0), at(1300, -80), at(1300, -130), at(620, -130), at(620, -80), at(-20, 0)
	redByCamp, blueByCamp := at(1900, 0), at(20, 0)
	check := func(what string, a, b world.Position, open bool) {
		t.Helper()
		for _, ids := range [][2]int64{{red, blue}, {blue, red}} {
			put(ids[0], a)
			put(ids[1], b)
			want := jobs.ErrPathBlocked
			if open {
				want = 0
			}
			if code, in := eventAttack(ids[0], ids[1]); !in || code != want {
				t.Errorf("%s: a player's blow answers %#x", what, code)
			}
			mob := combat.Monster{ID: 7, Zone: dun, X: b.X, Z: b.Z}
			if mayStrikeMonster(ids[0], mob) != open || outOfMobsReach(mob, ids[0]) == open {
				t.Errorf("%s: monster struck %v, sees %v", what, mayStrikeMonster(ids[0], mob), !outOfMobsReach(mob, ids[0]))
			}
			if got := monsterStrikeRefusal(ids[0], mob); !open && got != "UIIT_SKILL_USE_FAIL_PATH_INTERRUPTED" {
				t.Error("refusal", got)
			}
		}
	}
	both := func(what string, a, b world.Position, open bool) {
		t.Helper()
		check(what, a, b, open)
		check(what+", back", b, a, open)
	}
	both("red's door", redOutside, redHall, false)
	both("blue's door", blueOutside, blueHall, false)
	both("the court", redOutside, blueOutside, true)
	both("one hall", redHall, redByCamp, true)
	both("the wall between the halls", at(1010, 200), at(930, 200), false)
	both("red's camp", redCamp, redByCamp, false)
	both("blue's camp", blueCamp, blueByCamp, false)
	m.doors[ctf.Blue].Open()
	both("red's door still", redOutside, redHall, false)
	both("blue's open door", blueOutside, blueHall, true)
	m.doors[ctf.Red].Open()
	both("the wall with both doors open", redHall, blueHall, false)
	both("red's camp, always", redCamp, redByCamp, false)
	both("blue's camp, always", blueCamp, blueByCamp, false)
	// A camp is left and not entered.
	stops := func(a, b world.Position) bool { _, _, x := m.w.DoorStop(dun, a.X, a.Z, b.X, b.Z); return x }
	if stops(redCamp, redByCamp) || stops(blueCamp, blueByCamp) || !stops(redByCamp, redCamp) || !stops(blueByCamp, blueCamp) {
		t.Error("the camps' doors")
	}
	// Outside a match no door is asked.
	if doorBetween(999999, combat.Monster{}) {
		t.Error("a door for a stranger")
	}
}
