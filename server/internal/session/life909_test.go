package session

import (
	"bufio"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// Round 909: a player's death and revive reach everyone in view as 0x30BF
// kind 0, the life state (READ: CGObjChar::SetLifeState s:0x4a9c80 calls
// BroadcastStateChange s:0x4a8340 with kind 0 on 1 -> 2 and 2 -> 1). Before
// it, a killer's client had no word that the body it struck was dead, and
// drew it standing.
//
// The older tests read past these packets (readSkippingGuildBlock,
// deadWorldFixture.nothing, strikeClient.read); the ones here read them.

// isLifeState reports whether p is 0x30BF kind 0.
func isLifeState(p *proto.Packet) bool {
	if p == nil || p.Opcode != OpStateChange {
		return false
	}
	sc, ok := DecodeStateChange(p.Data)
	return ok && sc.Kind == StateKindLife
}

// readWithLife reads conn's next packet past any guild block message, a
// life-state change included.
func readWithLife(t *testing.T, conn net.Conn, r *bufio.Reader) *proto.Packet {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		switch p.Opcode {
		case guild.OpBlockBegin, guild.OpBlockChunk, guild.OpBlockEnd:
			continue
		}
		return p
	}
}

// quietWithLife reports that conn receives nothing at all within 300 ms.
func quietWithLife(t *testing.T, conn net.Conn, r *bufio.Reader) bool {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	p, err := proto.Read(r, nil, nil)
	if err == nil {
		t.Logf("unexpected packet %#04x", p.Opcode)
	}
	return err != nil
}

// expectLifeState fails unless p is 0x30BF {id, kind 0, value}.
func expectLifeState(t *testing.T, who string, p *proto.Packet, id int64, value byte) {
	t.Helper()
	if p.Opcode != OpStateChange {
		t.Fatalf("%s got %#04x, want 0x30bf", who, p.Opcode)
	}
	sc, ok := DecodeStateChange(p.Data)
	if !ok || sc.ObjectID != uint32(id) || sc.Kind != StateKindLife || sc.Value != value {
		t.Fatalf("%s got %+v, want {%d, kind 0, value %d}", who, sc, id, value)
	}
}

// lifeStatesIn is the life-state values about id among ps, in order.
func lifeStatesIn(ps []*proto.Packet, id int64) []byte {
	var out []byte
	for _, p := range ps {
		if !isLifeState(p) {
			continue
		}
		if sc, _ := DecodeStateChange(p.Data); sc.ObjectID == uint32(id) {
			out = append(out, sc.Value)
		}
	}
	return out
}

func TestStateChangeLifeRoundTrip(t *testing.T) {
	data := (&StateChange{ObjectID: 0x01020304, Kind: StateKindLife, Value: LifeValueDead}).Encode()
	if len(data) != 6 || data[4] != 0 || data[5] != 2 {
		t.Fatalf("encoded % x, want {u32 id, 0, 2}", data)
	}
	sc, ok := DecodeStateChange(data)
	if !ok || sc.ObjectID != 0x01020304 || sc.Kind != StateKindLife || sc.Value != LifeValueDead {
		t.Fatalf("decoded %+v (%v)", sc, ok)
	}
}

// A death tells Aria's own client and Bram, who sees her, value 2; a second
// mark of the same death says nothing; the revive in place tells both value
// 1 before anything else of it; a living character's revive is refused and
// says nothing.
func TestRound909DeathAndReviveReachTheView(t *testing.T) {
	f := startDeadWorldFixture(t)
	if _, _, err := f.chars.ApplyDamage(t.Context(), f.aria, 1<<30); err != nil {
		t.Fatal(err)
	}
	if !markDead(strikeDeps{hub: f.hub}, f.aria, time.Now()) {
		t.Fatal("markDead did not change the state")
	}
	expectLifeState(t, "Aria", readWithLife(t, f.connA, f.rA), f.aria, LifeValueDead)
	expectLifeState(t, "Bram", readWithLife(t, f.connB, f.rB), f.aria, LifeValueDead)
	// NEGATIVE: the same death again changes nothing and is not sent.
	if markDead(strikeDeps{hub: f.hub}, f.aria, time.Now()) {
		t.Fatal("a second markDead changed the state")
	}
	if !quietWithLife(t, f.connB, f.rB) {
		t.Fatal("Bram heard a second death")
	}
	f.send(t, f.connA, OpRevive, nil)
	expectLifeState(t, "Aria", readWithLife(t, f.connA, f.rA), f.aria, LifeValueAlive)
	if p := readWithLife(t, f.connA, f.rA); p.Opcode != OpReviveResult {
		t.Fatalf("Aria's packet after the life state is %#04x, want OpReviveResult", p.Opcode)
	}
	expectLifeState(t, "Bram", readWithLife(t, f.connB, f.rB), f.aria, LifeValueAlive)
	if !quietWithLife(t, f.connB, f.rB) {
		t.Fatal("Bram heard more than the life state of a revive")
	}
	// NEGATIVE: a living character's revive is answered "not dead" and the
	// view hears nothing.
	for !quietWithLife(t, f.connA, f.rA) {
	}
	f.send(t, f.connA, OpRevive, nil)
	if p := readWithLife(t, f.connA, f.rA); p.Opcode != OpReviveResult {
		t.Fatalf("a living revive answered %#04x, want OpReviveResult", p.Opcode)
	}
	if !quietWithLife(t, f.connB, f.rB) {
		t.Fatal("Bram heard a refused revive")
	}
}

// The older readers step over the life state and nothing else: the next
// reply still comes through them.
func TestOlderReadersStepOverTheLifeState(t *testing.T) {
	f := startDeadWorldFixture(t)
	f.kill(t, f.aria, time.Now())
	broadcastLife(f.hub, f.aria, LifeValueDead)
	if !f.nothing(t, f.connB, f.rB) {
		t.Fatal("deadWorldFixture.nothing counted a life state")
	}
	f.send(t, f.connA, OpRevive, nil)
	if p := f.read(t, f.connA, f.rA); p.Opcode != OpReviveResult {
		t.Fatalf("f.read gave %#04x after a revive, want OpReviveResult past the life states", p.Opcode)
	}
}
