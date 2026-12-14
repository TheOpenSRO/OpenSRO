package skilljob

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/testdb"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func testDSN() string {
	if v := os.Getenv("OPENSRO_TEST_POSTGRES_DSN"); v != "" {
		return v
	}
	return "postgres://postgres:postgres@localhost:5432/opensro_test?sslmode=disable"
}

// Round 893: a table made before the pause gains left_ms (its rows run, 0),
// a paused job round-trips with its time left, and the clock never drops a
// paused job.
func TestSQLStorePause893(t *testing.T) {
	release := testdb.Lock(testDSN())
	defer release()
	db, err := sql.Open("pgx", testDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS skill_jobs`); err != nil {
		t.Skipf("no test database: %v", err)
	}
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `CREATE TABLE skill_jobs (
		character_id BIGINT NOT NULL, skill_id BIGINT NOT NULL, item_id BIGINT NOT NULL DEFAULT 0,
		until TIMESTAMPTZ NOT NULL, PRIMARY KEY (character_id, skill_id))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO skill_jobs VALUES (1, 10, 7, $1)`, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	s, err := NewSQLStore(db)
	if err != nil {
		t.Fatalf("NewSQLStore on the old table: %v", err)
	}
	if _, err := NewSQLStore(db); err != nil {
		t.Fatalf("a second open: %v", err)
	}
	js, err := s.List(ctx, 1)
	if err != nil || len(js) != 1 || js[0].Paused() || !js[0].Until.Equal(now.Add(time.Hour)) {
		t.Fatalf("the old row: %+v %v", js, err)
	}
	p, _ := js[0].Pause(now.Add(30 * time.Minute))
	if err := s.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEnded(ctx, 1, now.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	js, _ = s.List(ctx, 1)
	if len(js) != 1 || js[0].Left != 30*time.Minute || js[0].ItemID != 7 {
		t.Fatalf("the paused row: %+v", js)
	}
	back := now.Add(48 * time.Hour)
	if err := s.Put(ctx, js[0].Resume(back)); err != nil {
		t.Fatal(err)
	}
	js, _ = s.List(ctx, 1)
	if len(js) != 1 || js[0].Paused() || !js[0].Until.Equal(back.Add(30*time.Minute)) {
		t.Fatalf("the resumed row: %+v", js)
	}
	if err := s.DeleteEnded(ctx, 1, back.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if js, _ := s.List(ctx, 1); len(js) != 0 {
		t.Errorf("the ended row stayed: %+v", js)
	}
	_ = s.TruncateForTest(ctx)
}
