package session

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// TestQuickSlotsAreKeptWithTheCharacter (round 1151): 0x7158 type 1 stores one
// slot of the session's character, unanswered, and the load answers the bar.
func TestQuickSlotsAreKeptWithTheCharacter(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	accounts, chars := account.NewMemStore(), character.NewMemStore()
	if _, err := accounts.Register(ctx, "alice", "pw"); err != nil {
		t.Fatal(err)
	}
	acct, _ := accounts.Authenticate(ctx, "alice", "pw")
	if _, err := chars.Create(ctx, acct.ID, "Aria"); err != nil {
		t.Fatal(err)
	}
	hub := world.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandlerWithHook(chars, equipment.NewMemStore(inventory.NewMemStore(nil)), hub, nil, nil),
		AutoPotionHandler(chars, hub, nil), QuickSlotHandler(chars, hub, nil))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	serveForTest(t, ctx, &gateway.Server{Addr: addr, Handle: handle, OnDisconnect: WorldDisconnectHandler(hub, nil)})
	conn := dialTestServer(t, addr)
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	write := func(op uint16, data ...byte) {
		t.Helper()
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	until := func(op uint16) string {
		t.Helper()
		for i := 0; i < 12; i++ {
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			p, err := proto.Read(r, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if p.Opcode == op {
				return fmt.Sprintf("% x", p.Data)
			}
		}
		t.Fatalf("no %#x", op)
		return ""
	}
	bar := func() string { t.Helper(); write(OpQuickSlotsLoad); return until(OpQuickSlots) }

	write(OpLogin, (&LoginRequest{Username: "alice", Password: "pw"}).Encode()...)
	until(OpLoginResult)
	write(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode()...)
	until(OpEnterWorldResult)
	if got := bar(); got != "00" {
		t.Errorf("a bar never saved: %s, want a count of 0", got)
	}
	write(OpAutoPotionSave, 1, 12, 0x49, 0xac, 0x79, 0, 0)
	write(OpAutoPotionSave, 1, 3, 0x4a, 0xee, 3, 0, 0)
	write(OpAutoPotionSave, 1, 251, 0x49, 1, 0, 0, 0) // past the last slot
	write(OpAutoPotionSave, 1, 4, 0x49, 1, 0)         // short
	write(OpAutoPotionSave, 0, 1, 0x49, 1, 0, 0, 0)   // another type
	if got := bar(); got != "02 03 4a ee 03 00 00 0c 49 ac 79 00 00" {
		t.Errorf("the bar: %s", got)
	}
	write(OpAutoPotionSave, 1, 12, 0, 0, 0, 0, 0)
	if got := bar(); got != "02 03 4a ee 03 00 00 0c 00 00 00 00 00" {
		t.Errorf("after slot 12 was emptied: %s", got)
	}
}
