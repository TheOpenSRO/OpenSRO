package session

// Round 906: the session layer's half of the control API -- the welcome on
// entering the world, the per-IP limit read live, the player list and the
// logged-in devices. NEGATIVE: before round 906 nobody is greeted, and the
// per-IP limit is the startup copy whatever the registry says.

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// The welcome reaches each arriving character alone, as a notice line with
// its own name; none when the text is empty.
func TestControl906Welcome(t *testing.T) {
	t.Cleanup(settings.Reset)
	if _, err := settings.Update(func(s *settings.Settings) { s.WelcomeText = "Welcome to the server, {name}!" }); err != nil {
		t.Fatal(err)
	}
	w := newChatWorld(t)
	for c, name := range map[*chatClient]string{w.a: "Aria", w.b: "Bram", w.c: "Cato"} {
		if u := c.update(); *u != (ChatUpdate{Type: ChatNotice, Message: "Welcome to the server, " + name + "!"}) {
			t.Fatalf("%s heard %+v", name, u)
		}
	}
	// Only its own: the next line any of them hears is a real one.
	w.b.say(ChatAll, 1, "", "hello")
	if u := w.a.update(); u.Type != ChatAll || u.Message != "hello" {
		t.Fatalf("Aria heard %+v after her welcome", u)
	}
}

// The per-IP limit is read on each login when PerIPLimit is set: lowered,
// the next login from the address is refused [2,8]; lifted, let in.
func TestControl906PerIPLimitLive(t *testing.T) {
	f := newLogin788(t, LoginRules{MaxPerIP: 5})
	limit := 0
	f.svc.PerIPLimit = func() int { return limit }
	if out := f.login("alice", "pw", gateway.NewTestSession(1), "10.0.0.1"); !out.Ack.OK {
		t.Fatalf("alice %s", ackHex(out))
	}
	limit = 1
	if out := f.login("bob", "pw", gateway.NewTestSession(2), "10.0.0.1"); ackHex(out) != "0208" {
		t.Fatalf("bob under the live limit 1: %s (the startup copy says 5)", ackHex(out))
	}
	limit = 0
	if out := f.login("bob", "pw", gateway.NewTestSession(3), "10.0.0.1"); !out.Ack.OK {
		t.Fatalf("bob with the limit off: %s", ackHex(out))
	}
}

// The player list: every character in the world, by name, with its account,
// level, address and device ("-": a client that sent none).
func TestControl906Players(t *testing.T) {
	w := newChatWorld(t)
	ps := ControlPlayers(w.hub, nil)
	if len(ps) != 3 || ps[0].Name != "Aria" || ps[1].Name != "Bram" || ps[2].Name != "Cato" {
		t.Fatalf("%+v", ps)
	}
	if p := ps[0]; p.Account != "alice" || p.AccountID != 1 || p.IP != "127.0.0.1" || p.Device != "-" || p.Zone == "" {
		t.Fatalf("Aria %+v", p)
	}
	if chars, accs := ControlCounts(w.hub, nil); chars != 3 || accs != 0 {
		t.Fatalf("counts %d %d", chars, accs)
	}
}

// The logged-in table: when each login came in and with which device; the
// devices by a tag's prefix; a device's owner.
func TestControl906OnlineDevices(t *testing.T) {
	f := newLogin788(t, LoginRules{})
	if out := f.loginDev("alice", "pw", gateway.NewTestSession(1), dev905A); !out.Ack.OK {
		t.Fatal(ackHex(out))
	}
	if out := f.loginDev("bob", "pw", gateway.NewTestSession(2), dev905A); !out.Ack.OK {
		t.Fatal(ackHex(out))
	}
	if out := f.loginDev("gm", "pw", gateway.NewTestSession(3), device.ID{}); !out.Ack.OK {
		t.Fatal(ackHex(out))
	}
	info, ok := f.svc.Online.Info(1)
	if !ok || info.Device != dev905A || info.Since.IsZero() {
		t.Fatalf("alice %+v %v", info, ok)
	}
	if got := f.svc.Online.DevicesWithPrefix(dev905A.Hex()[:8]); len(got) != 1 || got[0] != dev905A {
		t.Fatalf("by prefix %v", got)
	}
	if got := f.svc.Online.DevicesWithPrefix(dev905B.Hex()[:12]); len(got) != 0 {
		t.Fatalf("B is not online: %v", got)
	}
	if name, acc, ok := ControlDeviceOwner(nil, f.svc.Online)(dev905A); !ok || acc != 1 || name != "" {
		t.Fatalf("owner %q %d %v", name, acc, ok)
	}
}
