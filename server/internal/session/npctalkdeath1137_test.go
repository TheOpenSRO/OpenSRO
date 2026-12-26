package session

import (
	"context"
	"fmt"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
)

// A death ends an open NPC interaction (modes 5 and 6) and tells the client;
// a bare select stays. With the dead state on and off alike.
func TestDeathEndsNPCInteraction1137(t *testing.T) {
	for _, dead := range []bool{true, false} {
		for _, mode := range []byte{5, 6, 0} {
			t.Run(fmt.Sprintf("dead=%v/mode=%d", dead, mode), func(t *testing.T) {
				deadStateForTest(t, dead)
				rig := newArrivalRig(t)
				aria := rig.ids["Aria"]
				e, ok := rig.hub.EntityByCharacterID(aria)
				if !ok {
					t.Fatal("Aria is not in the world")
				}
				id := e.Session.ID()
				npcInteractions.mu.Lock()
				npcInteractions.m[id] = &npcInteraction{entity: 1234, selected: true, mode: mode}
				npcInteractions.mu.Unlock()
				t.Cleanup(func() { ForgetNPCInteraction(id) })

				out, err := landMonsterBlow(context.Background(), strikeDeps{chars: rig.chars, hub: rig.hub}, combat.Monster{}, aria,
					monsterStrikeOutcome{damage: 1 << 30})
				if err != nil || !out.died {
					t.Fatalf("setup: the kill %+v (err %v)", out, err)
				}
				npcInteractions.mu.Lock()
				st := *npcInteractions.m[id]
				npcInteractions.mu.Unlock()
				if mode == 0 {
					if !st.selected {
						t.Error("a bare select was ended by the death")
					}
					return
				}
				if st.mode != 0 {
					t.Errorf("the interaction stayed open after the death: mode %d", st.mode)
				}
				if p := rig.until("Aria", npctalk.OpEndResult); len(p.Data) != 1 || p.Data[0] != npctalk.ResultOK {
					t.Errorf("0xB04B % x, want 01", p.Data)
				}
			})
		}
	}
}
