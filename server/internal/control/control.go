// Package control is the server's live control API (round 906, OURS):
// HTTP/JSON on a loopback address, a bearer token from a file, versioned
// paths under /v1. Status, the settings registry (read and changed live),
// the online players, notices (now, scheduled, the welcome), kick, mute and
// bans. It is a generic server feature any operator's tool can use; the
// server depends on no tool. docs/CONTROL_API.md is its reference.
//
// The API holds no rule of its own: a mute, a ban, a kick or a notice goes
// through the GM console's own code (internal/gm: Block, ChatBan, DeviceBan,
// KickCharacter, NoticeText ...), a setting through the registry's
// validation (internal/settings), so the API and the console refuse the
// same things with the same words.
//
// No TLS: it listens on loopback only unless -control-allow-remote is set,
// and is meant for a tool on the same machine.
package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/announce"
	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// Limits (OURS).
const (
	// MaxBody is the largest request body read.
	MaxBody = 64 << 10
	// RequestTimeout bounds the work one request does (its store calls).
	RequestTimeout = 10 * time.Second
	// MaxEventsWait is the longest long poll GET /v1/events takes (?wait=,
	// in seconds; round 908).
	MaxEventsWait = 30
	// DefaultEventsLimit and MaxEventsLimit bound ?limit=.
	DefaultEventsLimit = 100
	MaxEventsLimit     = 1000
)

