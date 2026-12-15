package control

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

func settingsNow() settings.Settings { return settings.Get() }

// settingsAnswer is GET's and PATCH's body: every field, the names with an
// override, and whether changes outlive a restart.
func (s *Server) settingsAnswer(extra map[string]any) map[string]any {
	out := map[string]any{
		"settings":   settings.Get().Fields(),
		"overrides":  s.state.Overrides(),
		"persistent": s.state.Path() != "",
	}
	maps.Copy(out, extra)
	return out
}

func (s *Server) getSettings(c *call) error {
	writeJSON(c.w, http.StatusOK, s.settingsAnswer(nil))
	return nil
}

// patchSettings changes fields live: {"name": value, ...}; null drops the
// override and puts the boot value back. The registry validates the whole
// result: a refused value changes nothing and answers 400 with the reason.
func (s *Server) patchSettings(c *call) error {
	var patch map[string]json.RawMessage
	if err := c.decode(&patch); err != nil {
		return err
	}
	if len(patch) == 0 {
		return errBad("give at least one setting, e.g. {\"exp_rate\": 2}")
	}
	names := slices.Sorted(maps.Keys(patch))
	before, after, err := s.state.Patch(patch)
	if err != nil {
		if errors.Is(err, settings.ErrUnknownField) || !isWriteErr(err) {
			s.audit(c, "settings", "", patch, nil, err.Error())
			c.result = "refused"
			return errBad("%v", err)
		}
		return err
	}
	b, a := map[string]any{}, map[string]any{}
	var changed []string
	for _, n := range names {
		bv, _ := before.Field(n)
		av, _ := after.Field(n)
		b[n], a[n] = bv, av
		// DeepEqual: a list (round 913) is a slice, which != cannot compare.
		if !reflect.DeepEqual(bv, av) {
			changed = append(changed, n)
		}
	}
	s.audit(c, "settings", "", b, a, "")
	if changed == nil {
		changed = []string{}
	}
	writeJSON(c.w, http.StatusOK, s.settingsAnswer(map[string]any{"changed": changed}))
	return nil
}

// isWriteErr reports an error from writing the state file (a 500), not from
// the values (a 400).
func isWriteErr(err error) bool {
	var we *stateWriteError
	return errors.As(err, &we)
}
