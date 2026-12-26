package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcshop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/testnpc"
)

// loadNPCShops reads -npc-shops-csv (round 1160, internal/npcshop) and
// installs each NPC's store, by codename. The returned set names the NPCs that
// run one.
func loadNPCShops(ctx context.Context, logger *slog.Logger, path string, items interface {
	ListAll(ctx context.Context) ([]*refdata.Item, error)
}) map[string]bool {
	session.InstallNPCShopCodes(nil)
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		logger.Error("-npc-shops-csv: no stores added", "err", err)
		return nil
	}
	defer f.Close()
	shops, err := npcshop.Read(f)
	if err != nil {
		logger.Error("-npc-shops-csv: no stores added", "path", path, "err", err)
		return nil
	}
	all, err := items.ListAll(ctx)
	if err != nil {
		logger.Error("-npc-shops-csv: listing the items failed, no stores added", "err", err)
		return nil
	}
	ids := make(map[string]int64, len(all))
	for _, it := range all {
		ids[it.CodeName] = it.ID
	}
	defs, runs := map[string]*testnpc.Shop{}, map[string]bool{}
	for code := range shops {
		shop, missing := shops.Resolve(code, func(c string) (int64, bool) { id, ok := ids[c]; return id, ok })
		if size := len(shop.Encode(0)); shop.Empty() || size > proto.MaxPayload {
			logger.Error("-npc-shops-csv: store left out", "npc", code, "missing", missing, "bytes", size)
			continue
		}
		defs[code], runs[code] = shop, true
		logger.Info("NPC store added (round 1160)", "npc", code, "tabs", shop.Summary(), "goods", len(shop.Goods()), "missing", missing)
	}
	session.InstallNPCShopCodes(defs)
	return runs
}

// markShops gives the NPCs of codes their store in the table.
func markShops(table npcspawn.Table, codes map[string]bool) {
	for id, r := range table {
		if codes[r.Code] && !r.Shop {
			r.Shop = true
			table[id] = r
		}
	}
}
