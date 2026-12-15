package relay

// Round 901 (OURS): a front behind a trusted proxy names the PROXY v2
// header's source in its Hello, so the world host's session -- its login,
// per-address limit and logs -- sees the player, not the proxy.

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proxyproto"
)

func TestFrontNamesTheProxiedClient901(t *testing.T) {
	const secret = "s3cret"
	hosts := map[string]*fakeHost{}
	home := startHost(t, "home", secret, hosts)
	hosts["home"] = home
	defer home.stop()
	trusted, _ := proxyproto.ParseTrusted("127.0.0.2")
	f := &Front{Addr: "127.0.0.1:0", Secret: secret, ID: "f1", TrustedProxies: trusted,
		HeaderTimeout: 300 * time.Millisecond,
		Home:          func(context.Context) (string, string, error) { return "home", home.addr, nil }}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.Serve(ctx, ln)

	dial := func(local string) *client {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)}}
		conn, err := d.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return &client{t: t, conn: conn, r: bufio.NewReader(conn)}
	}

	// Through the proxy: OpenFilter's own IPv4 vector names 203.0.113.7:51000.
	c := dial("127.0.0.2")
	c.conn.Write([]byte{
		0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A,
		0x21, 0x11, 0x00, 0x0C, 203, 0, 113, 7, 198, 51, 100, 1, 0xC7, 0x38, 0x3D, 0xA3})
	c.send(opWhoAmI, "")
	p, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(p.Data); got != "home|203.0.113.7:51000|203.0.113.7:51000" {
		t.Fatalf("whoami %q", got)
	}

	// Untrusted: its own address, as before.
	u := dial("127.0.0.1")
	u.send(opWhoAmI, "")
	p, err = u.read()
	if err != nil {
		t.Fatal(err)
	}
	if want := u.conn.LocalAddr().String(); !strings.HasPrefix(string(p.Data), "home|"+want+"|") {
		t.Fatalf("untrusted whoami %q, want its own %s", p.Data, want)
	}

	// The proxy without a header: closed.
	h := dial("127.0.0.2")
	h.send(opWhoAmI, "")
	if _, err := h.read(); err == nil {
		t.Fatal("a headerless trusted client was relayed")
	}
}
