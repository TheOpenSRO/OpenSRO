package settings

import (
	"encoding/json"
	"fmt"
	"slices"
)

// OURS. The four item type fields describe the family independently of
// numeric item IDs. Zero means keep the server's existing limit. The array
// is immutable and comparable, including when used as a snapshot key.
var stackNames = [...]string{
	"hp_potions", "mp_potions", "recovery", "cures", "scrolls", "arrows", "bolts",
	"crates", "fireworks", "trade_goods", "quest_items", "elixirs", "stones",
	"tablets", "materials", "elements", "alchemy_other", "tickets", "consumables", "summons",
}

type StackSizes [len(stackNames)]uint16

// StackPolicy reads only the relevant part of the live settings.
func StackPolicy() StackSizes { return current.Load().StackSizes }

func stackCategory(family, kind int) string {
	switch family {
	case 1:
		switch kind {
		case 1:
			return "hp_potions"
		case 2:
			return "mp_potions"
		}
		return "recovery"
	case 2:
		return "cures"
	case 3:
		return "scrolls"
	case 4:
		switch kind {
		case 1:
			return "arrows"
		case 2:
			return "bolts"
		}
	case 5:
		if kind == 1 {
			return "crates"
		}
	case 6:
		return "fireworks"
	case 8:
		return "trade_goods"
	case 9:
		return "quest_items"
	case 10:
		return "elixirs"
	case 11:
		switch kind {
		case 1, 2, 7:
			return "stones"
		case 3:
			return "tablets"
		case 4:
			return "materials"
		case 5:
			return "elements"
		}
		return "alchemy_other"
	case 12:
		return "tickets"
	case 13:
		return "consumables"
	case 15:
		return "summons"
	}
	return ""
}

// Limit changes only stackable expendables. A category may contain both
// unique and stackable objects. Never make unique instances mergeable.
func (s StackSizes) Limit(t1, t2, family, kind, base int) int {
	if base <= 1 || t1 != 3 || t2 != 3 || s == (StackSizes{}) {
		return base
	}
	i := slices.Index(stackNames[:], stackCategory(family, kind))
	if i < 0 || s[i] == 0 {
		return base
	}
	return int(s[i])
}

// The API uses a sparse object. Omitting a category restores its baseline.
// Quantity is a u16, and mall order quantities must fit a positive i16.
var stacksField = field{"stack_sizes", func(s *Settings) any {
	out := map[string]int{}
	for i, n := range s.StackSizes {
		if n != 0 {
			out[stackNames[i]] = int(n)
		}
	}
	return out
}, func(s *Settings, raw json.RawMessage) error {
	var values map[string]int
	if err := decodeStrict(raw, &values); err != nil {
		return err
	}
	var next StackSizes
	for name, n := range values {
		i := slices.Index(stackNames[:], name)
		if i < 0 {
			return fmt.Errorf("unknown stack category %q", name)
		}
		if n < 1 || n > 32767 {
			return fmt.Errorf("stack limit for %s must be 1 to 32767", name)
		}
		next[i] = uint16(n)
	}
	s.StackSizes = next
	return nil
}}

func (s StackSizes) validate() error {
	for i, n := range s {
		if n > 32767 {
			return fmt.Errorf("stack limit for %s exceeds 32767", stackNames[i])
		}
	}
	return nil
}
