package skill

import (
	"context"
	"testing"
	"time"
)

// Round 1258: a last use counts at once, outlives a forgotten row before and
// after its flush, and is in the database after it.
func TestLastUsesAreWrittenBehind(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	plain := &SQLStore{db: s.db}
	ctx := context.Background()
	const me = 12580001
	for _, id := range []int64{11, 12} {
		if err := s.Learn(ctx, me, id); err != nil {
			t.Fatal(err)
		}
	}
	at := time.UnixMicro(1766912345678901)
	check := func(where string, st *SQLStore, id int64, want time.Time) {
		t.Helper()
		got, ever, err := st.LastUsed(ctx, me, id)
		if err != nil || ever != !want.IsZero() || (ever && !got.Equal(want)) {
			t.Fatalf("%s: skill %d last used %v %v %v, want %v", where, id, got, ever, err, want)
		}
	}
	if err := s.RecordUse(ctx, me, 11, at); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordUse(ctx, me, 99, at); err != ErrNotKnown {
		t.Fatalf("a skill not known: %v", err)
	}
	check("at once", s, 11, at)
	check("not written yet", plain, 11, time.Time{})
	s.ForgetRow(me)
	check("the row read again", s, 11, at)
	check("the row read again", s, 12, time.Time{})
	if err := s.FlushUses(ctx); err != nil {
		t.Fatal(err)
	}
	check("written", plain, 11, at)
	if len(s.kept.uses.m) != 0 {
		t.Fatalf("%d characters still owed after the flush", len(s.kept.uses.m))
	}
	s.ForgetRow(me)
	check("after the flush", s, 11, at)
	later := at.Add(time.Second)
	if err := s.RecordUse(ctx, me, 11, later); err != nil {
		t.Fatal(err)
	}
	check("the next use", s, 11, later)
}
