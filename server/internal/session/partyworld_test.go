package session

// Round 1030: Pharaoh's Tomb on a live gateway -- the field gate's party rule,
// the running instance, the day's entries, the way out.

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
)

func newTombRig(t *testing.T, levels map[string]int) *gwRig {
	t.Helper()
	const points = "ID,Code,ObjectID,ZoneName,Region,X,Y,Z,Radius,Interaction7,Interaction9,WorldID\n" +
		"164,GATE_TOMB_IN,901,SN_D,19019,202,398,1782,10,0,0,1\n" +
		"165,GATE_TOMB_OUT_1,902,SN_1,29631,1559,755,1775,10,0,0,57\n" +
		"166,GATE_TOMB_OUT_2,903,SN_2,31423,1559,755,1775,10,0,0,58\n"
	header := strings.SplitN(teleportLinksCSV, "\n", 2)[0] + "\n"
	zeros := strings.Repeat(",0", strings.Count(header, ",")-1) + "\n"
	tab, err := teleport.Read(strings.NewReader(points),
		strings.NewReader(header+"164,165"+zeros+"164,166"+zeros+"165,164"+zeros+"166,164"+zeros),
		strings.NewReader(teleportBuildingsCSV+"901,STORE_IN,SN_G,19019,202,398,1782,xxx\n"+
			"902,STORE_OUT_1,SN_A,29631,1559,755,1775,xxx\n903,STORE_OUT_2,SN_B,31423,1559,755,1775,xxx\n"))
	if err != nil {
		t.Fatal(err)
	}
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		c := tabs[gameworld.TableWorldConfig]
		for i, region := range []string{"29631", "31423"} {
			id, group := fmt.Sprint(57+i), fmt.Sprintf("T_TOMB_%d", i)
			tabs[gameworld.TableWorld].Append(id, "INS_TOMB_"+id, "1", "200", "8", "0", "0", "0", "7200000", "300000", group)
			tabs[gameworld.TableRegion].Append(id, region)
			tabs[gameworld.TableStartPos].Append(id, region, "1559", "755", "1775", "0")
			for k, v := range map[string]string{"PARTY": "ON", "GAME_WORLD_ASSIGNED": "ON", "ENTRY_MAXIMUM_NUM": "2", "LEVEL_MINIMUM_NUM": "100"} {
				row := make([]string, len(c.Columns))
				for j, name := range c.Columns {
					row[j] = map[string]string{"Service": "1", "GroupCodeName128": group, "ValueCodeName128": "ENTER_LIMIT_CONDITION_" + k, "Value": v}[name]
				}
				c.Append(row...)
			}
		}
	}
	gwRigExtra = func(rig *gwRig) []gateway.Handler {
		return []gateway.Handler{TeleportHandler(rig.chars, gameWorldDeps().Equipment, rig.hub, tab, nil, true, nil, nil)}
	}
	defer func() { gwRefExtra, gwRigExtra = nil, nil }()
	rig := newGWRig(t, nil, levels)
	d := gameWorldDeps()
	d.Instances, d.Parties = gameworld.NewMemCharStore(), party.NewHub()
	SetGameWorldDeps(d)
	return rig
}

