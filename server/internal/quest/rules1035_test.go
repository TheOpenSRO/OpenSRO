package quest

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"
)

// Round 1035: the quests with behaviours of their own. Everything here is
// made up; no number is the game's.

func TestRuleRoundTrip(t *testing.T) {
	for _, r := range []*Rule{
		{Kind: RulePlace, Use: "A", Give: "B", Need: 3, InTurn: true, Supply: 4, Daily: true, SupplyNPC: "NPC_X", SupplyAfter: "Q",
			Spots: []Spot{{Region: 0x8005, X: -12.5, Y: 3, Z: 9, Radius: 70, Seconds: 10, Chance: 51}, {Region: 9, X: 1, Z: 2, Radius: 5}},
			Texts: map[string]string{TextFar: "SN_FAR", TextFail: "SN_FAIL"}},
		{Kind: RuleCatch, Use: "A", Targets: []string{"M1", "M2"}, Pet: "P", Minutes: 15, Chance: 50, Radius: 300, Texts: map[string]string{}},
		{Kind: RuleTalk, Pages: pages("SN_", "01?", "02:03", "04"), Texts: map[string]string{}},
	} {
		got, err := decodeRule(r.Kind, r.encode())
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("%s: %+v, want %+v (%v)", r.Kind, got, r, err)
		}
	}
	if _, err := decodeRule(RulePlace, "spot=1:2"); err == nil {
		t.Error("a short spot decoded")
	}
}

func TestCatchChance(t *testing.T) {
	r := &Rule{Chance: 50}
	for _, c := range []struct{ mob, me, want int }{{20, 20, 50}, {20, 30, 50}, {24, 20, 38}} {
		if got := r.CatchChance(c.mob, c.me); got != c.want {
			t.Errorf("captive %d player %d: %d, want %d", c.mob, c.me, got, c.want)
		}
	}
}

// testExe is a PE image of one section at 0x401000 holding body.
func testExe(body []byte) []byte {
	b := make([]byte, 0x400)
	binary.LittleEndian.PutUint32(b[0x3c:], 0x80)
	binary.LittleEndian.PutUint16(b[0x86:], 1)
	binary.LittleEndian.PutUint16(b[0x94:], 0xe0)
	binary.LittleEndian.PutUint32(b[0x80+24+28:], 0x400000)
	s := b[0x80+24+0xe0:]
	binary.LittleEndian.PutUint32(s[12:], 0x1000)
	binary.LittleEndian.PutUint32(s[16:], uint32(len(body)))
	binary.LittleEndian.PutUint32(s[20:], 0x400)
	return append(b, body...)
}

func TestSpotRead(t *testing.T) {
	body := make([]byte, 0x200)
	copy(body[0x00:], []byte{0x66, 0xC7, 0x44, 0x24, 0x10, 0x34, 0x12})                // region
	copy(body[0x10:], []byte{0xC7, 0x84, 0x24, 0x80, 0, 0, 0, 0xF6, 0xFF, 0xFF, 0xFF}) // -10
	copy(body[0x20:], []byte{0x68, 0x2C, 0x01, 0, 0})                                  // push 300
	copy(body[0x30:], []byte{0xC7, 0x44, 0x24, 0x08, 7, 0, 0, 0})                      // 7
	copy(body[0x40:], []byte{0xB9, 5, 0, 0, 0})                                        // mov ecx, 5
	for i, f := range []float32{3.5, 2.5, 1.5} {                                       // z, y, x ascending
		binary.LittleEndian.PutUint32(body[0x50+4*i:], math.Float32bits(f))
	}
	x := newExe(testExe(body))
	const va = 0x401000
	got, err := spotRef{region: va, x: va + 0x10, y: va + 0x30, z: va + 0x40, radius: va + 0x20, secs: 10, chance: 51}.read(x)
	if want := (Spot{Region: 0x1234, X: -10, Y: 7, Z: 5, Radius: 300, Seconds: 10, Chance: 51}); err != nil || got != want {
		t.Errorf("%+v %v, want %+v", got, err, want)
	}
	got, err = spotRef{region: va, floats: va + 0x58, radius: va + 0x20, seconds: va + 0x40}.read(x)
	if want := (Spot{Region: 0x1234, X: 1.5, Y: 2.5, Z: 3.5, Radius: 300, Seconds: 5}); err != nil || got != want {
		t.Errorf("%+v %v, want %+v", got, err, want)
	}
	if _, err := (spotRef{region: va + 0x60, floats: va + 0x58, radius: va + 0x20}).read(x); err == nil {
		t.Error("an address with no instruction was read")
	}
}

