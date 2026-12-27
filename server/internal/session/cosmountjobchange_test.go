package session

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
)

// CGObjPC::OnMountReq refuses a mount with 11 while a suit or cape change is
// pending (chardata+0x13).
func TestMountRefusedDuringJobChange(t *testing.T) {
	rig := newCOSRig(t, 7)
	hub := cosWorld.depsNow().hub
	e, ok := hub.EntityByCharacterID(rig.charID)
	if !ok || e.Session == nil {
		t.Fatal("Aria is not in the world")
	}
	jobChanges.mu.Lock()
	jobChanges.m[rig.charID] = &jobChange{}
	jobChanges.mu.Unlock()
	t.Cleanup(func() {
		jobChanges.mu.Lock()
		delete(jobChanges.m, rig.charID)
		jobChanges.mu.Unlock()
	})
	req := make([]byte, 5)
	req[0] = 1
	binary.LittleEndian.PutUint32(req[1:], 99)
	if err := handleRide(context.Background(), e.Session, rig.charID, req); err != nil {
		t.Fatal(err)
	}
	p := rig.until(cos.OpCOSRideAck)
	if string(p.Data) != string(cos.Refusal(11)) {
		t.Fatalf("mount during job change: % x, want 11", p.Data)
	}
}
