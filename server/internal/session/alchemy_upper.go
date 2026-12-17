package session

import (
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// advancedBonus checks a 3/3/10/4 recipe after both slots have loaded.
// The recipe's class is the degree itself. Its rarity selects regular (1)
// or sealed (2) equipment. The grade is in the code, independent of rarity.
// OURS: MaxPlus limits the base, leaving room for the one-time binding.
func advancedBonus(item, recipe *refdata.Item, degree int, slot inventory.Slot) (uint8, int) {
	if slot.AdvElixir != 0 {
		return 0, alchemy.ErrAlreadyDone
	}
	if int(slot.OptLevel) > settings.Get().MaxPlus || item.ItemClass < 1 ||
		(item.TypeID3 == 6 && item.TypeID4 == 16) {
		return 0, alchemy.ErrTargetCannotBeReinforced
	}
	if recipe.ItemClass != degree {
		return 0, alchemy.ErrEnchantEquipClassMismatch
	}
	if !elixirSuits(recipe, item.TypeID3) {
		return 0, alchemy.ErrRecipeMismatch
	}
	switch item.Rarity {
	case 0, 3: // regular, including sets
		if recipe.Rarity != 1 {
			return 0, alchemy.ErrRecipeMismatch
		}
	case 2, 6: // sealed, including sets
		if recipe.Rarity != 2 {
			return 0, alchemy.ErrRecipeMismatch
		}
	default:
		return 0, alchemy.ErrRecipeMismatch
	}
	code, ok := strings.CutSuffix(recipe.CodeName, "_"+strconv.Itoa(degree))
	if !ok {
		return 0, alchemy.ErrRecipeMismatch
	}
	switch {
	case strings.HasSuffix(code, "_A"):
		return 1, alchemy.Success
	case strings.HasSuffix(code, "_B"):
		return 2, alchemy.Success
	}
	return 0, alchemy.ErrRecipeMismatch
}
