package session

import (
	"context"
	"testing"
	"time"
)

// CGObjPC::OnMountReq refuses a mount with 5 while the character is in a
// non-zero motion state; an attack windup occupies that slot here.
func TestMountRefusedDuringAttackWindup(t *testing.T) {
	rig := newCOSRig(t, 7)
	hub := cosWorld.depsNow().hub
	e, ok := hub.EntityByCharacterID(rig.charID)
	if !ok || e.Session == nil {
		t.Fatal("Aria is not in the world")
	}
	keepUp.armRun(rig.charID, 9001, time.Hour, &swingCast{}, func(*autoRun) (time.Duration, bool) { return time.Hour, true })
	t.Cleanup(func() { keepUp.Cancel(rig.charID) })
	if code := mountCOS(context.Background(), e.Session, rig.charID, nil, false); code != rideErrMotion {
		t.Fatalf("mount during attack windup = %d, want %d", code, rideErrMotion)
	}
}
