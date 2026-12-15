package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The cape's wire (round 897, docs/protocol/pvp.md 6).
func TestFreePvPWire(t *testing.T) {
	if OpFreePvP != 0x7516 || OpFreePvPResult != 0xB516 {
		t.Fatal("opcodes")
	}
	if got := EncodeCapeSet(0x01020304, 3); !bytes.Equal(got, []byte{1, 4, 3, 2, 1, 3}) {
		t.Fatalf("set % x", got)
	}
	if got := EncodeCapeRefusal(0x8008); !bytes.Equal(got, []byte{2, 0x08, 0x80}) {
		t.Fatalf("refusal % x", got)
	}
	if got := capeStripStart(0x01020304); !bytes.Equal(got, []byte{4, 3, 2, 1, 2, 1, 10}) {
		t.Fatalf("0x3041 % x", got)
	}
}

// Over the wire: the change, its refusals and its cancels, as
// GObjPC_HandleSiegeMsg_516 (s:0x51b7b0) orders them.
func TestFreePvPCapeChange(t *testing.T) {
	f := startDeadWorldFixtureWith(t, func(chars character.Store, hub *world.Hub) gateway.Handler {
		return FreePvPHandler(hub)
	})
	old := capeChangeWait
	capeChangeWait = 100 * time.Millisecond
	t.Cleanup(func() {
		capeChangeWait = old
		for _, id := range []int64{f.aria, f.bram} {
			dropCape(id)
			battleStates.Delete(id)
			battleTold.Delete(id)
			jobStates.Delete(id)
		}
	})
	jobStates.Store(f.aria, jobs.StateNone)
	jobStates.Store(f.bram, jobs.StateNone)
	uid := uint32(f.aria)
	expect := func(who string, p *proto.Packet, op uint16, data []byte) {
		t.Helper()
		if p.Opcode != op || !bytes.Equal(p.Data, data) {
			t.Fatalf("%s got %#04x % x, want %#04x % x", who, p.Opcode, p.Data, op, data)
		}
	}
	both := func(op uint16, data []byte) {
		t.Helper()
		expect("Aria", f.read(t, f.connA, f.rA), op, data)
		expect("Bram", f.read(t, f.connB, f.rB), op, data)
	}
	cancel := append(binary.LittleEndian.AppendUint32(nil, uid), 2)

	// Red: 0x3041 {uid, 2, 1, 10} to both, then 0xB516 {1, uid, 1} to both.
	f.send(t, f.connA, OpFreePvP, []byte{pvp.CapeRed})
	both(OpStripStart, capeStripStart(f.aria))
	both(OpFreePvPResult, EncodeCapeSet(uid, pvp.CapeRed))
	if capeOf(f.aria) != pvp.CapeRed {
		t.Fatalf("cape %d", capeOf(f.aria))
	}
	e, _ := f.hub.EntityByCharacterID(f.aria)
	rec, _, err := pcspawn.Decode(playerRecord(viewDeps{ctx: context.Background(), hub: f.hub, chars: f.chars}, e, time.Now()), nil)
	if err != nil || rec.PVPCape != pvp.CapeRed {
		t.Fatalf("spawn row 4: %d (err %v)", rec.PVPCape, err)
	}

	// Refusals go to the asker alone, coded by s:0x51ba30.
	refused := func(conn int, req byte, code uint16) {
		t.Helper()
		c, r, other, or := f.connA, f.rA, f.connB, f.rB
		if conn == 1 {
			c, r, other, or = f.connB, f.rB, f.connA, f.rA
		}
		f.send(t, c, OpFreePvP, []byte{req})
		expect("asker", f.read(t, c, r), OpFreePvPResult, EncodeCapeRefusal(code))
		if !f.nothing(t, other, or) {
			t.Fatal("a refusal reached the view")
		}
	}
	refused(0, pvp.CapeRed, pvp.ErrCapeChangeTeam) // the cape worn
	refused(0, 7, pvp.ErrCapeChangeTeam)           // out of range, caped
	refused(1, 6, pvp.ErrCapeOn)                   // out of range, uncaped
	// The battle state refuses (MEASURED: cape off in battle, 0x8008).
	battleStates.Store(f.aria, &battleState{until: time.Now().Add(time.Minute)})
	refused(0, pvp.CapeNone, pvp.ErrCapeOff)
	battleStates.Delete(f.aria)
	// A job suit: 0x8007.
	jobStates.Store(f.bram, jobs.StateTrader)
	refused(1, pvp.CapeBlue, pvp.ErrCapeJob)
	jobStates.Store(f.bram, jobs.StateNone)

	// A change cancelled by a 0 request: 0x3042 {uid, 2} to both, the cape
	// kept; another team asked during it is refused.
	capeChangeWait = time.Hour
	f.send(t, f.connA, OpFreePvP, []byte{pvp.CapeGray})
	both(OpStripStart, capeStripStart(f.aria))
	refused(0, pvp.CapeBlue, pvp.ErrCapeChangeTeam)
	f.send(t, f.connA, OpFreePvP, []byte{pvp.CapeNone})
	both(OpStripCancel, cancel)
	if capeOf(f.aria) != pvp.CapeRed || capeChangePending(f.aria) {
		t.Fatalf("after the cancel: cape %d pending %v", capeOf(f.aria), capeChangePending(f.aria))
	}
	// A movement request cancels it (MEASURED: 0x3042 about 50 ms after the
	// move; destmove.go runs cancelJobChange, which clears either change).
	f.send(t, f.connA, OpFreePvP, []byte{pvp.CapeGray})
	both(OpStripStart, capeStripStart(f.aria))
	cancelJobChange(f.hub, f.aria)
	both(OpStripCancel, cancel)
	if capeOf(f.aria) != pvp.CapeRed || capeChangePending(f.aria) {
		t.Fatal("a move left the change running")
	}
	// A blow cancels it too (markBattle, s:0x4e1df0).
	f.send(t, f.connA, OpFreePvP, []byte{pvp.CapeGray})
	both(OpStripStart, capeStripStart(f.aria))
	markBattle(f.hub, f.aria, time.Now())
	both(OpStripCancel, cancel)
	battleStates.Delete(f.aria)
	battleTold.Delete(f.aria)

	// Off: the 10 seconds, then {1, uid, 0}.
	capeChangeWait = 100 * time.Millisecond
	f.send(t, f.connA, OpFreePvP, []byte{pvp.CapeNone})
	both(OpStripStart, capeStripStart(f.aria))
	both(OpFreePvPResult, EncodeCapeSet(uid, pvp.CapeNone))
	if capeOf(f.aria) != pvp.CapeNone {
		t.Fatal("still caped")
	}

	// A warp leaves no cape.
	capes.mu.Lock()
	capes.worn[f.aria] = pvp.CapeYellow
	capes.mu.Unlock()
	dropCape(f.aria)
	if capeOf(f.aria) != pvp.CapeNone {
		t.Fatal("a warp kept the cape")
	}

	// Round 899 (s:0x4fd7f0 reads only the transports' map): a pet out does
	// not refuse, a summoned transport does.
	capeChangeWait = time.Hour
	for _, kind := range []int{cos.KindGrowth, cos.KindAbility} {
		pet := &cosObj{owner: f.bram, kind: kind}
		cosWorld.add(pet)
		f.send(t, f.connB, OpFreePvP, []byte{pvp.CapeBlue})
		both(OpStripStart, capeStripStart(f.bram))
		f.send(t, f.connB, OpFreePvP, []byte{pvp.CapeNone})
		both(OpStripCancel, append(binary.LittleEndian.AppendUint32(nil, uint32(f.bram)), 2))
		cosWorld.remove(pet)
	}
	cart := &cosObj{owner: f.bram, kind: cos.KindTransport}
	cosWorld.add(cart)
	logs := captureLog(t)
	refused(1, pvp.CapeBlue, pvp.ErrCapeOn)
	cosWorld.remove(cart)
	// Round 899 (OURS): every refusal is logged at INFO with its reason.
	if out := logs.String(); !strings.Contains(out, "level=INFO") || !strings.Contains(out, "free pvp: cape refused") ||
		!strings.Contains(out, `reason="a transport summoned"`) || !strings.Contains(out, "code=0x") {
		t.Fatalf("the refusal's log line: %q", out)
	}
	if code, reason := capeRefusalCode(context.Background(), world.Entity{CharacterID: f.bram, Life: world.LifeAlive}, pvp.CapeBlue, time.Now()); code != 0 {
		t.Fatalf("the cart put away still refuses: %#x %s", code, reason)
	}

	// The dead are refused.
	f.kill(t, f.aria, time.Now())
	refused(0, pvp.CapeRed, pvp.ErrCapeOn)
}
