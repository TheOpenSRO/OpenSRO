package siege

import "testing"

func testBattle() (*Battle, *Struct, *Struct) {
	hp := func(k StructKind, level int) int { return 100 * level }
	heart := &Struct{ID: 1, Kind: Heart, Level: 3, Guild: 10, HP: 300, MaxHP: 300}
	gate := &Struct{ID: 2, Kind: Gate, Level: 1, Guild: 10, HP: 100, MaxHP: 100}
	hq := &Struct{ID: 3, Kind: Headquarters, Guild: 20, HP: 50, MaxHP: 50}
	wall := &Struct{ID: 4, Kind: Barricade, Guild: 10, HP: 50, MaxHP: 50}
	b := NewBattle(Fortress{ID: 1, GuildID: 10}, []*Struct{heart, gate, hq, wall},
		[]Request{{Fortress: 1, GuildID: 20}, {Fortress: 1, GuildID: 30}, {Fortress: 3, GuildID: 40}, {Fortress: 1, GuildID: 11, AsUnion: true}},
		hp, func(a, c int64) bool { return a/10 == c/10 })
	return b, heart, gate
}

func TestBattle1058Sides(t *testing.T) {
	b, heart, _ := testBattle()
	for guild, want := range map[int64]Side{0: Outsider, 10: Defender, 11: Defender, 20: Attacker, 21: Attacker, 30: Attacker, 40: Outsider} {
		if got := b.SideOf(guild); got != want {
			t.Errorf("guild %d is %d, want %d", guild, got, want)
		}
	}
	b.Hit(heart, 20, 300, true)
	for guild, want := range map[int64]Side{10: Attacker, 20: Defender, 21: Defender, 30: Attacker} {
		if got := b.SideOf(guild); got != want {
			t.Errorf("after 20 took it, guild %d is %d, want %d", guild, got, want)
		}
	}
}

func TestBattle1058Blows(t *testing.T) {
	b, _, gate := testBattle()
	if r := b.Hit(gate, 11, 50, true); r.Refusal != ErrCannotAttackAlly || gate.HP != 100 {
		t.Errorf("a union's blow: %+v, hp %d", r, gate.HP)
	}
	if r := b.Hit(gate, 20, 50, false); r != (Blow{}) || gate.HP != 100 {
		t.Errorf("a skill's blow: %+v, hp %d", r, gate.HP)
	}
	if r := b.Hit(gate, 20, 60, true); r != (Blow{Damage: 60}) {
		t.Errorf("a plain blow: %+v", r)
	}
	if r := b.Hit(gate, 20, 60, true); r != (Blow{Damage: 40, Broke: true}) || !gate.Broken() || b.Holder != 10 {
		t.Errorf("the last blow: %+v, holder %d", r, b.Holder)
	}
	if r := b.Hit(gate, 20, 60, true); r != (Blow{}) {
		t.Errorf("a blow at a broken gate: %+v", r)
	}
}

// The guild that hurt the heart most takes the fortress, whoever breaks it,
// and it can be lost again before the end.
func TestBattle1058Capture(t *testing.T) {
	b, heart, gate := testBattle()
	b.Hit(gate, 20, 100, true)
	b.Hit(heart, 30, 160, true)
	r := b.Hit(heart, 20, 500, true)
	if !r.Broke || r.Damage != 140 || r.Taken != 30 || b.Holder != 30 || b.Owner != 10 {
		t.Fatalf("%+v, holder %d, owner %d", r, b.Holder, b.Owner)
	}
	if len(b.Structs) != 3 {
		t.Errorf("%d structures, want the barricade gone", len(b.Structs))
	}
	if *heart != (Struct{ID: 1, Kind: Heart, Level: 2, Guild: 30, HP: 200, MaxHP: 200}) || *gate != (Struct{ID: 2, Kind: Gate, Level: 1, Guild: 30, HP: 100, MaxHP: 100}) {
		t.Errorf("the heart %+v, the gate %+v", *heart, *gate)
	}
	if hq := b.Structs[2]; hq.Guild != 0 || hq.HP != 0 {
		t.Errorf("the headquarters %+v", *hq)
	}
	// The first capture's damage does not count for the second.
	b.Hit(heart, 20, 99, true)
	if r := b.Hit(heart, 10, 101, true); r.Taken != 10 {
		t.Fatalf("the second capture: %+v", r)
	}
	if owner, changed := b.Finish(); owner != 10 || changed || heart.Level != 1 {
		t.Errorf("the owner took it back: %d %v level %d", owner, changed, heart.Level)
	}
}

