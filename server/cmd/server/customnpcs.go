package main

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/customnpc"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/shop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/testnpc"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// customNPC is one of the owner's NPCs, checked and worked out.
type customNPC struct {
	def   customnpc.NPC
	ready *customnpc.Ready
}

// loadCustomNPCs reads -custom-npcs (round 1311, OURS). A file that cannot be
// read gives none, an NPC that is wrong is left out, each with an ERROR line:
// the server runs without them.
func loadCustomNPCs(ctx context.Context, logger *slog.Logger, path string, items interface {
	ListAll(ctx context.Context) ([]*refdata.Item, error)
}) []customNPC {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		logger.Error("-custom-npcs: the file cannot be read; no custom NPC", "err", err)
		return nil
	}
	defs, err := customnpc.Parse(b)
	if err != nil {
		logger.Error("-custom-npcs: the file has a mistake; no custom NPC", "path", path, "err", err)
		return nil
	}
	all, err := items.ListAll(ctx)
	if err != nil {
		logger.Error("-custom-npcs: the item table cannot be listed; no custom NPC", "err", err)
		return nil
	}
	var out []customNPC
	for i, d := range defs {
		wrong := func(err error) {
			logger.Error("-custom-npcs: this NPC is left out", "number", i+1, "name", d.Name, "err", err)
		}
		if err := d.Check(); err != nil {
			wrong(err)
			continue
		}
		r, err := d.Resolve(all, shop.Price, shop.SellValue)
		if err != nil {
			wrong(err)
			continue
		}
		if len(r.Missing) > 0 {
			logger.Warn("-custom-npcs: goods the item table does not have are left out", "name", d.Name, "items", strings.Join(r.Missing, " "))
		}
		if len(r.Bargains) > 0 {
			logger.Warn("-custom-npcs: goods that cost less here than any store pays for them: a player can make gold of it",
				"name", d.Name, "goods", len(r.Bargains), "for_example", r.Bargains[0])
		}
		out = append(out, customNPC{d, r})
	}
	return out
}

// appendCustomNPCs adds the owner's NPCs to npcs and their stores and trips to
// defs. table names the bodies.
func appendCustomNPCs(logger *slog.Logger, npcs []npcspawn.NPC, table npcspawn.Table, own []customNPC, defs map[uint32]session.NPCShopDef) []npcspawn.NPC {
	for _, c := range own {
		ref := testnpc.ModelRefID(table, c.def.Look)
		if ref == 0 {
			logger.Error("-custom-npcs: this NPC is left out: the NPC table has no such look", "name", c.def.Name, "look", c.def.Look)
			continue
		}
		at := c.def.At
		if worldmap.IsDungeonRegion(int(at.Region)) && !session.ServedDungeon(int(at.Region)) {
			logger.Error("-custom-npcs: this NPC is left out: the server does not serve its dungeon", "name", c.def.Name, "region", int(at.Region))
			continue
		}
		y, stands := session.GroundAt(int(at.Region), at.X, at.Y, at.Z)
		if !stands && at.Y == nil {
			logger.Warn("-custom-npcs: no walkable ground is known where this NPC stands; give it a height, y", "name", c.def.Name)
		}
		trips := map[uint8]session.NPCTrip{}
		actions := map[uint8]string{}
		var kept []testnpc.Action
		for _, a := range c.ready.Shop.Actions {
			t := c.def.Trips[a.ID-1]
			ty, _ := session.GroundAt(int(t.To.Region), t.To.X, t.To.Y, t.To.Z)
			trip := session.NPCTrip{NPC: c.def.Name, Label: t.Label, Region: int(t.To.Region), X: t.To.X, Y: ty, Z: t.To.Z,
				Fee: t.Fee, MinLevel: t.MinLevel, MaxLevel: t.MaxLevel}
			if !trip.Reachable() {
				logger.Error("-custom-npcs: this trip is left out: the server cannot put a player there", "name", c.def.Name, "trip", t.Label)
				continue
			}
			trips[a.ID], actions[a.ID] = trip, a.Do
			kept = append(kept, a)
		}
		shop := *c.ready.Shop
		shop.Actions = kept
		uid := npcspawn.UIDBase + uint32(len(npcs))
		goods := shop.Goods()
		n := c.def.Spawn(ref, uid, float32(y), len(goods) > 0)
		npcs = append(npcs, n)
		defs[uid] = session.NPCShopDef{Payload: shop.Encode(uid), Goods: goods, Prices: c.ready.Prices,
			ActionsPayload: shop.EncodeActions(uid), Actions: actions, Trips: trips}
		logger.Info("custom NPC", "name", c.def.Name, "uid", uid, "look", c.def.Look, "region", n.Region, "x", n.X, "y", n.Y, "z", n.Z,
			"goods", len(goods), "own_prices", len(c.ready.Prices), "tabs", shop.Summary(), "trips", len(trips))
	}
	return npcs
}
