package session

// Round 1029: the Job Temple on a live gateway -- the desert gate's limits,
// the hall, the scheduled rooms and their gates, Haroeris and Seth.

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
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func newTempleRig(t *testing.T) *gwRig {
	t.Helper()
	const points = "ID,Code,ObjectID,ZoneName,Region,X,Y,Z,Radius,Interaction7,Interaction9,WorldID\n" +
		"171,GATE_DESERT,901,SN_D,22347,965,49,423,0,0,0,1\n" +
		"173,GATE_TEMPLE,0,SN_T,-32752,-4027,58,-3717,10,0,0,60\n"
	header := strings.SplitN(teleportLinksCSV, "\n", 2)[0] + "\n"
	link := "171,173" + strings.Repeat(",0", strings.Count(header, ",")-1) + "\n"
	tab, err := teleport.Read(strings.NewReader(points), strings.NewReader(header+link), strings.NewReader(teleportBuildingsCSV+
		"901,STORE_DESERT_MERCHANT_HUNTER_GATE,SN_G,22347,965,49,423,xxx\n902,INS_TEMPLE_TELEPORT,SN_A,0,0,0,0,xxx\n903,INS_TEMPLE_SETH_TELEPORT,SN_B,0,0,0,0,xxx\n"))
	if err != nil {
		t.Fatal(err)
	}
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		w, r := tabs[gameworld.TableWorld], tabs[gameworld.TableRegion]
		c := tabs[gameworld.TableWorldConfig]
		cfg := func(group, key, val string) {
			row := make([]string, len(c.Columns))
			for i, name := range c.Columns {
				switch name {
				case "Service":
					row[i] = "1"
				case "GroupCodeName128":
					row[i] = group
				case "ValueCodeName128":
					row[i] = key
				case "Value":
					row[i] = val
				default:
					row[i] = "0"
				}
			}
			c.Append(row...)
		}
		w.Append("60", gameworld.TempleHall, "0", "1", "0", "0", "0", "0", "0", "0", "T_HALL")
		r.Append("60", "-32752")
		for _, k := range []string{"JOB_CLOTHES_PUT_ON", "RIDE_COS_NOT_RIDING", "TEMPLE_ASSOCIATION"} {
			cfg("T_HALL", "ENTER_LIMIT_CONDITION_"+k, "ON")
		}
		cfg("T_HALL", "ENTER_LIMIT_CONDITION_LEVEL_MINIMUM_NUM", "105")
		cfg("T_HALL", "USER_COUNTING_ON_TEMPLE_ASSOCIATION", "ON")
		cfg("T_HALL", "GAMEWORLD_ENTRY_UNTOUCHABLE_TIME", "15")
		for i, code := range []string{gameworld.TempleSelkis, gameworld.TempleNeith, gameworld.TempleAnubis,
			gameworld.TempleIsis, gameworld.TempleHaroeris, gameworld.TempleSeth} {
			id, rid, before := fmt.Sprint(51+i), fmt.Sprint(-32758+i), "-32752"
			if code == gameworld.TempleSeth {
				before = "-32754"
			}
			w.Append(id, code, "1", "5", "500", "0", "0", "0", "5400000", "5400000", "T_"+code)
			r.Append(id, rid)
			for gate, v := range map[string][4]string{"ENTER_GATE_": {before, "100", "10", "200"}, "ENTER_GATE_TARGAET_": {rid, "300", "20", "400"},
				"LEAVE_GATE_": {rid, "310", "20", "410"}, "LEAVE_GATE_TARGAET_": {"-32752", "110", "10", "210"}} {
				for j, k := range []string{"REGION", "X", "Y", "Z"} {
					cfg("T_"+code, gate+k, v[j])
				}
			}
			cfg("T_"+code, "USER_COUNTING_ON_TEMPLE_ASSOCIATION", "ON")
		}
	}
	gwRigExtra = func(rig *gwRig) []gateway.Handler {
		return []gateway.Handler{TeleportHandler(rig.chars, gameWorldDeps().Equipment, rig.hub, tab, nil, true, nil, nil)}
	}
	defer func() { gwRefExtra, gwRigExtra = nil, nil }()
	rig := newGWRig(t, nil, map[string]int{"Aria": 110})
	d := gameWorldDeps()
	d.SpawnActor = func(w *gameworld.World, code, zone string, x, y, z float64) (int64, bool) {
		return w.Monsters.SpawnSpecies(zone, combat.Species{Name: code, CodeName: code, RefObjID: 3000, Rarity: RarityUnique}, x, y, z, 100, 1, 1, 0).ID, true
	}
	SetGameWorldDeps(d)
	old := temple
	temple = &jobTemple{}
	id := rig.players["Aria"].charID
	t.Cleanup(func() {
		temple = old
		jobStates.Delete(id)
		InstallDungeonEntries(nil)
		installStructureRefs(nil)
	})
	if err := OpenJobTemple(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	return rig
}

