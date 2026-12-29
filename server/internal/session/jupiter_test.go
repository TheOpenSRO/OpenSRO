package session

// Round 1039: the Jupiter Temple on a live gateway -- the gates, their lists,
// a temple of one's own, the script's portal and NPC, a doorway's trigger.

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trigger"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

const jupiterTestZone = "POS_STRUCTURE_JUPITER_TEST"

// jupiterTestTables is a small temple: the field 90, a hall alone (93) and a
// hall for a party (86) with a boss room, and one doorway trigger in 93.
func jupiterTestTables(tabs map[string]*reftable.Table) {
	for _, w := range [][4]string{{"90", JupiterField, "23498", ""}, {"93", "INS_JUPITER_A3", "32236", "SOLO_N_PARTY"}, {"86", "INS_JUPITER_A", "32236", "PARTY"}} {
		kind, group := "1", "T_"+w[1]
		if w[0] == "90" {
			kind = "0"
		}
		tabs[gameworld.TableWorld].Append(w[0], w[1], kind, "50", "8", "0", "0", "0", "7200000", "300000", group)
		tabs[gameworld.TableRegion].Append(w[0], w[2])
		tabs[gameworld.TableStartPos].Append(w[0], w[2], "900", "860", "900", "0")
		if w[3] != "" {
			tabs[gameworld.TableWorldConfig].Append("1", "9"+w[0], group, "ENTER_LIMIT_CONDITION_"+w[3], "ON", "STRING")
			tabs[gameworld.TableWorldConfig].Append("1", "8"+w[0], group, "ENTER_LIMIT_CONDITION_LEVEL_MINIMUM_NUM", "111", "INT32")
		}
	}
	tabs[gameworld.TableRegion].Append("93", "32787") // the boss room
	g := reftable.New("Service", "CodeName128", "ObjCodeName128", "WorldID", "ObjRegionID", "ObjX", "ObjY", "ObjZ", "RegionID", "X", "Y", "Z")
	g.Append("1", jupiterGateIn, "STORE_IN", "1", "24902", "1490", "477", "1831", "24902", "1500", "477", "1800")
	g.Append("1", jupiterGateOut, "STORE_OUT", "90", "23498", "155", "-210", "1530", "23498", "180", "-210", "1500")
	g.Append("1", jupiterGateTemple, "STORE_FRONT", "90", "23498", "824", "0", "1804", "23498", "850", "0", "1700")
	g.Append("1", "GATE_JUPITER_A_3", "STORE_A3", "93", "32236", "990", "870", "860", "32236", "980", "870", "900")
	g.Append("0", "GATE_NOT_SERVED", "STORE_X", "93", "32236", "1", "1", "1", "32236", "1", "1", "1")
	tabs[gameworld.TableInstanceGates] = g

	ez := reftable.New("Service", "ID", "ZoneName", "EventName", "Param1", "Param2", "Param3", "Param4", "Param5",
		"strParam1", "strParam2", "strParam3", "strParam4", "strParam5")
	ez.Append("1", "7", jupiterTestZone, "OBJECT", "4", "2", "0", "0", "0", "STRUCTURE_TEST", "xxx", "xxx", "xxx", "xxx")
	tabs[gameworld.TableEventZone] = ez
	pos := reftable.New(gameworld.ObjectStringColumns...)
	pos.Append("32236", "900", "860", "1200", "0", jupiterTestZone)
	tabs[gameworld.TableObjectString] = pos
	row := func(name string, cols []string, rows ...[]string) {
		t := reftable.New(cols...)
		for _, r := range rows {
			t.Append(r...)
		}
		tabs[name] = t
	}
	row("_RefTriggerCommon", []string{"Service", "ID", "CodeName128", "TID1"},
		[]string{"1", "1", trigger.EventPositionZone, "1"}, []string{"1", "2", trigger.CondZoneIn, "2"}, []string{"1", "3", trigger.ActNotifyWindow, "3"})
	row("_RefTrigger", []string{"Service", "ID", "CodeName128", "IsActive", "IsRepeat"}, []string{"1", "5", "TRI_TEST", "1", "0"})
	row("_RefTriggerEvent", []string{"Service", "ID", "RefTriggerCommonID"}, []string{"1", "1", "1"})
	row("_RefTriggerBindEvent", []string{"Service", "ID", "TriggerID", "TriggerEventID"}, []string{"1", "1", "5", "1"})
	row("_RefTriggerCondition", []string{"Service", "ID", "RefTriggerCommonID", "OnTrue", "OnFalse", "Sequence", "ParamGroupCodeName128"},
		[]string{"1", "1", "2", "RETURN_TRUE", "RETURN_FALSE", "0", "C"})
	row("_RefTriggerBindCondition", []string{"Service", "ID", "TriggerID", "TriggerConditionID"}, []string{"1", "1", "5", "1"})
	params := []string{"Service", "ID", "GroupCodeName128", "ValueCodeName128", "Value", "Type"}
	row("_RefTriggerConditionParam", params, []string{"1", "1", "C", "EVENT_ZONE_SELECT", jupiterTestZone, "STRING"})
	row("_RefTriggerAction", []string{"Service", "ID", "RefTriggerCommonID", "Delay", "ParamGroupCodeName128"}, []string{"1", "1", "3", "0", "A"})
	row("_RefTriggerBindAction", []string{"Service", "ID", "TriggerID", "TriggerActionID"}, []string{"1", "1", "5", "1"})
	row("_RefTriggerActionParam", params, []string{"1", "1", "A", "STRING_INPUT", "UIIT_TEST_WOKEN", "STRING"},
		[]string{"1", "2", "A", "TARGET_PLAYER_INS_SELECT", trigger.TargetAll, "STRING"})
	row("_RefTriggerCategory", []string{"Service", "ID", "CodeName128"}, []string{"1", "1", "TRI_CATEGORY_TEST"})
	row("_RefTriggerCategoryBindTrigger", []string{"Service", "ID", "TriggerCategoryID", "TriggerID"}, []string{"1", "1", "1", "5"})
	row("_RefGameWorldBindTriggerCategory", []string{"Service", "ID", "GameWorldID", "TriggerCategoryID"}, []string{"1", "1", "93", "1"})
}

