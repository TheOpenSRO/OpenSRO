package session

// Round 901 (OURS): through the real gateway, a trusted proxy's PROXY v2
// header is the address the login sees -- its log line, the per-address
// limit (-max-users-per-ip) and the logged-in table. The proxy here is
// 127.0.0.2 (Linux answers on all of 127/8); players' addresses are the
// documentation range 203.0.113.0/24 (RFC 5737).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proxyproto"
)

type syncBuf901 struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf901) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf901) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func v2Header901(src string) []byte {
	s := netip.MustParseAddrPort(src)
	out := append([]byte(nil), proxyproto.Signature[:]...)
	out = append(out, 0x21, 0x11, 0x00, 0x0C)
	a := s.Addr().As4()
	out = append(out, a[:]...)
	out = append(out, 198, 51, 100, 1)
	out = binary.BigEndian.AppendUint16(out, s.Port())
	return binary.BigEndian.AppendUint16(out, 15779)
}

type proxyRig901 struct {
	t    *testing.T
	addr string
	f    *login788Fixture
	logs *syncBuf901
}

func newProxyRig901(t *testing.T) *proxyRig901 {
	t.Helper()
	f := newLogin788(t, LoginRules{MaxPerIP: 1})
	logs := &syncBuf901{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.svc.Logger = logger
	trusted, err := proxyproto.ParseTrusted("127.0.0.2/32")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	srv := &gateway.Server{Addr: addr, Logger: logger, TrustedProxies: trusted,
		Handle:       LoginHandlerFor(f.svc),
		OnDisconnect: f.svc.SessionEnded,
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ListenAndServe(ctx)
	for i := 0; i < 100; i++ {
		if c, err := net.Dial("tcp", addr); err == nil {
			c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return &proxyRig901{t: t, addr: addr, f: f, logs: logs}
}

// login connects from local, sends header (if any) and an OpLogin, and
// returns the reply (nil when the connection gave none).
func (r *proxyRig901) login(local string, header []byte, user string) (*LoginResult, net.Conn) {
	r.t.Helper()
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)}, Timeout: 2 * time.Second}
	c, err := d.Dial("tcp", r.addr)
	if err != nil {
		r.t.Fatalf("dial from %s: %v", local, err)
	}
	r.t.Cleanup(func() { c.Close() })
	if header != nil {
		c.Write(header)
	}
	req := &LoginRequest{Username: user, Password: "pw"}
	if err := proto.Write(c, &proto.Packet{Opcode: OpLogin, Data: req.Encode()}, nil, nil); err != nil {
		r.t.Fatal(err)
	}
	c.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
	p, err := proto.Read(bufio.NewReader(c), nil, nil)
	if err != nil {
		return nil, c
	}
	res, err := DecodeLoginResult(p.Data)
	if err != nil {
		r.t.Fatal(err)
	}
	return res, c
}

// onlineIP is the address the logged-in table holds username under.
func (r *proxyRig901) onlineIP(user string) (string, bool) {
	acc, err := r.f.store.AccountByName(context.Background(), user)
	if err != nil {
		r.t.Fatal(err)
	}
	o := r.f.svc.Online
	o.mu.Lock()
	defer o.mu.Unlock()
	e, ok := o.byAccount[acc.ID]
	return e.ip, ok
}

func TestProxyHeaderIsTheLoginsAddress901(t *testing.T) {
	r := newProxyRig901(t)

	// alice through the proxy, from 203.0.113.7: admitted, and held under
	// that address, not the proxy's.
	if res, _ := r.login("127.0.0.2", v2Header901("203.0.113.7:51000"), "alice"); res == nil || !res.OK {
		t.Fatalf("alice: %+v", res)
	}
	if ip, ok := r.onlineIP("alice"); !ok || ip != "203.0.113.7" {
		t.Fatalf("alice is held under %q (%v), want 203.0.113.7", ip, ok)
	}
	// bob through the same proxy from the same player address: the limit
	// of 1 per address refuses him...
	res, _ := r.login("127.0.0.2", v2Header901("203.0.113.7:51001"), "bob")
	if res == nil || res.OK || res.Reason != "too many accounts are connected from your address" {
		t.Fatalf("bob from alice's address: %+v", res)
	}
	// ...and admits him from another player address through the same proxy,
	// which would have been refused had the proxy's address counted.
	if res, _ := r.login("127.0.0.2", v2Header901("203.0.113.9:40000"), "bob"); res == nil || !res.OK {
		t.Fatalf("bob from another address: %+v", res)
	}
	if ip, _ := r.onlineIP("bob"); ip != "203.0.113.9" {
		t.Fatalf("bob is held under %q", ip)
	}
	out := r.logs.String()
	for _, want := range []string{
		`msg="session connected" addr=203.0.113.7:51000`,
		`msg=login account=alice ip=203.0.113.7 result=ok`,
		`msg=login account=bob ip=203.0.113.9 result=ok`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ip=127.0.0.2") {
		t.Errorf("a login was recorded at the proxy's address:\n%s", out)
	}
}

// An untrusted peer that sends a header gets nothing for it: no login, no
// entry under the forged address. A trusted peer without a header is closed.
func TestProxyUntrustedHeaderAndHeaderlessTrusted901(t *testing.T) {
	r := newProxyRig901(t)
	if res, _ := r.login("127.0.0.1", v2Header901("203.0.113.50:1"), "alice"); res != nil && res.OK {
		t.Fatalf("a forged header logged alice in: %+v", res)
	}
	if ip, ok := r.onlineIP("alice"); ok {
		t.Fatalf("alice is online under %q", ip)
	}
	// Plain from the untrusted peer: its own address, as before round 901.
	if res, _ := r.login("127.0.0.1", nil, "alice"); res == nil || !res.OK {
		t.Fatalf("alice plain: %+v", res)
	}
	if ip, _ := r.onlineIP("alice"); ip != "127.0.0.1" {
		t.Fatalf("alice plain is held under %q", ip)
	}
	// The trusted proxy forgetting its header: closed, nobody logged in.
	res, c := r.login("127.0.0.2", nil, "bob")
	if res != nil {
		t.Fatalf("a headerless trusted peer was answered: %+v", res)
	}
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("the headerless trusted connection stayed open")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("the headerless trusted connection stayed open past the header deadline")
	}
	if _, ok := r.onlineIP("bob"); ok {
		t.Fatal("bob logged in without a header")
	}
	if out := r.logs.String(); !strings.Contains(out, `msg="PROXY header refused, closing the connection" peer=127.0.0.2:`) {
		t.Fatalf("no refusal line:\n%s", out)
	}
}
