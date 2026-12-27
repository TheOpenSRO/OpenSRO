package session

// Round 949 (OURS): the session layer's half of the UI hook
// (internal/uihook, internal/control/ui949.go, docs/protocol/ui_hook.md). A
// client says after its login that it can show the hook (OpHello); the
// server then keeps, per session, the windows and HUD lines a tool put up,
// sends the menu to the client at its world entry and whenever the tool
// changes it, and turns what the player presses (OpReport) into the feed's
// ui_menu, ui_action and ui_closed events -- checked against what the tool
// put up, bounded, and rate-limited.
//
// With no tool nothing is kept and nothing is sent: the menu is empty, no
// window or line exists, and a client's hello changes nothing but a flag.

import (
	"context"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/uihook"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// uiKey is the session's UI state (*uiState).
const uiKey = "session.ui949"

// uiCode is the code of the hook's events: the player did it.
const uiCode = "player"

// uiState is one session's: the version its client speaks, the windows and
// HUD lines up now, and the reports' rate.
type uiState struct {
	menuMu  sync.Mutex // serialize the character lookup and send, never hold mu across a lookup
	hidden  string     // guarded by mu, also checked on a late click
	mu      sync.Mutex
	version int
	windows map[string]uihook.Form
	hud     map[string]uihook.HudLine
	// presses are the reports let through in the last second, oldest first.
	presses []time.Time
	// held is how many reports the rate dropped since the last event.
	held int
}

// uiCreate guards the creation of a session's state.
var uiCreate sync.Mutex

func uiOf(sess *gateway.Session) *uiState {
	if sess == nil {
		return nil
	}
	v, ok := sess.Get(uiKey)
	if !ok {
		return nil
	}
	st, _ := v.(*uiState)
	return st
}

func uiEnsure(sess *gateway.Session) *uiState {
	uiCreate.Lock()
	defer uiCreate.Unlock()
	if st := uiOf(sess); st != nil {
		return st
	}
	st := &uiState{windows: map[string]uihook.Form{}, hud: map[string]uihook.HudLine{}}
	sess.Set(uiKey, st)
	return st
}

// uiVersion is the version sess's client said it speaks, 0 for none.
func uiVersion(sess *gateway.Session) int {
	st := uiOf(sess)
	if st == nil {
		return 0
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.version
}

// uiCapable reports a client that can show the hook.
func uiCapable(sess *gateway.Session) bool { return uiVersion(sess) > 0 }

// uiNow is the hook's clock (tests replace it).
var uiNow = time.Now

// ---- the menu, for everyone --------------------------------------------------

var uiMenu struct {
	available func(*gateway.Session, *uihook.AutoEquip) bool
	mu        sync.Mutex
	entries   []uihook.Entry
}

func uiMenuNow() []uihook.Entry {
	uiMenu.mu.Lock()
	defer uiMenu.mu.Unlock()
	return append([]uihook.Entry(nil), uiMenu.entries...)
}

func uiMenuHas(entry string) bool {
	uiMenu.mu.Lock()
	defer uiMenu.mu.Unlock()
	for _, e := range uiMenu.entries {
		if e.ID == entry {
			return true
		}
	}
	return false
}

// Refresh after a grant only if this character's visible menu changed.
func uiSendMenu(sess *gateway.Session, force bool) {
	st := uiOf(sess)
	if st == nil {
		return
	}
	st.menuMu.Lock()
	defer st.menuMu.Unlock()
	uiMenu.mu.Lock()
	entries := slices.Clone(uiMenu.entries)
	available := uiMenu.available
	uiMenu.mu.Unlock()
	hidden := ""
	for i, entry := range entries {
		if entry.AutoEquip != nil && available != nil && !available(sess, entry.AutoEquip) {
			hidden = entry.ID
			entries = slices.Delete(entries, i, i+1)
			break
		}
	}
	st.mu.Lock()
	changed := st.hidden != hidden
	st.hidden = hidden
	st.mu.Unlock()
	if !force && !changed {
		return
	}
	sendToPeer(sess, &proto.Packet{Opcode: uihook.OpMenu, Data: uihook.EncodeMenu(entries)})
}

// uiAfterEnter is a character's world entry: what an earlier character of
// the session had up is taken down on its client and forgotten (a window
// belongs to the character it was put up for), then the menu, when there is
// one, goes to a client that can show it. With nothing up and no menu,
// nothing is sent.
func uiAfterEnter(sess *gateway.Session) {
	st := uiOf(sess)
	if st == nil {
		return
	}
	st.mu.Lock()
	version := st.version
	var gone []string
	for id := range st.windows {
		gone = append(gone, id)
	}
	var lines []string
	for id := range st.hud {
		lines = append(lines, id)
	}
	st.windows = map[string]uihook.Form{}
	st.hud = map[string]uihook.HudLine{}
	st.presses, st.held = nil, 0
	st.mu.Unlock()
	if version == 0 {
		return
	}
	sort.Strings(gone)
	for _, id := range gone {
		sendToPeer(sess, &proto.Packet{Opcode: uihook.OpClose, Data: uihook.EncodeClose(id)})
	}
	sort.Strings(lines)
	for _, id := range lines {
		sendToPeer(sess, &proto.Packet{Opcode: uihook.OpHud, Data: uihook.EncodeHud(id, nil, uiNow())})
	}
	if entries := uiMenuNow(); len(entries) > 0 {
		uiSendMenu(sess, true)
	}
}

// ---- the client's messages ------------------------------------------------------

// UIHandler answers the hook's two client messages: the hello (OpHello) and
// the reports (OpReport). Both need a logged-in session; a report needs its
// character in the world and a client that said hello.
func UIHandler(hub *world.Hub, logger *slog.Logger) gateway.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		switch p.Opcode {
		case uihook.OpHello:
			uiHello(sess, hub, p.Data, logger)
		case uihook.OpReport:
			uiReport(sess, hub, p.Data, logger)
		}
		return nil
	}
}

