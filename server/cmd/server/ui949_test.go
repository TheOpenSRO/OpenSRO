package main

// Round 949: the UI hook through the real binary -- the client's hello after
// its login, nothing on the wire before a tool writes, the menu to the
// client that can show it only, a window and a press into the feed.

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/uihook"
)

// enterUI949 is enter with the hook's hello sent after the login.
func (c *client906) enterUI949(user string) {
	c.t.Helper()
	if lr := c.login(user, true); !lr.OK {
		c.t.Fatalf("%s: login %+v", c.name, lr)
	}
	c.send(uihook.OpHello, uihook.EncodeHello(uihook.Version))
	kit := session.LobbyRequest{Action: session.LobbyCreate, Name: c.name, RefObjID: 1909, Scale: 0x22,
		Chest: 3643, Legs: 3644, Feet: 3645, Weapon: 3632}
	c.send(session.OpLobby, kit.Encode())
	c.wait("the lobby result", op906(session.OpLobbyResult))
	c.send(session.OpStart, (&session.StartRequest{Name: c.name}).Encode())
	if er, err := session.DecodeEnterWorldResult(c.wait("the world entry", op906(session.OpEnterWorldResult)).Data); err != nil || !er.OK {
		c.t.Fatalf("%s: enter %+v %v", c.name, er, err)
	}
	c.wait("the self id", op906(session.OpSelfID))
	c.send(session.OpReadyToPlay, nil)
}

func hookPacket949(p *proto.Packet) bool {
	return p.Opcode >= uihook.OpHello && p.Opcode <= uihook.OpReport
}

func TestUI949RealServer(t *testing.T) {
	s := startServer906(t, t.TempDir())
	a := dial906(t, s.gw, "Aria949")
	a.enterUI949("aria949")
	b := dial906(t, s.gw, "Bram949")
	b.enter("bram949", true)
	waitPlayers906(t, s, 2)

	// No tool, nothing: neither client gets a hook packet.
	for _, c := range []*client906{a, b} {
		if p := c.waitFor("no hook packet", 500*time.Millisecond, true, hookPacket949); p != nil {
			t.Fatalf("%s got 0x%04x with no tool", c.name, p.Opcode)
		}
	}
	m := s.must("GET", "/v1/capabilities", "")
	if ui := m["ui"].(map[string]any); ui["clients"] != 1.0 || m["routes"].(map[string]any)["ui.write"] != true {
		t.Fatalf("capabilities %v", m)
	}
	for _, p := range s.must("GET", "/v1/players", "")["players"].([]any) {
		pl := p.(map[string]any)
		if pl["ui"] != (pl["name"] == "Aria949") {
			t.Fatalf("players %v", pl)
		}
	}

	m = s.must("PUT", "/v1/ui/menu", `{"entries":[{"id":"events","label":"Events"}]}`)
	if m["reached"] != 1.0 {
		t.Fatalf("menu %v", m)
	}
	a.wait("the menu", op906(uihook.OpMenu))
	if p := b.waitFor("no menu", 500*time.Millisecond, true, hookPacket949); p != nil {
		t.Fatalf("Bram got 0x%04x", p.Opcode)
	}
	if code, m := s.call("PUT", "/v1/players/Bram949/ui/windows/w", `{"title":"t","blocks":[{"kind":"text","text":"x"}]}`); code != 409 ||
		m["error"].(map[string]any)["code"] != "ui_unsupported" {
		t.Fatalf("Bram's window %d %v", code, m)
	}
	s.must("PUT", "/v1/players/Aria949/ui/windows/w", `{"title":"Events","blocks":[{"kind":"input","id":"note"},`+
		`{"kind":"buttons","buttons":[{"id":"join","label":"Join"}]}]}`)
	a.wait("the window", op906(uihook.OpWindow))
	a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportAction, Window: "w", Button: "join",
		Inputs: map[string]string{"note": "see you"}}))
	a.send(uihook.OpReport, uihook.EncodeReport(uihook.Report{Kind: uihook.ReportMenu, Entry: "events"}))
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var action, menu map[string]any
		for _, e := range s.must("GET", "/v1/events?after=0", "")["events"].([]any) {
			ev := e.(map[string]any)
			switch ev["kind"] {
			case "ui_action":
				action = ev
			case "ui_menu":
				menu = ev
			}
		}
		if action != nil && menu != nil {
			if action["character"] != "Aria949" || action["account"] != "aria949" || action["window"] != "w" ||
				action["button"] != "join" || action["inputs"].(map[string]any)["note"] != "see you" || menu["entry"] != "events" {
				t.Fatalf("events %v %v", action, menu)
			}
			break
		}
		if time.Now().After(end) {
			t.Fatal("no ui_action and ui_menu in the feed")
		}
	}
}
