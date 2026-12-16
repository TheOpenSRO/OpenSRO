package control

// Round 944 (OURS): round 931's character reads made writable on
// PATCH /v1/characters/{name} (characters.write) -- the title, the murder
// record and its state, the berserk orbs and the buffs. Each field is
// optional, takes round 924's shapes ({"set": n} or {"add": n} for a number)
// and goes the game's own way in the session layer's hook: the title as the
// engine's hwan level update (0x30DF to the view), the counters with their
// own messages and the PvP state as the penalty setter leaves it, the orbs as
// AddHwanCount tells them (0x304E kind 4), a buff ended as the game ends one
// (the buff end to the zone). docs/CONTROL_API.md, "Writes".
//
// The API checks the form here; the bounds and the refusals are the hook's,
// as round 924's are (it knows the tables and the world).

import (
	"encoding/json"
	"strings"
)

// PKChange is PATCH's "pk": the three counters and, with Neutral, the PvP
// state cleared ("state": "neutral").
type PKChange struct {
	Daily   *Change
	Total   *Change
	Penalty *Change
	// Neutral: the murderer or assaulter state ends as the game ends it --
	// the relation map emptied and the penalty at 0 (a positive penalty is
	// the murderer state). A character in the world only.
	Neutral bool
}

// BuffsChange is PATCH's "buffs": the records of the skills in Remove end,
// or every buff (Clear). A character in the world only.
type BuffsChange struct {
	Remove []int64
	Clear  bool
}

// MaxBuffRemove bounds "buffs.remove" (OURS: a book holds far fewer).
const MaxBuffRemove = 64

// fields944 is the request's round-944 part as it comes in.
type fields944 struct {
	HwanLevel   *Change         `json:"hwan_level"`
	CustomTitle *string         `json:"custom_title"`
	PK          json.RawMessage `json:"pk"`
	Berserk     json.RawMessage `json:"berserk"`
	Buffs       json.RawMessage `json:"buffs"`
}

// parsed944 is fields944 checked for form.
type parsed944 struct {
	HwanLevel   *Change
	CustomTitle *string
	PK          *PKChange
	BerserkOrbs *Change
	Buffs       *BuffsChange
}

func (p parsed944) any() bool {
	return p.HwanLevel != nil || p.CustomTitle != nil || p.PK != nil || p.BerserkOrbs != nil || p.Buffs != nil
}

// strict decodes raw into v refusing unknown fields; "" and null are none.
func strict(raw json.RawMessage, v any) (bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	return true, dec.Decode(v)
}

// parse944 checks the round-944 fields' form: one of set and add for each
// number, the state's one word, the buffs' one of remove and clear.
func parse944(f fields944) (parsed944, error) {
	out := parsed944{HwanLevel: f.HwanLevel, CustomTitle: f.CustomTitle}
	if err := f.HwanLevel.check("hwan_level"); err != nil {
		return out, err
	}
	if f.CustomTitle != nil && strings.TrimSpace(*f.CustomTitle) == "" {
		return out, errBad("custom_title: the custom title's text, not empty")
	}
	var pk struct {
		Daily   *Change `json:"daily"`
		Total   *Change `json:"total"`
		Penalty *Change `json:"penalty"`
		State   *string `json:"state"`
	}
	if ok, err := strict(f.PK, &pk); err != nil {
		return out, errBad(`pk: {"daily", "total", "penalty": {"set": n} or {"add": n}, "state": "neutral"}: %v`, err)
	} else if ok {
		for _, c := range []struct {
			name string
			ch   *Change
		}{{"pk.daily", pk.Daily}, {"pk.total", pk.Total}, {"pk.penalty", pk.Penalty}} {
			if err := c.ch.check(c.name); err != nil {
				return out, err
			}
		}
		if pk.State != nil && *pk.State != "neutral" {
			return out, errBad(`pk.state: only "neutral" (the murderer and assaulter states come from the game's own rules)`)
		}
		if pk.Daily == nil && pk.Total == nil && pk.Penalty == nil && pk.State == nil {
			return out, errBad("pk: give at least one of daily, total, penalty and state")
		}
		out.PK = &PKChange{Daily: pk.Daily, Total: pk.Total, Penalty: pk.Penalty, Neutral: pk.State != nil}
	}
	var zerk struct {
		Orbs *Change `json:"orbs"`
	}
	if ok, err := strict(f.Berserk, &zerk); err != nil {
		return out, errBad(`berserk: {"orbs": {"set": n} or {"add": n}}: %v`, err)
	} else if ok {
		if zerk.Orbs == nil {
			return out, errBad(`berserk: give "orbs"`)
		}
		if err := zerk.Orbs.check("berserk.orbs"); err != nil {
			return out, err
		}
		out.BerserkOrbs = zerk.Orbs
	}
	var buffs struct {
		Remove []int64 `json:"remove"`
		Clear  *bool   `json:"clear"`
	}
	if ok, err := strict(f.Buffs, &buffs); err != nil {
		return out, errBad(`buffs: {"remove": [skill_id, ...]} or {"clear": true}: %v`, err)
	} else if ok {
		clear := buffs.Clear != nil && *buffs.Clear
		if (len(buffs.Remove) > 0) == clear || (buffs.Clear != nil && !*buffs.Clear) {
			return out, errBad(`buffs: {"remove": [skill_id, ...]} or {"clear": true}, exactly one`)
		}
		if len(buffs.Remove) > MaxBuffRemove {
			return out, errBad("buffs.remove: at most %d skill ids", MaxBuffRemove)
		}
		seen := map[int64]bool{}
		for _, id := range buffs.Remove {
			if id < 1 {
				return out, errBad("buffs.remove: skill ids are 1 or more (GET /v1/characters/{name} lists the buffs)")
			}
			if seen[id] {
				return out, errBad("buffs.remove: skill %d is named twice", id)
			}
			seen[id] = true
		}
		out.Buffs = &BuffsChange{Remove: buffs.Remove, Clear: clear}
	}
	return out, nil
}