func TestJupiterTemple(t *testing.T) {
	gwRefExtra = jupiterTestTables
	gwRigExtra = func(rig *gwRig) []gateway.Handler {
		return []gateway.Handler{NPCTalkHandler(rig.hub, nil)}
	}
	defer func() { gwRefExtra, gwRigExtra = nil, nil }()
	rig := newGWRig(t, nil, map[string]int{"Aria": 110, "Bram": 109})
	d := gameWorldDeps()
	d.Instances, d.Parties = gameworld.NewMemCharStore(), party.NewHub()
	d.NPCAt = func(code string, region uint16, x, y, z float64) (npcspawn.NPC, bool) {
		return npcspawn.NPC{Code: code, Record: npcspawn.Record{UID: npcspawn.UIDBase + 77, RefID: 9, Region: region,
			X: float32(x), Y: float32(y), Z: float32(z)}}, true
	}
	SetGameWorldDeps(d)
	rig.mgr.SetZonePlaces(rig.mgr.Ref().ZonePlaces)
	if err := StartJupiterTemple(context.Background(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	where := func(n string) *gameworld.World { return instanceOf(hubOfChar(rig.hub, rig.players[n].charID)) }
	gateNamed := func(w *gameworld.World, object string) *fgwGate {
		t.Helper()
		gates.mu.Lock()
		defer gates.mu.Unlock()
		for _, g := range gates.byUID {
			if g.Object == object && g.in == w {
				return g
			}
		}
		t.Fatalf("no gate %s", object)
		return nil
	}
	stand := func(n string, g *fgwGate) {
		t.Helper()
		if _, _, _, ok := g.hub.ChangeZone(rig.players[n].sess, g.zone, g.pos); !ok {
			t.Fatal(n, "cannot stand at the gate")
		}
	}
	var field *gameworld.World
	for _, w := range rig.mgr.List() {
		if w.ID.World == 90 {
			field = w
		}
	}
	if field == nil {
		t.Fatal("no Mirror Dimension")
	}
	use := func(n string, g *fgwGate, i byte) uint16 {
		t.Helper()
		stand(n, g)
		was := where(n)
		rig.send(n, proto.OpTeleportUse, portalUse(g.UID, i))
		for k := 0; k < 400; k++ {
			if where(n) != was {
				return 0
			}
			for _, p := range rig.collect(n, 10_000_000, proto.OpTeleportUseAck) {
				if len(p.Data) >= 3 && p.Data[0] == 2 && p.Data[1] != 1 { // 1: the accept
					return binary.LittleEndian.Uint16(p.Data[1:])
				}
			}
		}
		t.Fatal(n, "got no answer from", g.Object)
		return 0
	}

	in := gateNamed(field, "STORE_IN")
	if code := use("Aria", in, 0); code != 0 || where("Aria") != field {
		t.Fatalf("into the field: %#x", code)
	}
	if code := use("Bram", in, 0); code != 0 {
		t.Fatalf("Bram into the field: %#x", code)
	}
	// The temple gate lists the two worlds the data has, by the client's keys.
	front := gateNamed(field, "STORE_FRONT")
	list := encodeGateList(front.UID, front.dests)
	if list[7] != 2 || !bytes.Contains(list, []byte("\x01\x12\x00UIIT_STT_JUPITER_A\x01")) || !bytes.HasSuffix(list, []byte("UIIT_STT_FIELD_JUPITER_TEMPLE_2")) {
		t.Fatalf("the list %q", list)
	}
	// 109 is under the cap (the table's 111 counts as 110); a party's hall
	// refuses one alone.
	if code := use("Bram", front, 0); code != gameworld.CodeLevel {
		t.Fatalf("level 109: %#x", code)
	}
	if code := use("Aria", front, 1); code != gameworld.CodeParty {
		t.Fatalf("alone into the party's hall: %#x", code)
	}
	if code := use("Aria", front, 0); code != 0 {
		t.Fatalf("alone into the hall: %#x", code)
	}
	hall := where("Aria")
	if hall == nil || hall.ID.World != 93 {
		t.Fatal("Aria is not in a hall of her own")
	}

	// The doorway: closed it says nothing; open, walking through wakes it once.
	e, _ := hall.Hub.EntityByCharacterID(rig.players["Aria"].charID)
	zone, at, ok := InstancePlace(hall, 32236, 900, 860, 1200)
	if !ok || len(hall.WatchedZones()) != 1 {
		t.Fatalf("the doorway: %v, watched %d", ok, len(hall.WatchedZones()))
	}
	walk := func(z float64) {
		m := e
		m.Zone, m.Pos = zone, at
		m.Pos.Z += z
		doorZonePass(hall.Hub, []world.Entity{m}, 400)
		hall.Sync()
	}
	woken := func() int {
		n := 0
		for _, p := range rig.collect("Aria", 100_000_000, OpUniqueNotice) {
			if strings.Contains(string(p.Data), "UIIT_TEST_WOKEN") {
				n++
			}
		}
		return n
	}
	walk(-200)
	walk(0)
	walk(-200)
	if n := woken(); n != 0 {
		t.Fatal("a closed door's zone was heard")
	}
	hall.Post(func() { hall.SwitchEventZone(jupiterTestZone, true) })
	hall.Sync()
	// The map's own doorway (round 1288): 100 x 40 about the place, and what is
	// beside it is not heard.
	SetNavmesh(yardOf(jupiterTestZone, 32236, navmesh.MapObject{X: 850, Y: 860, Z: 1180}))
	t.Cleanup(func() { SetNavmesh(nil) })
	at.X += 55
	walk(200)
	walk(-200)
	at.X -= 55
	if n := woken(); n != 0 {
		t.Fatal("a walk beside the doorway was heard")
	}
	walk(200) // right across between two samples
	SetNavmesh(nil)
	walk(-200)
	if n := woken(); n != 1 {
		t.Fatalf("the doorway was heard %d times, want 1", n)
	}

	// The script's portal and NPC.
	p := trigger.Params{"RUNTIME_POTAL_SELECT": {"STORE_ROOM"}, "NUM_INPUT_1": {"32236"}, "FLOAT_INPUT_1": {"839"}, "FLOAT_INPUT_2": {"890"},
		"FLOAT_INPUT_3": {"870"}, "NUM_INPUT_2": {"-32749"}, "FLOAT_INPUT_4": {"964"}, "FLOAT_INPUT_5": {"-134"}, "FLOAT_INPUT_6": {"500"}}
	if !triggerPortal(hall, p) {
		t.Fatal("no portal")
	}
	room := gateNamed(hall, "STORE_ROOM")
	stand("Aria", room)
	rig.send("Aria", proto.OpTeleportUse, portalUse(room.UID, 0))
	for k := 0; k < 300 && e.Zone != worldmap.DungeonZone(0x8013); k++ {
		time.Sleep(10 * time.Millisecond)
		e, _ = hall.Hub.EntityByCharacterID(rig.players["Aria"].charID)
	}
	if wx, _, wz := worldmap.DungeonToWorld(964, -134, 500); e.Zone != worldmap.DungeonZone(0x8013) || e.Pos.X != wx || e.Pos.Z != wz {
		t.Fatalf("the boss room: %s %+v", e.Zone, e.Pos)
	}
	runtimeOfWorld(hall).npc = newNPCWorld(nil, nil)
	if !triggerNPC(hall, trigger.Params{"NPC_SELECT": {"NPC_TEST"}, "NUM_INPUT": {"-32749"}, "FLOAT_INPUT_1": {"964"}, "FLOAT_INPUT_2": {"-134"}, "FLOAT_INPUT_3": {"500"}}) {
		t.Fatal("no NPC")
	}
	if got, ok := npcInWorld(hall.Hub, npcspawn.UIDBase+77, e.Zone); !ok || got.npc.Code != "NPC_TEST" {
		t.Fatalf("the script's NPC is not in the world: %+v", got)
	}

	// Out by the hall's own gate, to the temple's front.
	if code := use("Aria", gateNamed(hall, "STORE_A3"), 0); code != 0 || where("Aria") != field {
		t.Fatalf("out of the hall: %#x", code)
	}
	if code := use("Aria", gateNamed(field, "STORE_OUT"), 0); code != 0 || where("Aria") != nil {
		t.Fatalf("home: %#x", code)
	}
}

func TestJupiterNeedsItsData(t *testing.T) {
	newGWRig(t, nil, map[string]int{"Aria": 110})
	if err := StartJupiterTemple(context.Background(), slog.New(slog.DiscardHandler)); err == nil || !strings.Contains(fmt.Sprint(err), JupiterField) {
		t.Fatalf("without the data: %v", err)
	}
}
