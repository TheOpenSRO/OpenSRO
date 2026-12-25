package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/climate"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const (
	opWeather      = 0x3809 // READ 0x538020, client 0x8a6f50
	opPresentation = 0x38f0 // OURS: decoration mask then one slot per action
)

type environment struct {
	arrival uint64
	region  uint16
	weather climate.Weather
	seasons byte
	buttons settings.Buttons
	stacks  *stackSnapshot
}

func (e environment) changes(old environment) []*proto.Packet {
	var out []*proto.Packet
	fresh := old.arrival != e.arrival
	if fresh || old.region != e.region || old.weather != e.weather {
		out = append(out, &proto.Packet{Opcode: opWeather, Data: []byte{e.weather.Kind, e.weather.Amount}})
	}
	if fresh || old.seasons != e.seasons || old.buttons != e.buttons {
		out = append(out, &proto.Packet{Opcode: opPresentation, Data: append([]byte{e.seasons}, e.buttons[:]...)})
	}
	if e.stacks != nil && (fresh || old.stacks != e.stacks) {
		out = append(out, e.stacks.packets...)
	}
	return out
}

// eventSnow is the weather while the snow event is on. READ c:0x8a6f50:
// the client then shows snow at 20 whatever the region's own weather, so
// no rain and no thunder. That the event is Christmas is INFERRED. The
// regional weather keeps running and returns when the event ends.
var eventSnow = climate.Weather{Kind: climate.Snow, Amount: 20}

func regionalWeather(engine *climate.Engine, region uint16, enabled, christmas bool) climate.Weather {
	if !enabled {
		return climate.Weather{Kind: climate.Clear}
	}
	// OURS: outdoors only.
	if christmas && region&0x8000 == 0 {
		return eventSnow
	}
	return engine.At(region)
}

// RunEnvironment owns the climate clock and the last delivery per session.
// Keep cycling behind the operator switch. Re-enabling joins the current
// regional weather. The schedule follows server time even with no admin UI.
func RunEnvironment(ctx context.Context, hub *world.Hub, engine *climate.Engine, items StackCatalogue) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var stacks *stackSnapshot
	sent := make(map[*gateway.Session]environment)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			engine.Tick(now)
			cfg := settings.Get()
			if items != nil && (stacks == nil || stacks.policy != cfg.StackSizes) {
				if rows, err := items.ListAll(ctx); err == nil && settings.StackPolicy() == cfg.StackSizes {
					stacks = &stackSnapshot{cfg.StackSizes, stackPackets(rows)}
				}
			}
			mask := cfg.SeasonalDecorations.Mask(now)
			syncEventNPCs(mask, func() []world.Entity { return openHub(hub).AllEntities() })
			next := make(map[*gateway.Session]environment, len(sent))
			for _, ent := range allEntitiesAnywhere(hub) {
				if ent.Held || ent.Session == nil {
					continue
				}
				rid, _, _ := regionLocalOf(ent.Zone, ent.Pos)
				w := regionalWeather(engine, rid, cfg.WeatherEnabled, mask&1 != 0)
				cur := environment{ent.Arrival, rid, w, mask, cfg.MinimapButtons, stacks}
				old := sent[ent.Session]
				if ps := cur.changes(old); len(ps) > 0 {
					if err := ent.Session.SendBatch(ps...); err != nil {
						continue
					}
				}
				next[ent.Session] = cur
			}
			sent = next
		}
	}
}
