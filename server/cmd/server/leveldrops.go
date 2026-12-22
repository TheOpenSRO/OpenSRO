package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldrop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// loadLevelDrops reads -drops-dir (round 1027) and installs it.
func loadLevelDrops(ctx context.Context, logger *slog.Logger, dir string, items any) error {
	byCode, ok := items.(interface {
		GetItemByCode(ctx context.Context, code string) (*refdata.Item, error)
	})
	if !ok {
		return errors.New("the item table cannot be searched by code name")
	}
	t, err := leveldrop.LoadDir(ctx, dir, func(ctx context.Context, code string) (*leveldrop.Item, error) {
		it, err := byCode.GetItemByCode(ctx, code)
		if errors.Is(err, refdata.ErrItemNotFound) || (err == nil && it == nil) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &leveldrop.Item{ID: it.ID, Code: it.CodeName, TypeID1: it.TypeID1, TypeID2: it.TypeID2, TypeID3: it.TypeID3,
			TypeID4: it.TypeID4, Country: it.Country, Rarity: it.Rarity, Class: it.ItemClass, ReqLevel: it.ReqLevel1}, nil
	})
	if err != nil {
		return err
	}
	if t.Items == 0 {
		return errors.New("no item of dropassign.csv is in the item table")
	}
	session.SetLevelDrops(t)
	logger.Info("by-level drop tables loaded: every monster drops by its level", "dir", dir, "levels", t.Levels(),
		"items", t.Items, "unknown_items", t.Unknown, "unlisted_items", t.Unclassed, "monsters_with_rules", t.Rules(), "option_groups", t.OptionGroups())
	return nil
}
