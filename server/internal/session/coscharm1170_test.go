package session

import (
	"encoding/binary"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
)

// TestRound1170PetCharm: 0x70C5 command 0x0b answers with the emote message
// about the pet, but not for a dead one or one in a fight.
func TestRound1170PetCharm(t *testing.T) {
	rig := newCOSRig(t, 20)
	d := cosWorld.depsNow()
	owner, ok := d.hub.EntityByCharacterID(rig.charID)
	if !ok {
		t.Fatal("no owner")
	}
	o := combatPet997(t, owner, cos.KindGrowth)
	ask := func() int {
		t.Helper()
		rig.drain()
		body := append(binary.LittleEndian.AppendUint32(nil, o.uid), cos.CommandCharm)
		if err := handleCOSCommand(owner.Session, rig.charID, owner, body, d.hub, d.chars); err != nil {
			t.Fatal(err)
		}
		got := rig.drain()[OpEmote]
		for _, p := range got {
			if e, ok := DecodeEmote(p); !ok || e.ObjectID != o.uid || e.Emote != 1 {
				t.Fatalf("emote %+v", e)
			}
		}
		return len(got)
	}
	if n := ask(); n != 1 {
		t.Fatalf("an idle pet: %d emotes, want 1", n)
	}
	o.target = 5
	if n := ask(); n != 0 {
		t.Fatalf("a fighting pet did its trick (%d)", n)
	}
	o.target, o.dead = 0, true
	if n := ask(); n != 0 {
		t.Fatalf("a dead pet did its trick (%d)", n)
	}
}
