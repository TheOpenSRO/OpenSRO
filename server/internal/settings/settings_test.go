package settings

import (
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/rates"
)

// TestDefaultIsTodaysBehaviour pins every default to what the server did
// before round 904 (the logout countdown to the original's).
func TestDefaultIsTodaysBehaviour(t *testing.T) {
	d := Default()
	if d.Rates != rates.Default() {
		t.Errorf("rates %+v, want the engine's 1x", d.Rates)
	}
	if d.MaxPlayers != 10000 || d.Inspection || d.MaxUsersPerIP != 0 {
		t.Errorf("capacity %d inspection %v per-ip %d", d.MaxPlayers, d.Inspection, d.MaxUsersPerIP)
	}
	if d.GlobalChatMinLevel != 0 || d.ExchangeMinLevel != 0 || d.StallMinLevel != 0 || d.PartyMatchMinLevel != 0 {
		t.Errorf("a level minimum is on by default: %+v", d)
	}
	if d.PartyCreateMinLevel != 5 {
		t.Errorf("party creator level %d, want the engine's 5", d.PartyCreateMinLevel)
	}
	if d.GlobalChatDelay != 0 || d.ExchangeDelay != 0 || d.StallDelay != 0 {
		t.Errorf("a delay is on by default: %+v", d)
	}
	if d.LogoutSeconds != 5 || d.LogoutTradeSeconds != 60 {
		t.Errorf("logout %d / %d, want the original's 5 / 60", d.LogoutSeconds, d.LogoutTradeSeconds)
	}
	if d.MaxPlus != 250 || d.LevelCap != 0 {
		t.Errorf("max plus %d level cap %d, want 250 and the table's", d.MaxPlus, d.LevelCap)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("the defaults do not validate: %v", err)
	}
	Reset()
	if Get() != d {
		t.Fatal("Get after Reset is not the defaults")
	}
}

// TestValidateBounds walks each field's edges: the bound itself is taken, one
// past it is refused, and the error names the field.
func TestValidateBounds(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*Settings)
		ok   bool
	}{
		{"exp at the ceiling", func(s *Settings) { s.Rates.Exp = rates.MaxRatio }, true},
		{"exp past the ceiling", func(s *Settings) { s.Rates.Exp = rates.MaxRatio + 0.01 }, false},
		{"exp below 1x", func(s *Settings) { s.Rates.Exp = 0.5 }, false},
		{"exp NaN", func(s *Settings) { s.Rates.Exp = math.NaN() }, false},
		{"sp 0 follows", func(s *Settings) { s.Rates.SP = 0 }, true},
		{"sp below 1x", func(s *Settings) { s.Rates.SP = 0.5 }, false},
		{"party sp at the ceiling", func(s *Settings) { s.Rates.PartySP = rates.MaxRatio }, true},
		{"gold past the ceiling", func(s *Settings) { s.Rates.Gold = rates.MaxRatio + 1 }, false},
		{"drop at the ceiling", func(s *Settings) { s.Rates.DropItem = 100 }, true},
		{"hwan past its cap", func(s *Settings) { s.Rates.HwanGain = 11 }, false},
		{"capacity 1", func(s *Settings) { s.MaxPlayers = 1 }, true},
		{"capacity 0", func(s *Settings) { s.MaxPlayers = 0 }, false},
		{"capacity u16", func(s *Settings) { s.MaxPlayers = 65535 }, true},
		{"capacity past u16", func(s *Settings) { s.MaxPlayers = 65536 }, false},
		{"per-ip negative", func(s *Settings) { s.MaxUsersPerIP = -1 }, false},
		{"chat level 255", func(s *Settings) { s.GlobalChatMinLevel = 255 }, true},
		{"chat level 256", func(s *Settings) { s.GlobalChatMinLevel = 256 }, false},
		{"exchange level negative", func(s *Settings) { s.ExchangeMinLevel = -1 }, false},
		{"stall level 256", func(s *Settings) { s.StallMinLevel = 256 }, false},
		{"match level 256", func(s *Settings) { s.PartyMatchMinLevel = 256 }, false},
		{"party level 0", func(s *Settings) { s.PartyCreateMinLevel = 0 }, true},
		{"delay a day", func(s *Settings) { s.ExchangeDelay = 24 * time.Hour }, true},
		{"delay past a day", func(s *Settings) { s.StallDelay = 24*time.Hour + time.Second }, false},
		{"delay negative", func(s *Settings) { s.GlobalChatDelay = -time.Second }, false},
		{"logout 0", func(s *Settings) { s.LogoutSeconds = 0 }, true},
		{"logout u8", func(s *Settings) { s.LogoutSeconds = 255 }, true},
		{"logout past u8", func(s *Settings) { s.LogoutSeconds = 256 }, false},
		{"trade logout past u8", func(s *Settings) { s.LogoutTradeSeconds = 256 }, false},
		{"max plus 0", func(s *Settings) { s.MaxPlus = 0 }, true},
		{"max plus past the engine's", func(s *Settings) { s.MaxPlus = 251 }, false},
		{"level cap 110", func(s *Settings) { s.LevelCap = 110 }, true},
		{"level cap negative", func(s *Settings) { s.LevelCap = -1 }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Default()
			tc.set(&s)
			err := s.Validate()
			if (err == nil) != tc.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

// TestSetRefusesAndKeeps: an invalid Set changes nothing; a valid one is what
// Get returns next.
func TestSetRefusesAndKeeps(t *testing.T) {
	t.Cleanup(Reset)
	Reset()
	bad := Default()
	bad.MaxPlus = 999
	bad.LogoutSeconds = -1
	err := Set(bad)
	if err == nil {
		t.Fatal("an invalid Set was taken")
	}
	if !strings.Contains(err.Error(), "max plus") || !strings.Contains(err.Error(), "logout seconds") {
		t.Errorf("the error should name every bad field: %v", err)
	}
	if Get() != Default() {
		t.Fatal("a refused Set changed the live settings")
	}
	good := Default()
	good.ExchangeMinLevel = 20
	good.Rates.Exp = 50
	if err := Set(good); err != nil {
		t.Fatal(err)
	}
	if g := Get(); g.ExchangeMinLevel != 20 || g.Rates.Exp != 50 {
		t.Fatalf("Get after Set: %+v", g)
	}
}

// TestGetIsACopy: a caller changing what Get returned changes nothing live.
func TestGetIsACopy(t *testing.T) {
	t.Cleanup(Reset)
	Reset()
	g := Get()
	g.StallMinLevel = 99
	if Get().StallMinLevel != 0 {
		t.Fatal("Get handed out the live snapshot")
	}
}

// TestUpdateIsAtomic: concurrent Updates each land (the CAS retry), and an
// invalid one is refused without touching the rest.
func TestUpdateIsAtomic(t *testing.T) {
	t.Cleanup(Reset)
	Reset()
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Update(func(s *Settings) { s.StallMinLevel++ }); err != nil {
				t.Error(err)
			}
			_ = Get().ExchangeMinLevel // readers race the writers
		}()
	}
	wg.Wait()
	if got := Get().StallMinLevel; got != 200 {
		t.Fatalf("200 increments left %d: an update was lost", got)
	}
	old := Get()
	if _, err := Update(func(s *Settings) { s.StallMinLevel = 1000; s.ExchangeMinLevel = 3 }); err == nil {
		t.Fatal("an invalid Update was taken")
	}
	if Get() != old {
		t.Fatal("a refused Update changed something")
	}
}
