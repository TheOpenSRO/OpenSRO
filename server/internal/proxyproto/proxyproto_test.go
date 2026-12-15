package proxyproto

// Round 901: the PROXY protocol v2 reader. The addresses are the
// specification's documentation ranges (RFC 5737, RFC 3849).

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"
)

// header builds a header: the signature, verCmd, family, then body with its
// length (or lenOverride when >= 0).
func header(verCmd, family byte, body []byte, lenOverride int) []byte {
	out := append([]byte(nil), Signature[:]...)
	out = append(out, verCmd, family)
	n := len(body)
	if lenOverride >= 0 {
		n = lenOverride
	}
	out = binary.BigEndian.AppendUint16(out, uint16(n))
	return append(out, body...)
}

func tcp4Body(src, dst string, sport, dport uint16) []byte {
	s, d := netip.MustParseAddr(src).As4(), netip.MustParseAddr(dst).As4()
	b := append(s[:], d[:]...)
	b = binary.BigEndian.AppendUint16(b, sport)
	return binary.BigEndian.AppendUint16(b, dport)
}

func tcp6Body(src, dst string, sport, dport uint16) []byte {
	s, d := netip.MustParseAddr(src).As16(), netip.MustParseAddr(dst).As16()
	b := append(s[:], d[:]...)
	b = binary.BigEndian.AppendUint16(b, sport)
	return binary.BigEndian.AppendUint16(b, dport)
}

// OpenFilter's own IPv4 vector (crates/openfilter-proxy/src/proxyproto.rs,
// an_ipv4_header), byte for byte: both ends agree on the wire.
var openFilterIPv4 = []byte{
	0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A,
	0x21, 0x11, 0x00, 0x0C,
	203, 0, 113, 7,
	198, 51, 100, 1,
	0xC7, 0x38, // 51000
	0x3D, 0xA3, // 15779
}

func TestReadIPv4OpenFiltersVector(t *testing.T) {
	r := bytes.NewReader(append(append([]byte(nil), openFilterIPv4...), "after"...))
	h, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	if h.Command != CmdProxy || h.Source != netip.MustParseAddrPort("203.0.113.7:51000") ||
		h.Destination != netip.MustParseAddrPort("198.51.100.1:15779") {
		t.Fatalf("%+v", h)
	}
	// Exactly the header was read: the client's bytes are still there.
	rest, _ := io.ReadAll(r)
	if string(rest) != "after" {
		t.Fatalf("left %q, want %q", rest, "after")
	}
}

