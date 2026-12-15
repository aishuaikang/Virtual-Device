package fpvvideo

import (
	"context"
	"errors"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// macOS allows an unprivileged listener on a low port when bound to an
// interface rather than a specific address. Scope the socket to lo0 before
// binding and only accept connections addressed to 127.0.0.1.
func listenRTSP(network, address string) (net.Listener, error) {
	ln, err := net.Listen(network, address)
	if !errors.Is(err, syscall.EACCES) {
		return ln, err
	}
	loopback, err := net.InterfaceByName("lo0")
	if err != nil {
		return nil, err
	}
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var sockErr error
		if err := c.Control(func(fd uintptr) {
			sockErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, loopback.Index)
		}); err != nil {
			return err
		}
		return sockErr
	}}
	ln, err = lc.Listen(context.Background(), "tcp4", ":"+port)
	if err != nil {
		return nil, err
	}
	return localListener{ln}, nil
}

type localListener struct{ net.Listener }

func (l localListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if conn.LocalAddr().(*net.TCPAddr).IP.Equal(net.IPv4(127, 0, 0, 1)) &&
			conn.RemoteAddr().(*net.TCPAddr).IP.IsLoopback() {
			return conn, nil
		}
		conn.Close()
	}
}
