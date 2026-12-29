package settings

// The registry's fields by name (round 906, OURS): one table that gives every
// field of Settings a stable snake_case name, a JSON value and a way to set
// it, for the control API (internal/control, docs/CONTROL_API.md) and its
// state file. A field added to Settings needs a row here; TestFieldsCoverSettings
// fails until it has one.
//
// The values are the registry's own: a rate is a multiplier (1 is 1x, the
// flags' percentage divided by 100; 0 for an SP rate is "follow the EXP
// rate"), a delay is whole seconds, a level 0 is "none", a list (round 913)
// an array of its entries. Range checks are Validate's alone: a name here
// only decodes the value's type.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"
)

// field is one row: the name, the value as JSON wants it, and a setter that
// decodes one JSON value into the field.
type field struct {
	name string
	get  func(*Settings) any
	set  func(*Settings, json.RawMessage) error
}

func floatField(name string, p func(*Settings) *float64) field {
	return field{name, func(s *Settings) any { return *p(s) }, func(s *Settings, raw json.RawMessage) error {
		return decodeStrict(raw, p(s))
	}}
}

func intField(name string, p func(*Settings) *int) field {
	return field{name, func(s *Settings) any { return *p(s) }, func(s *Settings, raw json.RawMessage) error {
		return decodeStrict(raw, p(s))
	}}
}

func boolField(name string, p func(*Settings) *bool) field {
	return field{name, func(s *Settings) any { return *p(s) }, func(s *Settings, raw json.RawMessage) error {
		return decodeStrict(raw, p(s))
	}}
}

func stringField(name string, p func(*Settings) *string) field {
	return field{name, func(s *Settings) any { return *p(s) }, func(s *Settings, raw json.RawMessage) error {
		return decodeStrict(raw, p(s))
	}}
}

// secondsField is a time.Duration as whole seconds.
func secondsField(name string, p func(*Settings) *time.Duration) field {
	return field{name, func(s *Settings) any { return int64(*p(s) / time.Second) }, func(s *Settings, raw json.RawMessage) error {
		var n int64
		if err := decodeStrict(raw, &n); err != nil {
			return err
		}
		if n < 0 || n > int64(MaxDelay/time.Second) {
			// Checked here, before the seconds become a Duration that could
			// overflow; the same bound as Validate's.
			return fmt.Errorf("%d seconds: want 0..%d", n, int64(MaxDelay/time.Second))
		}
		*p(s) = time.Duration(n) * time.Second
		return nil
	}}
}

// listField is a List as a JSON array (round 913): its entries, [] when
// empty. Set from an array of strings and whole numbers (an id may be given
// as either), made canonical by mk.
func listField(name string, p func(*Settings) *List, mk func(...string) List) field {
	return field{name, func(s *Settings) any {
		out := p(s).Entries()
		if out == nil {
			out = []string{}
		}
		return out
	}, func(s *Settings, raw json.RawMessage) error {
		var items []json.RawMessage
		if err := decodeStrict(raw, &items); err != nil {
			return fmt.Errorf("want an array of ids, code names or names: %v", err)
		}
		entries := make([]string, 0, len(items))
		for i, it := range items {
			var str string
			if err := decodeStrict(it, &str); err == nil {
				entries = append(entries, str)
				continue
			}
			var n int64
			if err := decodeStrict(it, &n); err != nil || n < 0 {
				return fmt.Errorf("entry %d (%s): want a string or a whole number", i, bytes.TrimSpace(it))
			}
			entries = append(entries, strconv.FormatInt(n, 10))
		}
		*p(s) = mk(entries...)
		return nil
	}}
}

// rulesField is the scoped rules (round 934) as a JSON array of rule
// objects, [] when empty; set from such an array (ParseRules), made
// canonical.
func rulesField(name string, p func(*Settings) *Rules) field {
	return field{name, func(s *Settings) any {
		out := p(s).List()
		if out == nil {
			out = []Rule{}
		}
		return out
	}, func(s *Settings, raw json.RawMessage) error {
		r, err := ParseRules(raw)
		if err != nil {
			return err
		}
		*p(s) = r
		return nil
	}}
}

// decodeStrict reads exactly one JSON value of v's type: a number for an int
// must be whole, null is refused.
func decodeStrict(raw json.RawMessage, v any) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errors.New("null is not a value")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("more than one value")
	}
	return nil
}

