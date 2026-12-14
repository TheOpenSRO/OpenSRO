package pvp

import "testing"

func TestCapeRefusal(t *testing.T) {
	cases := []struct {
		cur, req byte
		want     uint16
	}{
		{0, 1, ErrCapeOn},
		{0, 5, ErrCapeOn},
		{0, 6, ErrCapeOn}, // out of range: refused, not dropped
		{1, 0, ErrCapeOff},
		{1, 2, ErrCapeChangeTeam},
		{1, 1, ErrCapeChangeTeam},
		{0, 0, ErrCapeChangeTeam},
	}
	for _, c := range cases {
		if got := CapeRefusal(c.cur, c.req); got != c.want {
			t.Errorf("CapeRefusal(%d, %d) = %#x, want %#x", c.cur, c.req, got, c.want)
		}
	}
}
