package main

import (
	"slices"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
)

// A structure's row and its upgrades come out as the server reads them.
func TestExportFortressStructures1062(t *testing.T) {
	row := func(id, code, hp string, set map[int]string) []string {
		r := make([]string, 104)
		for i := range r {
			r[i] = "0"
		}
		r[1], r[2], r[9], r[10], r[11], r[12], r[59] = id, code, "1", "2", "5", "2", hp
		for i, v := range set {
			r[i] = v
		}
		return r
	}
	worlds := reftable.New("ID", "WorldCodeName128", "Type", "WorldMaxCount", "WorldMaxUserCount")
	worlds.Append("2", "W", "0", "1", "300")
	dumps := map[string]*reftable.Table{gameworld.TableWorld: worlds}
	appendFortressStructures(dumps, [][]string{
		row("7", "T_01", "100", map[int]string{27: "50", 94: "10", 95: "3", 96: "60"}),
		row("8", "L_02", "200", map[int]string{33: "40"}),
		row("9", "D_02", "300", nil),
	})
	appendFortressUpgrades(dumps, [][]string{{"1", "T_01", "T_01", "L_02", "xxx", "D_02", "xxx"}, {"0", "L_02", "T_01", "T_01", "xxx", "xxx", "xxx"}})
	ref, err := gameworld.Build(func(name string) *reftable.Table { return dumps[name] })
	if err != nil {
		t.Fatal(err)
	}
	want := gameworld.FortressObject{ID: 7, Code: "T_01", Kind: 2, MaxHP: 100, RepairGold: 50, Gold: 10, GP: 3, Minutes: 60, Up: [4]string{"L_02", "", "D_02"}}
	if got := ref.FortressObjects["T_01"]; got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	if o := ref.FortressObjects["L_02"]; o.ReqLevel != 40 || o.Down != "T_01" || slices.Max(o.Up[:]) != "" {
		t.Errorf("%+v", o)
	}
}
