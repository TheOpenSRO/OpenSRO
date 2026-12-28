package session

// Round 949: the UI hook's session half over real connections -- the hello,
// the menu at world entry and on change, a window and a HUD line to one
// client, the refusals (not in the world, a client that cannot show it, too
// many), the player's reports into the feed (checked against the window,
// bounded, rate-limited), and nothing at all without a tool.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/uihook"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

type uiWorld949 struct {
	hub     *world.Hub
	a, b, c *chatClient
}

// newUIWorld949: Aria (alice) said hello after her login, then entered;
// Bram (bob) never says hello; Cato (carol) enters, then says hello.
func newUIWorld949(t *testing.T) *uiWorld949 {
	t.Helper()
	ctx := context.Background()
	uiResetMenu949()
	t.Cleanup(func() { uiResetMenu949(); uiNow = time.Now })
	accounts := account.NewMemStore()
	accounts.Add("alice", "pw1")
	accounts.Add("bob", "pw2")
	accounts.Add("carol", "pw3")
	chars := character.NewMemStore()
	chars.Create(ctx, 1, "Aria")
	chars.Create(ctx, 2, "Bram")
	chars.Create(ctx, 3, "Cato")
	w := &uiWorld949{hub: world.NewHub()}
	addr, cleanup := startTestServer(t, gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, w.hub), UIHandler(w.hub, nil)))
	t.Cleanup(cleanup)
	login := func(user, pw, name string, hello bool) *chatClient {
		conn := dialTestServer(t, addr)
		t.Cleanup(func() { conn.Close() })
		c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
		c.send(OpLogin, (&LoginRequest{Username: user, Password: pw}).Encode())
		if lr, err := DecodeLoginResult(c.next(OpLoginResult).Data); err != nil || !lr.OK {
			t.Fatalf("%s login: %v %+v", user, err, lr)
		}
		if hello {
			c.send(uihook.OpHello, uihook.EncodeHello(1))
		}
		c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: name}).Encode())
		if er, err := DecodeEnterWorldResult(c.next(OpEnterWorldResult).Data); err != nil || !er.OK {
			t.Fatalf("%s enter world: %v %+v", name, err, er)
		}
		return c
	}
	w.a = login("alice", "pw1", "Aria", true)
	w.b = login("bob", "pw2", "Bram", false)
	w.c = login("carol", "pw3", "Cato", false)
	return w
}

func uiResetMenu949() {
	uiMenu.mu.Lock()
	uiMenu.entries = nil
	uiMenu.available = nil
	uiMenu.mu.Unlock()
}

// uiOps949 are every hook packet a client gets.
var uiOps949 = []uint16{uihook.OpMenu, uihook.OpWindow, uihook.OpClose, uihook.OpHud}

// noUI asserts c got no hook packet at all within a short window.
func (c *chatClient) noUI() {
	c.t.Helper()
	for {
		c.conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		p, err := proto.Read(c.r, nil, nil)
		if err != nil {
			return
		}
		for _, op := range uiOps949 {
			if p.Opcode == op {
				c.t.Fatalf("unexpected hook packet 0x%04x: % x", op, p.Data)
			}
		}
	}
}

func uiEvents949(place uint64, kind string) []events.Event { return events921(place, kind) }

func uiPlace949() uint64 {
	p, _ := events.Default.Read(events.Latest, "", 1)
	return p.Next
}

func uiCode949(t *testing.T, err error, status int, code string) {
	t.Helper()
	s, c := control.ErrorOf(err)
	if s != status || c != code {
		t.Fatalf("%v: %d %q, want %d %q", err, s, c, status, code)
	}
}

