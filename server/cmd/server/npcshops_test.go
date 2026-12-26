package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

type shopItems []*refdata.Item

func (s shopItems) ListAll(context.Context) ([]*refdata.Item, error) { return s, nil }

// Round 1160: a store with a known good gives its NPC a shop; one with none,
// a broken file and no file give nothing.
func TestLoadNPCShops(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := filepath.Join(t.TempDir(), "npc_shops.csv")
	load := func(body string) map[string]bool {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return loadNPCShops(context.Background(), quiet, path, shopItems{{ID: 7, CodeName: "ITEM_X"}})
	}
	head := "NPCCode,LineNo,Line,TabNo,Tab,Slot,ItemCode\n"
	got := load(head + "NPC_A,0,L,0,T,0,ITEM_X\nNPC_A,0,L,0,T,1,ITEM_GONE\nNPC_B,0,L,0,T,0,ITEM_GONE\n")
	defer loadNPCShops(context.Background(), quiet, "", nil)
	if !got["NPC_A"] || got["NPC_B"] || len(got) != 1 {
		t.Fatalf("stores %v", got)
	}
	table := npcspawn.Table{1: {Code: "NPC_A"}, 2: {Code: "NPC_B"}}
	markShops(table, got)
	if !table[1].Shop || table[2].Shop {
		t.Fatalf("table %+v", table)
	}
	if load("broken\n") != nil || loadNPCShops(context.Background(), quiet, "", nil) != nil ||
		loadNPCShops(context.Background(), quiet, path+".none", nil) != nil {
		t.Fatal("a store from no good file")
	}
}