func TestReadDeps(t *testing.T) {
	body := make([]byte, 0x100)
	copy(body[0x80:], "QNO_A\x00")
	copy(body[0x90:], "QNO_B\x00")
	copy(body[0xa0:], "QNO_C\x00")
	put := func(at int, str uint32, list uint32) {
		body[at] = 0x68
		binary.LittleEndian.PutUint32(body[at+1:], 0x401000+str)
		copy(body[at+5:], []byte{0x8D, 0x86})
		binary.LittleEndian.PutUint32(body[at+7:], list)
	}
	put(0x00, 0x80, depsDone)
	put(0x20, 0x90, depsUnderWay)
	put(0x40, 0xa0, depsNotDone)
	cs := &CompiledSetup{Addr: 0x401000, Size: 0x60, Deps: []string{"QNO_A", "QNO_B", "QNO_C"}, DepCount: 1}
	cs.readDeps(newExe(testExe(body)))
	if !reflect.DeepEqual(cs.Deps, []string{"QNO_A"}) || !reflect.DeepEqual(cs.UnderWay, []string{"QNO_B"}) ||
		!reflect.DeepEqual(cs.NotDone, []string{"QNO_C"}) || cs.DepCount != 0 {
		t.Errorf("%+v", cs)
	}
	// A list that is not found leaves them as they were.
	put(0x40, 0xa0, 0x999)
	cs = &CompiledSetup{Addr: 0x401000, Size: 0x60, Deps: []string{"QNO_A", "QNO_B", "QNO_C"}}
	cs.readDeps(newExe(testExe(body)))
	if len(cs.Deps) != 3 || cs.UnderWay != nil {
		t.Errorf("half read: %+v", cs)
	}
}

