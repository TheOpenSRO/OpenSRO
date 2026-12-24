package npcspawn

import (
	"strings"
	"testing"
)

// Round 1055: the Fortress column, and a file exported without it.
func TestFortressColumn1055(t *testing.T) {
	for in, want := range map[string]string{
		"ID,CodeName,TypeID1,TypeID2,TypeID3,TypeID4,Shop\n5,NPC_T,1,2,2,0,1\n":                          "",
		"ID,CodeName,TypeID1,TypeID2,TypeID3,TypeID4,Shop,Fortress\n5,NPC_T,1,2,2,0,1,FORTRESS_JANGAN\n": "FORTRESS_JANGAN",
	} {
		tab, err := Read(strings.NewReader(in))
		if err != nil || tab[5].Fortress != want || !tab[5].Shop {
			t.Errorf("%q: %+v, %v", in, tab[5], err)
		}
	}
	cols := make([]string, FortressCol+1)
	for c, want := range map[string]string{"xxx": "", "FORTRESS_HOTAN": "FORTRESS_HOTAN"} {
		cols[FortressCol] = c
		if got := fortressOf(cols); got != want {
			t.Errorf("%q: %q", c, got)
		}
	}
}
