package rowcache

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestARowIsKeptUntilItChanges(t *testing.T) {
	ctx := context.Background()
	c := New(func(v int) int { return v })
	now := time.Unix(1000, 0)
	c.now = func() time.Time { return now }
	read := func(answer int) int { // a store's read, the database answering answer
		v, ticket, ok := c.Get(ctx, 7)
		if ok {
			return v
		}
		c.Put(ticket, answer)
		return answer
	}
	if read(1) != 1 || read(2) != 1 {
		t.Fatal("the row was not kept")
	}
	c.Writing(ctx, 7)()
	if read(3) != 3 || read(4) != 3 {
		t.Fatal("a write did not drop the row, or the next read was not kept")
	}
	c.Forget(7)
	if read(5) != 5 {
		t.Fatal("Forget did not drop the row")
	}
	now = now.Add(Age)
	if read(6) != 6 {
		t.Fatal("a row older than Age was used")
	}
	var none *Cache[int]
	if _, ticket, ok := none.Get(ctx, 7); ok || ticket != nil {
		t.Fatal("the nil cache answered")
	}
	none.Put(nil, 1)
	none.Writing(ctx, 7)()
	none.Forget(7)
}

// A read that began before a write, or runs beside one, may have seen the old
// row: it is never kept.
func TestAReadBesideAWriteIsNotKept(t *testing.T) {
	ctx := context.Background()
	c := New(func(v int) int { return v })
	kept := func() bool { _, _, ok := c.Get(ctx, 7); return ok }

	_, before, _ := c.Get(ctx, 7)
	done := c.Writing(ctx, 7)
	c.Put(before, 1)
	if kept() {
		t.Fatal("a read from before the write was kept during it")
	}
	if _, during, _ := c.Get(ctx, 7); during != nil {
		t.Fatal("a read during the write may be kept")
	}
	done()
	c.Put(before, 1)
	if kept() {
		t.Fatal("a read from before the write was kept after it")
	}
	first, second := c.Writing(ctx, 7), c.Writing(ctx, 7)
	first()
	if _, during, _ := c.Get(ctx, 7); during != nil {
		t.Fatal("one of two writes ended and a read may be kept")
	}
	second()
	_, after, _ := c.Get(ctx, 7)
	c.Put(after, 2)
	if !kept() {
		t.Fatal("nothing is kept after the writes")
	}
}

func TestSweepRemovesWhatNobodyReads(t *testing.T) {
	ctx := context.Background()
	c := New(func(v int) int { return v })
	now := time.Unix(1000, 0) // every id here is of one part, as a sweep is
	c.now = func() time.Time { return now }
	for id := int64(0); id < 50*parts; id += parts {
		_, ticket, _ := c.Get(ctx, id)
		c.Put(ticket, 1)
	}
	done := c.Writing(ctx, 3*parts)
	_, late, _ := c.Get(ctx, 60*parts)
	now = now.Add(2 * Age)
	c.Get(ctx, 100*parts)
	if len(c.part(0).rows) != 2 {
		t.Fatalf("%d rows left, want the one being written and the new one", len(c.part(0).rows))
	}
	done()
	c.Put(late, 1) // its row is gone: not kept
	if _, _, ok := c.Get(ctx, 60*parts); ok {
		t.Fatal("a read whose row was swept was kept")
	}
}

// Every store method that writes a kept table says so first, and nothing
// outside the stores writes one while the server runs.
func TestEveryWriterAnnouncesItself(t *testing.T) {
	tables := []struct{ pkg, table, cache string }{
		{"character", "characters", "s.rows"},
		{"equipment", "equipment_slots", "s.rows"},
		{"skill", "character_skills", "s.kept.known"},
		{"skill", "character_mastery_levels", "s.kept.masteries"},
		{"skill", "character_skill_points", "s.kept.points"},
	}
	// Not one known character's row: PurgeDeleted forgets the rows it took,
	// the others make a new one.
	other := map[string]bool{"PurgeDeleted": true, "Create": true, "CreateCharacter": true, "TruncateForTest": true}
	// Written behind: the store answers these columns from memory, never
	// from the kept row alone (round 1258; liveHP.over, pendingUses.of).
	behind := map[string]bool{
		filepath.Join("..", "character", "livehp.go") + " write": true,
		filepath.Join("..", "skill", "uses.go") + " flush":       true,
	}
	fn := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?(\w+)`)
	for _, tab := range tables {
		pkg, table := tab.pkg, tab.table
		write := regexp.MustCompile(`(UPDATE|INSERT INTO|DELETE FROM|TRUNCATE TABLE)\s+` + table + `\b`)
		found := 0
		err := filepath.WalkDir("..", func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			src := string(b)
			heads := fn.FindAllStringSubmatchIndex(src, -1)
			for i, h := range heads {
				end := len(src)
				if i+1 < len(heads) {
					end = heads[i+1][0]
				}
				name, body := src[h[2]:h[3]], src[h[0]:end]
				if !write.MatchString(body) || other[name] || behind[path+" "+name] {
					continue
				}
				if filepath.Dir(path) != filepath.Join("..", pkg) {
					if filepath.Base(path) != "migrate.go" { // at boot, before any read
						t.Errorf("%s: %s writes %s outside its store", path, name, table)
					}
					continue
				}
				found++
				if !strings.Contains(body, tab.cache+".Writing(ctx, characterID)()") && !strings.Contains(body, tab.cache+".Amend(ctx, characterID)") {
					t.Errorf("%s: %s writes %s without %s.Writing or Amend", path, name, table, tab.cache)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if found < 3 {
			t.Errorf("%s: only %d writers found, the test looks in the wrong place", table, found)
		}
	}
}
