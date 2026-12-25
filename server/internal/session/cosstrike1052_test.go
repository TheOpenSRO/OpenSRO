package session

import (
	"bytes"
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1052: a pet's blow names the pet in the OpMonsterDamaged payload
// (MonsterDamaged.Striker), so every client in view plays its swing; a
// player's own blow still sends the 16 bytes with no striker.
func TestMonsterDamagedStriker(t *testing.T) {
	plain := (&MonsterDamaged{MonsterID: 7, Damage: 12, RemainingHP: 88}).Encode()
	if len(plain) != 16 {
		t.Fatalf("a player's blow encodes %d bytes, want 16", len(plain))
	}
	pet := (&MonsterDamaged{MonsterID: 7, Damage: 12, RemainingHP: 88, Striker: 21}).Encode()
	if len(pet) != 20 {
		t.Fatalf("a pet's blow encodes %d bytes, want 20", len(pet))
	}
	if !bytes.Equal(pet[:16], plain) {
		t.Errorf("the striker changed the first 16 bytes: % x / % x", pet[:16], plain)
	}
	back, err := DecodeMonsterDamaged(pet)
	if err != nil || back.Striker != 21 || back.MonsterID != 7 || back.Damage != 12 || back.RemainingHP != 88 {
		t.Fatalf("round trip %+v %v", back, err)
	}
	noPet, err := DecodeMonsterDamaged(plain)
	if err != nil || noPet.Striker != 0 {
		t.Fatalf("a player's blow has no striker: %+v %v", noPet, err)
	}
}

// A pet's live blow reaches every watcher, naming the pet.
func TestPetStrikeBroadcastsThePet(t *testing.T) {
	ctx := context.Background()
	w, _, b := petFight997(t)
	prev := cosWorld.deps.Load()
	cosWorld.deps.Store(&cosDeps{hub: w.hub, enabled: true})
	t.Cleanup(func() { cosWorld.deps.Store(prev) })
	pet := combatPet997(t, b, cos.KindGrowth)
	cosWorld.mu.Lock()
	pet.pos = world.Position{}
	cosWorld.mu.Unlock()
	cosStrike(ctx, combatDeps{hub: w.hub, monsters: w.monsters}, pet, w.monster)
	for _, c := range []*friendClient{w.aria, w.bram} {
		msg, err := DecodeMonsterDamaged(c.expect(t, OpMonsterDamaged).Data)
		if err != nil {
			t.Fatal(err)
		}
		if msg.Striker != uint32(pet.uid) || msg.MonsterID != w.monster {
			t.Fatalf("a watcher got %+v, want the pet %d's blow on monster %d", msg, pet.uid, w.monster)
		}
	}
}
