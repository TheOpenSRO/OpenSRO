package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// Round 1094: the beginner's mark and the fortress position on the plate.

func TestBeginnerMark(t *testing.T) {
	w := startQuestWorld(t, quest.NewMemStore(), quest819Catalog(nil), nil)
	// The entry ends by telling an own mark (beginnerAfterEnter). send below
	// calls the handler beside the session's loop, so let the entry finish.
	w.cl.send(npctalk.OpSelect, npctalk.EncodeEntity(w.giver.UID))
	w.cl.next(npctalk.OpSelectResult)
	h := BeginnerMarkHandler(w.chars, w.hub)
	e, _ := w.hub.FindByName("Aria")
	send := func(flag byte) { _ = h(w.ctx, e.Session, &proto.Packet{Opcode: OpBeginnerMark, Data: []byte{flag}}) }
	t.Cleanup(func() { noteBeginnerMark(w.id, false); noteHelperMark(w.id, false) })
	send(1)
	if d := w.cl.next(OpBeginnerMarkSet).Data; len(d) != 5 || d[4] != 1 {
		t.Fatalf("told % x", d)
	}
	if on, _ := w.chars.BeginnerMark(w.ctx, w.id); !on {
		t.Error("not kept")
	}
	noteBeginnerMark(w.id, false)
	beginnerAtEntry(w.ctx, w.chars, w.id)
	if markFlags(w.id, 19)&beginnerMarkBit != 1 || markFlags(w.id, 20)&beginnerMarkBit != 0 {
		t.Error("the mark is for levels below 20")
	}
	send(0)
	if d := w.cl.next(OpBeginnerMarkSet).Data; d[4] != 0 {
		t.Errorf("told % x", d)
	}
	send(2)
	if d := w.cl.next(OpBeginnerMarkSet).Data; len(d) != 5 || d[4] != 2 {
		t.Fatalf("helper told % x", d)
	}
	if on, _ := w.chars.HelperMark(w.ctx, w.id); !on {
		t.Error("helper not kept")
	}
	if markFlags(w.id, 99) != 2 {
		t.Errorf("helper has a level limit: %d", markFlags(w.id, 99))
	}
	send(3)
	if d := w.cl.next(OpBeginnerMarkSet).Data; d[4] != 3 {
		t.Errorf("both marks told % x", d)
	}
	send(2)
	if d := w.cl.next(OpBeginnerMarkSet).Data; d[4] != 2 {
		t.Errorf("beginner off told % x", d)
	}
	w.cl.none(OpBeginnerMarkSet)
	// Bit 1 at level 20 refuses the whole request, helper bit included.
	w.hub.SetLevel(w.id, 20)
	send(3)
	w.cl.none(OpBeginnerMarkSet)
	if left := markFlags(w.id, 20); left != 2 {
		t.Errorf("a level-20 request changed the marks: %d", left)
	}
	// Reaching 20 with both marks on clears bit 1 and tells the view.
	w.hub.SetLevel(w.id, 19)
	send(3)
	if d := w.cl.next(OpBeginnerMarkSet).Data; d[4] != 3 {
		t.Fatalf("both before 20 told % x", d)
	}
	beginnerLevelUp(w.hub, w.id, 20, w.chars)
	if d := w.cl.next(OpBeginnerMarkSet).Data; d[4] != 2 {
		t.Errorf("reaching 20 told % x", d)
	}
	if left := markFlags(w.id, 20); left != 2 {
		t.Errorf("the beginner bit was not cleared: %d", left)
	}
	if on, _ := w.chars.BeginnerMark(w.ctx, w.id); on {
		t.Error("the beginner bit was not cleared in the store")
	}
	// Unknown bits are masked: a repeated 4 sends nothing.
	send(0)
	w.cl.next(OpBeginnerMarkSet)
	send(4)
	w.cl.none(OpBeginnerMarkSet)
	if helper, _ := w.chars.HelperMark(w.ctx, w.id); helper {
		t.Error("a request of 4 changed the helper bit")
	}
}

func TestPlateFortressRole(t *testing.T) {
	p := plateOf(&guild.Guild{ID: 7, Name: "G", Members: []guild.Member{{CharacterID: 3, SiegeAuthority: 2}}}, 3)
	b := (&EntityGuildUpdate{UID: 3, GuildID: p.ID, GuildName: p.Name, Role: p.Role}).Encode()
	if b[len(b)-2] != 2 || b[len(b)-1] != pcspawn.WarFlag(false) {
		t.Errorf("% x", b)
	}
}
