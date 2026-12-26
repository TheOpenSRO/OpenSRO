package session

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// Round 1176: an attack order the pet takes ends its owner's invisibility
// (s:0x4d2592, mask 2, no row); another command, a missing target or a pet
// that cannot fight leaves it.
func TestRound1176AttackOrderEndsTheOwnersInvisibility(t *testing.T) {
	w, owner, o, _, _ := fight1139(t, cos.KindGrowth, 20)
	order := func(cmd byte, target int64) {
		t.Helper()
		body := append(binary.LittleEndian.AppendUint32(nil, o.uid), cmd)
		body = binary.LittleEndian.AppendUint32(body, uint32(target))
		if err := handleCOSCommand(new(gateway.Session), owner.CharacterID, owner, body, w.hub, w.chars); err != nil {
			t.Fatal(err)
		}
	}
	hidden := func() bool { return buffBooks.Sight(owner.CharacterID).Hide != 0 }

	func() {
		l := buffLock(owner.CharacterID)
		l.Lock()
		defer l.Unlock()
		startBuffOnLocked(w.hub, hiddenSkill(2), owner.CharacterID, owner.CharacterID, time.Now())
	}()
	if !hidden() {
		t.Fatal("the owner is not invisible")
	}
	order(cos.CommandFollow, 0)
	order(cos.CommandAttack, w.monster+999)
	o.dead = true
	order(cos.CommandAttack, w.monster)
	o.dead = false
	if !hidden() {
		t.Fatal("an order that starts no attack ended the invisibility")
	}
	order(cos.CommandAttack, w.monster)
	if o.target != w.monster {
		t.Fatalf("target %d, want %d", o.target, w.monster)
	}
	if hidden() {
		t.Fatal("the attack order left the owner invisible")
	}
}
