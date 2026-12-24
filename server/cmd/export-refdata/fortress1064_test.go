package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

// A flag is kept among the structures with its skill, a called guard goes to the
// guards' own file.
func TestExportFortressItems1064(t *testing.T) {
	row := func(id, code, t3, t4, skill string) []string {
		r := make([]string, 110)
		for i := range r {
			r[i] = "0"
		}
		r[0], r[1], r[2], r[4], r[5], r[9], r[10], r[11], r[12] = "1", id, code, code, "SN_"+code, "1", "2", t3, t4
		r[57], r[59], r[species.ColSkills] = "1", "70", skill
		return r
	}
	rows := [][]string{row("5", "STRUCTURE_HEALING_FLAG", "4", "2", "20518"), row("6", "MOB_FW_X_001", "4", "3", "9"),
		row("7", "STRUCTURE_BARRICADE_01", "5", "6", "0"), row("8", "COS_GUARD_X_001", "4", "4", "9"),
		row("9", "COS_PET", "4", "1", "9")}
	dumps := map[string]*reftable.Table{}
	appendFortressStructures(dumps, rows)
	got := dumps[gameworld.TableFortressStructures].Rows
	if len(got) != 2 || got[0][0] != "5" || got[0][2] != "7" || got[0][9] != "20518" || got[1][2] != "6" {
		t.Fatalf("%+v", got)
	}
	ex := species.NewExporter()
	ex.Keep = isFortressGuard
	for _, r := range rows {
		ex.Add(r)
	}
	file := filepath.Join(t.TempDir(), gameworld.FortressGuardsFile)
	if err := writeFortressGuards(file, ex, species.ObjectNames{"SN_MOB_FW_X_001": "Hanga"}); err != nil {
		t.Fatal(err)
	}
	table, err := species.LoadCSV(file)
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := table.ByCode("MOB_FW_X_001"); !ok || len(table.Rows) != 2 || g.Name != "Hanga" {
		b, _ := os.ReadFile(file)
		t.Errorf("%+v %s", g, strings.TrimSpace(string(b)))
	}
}
