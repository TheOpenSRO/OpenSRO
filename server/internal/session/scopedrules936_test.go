package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/safezone"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 936: the scoped rules' teleport actions, "to" and "when".

// at936 sets the rules' clock to hh:mm today, server local time (a
// Wednesday: 2026-12-16).
func at936(t *testing.T, hh, mm int) {
	t.Helper()
	at := time.Date(2026, 12, 16, hh, mm, 0, 0, time.Local)
	scopedClock = func() time.Time { return at }
	t.Cleanup(func() { scopedClock = time.Now })
}

func eventPlace936() uint64 {
	p, _ := events.Default.Read(events.Latest, "", 1)
	return p.Next
}

// With no rule a teleport check returns before it resolves the destination.
func TestScoped936NoRulesResolveNothing(t *testing.T) {
	settings.Reset()
	t.Cleanup(settings.Reset)
	for _, kind := range []string{settings.RuleActionTeleportGate, settings.RuleActionTeleportWalkIn,
		settings.RuleActionTeleportScroll, settings.RuleActionTeleportPortal, settings.RuleActionTeleportRecall} {
		if _, refused := scopedTeleportRefusal(context.Background(), nil, world.Entity{Name: "Tia", Zone: "jangan"}, kind, "", 0,
			func() (ruleDest, bool) {
				t.Fatalf("%s: the destination was resolved with no rule", kind)
				return ruleDest{}, false
			},
			"", false); refused {
			t.Fatalf("%s refused with no rule", kind)
		}
	}
}

// A gate teleport inside a rule's hours is refused with the scoped code and
// the line, nothing charged and nothing moved, and the event names the
// destination; at the window's end the same teleport goes.
func TestScoped936GateByHour(t *testing.T) {
	withRules934(t, `[{"id":"gates-at-ten","what":{"actions":["teleport_gate"]},"when":{"hours":[["10:00","11:00"]]}}]`)
	rig := newTeleportRig(t, teleportRigOpts{network: teleportFixture(t), level: 30, gold: 10000})
	at936(t, 10, 30)
	place := eventPlace936()
	res := rig.use(1, 2)
	if res.OK || res.Code != RuleErrScoped || res.Reason != ScopedTeleportLine || res.Fee != 0 {
		t.Fatalf("inside the hours: %+v; want refused 0x%x %q", res, RuleErrScoped, ScopedTeleportLine)
	}
	rig.noMove()
	if g := rig.gold(); g != 10000 {
		t.Fatalf("gold %d after a refusal, want 10000", g)
	}
	evs := events921(place, events.KindRuleRefused)
	if len(evs) != 1 {
		t.Fatalf("%d rule_refused events, want 1: %+v", len(evs), evs)
	}
	e := evs[0]
	if e.Rule != "gates-at-ten" || e.Action != settings.RuleActionTeleportGate || e.Code != RuleCodeScoped || e.Subject != "GATE_WC" ||
		e.Destination == nil || e.Destination.Region != 26265 || e.Destination.Zone != "donwhang" || e.Destination.Local == nil {
		t.Fatalf("event %+v (destination %+v)", e, e.Destination)
	}

	at936(t, 11, 0) // [start, end): the end is outside
	if res := rig.use(1, 2); !res.OK {
		t.Fatalf("outside the hours: %+v", res)
	}
	rig.arrival()
}

// "to" by region and zone, "where" by region, and every teleport by
// "teleport": the rule that names the destination refuses, the one naming
// another lets it go.
func TestScoped936GateScopes(t *testing.T) {
	for _, c := range []struct {
		name, rules string
		refused     bool
		reason      string
	}{
		{"to the region", `[{"id":"a","what":{"actions":["teleport"]},"to":{"regions":[26265]},"message":"Donwhang is closed."}]`, true, "Donwhang is closed."},
		{"to another region", `[{"id":"a","what":{"actions":["teleport"]},"to":{"regions":[25000]}}]`, false, ""},
		{"to the zone", `[{"id":"a","what":{"actions":["teleport_gate"]},"to":{"zones":["donwhang"]}}]`, true, ScopedTeleportLine},
		{"to another zone", `[{"id":"a","what":{"actions":["teleport_gate"]},"to":{"zones":["samarkand"]}}]`, false, ""},
		{"from the zone", `[{"id":"a","what":{"actions":["teleport_gate"]},"where":{"zones":["` + spawnZone + `"]}}]`, true, ScopedTeleportLine},
		{"from another zone", `[{"id":"a","what":{"actions":["teleport_gate"]},"where":{"zones":["donwhang"]}}]`, false, ""},
		{"another kind", `[{"id":"a","what":{"actions":["teleport_scroll","teleport_walk_in","teleport_portal","teleport_recall"]}}]`, false, ""},
		{"an instance world", `[{"id":"a","what":{"actions":["teleport"]},"to":{"worlds":["INS_TEST_01"]}}]`, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			withRules934(t, c.rules)
			rig := newTeleportRig(t, teleportRigOpts{network: teleportFixture(t), level: 30, gold: 10000})
			res := rig.use(1, 2)
			if c.refused {
				if res.OK || res.Code != RuleErrScoped || res.Reason != c.reason {
					t.Fatalf("%+v; want refused with %q", res, c.reason)
				}
				rig.noMove()
				return
			}
			if !res.OK {
				t.Fatalf("%+v; want the teleport", res)
			}
			rig.arrival()
		})
	}
}

