package control

// Round 949 (OURS): the UI hook's routes -- a menu every client shows,
// windows and HUD lines for one player (internal/uihook has the document,
// its checks and the wire; internal/session/ui949.go the players' state).
// docs/CONTROL_API.md, "The UI hook". The hook holds no feature: a tool says
// what to show, the feed says what the player pressed (ui_menu, ui_action,
// ui_closed), and with no tool nothing is shown.

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/TheOpenSRO/OpenSRO/server/internal/uihook"
)

// UIWho is the player a UI write reached.
type UIWho struct {
	Character, Account string
}

// UIHudJSON is one HUD line as GET /v1/players/{character}/ui shows it.
type UIHudJSON struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Until *int64 `json:"until"`
}

// UIPlayer is a player's UI state: whether its client can show the hook
// (Version, 0 for none), its windows' ids and its HUD lines.
type UIPlayer struct {
	Character, Account string
	Version            int
	Windows            []string
	Hud                []UIHudJSON
}

// UI is the session layer's half (session.ControlUI). Every write finds the
// character in this process's world: one that is not there is
// RefusedAs("not_in_world"), one whose client never said it can show the
// hook RefusedAs("ui_unsupported"), a window or line past the player's limit
// OverLimit, and a DELETE of an id the player does not have
// NotFound.
type UI struct {
	// SetMenu replaces the menu and sends it to every client in the world
	// that can show it; it answers how many.
	SetMenu func(entries []uihook.Entry) int
	// Menu is the menu now.
	Menu func() []uihook.Entry
	// Clients counts the characters in the world whose client can show the
	// hook.
	Clients func() int
	// Window opens or replaces a window (replaced: it was open).
	Window func(character, id string, doc *uihook.Doc, wire []byte) (who UIWho, replaced bool, err error)
	// Close closes a window the tool opened.
	Close func(character, id string) (UIWho, error)
	// Hud sets a HUD line (replaced: one of that id was there).
	Hud func(character, id string, line uihook.HudLine) (who UIWho, replaced bool, err error)
	// HudOff removes a HUD line.
	HudOff func(character, id string) (UIWho, error)
	// Player is a character's UI state.
	Player func(character string) (UIPlayer, error)
}

func (s *Server) routes949(add func(string, endpoint)) {
	add("/v1/ui/menu", endpoint{http.MethodGet: {"ui_menu_get", s.uiMenuGet}, http.MethodPut: {"ui_menu_put", s.uiMenuPut}})
	add("/v1/players/{character}/ui", endpoint{http.MethodGet: {"ui_player", s.uiPlayer}})
	add("/v1/players/{character}/ui/windows/{id}", endpoint{http.MethodPut: {"ui_window_put", s.uiWindowPut},
		http.MethodDelete: {"ui_window_delete", s.uiWindowDelete}})
	add("/v1/players/{character}/ui/hud/{id}", endpoint{http.MethodPut: {"ui_hud_put", s.uiHudPut},
		http.MethodDelete: {"ui_hud_delete", s.uiHudDelete}})
}

func (s *Server) ui() (*UI, error) {
	if s.deps.UI == nil || s.deps.UI.Menu == nil {
		return nil, errUnavailable("the UI hook")
	}
	return s.deps.UI, nil
}

// OverLimit is a 400 over_limit: a player's windows or HUD lines are at their
// limit (text names the limit, "limit windows_per_player: ...").
func OverLimit(text string) error { return &apiError{http.StatusBadRequest, "over_limit", text} }

// uiErr is a uihook refusal as the API answers it: a limit is 400
// over_limit naming it, anything else 400 bad_request.
func uiErr(err error) error {
	var le *uihook.LimitError
	if errors.As(err, &le) {
		return &apiError{http.StatusBadRequest, "over_limit", le.Error()}
	}
	return errBad("%s", err.Error())
}

// uiTarget is the {character} and, when the path has one, the {id}.
func uiTarget(c *call, withID bool) (character, id string, err error) {
	character, err = pathName(c, "character")
	if err != nil {
		return "", "", err
	}
	if withID {
		id = c.r.PathValue("id")
		if err := uihook.CheckID("id", id); err != nil {
			return "", "", uiErr(err)
		}
	}
	return character, id, nil
}

// uiAudit is the UI writes' audit line: DEBUG, as the reads', because a tool
// that keeps a window or a counter up to date writes many. The text is
// never logged; its length is.
func (s *Server) uiAudit(c *call, what, target string, attrs ...any) {
	s.log.Debug("control API ui", append([]any{"who", c.who.Name, "what", what, "target", target}, attrs...)...)
}

func (s *Server) uiRefused(c *call, what, target string, err error) error {
	s.uiAudit(c, what, target, "result", "refused", "reason", err.Error())
	return err
}

// ---- the menu ----------------------------------------------------------------

func (s *Server) uiMenuGet(c *call) error {
	ui, err := s.ui()
	if err != nil {
		return err
	}
	entries := ui.Menu()
	if entries == nil {
		entries = []uihook.Entry{}
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"entries": entries, "clients": s.uiClients(), "auto_equip_visibility": true})
	return nil
}

