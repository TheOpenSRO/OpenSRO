package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// Round 1161: whoever stands on the ground gets the structures at once, then
// with everybody each 30 seconds; off the ground, nobody does.
func TestFortressMap1161(t *testing.T) {
	z := startItemField(t, rankSkills{})
	n, at := &fortressMapNews{}, time.Unix(1_000_000, 0)
	due := func(after time.Duration) int { return len(z.f.mapReaders(n, at.Add(after))[1]) }
	if got := due(0); got != 2 {
		t.Fatalf("on arrival %d are told, want both", got)
	}
	if got := due(time.Second); got != 0 {
		t.Errorf("a second later %d are told again", got)
	}
	delete(n.has, z.aria.Session.ID())
	if got := due(2 * time.Second); got != 1 {
		t.Errorf("one newcomer: %d are told", got)
	}
	if got := due(29 * time.Second); got != 0 {
		t.Errorf("after 29 s %d are told", got)
	}
	if got := due(30 * time.Second); got != 2 {
		t.Errorf("after 30 s %d are told, want both", got)
	}
	z.f.worlds = nil
	if got := due(90 * time.Second); got != 0 || len(n.has) != 0 {
		t.Errorf("off the ground: %d told, %d kept", got, len(n.has))
	}

	camp := z.f.structs[1]
	camp.HP, camp.MaxHP, camp.guildName = 9, 9, "One"
	rows := z.f.rows(1)
	if len(rows) != 3 || rows[0] != (siege.StructRow{ID: 1, Object: 51, HP: 40}) || rows[1].Guild != "One" {
		t.Errorf("rows %+v", rows)
	}
	if rows[2].HP != 0 {
		t.Errorf("a barricade nobody built has health %d", rows[2].HP)
	}
}
