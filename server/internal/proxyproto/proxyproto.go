// Package proxyproto reads the PROXY protocol's version 2 header: how a
// proxy in front of a listener tells it the address a connection really came
// from (round 901, OURS: the original game has nothing like it).
//
// The format is HAProxy's public specification ("The PROXY protocol",
// section 2.2): a fixed 12-byte signature, a version and command byte, an
// address family and transport byte, a 16-bit big-endian length, then that
// many bytes: the source and destination addresses and ports in network byte
// order, then optional TLVs. The proxy sends it once, as the first bytes of
// its connection to the server, before anything of the client's.
//
// OpenFilter (a separate project, its `proxy_header = true`) writes exactly
// this: PROXY, TCP over IPv4 when both ends are IPv4, else TCP over IPv6 with
// an IPv4 end in its mapped form (::ffff:a.b.c.d), and no TLVs.
//
// Only a peer the operator trusts is read (Trusted, Resolve). Its connection
// MUST open with the header: a listener that speaks first (the retail
// listeners' handshake) cannot wait to see whether one comes, and a header
// that is optional is one a client could forge whenever the proxy forgot it.
// A connection from any other peer is never parsed: a header it sends is
// just bytes its listener's framing refuses.
package proxyproto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

// Signature is the 12 bytes every version 2 header starts with.
var Signature = [12]byte{0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A}

// The commands (the low nibble of the 13th byte).
const (
	// CmdLocal: the proxy's own connection (a health check); the addresses
	// are ignored and the connection's own peer is the client.
	CmdLocal = 0x0
	// CmdProxy: a relayed connection; the source address is the client's.
	CmdProxy = 0x1
)

// The address family and transport bytes this package reads (the 14th
// byte). UDP, UNIX and UNSPEC are refused on a PROXY command.
const (
	FamilyTCP4 = 0x11
	FamilyTCP6 = 0x21
)

// MaxLength is the longest address block, TLVs included, that is accepted
// (the header's own 16-bit length field). OURS, an engineering bound: the
// largest address block the specification defines is 216 bytes (AF_UNIX),
// OpenFilter sends 12 or 36, and the TLVs other proxies add (an AWS or GCP
// endpoint id, an SSL summary) are a few dozen bytes. A longer header is
// refused before its body is read.
const MaxLength = 1024

// DefaultTimeout is how long a trusted peer has to send the whole header
// after it connects (OURS: the proxy writes it at once, before any of the
// client's bytes; OpenFilter writes it right after connecting).
const DefaultTimeout = 5 * time.Second

// The ways a header is refused. Each comes back wrapped with detail;
// errors.Is finds it.
var (
	ErrSignature = errors.New("proxyproto: not a PROXY protocol v2 signature")
	ErrVersion1  = errors.New("proxyproto: a PROXY protocol version 1 (text) header; only version 2 is read")
	ErrVersion   = errors.New("proxyproto: not PROXY protocol version 2")
	ErrCommand   = errors.New("proxyproto: unknown command")
	ErrFamily    = errors.New("proxyproto: unsupported address family or transport (TCP over IPv4 or IPv6 only)")
	ErrTooLong   = errors.New("proxyproto: header longer than the accepted maximum")
	ErrShort     = errors.New("proxyproto: address block shorter than its family's addresses")
	ErrTruncated = errors.New("proxyproto: truncated header")
)

// Header is one decoded header.
type Header struct {
	// Command is CmdLocal or CmdProxy.
	Command byte
	// Source and Destination are a PROXY header's addresses: the client's,
	// and the one the proxy accepted it on. Zero for LOCAL. An IPv4 address
	// sent in its IPv6-mapped form is returned as IPv4, so one player has one
	// address whichever family the proxy listened on.
	Source, Destination netip.AddrPort
}

