package main

import "testing"

// Round 894: combatSpeciesOf hands a species' col 76 block to combat, so a
// spawned monster of a blocking species blocks (until then it never set
// Species.Block and every monster's block was 0). The roster's typed rows
// read 0 and stay 0.
func TestRound894CombatSpeciesCarriesBlock(t *testing.T) {
	if got := combatSpeciesOf(monsterSpec{Name: "Test Blocker", Level: 30, Block: 20}).Block; got != 20 {
		t.Errorf("Block %d, want col 76's 20", got)
	}
	for _, spec := range monsterSpecs {
		if got := combatSpeciesOf(spec).Block; got != spec.Block {
			t.Errorf("%s: Block %d, want its spec's %d", spec.Name, got, spec.Block)
		}
	}
}
