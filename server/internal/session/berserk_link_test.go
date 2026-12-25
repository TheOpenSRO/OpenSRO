package session

import (
	"math"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestCombinedBerserk(t *testing.T) {
	f, z := berserkFixture(t, time.Hour)
	defer noteTitle(f.aria, 0, "")
	defer noteTitle(f.bram, 0, "")
	f.goBerserk(t)
	if boosted(z, f.aria, 100) != 200 || motionSpeed(f.aria) != 2*PlayerRunSpeed || applyPlayerTaken(f.aria, false, 100) != 100 {
		t.Fatal("red stats")
	}
	buffBooks.SetGMSpeedFactor(f.aria, 1.5)
	if motionSpeed(f.aria) != 3*PlayerRunSpeed || footWalkSpeed(f.aria) != 2*PlayerWalkSpeed {
		t.Error("Berserk should scale the current speed without leaking a run bonus into walk")
	}
	buffBooks.SetGMSpeedFactor(f.aria, 1)
	for level, want := range map[uint8]int{1: 90, 2: 85, 3: 80, 4: 75, 5: 70, 6: 65, 7: 85, 255: 85} {
		noteTitle(f.aria, level, "")
		for _, magic := range []bool{false, true} {
			if got := applyPlayerTaken(f.aria, magic, 100); got != want {
				t.Fatalf("level %d magical %t got %d, want %d", level, magic, got, want)
			}
		}
	}
	noteTitle(f.aria, 1, "")
	noteTitle(f.bram, 2, "")
	a, _ := f.hub.EntityByCharacterID(f.aria)
	b, _ := f.hub.EntityByCharacterID(f.bram)
	parties := party.NewHub()
	p, err := parties.Form(party.Member{CharacterID: f.aria, Name: "Aria", Level: 110}, party.Member{CharacterID: f.bram, Name: "Bram", Level: 110}, party.FlagExpShare|party.FlagItemShare)
	if err != nil {
		t.Fatal(err)
	}
	move := func(y float64) {
		pos := a.Pos
		pos.Y += y
		if _, ok := f.hub.Relocate(b.Session, pos, world.MoveKind(0), 0); !ok {
			t.Fatal("move")
		}
		updateBerserkLinks(f.hub, parties, z, time.Now())
	}
	move(0)
	if z.Linked(f.aria) {
		t.Fatal("partner is not active")
	}
	z.SetCharges(f.bram, 5)
	if !z.Activate(f.bram) {
		t.Fatal("activate")
	}
	deadline := z.ActiveUntil(f.aria)
	for _, flags := range []party.Flags{0, party.FlagExpShare, party.FlagItemShare} {
		single := *p
		single.Flags = flags
		if linkPartner(f.hub, &single, z, f.aria) {
			t.Fatalf("party flags %d linked", flags)
		}
	}
	noteTitle(f.bram, 0, "")
	move(0)
	if z.Linked(f.aria) || z.Linked(f.bram) {
		t.Fatal("red partner linked")
	}
	noteTitle(f.bram, 2, "")
	move(200)
	if !z.Linked(f.aria) || !z.Linked(f.bram) || boosted(z, f.aria, 100) != 230 || boosted(z, f.bram, 100) != 230 || applyPlayerTaken(f.aria, true, 100) != 90 {
		t.Fatal("link bonus or absorption")
	}
	for i := 0; i < 2; i++ {
		sc, ok := DecodeStateChange(f.read(t, f.connA, f.rA).Data)
		if !ok || sc.Value != 1 || sc.Extra != 1 {
			t.Fatalf("link packet %+v", sc)
		}
	}
	move(201)
	if z.Linked(f.aria) || z.Linked(f.bram) || boosted(z, f.bram, 100) != 200 {
		t.Fatal("out of range")
	}
	move(10)
	if !z.Linked(f.aria) {
		t.Fatal("relink")
	}
	z.End(f.bram)
	move(10)
	if z.Linked(f.aria) || z.ActiveUntil(f.aria) != deadline || z.Charges(f.aria) != 0 {
		t.Fatal("link changed original deadlines or orbs")
	}
}

// boosted is a whole damage times the berserk factor.
func boosted(t *berserk.Tracker, characterID int64, damage int) int {
	return int(math.Round(float64(damage) * t.DamageFactor(characterID)))
}
