package session

// Round 905: the device id at login -- the hello, the per-device limit, the
// ban list, an older client without one, and the setting that requires one --
// in LoginService and through the real gateway; and the GM console's device
// commands. NEGATIVE: before round 905 a 0x000B is ignored, every login is
// "device -" and nothing here is refused.

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Synthetic ids (the derivation of two made-up tokens).
var (
	dev905A = device.FromToken("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	dev905B = device.FromToken("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
)

// The log sink is monsterai_test.go's lockedBuffer.

func (f *login788Fixture) loginDev(user, pw string, sess *gateway.Session, dev device.ID) LoginOutcome {
	return f.svc.Login(context.Background(), LoginAttempt{Username: user, Password: pw, Session: sess, Device: dev})
}

// The per-device limit: [2,8] and closed once MaxPerDevice accounts are in
// with the id, labelled device_limit; other ids and a login without one are
// not counted; 0 is off.
func TestDevice905Limit(t *testing.T) {
	f := newLogin788(t, LoginRules{MaxPerDevice: 1})
	if out := f.loginDev("alice", "pw", gateway.NewTestSession(1), dev905A); !out.Ack.OK {
		t.Fatalf("alice: %s", ackHex(out))
	}
	out := f.loginDev("bob", "pw", gateway.NewTestSession(2), dev905A)
	if ackHex(out) != "0208" || !out.Close || out.why != resultDeviceLimit {
		t.Fatalf("bob on alice's device: %s close=%v why=%q", ackHex(out), out.Close, out.why)
	}
	if got := LegacyReason(out); got != "too many accounts are connected from this PC" {
		t.Fatalf("legacy reason %q", got)
	}
	if out := f.loginDev("bob", "pw", gateway.NewTestSession(3), dev905B); !out.Ack.OK {
		t.Fatalf("bob on another device: %s", ackHex(out))
	}
	// Without an id: an unknown device, never counted.
	if out := f.loginDev("gm", "pw", gateway.NewTestSession(4), device.ID{}); !out.Ack.OK {
		t.Fatalf("gm without a device: %s", ackHex(out))
	}
	if got, ok := f.svc.Online.Device(1); !ok || got != dev905A {
		t.Fatalf("alice's device %v %v", got, ok)
	}
	if _, ok := f.svc.Online.Device(3); ok {
		t.Fatal("gm has a device")
	}
	if on := f.svc.Online.OnDevice(dev905A); len(on) != 1 || on[0] != 1 {
		t.Fatalf("on A: %v", on)
	}
}

// A banned device: [2,2,1, reason, end] and closed, before the password is
// looked at (a wrong one is not counted), labelled device_banned; a forever
// ban shows begin + 100 years; a lifted one lets the device in.
func TestDevice905Ban(t *testing.T) {
	f := newLogin788(t, LoginRules{})
	bans := device.NewMemStore()
	f.svc.Devices = bans
	ctx := context.Background()
	if _, err := bans.AddBan(ctx, device.Ban{ID: dev905A, Reason: "bots", Executor: "gm", BeginAt: f.now, EndAt: f.now.Add(10 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	wantBlock := "020201" + "0400" + hex.EncodeToString([]byte("bots")) +
		"ea07" + "0a00" + "0f00" + "0c00" + "0a00" + "0000" + "00000000"
	out := f.loginDev("alice", "wrong", nil, dev905A)
	if ackHex(out) != wantBlock || !out.Close || out.why != resultDeviceBanned {
		t.Fatalf("banned device: %s close=%v why=%q\nwant %s", ackHex(out), out.Close, out.why, wantBlock)
	}
	if got := LegacyReason(out); got != "this PC is blocked: bots (until 2026-10-15 12:10:00)" {
		t.Fatalf("legacy reason %q", got)
	}
	// The wrong password was never counted.
	if out := f.login("alice", "wrong", nil, ""); out.Ack.UsedAttempts != 1 {
		t.Fatalf("the banned device's wrong password counted: used %d", out.Ack.UsedAttempts)
	}
	if out := f.loginDev("alice", "pw", gateway.NewTestSession(1), dev905B); !out.Ack.OK {
		t.Fatalf("another device: %s", ackHex(out))
	}
	if n, _ := bans.EndBans(ctx, dev905A, f.now); n != 1 {
		t.Fatalf("lifted %d", n)
	}
	if out := f.loginDev("bob", "pw", gateway.NewTestSession(2), dev905A); !out.Ack.OK {
		t.Fatalf("after the lift: %s", ackHex(out))
	}
	if _, err := bans.AddBan(ctx, device.Ban{ID: dev905B, Executor: "gm", BeginAt: f.now}); err != nil {
		t.Fatal(err)
	}
	out = f.loginDev("gm", "pw", nil, dev905B)
	if out.Ack.BlockReason != DefaultDeviceBanReason || out.Ack.BlockEnd.Year() != 2126 {
		t.Fatalf("forever ban: %q %v", out.Ack.BlockReason, out.Ack.BlockEnd)
	}
}

// -require-device-id: a login without an id is [2,6] and closed, labelled
// device_required, before the password; with one it is let in.
func TestDevice905Require(t *testing.T) {
	f := newLogin788(t, LoginRules{RequireDevice: true})
	out := f.loginDev("alice", "pw", nil, device.ID{})
	if ackHex(out) != "0206" || !out.Close || out.why != resultDeviceRequired {
		t.Fatalf("no device: %s close=%v why=%q", ackHex(out), out.Close, out.why)
	}
	if got := LegacyReason(out); !strings.Contains(got, "newer client") {
		t.Fatalf("legacy reason %q", got)
	}
	if out := f.loginDev("alice", "pw", gateway.NewTestSession(1), dev905A); !out.Ack.OK {
		t.Fatalf("with a device: %s", ackHex(out))
	}
}

// startDevice905 serves svc on a real gateway: the hello, both logins, the
// gateway's OnDisconnect freeing the account.
func startDevice905(t *testing.T, svc *LoginService, logger *slog.Logger) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	srv := &gateway.Server{Addr: addr, Logger: logger,
		Handle:       gateway.Chain(DeviceHelloHandler(logger), LoginHandlerFor(svc), GatewayLoginHandler(svc)),
		OnDisconnect: svc.SessionEnded}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ListenAndServe(ctx)
	return addr
}

type wire905 struct {
	t *testing.T
	c net.Conn
	r *bufio.Reader
}

func dial905(t *testing.T, addr string) *wire905 {
	t.Helper()
	var c net.Conn
	var err error
	for i := 0; i < 100; i++ {
		if c, err = net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &wire905{t: t, c: c, r: bufio.NewReader(c)}
}

func (w *wire905) write(op uint16, data []byte) {
	w.t.Helper()
	if err := proto.Write(w.c, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wire905) hello(id device.ID) { w.write(OpDeviceHello, device.EncodeHello(id)) }

func (w *wire905) read(want uint16) []byte {
	w.t.Helper()
	w.c.SetReadDeadline(time.Now().Add(2 * time.Second))
	p, err := proto.Read(w.r, nil, nil)
	if err != nil {
		w.t.Fatalf("reading 0x%04x: %v", want, err)
	}
	if p.Opcode != want {
		w.t.Fatalf("opcode 0x%04x, want 0x%04x", p.Opcode, want)
	}
	return p.Data
}

// login sends a 0x6102 and returns the A102 in hex.
func (w *wire905) login(user, pw string) string {
	w.t.Helper()
	req := &GatewayLoginRequest{ContentID: 22, Username: user, Password: pw}
	w.write(OpGatewayLogin, req.Encode())
	return hex.EncodeToString(w.read(OpGatewayLoginAck))
}

// legacyLogin sends the old 0x0001 and returns the result.
func (w *wire905) legacyLogin(user, pw string) *LoginResult {
	w.t.Helper()
	w.write(OpLogin, (&LoginRequest{Username: user, Password: pw}).Encode())
	res, err := DecodeLoginResult(w.read(OpLoginResult))
	if err != nil {
		w.t.Fatal(err)
	}
	return res
}

func (w *wire905) closed() bool {
	w.t.Helper()
	w.c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err := w.r.ReadByte()
	return errors.Is(err, io.EOF)
}

const ok905 = "01" + "00000000" + "0000" + "0000"

// Through the real gateway: the hello pipelined with the login, the limit,
// an older client (no hello) and a hello of another version let in as
// unknown devices, the ban, the GM console's device commands, a hello after
// login ignored, and the device tag on every login line.
func TestDevice905GatewayWire(t *testing.T) {
	f := newLogin788(t, LoginRules{MaxPerDevice: 1})
	if _, err := f.store.Add("carol", "pw"); err != nil {
		t.Fatal(err)
	}
	bans := device.NewMemStore()
	f.svc.Devices = bans
	var logs lockedBuffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.svc.Logger = logger
	addr := startDevice905(t, f.svc, logger)

	c1 := dial905(t, addr)
	c1.hello(dev905A)
	if got := c1.login("alice", "pw"); got != ok905 {
		t.Fatalf("alice with A: %s", got)
	}
	c2 := dial905(t, addr)
	c2.hello(dev905A)
	if got := c2.login("bob", "pw"); got != "0208" || !c2.closed() {
		t.Fatalf("bob with A: %s (want 0208 and closed)", got)
	}
	// An older client: no hello at all.
	c3 := dial905(t, addr)
	if got := c3.login("bob", "pw"); got != ok905 {
		t.Fatalf("bob without a hello: %s", got)
	}
	// A newer client's hello (version 2) on this server: an unknown device,
	// even though its bytes would be A's.
	c4 := dial905(t, addr)
	c4.write(OpDeviceHello, append([]byte{2}, dev905A[:]...))
	if res := c4.legacyLogin("carol", "pw"); !res.OK {
		t.Fatalf("carol with a version-2 hello: %q", res.Reason)
	}
	if _, ok := f.svc.Online.Device(4); ok {
		t.Fatal("a version-2 hello was taken")
	}
	// A hello after the login changes nothing.
	c1.hello(dev905B)
	c1.login("alice", "pw") // [2,3] on the logged-in connection: a round trip after the hello
	if got, _ := f.svc.Online.Device(1); got != dev905A {
		t.Fatalf("alice's device became %s", got.Tag())
	}

	// The GM console: alice's character in the world, /device, /devban
	// (ends her connection), the banned device refused at login, /devbans,
	// /devunban by tag, and in again.
	aliceSess, _ := f.svc.Online.Session(1)
	hub := world.NewHub()
	hub.Enter(aliceSess, 71, "Al", 1, "jangan", world.Position{})
	g := GMSessions{Hub: hub, Online: f.svc.Online}
	d := &gm.Deps{Sessions: g, Devices: g, DeviceBans: bans, Now: func() time.Time { return f.now }}
	actor := gm.Actor{Account: "gm", Name: "GM"}
	run := func(line string) gm.Result {
		t.Helper()
		return d.Run(context.Background(), actor, line)
	}
	if res := run("/device al"); res.Refused || !strings.Contains(res.Text, "device "+dev905A.Tag()+", 1 account(s)") {
		t.Fatalf("/device: %+v", res)
	}
	if res := run("/devban Al 1h multi-clienting"); res.Refused || !strings.Contains(res.Text, "1 connection(s) ended") {
		t.Fatalf("/devban: %+v", res)
	}
	if !c1.closed() {
		t.Fatal("/devban left alice connected")
	}
	deadline := time.Now().Add(2 * time.Second)
	for f.svc.Online.Count() != 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	c5 := dial905(t, addr)
	c5.hello(dev905A)
	want := "020201" + "0f00" + hex.EncodeToString([]byte("multi-clienting")) +
		"ea07" + "0a00" + "0f00" + "0d00" + "0000" + "0000" + "00000000"
	if got := c5.login("alice", "pw"); got != want || !c5.closed() {
		t.Fatalf("the banned device: %s\nwant                %s (and closed)", got, want)
	}
	if res := run("/devbans"); !strings.Contains(res.Text, "1 banned device(s); #1 "+dev905A.Tag()+" (Al) until") {
		t.Fatalf("/devbans: %+v", res)
	}
	if res := run("/devunban " + dev905A.Tag()[:8]); res.Refused || !strings.Contains(res.Text, "1 ban(s) ended") {
		t.Fatalf("/devunban: %+v", res)
	}
	c6 := dial905(t, addr)
	c6.hello(dev905A)
	if got := c6.login("alice", "pw"); got != ok905 {
		t.Fatalf("alice after the unban: %s", got)
	}

	// Every login line carries the device's tag; none carries a whole id.
	out := logs.String()
	for _, want := range []string{
		"account=alice ip=127.0.0.1 result=ok device=" + dev905A.Tag(),
		"account=bob ip=127.0.0.1 result=device_limit device=" + dev905A.Tag(),
		"account=bob ip=127.0.0.1 result=ok device=-",
		"account=carol ip=127.0.0.1 result=ok device=-",
		"account=alice ip=127.0.0.1 result=device_banned device=" + dev905A.Tag(),
		"device hello ignored",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the log:\n%s", want, out)
		}
	}
	if strings.Contains(out, dev905A.Hex()) {
		t.Error("a whole device id reached the log")
	}
}

// -require-device-id through the real gateway: an older client's 0x6102 is
// [2,6] and closed, its 0x0001 is told to update; a current one is let in.
func TestDevice905RequireWire(t *testing.T) {
	f := newLogin788(t, LoginRules{RequireDevice: true})
	addr := startDevice905(t, f.svc, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c1 := dial905(t, addr)
	if got := c1.login("alice", "pw"); got != "0206" || !c1.closed() {
		t.Fatalf("no hello: %s (want 0206 and closed)", got)
	}
	c2 := dial905(t, addr)
	if res := c2.legacyLogin("alice", "pw"); res.OK || !strings.Contains(res.Reason, "newer client") {
		t.Fatalf("no hello, 0x0001: %+v", res)
	}
	c3 := dial905(t, addr)
	c3.hello(dev905B)
	if got := c3.login("alice", "pw"); got != ok905 {
		t.Fatalf("with a hello: %s", got)
	}
}

// The GM device commands' refusals: no such character, a client without an
// id, a GM's account or a PC a GM is logged in from, a device already
// banned, an unknown tag or name.
func TestDevice905GMRefusals(t *testing.T) {
	f := newLogin788(t, LoginRules{})
	f.svc.Devices = device.NewMemStore()
	alice, bob, gmSess := gateway.NewTestSession(1), gateway.NewTestSession(2), gateway.NewTestSession(3)
	if out := f.loginDev("alice", "pw", alice, dev905A); !out.Ack.OK {
		t.Fatal(ackHex(out))
	}
	if out := f.loginDev("bob", "pw", bob, device.ID{}); !out.Ack.OK {
		t.Fatal(ackHex(out))
	}
	if out := f.loginDev("gm", "pw", gmSess, dev905B); !out.Ack.OK {
		t.Fatal(ackHex(out))
	}
	// carol shares the GM's PC.
	if _, err := f.store.Add("carol", "pw"); err != nil {
		t.Fatal(err)
	}
	carol := gateway.NewTestSession(4)
	if out := f.loginDev("carol", "pw", carol, dev905B); !out.Ack.OK {
		t.Fatal(ackHex(out))
	}
	hub := world.NewHub()
	hub.Enter(alice, 71, "Al", 1, "jangan", world.Position{})
	hub.Enter(bob, 72, "Bo", 1, "jangan", world.Position{})
	hub.Enter(gmSess, 73, "Gee", 1, "jangan", world.Position{})
	hub.Enter(carol, 74, "Ca", 1, "jangan", world.Position{})
	g := GMSessions{Hub: hub, Online: f.svc.Online}
	d := &gm.Deps{Devices: g, DeviceBans: f.svc.Devices, AccountLookup: f.store,
		IsGMAccount: func(u string) bool { return u == "gm" }, Now: func() time.Time { return f.now }}
	run := func(line string) gm.Result {
		return d.Run(context.Background(), gm.Actor{Account: "gm", Name: "Gee"}, line)
	}
	for line, want := range map[string]string{
		"/devban Nobody 1h":    "no character named Nobody",
		"/devban Bo 1h":        "sent no device id",
		"/devban Gee forever":  "a GM cannot ban a GM's device",
		"/devban Ca 1h":        "a GM account (gm) is logged in from Ca's PC",
		"/devban Al soon":      "usage: /devban",
		"/device Bo":           "sent no device id",
		"/devunban 0123456789": "no banned device matches",
		"/devunban Al":         "no banned device matches",
		"/devbans":             "no device is banned",
	} {
		if res := run(line); !strings.Contains(res.Text, want) {
			t.Errorf("%s: %+v, want %q", line, res, want)
		}
	}
	if res := run("/devban Al forever"); res.Refused || !strings.Contains(res.Text, "forever") ||
		!strings.Contains(res.Text, DefaultDeviceBanReason) {
		t.Fatalf("/devban forever: %+v", res)
	}
	if res := run("/devban Al 1h"); !res.Refused || !strings.Contains(res.Text, "already banned") {
		t.Fatalf("again: %+v", res)
	}
	if res := run("/devunban al"); res.Refused || !strings.Contains(res.Text, dev905A.Tag()) {
		t.Fatalf("/devunban by character: %+v", res)
	}
}
