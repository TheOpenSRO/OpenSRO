package session

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The fortress's ground is region 25000, Jangan's town's: Aria's guild attacks,
// Bram has no part in the war.
func TestFortressGround1058(t *testing.T) {
	ctx := context.Background()
	z := startStrikeZone(t)
	guilds := guild.NewMemStore()
	old, oldNet := guildPlateStore.Load(), recallNetwork.Load()
	SetGuildPlateStore(guilds)
	t.Cleanup(func() {
		SetGuildPlateStore(nil) // and the plates kept of it
		guildPlateStore.Store(old)
		recallNetwork.Store(oldNet)
		fortressRT.Store(nil)
		fortressStanding.Store(nil)
	})
	g, err := guilds.Create(ctx, "Attackers", z.ariaChar, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	store := siege.NewMemStore(siege.Fortress{ID: 1, GuildID: 77})
	if err := store.AddRequest(ctx, siege.Request{Fortress: 1, GuildID: g.ID}); err != nil {
		t.Fatal(err)
	}
	fortressRT.Store(&fortressRuntime{store: store, chars: z.chars, hub: z.hub})

	worlds := reftable.New("ID", "WorldCodeName128", "Type", "WorldMaxCount", "WorldMaxUserCount")
	worlds.Append("2", siege.Defs[0].World, "0", "1", "300")
	regions := reftable.New("WorldID", "RegionID")
	regions.Append("2", "25000")
	tables := map[string]*reftable.Table{gameworld.TableWorld: worlds, gameworld.TableRegion: regions}
	ref, err := gameworld.Build(func(name string) *reftable.Table { return tables[name] })
	if err != nil {
		t.Fatal(err)
	}
	ref.EventZones = map[string]*gameworld.EventZone{"HEART": {ID: 1, Zone: "HEART", Str: [5]string{"H_01", siege.Defs[0].World}}}
	ref.ZonePlaces = map[string]gameworld.ZonePlace{"HEART": {Region: 25000, X: 900, Z: 900}}
	ref.FortressObjects = map[string]gameworld.FortressObject{"H_01": {ID: 11, Code: "H_01", Kind: 1, MaxHP: 2}}
	StandFortresses(z.hub, z.monsters, ref, slog.New(slog.NewTextHandler(io.Discard, nil)))
	SetRecallNetwork(&teleport.Table{Points: []teleport.Point{
		{ID: 1, Code: "GATE_JA_FORT_GATE1", Region: 25000, X: 300, Z: 400, WorldID: 2},
		{ID: 3, Code: "GATE_JA_REVIVAL_GATE", Region: 25000, X: 700, Z: 800, WorldID: 2},
		{ID: 2, Code: "GATE_JA_FORT_GATE1", Region: 25001, X: 300, Z: 400, WorldID: 7}}})

	aria, _ := z.hub.EntityByCharacterID(z.ariaChar)
	bram, _ := z.hub.FindByName("Bram")
	if _, ok := fortressReturn(ctx, aria); ok {
		t.Error("a place to come back to without a war")
	}
	sendOutsidersOut(ctx, RegenDeps{})
	if e, _ := z.hub.EntityByCharacterID(bram.CharacterID); e.Arrival != bram.Arrival {
		t.Error("sent out without a war")
	}
	startFortressBattles(ctx)
	sendOutsidersOut(ctx, RegenDeps{})
	if e, _ := z.hub.EntityByCharacterID(bram.CharacterID); e.Arrival == bram.Arrival {
		t.Error("the outsider stays")
	}
	if e, _ := z.hub.EntityByCharacterID(z.ariaChar); e.Arrival != aria.Arrival {
		t.Error("the attacker was sent out")
	}
	regionOf := func(at arrivalPlace) (uint16, float64, float64) { return regionLocalOf(at.bucket, at.pos) }
	at, ok := fortressReturn(ctx, aria)
	if r, x, y := regionOf(at); !ok || r != 25000 || x != 300 || y != 400 {
		t.Errorf("an attacker comes back at %d %.0f %.0f %v, want the gate", r, x, y, ok)
	}
	if _, ok := fortressReturn(ctx, world.Entity{CharacterID: bram.CharacterID, Zone: aria.Zone, Pos: aria.Pos}); ok {
		t.Error("an outsider has a place to come back to")
	}
	f := fortressStanding.Load()
	f.battles[1].Holder = g.ID
	at, ok = fortressReturn(ctx, aria)
	if r, x, y := regionOf(at); !ok || r != 25000 || x != 700 || y != 800 {
		t.Errorf("a defender comes back at %d %.0f %.0f %v, want the Gate of Resurrection", r, x, y, ok)
	}
}
