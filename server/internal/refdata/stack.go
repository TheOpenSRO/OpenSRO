package refdata

import "github.com/TheOpenSRO/OpenSRO/server/internal/settings"

// Resolve after copying a reference row. Neither the cache nor server
// baselines are changed by live category settings.
func (it *Item) limit(s settings.StackSizes) int {
	return s.Limit(it.TypeID1, it.TypeID2, it.TypeID3, it.TypeID4, it.MaxStack)
}

// sizedItems is one loaded item table under one setting of the stack sizes.
type sizedItems struct {
	of    *table[Item]
	sizes settings.StackSizes
	byID  map[int64]*Item
}

// sizedItems is t's records with the stack sizes set now: t's own where the
// setting changes nothing, else a changed copy, made once for all readers
// (round 1299).
func (s *SQLStore) sizedItems(t *table[Item]) map[int64]*Item {
	sizes := settings.StackPolicy()
	if c := s.sized.Load(); c != nil && c.of == t && c.sizes == sizes {
		return c.byID
	}
	c := &sizedItems{of: t, sizes: sizes, byID: make(map[int64]*Item, len(t.byID))}
	for id, it := range t.byID {
		if n := it.limit(sizes); n != it.MaxStack {
			cp := *it
			cp.MaxStack = n
			it = &cp
		}
		c.byID[id] = it
	}
	s.sized.Store(c)
	return c.byID
}

func (it *Item) withStackSize() *Item {
	it.MaxStack = it.limit(settings.StackPolicy())
	return it
}
