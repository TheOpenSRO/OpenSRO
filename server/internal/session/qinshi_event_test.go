package session

// Round 1025: the Qin-Shi Tomb's event on a live gateway -- the snake gate
// into the layer, the guardians, the gates between and inside the floors, the
// notices and the schedule (docs/protocol/qinshi_event.md).

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestQinShiSchedule(t *testing.T) {
	times, err := ParseQinShiTimes(" 10:59:12, 23:55:00 ")
	if err != nil || len(times) != 2 {
		t.Fatal(times, err)
	}
	if off, err := ParseQinShiTimes("off"); err != nil || off != nil {
		t.Error("off:", off, err)
	}
	if _, err := ParseQinShiTimes("25:00"); err == nil {
		t.Error("a bad time was taken")
	}
	q := &qinShiEvent{cfg: QinShiEventConfig{Times: times, Window: 10 * time.Minute}}
	for at, want := range map[string]bool{"10:59:11": false, "10:59:12": true, "11:09:11": true, "11:09:12": false,
		"23:55:00": true, "00:04:59": true, "00:05:00": false} {
		c, _ := time.Parse("15:04:05", at)
		now := time.Date(2026, 5, 4, c.Hour(), c.Minute(), c.Second(), 0, time.UTC)
		if _, in := q.opening(now); in != want {
			t.Errorf("%s: open %v, want %v", at, in, want)
		}
	}
}

func newQinShiRig(t *testing.T) *gwRig {
	t.Helper()
	const points = "ID,Code,ObjectID,ZoneName,Region,X,Y,Z,Radius,Interaction7,Interaction9,WorldID\n" +
		"71,GATE_JINSI_04x01-bldg,900,SN_B4,-32764,0,0,0,0,0,0,1\n" +
		"79,GATE_JINSI_05x01,0,SN_B5,-32765,-260,-28,370,10,0,0,1\n"
	header := strings.SplitN(teleportLinksCSV, "\n", 2)[0] + "\n"
	tab, err := teleport.Read(strings.NewReader(points), strings.NewReader(header),
		strings.NewReader(teleportBuildingsCSV+"900,STORE_TQ_SNAKEGATE,SN_GATE,-32764,-520,4,-200,xxx\n"))
	if err != nil {
		t.Fatal(err)
	}
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		w, r := tabs[gameworld.TableWorld], tabs[gameworld.TableRegion]
		w.Append("14", gameworld.QinShiFloor5, "1", "5", "500", "0", "0", "0", "0", "0", "xxx")
		w.Append("15", gameworld.QinShiFloor6, "1", "5", "500", "0", "0", "0", "0", "0", "xxx")
		r.Append("14", "-32765")
		r.Append("15", "-32766")
	}
	gwRigExtra = func(rig *gwRig) []gateway.Handler {
		return []gateway.Handler{TeleportHandler(rig.chars, gameWorldDeps().Equipment, rig.hub, tab, nil, false, nil, nil), NPCTalkHandler(rig.hub, nil)}
	}
	defer func() { gwRefExtra, gwRigExtra = nil, nil }()
	rig := newGWRig(t, nil, map[string]int{"Aria": 95})
	d := gameWorldDeps()
	d.SpawnActor = func(w *gameworld.World, code, zone string, x, y, z float64) (int64, bool) {
		sp := combat.Species{Name: code, CodeName: code, RefObjID: 3000}
		if strings.Contains(code, "GUARDIAN") || code == "MOB_TQ_WHITESNAKE" {
			sp.Rarity = RarityUnique
		}
		return w.Monsters.SpawnSpecies(zone, sp, x, y, z, 100, 1, 1, 0).ID, true
	}
	SetGameWorldDeps(d)
	old := qinShi
	qinShi = &qinShiEvent{cfg: QinShiEventConfig{Times: gameworld.QinShiTimes, Window: gameworld.QinShiWindow}}
	t.Cleanup(func() { qinShi = old; InstallDungeonEntries(nil) })
	return rig
}

// eventually waits for the layer's own 100 ms passes.
func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

func killAll(w *gameworld.World, code string) int {
	n := 0
	for _, m := range w.Monsters.AppendAll(nil) {
		if m.CodeName == code {
			w.Monsters.ApplyDamage(m.ID, 1<<30)
			n++
		}
	}
	return n
}

func gatesIn(w *gameworld.World) []*fgwGate {
	gates.mu.Lock()
	defer gates.mu.Unlock()
	var out []*fgwGate
	for _, g := range gates.byUID {
		if g.in == w {
			out = append(out, g)
		}
	}
	return out
}

