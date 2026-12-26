package session

import (
	"bytes"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// Round 1157: the pages of the new player's guide are kept per character and
// told when the client asks.
func TestEventGuideKeepsThePagesShown(t *testing.T) {
	w := startQuestWorld(t, quest.NewMemStore(), quest819Catalog(nil), nil)
	w.cl.send(npctalk.OpSelect, npctalk.EncodeEntity(w.giver.UID))
	w.cl.next(npctalk.OpSelectResult)
	h := EventGuideHandler(w.chars, w.hub)
	e, _ := w.hub.FindByName("Aria")
	state := func() []byte {
		_ = h(w.ctx, e.Session, &proto.Packet{Opcode: OpGuideSeen, Data: make([]byte, 8)})
		return w.cl.next(OpGuideState).Data
	}
	if d := state(); !bytes.Equal(d, make([]byte, 8)) {
		t.Fatalf("a new character was told % x", d)
	}
	send := func(data ...byte) []byte {
		_ = h(w.ctx, e.Session, &proto.Packet{Opcode: OpGuideSeen, Data: data})
		return w.cl.next(OpGuideSeenResult).Data
	}
	if d := send(1, 0, 0, 0, 0, 0, 0, 0); !bytes.Equal(d, []byte{1, 1, 0, 0, 0, 0, 0, 0, 0}) {
		t.Errorf("page 1: % x", d)
	}
	// The answer names the page asked for, not every page.
	if d := send(0, 0, 0, 0x20, 0, 0, 0, 0); !bytes.Equal(d, []byte{1, 0, 0, 0, 0x20, 0, 0, 0, 0}) {
		t.Errorf("page 30: % x", d)
	}
	refused := []byte{2, 0x01, 0x5C}
	for _, bad := range [][]byte{{1}, {}, {0, 0, 0, 0x40, 0, 0, 0, 0}, {1, 0, 0, 0, 0, 0, 0, 0, 0}} {
		if d := send(bad...); !bytes.Equal(d, refused) {
			t.Errorf("% x answered % x", bad, d)
		}
	}
	if seen, _ := w.chars.GuideSeen(w.ctx, w.id); seen != 1|1<<29 {
		t.Errorf("kept %x", seen)
	}
	if d := state(); !bytes.Equal(d, []byte{1, 0, 0, 0x20, 0, 0, 0, 0}) {
		t.Errorf("told % x", d)
	}
}
