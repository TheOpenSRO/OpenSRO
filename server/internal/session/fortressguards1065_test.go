package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

func TestPostedGuards1065(t *testing.T) {
	ctx := context.Background()
	z := startItemField(t, rankSkills{})
	store := siege.NewMemStore(siege.Fortress{ID: 1, GuildID: z.theirs.ID})
	fortressRT.Store(&fortressRuntime{chars: z.chars, hub: z.hub, store: store})
	SetFortressGuards(func(code string) *combat.MinionSpec {
		return &combat.MinionSpec{Species: combat.Species{Name: "Guard", CodeName: code}, MaxHP: 1000}
	}, func(string) *combat.MinionSpec { return nil })
	item := refdata.Item{TypeID3: 3, TypeID4: 7, Desc1: "GUARD_01_001", Param5: 5}
	z.want(t, "a guard in the war", z.use(z.bram, z.theirs, item, z.point(z.bram)), siege.ErrUseOnlyPeace)
	fortressAt(t, "18:00")
	z.want(t, "another guild's guard", z.use(z.aria, z.ours, item, z.point(z.aria)), siege.ErrUseNotHolder)
	z.want(t, "a guard", z.use(z.bram, z.theirs, item, z.point(z.bram)), 0)
	only := func() (int64, combat.Monster) {
		t.Helper()
		if len(z.f.guards) != 1 {
			t.Fatalf("%d guards", len(z.f.guards))
		}
		for id := range z.f.guards {
			m, ok := z.monsters.Get(id)
			if !ok {
				t.Fatal("no monster")
			}
			return id, m
		}
		return 0, combat.Monster{}
	}
	id, _ := only()

	// Peace: enemies of murderers and assaulters alone.
	aria, bram := z.aria.CharacterID, z.bram.CharacterID
	if guardStrikeCode(aria, id) != siege.ErrOnlyDuringWar || guardMinds(id, aria) {
		t.Error("a peaceful outsider is its enemy")
	}
	setState := func(c int64, s byte) {
		pks.mu.Lock()
		defer pks.mu.Unlock()
		pks.m[c] = &pkRec{state: s}
	}
	t.Cleanup(func() {
		pks.mu.Lock()
		defer pks.mu.Unlock()
		delete(pks.m, aria)
		delete(pks.m, bram)
	})
	setState(aria, pvp.StateMurderer)
	setState(bram, pvp.StateMurderer)
	if guardStrikeCode(aria, id) != 0 || !guardMinds(id, aria) {
		t.Error("a murderer is no enemy")
	}
	if guardStrikeCode(bram, id) != siege.ErrCannotAttackGuild || guardMinds(id, bram) {
		t.Error("its own guild's murderer is its enemy")
	}

	// It stays, is kept with its health, and stands again after a restart.
	z.f.tend(ctx, time.Now().Add(100*time.Hour))
	id, _ = only()
	z.monsters.ApplyDamageFrom(id, aria, 400)
	z.f.keepGuards(ctx)
	if rows, _ := store.Guards(ctx); len(rows) != 1 || rows[0].HP != 600 || rows[0].Code != "GUARD_01_001" {
		t.Fatalf("kept %+v", rows)
	}
	z.monsters.Remove(id)
	clear(z.f.guards)
	loadFortressGuards(ctx)
	again, m := only()
	if m.HP != 600 || m.MaxHP != 1000 || z.f.guards[again].name != "Two" {
		t.Errorf("after a restart: %d of %d, %q", m.HP, m.MaxHP, z.f.guards[again].name)
	}

	// At most 30 a fortress.
	for i := 1; i < 30; i++ {
		z.want(t, "one more", z.use(z.bram, z.theirs, item, z.point(z.bram)), 0)
	}
	z.want(t, "the 31st", z.use(z.bram, z.theirs, item, z.point(z.bram)), siege.ErrUseTooMany)
	z.monsters.Remove(again)
	z.f.tend(ctx, time.Now())
	if rows, _ := store.Guards(ctx); len(rows) != 29 {
		t.Errorf("a killed guard's row: %d left", len(rows))
	}
	z.f.clearItems(1)
	if rows, _ := store.Guards(ctx); len(rows) != 0 || len(z.f.guards) != 0 {
		t.Errorf("after the capture: %d rows, %d guards", len(rows), len(z.f.guards))
	}
}
