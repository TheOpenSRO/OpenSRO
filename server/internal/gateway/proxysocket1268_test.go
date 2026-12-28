package gateway

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// startProxySocket1268 runs a Server with a proxy's socket that answers every
// packet with the session's RemoteAddr and what it was sent.
func startProxySocket1268(t *testing.T, path string) (stop func(), ended chan error) {
	t.Helper()
	srv := &Server{Addr: "127.0.0.1:0", ProxySocket: path,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Handle: func(_ context.Context, sess *Session, p *proto.Packet) error {
			return sess.Send(&proto.Packet{Opcode: p.Opcode, Data: append([]byte(sess.RemoteAddr().String()+" "), p.Data...)})
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ended = make(chan error, 1)
	go func() { ended <- srv.ListenAndServe(ctx) }()
	return cancel, ended
}

func socketPath1268(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "gw") // t.TempDir's may be too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "g.sock")
}

// Round 1268: the player behind the proxy's socket is who its header names,
// answers far larger than the system's own buffer arrive whole, and a
// connection without a header is closed unanswered.
func TestTheProxysSocketNamesThePlayer(t *testing.T) {
	path := socketPath1268(t)
	stop, ended := startProxySocket1268(t, path)
	if !waitFor901(func() bool { _, err := os.Stat(path); return err == nil }) {
		t.Fatal("no socket")
	}
	if !waitFor901(func() bool { st, err := os.Stat(path); return err == nil && st.Mode().Perm() == 0o600 }) {
		t.Error("others may connect")
	}
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	c.Write(proxyHeader901("203.0.113.7:4321", "192.0.2.1:15779"))
	r := bufio.NewReader(c)
	big := make([]byte, 30000)
	go func() {
		for range 40 {
			proto.Write(c, &proto.Packet{Opcode: 0x1234, Data: big}, nil, nil)
		}
	}()
	want := "203.0.113.7:4321 "
	for i := range 40 {
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatal(i, err)
		}
		if len(p.Data) != len(want)+len(big) || string(p.Data[:len(want)]) != want {
			t.Fatalf("answer %d: %d bytes, %q", i, len(p.Data), p.Data[:len(want)])
		}
	}
	bare, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer bare.Close()
	bare.SetDeadline(time.Now().Add(10 * time.Second))
	proto.Write(bare, &proto.Packet{Opcode: 0x1234, Data: big[:100]}, nil, nil)
	if n, err := bare.Read(make([]byte, 1)); n != 0 || err == nil {
		t.Error("a connection without a header was answered")
	}
	stop()
	if err := <-ended; err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the socket stayed behind")
	}
}

func TestTheProxysSocketTakesOnlyItsOwnPlace(t *testing.T) {
	path := socketPath1268(t)
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := listenProxySocket(path); err == nil {
		t.Fatal("a file was taken for a socket")
	}
	if b, _ := os.ReadFile(path); string(b) != "mine" {
		t.Fatal("the file is gone")
	}
	os.Remove(path)
	dead, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := listenProxySocket(path); err == nil {
		t.Fatal("a socket in use was taken")
	}
	dead.(*net.UnixListener).SetUnlinkOnClose(false) // as a killed server leaves it
	dead.Close()
	ln, err := listenProxySocket(path)
	if err != nil {
		t.Fatal("a dead server's socket stands in the way:", err)
	}
	ln.Close()

	// A server that comes back within the half second keeps its socket.
	back, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	back.(*net.UnixListener).SetUnlinkOnClose(false)
	back.Close()
	again := make(chan net.Listener, 1)
	go func() {
		time.Sleep(120 * time.Millisecond)
		os.Remove(path)
		l, err := net.Listen("unix", path)
		if err != nil {
			t.Error(err)
		}
		again <- l
	}()
	_, err = listenProxySocket(path)
	if l := <-again; l != nil {
		defer l.Close()
	}
	if err == nil {
		t.Error("a server that only refused for a moment lost its socket")
	}
}
