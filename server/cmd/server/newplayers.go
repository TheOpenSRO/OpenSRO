package main

import (
	"errors"
	"flag"
	"log/slog"
	"os"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// What new players start with (rounds 1293 and 1294, OURS): the boot values of
// the settings new_player_gifts, new_account_silk, new_character_gold and
// new_character_items, which the control API changes live (internal/settings
// gifts.go).
type newPlayerFlags struct {
	silk, gold *int
	items      *string
	envErr     error
}

func registerNewPlayerFlags(fs *flag.FlagSet) *newPlayerFlags {
	silk, silkErr := envInt("OPENSRO_NEW_ACCOUNT_SILK", 0)
	gold, goldErr := envInt("OPENSRO_NEW_CHARACTER_GOLD", 0)
	return &newPlayerFlags{
		silk: fs.Int("new-account-silk", silk,
			"own silk an account registered from now on starts with (round 1293, OURS; 0 gives none)"),
		gold: fs.Int("new-character-gold", gold,
			"the gold a new character starts with (round 1293, OURS; 0 keeps the default)"),
		items: fs.String("new-character-items", os.Getenv("OPENSRO_NEW_CHARACTER_ITEMS"),
			"items put into a new character's bag besides its clothes and weapon: \"CODE_NAME:count,CODE_NAME:count\" (round 1293, OURS)"),
		envErr: errors.Join(silkErr, goldErr),
	}
}

// apply puts the flags in the settings registry, the gifts on when any is
// given. It runs after the item table is there to check the names against and
// before the control state file's overrides. What cannot be used is left out.
func (f *newPlayerFlags) apply(logger *slog.Logger) {
	if f.envErr != nil {
		logger.Warn("OPENSRO_NEW_ACCOUNT_SILK or OPENSRO_NEW_CHARACTER_GOLD is not a number and is left out", "err", f.envErr)
	}
	items, err := settings.UsableGifts(settings.GiftList(*f.items))
	if err != nil {
		logger.Warn("-new-character-items: entries left out", "err", err)
	}
	s, err := settings.Update(func(s *settings.Settings) {
		s.NewAccountSilk, s.NewCharacterGold, s.NewCharacterItems = *f.silk, *f.gold, items
		s.NewPlayerGifts = *f.silk != 0 || *f.gold != 0 || items.Len() > 0
	})
	if err != nil {
		logger.Warn("the new players' gifts are left out", "err", err)
		return
	}
	if s.NewPlayerGifts {
		logger.Info("new players start with more (OURS)", "account_silk", s.NewAccountSilk, "character_gold", s.NewCharacterGold, "character_items", items.Len())
	}
}

// giveNewAccountsSilk has the account store ask the settings at every
// registration.
func giveNewAccountsSilk(accounts account.Store, logger *slog.Logger) {
	s, ok := accounts.(interface{ SetNewAccountSilk(func() int64) })
	if !ok {
		logger.Warn("the account store keeps no silk: new_account_silk does nothing")
		return
	}
	s.SetNewAccountSilk(func() int64 {
		silk, _, _ := settings.Get().Gifts()
		return silk
	})
}