// "to": {"town": ...} reads the town table at the arrival; without the table
// it never holds.
func TestScoped936GateToTown(t *testing.T) {
	withRules934(t, `[{"id":"no-town-hops","what":{"actions":["teleport"]},"to":{"town":true}}]`)
	t.Cleanup(func() { SetSafeRegions(nil) })
	for _, c := range []struct {
		name    string
		table   *safezone.Table
		refused bool
	}{
		{"no table", nil, false},
		{"a field", safezone.New([]safezone.Region{{ID: 26265, Battlefield: true}}), false},
		{"a town", safezone.New([]safezone.Region{{ID: 26265, Battlefield: false}}), true},
	} {
		SetSafeRegions(c.table)
		rig := newTeleportRig(t, teleportRigOpts{network: teleportFixture(t), level: 30, gold: 10000})
		res := rig.use(1, 2)
		if (res.Code == RuleErrScoped) != c.refused || res.OK == c.refused {
			t.Fatalf("%s: %+v; want refused %v", c.name, res, c.refused)
		}
	}
}

// A scroll: refused with the scroll's area code, nothing spent, the rule's
// message as a service line, and no cast begun.
func TestScoped936Scroll(t *testing.T) {
	withRules934(t, `[{"id":"no-scrolls","what":{"actions":["teleport_scroll"]},"message":"Scrolls are off tonight."}]`)
	rig := newScrollRig(t, 30)
	place := eventPlace936()
	res := rig.use(fixtureReturnScroll, 0, 0)
	if res.Code != ScrollErrArea || res.Error == "" {
		t.Fatalf("%+v; want 0x%x", res, ScrollErrArea)
	}
	if _, n := rig.slot(fixtureReturnScroll); n != 5 {
		t.Fatalf("%d scrolls left, want 5", n)
	}
	if rig.caster.Casting(rig.charID) {
		t.Fatal("a cast began")
	}
	var line string
	for _, p := range rig.seen {
		if p.Opcode == OpServiceLine {
			line = lineText934(t, p.Data)
		}
	}
	if line != "Scrolls are off tonight." {
		t.Fatalf("service line %q", line)
	}
	evs := events921(place, events.KindRuleRefused)
	if len(evs) != 1 || evs[0].MessageKey != ScopedScrollKey || evs[0].Subject != "ITEM_ETC_SCROLL_RETURN_01" || evs[0].Destination == nil {
		t.Fatalf("events %+v", evs)
	}
	rig.noArrival()

	// The same scroll to another place than the rule names goes.
	withRules934(t, `[{"id":"a","what":{"actions":["teleport_scroll"]},"to":{"zones":["samarkand"]}}]`)
	if res := rig.use(fixtureReturnScroll, 0, 0); res.Error != "" {
		t.Fatalf("a rule naming another place refused: %+v", res)
	}
}

// The portal and the recalls, by the rule check itself: the kind, the
// world, the hour.
func TestScoped936PortalAndRecall(t *testing.T) {
	ctx := context.Background()
	me := world.Entity{CharacterID: 936001, Name: "Tia", Zone: "jangan"}
	withRules934(t, `[{"id":"closed-world","what":{"actions":["teleport_portal","teleport_recall"]},"to":{"worlds":["INS_TEST_01"]},`+
		`"when":{"hours":[[22,6]]}}]`)
	at936(t, 23, 0)
	for _, kind := range []string{settings.RuleActionTeleportPortal, settings.RuleActionTeleportRecall} {
		if _, ok := scopedTeleport(ctx, kind, me, destInWorld("ins_test_01")); !ok {
			t.Fatalf("%s into the world at 23:00 was not refused", kind)
		}
		if _, ok := scopedTeleport(ctx, kind, me, destInWorld("INS_TEST_02")); ok {
			t.Fatalf("%s into another world was refused", kind)
		}
	}
	if _, ok := scopedTeleport(ctx, settings.RuleActionTeleportGate, me, destInWorld("INS_TEST_01")); ok {
		t.Fatal("a kind the rule does not name was refused")
	}
	at936(t, 5, 59) // the wrapped window's early hours
	if _, ok := scopedTeleport(ctx, settings.RuleActionTeleportPortal, me, destInWorld("INS_TEST_01")); !ok {
		t.Fatal("05:59 is inside [22:00, 06:00)")
	}
	at936(t, 6, 0)
	if _, ok := scopedTeleport(ctx, settings.RuleActionTeleportPortal, me, destInWorld("INS_TEST_01")); ok {
		t.Fatal("06:00 is outside [22:00, 06:00)")
	}
	// An open-world destination never matches a world scope.
	at936(t, 23, 0)
	if _, ok := scopedTeleport(ctx, settings.RuleActionTeleportRecall, me, ruleDest{zone: "jangan", region: 25000, hasRegion: true}); ok {
		t.Fatal("a world scope held for an open-world destination")
	}
}

