package skill

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func testDSN() string {
	if v := os.Getenv("OPENSRO_TEST_POSTGRES_DSN"); v != "" {
		return v
	}
	return "postgres://postgres:postgres@localhost:5432/opensro_test?sslmode=disable"
}

func openTestSQLStore(t *testing.T) *SQLStore {
	t.Helper()
	s, err := OpenSQLStore(testDSN())
	if err != nil {
		t.Fatalf("OpenSQLStore: %v (is postgres running?)", err)
	}
	if err := s.TruncateForTest(context.Background()); err != nil {
		t.Fatalf("truncating character_skills: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestLearnAndKnows(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()

	known, err := store.Knows(ctx, 1, 1)
	if err != nil {
		t.Fatalf("Knows: %v", err)
	}
	if known {
		t.Fatal("should not know an unlearned skill")
	}

	if err := store.Learn(ctx, 1, 1); err != nil {
		t.Fatalf("Learn: %v", err)
	}

	known, err = store.Knows(ctx, 1, 1)
	if err != nil {
		t.Fatalf("Knows: %v", err)
	}
	if !known {
		t.Fatal("should know the skill after learning it")
	}
}

func TestLearnAlreadyKnown(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	store.Learn(ctx, 1, 1)

	err := store.Learn(ctx, 1, 1)
	if !errors.Is(err, ErrAlreadyKnown) {
		t.Fatalf("got %v, want ErrAlreadyKnown", err)
	}
}

func TestKnownSkillsIsolatedPerCharacter(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	store.Learn(ctx, 1, 1)
	store.Learn(ctx, 1, 2)
	store.Learn(ctx, 2, 1)

	list1, err := store.KnownSkills(ctx, 1)
	if err != nil {
		t.Fatalf("KnownSkills: %v", err)
	}
	if len(list1) != 2 {
		t.Fatalf("character 1: got %v, want 2 skills", list1)
	}

	list2, err := store.KnownSkills(ctx, 2)
	if err != nil {
		t.Fatalf("KnownSkills: %v", err)
	}
	if len(list2) != 1 {
		t.Fatalf("character 2: got %v, want 1 skill", list2)
	}
}

func TestLastUsedBeforeAnyUse(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	store.Learn(ctx, 1, 1)

	_, used, err := store.LastUsed(ctx, 1, 1)
	if err != nil {
		t.Fatalf("LastUsed: %v", err)
	}
	if used {
		t.Fatal("should report not-yet-used for a freshly learned skill")
	}
}

func TestLastUsedNotKnown(t *testing.T) {
	store := openTestSQLStore(t)
	_, _, err := store.LastUsed(context.Background(), 1, 999)
	if !errors.Is(err, ErrNotKnown) {
		t.Fatalf("got %v, want ErrNotKnown", err)
	}
}

func TestRecordUseAndLastUsed(t *testing.T) {
	store := openTestSQLStore(t)
	ctx := context.Background()
	store.Learn(ctx, 1, 1)

	now := time.Now().Truncate(time.Second)
	if err := store.RecordUse(ctx, 1, 1, now); err != nil {
		t.Fatalf("RecordUse: %v", err)
	}

	got, used, err := store.LastUsed(ctx, 1, 1)
	if err != nil {
		t.Fatalf("LastUsed: %v", err)
	}
	if !used {
		t.Fatal("should report used after RecordUse")
	}
	if !got.Equal(now) {
		t.Fatalf("got %v, want %v", got, now)
	}
}

func TestRecordUseNotKnown(t *testing.T) {
	store := openTestSQLStore(t)
	err := store.RecordUse(context.Background(), 1, 999, time.Now())
	if !errors.Is(err, ErrNotKnown) {
		t.Fatalf("got %v, want ErrNotKnown", err)
	}
}

var _ Store = (*SQLStore)(nil)

// The SQL store must carry the remainder exactly as the in-memory one does --
// they are the same mechanism, and a deployment that swaps one for the other
// must not change how fast skill points arrive.
func TestSQLAddSkillExpCarriesTheRemainder(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLStore(testDSN())
	if err != nil {
		t.Fatalf("OpenSQLStore: %v (is postgres running?)", err)
	}
	defer s.Close()
	s.TruncateForTest(ctx)

	for i := 0; i < 2; i++ {
		if gained, total, err := s.AddSkillExp(ctx, 1, 150); err != nil {
			t.Fatalf("AddSkillExp: %v", err)
		} else if gained != 0 || total != 0 {
			t.Fatalf("kill %d: gained %d total %d, want 0/0", i+1, gained, total)
		}
	}
	if gained, total, err := s.AddSkillExp(ctx, 1, 150); err != nil {
		t.Fatalf("AddSkillExp: %v", err)
	} else if gained != 1 || total != 1 {
		t.Fatalf("third kill: gained %d total %d, want 1/1", gained, total)
	}
	// The 50 left over must survive in the row, not be rounded away.
	if gained, _, err := s.AddSkillExp(ctx, 1, 350); err != nil {
		t.Fatalf("AddSkillExp: %v", err)
	} else if gained != 1 {
		t.Errorf("the carried remainder was dropped: got %d points, want 1", gained)
	}
	// And SkillPoints agrees with what AddSkillExp reported.
	if pts, err := s.SkillPoints(ctx, 1); err != nil || pts != 2 {
		t.Errorf("SkillPoints = %d,%v; want 2", pts, err)
	}
}

func TestGrantedSkillCooldown(t *testing.T) {
	ctx := context.Background()
	check := func(t *testing.T, s Store) {
		t.Helper()
		for _, id := range []int64{31146, 34163} {
			if _, used, err := s.LastGrantedUse(ctx, 1, id); err != nil || used {
				t.Fatalf("new grant %d: used=%t err=%v", id, used, err)
			}
			for _, when := range []int64{100, 200} {
				now := time.Unix(when, 0)
				if err := s.RecordGrantedUse(ctx, 1, id, now); err != nil {
					t.Fatal(err)
				}
				if got, used, err := s.LastGrantedUse(ctx, 1, id); err != nil || !used || !got.Equal(now) {
					t.Fatalf("timer %d: got %v, %t, %v", id, got, used, err)
				}
			}
			if _, used, err := s.LastGrantedUse(ctx, 2, id); err != nil || used {
				t.Fatalf("other character: used=%t err=%v", used, err)
			}
			if known, err := s.Knows(ctx, 1, id); err != nil || known {
				t.Fatalf("grant learned: %t, %v", known, err)
			}
			if _, used, err := s.LastUsed(ctx, 1, id); used || (err != nil && !errors.Is(err, ErrNotKnown)) {
				t.Fatalf("skill book cooldown: %v", err)
			}
		}
	}
	t.Run("memory", func(t *testing.T) { check(t, NewMemStore()) })
	t.Run("postgres", func(t *testing.T) {
		s := openTestSQLStore(t)
		check(t, s)
		second, err := OpenSQLStore(testDSN())
		if err != nil {
			t.Fatal(err)
		}
		defer second.Close()
		if got, used, err := second.LastGrantedUse(ctx, 1, 31146); err != nil || !used || got.Unix() != 200 {
			t.Fatalf("reopened timer: %v %t %v", got, used, err)
		}
	})
}
