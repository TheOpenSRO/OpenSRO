package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// What an operator gives new players (round 1293, OURS; all off by default):
// silk with a new account, gold and items with a new character.
type newPlayerFlags struct {
	silk, gold *int64
	items      *string
	envErr     error
}

func registerNewPlayerFlags(fs *flag.FlagSet) *newPlayerFlags {
	silk, silkErr := envInt("OPENSRO_NEW_ACCOUNT_SILK", 0)
	gold, goldErr := envInt("OPENSRO_NEW_CHARACTER_GOLD", 0)
	return &newPlayerFlags{
		silk: fs.Int64("new-account-silk", int64(silk),
			"own silk an account registered from now on starts with (round 1293, OURS; 0 gives none)"),
		gold: fs.Int64("new-character-gold", int64(gold),
			"the gold a new character starts with (round 1293, OURS; 0 keeps the default)"),
		items: fs.String("new-character-items", os.Getenv("OPENSRO_NEW_CHARACTER_ITEMS"),
			"items put into a new character's bag besides its clothes and weapon: \"CODE_NAME:count,CODE_NAME:count\" (round 1293, OURS)"),
		envErr: errors.Join(silkErr, goldErr),
	}
}

// apply hands the silk to the account store and answers what the lobby gives.
func (f *newPlayerFlags) apply(ctx context.Context, logger *slog.Logger, accounts account.Store, items itemsByCode) (gold int64, kit []equipment.KitPiece) {
	if f.envErr != nil {
		logger.Warn("OPENSRO_NEW_ACCOUNT_SILK or OPENSRO_NEW_CHARACTER_GOLD is not a number and is left out", "err", f.envErr)
	}
	silk := max(*f.silk, 0)
	if silk > 0 {
		if s, ok := accounts.(interface{ SetNewAccountSilk(int64) }); ok {
			s.SetNewAccountSilk(silk)
		} else {
			logger.Warn("the account store keeps no silk: -new-account-silk does nothing")
		}
	}
	gold = max(*f.gold, 0)
	kit, err := newCharacterItems(ctx, items, *f.items)
	if err != nil {
		logger.Warn("-new-character-items: entries left out", "err", err)
	}
	if silk > 0 || gold > 0 || len(kit) > 0 {
		logger.Info("new players start with more (OURS)", "account_silk", silk, "character_gold", gold, "character_items", len(kit))
	}
	return gold, kit
}

type itemsByCode interface {
	GetItemByCode(ctx context.Context, code string) (*refdata.Item, error)
}

// newCharacterItems reads "CODE_NAME:count,…" (no count: 1). An entry it cannot
// use is named in the error, and the others still count.
func newCharacterItems(ctx context.Context, items itemsByCode, list string) (kit []equipment.KitPiece, err error) {
	for _, entry := range strings.Split(list, ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		code, count, counted := strings.Cut(entry, ":")
		n := 1
		if counted {
			var bad error
			if n, bad = strconv.Atoi(strings.TrimSpace(count)); bad != nil || n < 1 {
				err = errors.Join(err, fmt.Errorf("%q: the count is not a number above 0", entry))
				continue
			}
		}
		it, bad := items.GetItemByCode(ctx, strings.TrimSpace(code))
		if bad != nil {
			err = errors.Join(err, fmt.Errorf("%q: %w", entry, bad))
			continue
		}
		kit = append(kit, equipment.KitPiece{ItemID: it.ID, Quantity: n})
	}
	return kit, err
}
