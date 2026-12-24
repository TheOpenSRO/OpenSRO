package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1060: a pet's move decided before its owner changed zones is not sent
// after the change, where its coordinates mean another place.
func TestRound1060MoveFromBeforeAZoneChangeIsDropped(t *testing.T) {
	for _, arrives := range []bool{false, true} {
		rig := newCOSRig(t, 20)
		hub := cosWorld.depsNow().hub
		owner := stand1056(t, hub, rig.charID, 100, 100)
		o := add1056(t, owner, cos.KindGrowth, 90, 100)
		cd, _ := skillDeps()
		a := cosAction{o: o, hub: hub, hgp: -1, hp: -1, moveTo: &world.Position{X: 95, Z: 100}, arrival: o.arrival}
		if arrives {
			cosArrived(context.Background(), stand1056(t, hub, rig.charID, 5000, 5000))
		}
		rig.drain()
		cosWorld.act(context.Background(), cosDepsIn(cd, hub), a, time.Now())
		want := 1
		if arrives {
			want = 0
		}
		if got := len(rig.drain()[proto.OpMovementResponse]); got != want {
			t.Errorf("zone change %v: %d moves sent, want %d", arrives, got, want)
		}
	}
}