func TestStartGates1035(t *testing.T) {
	mk := func(id int64, code string, f func(*Quest)) *Quest {
		q := &Quest{ID: id, Code: code, Race: -1, Source: SourceScript, StartNPCs: []string{"N"},
			Missions: []Mission{{Type: MissionKillMonster, Targets: []string{"M"}, Count: 1}}}
		if f != nil {
			f(q)
		}
		return q
	}
	base := mk(1, "BASE", nil)
	for _, c := range []struct {
		name string
		f    func(*Quest)
		p    Player
		l    Log
		want Refusal
	}{
		{"under way, not taken", func(q *Quest) { q.UnderWay = []string{"BASE"} }, Player{Level: 9}, Log{}, RefusePrerequisite},
		{"under way", func(q *Quest) { q.UnderWay = []string{"BASE"} }, Player{Level: 9}, Log{1: {QuestID: 1, Status: StatusAchieving, Counts: []int{0}}}, OK},
		{"under way, finished", func(q *Quest) { q.UnderWay = []string{"BASE"} }, Player{Level: 9}, Log{1: {QuestID: 1, Status: StatusAchieved, Achieved: 1}}, RefusePrerequisite},
		{"not done", func(q *Quest) { q.NotDone = []string{"BASE"} }, Player{Level: 9}, Log{}, OK},
		{"not done, done", func(q *Quest) { q.NotDone = []string{"BASE"} }, Player{Level: 9}, Log{1: {QuestID: 1, Status: StatusAchieved, Achieved: 1}}, RefuseElsewhere},
		{"no suit", func(q *Quest) { q.JobType = 1 }, Player{Level: 9, Job: 4}, Log{}, RefuseJob},
		{"suit", func(q *Quest) { q.JobType = 1 }, Player{Level: 9, Job: 1}, Log{}, OK},
		{"night quest by day", func(q *Quest) { q.When = NightOnly }, Player{Level: 9, Day: true}, Log{}, RefuseTime},
		{"night quest by night", func(q *Quest) { q.When = NightOnly }, Player{Level: 9}, Log{}, OK},
		{"period full", func(q *Quest) { q.PeriodLimit = 2 }, Player{Level: 9, PeriodTaken: func(int64) int { return 2 }}, Log{}, RefuseTime},
	} {
		q := mk(2, "Q", c.f)
		if got := NewCatalog([]*Quest{base, q}).CanStart(c.p, c.l, q, "N"); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAuxAndWait(t *testing.T) {
	q := &Quest{ID: 5, Code: "Q", Source: SourceCompiled, StartNPCs: []string{"N"}, Rule: &Rule{Kind: RulePlace, Use: "U", Give: "G", Need: 2}, Missions: []Mission{
		{Type: MissionChangeItem, Item: "G", Count: 2},
		{Type: MissionGatherFromMonster, Targets: []string{"M"}, Rates: []float64{100}, Item: "U", Count: 3, Aux: true},
	}}
	if !q.Playable() {
		t.Fatal("not playable")
	}
	c, l := NewCatalog([]*Quest{q}), Log{}
	s, _ := Start(l, q)
	// The aux gather keeps dropping, whatever dropped before.
	s.Counts = []int{0, 99}
	if k := c.KillCredits(l, "M", func(float64) bool { return true }); len(k) != 1 || k[0].Item != "U" {
		t.Errorf("credits %+v", k)
	}
	for i := 1; i <= 2; i++ {
		if pr, ok := StepType(l, q, MissionChangeItem); !ok || pr.Finished != (i == 2) {
			t.Errorf("step %d: %+v %v", i, pr, ok)
		}
	}
	if s.Status != StatusAchievedButNotPaid {
		t.Errorf("status %d: the aux gather was waited for", s.Status)
	}
	if ok, take := Claim(l, q, ""); !ok || !reflect.DeepEqual(take[len(take)-2:], []ItemCount{{Code: "U", Count: -1}, {Code: "G", Count: -1}}) {
		t.Errorf("claim %v %+v", ok, take)
	}
	w := &Quest{ID: 6, Code: "W", Rule: &Rule{Kind: RuleWait, Minutes: 1}, Missions: []Mission{
		{Type: MissionGatherFromMonster, Item: "F", Count: 5}, {Type: MissionTimeCheck, Count: 1}}}
	s, _ = Start(l, w)
	if _, ok := StepType(l, w, MissionTimeCheck); !ok || s.Status != StatusAchievedButNotPaid {
		t.Errorf("the wait did not finish it: %+v", s)
	}
}

func TestTimedView(t *testing.T) {
	for _, c := range []struct {
		left int
		want uint32
	}{{0, 0xffffffff}, {1, 1 << 20}, {900, 15 << 20}, {7200, 2 << 15}, {1800 * 60, 30 << 15}} {
		b := View{Timed: true, Left: c.left}.EncodeBody(nil)
		if b[2]&4 == 0 || binary.LittleEndian.Uint32(b[3:]) != c.want {
			t.Errorf("%d s: % x, want %#x", c.left, b[:7], c.want)
		}
	}
	if b := (View{}).EncodeBody(nil); b[2]&4 != 0 {
		t.Error("an untimed quest has a time")
	}
}

func TestPlayerKillCounts(t *testing.T) {
	k := decodePlayerKill((&PlayerKill{Region: 0x8010, Level: 105, Jobs: []int{1, 3}}).encode())
	if !k.Counts(0x8010, 105, 3) || k.Counts(0x8010, 104, 3) || k.Counts(0x8010, 110, 2) || k.Counts(7, 110, 1) {
		t.Errorf("%+v", k)
	}
}

// A quest behind two unreachable ones is not reachable, however often its
// chain meets them.
func TestReachableAsksOnce(t *testing.T) {
	mk := func(id int64, code string, any ...string) *Quest {
		return &Quest{ID: id, Code: code, Source: SourceScript, StartNPCs: []string{"N"}, RequiresAny: any,
			Missions: []Mission{{Type: MissionKillMonster, Targets: []string{"M"}, Count: 1}}}
	}
	closed := mk(1, "CLOSED", "NONE")
	c := NewCatalog([]*Quest{closed, mk(2, "A", "CLOSED"), mk(3, "B", "A", "CLOSED"), mk(4, "OPEN"), mk(5, "C", "B", "OPEN")})
	for code, want := range map[string]bool{"CLOSED": false, "A": false, "B": false, "OPEN": true, "C": true} {
		if got := c.Reachable(c.ByCode[code]); got != want {
			t.Errorf("%s: %v, want %v", code, got, want)
		}
	}
}

// A gather at an NPC that the player is not shown does not keep a quest from
// being offered; one that is shown needs the quest's behaviour.
func TestHiddenNPCGatherIsNotAskedFor(t *testing.T) {
	q := &Quest{ID: 1, Code: "Q", Source: SourceCompiled, StartNPCs: []string{"N"}, Missions: []Mission{
		{Type: MissionKillMonster, Targets: []string{"M"}, Count: 1},
		{Index: 1, Type: MissionGatherFromNPC, NPC: "N", Item: "I", Count: 1, Aux: true}}}
	if !q.Playable() {
		t.Error("not offered")
	}
	q.Missions[1].Aux = false
	if q.Playable() {
		t.Error("offered with a mission nothing does")
	}
}