func TestReadIPv6(t *testing.T) {
	b := header(0x21, FamilyTCP6, tcp6Body("2001:db8::7", "2001:db8::1", 51000, 15779), -1)
	if len(b) != 52 {
		t.Fatalf("the vector is %d bytes, OpenFilter's an_ipv6_header is 52", len(b))
	}
	h, err := Read(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if h.Source != netip.MustParseAddrPort("[2001:db8::7]:51000") || h.Destination != netip.MustParseAddrPort("[2001:db8::1]:15779") {
		t.Fatalf("%+v", h)
	}
}

// OpenFilter's mixed_families_are_written_as_ipv6: an IPv4 client on an IPv6
// listener comes as ::ffff:a.b.c.d and is read back as plain IPv4.
func TestReadMappedIPv4IsIPv4(t *testing.T) {
	b := header(0x21, FamilyTCP6, tcp6Body("::ffff:203.0.113.7", "2001:db8::1", 51000, 15779), -1)
	h, err := Read(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if !h.Source.Addr().Is4() || h.Source.String() != "203.0.113.7:51000" {
		t.Fatalf("source %v, want 203.0.113.7:51000 as IPv4", h.Source)
	}
	if got := net.TCPAddrFromAddrPort(h.Source).IP.String(); got != "203.0.113.7" {
		t.Fatalf("as a net.TCPAddr: %s", got)
	}
}

func TestReadLocal(t *testing.T) {
	for name, b := range map[string][]byte{
		"unspec, no addresses": header(0x20, 0x00, nil, -1),
		"with addresses":       header(0x20, FamilyTCP4, tcp4Body("192.0.2.1", "192.0.2.2", 1, 2), -1),
		"unix family":          header(0x20, 0x31, make([]byte, 216), -1),
	} {
		r := bytes.NewReader(append(b, 'x'))
		h, err := Read(r)
		if err != nil || h.Command != CmdLocal || h.Source.IsValid() {
			t.Fatalf("%s: %+v %v", name, h, err)
		}
		if r.Len() != 1 {
			t.Fatalf("%s: %d bytes left, want the 1 after the header", name, r.Len())
		}
	}
}

// TLVs after the addresses are skipped, however many.
func TestReadSkipsTLVs(t *testing.T) {
	body := tcp4Body("203.0.113.9", "198.51.100.1", 40000, 15779)
	body = append(body, 0x04, 0x00, 0x03, 'a', 'b', 'c') // PP2_TYPE_NOOP, 3 bytes
	body = append(body, 0x05, 0x00, 0x02, 0x01, 0x02)    // PP2_TYPE_UNIQUE_ID, 2 bytes
	r := bytes.NewReader(append(header(0x21, FamilyTCP4, body, -1), "frame"...))
	h, err := Read(r)
	if err != nil || h.Source.String() != "203.0.113.9:40000" {
		t.Fatalf("%+v %v", h, err)
	}
	if rest, _ := io.ReadAll(r); string(rest) != "frame" {
		t.Fatalf("left %q", rest)
	}
}

func TestReadRefusals(t *testing.T) {
	good := tcp4Body("203.0.113.7", "198.51.100.1", 51000, 15779)
	badSig := append([]byte(nil), openFilterIPv4...)
	badSig[11] = 0x0B
	for _, c := range []struct {
		name string
		in   []byte
		want error
	}{
		{"bad signature", badSig, ErrSignature},
		{"an OpenSRO frame instead", []byte{0x02, 0x00, 0x01, 0x00, 0x00, 0x00, 'h', 'i', 0, 0, 0, 0, 0, 0, 0, 0}, ErrSignature},
		{"version 1 text, TCP4", []byte("PROXY TCP4 203.0.113.7 198.51.100.1 51000 15779\r\n"), ErrVersion1},
		{"version 1 text, the shortest", []byte("PROXY UNKNOWN\r\n"), ErrVersion1},
		{"version 3", header(0x31, FamilyTCP4, good, -1), ErrVersion},
		{"version 1 nibble in binary", header(0x11, FamilyTCP4, good, -1), ErrVersion},
		{"command 2", header(0x22, FamilyTCP4, good, -1), ErrCommand},
		{"UDP over IPv4", header(0x21, 0x12, good, -1), ErrFamily},
		{"UDP over IPv6", header(0x21, 0x22, make([]byte, 36), -1), ErrFamily},
		{"UNIX stream", header(0x21, 0x31, make([]byte, 216), -1), ErrFamily},
		{"UNSPEC with PROXY", header(0x21, 0x00, nil, -1), ErrFamily},
		{"TCP4 block too short", header(0x21, FamilyTCP4, good[:8], -1), ErrShort},
		{"TCP6 block too short", header(0x21, FamilyTCP6, make([]byte, 20), -1), ErrShort},
		{"oversized", header(0x21, FamilyTCP4, nil, MaxLength+1), ErrTooLong},
		{"oversized, the largest length", header(0x21, FamilyTCP4, nil, 0xFFFF), ErrTooLong},
		{"nothing at all", nil, ErrTruncated},
		{"truncated in the signature", Signature[:7], ErrTruncated},
		{"truncated before the length", append(Signature[:], 0x21, 0x11), ErrTruncated},
		{"truncated in the addresses", header(0x21, FamilyTCP4, good, -1)[:20], ErrTruncated},
		{"length promises more than sent", header(0x21, FamilyTCP4, good, 40), ErrTruncated},
	} {
		_, err := Read(bytes.NewReader(c.in))
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", c.name, err, c.want)
		}
	}
}

// An oversized header is refused from its length alone: its body is never
// waited for.
func TestReadOversizedDoesNotReadTheBody(t *testing.T) {
	pr, pw := io.Pipe()
	go pw.Write(header(0x21, FamilyTCP4, nil, 4000)) // the 16 bytes, then nothing
	done := make(chan error, 1)
	go func() { _, err := Read(pr); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, ErrTooLong) {
			t.Fatalf("err %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Read waited for the oversized body")
	}
}

func TestParseTrusted(t *testing.T) {
	tr, err := ParseTrusted(" 127.0.0.1/32, 10.1.2.3/8 ,::1,192.0.2.9,2001:db8::/32")
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.String(); got != "127.0.0.1/32,10.0.0.0/8,::1/128,192.0.2.9/32,2001:db8::/32" {
		t.Fatalf("%s", got)
	}
	if tr, err := ParseTrusted("  "); err != nil || tr != nil {
		t.Fatalf("empty: %v %v", tr, err)
	}
	for _, bad := range []string{"127.0.0.1/33", "localhost", "10.0.0.0/8,", "1.2.3.4/x", "::ffff:127.0.0.1/128"} {
		if _, err := ParseTrusted(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	// A bare mapped address is taken as the IPv4 address it names.
	if tr, err := ParseTrusted("::ffff:127.0.0.1"); err != nil || tr.String() != "127.0.0.1/32" {
		t.Fatalf("mapped: %v %v", tr, err)
	}
}

func TestTrustedContains(t *testing.T) {
	tr, _ := ParseTrusted("127.0.0.1/32,2001:db8::/32")
	for _, c := range []struct {
		a    net.Addr
		want bool
	}{
		{&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 5}, true},
		{&net.TCPAddr{IP: net.ParseIP("::ffff:127.0.0.1"), Port: 5}, true}, // an IPv4 peer on a dual-stack socket
		{&net.TCPAddr{IP: net.ParseIP("127.0.0.2"), Port: 5}, false},
		{&net.TCPAddr{IP: net.ParseIP("2001:db8::5"), Port: 5}, true},
		{&net.TCPAddr{IP: net.ParseIP("2001:db9::5"), Port: 5}, false},
		{nil, false},
	} {
		if got := tr.Contains(c.a); got != c.want {
			t.Errorf("%v: %v, want %v", c.a, got, c.want)
		}
	}
	if Trusted(nil).Contains(&net.TCPAddr{IP: net.ParseIP("127.0.0.1")}) {
		t.Error("an empty list trusts someone")
	}
}

// pair is a connected loopback TCP pair: the server's end and the client's.
func pair(t *testing.T) (server, client net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	client, err = net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server, err = ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close(); client.Close() })
	return server, client
}