// Player is one character in the world, as GET /v1/players lists it.
type Player struct {
	Name        string `json:"name"`
	Account     string `json:"account"`
	AccountID   int64  `json:"account_id"`
	CharacterID int64  `json:"character_id"`
	Level       int    `json:"level"`
	// Zone is the named town the character stands in (the nearest town's
	// area in the open world), a dungeon's label, or "other" -- the
	// opensro_players_online_by_zone label.
	Zone string `json:"zone"`
	// Region is the 16-bit region id the character stands in, 0 when its
	// zone has none.
	Region int     `json:"region"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	// Local is where it stands as PATCH /v1/characters/{name}'s position
	// takes it (round 927, worldmap.LocalOf); null inside an instance.
	Local *worldmap.Local `json:"local"`
	IP    string          `json:"ip"`
	// Device is the login's device tag (12 hex characters, round 905), "-"
	// when its client sent none.
	Device string `json:"device"`
	// Bot is the kind of bot the character's client declared and the server
	// accepted (round 907: external, beside-client or builtin); absent when
	// its bot state is off. Only what the client declared.
	Bot string `json:"bot,omitempty"`
	// ConnectedSince is when the account logged in.
	ConnectedSince *time.Time `json:"connected_since,omitempty"`
	// Round 931 (fields931.go): the title's hwan level (0 none), the job
	// suit worn (trader, thief, hunter or none), the PvP state (neutral,
	// assaulter or murderer) and a berserk running now.
	HwanLevel int    `json:"hwan_level"`
	JobSuit   string `json:"job_suit"`
	PKState   string `json:"pk_state"`
	Berserk   bool   `json:"berserk"`
	// UI (round 949, ui949.go) is whether the character's client can show
	// the UI hook's menu, windows and HUD lines.
	UI bool `json:"ui"`
}

// Deps is what the API reaches the server through. Every field but GM may
// be nil, which answers that endpoint 503.
type Deps struct {
	// GM is the console's rules and stores: kick, block, chat ban, device
	// ban, and the account, punishment and device-ban stores the ban list
	// reads.
	GM *gm.Deps
	// Version is the server's build version.
	Version string
	// Started is when the server started.
	Started time.Time
	// Counts are the characters in the world and the accounts logged in now.
	Counts func() (characters, accounts int)
	// Players lists the characters in the world.
	Players func() []Player
	// BotsOnline is how many sessions have a declared bot on now (round
	// 907); nil leaves bots_online out of the status.
	BotsOnline func() int
	// Broadcast sends a notice to every character and says how many it
	// reached (session.BroadcastNotice).
	Broadcast func(text string) int
	// OnlineDevices lists the distinct device ids logged in now whose hex
	// starts with prefix.
	OnlineDevices func(prefix string) []device.ID
	// DeviceOwner is an account logged in with dev and its in-world
	// character's name ("" when at character select).
	DeviceOwner func(dev device.ID) (charName string, accountID int64, ok bool)
	// Schedule is the notice schedule.
	Schedule *announce.Schedule
	// Events is the event feed GET /v1/events reads (round 908,
	// events.Default).
	Events *events.Log
	// Now is the clock (nil time.Now).
	Now func() time.Time

	// Round 921 (grants921.go). Message sends one line to one player in the
	// world (session.ControlMessage); ServerName is a whisper's default
	// sender. SilkChanged tells an account in the world its new balances
	// (0x3154 then 0x3153) and says whether it was there. GiveItem puts an
	// item in a character's bag (session.ControlGiveItem). nil answers 503
	// (SilkChanged nil: the balance is still changed, and shown at the next
	// world entry).
	Message func(ctx context.Context, m MessageRequest) (MessageResult, error)
	// ServerName is the whisper's default sender; nil (round 936) reads the
	// live setting server_name.
	ServerName  func() string
	SilkChanged func(accountID int64, ch gm.SilkChange) bool
	GiveItem    func(ctx context.Context, r ItemRequest) (ItemResult, error)

	// Reads are the read routes' stores and the live hook (round 923,
	// reads.go); nil turns those routes off.
	Reads *Reads
	// Writes are the write routes' game hooks (round 924, writes924.go);
	// nil, or a nil hook, turns its routes off (503, capabilities false).
	Writes *Writes
	// Regions are the region reads' game side (round 936, regions936.go);
	// nil turns them off.
	Regions *Regions
	// UI is the UI hook's game side (round 949, ui949.go); nil turns its
	// routes off.
	UI *UI
}

// Config is the listener's.
type Config struct {
	// Addr is host:port; CheckAddr has passed it.
	Addr   string
	Tokens []Token
	Logger *slog.Logger
}

// Server is the API.
type Server struct {
	cfg   Config
	deps  Deps
	state *State
	log   *slog.Logger
	mux   *http.ServeMux
	// done ends with the listener's context: a long poll returns then.
	done <-chan struct{}
	// idem keeps the grants' first answers by request_id (round 921).
	idem idemCache
}

// New builds the API over deps and state (OpenState).
func New(cfg Config, deps Deps, state *State) (*Server, error) {
	if len(cfg.Tokens) == 0 {
		return nil, errors.New("control: no token")
	}
	if state == nil {
		state = &State{over: map[string]json.RawMessage{}}
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	s := &Server{cfg: cfg, deps: deps, state: state, log: cfg.Logger, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}

// endpoint is one path's methods, each with its metrics label.
type endpoint map[string]struct {
	name string
	h    func(*call) error
}

func (s *Server) routes() {
	add := func(path string, e endpoint) {
		s.mux.Handle(path, s.serve(e))
	}
	add("/v1/status", endpoint{http.MethodGet: {"status", s.status}})
	add("/v1/settings", endpoint{http.MethodGet: {"settings_get", s.getSettings}, http.MethodPatch: {"settings_patch", s.patchSettings}})
	add("/v1/players", endpoint{http.MethodGet: {"players", s.players}})
	add("/v1/notice", endpoint{http.MethodPost: {"notice", s.notice}})
	add("/v1/notices/schedule", endpoint{http.MethodGet: {"schedule_get", s.getSchedule},
		http.MethodPost: {"schedule_add", s.addSchedule}, http.MethodPut: {"schedule_put", s.putSchedule}})
	add("/v1/notices/schedule/", endpoint{http.MethodDelete: {"schedule_delete", s.deleteSchedule}})
	add("/v1/kick", endpoint{http.MethodPost: {"kick", s.kick}})
	add("/v1/mute", endpoint{http.MethodPost: {"mute", s.mute}, http.MethodDelete: {"unmute", s.unmute}})
	add("/v1/unmute", endpoint{http.MethodPost: {"unmute", s.unmute}})
	add("/v1/ban", endpoint{http.MethodPost: {"ban", s.ban}, http.MethodDelete: {"unban", s.unban}})
	add("/v1/unban", endpoint{http.MethodPost: {"unban", s.unban}})
	add("/v1/bans", endpoint{http.MethodGet: {"bans", s.bans}})
	add("/v1/events", endpoint{http.MethodGet: {"events", s.events}})
	add("/v1/message", endpoint{http.MethodPost: {"message", s.message}})
	add("/v1/silk", endpoint{http.MethodPost: {"silk", s.silk}})
	add("/v1/items", endpoint{http.MethodPost: {"items", s.items}})
	s.routesAll(add)
	s.mux.Handle("/", s.serve(nil))
}

// endpointsByPath collects a round's endpoints by path, so a path that one
// round reads and another writes is registered once with every method.
type endpointsByPath map[string]endpoint

func (s *Server) routesAll(add func(string, endpoint)) {
	all := endpointsByPath{}
	merge := func(path string, e endpoint) {
		if all[path] == nil {
			all[path] = endpoint{}
		}
		for m, h := range e {
			all[path][m] = h
		}
	}
	s.routes923(merge)
	s.routes924(merge)
	s.routes936(merge)
	s.routes949(merge)
	s.routes1181(merge)
	for path, e := range all {
		add(path, e)
	}
}

// Handler is the API's http.Handler (tests serve it on httptest).
func (s *Server) Handler() http.Handler { return s.mux }

// Serve listens on the configured address until ctx ends.
func (s *Server) Serve(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.ServeListener(ctx, ln)
}

// ServeListener serves on ln until ctx ends.
func (s *Server) ServeListener(ctx context.Context, ln net.Listener) error {
	s.done = ctx.Done()
	srv := &http.Server{
		Handler:           s.mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    8 << 10,
		ErrorLog:          slog.NewLogLogger(s.log.Handler(), slog.LevelWarn),
	}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	s.log.Info("control API listening (round 906; docs/CONTROL_API.md)", "addr", ln.Addr().String(), "tokens", len(s.cfg.Tokens),
		"state_file", s.state.Path())
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// call is one authenticated request.
type call struct {
	w    http.ResponseWriter
	r    *http.Request
	ctx  context.Context
	who  Token
	name string // the endpoint's metrics label
	// result is the metrics result the handler settled on.
	result string
}

// apiError is an error with its HTTP status and code.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string { return e.message }

func errBad(format string, a ...any) error {
	return &apiError{http.StatusBadRequest, "bad_request", fmt.Sprintf(format, a...)}
}

func errRefused(text string) error { return &apiError{http.StatusConflict, "refused", text} }

func errUnavailable(what string) error {
	return &apiError{http.StatusServiceUnavailable, "unavailable", what + " is not available on this server"}
}

func errNotFound(text string) error { return &apiError{http.StatusNotFound, "not_found", text} }

func (s *Server) serve(e endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		c := &call{w: w, r: r, name: "unknown"}
		defer func() {
			if v := recover(); v != nil {
				metrics.Panic("control")
				s.log.Error("control API handler panicked", "path", r.URL.Path, "panic", v, "stack", string(debug.Stack()))
				writeError(w, &apiError{http.StatusInternalServerError, "internal", "internal error"})
				metrics.ControlRequest(c.name, "error")
			}
		}()
		tok, ok := match(s.cfg.Tokens, bearer(r.Header.Get("Authorization")))
		if !ok {
			// Before the routing: an unauthenticated caller learns nothing
			// about the paths. The token presented is never logged.
			w.Header().Set("WWW-Authenticate", `Bearer realm="opensro-control"`)
			writeError(w, &apiError{http.StatusUnauthorized, "unauthorized", "a valid bearer token is required"})
			metrics.ControlRequest("unknown", "unauthorized")
			s.log.Warn("control API: refused, no valid token", "remote", r.RemoteAddr, "method", r.Method, "path", r.URL.Path)
			return
		}
		c.who = tok
		// An optional group the operator turned off (round 923,
		// capabilities.go) answers 403, whatever the method; round 924: a
		// path's writing method answers for its own group.
		if g := groupFor(r.Method, r.Pattern); g != nil && groupDisabled(g.name) {
			writeError(w, disabledRoute(g.name).(*apiError))
			metrics.ControlRequest(g.name, "disabled")
			return
		}
		if e == nil {
			writeError(w, &apiError{http.StatusNotFound, "not_found", "no such endpoint: " + r.URL.Path})
			metrics.ControlRequest("unknown", "not_found")
			return
		}
		m, ok := e[r.Method]
		if !ok {
			allow := make([]string, 0, len(e))
			for k := range e {
				allow = append(allow, k)
			}
			w.Header().Set("Allow", strings.Join(allow, ", "))
			writeError(w, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", r.Method + " is not allowed on " + r.URL.Path})
			metrics.ControlRequest("unknown", "method_not_allowed")
			return
		}
		c.name = m.name
		ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
		defer cancel()
		c.ctx = ctx
		r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
		err := m.h(c)
		result := c.result
		if err != nil {
			var ae *apiError
			if !errors.As(err, &ae) {
				s.log.Warn("control API: request failed", "who", tok.Name, "endpoint", m.name, "err", err)
				ae = &apiError{http.StatusInternalServerError, "internal", err.Error()}
			}
			writeError(w, ae)
			if result == "" {
				switch {
				case ae.status == http.StatusConflict:
					result = "refused"
				case ae.status == http.StatusNotFound:
					result = "not_found"
				case ae.status < 500:
					result = "bad_request"
				default:
					result = "error"
				}
			}
		}
		if result == "" {
			result = "ok"
		}
		metrics.ControlRequest(m.name, result)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, e *apiError) {
	writeJSON(w, e.status, map[string]any{"error": map[string]string{"code": e.code, "message": e.message}})
}

// decode reads the body as exactly one JSON object into v, unknown fields
// refused.
func (c *call) decode(v any) error {
	dec := json.NewDecoder(c.r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &apiError{http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("the body is over %d bytes", MaxBody)}
		}
		if errors.Is(err, io.EOF) {
			return errBad("the body must be a JSON object")
		}
		return errBad("the body: %v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errBad("the body must hold one JSON object")
	}
	return nil
}

// audit is the one INFO line a mutating call writes: who (the token's name),
// what, the target, before and after (as compact JSON), and the result.
func (s *Server) audit(c *call, what, target string, before, after any, refused string) {
	result := "ok"
	if refused != "" {
		result = "refused"
	}
	attrs := []any{"who", c.who.Name, "what", what}
	if target != "" {
		attrs = append(attrs, "target", target)
	}
	attrs = append(attrs, "before", compact(before), "after", compact(after), "result", result)
	if refused != "" {
		attrs = append(attrs, "reason", refused)
	}
	s.log.Info("control API", attrs...)
}

func compact(v any) string {
	if v == nil {
		return "-"
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// executor is the record's name for the token.
func (c *call) executor(what string) gm.Executor {
	return gm.Executor{Name: "control:" + c.who.Name, Note: "control API: " + what + " by token " + c.who.Name}
}

// ---- status ----------------------------------------------------------------

func (s *Server) status(c *call) error {
	now := s.deps.Now()
	set := settingsNow()
	out := map[string]any{
		"api":            "v1",
		"version":        s.deps.Version,
		"started_at":     s.deps.Started.UTC().Format(time.RFC3339),
		"uptime_seconds": int64(now.Sub(s.deps.Started) / time.Second),
		"capacity":       set.MaxPlayers,
		"inspection":     set.Inspection,
		"bot_policy":     set.BotPolicy,
	}
	if s.deps.BotsOnline != nil {
		out["bots_online"] = s.deps.BotsOnline()
	}
	if s.deps.Counts != nil {
		chars, accs := s.deps.Counts()
		out["players_online"] = chars
		out["accounts_online"] = accs
	}
	writeJSON(c.w, http.StatusOK, out)
	return nil
}

// ---- players ---------------------------------------------------------------

func (s *Server) players(c *call) error {
	if s.deps.Players == nil {
		return errUnavailable("the player list")
	}
	ps := s.deps.Players()
	if ps == nil {
		ps = []Player{}
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"count": len(ps), "players": ps})
	return nil
}

// ---- notices ---------------------------------------------------------------

func (s *Server) notice(c *call) error {
	var req struct {
		Text string `json:"text"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	text, err := gm.NoticeText(req.Text)
	if err != nil {
		return errBad("%v", err)
	}
	if s.deps.Broadcast == nil {
		return errUnavailable("the notice")
	}
	n := s.deps.Broadcast(text)
	s.audit(c, "notice", "", nil, map[string]any{"text": text, "reached": n}, "")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "text": text, "reached": n})
	return nil
}