func uiHello(sess *gateway.Session, hub *world.Hub, data []byte, logger *slog.Logger) {
	account, ok := AuthenticatedUsername(sess)
	if !ok {
		logger.Debug("ui hello before login ignored", "addr", sess.RemoteAddr())
		return
	}
	v, err := uihook.DecodeHello(data)
	if err != nil {
		logger.Debug("ui hello ignored", "account", account, "err", err)
		return
	}
	if v > uihook.Version {
		v = uihook.Version
	}
	st := uiEnsure(sess)
	st.mu.Lock()
	st.version = v
	st.mu.Unlock()
	logger.Debug("ui hello", "account", account, "version", v)
	// A hello that comes after the world entry: the menu now.
	if hub != nil {
		if _, in := hub.For(sess).EntityBySession(sess.ID()); in {
			if entries := uiMenuNow(); len(entries) > 0 {
				uiSendMenu(sess, true)
			}
		}
	}
}

// uiDrop counts a report the server did not pass on.
func uiDrop(reason string) { metrics.UIReportDropped(reason) }

// allow is the rate: at most ReportsPerSecond reports in any second.
func (st *uiState) allow(now time.Time) bool {
	keep := st.presses[:0]
	for _, t := range st.presses {
		if now.Sub(t) < time.Second {
			keep = append(keep, t)
		}
	}
	st.presses = keep
	if len(st.presses) >= uihook.ReportsPerSecond {
		st.held++
		return false
	}
	st.presses = append(st.presses, now)
	return true
}

