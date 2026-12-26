package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	reputation "github.com/TheOpenSRO/OpenSRO/server/internal/temple"
)

func reputationForTest(t *testing.T) *reputation.MemStore {
	t.Helper()
	old := templeBoard.Load()
	t.Cleanup(func() { templeBoard.Store(old) })
	st := reputation.NewMemStore()
	if err := SetTempleReputation(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	return st
}

// The rooms open to the side whose quests won more, once an opening, also
// over a restart inside it.
func TestTempleReputationOpensTheRooms(t *testing.T) {
	rig := newTempleRig(t)
	st := reputationForTest(t)
	ctx := context.Background()
	hall, aria := temple.hall, rig.players["Aria"].charID
	at := func(h, m int) time.Time { return time.Date(2026, 5, 4, h, m, 0, 0, time.UTC) }
	won := func(job int, code string, points int) {
		templePoints(ctx, aria, &quest.Quest{Code: "Q", JobType: job, Temple: code, TemplePoints: points})
	}
	access := func(room string) (out []uint8) {
		for _, w := range temple.rooms[room] {
			for _, g := range gatesIn(hall) {
				if g.World == w {
					out = append(out, g.Access)
				}
			}
		}
		return out
	}
	open := func(when time.Time, want string) {
		t.Helper()
		rig.collect("Aria", 50*time.Millisecond, OpUniqueNotice)
		temple.tick(ctx, when)
		var got []string
		for _, p := range rig.collect("Aria", 200*time.Millisecond, OpUniqueNotice) {
			if bytes.HasPrefix(p.Data, []byte{0x18, 0x0c}) { // not the uniques' own
				got = append(got, fmt.Sprintf("% x", p.Data[:4]))
				if size := map[byte]int{0: 12, 1: 12, 2: 4}[p.Data[2]]; len(p.Data) != size {
					t.Errorf("the notice % x, want %d bytes", p.Data, size)
				}
			}
		}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("notice %v, want %s", got, want)
		}
	}
	// Selkis' keeps no reputation: always everyone's.
	open(at(11, 0), "18 0c 02 03")
	won(int(gameworld.JobThief), "TEMPLE_ANUBIS", 300)
	won(int(gameworld.JobMerchant), "TEMPLE_ANUBIS", 100)
	won(int(gameworld.JobHunter), "TEMPLE_ANUBIS", 100)
	won(int(gameworld.JobHunter), "TEMPLE_NOWHERE", 900)
	open(at(13, 0), "18 0c 00 02")
	if got := access("anubis"); !bytes.Equal(got, []byte{gameworld.AccessThief, gameworld.AccessThief}) {
		t.Errorf("Anubis' gates %v", got)
	}
	// Haroeris' after a tie: the room runs and nothing leads in.
	open(at(15, 0), "18 0c 01 00")
	if len(temple.rooms["haroeris"]) != 1 || len(access("haroeris")) != 0 {
		t.Errorf("Haroeris' after a tie: %v", access("haroeris"))
	}
	// The points won since count for the next opening, not for this one, which
	// a restart finds settled.
	won(int(gameworld.JobMerchant), "TEMPLE_ANUBIS", 200)
	if err := SetTempleReputation(ctx, st); err != nil {
		t.Fatal(err)
	}
	anubis := gameworld.TempleOpenings[1]
	if side := temple.sideAt(ctx, anubis, at(13, 0)); side != gameworld.TempleSideThieves {
		t.Errorf("settled twice: %d", side)
	}
	if side := temple.sideAt(ctx, anubis, at(19, 0)); side != gameworld.TempleSideMerchantHunters {
		t.Errorf("the next opening went to %d", side)
	}
	temple.everyone = true
	if side := temple.sideAt(ctx, anubis, at(13, 0)); side != gameworld.TempleSideAll {
		t.Errorf("open to every job: %d", side)
	}
}

