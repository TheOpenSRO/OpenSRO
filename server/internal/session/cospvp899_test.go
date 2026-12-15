package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 899 (cospvp.go): an attack pet takes its owner's player target when
// the owner may hit it (s:0x528f40 runs the owner's s:0x5293a0), strikes it
// with the blow counted against the owner and named by the pet's uid, and is
// refused 0xB0C5 {2, 2, code} where the owner would be.
func TestRound899AttackPetPlayerTarget(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("thief", "pw")
	accounts.Add("trader", "pw")
	chars := character.NewMemStore()
	a, _ := chars.Create(ctx, 1, "Robin")
	b, _ := chars.Create(ctx, 2, "Mercer")
	for _, id := range []int64{a.ID, b.ID} {
		if err := chars.SetLeveling(ctx, id, 50, 5000, 0, 60, 60); err != nil {
			t.Fatal(err)
		}
	}
	hub := world.NewHub()
	js := jobs.NewMemStore()
	SetJobDeps(JobDeps{Store: js, Chars: chars, Hub: hub})
	t.Cleanup(func() { jobRT.Store(nil) })
	t.Cleanup(func() {
		for _, id := range []int64{a.ID, b.ID} {
			jobStates.Delete(id)
			jobRecs.Delete(id)
			battleStates.Delete(id)
			battleTold.Delete(id)
		}
	})
	jobStates.Store(a.ID, jobs.StateNone)
	jobStates.Store(b.ID, jobs.StateNone)
	items := stubCombatItems{}
	inv := inventory.NewMemStore(nil)
	eq := equipment.NewMemStore(inv)
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub), COSHandler(hub, chars))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ListenAndServe(sctx)
	login := func(user, name string) *chatClient {
		conn := dialTestServer(t, srv.Addr)
		t.Cleanup(func() { conn.Close() })
		c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
		c.send(OpLogin, (&LoginRequest{Username: user, Password: "pw"}).Encode())
		c.next(OpLoginResult)
		c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: name}).Encode())
		c.next(OpEnterWorldResult)
		return c
	}
	ca := login("thief", "Robin")
	cb := login("trader", "Mercer")
	ea, _ := hub.FindByName("Robin")
	eb, _ := hub.FindByName("Mercer")
	hub.Relocate(ea.Session, world.Position{X: 100, Z: 100}, world.MoveRelocate, 0)
	hub.Relocate(eb.Session, world.Position{X: 102, Z: 100}, world.MoveRelocate, 0)
	ea, _ = hub.FindByName("Robin")

	pet := &cosObj{owner: a.ID, kind: cos.KindGrowth, zone: ea.Zone, pos: world.Position{X: 101, Z: 100}}
	pet.rec.HGP = 10000
	pet.row.Level = 50
	cosWorld.add(pet)
	t.Cleanup(func() { cosWorld.remove(pet) })
	command := func(kind byte) {
		t.Helper()
		body := binary.LittleEndian.AppendUint32(nil, pet.uid)
		body = append(body, cos.CommandAttack)
		body = binary.LittleEndian.AppendUint32(body, uint32(b.ID))
		ca.send(cos.OpCOSCommand, append(body, kind))
	}

	// Out of a job, no PK: the owner may not hit Mercer, nor may the pet.
	command(PvPTargetCharacter)
	if got := ca.next(cos.OpCOSCommandAck).Data; !bytes.Equal(got, cosAttackFail(pet.uid, jobs.ErrPKProhibited)) {
		t.Fatalf("refusal % x", got)
	}
	if pet.target != 0 {
		t.Fatal("a refused target was taken")
	}

	// A thief's pet on a trader: taken, and its blow lands.
	jobStates.Store(a.ID, jobs.StateThief)
	jobStates.Store(b.ID, jobs.StateTrader)
	command(PvPTargetCharacter)
	deadline := time.Now().Add(2 * time.Second)
	for {
		cosWorld.mu.Lock()
		got, kind := pet.target, pet.targetKind
		cosWorld.mu.Unlock()
		if got == b.ID && kind == PvPTargetCharacter {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the pet's target %d kind %d", got, kind)
		}
		time.Sleep(10 * time.Millisecond)
	}
	before, _ := chars.GetByID(ctx, b.ID)
	cd := combatDeps{chars: chars, eq: eq, items: items, hub: hub, monsters: combat.NewHub()}
	cosStrikePlayerSide(ctx, cd, pet, PvPTargetCharacter, b.ID)
	st := cb.next(OpPlayerStruck).Data
	if binary.LittleEndian.Uint32(st) != pet.uid || st[4] != 0 || binary.LittleEndian.Uint32(st[5:]) != uint32(b.ID) {
		t.Fatalf("OpPlayerStruck % x", st)
	}
	dmg := int32(binary.LittleEndian.Uint32(st[9:]))
	after, _ := chars.GetByID(ctx, b.ID)
	if dmg < 1 || after.HP != before.HP-int(dmg) {
		t.Fatalf("damage %d, HP %d -> %d", dmg, before.HP, after.HP)
	}
	// The blow is the owner's: both in battle.
	if !inBattle(a.ID, time.Now()) || !inBattle(b.ID, time.Now()) {
		t.Fatal("the pet's blow left the owner or the target out of battle")
	}

	// Same side again: the next blow is refused and the target dropped.
	jobStates.Store(a.ID, jobs.StateHunter)
	cosStrikePlayerSide(ctx, cd, pet, PvPTargetCharacter, b.ID)
	if got := ca.next(cos.OpCOSCommandAck).Data; !bytes.Equal(got, cosAttackFail(pet.uid, jobs.ErrWrongTarget)) {
		t.Fatalf("refusal at the blow % x", got)
	}
	if pet.target != 0 || pet.targetKind != 0 {
		t.Fatal("a refused blow kept the target")
	}
}