func uiReport(sess *gateway.Session, hub *world.Hub, data []byte, logger *slog.Logger) {
	st := uiOf(sess)
	if st == nil || uiVersion(sess) == 0 {
		uiDrop("unsupported")
		return
	}
	if hub == nil {
		return
	}
	e, in := hub.For(sess).EntityBySession(sess.ID())
	if !in {
		uiDrop("not_in_world")
		return
	}
	rep, err := uihook.DecodeReport(data)
	if err != nil {
		uiDrop("unreadable")
		logger.Debug("ui report dropped", "character", e.Name, "err", err)
		return
	}
	ev := events.Event{Code: uiCode, Character: e.Name}
	ev.Account, _ = AuthenticatedUsername(sess)
	ev.AccountID, _ = AuthenticatedAccountID(sess)

	st.mu.Lock()
	// A window the player closed is gone whatever the rate: the server's
	// state follows the screen.
	if rep.Kind == uihook.ReportClosed {
		if _, ok := st.windows[rep.Window]; !ok {
			st.mu.Unlock()
			uiDrop("unknown")
			return
		}
		delete(st.windows, rep.Window)
	}
	if !st.allow(uiNow()) {
		st.mu.Unlock()
		uiDrop("rate")
		return
	}
	switch rep.Kind {
	case uihook.ReportMenu:
		if rep.Entry == st.hidden || !uiMenuHas(rep.Entry) {
			st.mu.Unlock()
			uiDrop("unknown")
			return
		}
		ev.Kind, ev.Entry = events.KindUIMenu, rep.Entry
	case uihook.ReportClosed:
		ev.Kind, ev.Window = events.KindUIClosed, rep.Window
	case uihook.ReportAction:
		form, ok := st.windows[rep.Window]
		if !ok {
			st.mu.Unlock()
			uiDrop("unknown")
			return
		}
		inputs, picks, ok := form.Accept(rep)
		if !ok {
			st.mu.Unlock()
			uiDrop("unknown")
			return
		}
		ev.Kind, ev.Window, ev.Button = events.KindUIAction, rep.Window, rep.Button
		ev.Inputs, ev.Picks = inputs, picks
	}
	ev.Suppressed, st.held = st.held, 0
	st.mu.Unlock()
	events.Publish(ev)
}

// ---- the control API's hooks ---------------------------------------------------

// ControlUI is the control API's UI hook over this process's world.
func ControlUI(hub *world.Hub, deps *gm.Deps) *control.UI {
	return &control.UI{
		SetMenu: func(entries []uihook.Entry) int { return uiSetMenu(hub, deps, entries) },
		Menu:    uiMenuNow,
		Clients: func() int { return uiClients(hub) },
		Window: func(character, id string, doc *uihook.Doc, wire []byte) (control.UIWho, bool, error) {
			return uiWindow(hub, character, id, doc, wire)
		},
		Close: func(character, id string) (control.UIWho, error) { return uiClose(hub, character, id) },
		Hud: func(character, id string, line uihook.HudLine) (control.UIWho, bool, error) {
			return uiHud(hub, character, id, line)
		},
		HudOff: func(character, id string) (control.UIWho, error) { return uiHudOff(hub, character, id) },
		Player: func(character string) (control.UIPlayer, error) { return uiPlayer(hub, character) },
	}
}