func uiDoc949(t *testing.T, raw string) (*uihook.Doc, []byte) {
	t.Helper()
	d, wire, err := uihook.ParseDocument([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return d, wire
}

const form949 = `{"title":"Rename","blocks":[
 {"kind":"text","text":"Pick a new name."},
 {"kind":"input","id":"name","label":"Name","max":12},
 {"kind":"list","id":"colour","items":["Red","Blue"]},
 {"kind":"table","id":"row","columns":["A","B"],"rows":[["1","2"],["3","4"],["5","6"]],"pick":true},
 {"kind":"buttons","buttons":[{"id":"ok","label":"Rename"},{"id":"no","label":"Cancel"}]}]}`

// With no tool, nothing: no menu, no window, no line -- the hello changes
// nothing a client sees.
func TestUI949NothingWithoutATool(t *testing.T) {
	w := newUIWorld949(t)
	w.a.noUI()
	w.b.noUI()
	w.c.noUI()
	ui := ControlUI(w.hub, nil)
	if ui.Clients() != 1 || len(ui.Menu()) != 0 {
		t.Fatalf("clients %d menu %v", ui.Clients(), ui.Menu())
	}
	p, err := ui.Player("Aria")
	if err != nil || p.Version != 1 || len(p.Windows) != 0 || len(p.Hud) != 0 || p.Account != "alice" {
		t.Fatalf("Aria %+v %v", p, err)
	}
	if p, _ := ui.Player("Bram"); p.Version != 0 {
		t.Fatalf("Bram %+v", p)
	}
	// The players' list says who can show it.
	for _, pl := range ControlPlayers(w.hub, NewOnlineAccounts()) {
		if pl.UI != (pl.Name == "Aria") {
			t.Errorf("%s ui %v", pl.Name, pl.UI)
		}
	}
}

func TestUI949Menu(t *testing.T) {
	w := newUIWorld949(t)
	ui := ControlUI(w.hub, nil)
	menu := []uihook.Entry{{ID: "events", Label: "Events"}, {ID: "rank", Label: "Rankings"}}
	if n := ui.SetMenu(menu); n != 1 {
		t.Fatalf("reached %d", n)
	}
	if p := w.a.next(uihook.OpMenu); !bytes.Equal(p.Data, uihook.EncodeMenu(menu)) {
		t.Fatalf("Aria's menu % x", p.Data)
	}
	w.b.noUI()
	// A hello after the world entry: the menu now.
	w.c.send(uihook.OpHello, uihook.EncodeHello(3))
	if p := w.c.next(uihook.OpMenu); !bytes.Equal(p.Data, uihook.EncodeMenu(menu)) {
		t.Fatalf("Cato's menu % x", p.Data)
	}
	if v := uiVersion(mustSession949(t, w.hub, "Cato")); v != uihook.Version {
		t.Fatalf("a newer client's version is taken as ours: %d", v)
	}
	// A pick of an entry in the menu reaches the feed; one not in it does not.
	place := uiPlace949()
	w.a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportMenu, Entry: "rank"}))
	w.a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportMenu, Entry: "nope"}))
	waitEvents949(t, place, events.KindUIMenu, 1)
	got := uiEvents949(place, events.KindUIMenu)
	if len(got) != 1 || got[0].Entry != "rank" || got[0].Character != "Aria" || got[0].Account != "alice" || got[0].Code != "player" {
		t.Fatalf("ui_menu %+v", got)
	}
	// Bram's client never said hello: his reports are dropped.
	w.b.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportMenu, Entry: "rank"}))
	time.Sleep(200 * time.Millisecond)
	if got := uiEvents949(place, events.KindUIMenu); len(got) != 1 {
		t.Fatalf("Bram's report reached the feed: %+v", got)
	}
	// An empty menu takes it away.
	ui.SetMenu(nil)
	if p := w.a.next(uihook.OpMenu); !bytes.Equal(p.Data, []byte{0}) {
		t.Fatalf("empty menu % x", p.Data)
	}
}

func mustSession949(t *testing.T, hub *world.Hub, name string) *gateway.Session {
	t.Helper()
	e, ok := controlFind(hub, name)
	if !ok {
		t.Fatalf("%s is not in the world", name)
	}
	return e.Session
}

func waitEvents949(t *testing.T, place uint64, kind string, n int) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if len(uiEvents949(place, kind)) >= n {
			return
		}
	}
	t.Fatalf("%d %s events, want %d", len(uiEvents949(place, kind)), kind, n)
}