func TestJobTempleTrip(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	rig := newTempleRig(t)
	aria := rig.players["Aria"]
	ctx := context.Background()
	hall := temple.hall
	job := func(j uint8) { jobStates.Store(aria.charID, byte(j)) }
	useGate := func() *TeleportResult {
		rig.send("Aria", OpTeleportUse, clientTeleportUse(171, 173))
		res, err := DecodeTeleportResult(rig.until("Aria", OpTeleportResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	region := 22347
	zone := teleportZoneFor(region&0xff, region>>8)
	_, bucket, pos, _, ok := teleportArrival(teleport.Point{Region: region, X: 965, Z: 423, WorldID: 1})
	if !ok {
		t.Fatal("no desert", zone)
	}
	if _, _, _, ok := rig.hub.ChangeZone(aria.sess, bucket, pos); !ok {
		t.Fatal("could not stand at the desert gate")
	}
	// Without a suit: refused with the shrine's own code.
	job(pcspawn.JobStateNone)
	if r := useGate(); r.OK || r.Code != gameworld.CodeNoJobSuit {
		t.Fatalf("without a suit: %+v", r)
	}
	job(gameworld.JobHunter)
	if r := useGate(); !r.OK {
		t.Fatalf("a hunter: %+v", r)
	}
	z, err := DecodeChangeZoneResult(rig.until("Aria", OpChangeZoneResult).Data)
	if err != nil || z.Zone != "dungeon/32784" || z.X != -4027 || z.Z != 3717 {
		t.Fatalf("the hall %+v %v", z, err)
	}
	if _, in := hall.Hub.EntityByCharacterID(aria.charID); !in {
		t.Fatal("not in the hall")
	}
	// Round 1174: the temple's uniques are announced; a world's own key keeps
	// them out. The console's spawn is announced either way.
	boss := combat.Monster{RefObjID: 3000, Rarity: RarityUnique}
	if AnnounceUniqueSpawn(hall.Hub, boss, true) == 0 || !UniqueNoticeFor(hall.Hub, RarityUnique) {
		t.Error("the temple's unique was not announced")
	}
	hall.Ref.Config.UniqueNoticeOff = true
	if AnnounceUniqueSpawn(hall.Hub, boss, true) != 0 || UniqueNoticeFor(hall.Hub, RarityUnique) {
		t.Error("a unique was announced from a world that keeps them out")
	}
	if AnnounceUniqueSpawn(hall.Hub, boss, false) == 0 {
		t.Error("the console's was not")
	}
	hall.Ref.Config.UniqueNoticeOff = false
	// The hall protects for its own 15 seconds.
	if got := protectionOf(hall.Hub, aria.charID); got != 15*time.Second {
		t.Errorf("protected for %v in the hall", got)
	}
	if mh, th := templeCounts(ctx); mh != 1 || th != 0 {
		t.Errorf("counts %d %d", mh, th)
	}
	// Selkis and Neith at eleven, not before.
	at := func(h, m, s int) time.Time { return time.Date(2026, 5, 4, h, m, s, 0, time.UTC) }
	temple.tick(ctx, at(10, 59, 59))
	if len(gatesIn(hall)) != 0 {
		t.Fatal("open before the hour")
	}
	rig.collect("Aria", 100*time.Millisecond, OpUniqueNotice)
	temple.tick(ctx, at(11, 0, 0))
	temple.tick(ctx, at(11, 0, 1))
	if n := len(gatesIn(hall)); n != 2 {
		t.Fatalf("%d gates in the hall", n)
	}
	got := rig.collect("Aria", 200*time.Millisecond, OpUniqueNotice)
	if len(got) != 1 || fmt.Sprintf("% x", got[0].Data) != "18 0c 02 03" {
		t.Fatalf("notice %v", got)
	}
	selk := temple.rooms["selkis"][0]
	var g *fgwGate
	for _, x := range gatesIn(hall) {
		if x.World == selk {
			g = x
		}
	}
	if r := g.record(); r.RefObjID != 902 || r.Gate.Restricted != 0 {
		t.Errorf("record %+v %+v", r, r.Gate)
	}
	through := func(from *gameworld.World, g *fgwGate, want string) *ChangeZoneResult {
		t.Helper()
		if _, _, _, ok := from.Hub.ChangeZone(aria.sess, g.zone, world.Position{X: g.pos.X, Y: g.pos.Y, Z: g.pos.Z}); !ok {
			t.Fatal("could not stand by the gate")
		}
		if got := rig.portalReplies("Aria", g.UID, 0, 2); got[1] != want {
			t.Fatalf("gate: %v, want %s", got, want)
		}
		if want != "01" {
			return nil
		}
		z, err := DecodeChangeZoneResult(rig.until("Aria", OpChangeZoneResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	// A gate of the thieves' refuses a hunter.
	pt := portalOf(g.UID)
	pt.Access = gameworld.AccessThief
	through(hall, g, "02 2f 1c")
	pt.Access = gameworld.AccessMerchantHunter
	if z := through(hall, g, "01"); z.Zone != "dungeon/32778" || z.X != 300 || z.Z != -400 {
		t.Fatalf("Selkis' room %+v", z)
	}
	if got := protectionOf(selk.Hub, aria.charID); got != protectionTime {
		t.Errorf("protected for %v in a room", got)
	}
	if len(selk.Members()) != 1 || len(hall.Members()) != 0 {
		t.Fatal("members after the gate")
	}
	out := gatesIn(selk)
	if len(out) != 1 {
		t.Fatal(len(out), "ways out")
	}
	if z := through(selk, out[0], "01"); z.Zone != "dungeon/32784" || z.X != 110 {
		t.Fatalf("back in the hall %+v", z)
	}
	// Haroeris: Seth's room opens off his on his death.
	temple.tick(ctx, at(15, 0, 0))
	haro := temple.rooms["haroeris"][0]
	eventually(t, "Haroeris", func() bool { return len(gatesIn(haro)) == 1 && killAll(haro, "MOB_SD_HAROERIS") == 1 })
	eventually(t, "Seth's gate", func() bool { return len(gatesIn(haro)) == 2 })
	for _, x := range gatesIn(haro) {
		if x.World != hall && (x.World.Ref.Code != gameworld.TempleSeth || x.record().RefObjID != 903) {
			t.Errorf("Seth's gate %+v", x.record())
		}
	}
	// Round 1173: the desert gates' counts, and the count on Seth's gate only.
	rig.send("Aria", OpTempleSides, nil)
	if got := rig.until("Aria", OpTempleSidesResult).Data; fmt.Sprintf("% x", got) != "01 00 00 00" {
		t.Errorf("the sides % x", got)
	}
	for _, x := range gatesIn(haro) {
		plain := EncodeGateSelect(x.UID, *x.dest)
		got := withRoomCount(x, plain)
		if x.World == hall {
			if string(got) != string(plain) {
				t.Errorf("the way out % x", got)
			}
			continue
		}
		if len(got) != len(plain)+2 || got[5] != 0 || int(got[6]) != min(x.World.Ref.MaxUsers, 0xff) || got[6] == 0 || string(got[7:]) != string(plain[5:]) {
			t.Errorf("Seth's gate % x", got)
		}
	}
	// The rooms' end takes the hall's gates and leaves the hall.
	rig.clock.Advance(91 * time.Minute)
	<-selk.Done()
	<-haro.Done()
	eventually(t, "the gates gone", func() bool { return len(gatesIn(hall)) == 0 })
	if hall.Closed() || len(hall.Members()) != 1 {
		t.Error("the hall went with its rooms")
	}
	if r := templeCommand(ctx, []string{"open", "anubis"}); r.Refused || len(gatesIn(hall)) != 2 {
		t.Errorf("GM open: %+v", r)
	}
	if r := templeCommand(ctx, []string{"open", "nobody"}); !r.Refused {
		t.Error("an unknown pair was opened")
	}
}

func TestStructureRefsFollowTheDataSet(t *testing.T) {
	t.Cleanup(func() { gameworld.SetStructureRefs(nil) })
	if gameworld.GateRef() != gameworld.GateRefObjID || gameworld.DoorRef() != gameworld.DoorRefObjID {
		t.Fatal("no table: the defaults")
	}
	tab := &teleport.Table{Buildings: []teleport.Building{{ID: 19076, Code: "INS_QUEST_TELEPORT"}, {ID: 33714, Code: "STORE_EVENTZONE_DEFAULT"}}}
	installStructureRefs(tab)
	g := &fgwGate{hub: world.NewHub()}
	if id := binary.LittleEndian.Uint32(g.record().Encode(true)); id != 19076 || gameworld.DoorRef() != 33714 {
		t.Errorf("gate %d door %d", id, gameworld.DoorRef())
	}
}