func TestBattle1058Finish(t *testing.T) {
	b, heart, gate := testBattle()
	b.Hit(gate, 20, 30, true)
	if owner, changed := b.Finish(); owner != 10 || changed || gate.HP != 70 || heart.Level != 3 {
		t.Errorf("held: %d %v, gate %d, heart level %d", owner, changed, gate.HP, heart.Level)
	}
	b, heart, _ = testBattle()
	b.Hit(heart, 20, 300, true)
	if owner, changed := b.Finish(); owner != 20 || !changed || heart.Level != 1 || heart.HP != 100 || heart.Guild != 20 {
		t.Errorf("taken: %d %v, heart %+v", owner, changed, *heart)
	}
	if b.SideOf(30) != Outsider {
		t.Error("the sign-ups outlive the war")
	}
}

// A fortress nobody owns goes to the first guild that breaks its heart.
func TestBattle1058Unowned(t *testing.T) {
	heart := &Struct{ID: 1, Kind: Heart, Level: 1, HP: 10, MaxHP: 10}
	b := NewBattle(Fortress{ID: 6}, []*Struct{heart}, []Request{{Fortress: 6, GuildID: 20}}, func(StructKind, int) int { return 10 }, nil)
	if r := b.Hit(heart, 20, 10, true); r.Taken != 20 {
		t.Fatalf("%+v", r)
	}
	if owner, changed := b.Finish(); owner != 20 || !changed {
		t.Errorf("%d %v", owner, changed)
	}
}

func TestBattle1058Ranks(t *testing.T) {
	b, _, _ := testBattle()
	ranks := []Rank{{2, 100}, {4, 101}}
	var got []int
	for range 5 {
		r, up := b.Kill(7, ranks)
		if up {
			r += 10
		}
		got = append(got, r)
	}
	for i, want := range []int{0, 11, 1, 12, 2} {
		if got[i] != want {
			t.Fatalf("ranks %v", got)
		}
	}
}

// A defensive position nobody has built has no health: a blow does nothing to
// it, and one that was built falls back to that.
func TestBattle1058Position(t *testing.T) {
	bare := &Struct{ID: 1, Kind: Position, Guild: 10}
	built := &Struct{ID: 2, Kind: Position, Level: 1, Guild: 10, HP: 100, MaxHP: 100}
	heart := &Struct{ID: 3, Kind: Heart, Level: 1, Guild: 10, HP: 1, MaxHP: 1}
	b := NewBattle(Fortress{ID: 1, GuildID: 10}, []*Struct{bare, built, heart}, []Request{{Fortress: 1, GuildID: 20}},
		func(_ StructKind, level int) int { return 100 * level }, nil)
	if r := b.Hit(bare, 20, 50, true); r != (Blow{}) || bare.Broken() {
		t.Errorf("a blow at a bare position: %+v, state %d", r, bare.State)
	}
	b.Hit(heart, 20, 1, true)
	for _, s := range []*Struct{bare, built} {
		if s.Level != 0 || s.HP != 0 || s.Broken() || s.Guild != 20 {
			t.Errorf("after the capture: %+v", *s)
		}
	}
	b.Finish()
	if bare.Level != 0 || heart.Level != 1 {
		t.Errorf("after the war: position level %d, heart level %d", bare.Level, heart.Level)
	}
}
