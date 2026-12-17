// Package climate advances one shared weather cycle per climate profile.
// The world ticker owns the engine. All regions of a profile see the same
// transition, even when nobody is in the region.
package climate

import (
	"math/rand/v2"
	"time"
)

const (
	Clear byte = 1
	Rain  byte = 2
	Snow  byte = 3
)

type Weather struct{ Kind, Amount byte }

type profile struct {
	initial                   Weather
	interval                  time.Duration
	duration, variance        int
	snow, snowVar, snowChance int
	rain, rainVar, rainChance int
}

type cycle struct {
	profile
	current, target       Weather
	next, expires, stepAt time.Time
	step                  int
}

type Engine struct {
	cycles  map[int]*cycle
	regions map[uint16]*cycle
	random  func() int
}

func New() *Engine {
	return &Engine{cycles: make(map[int]*cycle), regions: make(map[uint16]*cycle), random: func() int { return rand.IntN(32768) }}
}

func (e *Engine) At(region uint16) Weather {
	if c := e.regions[region]; c != nil {
		return c.current
	}
	return Weather{Clear, 0}
}

func (e *Engine) Tick(now time.Time) {
	for _, c := range e.cycles {
		c.advance(now, e.random)
	}
}

// READ 0x656c80, 0x656df0..0x656f30. When the kind changes,
// step the old amount down to zero before building up the new one.
func (c *cycle) aim(now time.Time, w Weather) {
	c.target = w
	delta := int(w.Amount) - int(c.current.Amount)
	if w.Kind != c.current.Kind {
		delta = int(w.Amount) + int(c.current.Amount)
	}
	c.step = max(1, max(delta, -delta)/10)
	c.stepAt = now.Add(3 * time.Second)
}

func (c *cycle) advance(now time.Time, random func() int) {
	if c.interval == 0 {
		return
	}
	if c.current != c.target {
		if now.Before(c.stepAt) {
			return
		}
		c.stepAt = now.Add(3 * time.Second)
		a, b := int(c.current.Amount), int(c.target.Amount)
		if c.current.Kind != c.target.Kind {
			a = max(0, a-c.step)
			if a == 0 {
				c.current.Kind = c.target.Kind
			}
		} else {
			a = min(a+c.step, max(a-c.step, b))
		}
		c.current.Amount = byte(a)
		return
	}
	if !c.expires.IsZero() {
		if now.Before(c.expires) {
			return
		}
		c.expires = time.Time{}
		c.aim(now, c.initial)
		return
	}
	if now.Before(c.next) {
		return
	}
	// READ 0x656ba0. Roll once on first update (OURS), then on the
	// profile's cadence. The 15-bit draw also bounds duration jitter.
	c.next = now.Add(c.interval)
	roll := 1 + random()%100
	var w Weather
	switch {
	case roll <= c.snowChance:
		w = Weather{Snow, byte(c.snow + random()%(c.snowVar+1))}
	case roll <= c.snowChance+c.rainChance:
		w = Weather{Rain, byte(c.rain + random()%(c.rainVar+1))}
	default:
		w = Weather{Clear, byte(150 + random()%51)}
	}
	c.expires = now.Add(time.Duration(c.duration+random()%(c.variance+1)) * time.Millisecond)
	c.aim(now, w)
}

// HasRegion reports whether weather data covers this location.
func (e *Engine) HasRegion(region uint16) bool { return e.regions[region] != nil }