func TestQinShiEventTrip(t *testing.T) {
	rig := newQinShiRig(t)
	aria := rig.players["Aria"]
	ctx := context.Background()
	noon := func(h, m, s int) time.Time { return time.Date(2026, 5, 4, h, m, s, 0, time.UTC) }
	words := func() []string {
		var out []string
		for _, p := range rig.collect("Aria", 150*time.Millisecond, OpUniqueNotice) {
			out = append(out, fmt.Sprintf("% x", p.Data))
		}
		return out
	}
	toB4 := func(sess *gateway.Session) {
		if _, _, _, ok := rig.hub.ChangeZone(sess, "dungeon/32772", world.Position{X: -510, Y: 4, Z: 200}); !ok {
			t.Fatal("could not stand on B4")
		}
	}
	useSnake := func() (*TeleportResult, *ChangeZoneResult) {
		rig.send("Aria", OpTeleportUse, clientTeleportUse(71, 79))
		res, err := DecodeTeleportResult(rig.until("Aria", OpTeleportResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		if !res.OK {
			return res, nil
		}
		z, err := DecodeChangeZoneResult(rig.until("Aria", OpChangeZoneResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		return res, z
	}
	toB4(aria.sess)

	// Before the hour the snake leads to the open world's B5.
	qinShi.tick(ctx, noon(10, 59, 11))
	if _, z := useSnake(); z == nil || z.X != -260 {
		t.Fatalf("outside the event: %+v", z)
	}
	toB4(aria.sess)
	words()
	qinShi.tick(ctx, noon(10, 59, 12))
	b5, b6 := qinShi.b5, qinShi.b6
	eventually(t, "the guardians", func() bool { return b5.Monsters.Count() == 4 })
	eventually(t, "the areas", func() bool { return b6.Monsters.Count() == 8 })
	got := words()
	if len(got) != 6 || got[0] != "10 0c" {
		t.Fatalf("notices %v, want the opening and the five uniques", got)
	}
	// The same opening is not opened twice.
	qinShi.tick(ctx, noon(11, 0, 0))
	if qinShi.b5 != b5 || len(rig.mgr.List()) != 3 {
		t.Fatal("opened twice")
	}
	if _, z := useSnake(); z == nil || !z.OK || z.Zone != "dungeon/32771" || z.X != -1335 || z.Z != -642 {
		t.Fatalf("into the event: %+v", z)
	}
	if _, in := b5.Hub.EntityByCharacterID(aria.charID); !in {
		t.Fatal("not in the event's layer")
	}
	// The gate closes; the layer and its player stay.
	qinShi.tick(ctx, noon(11, 9, 12))
	if got := words(); len(got) != 1 || got[0] != "11 0c" {
		t.Fatalf("closing notice %v", got)
	}
	if snakeGateLayer(snakeGateCode) != nil || b5.Closed() || len(b5.Members()) != 1 {
		t.Fatal("the close touched the layer")
	}
	for _, g := range []string{"EAST", "SOUTH", "WEST", "NORTH"} {
		if len(gatesIn(b5)) != 0 || killAll(b5, "MOB_TQ_"+g+"GUARDIAN") != 1 {
			t.Fatal(g, "guardian")
		}
	}
	eventually(t, "the Flame Master", func() bool { return killAll(b5, "MOB_TQ_FLAMEMASTER") == 1 })
	eventually(t, "B5's gates", func() bool { return len(gatesIn(b5)) == 3 })
	// Through one: too far away first, then beside it.
	g := gatesIn(b5)[0]
	if r := g.record(); r.Gate.Restricted != 0 || r.Gate.Access != 0 || r.Region != gameworld.QinShiRegion5 {
		t.Errorf("record %+v %+v", r, r.Gate)
	}
	if got := rig.portalReplies("Aria", g.UID, 0, 2); got[1] != "02 03 00" {
		t.Fatalf("from across the floor: %v", got)
	}
	stand := func(w *gameworld.World, at world.Position) {
		if _, _, _, ok := w.Hub.ChangeZone(aria.sess, g.zone, at); !ok {
			t.Fatal("could not stand by the gate")
		}
	}
	stand(b5, g.pos)
	rig.send("Aria", npctalk.OpSelect, npctalk.EncodeEntity(g.UID))
	want := EncodeGateSelect(g.UID, *g.dest)
	if sel := rig.until("Aria", npctalk.OpSelectResult).Data; fmt.Sprintf("% x", sel) != fmt.Sprintf("% x", want) || binary.LittleEndian.Uint16(sel[9:]) != gameworld.QinShiRegion6 {
		t.Errorf("select % x", sel)
	}
	before, _ := instanceReturns.Load(aria.charID)
	if got := rig.portalReplies("Aria", g.UID, 0, 2); got[1] != "01" {
		t.Fatalf("into B6: %v", got)
	}
	z, err := DecodeChangeZoneResult(rig.until("Aria", OpChangeZoneResult).Data)
	if err != nil || z.Zone != "dungeon/32770" || float64(z.X) != g.dest.X || float64(z.Z) != -g.dest.Z {
		t.Fatalf("B6 arrival %+v %v, want %+v", z, err, g.dest)
	}
	if after, _ := instanceReturns.Load(aria.charID); after != before || len(b5.Members()) != 0 || len(b6.Members()) != 1 {
		t.Error("the return point or the members are wrong after B6")
	}
	// The east area's gate leads to the middle within the layer.
	killAll(b6, "MOB_TQ_BLACKSNAKE")
	eventually(t, "the middle's gates", func() bool { return len(gatesIn(b6)) == 2 })
	for _, x := range gatesIn(b6) {
		if x.dest.Y == 1785 {
			g = x
		}
	}
	stand(b6, g.pos)
	if got := rig.portalReplies("Aria", g.UID, 0, 2); got[1] != "01" {
		t.Fatalf("to the middle: %v", got)
	}
	if z, err := DecodeChangeZoneResult(rig.until("Aria", OpChangeZoneResult).Data); err != nil || z.Zone != "dungeon/32770" || z.Y != 1785 {
		t.Fatalf("the middle %+v %v", z, err)
	}
	if len(b6.Members()) != 1 {
		t.Error("left the layer")
	}
	// The layers' end takes their gates and sends the player back to B4.
	rig.clock.Advance(5 * time.Hour)
	<-b5.Done()
	<-b6.Done()
	if n := len(gatesIn(b5)) + len(gatesIn(b6)); n != 0 {
		t.Errorf("%d gates left", n)
	}
	e, ok := rig.hub.EntityByCharacterID(aria.charID)
	if !ok || e.Zone != "dungeon/32772" || e.Pos.X != -510 {
		t.Errorf("after the end: %+v %v", e.Pos, ok)
	}
	// A second opening the same day.
	qinShi.tick(ctx, noon(13, 59, 12))
	if qinShi.b5 == b5 || qinShi.until.IsZero() {
		t.Error("the afternoon's event did not open")
	}
}
