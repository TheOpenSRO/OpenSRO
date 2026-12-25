package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Fixed arrays keep published Settings snapshots comparable and immutable.
// Order is also the wire order for the world presentation message.
var seasonNames = [...]string{"christmas", "halloween", "summer", "obt", "newyear"}
var buttonNames = [...]string{"macro", "chest", "server_menu", "quests", "letters"}

type Decoration struct {
	Set   string `json:"set"`
	Mode  string `json:"mode"`
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}
type Seasons [len(seasonNames)]Decoration
type Buttons [len(buttonNames)]byte

func (d Decoration) window() (time.Time, time.Time, error) {
	if d.Mode != "scheduled" && d.Start == "" && d.End == "" {
		return time.Time{}, time.Time{}, nil
	}
	a, err := time.Parse(time.RFC3339, d.Start)
	b, err2 := time.Parse(time.RFC3339, d.End)
	if err != nil || err2 != nil || !a.Before(b) {
		return a, b, fmt.Errorf("%s needs RFC3339 start and end with start before end", d.Set)
	}
	return a, b, nil
}

func (s Seasons) validate() error {
	seen := map[string]bool{}
	for _, d := range s {
		if d == (Decoration{}) {
			continue
		}
		known := false
		for _, name := range seasonNames {
			if name == d.Set {
				known = true
			}
		}
		if !known || seen[d.Set] {
			return fmt.Errorf("unknown or duplicate decoration set %q", d.Set)
		}
		seen[d.Set] = true
		switch d.Mode {
		case "on", "off", "scheduled":
		default:
			return fmt.Errorf("invalid mode for %s", d.Set)
		}
		if _, _, err := d.window(); err != nil {
			return err
		}
	}
	return nil
}

// SeasonBit is the bit of the set name in a mask, 0 for an unknown one.
func SeasonBit(name string) byte {
	for i, n := range seasonNames {
		if n == name {
			return 1 << i
		}
	}
	return 0
}

// Mask is evaluated on the server. Windows include start and exclude end.
func (s Seasons) Mask(now time.Time) byte {
	var mask byte
	for _, d := range s {
		if d.Mode != "on" {
			if d.Mode != "scheduled" {
				continue
			}
			a, b, _ := d.window()
			if now.Before(a) || !now.Before(b) {
				continue
			}
		}
		for i, name := range seasonNames {
			if d.Set == name {
				mask |= 1 << i
			}
		}
	}
	return mask
}

func (b Buttons) validate() error {
	var taken [13]bool
	for _, slot := range b {
		if slot == 0 || slot > 12 || taken[slot] {
			return errors.New("minimap buttons require distinct slots from 1 to 12")
		}
		taken[slot] = true
	}
	return nil
}

var seasonsField = field{"seasonal_decorations", func(s *Settings) any {
	ds := []Decoration{}
	for _, d := range s.SeasonalDecorations {
		if d.Set != "" {
			ds = append(ds, d)
		}
	}
	return ds
}, func(s *Settings, raw json.RawMessage) error {
	var ds []Decoration
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ds); err != nil {
		return err
	}
	if ds == nil || dec.More() || len(ds) > len(seasonNames) {
		return fmt.Errorf("expected an array of up to %d decoration sets", len(seasonNames))
	}
	var next Seasons
	for i, d := range ds {
		if d.Set == "" {
			return errors.New("missing decoration set")
		}
		next[i] = d
	}
	if err := next.validate(); err != nil {
		return err
	}
	s.SeasonalDecorations = next
	return nil
}}

var buttonsField = field{"minimap_buttons", func(s *Settings) any {
	m := make(map[string]int, len(buttonNames))
	for i, name := range buttonNames {
		m[name] = int(s.MinimapButtons[i])
	}
	return m
}, func(s *Settings, raw json.RawMessage) error {
	var m map[string]byte
	if err := decodeStrict(raw, &m); err != nil {
		return err
	}
	if len(m) != len(buttonNames) {
		return errors.New("expected all five minimap buttons")
	}
	var next Buttons
	for i, name := range buttonNames {
		next[i] = m[name]
	}
	if err := next.validate(); err != nil {
		return err
	}
	s.MinimapButtons = next
	return nil
}}