func (s *Server) scheduleOrErr() (*announce.Schedule, error) {
	if s.deps.Schedule == nil {
		return nil, errUnavailable("the notice schedule")
	}
	return s.deps.Schedule, nil
}

func (s *Server) getSchedule(c *call) error {
	sch, err := s.scheduleOrErr()
	if err != nil {
		return err
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"schedule": sch.List()})
	return nil
}

// scheduleEntry is a request's entry: the text trimmed as a notice's is.
type scheduleEntry struct {
	Text         string     `json:"text"`
	EveryMinutes int        `json:"every_minutes"`
	Start        *time.Time `json:"start,omitempty"`
	End          *time.Time `json:"end,omitempty"`
}

func (e scheduleEntry) entry() announce.Entry {
	text, _ := gm.NoticeText(e.Text)
	return announce.Entry{Text: text, EveryMinutes: e.EveryMinutes, Start: e.Start, End: e.End}
}

func (s *Server) addSchedule(c *call) error {
	sch, err := s.scheduleOrErr()
	if err != nil {
		return err
	}
	var req scheduleEntry
	if err := c.decode(&req); err != nil {
		return err
	}
	e, err := sch.Add(req.entry())
	if err != nil {
		return errBad("%v", err)
	}
	if err := s.state.Persist(); err != nil {
		sch.Remove(e.ID)
		return err
	}
	s.audit(c, "schedule add", strconv.Itoa(e.ID), nil, e, "")
	writeJSON(c.w, http.StatusCreated, map[string]any{"ok": true, "entry": e, "schedule": sch.List()})
	return nil
}

