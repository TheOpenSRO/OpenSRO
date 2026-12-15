package control

// The control API's runtime state (round 906): the settings it overrides and
// the notice schedule, and, with -control-state-file, the file that keeps
// them across restarts.
//
// Precedence, highest first: an override (set through PATCH /v1/settings,
// kept in the state file), then the flag, then its OPENSRO_* variable, then
// the default. The server fills the registry from its flags first; the
// state file's overrides are applied over that at boot. A PATCH with null
// for a name drops its override and puts the boot value back.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/announce"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// StateVersion is the state file's format.
const StateVersion = 1

// stateFile is the file's JSON.
type stateFile struct {
	Version  int                        `json:"version"`
	Settings map[string]json.RawMessage `json:"settings"`
	Schedule []announce.Entry           `json:"schedule"`
}

// State holds the overrides over the boot settings and writes them, with the
// schedule, to the state file when there is one.
type State struct {
	mu   sync.Mutex
	path string
	// base is the registry as the flags made it, before any override.
	base     settings.Settings
	over     map[string]json.RawMessage
	schedule *announce.Schedule
	// loaded is the schedule read back from the file, for LoadSchedule.
	loaded []announce.Entry
}

// OpenState reads the state file at path ("" none, a missing file is
// empty), applies its setting overrides over the registry as the flags left
// it, and returns the state. A file that cannot be read, or an override the
// registry refuses, is an error: the server stops with it, as it does for a
// bad flag.
func OpenState(path string) (*State, error) {
	st := &State{path: path, base: settings.Get(), over: map[string]json.RawMessage{}}
	if path == "" {
		return st, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, fmt.Errorf("control state file: %w", err)
	}
	var f stateFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("control state file %s: %w", path, err)
	}
	if f.Version != StateVersion {
		return nil, fmt.Errorf("control state file %s: version %d, want %d", path, f.Version, StateVersion)
	}
	for k, v := range f.Settings {
		st.over[k] = v
	}
	s, err := st.effective(st.over)
	if err != nil {
		return nil, fmt.Errorf("control state file %s: %w", path, err)
	}
	if err := settings.Set(s); err != nil {
		return nil, fmt.Errorf("control state file %s: %w", path, err)
	}
	st.loaded = f.Schedule
	return st, nil
}

// effective is base with over applied, validated.
func (st *State) effective(over map[string]json.RawMessage) (settings.Settings, error) {
	s := st.base
	if err := settings.Apply(&s, over); err != nil {
		return settings.Settings{}, err
	}
	if err := s.Validate(); err != nil {
		return settings.Settings{}, err
	}
	return s, nil
}

// Path is the state file, "" when changes are runtime-only.
func (st *State) Path() string { return st.path }

// Overrides are the names with an override, sorted; empty, not nil (the
// answer's JSON shows [], not null).
func (st *State) Overrides() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return append([]string{}, slices.Sorted(maps.Keys(st.over))...)
}

// AttachSchedule gives the state its schedule and loads what the file held
// into it. It returns the entries the schedule could not take.
func (st *State) AttachSchedule(s *announce.Schedule) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.schedule = s
	err := s.Load(st.loaded)
	st.loaded = nil
	return err
}

// Patch applies a PATCH body: name -> value sets an override, name -> null
// drops one. The new settings are validated as a whole and, when there is a
// state file, written before they go live; nothing changes on any error. It
// returns the settings before and after.
func (st *State) Patch(patch map[string]json.RawMessage) (before, after settings.Settings, err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	over := maps.Clone(st.over)
	for k, v := range patch {
		if _, known := settings.Default().Field(k); !known {
			return before, after, fmt.Errorf("%w %q", settings.ErrUnknownField, k)
		}
		if string(bytes.TrimSpace(v)) == "null" {
			delete(over, k)
			continue
		}
		over[k] = v
	}
	next, err := st.effective(over)
	if err != nil {
		return before, after, err
	}
	if err := st.writeLocked(over); err != nil {
		return before, after, err
	}
	before = settings.Get()
	if err := settings.Set(next); err != nil {
		return before, after, err
	}
	st.over = over
	return before, next, nil
}

// Persist writes the state file now (after a schedule change); a no-op
// without one.
func (st *State) Persist() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.writeLocked(st.over)
}

// writeLocked writes over and the schedule to the state file atomically: a
// temporary file in the same directory, synced, renamed over the old one,
// mode 0600.
func (st *State) writeLocked(over map[string]json.RawMessage) error {
	if st.path == "" {
		return nil
	}
	if err := st.write(over); err != nil {
		return &stateWriteError{err}
	}
	return nil
}

// stateWriteError is a failure to write the state file: the server's fault
// (a 500), not the request's.
type stateWriteError struct{ err error }

func (e *stateWriteError) Error() string { return e.err.Error() }
func (e *stateWriteError) Unwrap() error { return e.err }

func (st *State) write(over map[string]json.RawMessage) error {
	f := stateFile{Version: StateVersion, Settings: over, Schedule: []announce.Entry{}}
	if f.Settings == nil {
		f.Settings = map[string]json.RawMessage{}
	}
	if st.schedule != nil {
		f.Schedule = st.schedule.Entries()
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("control state file: %w", err)
	}
	b = append(b, '\n')
	return writeAtomic(st.path, b)
}

func writeAtomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("control state file: %w", err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("control state file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(b); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("control state file: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return fmt.Errorf("control state file: %w", err)
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}