// The window: refused in the original's order, answered at the own side's
// associate and from the icon.
func TestTempleReputationWindow(t *testing.T) {
	t.Cleanup(jobStates.Clear)
	rig := newTempleRig(t)
	reputationForTest(t)
	ctx := context.Background()
	aria := rig.players["Aria"]
	e, _ := rig.hub.EntityByCharacterID(aria.charID)
	var npcs []npcspawn.NPC
	for i, code := range []string{"NPC_SD_M_AREA_MERCHANT", "NPC_SD_T_AREA_THIEF", "NPC_CH_SMITH"} {
		n := npcAt(uint32(20+i), e.Pos.X+10, e.Pos.Z, npcspawn.FromNest)
		n.Code = code
		npcs = append(npcs, n)
	}
	installNPCsForTest(t, npcs...)
	handle := TempleHandler(rig.hub)
	ask := func(op, reply uint16, data []byte) []byte {
		t.Helper()
		if err := handle(ctx, aria.sess, &proto.Packet{Opcode: op, Data: data}); err != nil {
			t.Fatal(err)
		}
		return rig.until("Aria", reply).Data
	}
	at := func(i int) []byte { return binary.LittleEndian.AppendUint32([]byte{0}, npcs[i].UID) }
	icon := []byte{1}
	jobStates.Store(aria.charID, byte(0))
	for _, c := range []struct {
		job   byte
		level int
		data  []byte
		want  reputation.Refusal
	}{
		{0, 110, icon, reputation.RefuseJob},
		{gameworld.JobHunter, 104, icon, reputation.RefuseLevel},
		{gameworld.JobHunter, 110, at(1), reputation.RefuseSide},
		{gameworld.JobThief, 110, at(0), reputation.RefuseSide},
		{gameworld.JobThief, 110, at(2), reputation.RefusePlace},
		{gameworld.JobThief, 110, []byte{0, 9, 9, 9, 9}, reputation.RefusePlace},
		{gameworld.JobThief, 110, []byte{7}, reputation.RefuseError},
	} {
		jobStates.Store(aria.charID, c.job)
		rig.hub.SetLevel(aria.charID, c.level)
		if got := ask(reputation.OpBoard, reputation.OpBoardAck, c.data); !bytes.Equal(got, []byte{1, byte(c.want)}) {
			t.Errorf("%+v: % x", c, got)
		}
	}
	templePoints(ctx, aria.charID, &quest.Quest{Code: "Q", JobType: int(gameworld.JobThief), Temple: "TEMPLE_HAROERIS", TemplePoints: 1000})
	for _, data := range [][]byte{icon, at(1)} {
		got := ask(reputation.OpBoard, reputation.OpBoardAck, data)
		if len(got) != 35 || got[0] != 0 || binary.LittleEndian.Uint32(got[31:]) != 1000 {
			t.Errorf("the window % x", got)
		}
	}
	if got := ask(reputation.OpPoints, reputation.OpPointsAck, nil); len(got) != 16 || binary.LittleEndian.Uint32(got[12:]) != 1000 {
		t.Errorf("the points % x", got)
	}
	// The icon comes with the hall and goes with the way out.
	if err := EnterInstance(ctx, aria.sess, temple.hall, "test"); err != nil {
		t.Fatal(err)
	}
	if got := rig.until("Aria", reputation.OpIcon).Data; !bytes.Equal(got, []byte{1}) {
		t.Errorf("in the hall % x", got)
	}
	templeIcon(aria.sess, aria.charID, 110, rig.hub, false)
	if got := rig.until("Aria", reputation.OpIcon).Data; !bytes.Equal(got, []byte{0}) {
		t.Errorf("outside % x", got)
	}
}

func TestOpeningsAround(t *testing.T) {
	times := []time.Duration{15 * time.Hour, 20 * time.Hour}
	at := func(d, h, m int) time.Time { return time.Date(2026, 5, d, h, m, 0, 0, time.UTC) }
	for _, c := range [][3]time.Time{{at(4, 14, 59), at(3, 20, 0), at(4, 15, 0)}, {at(4, 15, 0), at(4, 15, 0), at(4, 20, 0)},
		{at(4, 23, 0), at(4, 20, 0), at(5, 15, 0)}} {
		if last, next := openingsAround(times, c[0]); !last.Equal(c[1]) || !next.Equal(c[2]) {
			t.Errorf("at %v: %v, %v", c[0], last, next)
		}
	}
}
