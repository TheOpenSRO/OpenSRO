package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A return scroll used inside an instanced world casts like one in the field:
// the cast's lookup is the session's own hub, not the open world's.
func TestReturnScrollCastsInsideAnInstanceWorld(t *testing.T) {
	rig := newScrollRig(t, 40)
	e, ok := rig.hub.EntityByCharacterID(rig.charID)
	if !ok {
		t.Fatal("setup: Aria is not in the open world")
	}
	inst := world.NewHub()
	if _, _, _, ok := rig.hub.Transfer(e.Session, inst, "fixture_instance", world.Position{X: 100, Z: 100}, false); !ok {
		t.Fatal("setup: the transfer to the instance failed")
	}
	res := rig.use(fixtureReturnScroll, 0, 0)
	if res.Error != "" || res.Code != 0 {
		t.Fatalf("a return scroll inside an instance was refused: %+v", res)
	}
	if res.CastMs == 0 {
		t.Errorf("the return scroll started with no cast delay: %+v", res)
	}
}
