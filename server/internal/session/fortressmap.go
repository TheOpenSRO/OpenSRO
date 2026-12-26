package session

import (
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// fortressMapEvery is how often everybody on a fortress's ground is told its
// structures again, for the map (READ s:0x600f60, its fifth clock, 30 s).
const fortressMapEvery = 30 * time.Second

// fortressMapNews keeps who has the list. Only the wars' clock uses it.
type fortressMapNews struct {
	has map[uint64]int64 // session -> the fortress it was told
	at  time.Time
}

// tellMap sends a fortress's structures (0x385f kind 0x0f) to those due.
func (f *fortressField) tellMap(n *fortressMapNews, now time.Time) {
	for id, who := range f.mapReaders(n, now) {
		list := siege.EncodeStructs(id, f.rows(id))
		for _, e := range who {
			sendStall(e.Session, siege.OpInfo, list)
		}
	}
}

// mapReaders are, by fortress, those due the list: whoever has come on the
// ground (READ s:0x6019a0), and every 30 s all there.
func (f *fortressField) mapReaders(n *fortressMapNews, now time.Time) map[int64][]world.Entity {
	all := now.Sub(n.at) >= fortressMapEvery
	if all {
		n.at = now
	}
	has, due := map[uint64]int64{}, map[int64][]world.Entity{}
	for _, e := range f.hub.AllEntities() {
		if e.Session == nil {
			continue
		}
		id := f.fortressAt(e.Zone, e.Pos)
		if id == 0 {
			continue
		}
		has[e.Session.ID()] = id
		if all || n.has[e.Session.ID()] != id {
			due[id] = append(due[id], e)
		}
	}
	n.has = has
	return due
}