func (s *Server) uiMenuPut(c *call) error {
	ui, err := s.ui()
	if err != nil {
		return err
	}
	var req struct {
		Entries *[]uihook.Entry `json:"entries"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if req.Entries == nil {
		return errBad("entries: required (an empty list takes the menu away)")
	}
	if err := uihook.CheckMenu(*req.Entries); err != nil {
		return s.uiRefused(c, "menu", "", uiErr(err))
	}
	seenGear := false
	for _, entry := range *req.Entries {
		if g := entry.AutoEquip; g != nil {
			if seenGear {
				return errBad("only one auto_equip entry is allowed")
			}
			seenGear = true
			if (g.Grade != "star" && g.Grade != "moon" && g.Grade != "sun") || g.BelowTop < 0 || g.BelowTop > MaxBelowTop || g.Plus < 0 || g.Plus > 250 {
				return errBad("invalid auto_equip grade, below_top or plus")
			}
		}
	}
	entries := append([]uihook.Entry{}, (*req.Entries)...)
	reached := ui.SetMenu(entries)
	s.uiAudit(c, "menu", "", "entries", len(entries), "reached", reached, "result", "ok")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "entries": entries, "reached": reached})
	return nil
}

func (s *Server) uiClients() int {
	if s.deps.UI == nil || s.deps.UI.Clients == nil {
		return 0
	}
	return s.deps.UI.Clients()
}

// ---- one player ------------------------------------------------------------------

func (s *Server) uiPlayer(c *call) error {
	ui, err := s.ui()
	if err != nil {
		return err
	}
	character, _, err := uiTarget(c, false)
	if err != nil {
		return err
	}
	p, err := ui.Player(character)
	if err != nil {
		return err
	}
	if p.Windows == nil {
		p.Windows = []string{}
	}
	if p.Hud == nil {
		p.Hud = []UIHudJSON{}
	}
	writeJSON(c.w, http.StatusOK, map[string]any{"character": p.Character, "account": p.Account,
		"ui": p.Version > 0, "version": p.Version, "windows": p.Windows, "hud": p.Hud})
	return nil
}

func (s *Server) uiWindowPut(c *call) error {
	ui, err := s.ui()
	if err != nil {
		return err
	}
	character, id, err := uiTarget(c, true)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(c.r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &apiError{http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("the body is over %d bytes", MaxBody)}
		}
		return errBad("the body: %v", err)
	}
	target := "character " + character
	doc, wire, err := uihook.ParseDocument(raw)
	if err != nil {
		return s.uiRefused(c, "window", target, uiErr(err))
	}
	who, replaced, err := ui.Window(character, id, doc, wire)
	if err != nil {
		return s.uiRefused(c, "window", target, err)
	}
	s.uiAudit(c, "window", "character "+who.Character, "window", id, "bytes", len(wire), "replaced", replaced, "result", "ok")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "character": who.Character, "account": who.Account,
		"window": id, "replaced": replaced, "bytes": len(wire)})
	return nil
}

func (s *Server) uiWindowDelete(c *call) error {
	ui, err := s.ui()
	if err != nil {
		return err
	}
	character, id, err := uiTarget(c, true)
	if err != nil {
		return err
	}
	who, err := ui.Close(character, id)
	if err != nil {
		return s.uiRefused(c, "window close", "character "+character, err)
	}
	s.uiAudit(c, "window close", "character "+who.Character, "window", id, "result", "ok")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "character": who.Character, "account": who.Account, "window": id})
	return nil
}

// ---- HUD lines ------------------------------------------------------------------

func (s *Server) uiHudPut(c *call) error {
	ui, err := s.ui()
	if err != nil {
		return err
	}
	character, id, err := uiTarget(c, true)
	if err != nil {
		return err
	}
	var line uihook.HudLine
	if err := c.decode(&line); err != nil {
		return err
	}
	target := "character " + character
	if err := uihook.CheckHud(line, s.deps.Now()); err != nil {
		return s.uiRefused(c, "hud", target, uiErr(err))
	}
	who, replaced, err := ui.Hud(character, id, line)
	if err != nil {
		return s.uiRefused(c, "hud", target, err)
	}
	s.uiAudit(c, "hud", "character "+who.Character, "hud", id, "chars", len([]rune(line.Text)), "countdown", line.Until != nil,
		"replaced", replaced, "result", "ok")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "character": who.Character, "account": who.Account,
		"hud": id, "replaced": replaced})
	return nil
}

func (s *Server) uiHudDelete(c *call) error {
	ui, err := s.ui()
	if err != nil {
		return err
	}
	character, id, err := uiTarget(c, true)
	if err != nil {
		return err
	}
	who, err := ui.HudOff(character, id)
	if err != nil {
		return s.uiRefused(c, "hud remove", "character "+character, err)
	}
	s.uiAudit(c, "hud remove", "character "+who.Character, "hud", id, "result", "ok")
	writeJSON(c.w, http.StatusOK, map[string]any{"ok": true, "character": who.Character, "account": who.Account, "hud": id})
	return nil
}

// ---- capabilities ------------------------------------------------------------------

// UICapability is GET /v1/capabilities' "ui" (round 949): the document's
// version, its block kinds, the limits by name, and how many characters in
// the world have a client that can show the hook.
type UICapability struct {
	Version int            `json:"version"`
	Kinds   []string       `json:"kinds"`
	Limits  map[string]int `json:"limits"`
	Clients int            `json:"clients"`
}

func (s *Server) uiCapability() UICapability {
	return UICapability{Version: uihook.Version, Kinds: append([]string{}, uihook.Kinds...), Limits: uihook.Limits(),
		Clients: s.uiClients()}
}
