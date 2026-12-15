package gateway

// Round 901 (OURS): a trusted proxy's PROXY protocol v2 header names the
// session's address; nobody else's is read. The source addresses are the
// documentation ranges (RFC 5737).

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proxyproto"
)

// proxyHeader901 is what OpenFilter writes for a client at src that it
// accepted at dst (both IPv4).
func proxyHeader901(src, dst string) []byte {
	s, d := netip.MustParseAddrPort(src), netip.MustParseAddrPort(dst)
	out := append([]byte(nil), proxyproto.Signature[:]...)
	out = append(out, 0x21, 0x11, 0x00, 0x0C)
	a, b := s.Addr().As4(), d.Addr().As4()
	out = append(out, a[:]...)
	out = append(out, b[:]...)
	out = binary.BigEndian.AppendUint16(out, s.Port())
	return binary.BigEndian.AppendUint16(out, d.Port())
}

// logSink901 keeps every log line as text.
type logSink901 struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logSink901) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logSink901) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// waitFor901 polls cond for up to 2 s.
func waitFor901(cond func() bool) bool {
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return true
		}
	}
	return cond()
}

// startProxyServer901 runs a Server trusting trusted that answers every
// packet with the session's RemoteAddr.
func startProxyServer901(t *testing.T, trusted string, tlsCfg *tls.Config) (addr string, logs *logSink901) {
	t.Helper()
	tr, err := proxyproto.ParseTrusted(trusted)
	if err != nil {
		t.Fatal(err)
	}
	logs = &logSink901{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr = ln.Addr().String()
	ln.Close()
	srv := &Server{
		Addr: addr, TLSConfig: tlsCfg, TrustedProxies: tr,
		Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Handle: func(_ context.Context, sess *Session, p *proto.Packet) error {
			return sess.Send(&proto.Packet{Opcode: p.Opcode, Data: []byte(sess.RemoteAddr().String())})
		},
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
	// The probe above came from 127.0.0.1 with nothing to say; forget its lines.
	waitFor901(func() bool {
		return strings.Contains(logs.String(), "session disconnected") || strings.Contains(logs.String(), "PROXY header refused")
	})
	logs.mu.Lock()
	logs.buf.Reset()
	logs.mu.Unlock()
	return addr, logs
}

// dialFrom901 connects to addr from the loopback address local.
func dialFrom901(t *testing.T, local, addr string) net.Conn {
	t.Helper()
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)}, Timeout: 2 * time.Second}
	c, err := d.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial from %s: %v", local, err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// whoAmI901 sends one packet on rw and returns the address the server answers.
func whoAmI901(t *testing.T, c net.Conn, rw io.ReadWriter) string {
	t.Helper()
	if err := proto.Write(rw, &proto.Packet{Opcode: 0x0042, Data: []byte("?")}, nil, nil); err != nil {
		t.Fatal(err)
	}
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	p, err := proto.Read(bufio.NewReader(rw), nil, nil)
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	return string(p.Data)
}

// A trusted proxy's header names the session; its own address is logged once
// at Debug as "via"; the connected and disconnected lines carry the client's.
func TestProxyHeaderNamesTheSession901(t *testing.T) {
	addr, logs := startProxyServer901(t, "127.0.0.2/32", nil)
	c := dialFrom901(t, "127.0.0.2", addr)
	c.Write(proxyHeader901("203.0.113.7:51000", "198.51.100.1:15779"))
	if got := whoAmI901(t, c, c); got != "203.0.113.7:51000" {
		t.Fatalf("RemoteAddr %q, want the header's source", got)
	}
	c.Close()
	if !waitFor901(func() bool { return strings.Contains(logs.String(), "session disconnected") }) {
		t.Fatalf("no disconnect line:\n%s", logs)
	}
	out := logs.String()
	for _, want := range []string{
		`level=DEBUG msg="connection via a trusted proxy" addr=203.0.113.7:51000 via=127.0.0.2:`,
		`msg="session connected" addr=203.0.113.7:51000`,
		`msg="session disconnected" addr=203.0.113.7:51000`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "via=") != 1 {
		t.Errorf("the proxy's address logged %d times, want once:\n%s", strings.Count(out, "via="), out)
	}
}

// A LOCAL header keeps the peer's own address.
func TestProxyLocalHeaderKeepsThePeer901(t *testing.T) {
	addr, _ := startProxyServer901(t, "127.0.0.2/32", nil)
	c := dialFrom901(t, "127.0.0.2", addr)
	local := append(append([]byte(nil), proxyproto.Signature[:]...), 0x20, 0x00, 0x00, 0x00)
	c.Write(local)
	if got := whoAmI901(t, c, c); got != c.LocalAddr().String() {
		t.Fatalf("RemoteAddr %q, want the peer %s", got, c.LocalAddr())
	}
}