// Read reads one header from r: exactly its bytes, nothing past them, so
// what follows on the connection is left for its own reader. The TLVs after
// the addresses are read and skipped.
func Read(r io.Reader) (Header, error) {
	var fixed [16]byte
	// The signature first, on its own: a version 1 header ("PROXY TCP4 ..."
	// or the shortest, "PROXY UNKNOWN\r\n", 15 bytes) is told apart from
	// its first 12 bytes without waiting for more.
	if _, err := io.ReadFull(r, fixed[:12]); err != nil {
		return Header{}, truncated(err, "signature")
	}
	if bytes.HasPrefix(fixed[:12], []byte("PROXY ")) {
		return Header{}, ErrVersion1
	}
	if !bytes.Equal(fixed[:12], Signature[:]) {
		// The first 4 bytes only, for the log: enough to tell a game frame
		// (its size and opcode) or a TLS hello from a header, never a
		// login's name or password.
		return Header{}, fmt.Errorf("%w: starts % x", ErrSignature, fixed[:4])
	}
	if _, err := io.ReadFull(r, fixed[12:16]); err != nil {
		return Header{}, truncated(err, "version, family and length")
	}
	if v := fixed[12] >> 4; v != 2 {
		return Header{}, fmt.Errorf("%w: version %d", ErrVersion, v)
	}
	cmd := fixed[12] & 0x0F
	if cmd != CmdLocal && cmd != CmdProxy {
		return Header{}, fmt.Errorf("%w: 0x%x", ErrCommand, cmd)
	}
	family := fixed[13]
	n := int(binary.BigEndian.Uint16(fixed[14:16]))
	if n > MaxLength {
		return Header{}, fmt.Errorf("%w: %d bytes, at most %d", ErrTooLong, n, MaxLength)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return Header{}, truncated(err, fmt.Sprintf("%d-byte address block", n))
	}
	if cmd == CmdLocal {
		// The specification: a LOCAL header's addresses, whatever their
		// family, are ignored.
		return Header{Command: CmdLocal}, nil
	}
	h := Header{Command: CmdProxy}
	switch family {
	case FamilyTCP4:
		if n < 12 {
			return Header{}, fmt.Errorf("%w: TCP over IPv4 needs 12 bytes, got %d", ErrShort, n)
		}
		h.Source = netip.AddrPortFrom(netip.AddrFrom4([4]byte(body[0:4])), binary.BigEndian.Uint16(body[8:10]))
		h.Destination = netip.AddrPortFrom(netip.AddrFrom4([4]byte(body[4:8])), binary.BigEndian.Uint16(body[10:12]))
	case FamilyTCP6:
		if n < 36 {
			return Header{}, fmt.Errorf("%w: TCP over IPv6 needs 36 bytes, got %d", ErrShort, n)
		}
		h.Source = netip.AddrPortFrom(netip.AddrFrom16([16]byte(body[0:16])).Unmap(), binary.BigEndian.Uint16(body[32:34]))
		h.Destination = netip.AddrPortFrom(netip.AddrFrom16([16]byte(body[16:32])).Unmap(), binary.BigEndian.Uint16(body[34:36]))
	default:
		return Header{}, fmt.Errorf("%w: 0x%02x", ErrFamily, family)
	}
	return h, nil
}

func truncated(err error, what string) error {
	return fmt.Errorf("%w: reading the %s: %w", ErrTruncated, what, err)
}

// Trusted is the peers whose connections open with a header: the proxy's
// own addresses, as prefixes. Empty means none: no connection is read.
type Trusted []netip.Prefix

// ParseTrusted reads a comma-separated list of CIDR prefixes
// ("127.0.0.1/32,10.0.0.0/8,::1/128"); a bare address stands for itself
// alone. Spaces around an entry are ignored; empty entries are not allowed
// except the whole list being empty (nil: the feature off).
func ParseTrusted(s string) (Trusted, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var out Trusted
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			return nil, fmt.Errorf("proxyproto: an empty entry in %q", s)
		}
		if strings.Contains(f, "/") {
			p, err := netip.ParsePrefix(f)
			if err != nil {
				return nil, fmt.Errorf("proxyproto: %q: %w", f, err)
			}
			if p.Addr().Is4In6() {
				return nil, fmt.Errorf("proxyproto: %q: write an IPv4 range in its IPv4 form", f)
			}
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(f)
		if err != nil {
			return nil, fmt.Errorf("proxyproto: %q: %w", f, err)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

// String is the list as ParseTrusted reads it.
func (t Trusted) String() string {
	parts := make([]string, len(t))
	for i, p := range t {
		parts[i] = p.String()
	}
	return strings.Join(parts, ",")
}

// Contains reports whether a (a connection's peer) is a trusted proxy. An
// IPv4 peer seen on an IPv6 socket (::ffff:a.b.c.d) is matched as IPv4.
func (t Trusted) Contains(a net.Addr) bool {
	if len(t) == 0 || a == nil {
		return false
	}
	var ip netip.Addr
	switch v := a.(type) {
	case *net.TCPAddr:
		x, ok := netip.AddrFromSlice(v.IP)
		if !ok {
			return false
		}
		ip = x
	default:
		ap, err := netip.ParseAddrPort(a.String())
		if err != nil {
			return false
		}
		ip = ap.Addr()
	}
	ip = ip.Unmap().WithZone("")
	for _, p := range t {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// Resolve is what a listener does with one accepted connection, on that
// connection's own goroutine (never the accept loop: a slow proxy must not
// hold up the next client). A peer outside trusted is not read at all: addr
// is its own address and proxied false. A trusted peer must send a header
// within timeout (DefaultTimeout when 0); the read deadline is cleared
// afterwards. For PROXY, addr is the header's source; for LOCAL, the peer's
// own address. Either way proxied is true and the peer
// (conn.RemoteAddr()) is the proxy the client came through. An error means
// the connection must be closed: nothing else may be read from it.
func Resolve(conn net.Conn, trusted Trusted, timeout time.Duration) (addr net.Addr, proxied bool, err error) {
	peer := conn.RemoteAddr()
	if !trusted.Contains(peer) {
		return peer, false, nil
	}
	addr, err = Require(conn, timeout)
	return addr, err == nil, err
}

// Require is Resolve for a connection that must open with a header whoever
// its peer is: one of the proxy's own socket (round 1268).
func Require(conn net.Conn, timeout time.Duration) (net.Addr, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	h, err := Read(conn)
	if err != nil {
		return nil, err
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return nil, err
	}
	if h.Command == CmdLocal {
		return conn.RemoteAddr(), nil
	}
	return net.TCPAddrFromAddrPort(h.Source), nil
}
