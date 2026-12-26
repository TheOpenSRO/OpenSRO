package control

// Round 1181 (OURS): auto-equip, POST /v1/characters/{name}/autoequip -- the
// game dresses a character in the world in the best Seal gear it may wear.
// The rules are the game's (internal/session/autoequip1181.go); when to call
// it is the tool's. docs/CONTROL_API.md, "Auto-equip".

import (
	"net/http"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
)

// The modes.
const (
	// AutoEquipAll dresses every slot.
	AutoEquipAll = "all"
	// AutoEquipUpgrade changes only pieces an earlier auto-equip gave, and
	// only for better ones.
	AutoEquipUpgrade = "upgrade"
)

// MaxBelowTop bounds below_top (OURS).
const MaxBelowTop = 20

// AutoEquipRequest is one auto-equip: Plus the pieces' plus, Stats their
// white stats in percent of the range, Grade star, moon or sun, BelowTop how
// many degrees under the level cap's highest, ClericRod whether a European
// also gets a cleric rod in the bag.
type AutoEquipRequest struct {
	Character, Mode, Grade string
	Plus, Stats, BelowTop  int
	ClericRod              bool
	Claim                  string
}

// AutoEquipPiece is a piece put on, and the equipment slot it is worn in.
type AutoEquipPiece struct {
	Slot int         `json:"slot"`
	Item events.Item `json:"item"`
}

// AutoEquipResult is what was done: the pieces put on, the ones given or
// upgraded in the bag, and the highest degree the request allowed.
type AutoEquipResult struct {
	Character, Account string
	Degree             int
	Worn               []AutoEquipPiece
	Bag                []events.Item
	Duplicate          bool
}

func (s *Server) routes1181(add func(string, endpoint)) {
	add("/v1/characters/{name}/autoequip", endpoint{http.MethodPost: {"character_autoequip", s.autoEquip}})
}

func (s *Server) autoEquip(c *call) error {
	if _, err := queryOnly(c); err != nil {
		return err
	}
	name, err := pathName(c, "name")
	if err != nil {
		return err
	}
	var req struct {
		Mode      string `json:"mode"`
		Plus      *int   `json:"plus"`
		Stats     *int   `json:"stats"`
		Grade     string `json:"grade"`
		BelowTop  *int   `json:"below_top"`
		ClericRod *bool  `json:"cleric_rod"`
		RequestID string `json:"request_id"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	r := AutoEquipRequest{Character: name, Mode: strings.TrimSpace(req.Mode), Grade: strings.TrimSpace(req.Grade),
		Plus: 5, Stats: 80, BelowTop: 1, ClericRod: true}
	if r.Mode != AutoEquipAll && r.Mode != AutoEquipUpgrade {
		return errBad(`mode: "all" (dress every slot) or "upgrade" (only pieces auto-equip gave)`)
	}
	switch r.Grade {
	case "":
		r.Grade = "star"
	case "star", "moon", "sun":
	default:
		return errBad(`grade: "star", "moon" or "sun"`)
	}
	for _, f := range []struct {
		name string
		from *int
		to   *int
		max  int
	}{{"plus", req.Plus, &r.Plus, 250}, {"stats", req.Stats, &r.Stats, 100}, {"below_top", req.BelowTop, &r.BelowTop, MaxBelowTop}} {
		if f.from == nil {
			continue
		}
		if *f.from < 0 || *f.from > f.max {
			return errBad("%s: 0 to %d", f.name, f.max)
		}
		*f.to = *f.from
	}
	if req.ClericRod != nil {
		r.ClericRod = *req.ClericRod
	}
	if s.writes().AutoEquip == nil {
		return errUnavailable("auto-equip")
	}
	canon := r
	return s.once(c, "autoequip", req.RequestID, canon, func() (any, error) {
		r.Claim = claimKey(c, "autoequip", req.RequestID)
		res, err := s.writes().AutoEquip(c.ctx, r)
		target := "character " + r.Character
		if err != nil {
			s.audit(c, "autoequip", target, nil, nil, err.Error())
			return nil, err
		}
		out := map[string]any{"ok": true, "character": res.Character, "account": res.Account, "mode": r.Mode, "degree": res.Degree,
			"worn": append([]AutoEquipPiece{}, res.Worn...), "bag": append([]events.Item{}, res.Bag...)}
		if req.RequestID != "" {
			out["request_id"] = req.RequestID
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + req.RequestID + " was applied before; nothing was changed"
		}
		// An upgrade that found nothing to do is asked for at every
		// teleport: no audit line for it.
		if len(res.Worn)+len(res.Bag) > 0 {
			s.audit(c, "autoequip", target, nil, out, "")
		}
		return out, nil
	})
}