func (s *Server) putSchedule(c *call) error {
	sch, err := s.scheduleOrErr()
	if err != nil {
		return err
	}
	var req struct {
		Schedule []scheduleEntry `json:"schedule"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	es := make([]announce.Entry, len(req.Schedule))
	for i, e := range req.Schedule {
		es[i] = e.entry()
	}
	before := sch.Entries()
	after, err := sch.Replace(es)
	if err != nil {
		return errBad("%v", err)
	}
	if err := s.state.Persist(); err != nil {
		_, _ = sch.Replace(before)
		return err
	}
	s.audit(c, "schedule replace", "", before, after, "")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "schedule": sch.List()})
	return nil
}

func (s *Server) deleteSchedule(c *call) error {
	sch, err := s.scheduleOrErr()
	if err != nil {
		return err
	}
	id, err := strconv.Atoi(strings.TrimPrefix(c.r.URL.Path, "/v1/notices/schedule/"))
	if err != nil || id < 1 {
		return errBad("the path must end in an entry's id")
	}
	e, ok := sch.Remove(id)
	if !ok {
		return errNotFound(fmt.Sprintf("no schedule entry %d", id))
	}
	if err := s.state.Persist(); err != nil {
		return err
	}
	s.audit(c, "schedule delete", strconv.Itoa(id), e, nil, "")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "removed": e, "schedule": sch.List()})
	return nil
}

// ---- kick, mute, ban -------------------------------------------------------

// target is a request's one target.
type target struct {
	Character string `json:"character"`
	Account   string `json:"account"`
	Device    string `json:"device"`
}

// name is the console's way of naming the target's account: a character's
// name, or "@account".
func (t target) name() string {
	if t.Account != "" {
		return "@" + t.Account
	}
	return t.Character
}

func (t target) String() string {
	switch {
	case t.Device != "":
		return "device " + t.Device
	case t.Account != "":
		return "account " + t.Account
	}
	return "character " + t.Character
}

// check is one of the kinds the endpoint allows, exactly one given.
func (t target) check(allowDevice bool) error {
	n := 0
	for _, v := range []string{t.Character, t.Account, t.Device} {
		if strings.TrimSpace(v) != "" {
			n++
		}
	}
	want := `"character" or "account"`
	if allowDevice {
		want = `"character", "account" or "device"`
	}
	if t.Device != "" && !allowDevice {
		return errBad("give %s", want)
	}
	if n != 1 {
		return errBad("give exactly one of %s", want)
	}
	if strings.HasPrefix(t.Character, "@") {
		return errBad(`a character name does not start with "@"; name an account as "account"`)
	}
	return nil
}

// length is a request's duration.
type length struct {
	Minutes int  `json:"minutes"`
	Forever bool `json:"forever"`
}

func (l length) get() (gm.Length, error) {
	if l.Forever && l.Minutes != 0 {
		return gm.Length{}, errBad(`give "minutes" or "forever", not both`)
	}
	out := gm.Length{For: time.Duration(l.Minutes) * time.Minute, Forever: l.Forever}
	if l.Minutes < 0 || l.Minutes > int(gm.MaxLength/time.Minute) {
		return gm.Length{}, errBad("minutes %d: want 1..%d, or forever", l.Minutes, int(gm.MaxLength/time.Minute))
	}
	if err := gm.LengthOK(out); err != nil {
		return gm.Length{}, errBad(`give "minutes" (1..%d) or "forever": true`, int(gm.MaxLength/time.Minute))
	}
	return out, nil
}

func (s *Server) gmOrErr() (*gm.Deps, error) {
	if s.deps.GM == nil {
		return nil, errUnavailable("the GM rules")
	}
	return s.deps.GM, nil
}

// outcome answers a console result: 200 with its text, or 409 with the
// refusal; record goes in the answer under key.
func (s *Server) outcome(c *call, what string, t target, res gm.Result, key string, record any) error {
	if res.Refused {
		s.audit(c, what, t.String(), nil, nil, res.Text)
		return errRefused(res.Text)
	}
	s.audit(c, what, t.String(), nil, record, "")
	out := map[string]any{"ok": true, "message": res.Text}
	if key != "" {
		out[key] = record
	}
	writeJSON(c.w, http.StatusOK, out)
	return nil
}

func (s *Server) kick(c *call) error {
	d, err := s.gmOrErr()
	if err != nil {
		return err
	}
	var t target
	if err := c.decode(&t); err != nil {
		return err
	}
	if err := t.check(false); err != nil {
		return err
	}
	var res gm.Result
	if t.Character != "" {
		res = d.KickCharacter(c.executor("kick"), t.Character)
	} else {
		res = d.KickAccount(c.ctx, c.executor("kick"), t.name())
	}
	return s.outcome(c, "kick", t, res, "", nil)
}

func (s *Server) mute(c *call) error {
	d, err := s.gmOrErr()
	if err != nil {
		return err
	}
	var req struct {
		target
		length
		Reason string `json:"reason"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := req.target.check(false); err != nil {
		return err
	}
	l, err := req.length.get()
	if err != nil {
		return err
	}
	res, p := d.ChatBan(c.ctx, c.executor("mute"), req.target.name(), l, req.Reason)
	return s.outcome(c, "mute", req.target, res, "punishment", s.punishmentView(c.ctx, p))
}

func (s *Server) unmute(c *call) error {
	d, err := s.gmOrErr()
	if err != nil {
		return err
	}
	var t target
	if err := c.decode(&t); err != nil {
		return err
	}
	if err := t.check(false); err != nil {
		return err
	}
	return s.outcome(c, "unmute", t, d.ChatUnban(c.ctx, c.executor("unmute"), t.name()), "", nil)
}

func (s *Server) ban(c *call) error {
	d, err := s.gmOrErr()
	if err != nil {
		return err
	}
	var req struct {
		target
		length
		Reason string `json:"reason"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := req.target.check(true); err != nil {
		return err
	}
	l, err := req.length.get()
	if err != nil {
		return err
	}
	if req.Device == "" {
		res, p := d.Block(c.ctx, c.executor("ban"), req.target.name(), l, req.Reason)
		return s.outcome(c, "ban", req.target, res, "punishment", s.punishmentView(c.ctx, p))
	}
	dev, err := s.findDevice(req.Device)
	if err != nil {
		return err
	}
	var charName string
	var accID int64
	if s.deps.DeviceOwner != nil {
		charName, accID, _ = s.deps.DeviceOwner(dev)
	}
	res, b := d.DeviceBan(c.ctx, c.executor("ban"), dev, charName, accID, l, req.Reason)
	return s.outcome(c, "ban", req.target, res, "device_ban", deviceBanView(b))
}

// findDevice is the device a request names: 64 hex characters, or a tag of
// at least 8 that exactly one device logged in now starts with.
func (s *Server) findDevice(text string) (device.ID, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if len(text) == 2*device.Size {
		id, err := device.ParseHex(text)
		if err != nil {
			return device.ID{}, errBad("device: %v", err)
		}
		return id, nil
	}
	if len(text) < 8 || strings.Trim(text, "0123456789abcdef") != "" {
		return device.ID{}, errBad("device: a tag of 8 or more hex characters (GET /v1/players shows 12), or the whole 64")
	}
	if s.deps.OnlineDevices == nil {
		return device.ID{}, errUnavailable("the device list")
	}
	ids := s.deps.OnlineDevices(text)
	switch len(ids) {
	case 0:
		return device.ID{}, errNotFound("no device logged in now starts with " + text + " (an offline device needs its whole 64-character id)")
	case 1:
		return ids[0], nil
	}
	return device.ID{}, errRefused(fmt.Sprintf("%d devices logged in now start with %s: give more of the tag", len(ids), text))
}

func (s *Server) unban(c *call) error {
	d, err := s.gmOrErr()
	if err != nil {
		return err
	}
	var t target
	if err := c.decode(&t); err != nil {
		return err
	}
	if err := t.check(true); err != nil {
		return err
	}
	if t.Device != "" {
		return s.outcome(c, "unban", t, d.DeviceUnban(c.ctx, c.executor("unban"), strings.ToLower(strings.TrimSpace(t.Device))), "", nil)
	}
	return s.outcome(c, "unban", t, d.Unblock(c.ctx, c.executor("unban"), t.name()), "", nil)
}

// ---- events (round 908) ----------------------------------------------------

// events is GET /v1/events?after=<id|latest>&boot=<boot id>&limit=<n>&wait=<s>:
// the feed's events after the reader's place, at once when there are some,
// else after up to wait seconds (the long poll: one request a connection,
// no stream). docs/CONTROL_API.md, "Events".
func (s *Server) events(c *call) error {
	if s.deps.Events == nil {
		return errUnavailable("the event feed")
	}
	q := c.r.URL.Query()
	for k := range q {
		switch k {
		case "after", "boot", "limit", "wait":
		default:
			return errBad("unknown parameter %q: the feed takes after, boot, limit and wait", k)
		}
	}
	after := uint64(0)
	switch v := q.Get("after"); v {
	case "":
	case "latest":
		after = events.Latest
	default:
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil || n == events.Latest {
			return errBad("after: an event id (0 or none for the oldest held), or latest")
		}
		after = n
	}
	boot := q.Get("boot")
	if boot != "" && (len(boot) != 16 || strings.Trim(boot, "0123456789abcdef") != "") {
		return errBad("boot: the 16 hex characters of a page's boot")
	}
	limit := DefaultEventsLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxEventsLimit {
			return errBad("limit: 1..%d", MaxEventsLimit)
		}
		limit = n
	}
	wait := 0
	if v := q.Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > MaxEventsWait {
			return errBad("wait: 0..%d seconds", MaxEventsWait)
		}
		wait = n
	}
	if wait > 0 {
		// The listener's 15 s write timeout would cut a long poll: this
		// answer gets the wait and the usual 15 s on top.
		_ = http.NewResponseController(c.w).SetWriteDeadline(time.Now().Add(time.Duration(wait)*time.Second + 15*time.Second))
	}
	// The request's own context, not c.ctx: RequestTimeout bounds store
	// work, and a wait of up to MaxEventsWait does none.
	p := s.deps.Events.Wait(c.r.Context(), s.done, after, boot, limit, time.Duration(wait)*time.Second)
	writeJSON(c.w, http.StatusOK, p)
	return nil
}

// punishmentJSON is an account punishment as the API shows it.
type punishmentJSON struct {
	Serial    int64      `json:"serial"`
	AccountID int64      `json:"account_id"`
	Account   string     `json:"account,omitempty"`
	Type      string     `json:"type"`
	Reason    string     `json:"reason"`
	Executor  string     `json:"executor"`
	Begin     time.Time  `json:"begin"`
	End       *time.Time `json:"end"`
}

func typeName(t account.PunishmentType) string {
	switch t {
	case account.PunishLogin:
		return "login"
	case account.PunishLoginInspection:
		return "login_inspection"
	case account.PunishTrade:
		return "trade"
	case account.PunishChat:
		return "chat"
	}
	return strconv.Itoa(int(t))
}

func (s *Server) punishmentView(ctx context.Context, p account.Punishment) any {
	if p.Serial == 0 {
		return nil
	}
	v := punishmentJSON{Serial: p.Serial, AccountID: p.AccountID, Type: typeName(p.Type), Reason: p.Guide,
		Executor: p.Executor, Begin: p.BeginAt.UTC()}
	if !p.Infinite() {
		e := p.EndAt.UTC()
		v.End = &e
	}
	if s.deps.GM != nil && s.deps.GM.AccountLookup != nil {
		if acc, err := s.deps.GM.AccountLookup.AccountByID(ctx, p.AccountID); err == nil {
			v.Account = acc.Username
		}
	}
	return v
}

// deviceBanJSON is a device ban as the API shows it: the tag, never the
// whole id.
type deviceBanJSON struct {
	Serial    int64      `json:"serial"`
	Device    string     `json:"device"`
	Character string     `json:"character"`
	Reason    string     `json:"reason"`
	Executor  string     `json:"executor"`
	Begin     time.Time  `json:"begin"`
	End       *time.Time `json:"end"`
}

func deviceBanView(b device.Ban) any {
	if b.Serial == 0 {
		return nil
	}
	v := deviceBanJSON{Serial: b.Serial, Device: b.ID.Tag(), Character: b.Character, Reason: b.Reason, Executor: b.Executor,
		Begin: b.BeginAt.UTC()}
	if !b.Infinite() {
		e := b.EndAt.UTC()
		v.End = &e
	}
	return v
}

func (s *Server) bans(c *call) error {
	d, err := s.gmOrErr()
	if err != nil {
		return err
	}
	now := s.deps.Now()
	accounts := []any{}
	if lister, ok := d.Punishments.(account.PunishmentLister); ok {
		ps, err := lister.AllActivePunishments(c.ctx, now)
		if err != nil {
			return err
		}
		for _, p := range ps {
			accounts = append(accounts, s.punishmentView(c.ctx, p))
		}
	}
	devices := []any{}
	if d.DeviceBans != nil {
		bs, err := d.DeviceBans.ActiveBans(c.ctx, now)
		if err != nil {
			return err
		}
		for _, b := range bs {
			devices = append(devices, deviceBanView(b))
		}
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"accounts": accounts, "devices": devices})
	return nil
}
