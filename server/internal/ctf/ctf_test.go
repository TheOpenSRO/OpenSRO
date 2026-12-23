package ctf

import (
	"encoding/hex"
	"reflect"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
)

type coin int

func (c coin) Intn(int) int { return int(c) }

func people(levels ...int) (out []arena.Player) {
	for i, l := range levels {
		out = append(out, arena.Player{ID: int64(i + 1), Level: l})
	}
	return out
}

func ids(ps []arena.Player) (out []int64) {
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out
}

func TestPair(t *testing.T) {
	ms, left := Pair(people(20, 50, 30, 40, 22), coin(1))
	if len(ms) != 1 || len(left) != 0 || ms[0].Band != 2 {
		t.Fatalf("%+v left %v", ms, left)
	}
	// 50 40 30 22 20 go b a a b b.
	if got := ids(ms[0].Teams[1]); !reflect.DeepEqual(got, []int64{2, 5, 1}) {
		t.Error("the first team", got)
	}
	if got := ids(ms[0].Teams[0]); !reflect.DeepEqual(got, []int64{4, 3}) {
		t.Error("the other", got)
	}
	if ms, left = Pair(people(20, 21, 22), coin(0)); len(ms) != 0 || len(left) != 3 {
		t.Error("three are too few", ms, left)
	}
	if ms, left = Pair(people(60, 60, 60, 60, 60, 60, 60), coin(0)); len(ms) != 0 || len(left) != 7 {
		t.Error("seven are too few above level 50", ms, left)
	}
	many := make([]int, 20)
	for i := range many {
		many[i] = 100 - i*4
	}
	if ms, left = Pair(people(many...), coin(0)); len(ms) != 2 || len(ms[0].Teams[0]) != 8 || len(ms[1].Teams[1]) != 2 || len(left) != 0 {
		t.Error("sixteen to a match, the rest in the next", ms, left)
	}
}

func TestClock(t *testing.T) {
	times, err := ParseTimes("20:00, 08:30")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2030, 5, 7, 0, 0, 0, 0, time.UTC)
	c := NewClock(times)
	var got []Event
	at := map[Event]string{}
	for now := day.Add(8 * time.Hour); now.Before(day.Add(9 * time.Hour)); now = now.Add(time.Second) {
		for _, e := range c.Tick(now) {
			got = append(got, e)
			at[e] = now.Format("15:04:05")
		}
		if open := c.Open(); open != (len(got) > 0 && got[len(got)-1] != Start) {
			t.Fatal("the list at", now, open)
		}
	}
	want := map[Event]string{SignUpOpens: "08:20:00", FiveLeft: "08:25:00", OneLeft: "08:29:00", Start: "08:30:00"}
	if len(got) != 4 || !reflect.DeepEqual(at, want) {
		t.Error(got, at)
	}
	if n := times.Next(day.Add(21 * time.Hour)); n != day.Add(32*time.Hour+30*time.Minute) {
		t.Error("the next day's first", n)
	}
	// Up in the middle of a sign-up.
	if e := NewClock(times).Tick(day.Add(8*time.Hour + 27*time.Minute)); !reflect.DeepEqual(e, []Event{FiveLeft}) {
		t.Error("late", e)
	}
	for _, bad := range []string{"", "8", "25:00", "08:00,08:20", "00:05,23:50"} {
		if _, err := ParseTimes(bad); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
}

func TestWire(t *testing.T) {
	for want, b := range map[string][]byte{
		"02": NewsSoon(SignUpOpens), "0d": NewsSoon(FiveLeft), "0e": NewsSoon(OneLeft), "04": NewsStarted(), "05": NewsClosed(),
		"081d00": NewsBegin(29), "09": NewsEnded(), "0a04030201": NewsWorking(0x01020304), "ff05": News(CodeLevel),
		"ff0902004162": NewsFlagTaken(true, "Ab"), "ff0a": NewsFlagTaken(false, "Ab"), "ff0be900000000020041" + "62": NewsKey(233, Red, "Ab"),
		"ff100102004162": NewsPlanted(Blue, "Ab"), "ff0ee8030000": NewsClock(time.Second), "ff0e00000000": NewsClock(-time.Second),
		"fff00101": NewsTeam(Blue), "fff0ff00": NewsTeamElsewhere(TeamNone),
	} {
		if got := hex.EncodeToString(b); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}
