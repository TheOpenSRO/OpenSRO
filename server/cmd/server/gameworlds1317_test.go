package main

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
)

// Round 1317: an NPC npcpos stands on an instance's own floor is there though
// no nest hatches it; one a nest hatched is not there twice, and the open
// world's NPCs do not come into a quest's copy of their region.
func TestInstanceNPCsWithoutANest(t *testing.T) {
	const hall, field = 0x8010, 25000
	b := &gameWorldBuild{npcs: npcspawn.Table{1: {Code: "NPC_NESTED"}, 2: {Code: "NPC_LOST"}, 3: {Code: "NPC_TOWN"}}, rows: []npcspawn.Row{
		{RefID: 1, Region: hall, X: 100, Z: 100}, {RefID: 2, Region: hall, X: -4000, Y: 70, Z: -3000}, {RefID: 3, Region: field, X: 5, Z: 5},
	}}
	have := []npcspawn.NPC{{Record: npcspawn.Record{RefID: 1, Region: hall, X: 101, Z: 100}, Code: "NPC_NESTED"}}
	got := b.unnested(&gameworld.WorldRef{Regions: []uint16{hall, field}}, have)
	if len(got) != 1 || got[0].Code != "NPC_LOST" || got[0].X != -4000 || got[0].Region != hall || got[0].Source != npcspawn.FromNpcpos || got[0].UID == 0 {
		t.Fatalf("placed %+v, want NPC_LOST alone, at its row's place", got)
	}
	if got := b.unnested(&gameworld.WorldRef{Regions: []uint16{field}}, nil); len(got) != 0 {
		t.Errorf("a copy of the open world's region got its NPCs: %+v", got)
	}
}
