package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// -custom-npcs (round 1311): what is wrong is left out and said, the rest
// stands in the world with ids that follow the placed NPCs'.
func TestCustomNPCsFromAFile(t *testing.T) {
	ctx := context.Background()
	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))
	refs := refdata.NewMemStore()
	if err := refs.ImportItems(ctx, []refdata.Item{{ID: 7, CodeName: "ITEM_T_HERB", MaxStack: 50, Price: 60, SellPrice: 10}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "npcs.json")
	load := func(s string) []customNPC {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return loadCustomNPCs(ctx, logger, path, refs)
	}
	if loadCustomNPCs(ctx, logger, "", refs) != nil || log.Len() != 0 {
		t.Errorf("without the flag: %s", log.String())
	}
	if loadCustomNPCs(ctx, logger, path, refs) != nil || !strings.Contains(log.String(), "cannot be read") {
		t.Errorf("a file that is not there: %s", log.String())
	}
	if load(`{"npcs": [`) != nil || !strings.Contains(log.String(), "has a mistake") {
		t.Errorf("half a file: %s", log.String())
	}
	const at = `"at": {"region": "97/168", "x": 10, "y": 5, "z": 20}`
	own := load(`{"npcs": [
		{"look": "NPC_X", ` + at + `},
		{"name": "Nobody", "look": "NPC_GONE", ` + at + `},
		{"name": "Mira", "look": "NPC_X", ` + at + `,
		 "store": [{"label": "s", "tabs": [{"label": "t", "goods": [{"item": "ITEM_T_HERB", "price": 3}, "ITEM_LOST"]}]}],
		 "trips": [{"label": "In", "to": {"region": 32769, "x": 1, "y": 1, "z": 1}}, {"label": "West", "to": {"region": "96/168", "x": 1, "y": 0, "z": 1}, "fee": 9}]},
		{"name": "Tomas", "look": "NPC_X", ` + at + `}]}`)
	if len(own) != 3 {
		t.Fatalf("%d of 4 taken, want 3: the first has no name", len(own))
	}
	for _, want := range []string{"needs a name", "ITEM_LOST", "a player can make gold of it"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log does not say %q:\n%s", want, log.String())
		}
	}
	table := npcspawn.Table{40: {Code: "NPC_X"}, 30: {Code: "NPC_X"}}
	defs := map[uint32]session.NPCShopDef{}
	npcs := appendCustomNPCs(logger, make([]npcspawn.NPC, 2), table, own, defs)
	if len(npcs) != 4 || npcs[2].Name != "Mira" || npcs[3].Name != "Tomas" || npcs[2].RefID != 30 {
		t.Fatalf("NPCs %+v", npcs[2:])
	}
	if !strings.Contains(log.String(), "no such look") || !strings.Contains(log.String(), "cannot put a player there") {
		t.Errorf("the log lacks the look or the trip that is left out:\n%s", log.String())
	}
	mira, tomas := defs[npcspawn.UIDBase+2], defs[npcspawn.UIDBase+3]
	if mira.Prices[7] != 3 || !mira.Goods[7] || len(mira.Trips) != 1 || mira.Trips[2].Fee != 9 || len(npcs[2].Interact) != 1 {
		t.Errorf("Mira %+v", mira)
	}
	if len(tomas.Payload) == 0 || len(tomas.Goods)+len(tomas.Trips) != 0 || len(npcs[3].Interact) != 0 {
		t.Errorf("Tomas only talks: %+v", tomas)
	}
}