func TestUI949WindowsAndReports(t *testing.T) {
	w := newUIWorld949(t)
	ui := ControlUI(w.hub, nil)
	d, wire := uiDoc949(t, form949)

	// The refusals.
	_, _, err := ui.Window("Nobody", "w1", d, wire)
	uiCode949(t, err, 409, "not_in_world")
	_, _, err = ui.Window("Bram", "w1", d, wire)
	uiCode949(t, err, 409, "ui_unsupported")
	_, err = ui.Close("Aria", "w1")
	uiCode949(t, err, 404, "not_found")

	who, replaced, err := ui.Window("aria", "w1", d, wire)
	if err != nil || replaced || who.Character != "Aria" || who.Account != "alice" {
		t.Fatalf("window %+v %v %v", who, replaced, err)
	}
	if p := w.a.next(uihook.OpWindow); !bytes.Equal(p.Data, uihook.EncodeWindow("w1", wire)) {
		t.Fatalf("Aria's window % x", p.Data)
	}
	if _, replaced, _ = ui.Window("Aria", "w1", d, wire); !replaced {
		t.Fatal("the second PUT did not replace")
	}
	w.a.next(uihook.OpWindow)
	w.b.noUI()

	// A press: the window's inputs and picks only, cut to their max.
	place := uiPlace949()
	w.a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportAction, Window: "w1", Button: "ok",
		Inputs: map[string]string{"name": "Abcdefghijklmnop\x07", "other": "x"},
		Picks:  map[string]int{"colour": 1, "row": 7, "nope": 0}}))
	// A button the window does not have, a window the player does not have.
	w.a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportAction, Window: "w1", Button: "zzz"}))
	w.a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportAction, Window: "w9", Button: "ok"}))
	w.a.send(uihook.OpReport, []byte{2, 0xff})
	waitEvents949(t, place, events.KindUIAction, 1)
	time.Sleep(150 * time.Millisecond)
	got := uiEvents949(place, events.KindUIAction)
	if len(got) != 1 {
		t.Fatalf("ui_action %+v", got)
	}
	e := got[0]
	if e.Window != "w1" || e.Button != "ok" || e.Character != "Aria" || e.Account != "alice" ||
		len(e.Inputs) != 1 || e.Inputs["name"] != "Abcdefghijkl" || len(e.Picks) != 1 || e.Picks["colour"] != 1 {
		t.Fatalf("ui_action %+v", e)
	}

	// The player closes it: ui_closed, and the window is gone.
	w.a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportClosed, Window: "w1"}))
	waitEvents949(t, place, events.KindUIClosed, 1)
	if p, _ := ui.Player("Aria"); len(p.Windows) != 0 {
		t.Fatalf("closed, still %v", p.Windows)
	}
	_, err = ui.Close("Aria", "w1")
	uiCode949(t, err, 404, "not_found")

	// The tool's DELETE: the close on the wire.
	ui.Window("Aria", "w2", d, wire)
	w.a.next(uihook.OpWindow)
	if _, err := ui.Close("Aria", "w2"); err != nil {
		t.Fatal(err)
	}
	if p := w.a.next(uihook.OpClose); !bytes.Equal(p.Data, uihook.EncodeClose("w2")) {
		t.Fatalf("close % x", p.Data)
	}

	// Eight windows a player; the ninth is refused, a replace is not.
	for i := 0; i < uihook.MaxWindows; i++ {
		if _, _, err := ui.Window("Aria", "n"+itoa949(i), d, wire); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err = ui.Window("Aria", "n9", d, wire)
	uiCode949(t, err, 400, "over_limit")
	if !strings.Contains(err.Error(), "windows_per_player") {
		t.Fatalf("the refusal names no limit: %v", err)
	}
	if _, _, err := ui.Window("Aria", "n3", d, wire); err != nil {
		t.Fatal(err)
	}
	p, _ := ui.Player("Aria")
	if len(p.Windows) != uihook.MaxWindows || p.Windows[0] != "n0" {
		t.Fatalf("windows %v", p.Windows)
	}
}

func itoa949(i int) string { return string(rune('0' + i)) }

