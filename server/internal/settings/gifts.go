package settings

// What new players start with (round 1294, OURS): silk with a new account,
// gold and items with a new character. NewPlayerGifts turns all of it on or
// off; the amounts stay while it is off. Read when an account is registered
// and when a character is created.
//
// An item is written "CODE_NAME:count" (or a ref id for the name; no count is
// 1). A count above the item's stack size takes several slots.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Bounds of the gifts (OURS).
const (
	MaxGiftSilk  = 1_000_000_000
	MaxGiftGold  = 1_000_000_000_000
	MaxGiftItems = 32
	MaxGiftCount = 100_000
)

// Gift is one line of NewCharacterItems: the item's ref id or code name, and
// how many.
type Gift struct {
	Item  string
	Count int
}

// GiftList is the items' list of entries, canonical.
func GiftList(entries ...string) List { return listOf(entries, canonGift) }

func canonGift(e string) string {
	if e == "" {
		return ""
	}
	item, count, counted := strings.Cut(e, ":")
	item = canonRef(strings.TrimSpace(item))
	if !counted {
		return item + ":1"
	}
	if count = strings.TrimSpace(count); count != "" {
		if n, err := strconv.Atoi(count); err == nil {
			count = strconv.Itoa(n)
		}
	}
	return item + ":" + count
}

// parseGift reads a canonical entry.
func parseGift(e string) (Gift, error) {
	item, count, _ := strings.Cut(e, ":")
	n, err := strconv.Atoi(count)
	switch {
	case !refEntryOK(item):
		return Gift{}, fmt.Errorf("%q: not an id or a code name", e)
	case err != nil || n < 1 || n > MaxGiftCount:
		return Gift{}, fmt.Errorf("%q: the count is not a whole number from 1 to %d", e, MaxGiftCount)
	}
	if cat, _ := CatalogNow(); cat != nil {
		if _, ok := cat.Item(item); !ok {
			return Gift{}, fmt.Errorf("%q: no such item", e)
		}
	}
	return Gift{Item: item, Count: n}, nil
}

// UsableGifts is l without the entries that are no gift, and an error that
// names those.
func UsableGifts(l List) (List, error) {
	var good []string
	var errs []error
	for _, e := range l.Entries() {
		if _, err := parseGift(e); err != nil {
			errs = append(errs, err)
			continue
		}
		good = append(good, e)
	}
	return GiftList(good...), errors.Join(errs...)
}

// Gifts are what s gives now: all zero while NewPlayerGifts is off.
func (s Settings) Gifts() (silk, gold int64, items []Gift) {
	if !s.NewPlayerGifts {
		return 0, 0, nil
	}
	for _, e := range s.NewCharacterItems.Entries() {
		if g, err := parseGift(e); err == nil {
			items = append(items, g)
		}
	}
	return int64(s.NewAccountSilk), int64(s.NewCharacterGold), items
}

func giftsOK(s Settings) error {
	_, err := UsableGifts(s.NewCharacterItems)
	if err != nil {
		err = fmt.Errorf("new character items: %w", err)
	}
	return errors.Join(err,
		intOK("new account silk", s.NewAccountSilk, 0, MaxGiftSilk),
		intOK("new character gold", s.NewCharacterGold, 0, MaxGiftGold),
		intOK("new character items", s.NewCharacterItems.Len(), 0, MaxGiftItems))
}