// "when" is every rule's: a round-934 action by hour and by day.
func TestScoped936WhenOn934Actions(t *testing.T) {
	ctx := context.Background()
	me := world.Entity{CharacterID: 936002, Name: "Tia", Zone: "jangan"}
	withRules934(t, `[{"id":"evening-stalls","what":{"actions":["stall"]},"when":{"hours":[["18:00","20:00"]],"days":["wed"]}}]`)
	for _, c := range []struct {
		hh, mm int
		day    int
		want   bool
	}{{18, 0, 16, true}, {19, 59, 16, true}, {20, 0, 16, false}, {17, 59, 16, false}, {18, 30, 17, false}} {
		at := time.Date(2026, 12, c.day, c.hh, c.mm, 0, 0, time.Local)
		scopedClock = func() time.Time { return at }
		if _, ok := scopedAction(ctx, settings.RuleActionStall, me); ok != c.want {
			t.Errorf("%v: refused %v, want %v", at, ok, c.want)
		}
	}
	scopedClock = time.Now
}

// The region read: the town table's row, the count, and the rules that hold
// there with whether their hours hold now.
func TestScoped936Regions(t *testing.T) {
	withRules934(t, `[{"id":"town-stalls","what":{"actions":["stall"]},"where":{"town":true}},`+
		`{"id":"night-gates","what":{"actions":["teleport"]},"to":{"regions":[25000,26265]},"when":{"hours":[["22:00","06:00"]]}},`+
		`{"id":"job-pk","what":{"actions":["pk"]},"where":{"regions":[25000],"job_mode":true}},`+
		`{"id":"far","what":{"actions":["pk"]},"where":{"regions":[30000]}}]`)
	SetSafeRegions(safezone.New([]safezone.Region{{ID: 25000, Continent: "C1", Area: "Town one", Battlefield: false},
		{ID: 25001, Continent: "C1", Area: "Field one", Battlefield: true}}))
	t.Cleanup(func() { SetSafeRegions(nil) })
	at936(t, 12, 0)
	hub := world.NewHub()
	regs := ControlRegions(hub)

	r := regs.Get(25000)
	if !r.Known || r.Area != "Town one" || r.Continent != "C1" || r.Town == nil || !*r.Town || r.Dungeon ||
		r.X == nil || *r.X != 97 || *r.Y != 168 || r.Zone == "" || r.PvP.Battlefield == nil || *r.PvP.Battlefield || r.Players != 0 {
		t.Fatalf("region 25000: %+v", r)
	}
	want := []control.RegionRule{{ID: "town-stalls", As: "where", Now: true}, {ID: "night-gates", As: "to", Now: false},
		{ID: "job-pk", As: "where", Now: true, Needs: []string{"job_mode"}}}
	if len(r.Rules) != len(want) {
		t.Fatalf("rules %+v, want %+v", r.Rules, want)
	}
	for i := range want {
		g := r.Rules[i]
		if g.ID != want[i].ID || g.As != want[i].As || g.Now != want[i].Now || len(g.Needs) != len(want[i].Needs) {
			t.Fatalf("rule %d: %+v, want %+v", i, g, want[i])
		}
	}
	if f := regs.Get(25001); !f.Known || f.Town == nil || *f.Town || len(f.Rules) != 0 {
		t.Fatalf("region 25001: %+v", f)
	}
	if u := regs.Get(30000); u.Known || u.Town == nil || *u.Town || len(u.Rules) != 1 || u.Rules[0].ID != "far" {
		t.Fatalf("region 30000 (not in the table): %+v", u)
	}
	if d := regs.Get(0x8000 | 5); !d.Dungeon || d.X != nil {
		t.Fatalf("a dungeon id: %+v", d)
	}

	ids := map[int]bool{}
	for _, x := range regs.List() {
		ids[x.ID] = true
	}
	for _, id := range []int{25000, 25001, 26265, 30000} {
		if !ids[id] {
			t.Errorf("the list lacks %d: %v", id, ids)
		}
	}

	// Without the table "town" is null and no town scope holds.
	SetSafeRegions(nil)
	if r := regs.Get(25000); r.Town != nil || r.Known || r.PvP.Battlefield != nil || len(r.Rules) != 2 {
		t.Fatalf("no table: %+v", r)
	}
}

// The teleport actions' names are the settings package's (a guard against a
// rename that would leave a check unreachable).
func TestScoped936Kinds(t *testing.T) {
	for _, k := range []string{settings.RuleActionTeleport, settings.RuleActionTeleportGate, settings.RuleActionTeleportWalkIn,
		settings.RuleActionTeleportScroll, settings.RuleActionTeleportPortal, settings.RuleActionTeleportRecall} {
		if !settings.IsTeleportAction(k) {
			t.Errorf("%s is not a teleport action", k)
		}
	}
	if settings.IsTeleportAction(settings.RuleActionStall) {
		t.Error("stall is a teleport action")
	}
}
