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
	network, err := teleport.Read(strings.NewReader("ID,Code,ObjectID,ZoneName,Region,X,Y,Z,Radius,Interaction7,Interaction9,WorldID\n"+
		"1,GATE_JA_FORT_GATE1,0,,25000,300,0,400,0,0,0,2\n"+
		"2,GATE_JA_FORT_GATE1,0,,25001,300,0,400,0,0,0,7\n"+
		"3,GATE_JA_REVIVAL_GATE,0,,25000,700,0,800,0,0,0,2\n"+
		"4,GATE_CH_FORT_GATE1,0,,25001,500,0,600,0,0,0,1\n"+
		"5,GATE_CH,0,,25001,900,0,1000,0,0,0,1\n"),
		strings.NewReader(strings.SplitAfter(npcLinksCSV, "\n")[0]+"1,4"+strings.Repeat(",0", 16)+"\n4,1"+strings.Repeat(",0", 16)+"\n"),
		strings.NewReader("ID,Code,NameStrID,Region,X,Y,Z,Fortress\n"))
	if err != nil {
		t.Fatal(err)
	}
	SetRecallNetwork(network)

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
	if r, x, y := regionOf(at); !ok || r != 25001 || x != 500 || y != 600 {
		t.Errorf("an attacker comes back at %d %.0f %.0f %v, want outside the entrance", r, x, y, ok)
	}
	at, ok = fortressReturn(ctx, world.Entity{CharacterID: bram.CharacterID, Zone: aria.Zone, Pos: aria.Pos})
	if r, x, _ := regionOf(at); !ok || r != 25001 || x != 500 {
		t.Errorf("an outsider comes back at %d %.0f %v, want outside the entrance", r, x, ok)
	}
	if e, _ := z.hub.EntityByCharacterID(bram.CharacterID); true {
		if r, x, y := regionLocalOf(e.Zone, e.Pos); r != 25001 || x != 900 || y != 1000 {
			t.Errorf("the outsider was sent to %d %.0f %.0f, want the town's gate", r, x, y)
		}
	}
	if in, out := protectionOf(z.hub, z.ariaChar), protectionOf(z.hub, bram.CharacterID); in != protectionInFortress || out != protectionTime {
		t.Errorf("an arrival is protected for %v inside, %v outside", in, out)
	}
	inner, _ := network.PointByID(1)
	outer, _ := network.PointByID(4)
	enterAt := func(p teleport.Point, e world.Entity) uint16 {
		code, done := enterFortress(ctx, p, e)
		done()
		return code
	}
	enter := func(e world.Entity) uint16 { return enterAt(inner, e) }
	if got := enter(bram); got != siege.ErrEntryNoPart {
		t.Errorf("an outsider at the entrance: %#x", got)
	}
	if got := enter(aria); got != 0 {
		t.Errorf("an attacker at the entrance: %#x", got)
	}
	if fortressOfPoint(outer) != 0 || enterAt(outer, bram) != 0 {
		t.Error("the way out is asked for")
	}
	f := fortressStanding.Load()
	f.battles[1].Holder = g.ID
	at, ok = fortressReturn(ctx, aria)
	if r, x, y := regionOf(at); !ok || r != 25000 || x != 700 || y != 800 {
		t.Errorf("a defender comes back at %d %.0f %.0f %v, want the Gate of Resurrection", r, x, y, ok)
	}

	// A capture by another guild puts the attackers out and keeps them out.
	f.battles[1].Holder = g.ID + 1000
	f.clearAfterCapture(1)
	if got := enter(aria); got != siege.ErrEntryClosed {
		t.Errorf("an attacker after the capture: %#x", got)
	}
	if entry, seal := f.warWaits(1, time.Now()); entry <= 299*time.Second || seal != 0 {
		t.Errorf("the waits %v %v", entry, seal)
	}
	if f.warPart(g.ID) != 1 || f.warPart(0) != 0 {
		t.Error("who has a part in it")
	}
	f.clearGround(ctx, RegenDeps{}, time.Now())
	if e, _ := z.hub.EntityByCharacterID(z.ariaChar); true {
		if r, x, _ := regionLocalOf(e.Zone, e.Pos); r != 25001 || x != 500 {
			t.Errorf("after the capture the attacker is at %d %.0f", r, x)
		}
	}
	if len(f.clearances) != 0 {
		t.Error("cleared twice")
	}
	f.clearAfterWar(map[int64]int64{1: g.ID}, time.Now())
	f.clearGround(ctx, RegenDeps{}, time.Now())
	if len(f.clearances) != 1 || !f.clearances[0].stays(g.ID) || f.clearances[0].stays(0) || f.clearances[0].stays(g.ID+1) {
		t.Error("the war's end leaves the ground to the owner's guild, after a while")
	}
}
