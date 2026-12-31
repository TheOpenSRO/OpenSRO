package main

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// The temple's bots read the server's quest messages as the server writes them.
func TestJobTempleTalk(t *testing.T) {
	j := &jobSide{quest: &quest.Quest{ID: 7, TextName: "SN_MINE"}}
	for _, c := range []struct {
		lines []string
		want  byte
	}{
		{[]string{"SN_OTHER", "SN_MINE"}, quest.RespListBase + 1},
		{[]string{quest.LineAccept, quest.LineDeny}, quest.RespAccept},
		{[]string{quest.LineOK}, quest.RespListBase},
		{[]string{"SN_OTHER"}, 0},
	} {
		if got := j.answer(quest.EncodeTalkPage(quest.PageList, "SN_HELLO", c.lines)); got != c.want {
			t.Errorf("a page of %v is answered %d, want %d", c.lines, got, c.want)
		}
	}
	for cut := 0; cut < 12; cut++ { // a page cut short is no crash
		j.answer(quest.EncodeTalkPage(quest.PageList, "SN_HELLO", []string{"SN_MINE"})[:cut])
	}
}

func TestJobTempleMissions(t *testing.T) {
	v := quest.View{Timed: true, Left: 60, Missions: []quest.MissionView{{Text: "SN_A", Values: []uint32{100, 100}}, {Index: 1, Open: true, Text: "SN_B"}}}
	if left, ok := missionsLeft(v.EncodeBody(nil)); !ok || len(left) != 1 || left[0] != 1 {
		t.Error("the mission open is", left, ok)
	}
	v.Missions[1].Open = false
	if left, ok := missionsLeft(v.EncodeBody(nil)); !ok || len(left) != 0 {
		t.Error("not done with every mission closed")
	}
	v.Timed = false
	b := v.EncodeBody(nil)
	if left, ok := missionsLeft(b); !ok || len(left) != 0 {
		t.Error("not done without a time")
	}
	for cut := range b {
		missionsLeft(b[:cut])
	}
}
