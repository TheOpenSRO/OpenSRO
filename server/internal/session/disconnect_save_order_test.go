package session

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// blockingSaveStore holds SavePosition until release is closed, after
// signalling entered once.
type blockingSaveStore struct {
	character.Store
	entered chan struct{}
	release chan struct{}
}

func (s *blockingSaveStore) SavePosition(ctx context.Context, id int64, zone, frame string, x, y, z float64) error {
	select {
	case s.entered <- struct{}{}:
	default:
	}
	<-s.release
	return s.Store.SavePosition(ctx, id, zone, frame, x, y, z)
}

// A disconnect's notice to the players left in the zone must go out before
// the position write, which can wait up to positionSaveTimeout (round 573's
// review): a stalled store must not delay them seeing the character leave.
func TestDisconnectNotifiesOthersBeforeSaving(t *testing.T) {
	SetPersistPosition(true)
	t.Cleanup(func() { SetPersistPosition(false) })
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	accounts.Add("bob", "hunter3")
	mem := character.NewMemStore()
	if _, err := mem.Create(ctx, 1, "Aria"); err != nil {
		t.Fatalf("Create Aria: %v", err)
	}
	if _, err := mem.Create(ctx, 2, "Bram"); err != nil {
		t.Fatalf("Create Bram: %v", err)
	}
	store := &blockingSaveStore{Store: mem, entered: make(chan struct{}, 1), release: make(chan struct{})}
	hub := world.NewHub()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()
	left := make(chan struct{}, 2)
	disconnect := WorldDisconnectHandler(hub, store)
	srv := &gateway.Server{Addr: addr, Handle: gateway.Chain(LoginHandler(accounts), WorldHandler(store, nil, hub)),
		OnDisconnect: func(sess *gateway.Session) {
			disconnect(sess)
			left <- struct{}{}
		}}
	srvCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ListenAndServe(srvCtx)

	f := &deadWorldFixture{}
	connA := dialTestServer(t, addr)
	t.Cleanup(func() { connA.Close() })
	rA := bufio.NewReader(connA)
	f.login(t, connA, rA, "alice", "hunter2", "Aria")
	connB := dialTestServer(t, addr)
	t.Cleanup(func() { connB.Close() })
	rB := bufio.NewReader(connB)
	f.login(t, connB, rB, "bob", "hunter3", "Bram")
	// Bob's view holds Aria, so her departure is his message.
	expectPlayerSpawn(t, connB, rB, 1)

	connA.Close()
	select {
	case <-store.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the disconnect handler did not save the position")
	}
	connB.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	notified := false
	for {
		p, err := proto.Read(rB, nil, nil)
		if err != nil {
			break
		}
		if p.Opcode == npcspawn.OpSingleDespawn {
			notified = true
			break
		}
	}
	if !notified {
		t.Fatal("the other player was not told the character left while the save was blocked")
	}
	close(store.release)
	select {
	case <-left:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the disconnect handler to return")
	}
}
