package session

import (
	"context"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Every contender has already selected the same living object. Only one
// can own the lethal transition and the resulting credit.
func concurrentCOSBlows(t *testing.T, o *cosObj, killer int64) int64 {
	t.Helper()
	type result struct {
		hp, maxHP int
		killer    int64
		died, ok  bool
	}
	start := make(chan struct{})
	results := make(chan result, 32)
	for i := range cap(results) {
		id := killer
		if killer != 0 {
			id += int64(i)
		}
		go func() {
			<-start
			hp, maxHP, died, ok := cosTakeDamageBy(o, 10, id)
			results <- result{hp, maxHP, id, died, ok}
		}()
	}
	close(start)
	seen := map[int]bool{}
	var winner int64
	for range cap(results) {
		r := <-results
		if !r.ok {
			if r.died {
				t.Error("rejected hit owns a death")
			}
			continue
		}
		if seen[r.hp] || r.maxHP != 111 || r.died != (r.hp == 0) {
			t.Errorf("unexpected settlement %+v", r)
		}
		seen[r.hp] = true
		if r.died {
			winner = r.killer
		}
	}
	if len(seen) != 12 || !seen[0] || !seen[1] || !seen[101] {
		t.Fatalf("settled HP values %v", seen)
	}
	return winner
}

func damageFixture(t *testing.T, kind int) (*cosObj, *cos.MemStore) {
	t.Helper()
	ctx := context.Background()
	store := cos.NewMemStore()
	prev := cosWorld.deps.Swap(&cosDeps{store: store, hub: world.NewHub()})
	t.Cleanup(func() { cosWorld.deps.Store(prev) })
	o := combatPet997(t, world.Entity{CharacterID: 1007001, Zone: "test"}, kind)
	o.rec.HP, o.row.MaxHP = 111, 111
	o.rec.Exp, o.rec.Level, o.rec.State = 3000, 1, cos.StateAlive|cos.StateSummoned
	id, err := store.Create(ctx, o.rec)
	if err != nil {
		t.Fatal(err)
	}
	o.rec.ID = id
	return o, store
}

func TestCOSDamagePet(t *testing.T) {
	ctx := context.Background()
	tbl, err := leveldata.ParseCSV(strings.NewReader("level,exp,mastery_sp,exp_unit\n1,100000,1,10\n"))
	if err != nil {
		t.Fatal(err)
	}
	old := levelTable
	SetLevelTable(tbl)
	t.Cleanup(func() { SetLevelTable(old) })
	for _, tc := range []struct {
		name         string
		killer, left int64
	}{
		{"player", 1007002, 2800},
		{"monster", 0, 2000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, store := damageFixture(t, cos.KindGrowth)
			o.moving, o.target, o.pick = true, 123, 321
			if hp, _, died, ok := cosTakeDamageBy(o, 0, 0); !ok || died || hp != 111 {
				t.Fatalf("block: %d, %t, %t", hp, died, ok)
			}
			concurrentCOSBlows(t, o, tc.killer)
			// Neither a delayed reward nor a scroll selected before death
			// can fill the pet's HP or spend the owner's item.
			cosGainExp(ctx, o, 100000, 1, 10)
			refused := false
			u := serviceUse{fail: func(string) error { refused = true; return nil }}
			if err := u.raisePetLevel(ctx, o, 10); err != nil || !refused {
				t.Fatal("accepted stale level scroll")
			}
			rec, err := store.Get(ctx, o.rec.ID)
			if err != nil || rec.Exp != tc.left || rec.HP != 0 || rec.State != 0 || rec != o.rec || !o.dead || o.moving || o.target != 0 || o.pick != 0 {
				t.Fatalf("pet after overlapping hits: %+v, %v", rec, err)
			}
			// A revived item can outlive its old corpse in the world.
			rec.HP, rec.State = 111, cos.StateAlive
			if err = store.Save(ctx, rec); err != nil {
				t.Fatal(err)
			}
			releaseCOS(ctx, o, releaseLeave)
			if got, err := store.Get(ctx, rec.ID); err != nil || got != rec {
				t.Fatalf("corpse overwrote revival: %+v %v", got, err)
			}
		})
	}
}

func TestCOSDamageTransport(t *testing.T) {
	ctx := context.Background()
	o, store := damageFixture(t, cos.KindTransport)
	ground := grounditem.NewHub()
	prev := periodicDeps.Swap(&combatDeps{ground: ground})
	t.Cleanup(func() { periodicDeps.Store(prev) })
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{{ID: 77, CodeName: "ITEM_TEST", MaxStack: 10}}); err != nil {
		t.Fatal(err)
	}
	bags := inventory.NewMemStore(items)
	if err := bags.AddItem(ctx, o.rec.ID, 77, 4); err != nil {
		t.Fatal(err)
	}
	d := cosWorld.depsNow()
	d.bags, d.items = bags, items
	cosWorld.deps.Store(&d)
	killer := concurrentCOSBlows(t, o, 1007002)
	drops := ground.InZone(o.zone)
	if killer == 0 || len(drops) != 1 || drops[0].OwnerID != killer || drops[0].Quantity != 4 {
		t.Fatalf("killer %d, cart drops %+v", killer, drops)
	}
	if _, err := store.Get(ctx, o.rec.ID); err != cos.ErrNotFound || cosWorld.get(o.uid) != nil {
		t.Fatal("transport still present")
	}
}

func TestCOSDamageAfterDismissal(t *testing.T) {
	o, _ := damageFixture(t, cos.KindGrowth)
	cosWorld.remove(o)
	if _, _, died, ok := cosTakeDamageBy(o, 999, 0); died || ok || o.rec.HP != 111 {
		t.Fatal("late strike reached dismissed pet")
	}
}
