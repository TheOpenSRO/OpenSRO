package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// A running war is stored as it goes, and one that ended while the server was
// down gives the fortress to who held it.
func TestFortressKeep1071(t *testing.T) {
	ctx := context.Background()
	store := siege.NewMemStore(siege.Fortress{ID: 1, GuildID: 5, TempGuildID: 6}, siege.Fortress{ID: 2, GuildID: 7})
	fortressRT.Store(&fortressRuntime{store: store})
	t.Cleanup(func() { fortressRT.Store(nil) })
	heart := &fortressStruct{fortress: 1, uid: 1, Struct: siege.Struct{ID: 10, Kind: siege.Heart, HP: 100, MaxHP: 100}}
	b := siege.NewBattle(siege.Fortress{ID: 1, GuildID: 5}, []*siege.Struct{&heart.Struct}, []siege.Request{{Fortress: 1, GuildID: 8}}, nil, nil)
	f := &fortressField{structs: []*fortressStruct{heart}, battles: map[int64]*siege.Battle{1: b}}
	now := time.Now()
	f.keepWar(ctx, now)
	if got, _ := store.SavedStructs(ctx); len(got) != 0 {
		t.Errorf("an untouched structure is stored: %v", got)
	}
	heart.HP = 60
	b.Resume(nil, []siege.Damage{{Fortress: 1, Guild: 8, Sum: 40}})
	f.keepWar(ctx, now.Add(time.Second))
	if got, _ := store.SavedStructs(ctx); len(got) != 0 {
		t.Error("stored before its time")
	}
	f.keepWar(ctx, now.Add(fortressKeepEvery))
	if got, _ := store.SavedStructs(ctx); len(got) != 1 || got[0].HP != 60 {
		t.Errorf("structures %v", got)
	}
	if _, got, _ := store.Battles(ctx); len(got) != 1 || got[0] != (siege.Damage{Fortress: 1, Guild: 8, Sum: 40}) {
		t.Errorf("heart %v", got)
	}

	settleMissedWar(ctx)
	if fort, _ := store.Get(ctx, 1); fort.GuildID != 6 || fort.TempGuildID != 0 {
		t.Errorf("after the missed end: %+v", fort)
	}
	if fort, _ := store.Get(ctx, 2); fort.GuildID != 7 {
		t.Errorf("one nobody took: %+v", fort)
	}
	if _, got, _ := store.Battles(ctx); len(got) != 0 {
		t.Errorf("the war is not forgotten: %v", got)
	}
}
