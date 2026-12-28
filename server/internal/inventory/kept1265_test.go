package inventory

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1265: whatever is done to a bag, in a transaction or not, undone or
// not, the kept list is the database's.
func TestKeptListsNeverGoStale(t *testing.T) {
	limits := stubMaxStacks{100: 50, 101: 1}
	s := openTestSQLStore(t, limits)
	plain, err := NewSQLStoreOwned(s.db, limits, s.table, s.owner) // the same table, nothing kept
	if err != nil {
		t.Fatal(err)
	}
	plain.durabilities = s.durabilities
	s.CacheRows()
	ctx := context.Background()
	rng := rand.New(rand.NewSource(1265))
	undone := errors.New("undone")
	act := func(ctx context.Context, owner int64) {
		a, b := rng.Intn(12), rng.Intn(12)
		inst := Instance{Durability: rng.Intn(90) + 1, MagParams: []uint64{uint64(rng.Intn(9) + 1)}}
		switch rng.Intn(9) { // most may fail, which is part of it
		case 0:
			_ = s.AddItem(ctx, owner, 100, rng.Intn(70)+1)
		case 1:
			_ = s.AddItemInstance(ctx, owner, 101, 1, inst)
		case 2:
			_ = s.RemoveItem(ctx, owner, a, 1)
		case 3:
			_ = s.MoveItem(ctx, owner, a, b)
		case 4:
			_, _, _ = s.TakeItem(ctx, owner, a, 1, 0)
		case 5:
			_ = s.SplitItem(ctx, owner, a, b, 1)
		case 6:
			_ = s.PlaceItemInstance(ctx, owner, a, 101, 1, inst)
		case 7:
			_ = s.SetInstance(ctx, owner, a, inst)
		case 8:
			_ = s.SetDurability(ctx, owner, a, rng.Intn(90)+1)
		}
	}
	same := func(ctx context.Context, step int, owner int64) {
		t.Helper()
		want, err := plain.List(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.List(ctx, owner)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("step %d: kept %+v (%v), the database has %+v", step, got, err, want)
		}
		for i := range got { // a caller's own copy
			got[i].Quantity = -1
			if len(got[i].MagParams) > 0 {
				got[i].MagParams[0] = 0
			}
		}
	}
	for step := range 400 {
		owner := int64(rng.Intn(3) + 1)
		if rng.Intn(3) == 0 {
			fail := rng.Intn(2) == 0
			err := txn.For(s).Run(ctx, func(ctx context.Context) error {
				act(ctx, owner)
				same(ctx, step, owner)
				if fail {
					return undone
				}
				return nil
			})
			if fail && !errors.Is(err, undone) {
				t.Fatal(err)
			}
		} else {
			act(ctx, owner)
		}
		same(ctx, step, owner)
	}
}

func TestEverySlotWriterAnnouncesItself(t *testing.T) {
	write := regexp.MustCompile(`(UPDATE|INSERT INTO|DELETE FROM)\s+%s`)
	fn := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?(\w+)`)
	inner := map[string]bool{"insertRow": true, "takeLocked": true} // their callers say so
	calls := regexp.MustCompile(`s\.(insertRow|takeLocked)\(`)
	files, _ := filepath.Glob("*.go")
	found := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		heads := fn.FindAllStringSubmatchIndex(src, -1)
		for i, h := range heads {
			end := len(src)
			if i+1 < len(heads) {
				end = heads[i+1][0]
			}
			name, body := src[h[2]:h[3]], src[h[0]:end]
			if inner[name] || !write.MatchString(body) && !calls.MatchString(body) {
				continue
			}
			found++
			if !strings.Contains(body, "defer s.kept.Writing(ctx, ") {
				t.Errorf("%s: %s writes slots without s.kept.Writing", f, name)
			}
		}
	}
	if found < 9 {
		t.Errorf("only %d writers found, the test looks in the wrong place", found)
	}
	outside := regexp.MustCompile(`(UPDATE|INSERT INTO|DELETE FROM)\s+(avatar_)?inventory_slots\b`)
	_ = filepath.WalkDir("..", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		if b, _ := os.ReadFile(path); outside.Match(b) {
			t.Errorf("%s writes the slots outside their store", path)
		}
		return nil
	})
}