func TestUI949RateLimit(t *testing.T) {
	w := newUIWorld949(t)
	ui := ControlUI(w.hub, nil)
	d, wire := uiDoc949(t, form949)
	ui.Window("Aria", "w1", d, wire)
	w.a.next(uihook.OpWindow)
	var now atomic.Int64 // read by the presses still on their way
	now.Store(1_900_000_000)
	uiNow = func() time.Time { return time.Unix(now.Load(), 0) }

	place := uiPlace949()
	press := uihook.EncodeReport(uihook.Report{Kind: uihook.ReportAction, Window: "w1", Button: "ok"})
	for i := 0; i < 8; i++ {
		w.a.send(uihook.OpReport, press)
	}
	waitEvents949(t, place, events.KindUIAction, uihook.ReportsPerSecond)
	time.Sleep(200 * time.Millisecond)
	if got := uiEvents949(place, events.KindUIAction); len(got) != uihook.ReportsPerSecond {
		t.Fatalf("%d presses passed, want %d", len(got), uihook.ReportsPerSecond)
	}
	// A second later the next passes, carrying the three held back.
	now.Add(1)
	w.a.send(uihook.OpReport, press)
	waitEvents949(t, place, events.KindUIAction, uihook.ReportsPerSecond+1)
	got := uiEvents949(place, events.KindUIAction)
	if last := got[len(got)-1]; last.Suppressed != 3 {
		t.Fatalf("suppressed %d, want 3", last.Suppressed)
	}
	// A close passes the rate's drop: the window is gone either way.
	for i := 0; i < uihook.ReportsPerSecond; i++ {
		w.a.send(uihook.OpReport, press)
	}
	waitEvents949(t, place, events.KindUIAction, 2*uihook.ReportsPerSecond)
	w.a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportClosed, Window: "w1"}))
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if p, _ := ui.Player("Aria"); len(p.Windows) == 0 {
			return
		}
	}
	t.Fatal("a rate-dropped close left the window in the state")
}

func TestUI949Hud(t *testing.T) {
	w := newUIWorld949(t)
	ui := ControlUI(w.hub, nil)
	now := time.Unix(1_900_000_000, 0)
	uiNow = func() time.Time { return now }
	until := now.Unix() + 90
	_, _, err := ui.Hud("Bram", "h", uihook.HudLine{Text: "x"})
	uiCode949(t, err, 409, "ui_unsupported")
	if _, replaced, err := ui.Hud("Aria", "event", uihook.HudLine{Text: "Event ends in {time}", Until: &until}); err != nil || replaced {
		t.Fatal(replaced, err)
	}
	p := w.a.next(uihook.OpHud)
	if !bytes.Equal(p.Data, uihook.EncodeHud("event", &uihook.HudLine{Text: "Event ends in {time}", Until: &until}, now)) ||
		p.Data[len(p.Data)-5] != 1 || binary.LittleEndian.Uint32(p.Data[len(p.Data)-4:]) != 90000 {
		t.Fatalf("hud % x", p.Data)
	}
	for i := 1; i < uihook.MaxHudLines; i++ {
		if _, _, err := ui.Hud("Aria", "l"+itoa949(i), uihook.HudLine{Text: "line"}); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err = ui.Hud("Aria", "l9", uihook.HudLine{Text: "line"})
	uiCode949(t, err, 400, "over_limit")
	if _, err := ui.HudOff("Aria", "event"); err != nil {
		t.Fatal(err)
	}
	for {
		p := w.a.next(uihook.OpHud)
		if p.Data[0] == 0 {
			if !bytes.Equal(p.Data, uihook.EncodeHud("event", nil, now)) {
				t.Fatalf("remove % x", p.Data)
			}
			break
		}
	}
	_, err = ui.HudOff("Aria", "event")
	uiCode949(t, err, 404, "not_found")
	pl, _ := ui.Player("Aria")
	if len(pl.Hud) != uihook.MaxHudLines-1 {
		t.Fatalf("hud %+v", pl.Hud)
	}
}

// A character's state is its own: the next world entry of the session
// starts clean and takes down what was up.
func TestUI949NextEntryStartsClean(t *testing.T) {
	w := newUIWorld949(t)
	ui := ControlUI(w.hub, nil)
	d, wire := uiDoc949(t, form949)
	ui.Window("Aria", "w1", d, wire)
	ui.Hud("Aria", "h1", uihook.HudLine{Text: "hi"})
	w.a.next(uihook.OpHud)
	sess := mustSession949(t, w.hub, "Aria")
	uiAfterEnter(sess)
	if p := w.a.next(uihook.OpClose); !bytes.Equal(p.Data, uihook.EncodeClose("w1")) {
		t.Fatalf("close % x", p.Data)
	}
	if p := w.a.next(uihook.OpHud); p.Data[0] != 0 {
		t.Fatalf("hud % x", p.Data)
	}
	if p, _ := ui.Player("Aria"); len(p.Windows)+len(p.Hud) != 0 || p.Version != 1 {
		t.Fatalf("after %+v", p)
	}
}
