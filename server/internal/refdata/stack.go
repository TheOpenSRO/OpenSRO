package refdata

import "github.com/TheOpenSRO/OpenSRO/server/internal/settings"

// Resolve after copying a reference row. Neither the cache nor server
// baselines are changed by live category settings.
func (it *Item) limit(s settings.StackSizes) int {
	return s.Limit(it.TypeID1, it.TypeID2, it.TypeID3, it.TypeID4, it.MaxStack)
}

func (it *Item) withStackSize() *Item {
	it.MaxStack = it.limit(settings.StackPolicy())
	return it
}