func uiSetMenu(hub *world.Hub, deps *gm.Deps, entries []uihook.Entry) int {
	uiMenu.mu.Lock()
	uiMenu.available = func(sess *gateway.Session, policy *uihook.AutoEquip) bool {
		e, ok := hub.For(sess).EntityBySession(sess.ID())
		if !ok || deps == nil {
			return true
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return autoAvailable(ctx, deps, e.CharacterID, policy)
	}
	uiMenu.entries = append([]uihook.Entry(nil), entries...)
	uiMenu.mu.Unlock()
	reached := 0
	for _, e := range allEntitiesAnywhere(hub) {
		if e.Session != nil && uiCapable(e.Session) {
			uiSendMenu(e.Session, true)
			reached++
		}
	}
	return reached
}

func uiClients(hub *world.Hub) int {
	n := 0
	for _, e := range allEntitiesAnywhere(hub) {
		if e.Session != nil && uiCapable(e.Session) {
			n++
		}
	}
	return n
}

// uiFind is a character in the world whose client can show the hook, and
// its state.
func uiFind(hub *world.Hub, character string) (world.Entity, *uiState, control.UIWho, error) {
	e, ok := controlFind(hub, character)
	if !ok {
		return world.Entity{}, nil, control.UIWho{}, control.RefusedAs("not_in_world", "no character named "+character+" is in the world")
	}
	who := control.UIWho{Character: e.Name}
	who.Account, _ = AuthenticatedUsername(e.Session)
	st := uiOf(e.Session)
	if st == nil || uiVersion(e.Session) == 0 {
		return e, nil, who, control.RefusedAs("ui_unsupported", e.Name+"'s client cannot show the UI hook (it never said it can)")
	}
	return e, st, who, nil
}

func uiWindow(hub *world.Hub, character, id string, doc *uihook.Doc, wire []byte) (control.UIWho, bool, error) {
	e, st, who, err := uiFind(hub, character)
	if err != nil {
		return who, false, err
	}
	st.mu.Lock()
	_, replaced := st.windows[id]
	if !replaced && len(st.windows) >= uihook.MaxWindows {
		st.mu.Unlock()
		return who, false, control.OverLimit("limit windows_per_player: " + e.Name + " has " +
			strconv.Itoa(uihook.MaxWindows) + " windows up; close one first")
	}
	st.windows[id] = doc.Form()
	st.mu.Unlock()
	sendToPeer(e.Session, &proto.Packet{Opcode: uihook.OpWindow, Data: uihook.EncodeWindow(id, wire)})
	return who, replaced, nil
}

func uiClose(hub *world.Hub, character, id string) (control.UIWho, error) {
	e, st, who, err := uiFind(hub, character)
	if err != nil {
		return who, err
	}
	st.mu.Lock()
	_, ok := st.windows[id]
	delete(st.windows, id)
	st.mu.Unlock()
	if !ok {
		return who, control.NotFound(e.Name + " has no window " + id)
	}
	sendToPeer(e.Session, &proto.Packet{Opcode: uihook.OpClose, Data: uihook.EncodeClose(id)})
	return who, nil
}

func uiHud(hub *world.Hub, character, id string, line uihook.HudLine) (control.UIWho, bool, error) {
	e, st, who, err := uiFind(hub, character)
	if err != nil {
		return who, false, err
	}
	st.mu.Lock()
	_, replaced := st.hud[id]
	if !replaced && len(st.hud) >= uihook.MaxHudLines {
		st.mu.Unlock()
		return who, false, control.OverLimit("limit hud_lines: " + e.Name + " has " +
			strconv.Itoa(uihook.MaxHudLines) + " HUD lines; remove one first")
	}
	st.hud[id] = line
	st.mu.Unlock()
	sendToPeer(e.Session, &proto.Packet{Opcode: uihook.OpHud, Data: uihook.EncodeHud(id, &line, uiNow())})
	return who, replaced, nil
}

func uiHudOff(hub *world.Hub, character, id string) (control.UIWho, error) {
	e, st, who, err := uiFind(hub, character)
	if err != nil {
		return who, err
	}
	st.mu.Lock()
	_, ok := st.hud[id]
	delete(st.hud, id)
	st.mu.Unlock()
	if !ok {
		return who, control.NotFound(e.Name + " has no HUD line " + id)
	}
	sendToPeer(e.Session, &proto.Packet{Opcode: uihook.OpHud, Data: uihook.EncodeHud(id, nil, uiNow())})
	return who, nil
}

func uiPlayer(hub *world.Hub, character string) (control.UIPlayer, error) {
	e, ok := controlFind(hub, character)
	if !ok {
		return control.UIPlayer{}, control.RefusedAs("not_in_world", "no character named "+character+" is in the world")
	}
	p := control.UIPlayer{Character: e.Name}
	p.Account, _ = AuthenticatedUsername(e.Session)
	st := uiOf(e.Session)
	if st == nil {
		return p, nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	p.Version = st.version
	for id := range st.windows {
		p.Windows = append(p.Windows, id)
	}
	sort.Strings(p.Windows)
	for id, l := range st.hud {
		p.Hud = append(p.Hud, control.UIHudJSON{ID: id, Text: l.Text, Until: l.Until})
	}
	sort.Slice(p.Hud, func(i, j int) bool { return strings.Compare(p.Hud[i].ID, p.Hud[j].ID) < 0 })
	return p, nil
}
