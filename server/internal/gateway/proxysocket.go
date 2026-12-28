package gateway

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"syscall"
	"time"
)

// proxySocketBuffer is what a connection of the proxy's socket may hold on its
// way (round 1268, OURS). The system's own is 8 KB on macOS, less than one
// answer of a crowded place.
const proxySocketBuffer = 256 << 10

// listenProxySocket listens on a Unix socket for the proxy in front (round
// 1268, OURS; Server.ProxySocket). Only the server's own user may connect. A
// socket that a killed server left behind is replaced; one somebody answers
// on, or a file that is no socket, is not touched.
func listenProxySocket(path string) (net.Listener, error) {
	switch st, err := os.Lstat(path); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	case st.Mode().Type() != fs.ModeSocket:
		return nil, fmt.Errorf("gateway: %s is there and is no socket", path)
	default:
		if err := deadSocket(path); err != nil {
			return nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}

// deadSocket is nil when nobody listens on the socket at path. Only a refused
// connection says so, and a server whose queue is full refuses too: it is
// asked for half a second.
func deadSocket(path string) error {
	for try := 0; ; try++ {
		c, err := net.DialTimeout("unix", path, time.Second)
		switch {
		case err == nil:
			c.Close()
			return fmt.Errorf("gateway: another server listens on %s", path)
		case !errors.Is(err, syscall.ECONNREFUSED):
			return err
		case try == 10:
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}
