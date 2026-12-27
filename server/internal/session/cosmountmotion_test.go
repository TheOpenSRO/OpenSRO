package session

import (
	"context"
	"testing"
	"time"
)

// CGObjPC::OnMountReq refuses a mount with 0xB in the battle state, and a
// mount with 2 while an attack windup occupies the casting slot. A summon's
// own mount skips the battle check.
func TestMountRefusalsFromBattleAndWindup(t *testing.T) {
	rig := newCOSRig(t, 7)
	hub := cosWorld.depsNow().hub
	e, ok := hub.EntityByCharacterID(rig.charID)
	if !ok || e.Session == nil {
		t.Fatal("Aria is not in the world")
	}

	battleStates.Store(rig.charID, &battleState{until: time.Now().Add(time.Minute)})
	t.Cleanup(func() { battleStates.Delete(rig.charID) })
	if code := mountCOS(context.Background(), e.Session, rig.charID, nil, false); code != 0xB {
		t.Fatalf("mount in battle = %d, want 0xB", code)
	}
	battleStates.Delete(rig.charID)

	if res, _ := rig.use(fxFlute); res.Error != "" {
		t.Fatalf("summoning the pet: %+v", res)
	}
	owned := cosWorld.owned(rig.charID)
	if len(owned) == 0 {
		t.Fatal("no COS is out")
	}
	keepUp.armRun(rig.charID, 9001, time.Hour, &swingCast{}, func(*autoRun) (time.Duration, bool) { return time.Hour, true })
	t.Cleanup(func() { keepUp.Cancel(rig.charID) })
	if code := mountCOS(context.Background(), e.Session, rig.charID, owned[0], false); code != 2 {
		t.Fatalf("mount during attack windup = %d, want 2", code)
	}
	keepUp.Cancel(rig.charID)

	battleStates.Store(rig.charID, &battleState{until: time.Now().Add(time.Minute)})
	if res, _ := rig.use(fxTigerScroll); res.Error != "" {
		t.Fatalf("a ride scroll's own mount in battle: %+v", res)
	}
	if riderMount(rig.charID) == nil {
		t.Fatal("the ride summoned in battle was not mounted")
	}
}
