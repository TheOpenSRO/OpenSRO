package session

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// Aria's guild attacks fortress 1, which guild 77 holds; Bram has no guild.
func TestFortressBattle1058(t *testing.T) {
	ctx := context.Background()
	z := startStrikeZone(t)
	guilds := guild.NewMemStore()
	old := guildPlateStore.Load()
	SetGuildPlateStore(guilds)
	g, err := guilds.Create(ctx, "Attackers", z.ariaChar, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	store := siege.NewMemStore(siege.Fortress{ID: 1, GuildID: 77, NPCHired: 1})
	fortressRT.Store(&fortressRuntime{store: store, chars: z.chars, hub: z.hub})
	t.Cleanup(func() {
		SetGuildPlateStore(nil)
		guildPlateStore.Store(old)
		fortressRT.Store(nil)
		fortressStanding.Store(nil)
	})

	at := gameworld.ZonePlace{Region: 25000, X: 100, Z: 100}
	zone := func(id int, name, code string) *gameworld.EventZone {
		return &gameworld.EventZone{ID: id, Zone: name, Str: [5]string{code, siege.Defs[0].World}}
	}
	StandFortresses(z.hub, z.monsters, &gameworld.Ref{
		EventZones: map[string]*gameworld.EventZone{"HEART": zone(1, "HEART", "H_01"), "GATE": zone(2, "GATE", "G_01")},
		ZonePlaces: map[string]gameworld.ZonePlace{"HEART": at, "GATE": at},
		FortressObjects: map[string]gameworld.FortressObject{"H_01": {ID: 11, Code: "H_01", Kind: 1, MaxHP: 2},
			"G_01": {ID: 12, Code: "G_01", Kind: 3, MaxHP: 1}},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	f := fortressStanding.Load()
	// Beside the two, in their frame.
	for _, s := range f.structs {
		m, _ := z.monsters.Get(int64(s.uid))
		m.Zone, m.X, m.Z, m.Footprint = "jangan", z.aria.x+3, z.aria.z, nil
		z.monsters.SpawnStructure(m)
	}
	heart, gate := int64(fortressUIDBase+1), int64(fortressUIDBase+2)
	refused := func(c *strikeClient, id int64, key string) {
		t.Helper()
		c.write(t, OpAttack, (&AttackRequest{CharacterName: c.name, TargetMonsterID: id}).Encode())
		for {
			p := c.read(t)
			if p.Opcode != OpAttackResult {
				continue
			}
			if r, err := DecodeAttackResult(p.Data); err != nil || !strings.HasSuffix(r.Error, key) {
				t.Errorf("%s at %x: %+v %v, want ..%s", c.name, id, r, err, key)
			}
			return
		}
	}
	refused(z.aria, gate, "CAN_ONLYPERIODFORT")

	// Without a sign-up Aria's guild has no part in it.
	startFortressBattles(ctx)
	refused(z.aria, gate, "CANT_ATTACK_FORTRESS")
	endFortressBattles(ctx)
	if err := store.AddRequest(ctx, siege.Request{Fortress: 1, GuildID: g.ID}); err != nil {
		t.Fatal(err)
	}
	startFortressBattles(ctx)
	refused(z.bram, gate, "CANT_ATTACK_FORTRESS")

	// Bare hands do 1. The gate breaks and stays, and does not hit back.
	r, _ := z.aria.attack(t, gate)
	if r.Error != "" || r.MonsterDamage != 1 || r.MonsterRemainingHP != 0 || r.MonsterDied || r.PlayerDamageTaken != 0 {
		t.Fatalf("the blow at the gate: %+v", r)
	}
	if m, ok := z.monsters.Get(gate); !ok || m.HP != 0 || !f.byUID(gate).Broken() {
		t.Error("the broken gate is gone or not broken")
	}
	z.aria.attack(t, heart)
	if r, _ = z.aria.attack(t, heart); r.Error != "" {
		t.Fatalf("the last blow at the heart: %+v", r)
	}
	// The fortress is theirs: everything whole, and not to be hit by them.
	fort, _ := store.Get(ctx, 1)
	if fort.GuildID != 77 || fort.TempGuildID != g.ID || fort.NPCHired != 0 {
		t.Errorf("after the capture %+v", fort)
	}
	for id, hp := range map[int64]int{heart: 2, gate: 1} {
		if m, _ := z.monsters.Get(id); m.HP != hp || f.byUID(id).Guild != g.ID || f.byUID(id).Broken() {
			t.Errorf("%x has %d health, guild %d", id, m.HP, f.byUID(id).Guild)
		}
	}
	refused(z.aria, heart, "CAN_ATTACK_ATTGUILD")
	// A gate is anybody's to hit (round 1071).
	if r, _ = z.aria.attack(t, gate); r.Error != "" || r.MonsterDamage != 1 {
		t.Errorf("a blow at the own gate: %+v", r)
	}
	endFortressBattles(ctx)
	if fort, _ = store.Get(ctx, 1); fort.GuildID != g.ID || fort.TempGuildID != 0 {
		t.Errorf("after the war %+v", fort)
	}
	// The reset structures' upgrade time starts again at the war's end (the
	// shard's _SiegeFortressFinished resets MakeDate to now).
	for _, s := range f.structs {
		if s.fortress == 1 && (s.made.IsZero() || fortressNow().Sub(s.made) > time.Minute) {
			t.Errorf("after the lost war %s's upgrade time is not restarted: made %v", s.codeName, s.made)
		}
	}
	refused(z.aria, gate, "CAN_ONLYPERIODFORT")
}