var loopback, _ = ParseTrusted("127.0.0.1/32")

func TestResolveProxyAndLocal(t *testing.T) {
	srv, cli := pair(t)
	cli.Write(append(append([]byte(nil), openFilterIPv4...), "after"...))
	addr, proxied, err := Resolve(srv, loopback, time.Second)
	if err != nil || !proxied || addr.String() != "203.0.113.7:51000" {
		t.Fatalf("%v %v %v", addr, proxied, err)
	}
	// The deadline is cleared, and the client's bytes follow.
	br := bufio.NewReader(srv)
	time.Sleep(10 * time.Millisecond)
	if line, _ := br.Peek(5); string(line) != "after" {
		t.Fatalf("after the header: %q", line)
	}

	srv, cli = pair(t)
	cli.Write(header(0x20, 0x00, nil, -1))
	addr, proxied, err = Resolve(srv, loopback, time.Second)
	if err != nil || !proxied || addr.String() != srv.RemoteAddr().String() {
		t.Fatalf("LOCAL: %v %v %v, want the peer %v", addr, proxied, err, srv.RemoteAddr())
	}
}

// An untrusted peer is not read: its address is its own and its bytes,
// header or not, are left for the listener's framing.
func TestResolveUntrustedIsNotRead(t *testing.T) {
	srv, cli := pair(t)
	cli.Write(openFilterIPv4)
	other, _ := ParseTrusted("192.0.2.1")
	addr, proxied, err := Resolve(srv, other, time.Second)
	if err != nil || proxied || addr.String() != srv.RemoteAddr().String() {
		t.Fatalf("%v %v %v", addr, proxied, err)
	}
	got := make([]byte, len(openFilterIPv4))
	srv.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := io.ReadFull(srv, got); err != nil || !bytes.Equal(got, openFilterIPv4) {
		t.Fatalf("the bytes were consumed: %v", err)
	}
}

// A trusted peer that sends part of a header and stops is given up at the
// deadline.
func TestResolveSlowHeaderDeadline(t *testing.T) {
	srv, cli := pair(t)
	cli.Write(openFilterIPv4[:14])
	start := time.Now()
	_, _, err := Resolve(srv, loopback, 150*time.Millisecond)
	if !errors.Is(err, ErrTruncated) || !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("err %v, want a truncated header at the deadline", err)
	}
	if d := time.Since(start); d < 100*time.Millisecond || d > 2*time.Second {
		t.Fatalf("gave up after %v", d)
	}
	// And one that sends nothing.
	srv, _ = pair(t)
	if _, _, err := Resolve(srv, loopback, 100*time.Millisecond); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("silent: %v", err)
	}
}

// A trusted peer that speaks the game's framing without a header is refused.
func TestResolveTrustedWithoutHeader(t *testing.T) {
	srv, cli := pair(t)
	cli.Write([]byte{0x05, 0x00, 0x01, 0x00, 0x00, 0x00, 'a', 'l', 'i', 'c', 'e', 0, 0, 0, 0, 0})
	if _, _, err := Resolve(srv, loopback, time.Second); !errors.Is(err, ErrSignature) {
		t.Fatalf("err %v", err)
	}
}
