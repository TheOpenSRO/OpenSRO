package session

// Round 945: a berserk asked for in the arrival's protection is refused with
// the original's code 4 after the reply's six bytes (READ s:0x515b6d), the
// orbs kept and no berserk, so the client no longer reads it as an empty
// gauge.

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
)

func TestBerserk945ProtectedCode(t *testing.T) {
	f, zerk := berserkFixture(t, time.Hour)
	arrivals.Lock()
	prev := arrivals.byChar[f.aria]
	arrivals.byChar[f.aria] = &arrivalEntry{until: time.Now().Add(time.Minute)}
	arrivals.Unlock()
	t.Cleanup(func() {
		arrivals.Lock()
		defer arrivals.Unlock()
		if prev != nil {
			arrivals.byChar[f.aria] = prev
		} else {
			delete(arrivals.byChar, f.aria)
		}
	})
	f.send(t, f.connA, OpBerserk, (&CharacterNameRequest{Name: "Aria"}).Encode())
	p := f.read(t, f.connA, f.rA)
	r, err := DecodeBerserkResult(p.Data)
	if p.Opcode != OpBerserkResult || err != nil || r.Activated || r.Active || r.Gauge != berserk.Max || r.Code != BerserkErrProtected || len(p.Data) != 8 {
		t.Fatalf("the reply %#04x % x (%+v)", p.Opcode, p.Data, r)
	}
	if zerk.Active(f.aria) || zerk.Charges(f.aria) != berserk.Orbs {
		t.Fatal("the refusal spent the orbs or went berserk")
	}
}
