package alchemy

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
)

type rolls []int

func (r *rolls) Intn(n int) int {
	v := (*r)[0] % n
	*r = (*r)[1:]
	return v
}

func TestSocketHoles(t *testing.T) {
	var s inventory.Sockets
	for _, c := range []struct{ holes, hole, want int }{
		{0, 0, ErrSocketNotThisItem}, {-1, 0, ErrSocketNotThisItem},
		{3, 3, ErrSocketAllMade}, {3, -1, ErrSocketAllMade}, {3, 2, Success},
	} {
		if got := CanMakeHole(s, c.holes, c.hole); got != c.want {
			t.Errorf("CanMakeHole(holes %d, hole %d) = %#x, want %#x", c.holes, c.hole, got, c.want)
		}
	}
	s[1].Made = true
	if got := CanMakeHole(s, 3, 1); got != ErrSocketHoleMade {
		t.Errorf("a made hole: %#x", got)
	}
	if got := CanMakeHole(s, 1, 0); got != ErrSocketAllMade {
		t.Errorf("the item's last hole is made: %#x", got)
	}
}

// The checks answer in the engine's order: each case fails every later one too.
func TestSocketInsertOrder(t *testing.T) {
	s := inventory.Sockets{{Made: true, Stone: 7, Option: 1, Level: 1}, {Made: true}, {}}
	for _, c := range []struct {
		name        string
		hole        int
		stone       uint32
		item, level int
		suits       bool
		want        int
	}{
		{"no hole", 2, 7, 1, 11, false, ErrSocketNoHole},
		{"outside", 3, 7, 1, 11, false, ErrSocketNoHole},
		{"used", 0, 7, 1, 11, false, ErrSocketHoleUsed},
		{"same stone", 1, 7, 1, 11, false, ErrSocketSameStone},
		{"item too low", 1, 8, 10, 11, false, ErrSocketItemLevel},
		{"wrong kind", 1, 8, 11, 11, false, ErrSocketWrongKind},
		{"fits", 1, 8, 11, 11, true, Success},
	} {
		if got := CanInsertStone(s, c.hole, c.stone, c.item, c.level, c.suits); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
	if CanRemoveStone(s, 0) != Success || CanRemoveStone(s, 1) != ErrSocketHoleEmpty || CanRemoveStone(s, 5) != ErrSocketHoleEmpty {
		t.Error("only a filled hole can be emptied")
	}
}

func TestSocketStoneSuits(t *testing.T) {
	for _, c := range []struct {
		stone, t3, t4 int
		want          bool
	}{
		{SocketForWeapon, 6, 2, true}, {SocketForWeapon, 6, 15, true}, {SocketForWeapon, 6, 16, false},
		{SocketForWeapon, 1, 3, false}, {SocketForArmor, 1, 3, true}, {SocketForArmor, 11, 3, true},
		{SocketForArmor, 1, 1, false}, {SocketForArmor, 4, 3, false}, {SocketForArmor, 6, 3, false}, {0, 6, 3, false},
	} {
		if got := SocketStoneSuits(c.stone, c.t3, c.t4); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// Three rolls each keep the lower: the top level needs all three.
func TestRollSocketLevel(t *testing.T) {
	for _, c := range []struct {
		r    rolls
		want int
	}{{rolls{4, 4, 4}, 4}, {rolls{4, 4, 2}, 2}, {rolls{1, 3, 4}, 1}, {rolls{0, 4, 4}, 0}} {
		if got := RollSocketLevel(5, &c.r); got != c.want {
			t.Errorf("got %d, want %d", got, c.want)
		}
	}
}
