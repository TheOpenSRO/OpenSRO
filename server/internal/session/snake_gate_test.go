package session

import (
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestSnakeGateTrip(t *testing.T) {
	const points = "ID,Code,ObjectID,ZoneName,Region,X,Y,Z,Radius,Interaction7,Interaction9,WorldID\n" +
		"71,GATE_JINSI_04x01-bldg,900,SN_B4,-32764,0,0,0,0,0,0,1\n" +
		"79,GATE_JINSI_05x01,0,SN_B5,-32765,-260,-28,370,10,0,0,1\n"
	const building = teleportBuildingsCSV + "900,STORE_TQ_SNAKEGATE,SN_GATE,-32764,-520,4,-200,xxx\n"
	header := strings.SplitN(teleportLinksCSV, "\n", 2)[0] + "\n"
	read := func(rows, links string) *teleport.Table {
		tab, err := teleport.Read(strings.NewReader(rows), strings.NewReader(header+links), strings.NewReader(building))
		if err != nil {
			t.Fatal(err)
		}
		return tab
	}
	for _, bad := range []string{
		strings.Replace(points, "SN_B4,-32764", "SN_B4,-32763", 1),
		strings.Replace(points, "SN_B5,-32765", "SN_B5,-32764", 1),
		strings.Replace(points, "370,10,0,0,1", "370,10,0,0,96", 1),
		strings.Replace(points, "-260,-28,370", "0,0,0", 1),
		strings.Replace(points, "05x01", "05x02", 1),
	} {
		if len(read(bad, "").Links) != 0 {
			t.Fatalf("linked invalid gate: %s", bad)
		}
	}
	custom := read(points, "71,79,120,1,70,110,0,0,0,0,0,0,0,0,0,0,0,0\n")
	if list := custom.LinksFrom(71); len(list) != 1 || list[0].Fee != 120 || len(list[0].Rules) != 1 {
		t.Fatal("lost the archive's fee or restrictions")
	}
	tab := read(points, "")
	if len(tab.LinksFrom(71)) != 1 || len(tab.LinksFrom(79)) != 0 {
		t.Fatal("expected a one-way trip")
	}
	rig := newTeleportRig(t, teleportRigOpts{network: tab, level: 90, gold: 123})
	if _, ok := dungeonEntry(0x8003); !ok {
		t.Fatal("B5 was not registered at startup")
	}
	if res := rig.use(71, 79); res.OK || res.Code != teleport.ErrInteractionTarget {
		t.Fatalf("field request: %+v", res)
	}
	e, _ := rig.hub.EntityByCharacterID(rig.players["Aria"].charID)
	stand := func(x float64) {
		if _, _, _, ok := rig.hub.ChangeZone(e.Session, "dungeon/32772", world.Position{X: x, Y: 4, Z: 200}); !ok {
			t.Fatal("could not place player on B4")
		}
	}
	stand(900)
	if res := rig.use(71, 79); res.OK || res.Code != teleport.ErrTooFar {
		t.Fatalf("far request: %+v", res)
	}
	stand(-510)
	if res := rig.use(71, 71); res.OK || res.Code != teleportNoLink {
		t.Fatalf("wrong destination: %+v", res)
	}
	// Operators can narrow the default opening to a ten-minute window.
	withRules934(t, `[{"id":"snake-hours","what":{"actions":["teleport_gate"]},
	    "where":{"regions":[32772]},"to":{"regions":[32771]},
	    "when":{"hours":[["04:10","04:00"]]},"message":"Snake Gate closed."}]`)
	at936(t, 4, 10)
	if res := rig.use(71, 79); res.OK || res.Code != RuleErrScoped || res.Reason != "Snake Gate closed." {
		t.Fatalf("closed gate: %+v", res)
	}
	if here, ok := rig.hub.EntityByCharacterID(e.CharacterID); !ok || here.Zone != "dungeon/32772" || here.Pos.X != -510 || here.Pos.Z != 200 {
		t.Fatal("a refused request moved the player")
	}
	at936(t, 4, 0)
	if res := rig.use(71, 79); !res.OK || res.Fee != 0 || res.Destination != "SN_B5" {
		t.Fatalf("snake gate receipt: %+v", res)
	}
	if got := rig.arrival(); got.Zone != "dungeon/32771" || got.FrameRegion != got.Zone || got.X != -260 || got.Y != -28 || got.Z != -370 {
		t.Fatalf("B5 arrival: %+v", got)
	}
	if rig.gold() != 123 {
		t.Fatal("unexpected charge")
	}
}