func TestPharaohTomb(t *testing.T) {
	rig := newTombRig(t, map[string]int{"Aria": 105, "Bran": 101, "Cora": 60})
	ctx := context.Background()
	id := func(n string) int64 { return rig.players[n].charID }
	d := gameWorldDeps()
	stand := func(n string) {
		_, bucket, pos, _, ok := teleportArrival(teleport.Point{Region: 19019, X: 202, Z: 1782, WorldID: 1})
		if !ok {
			t.Fatal("no King's Valley")
		}
		if _, _, _, ok := rig.hub.ChangeZone(rig.players[n].sess, bucket, pos); !ok {
			t.Fatal(n, "could not stand at the gate")
		}
	}
	use := func(n string, from, to uint16) *TeleportResult {
		t.Helper()
		rig.send(n, OpTeleportUse, clientTeleportUse(from, to))
		r, err := DecodeTeleportResult(rig.until(n, OpTeleportResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		if r.OK {
			rig.until(n, OpChangeZoneResult)
		}
		return r
	}
	refused := func(n string, to, code uint16) {
		t.Helper()
		if r := use(n, 164, to); r.OK || r.Code != code {
			t.Fatalf("%s to %d: %+v, want refusal %#x", n, to, r, code)
		}
	}
	in := func(n string) *gameworld.World { return instanceOf(hubOfChar(rig.hub, id(n))) }
	for _, n := range []string{"Aria", "Bran", "Cora"} {
		stand(n)
	}
	refused("Aria", 165, gameworld.CodeParty) // alone
	member := func(n string) party.Member { return party.Member{CharacterID: id(n), Name: n} }
	p, err := d.Parties.Form(member("Aria"), member("Bran"), party.FlagExpShare|party.FlagItemShare)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Parties.Add(p.ID, member("Cora")); err != nil {
		t.Fatal(err)
	}
	refused("Cora", 165, gameworld.CodeLevel)
	refused("Bran", 165, gameworld.CodeMasterLayer) // the master is outside

	if r := use("Aria", 164, 165); !r.OK {
		t.Fatalf("the master: %+v", r)
	}
	w := in("Aria")
	if w == nil || w.ID.World != 57 {
		t.Fatal("the master is not in the tomb")
	}
	if got := hex.EncodeToString(rig.until("Bran", OpUniqueNotice).Data); got != "1b0c3900" {
		t.Fatalf("the difficulty notice %s", got)
	}
	refused("Bran", 166, gameworld.CodeMasterLayer) // another difficulty
	if r := use("Bran", 164, 165); !r.OK || in("Bran") != w {
		t.Fatalf("the member: %+v", r)
	}

	// Out by the tomb's own gate, back into the running layer for no entry.
	if r := use("Bran", 165, 164); !r.OK || in("Bran") != nil {
		t.Fatalf("the way out: %+v", r)
	}
	stand("Bran")
	refused("Bran", 166, gameworld.CodeAssigned)
	if r := use("Bran", 164, 165); !r.OK || in("Bran") != w {
		t.Fatalf("back in: %+v", r)
	}
	if row, _, _ := d.Instances.Get(ctx, id("Bran"), 57); row.EntriesOn(time.Now()) != 1 {
		t.Fatalf("%d entries after a way back, want 1", row.EnterCount)
	}

	// The day's two entries.
	for i := 0; i < 2; i++ {
		if r := use("Aria", 165, 164); !r.OK {
			t.Fatalf("out: %+v", r)
		}
		stand("Aria")
		if last := i == 1; last {
			// The close is posted to the world's goroutine: until it has run,
			// a way back into the running layer is no entry (round 1125).
			closing := in("Bran")
			closing.CloseManually()
			closing.Sync()
			refused("Aria", 165, gameworld.CodeEntryMax)
			if r := use("Aria", 164, 166); !r.OK {
				t.Fatalf("the other difficulty has its own entries: %+v", r)
			}
			break
		}
		w.CloseManually()
		rig.until("Bran", OpChangeZoneResult)
		stand("Bran")
		if r := use("Aria", 164, 165); !r.OK {
			t.Fatalf("the second entry: %+v", r)
		}
		if r := use("Bran", 164, 165); !r.OK {
			t.Fatalf("the member's second: %+v", r)
		}
	}
}

func TestEntriesStartOverEachDay(t *testing.T) {
	now := time.Date(2026, 5, 2, 0, 5, 0, 0, time.Local)
	r := gameworld.CharInstance{Key: 7, EnterCount: 2, LastEnterTime: now.Add(-10 * time.Minute)}
	if n := r.EntriesOn(now); n != 0 {
		t.Fatalf("%d entries after midnight, want 0", n)
	}
	if got := r.Entered(8, true, now); got.EnterCount != 1 || got.Key != 8 {
		t.Fatalf("a new layer: %+v", got)
	}
	if got := r.Entered(7, true, now); got.EnterCount != 0 {
		t.Fatalf("the same layer: %+v", got)
	}
	if got := r.Entered(7, false, now); got.EnterCount != 3 {
		t.Fatalf("a world with no limit counts on: %+v", got)
	}
}
