package skill

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

// Round 1250: a store that keeps its rows answers what one that does not
// answers, after every write there is.
func TestKeptSkillsFollowTheStoresWrites(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	plain := &SQLStore{db: s.db}
	ctx := context.Background()
	const id = 7
	same := func(after string) {
		t.Helper()
		for range 2 { // a read that misses, one that does not
			for _, sk := range []int64{1, 2, 3} {
				a, errA := s.Knows(ctx, id, sk)
				b, errB := plain.Knows(ctx, id, sk)
				if a != b || errA != nil || errB != nil {
					t.Fatalf("after %s: skill %d known %v, the table says %v (%v, %v)", after, sk, a, b, errA, errB)
				}
				ta, ua, errA := s.LastUsed(ctx, id, sk)
				tb, ub, errB := plain.LastUsed(ctx, id, sk)
				if !ta.Equal(tb) || ua != ub || !errors.Is(errA, errB) {
					t.Fatalf("after %s: skill %d used %v %v %v, the table says %v %v %v", after, sk, ta, ua, errA, tb, ub, errB)
				}
			}
			ka, _ := s.KnownSkills(ctx, id)
			kb, _ := plain.KnownSkills(ctx, id)
			ma, _ := s.MasteryLevels(ctx, id)
			mb, _ := plain.MasteryLevels(ctx, id)
			pa, _ := s.SkillPoints(ctx, id)
			pb, _ := plain.SkillPoints(ctx, id)
			if len(ka) != len(kb) || len(ka) > 0 && !reflect.DeepEqual(ka, kb) || !reflect.DeepEqual(ma, mb) || pa != pb {
				t.Fatalf("after %s: %v %v %d, the tables say %v %v %d", after, ka, ma, pa, kb, mb, pb)
			}
		}
	}
	step := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := s.FlushUses(ctx); err != nil { // written behind (round 1258)
			t.Fatal(err)
		}
		same(name)
	}
	same("nothing")
	step("Learn", s.Learn(ctx, id, 1))
	step("Learn", s.Learn(ctx, id, 2))
	step("RecordUse", s.RecordUse(ctx, id, 1, time.Unix(1700000000, 123456789)))
	step("RecordUse", s.RecordUse(ctx, id, 1, time.Unix(1700000009, 999999999)))
	if err := s.RecordUse(ctx, id, 3, time.Now()); !errors.Is(err, ErrNotKnown) {
		t.Fatalf("using an unknown skill: %v", err)
	}
	same("a refused RecordUse")
	step("SeedMasteries", s.SeedMasteries(ctx, id, []int64{257, 258}))
	step("SetMasteryLevel", s.SetMasteryLevel(ctx, id, 257, 4))
	_, err := s.AddSkillPoints(ctx, id, 10)
	step("AddSkillPoints", err)
	_, err = s.AddSkillPointsTx(ctx, id, 5)
	step("AddSkillPointsTx", err)
	_, _, err = s.AddSkillExp(ctx, id, 1000)
	step("AddSkillExp", err)
	_, err = s.RaiseMastery(ctx, id, 257, 3, 100)
	step("RaiseMastery", err)
	step("Forget", s.Forget(ctx, id, 2))
	m, _ := s.MasteryLevels(ctx, id)
	m[257] = 99
	same("a caller's change to its own copy")
	if _, err := s.db.ExecContext(ctx, `DELETE FROM character_skills WHERE character_id = $1`, int64(id)); err != nil {
		t.Fatal(err)
	}
	s.ForgetRow(id)
	same("ForgetRow")
}

// Uses written at once by several casts are all there afterwards.
func TestKeptUsesOfCastsAtOnce(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	ctx := context.Background()
	const skills = 6
	for sk := int64(1); sk <= skills; sk++ {
		if err := s.Learn(ctx, 1, sk); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Unix(1700000000, 0)
	var wg sync.WaitGroup
	for sk := int64(1); sk <= skills; sk++ {
		wg.Go(func() {
			for i := 1; i <= 30; i++ {
				at := base.Add(time.Duration(i) * time.Second)
				if err := s.RecordUse(ctx, 1, sk, at); err != nil {
					t.Error(err)
				}
				if got, _, err := s.LastUsed(ctx, 1, sk); err != nil || !got.Equal(at) {
					t.Errorf("skill %d: last used %v (%v), want %v", sk, got, err, at)
				}
			}
		})
	}
	wg.Wait()
}