// A trusted peer without a header, with a bad one, or silent past the
// deadline is closed with one WARN naming it, and no session is made.
func TestProxyTrustedPeerWithoutHeaderIsClosed901(t *testing.T) {
	old := ProxyHeaderTimeout
	ProxyHeaderTimeout = 200 * time.Millisecond
	defer func() { ProxyHeaderTimeout = old }()
	addr, logs := startProxyServer901(t, "127.0.0.2/32", nil)
	for name, send := range map[string][]byte{
		"a game frame, no header": {0x01, 0x00, 0x42, 0x00, 0x00, 0x00, '?'},
		"version 1 text":          []byte("PROXY TCP4 203.0.113.7 198.51.100.1 51000 15779\r\n"),
		"silent":                  nil,
	} {
		c := dialFrom901(t, "127.0.0.2", addr)
		if send != nil {
			c.Write(send)
		}
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if n, err := c.Read(make([]byte, 64)); err == nil {
			t.Fatalf("%s: answered %d bytes", name, n)
		} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Fatalf("%s: the connection stayed open", name)
		}
	}
	waitFor901(func() bool { return strings.Count(logs.String(), "PROXY header refused") >= 3 })
	out := logs.String()
	if n := strings.Count(out, `level=WARN msg="PROXY header refused, closing the connection" peer=127.0.0.2:`); n != 3 {
		t.Fatalf("%d WARN lines, want 3:\n%s", n, out)
	}
	if strings.Contains(out, "session connected") {
		t.Fatalf("a refused connection became a session:\n%s", out)
	}
}

// An untrusted peer is served as before: never read for a header, its own
// address, and a header it sends is just bytes the framing does not take.
func TestProxyUntrustedPeerIsNotRead901(t *testing.T) {
	addr, logs := startProxyServer901(t, "127.0.0.2/32", nil)
	c := dialFrom901(t, "127.0.0.1", addr)
	if got := whoAmI901(t, c, c); got != c.LocalAddr().String() {
		t.Fatalf("RemoteAddr %q, want its own %s", got, c.LocalAddr())
	}
	// The same from an untrusted peer that forges a header: no answer names
	// the forged address.
	f := dialFrom901(t, "127.0.0.1", addr)
	f.Write(proxyHeader901("203.0.113.66:1", "198.51.100.1:15779"))
	proto.Write(f, &proto.Packet{Opcode: 0x0042, Data: []byte("?")}, nil, nil)
	f.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if p, err := proto.Read(bufio.NewReader(f), nil, nil); err == nil && strings.Contains(string(p.Data), "203.0.113.66") {
		t.Fatalf("a forged header was believed: %q", p.Data)
	}
	if out := logs.String(); strings.Contains(out, "203.0.113.66") || strings.Contains(out, "via=") {
		t.Fatalf("the untrusted header was read:\n%s", out)
	}
}

// Off (no trusted proxies): a header from loopback is not read either.
func TestProxyOffReadsNothing901(t *testing.T) {
	addr, _ := startProxyServer901(t, "", nil)
	c := dialFrom901(t, "127.0.0.1", addr)
	if got := whoAmI901(t, c, c); got != c.LocalAddr().String() {
		t.Fatalf("RemoteAddr %q, want its own %s", got, c.LocalAddr())
	}
}

// With TLS the header comes first, in the clear, then the client's handshake.
func TestProxyHeaderBeforeTLS901(t *testing.T) {
	cert := generateTestCert(t)
	addr, _ := startProxyServer901(t, "127.0.0.2/32", &tls.Config{Certificates: []tls.Certificate{cert}})
	c := dialFrom901(t, "127.0.0.2", addr)
	c.Write(proxyHeader901("203.0.113.8:40001", "198.51.100.1:15779"))
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true})
	if got := whoAmI901(t, c, tc); got != "203.0.113.8:40001" {
		t.Fatalf("RemoteAddr over TLS %q", got)
	}
	// And plain TLS from an untrusted peer is unchanged.
	u := dialFrom901(t, "127.0.0.1", addr)
	tu := tls.Client(u, &tls.Config{InsecureSkipVerify: true})
	if got := whoAmI901(t, u, tu); got != u.LocalAddr().String() {
		t.Fatalf("untrusted over TLS %q", got)
	}
}
