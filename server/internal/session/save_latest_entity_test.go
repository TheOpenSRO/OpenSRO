package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestSaveAllPositionsUsesNewestDuplicateEntity(t *testing.T) {
	SetPersistPosition(true)
	t.Cleanup(func() { SetPersistPosition(false) })
	ctx := context.Background()
	chars := character.NewMemStore()
	made, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	id := made.ID
	hub := world.NewHub()
	oldSess := gateway.NewTestSession(1)
	newSess := gateway.NewTestSession(2)
	rememberPlace(oldSess, "jangan", frameFor("jangan"), time.Now())
	rememberPlace(newSess, "jangan", frameFor("jangan"), time.Now())
	hub.Enter(oldSess, id, "Aria", 1, "jangan", world.Position{X: 1, Y: 2, Z: 3})
	hub.Enter(newSess, id, "Aria", 1, "jangan", world.Position{X: 10, Y: 20, Z: 30})
	var old, fresh world.Entity
	for _, e := range hub.AllEntities() {
		switch e.Session.ID() {
		case oldSess.ID():
			old = e
		case newSess.ID():
			fresh = e
		}
	}
	if fresh.Arrival <= old.Arrival {
		t.Fatalf("the newer session's arrival %d is not above the old one's %d", fresh.Arrival, old.Arrival)
	}
	SaveAllPositions(hub, chars)
	c, err := chars.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if c.PosX != 10 || c.PosY != 20 || c.PosZ != 30 {
		t.Fatalf("saved (%g, %g, %g), want the newest session's (10, 20, 30)", c.PosX, c.PosY, c.PosZ)
	}
}
