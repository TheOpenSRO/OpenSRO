package session

import "testing"

// A zone change ends an open NPC interaction, as GObjPC::EndInteraction does.
// Without it the old interaction stays busy and a store or talk in the new
// zone is refused 0x1C0B.
func TestZoneChangeEndsNPCInteraction(t *testing.T) {
	rig := newArrivalRig(t)
	e, ok := rig.hub.EntityByCharacterID(rig.ids["Aria"])
	if !ok {
		t.Fatal("Aria is not in the world")
	}
	id := e.Session.ID()
	npcInteractions.mu.Lock()
	npcInteractions.m[id] = &npcInteraction{entity: 1234, selected: true, mode: 6}
	npcInteractions.mu.Unlock()
	t.Cleanup(func() { ForgetNPCInteraction(id) })
	if entity, mode := NPCInteractionMode(id); entity != 1234 || mode != 6 {
		t.Fatalf("the test interaction is %d/%d, want 1234/6", entity, mode)
	}
	rig.send("Aria", OpGMCommand, (&GMCommandRequest{Name: "Aria", Line: "/goto donwhang"}).Encode())
	if res, err := DecodeGMCommandResult(rig.until("Aria", OpGMCommandResult).Data); err != nil || res.Refused {
		t.Fatalf("/goto donwhang answered %+v %v", res, err)
	}
	rig.until("Aria", OpChangeZoneResult)
	if entity, mode := NPCInteractionMode(id); entity != 0 || mode != 0 {
		t.Fatalf("an interaction survived the zone change: entity %d, mode %d", entity, mode)
	}
}
