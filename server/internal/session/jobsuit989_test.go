package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
)

type suitTypes989 struct{}

func (suitTypes989) HasPlus(uint32) bool { return true }
func (suitTypes989) JobState(items []pcspawn.Item) byte {
	for _, item := range items {
		if item.RefItemID == suit913 {
			return jobs.StateTrader
		}
	}
	return pcspawn.JobStateNone
}

func TestSuitIdentityInView(t *testing.T) {
	w := startSuitWorld913(t)
	SetSpawnItemRefs(suitItems913())
	t.Cleanup(func() { SetSpawnItemRefs(nil) })
	for _, wear := range []bool{true, false} {
		jobWearLocks.Delete(w.aria)
		beginJobChange(w.ariaS, w.d, w.aria, wear, w.slot)
		jobChanges.mu.Lock()
		ch := jobChanges.m[w.aria]
		jobChanges.mu.Unlock()
		ch.timer.Stop()
		finishJobChange(w.ariaS, w.d, w.aria, ch)
		wantOp, wantName, wantState := uint16(OpUnequipBroadcast), "Aria", byte(pcspawn.JobStateNone)
		if wear {
			wantOp, wantName, wantState = OpEquipBroadcast, "Ari", jobs.StateTrader
		}
		equipmentSeen, refreshed := false, false
		for i := 0; i < 16; i++ {
			p := w.read(t, w.connB, w.rB)
			if p.Opcode == wantOp {
				equipmentSeen = true
			}
			if p.Opcode != npcspawn.OpSingleSpawn {
				continue
			}
			rec, rest, err := pcspawn.Decode(p.Data, suitTypes989{})
			if err != nil || !equipmentSeen || rec.UID != uint32(w.aria) || rec.Name != wantName || rec.JobState != wantState || len(rest) != 1 || rest[0] != pcSpawnType {
				t.Fatalf("wear=%v equipment=%v uid=%d name=%q state=%d trailing=%x err=%v", wear, equipmentSeen, rec.UID, rec.Name, rec.JobState, rest, err)
			}
			refreshed = true
			break
		}
		if !refreshed {
			t.Fatal("observer got no identity refresh")
		}
	}
}

func TestSuitRefreshAudience(t *testing.T) {
	if refreshKnown.wants(false, 0, 0) || refreshKnown.wants(true, 1, 2) || !refreshKnown.wants(true, 2, 2) {
		t.Fatal("only a known current arrival should be refreshed")
	}
}
