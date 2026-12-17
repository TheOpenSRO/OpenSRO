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

// The event brings intermittent snow. OURS: the timing and amount are
// server choices. Start once per activation, independently of logins,
// weather toggles and other events. Regional weather keeps running.
type holidaySnow struct{ started time.Time }

func (h *holidaySnow) active(now time.Time, christmas bool) bool {
	if !christmas {
		h.started = time.Time{}
		return false
	}
	if h.started.IsZero() {
		h.started = now
	}
	return now.Sub(h.started)%(30*time.Minute) < 5*time.Minute
}

func regionalWeather(engine *climate.Engine, region uint16, enabled, snow bool) climate.Weather {
	if !enabled {
		return climate.Weather{Kind: climate.Clear}
	}
	if snow && region&0x8000 == 0 && engine.HasRegion(region) {
		return climate.Weather{Kind: climate.Snow, Amount: 10}
	}
	return engine.At(region)
}

// RunEnvironment owns the climate clock and the last delivery per session.
// Keep cycling behind the operator switch. Re-enabling joins the current
// regional weather. The schedule follows server time even with no admin UI.
func RunEnvironment(ctx context.Context, hub *world.Hub, engine *climate.Engine, items StackCatalogue) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var snow holidaySnow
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
			snowing := snow.active(now, mask&1 != 0)
			next := make(map[*gateway.Session]environment, len(sent))
			for _, ent := range allEntitiesAnywhere(hub) {
				if ent.Held || ent.Session == nil {
					continue
				}
				rid, _, _ := regionLocalOf(ent.Zone, ent.Pos)
				w := regionalWeather(engine, rid, cfg.WeatherEnabled, snowing)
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