var fields = []field{
	boolField("durability_enabled", func(s *Settings) *bool { return &s.DurabilityEnabled }),
	boolField("weather_enabled", func(s *Settings) *bool { return &s.WeatherEnabled }), seasonsField, buttonsField, stacksField,
	floatField("exp_rate", func(s *Settings) *float64 { return &s.Rates.Exp }),
	floatField("party_exp_rate", func(s *Settings) *float64 { return &s.Rates.PartyExp }),
	floatField("sp_rate", func(s *Settings) *float64 { return &s.Rates.SP }),
	floatField("party_sp_rate", func(s *Settings) *float64 { return &s.Rates.PartySP }),
	floatField("drop_item_rate", func(s *Settings) *float64 { return &s.Rates.DropItem }),
	floatField("gold_rate", func(s *Settings) *float64 { return &s.Rates.Gold }),
	floatField("hwan_gain_factor", func(s *Settings) *float64 { return &s.Rates.HwanGain }),
	intField("max_players", func(s *Settings) *int { return &s.MaxPlayers }),
	boolField("inspection", func(s *Settings) *bool { return &s.Inspection }),
	intField("max_users_per_ip", func(s *Settings) *int { return &s.MaxUsersPerIP }),
	intField("global_chat_min_level", func(s *Settings) *int { return &s.GlobalChatMinLevel }),
	intField("exchange_min_level", func(s *Settings) *int { return &s.ExchangeMinLevel }),
	intField("stall_min_level", func(s *Settings) *int { return &s.StallMinLevel }),
	intField("party_match_min_level", func(s *Settings) *int { return &s.PartyMatchMinLevel }),
	intField("party_create_min_level", func(s *Settings) *int { return &s.PartyCreateMinLevel }),
	secondsField("global_chat_delay_seconds", func(s *Settings) *time.Duration { return &s.GlobalChatDelay }),
	secondsField("exchange_delay_seconds", func(s *Settings) *time.Duration { return &s.ExchangeDelay }),
	secondsField("stall_delay_seconds", func(s *Settings) *time.Duration { return &s.StallDelay }),
	intField("logout_seconds", func(s *Settings) *int { return &s.LogoutSeconds }),
	intField("logout_trade_seconds", func(s *Settings) *int { return &s.LogoutTradeSeconds }),
	intField("max_plus", func(s *Settings) *int { return &s.MaxPlus }),
	intField("level_cap", func(s *Settings) *int { return &s.LevelCap }),
	stringField("welcome_text", func(s *Settings) *string { return &s.WelcomeText }),
	stringField("welcome_as", func(s *Settings) *string { return &s.WelcomeAs }),
	stringField("bot_policy", func(s *Settings) *string { return &s.BotPolicy }),
	intField("max_bots_per_ip", func(s *Settings) *int { return &s.MaxBotsPerIP }),
	listField("blocked_skills", func(s *Settings) *List { return &s.BlockedSkills }, RefList),
	listField("blocked_items", func(s *Settings) *List { return &s.BlockedItems }, RefList),
	listField("blocked_jobs", func(s *Settings) *List { return &s.BlockedJobs }, JobList),
	intField("max_jobs_per_ip", func(s *Settings) *int { return &s.MaxJobsPerIP }),
	intField("max_jobs_per_device", func(s *Settings) *int { return &s.MaxJobsPerDevice }),
	listField("control_disabled_routes", func(s *Settings) *List { return &s.ControlDisabledRoutes }, RouteList),
	listField("control_enabled_routes", func(s *Settings) *List { return &s.ControlEnabledRoutes }, RouteList),
	rulesField("rules", func(s *Settings) *Rules { return &s.Rules }),
	boolField("new_player_gifts", func(s *Settings) *bool { return &s.NewPlayerGifts }),
	intField("new_account_silk", func(s *Settings) *int { return &s.NewAccountSilk }),
	intField("new_character_gold", func(s *Settings) *int { return &s.NewCharacterGold }),
	listField("new_character_items", func(s *Settings) *List { return &s.NewCharacterItems }, GiftList),
	stringField("server_name", func(s *Settings) *string { return &s.ServerName }),
}

var fieldByName = func() map[string]field {
	m := make(map[string]field, len(fields))
	for _, f := range fields {
		m[f.name] = f
	}
	return m
}()

// FieldNames lists every field's name, in the table's order.
func FieldNames() []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = f.name
	}
	return out
}

// Fields is s as name -> value, every field.
func (s Settings) Fields() map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		out[f.name] = f.get(&s)
	}
	return out
}

// Field is one field's value by name.
func (s Settings) Field(name string) (any, bool) {
	f, ok := fieldByName[name]
	if !ok {
		return nil, false
	}
	return f.get(&s), true
}

// ErrUnknownField is Apply's answer for a name the table does not have.
var ErrUnknownField = errors.New("unknown setting")

// Apply sets each named field of s from its JSON value, in name order, and
// reports every name it could not read (an unknown name, a value of the
// wrong type). It does not validate the ranges: Set does.
func Apply(s *Settings, values map[string]json.RawMessage) error {
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names)
	var errs []error
	for _, n := range names {
		f, ok := fieldByName[n]
		if !ok {
			errs = append(errs, fmt.Errorf("%w %q", ErrUnknownField, n))
			continue
		}
		if err := f.set(s, values[n]); err != nil {
			errs = append(errs, fmt.Errorf("%s: %v", n, err))
		}
	}
	return errors.Join(errs...)
}
