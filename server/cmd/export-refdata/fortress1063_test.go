package main

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
)

// What a fortress makes comes out as the server reads it, rows in service only.
func TestExportFortressForge1063(t *testing.T) {
	worlds := reftable.New("ID", "WorldCodeName128", "Type", "WorldMaxCount", "WorldMaxUserCount")
	worlds.Append("2", "W", "0", "1", "300")
	dumps := map[string]*reftable.Table{gameworld.TableWorld: worlds}
	appendFortressForge(dumps, [][]string{{"1", "1", "70", "500", "6", "7 "}, {"0", "1", "71", "1", "1", "1"}, {"1", "3"}})
	table := dumps[gameworld.TableFortressForge]
	if len(table.Rows) != 1 || table.Rows[0][1] != "70" || table.Rows[0][4] != "7" {
		t.Fatalf("%+v", table.Rows)
	}
	if _, err := gameworld.Build(func(name string) *reftable.Table { return dumps[name] }); err != nil {
		t.Fatal(err)
	}
}
