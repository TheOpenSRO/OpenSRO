package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// interactionInReach holds the shop and storage requests to the NPC's
// interaction range (FindInteractionNPC -> FindTarget), and refuses when no
// interaction is open.
func TestInteractionInReach(t *testing.T) {
	ctx := context.Background()
	hub := world.NewHub()
	npc := npcAt(5, 100, 0, npcspawn.FromNest)
	npc.Flags, npc.Interact = npcspawn.FlagInteractions, []byte{1}
	installNPCsForTest(t, npc)
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	sess := gateway.NewTestSession(1)
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	t.Cleanup(func() { ForgetNPCInteraction(sess.ID()) })
	if interactionInReach(hub, sess, 1) {
		t.Fatal("no interaction was open")
	}
	npcInteractions.mu.Lock()
	npcInteractions.m[sess.ID()] = &npcInteraction{entity: npc.UID, mode: 6, service: 1}
	npcInteractions.mu.Unlock()
	if !interactionInReach(hub, sess, 1) {
		t.Fatal("an NPC in reach was refused")
	}
	hub.Relocate(sess, world.Position{X: 500, Z: 0}, world.MoveRelocate, 0)
	if interactionInReach(hub, sess, 1) {
		t.Fatal("an NPC 400 away was accepted")
	}
}
