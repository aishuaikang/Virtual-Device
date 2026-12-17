package fpvvideo

import (
	"context"
	"errors"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// macOS allows an unprivileged listener on a low port when bound to an
// interface. Restrict the socket to the selected IP's interface and check
// the destination as that interface may have several addresses.
func listenRTSP(network, address string) (net.Listener, error) {
	ln, err := net.Listen(network, address)
	if !errors.Is(err, syscall.EACCES) {
		return ln, err
	}
	addr, resolveErr := net.ResolveTCPAddr("tcp4", address)
	if resolveErr != nil || addr.IP.IsUnspecified() || addr.Port >= 1024 {
		return nil, err
	}
	index, err := interfaceIndex(addr.IP)
	if err != nil {
		return nil, err
	}
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var sockErr error
		if err := c.Control(func(fd uintptr) {
			sockErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, index)
		}); err != nil {
			return err
		}
		return sockErr
	}}
	ln, err = lc.Listen(context.Background(), "tcp4", listenAddress("", addr.Port))
	if err != nil {
		return nil, err
	}
	return localListener{ln, addr}, nil
}

func interfaceIndex(ip net.IP) (int, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return 0, err
	}
	for _, iface := range interfaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if network, ok := addr.(*net.IPNet); ok && network.IP.Equal(ip) {
				return iface.Index, nil
			}
		}
	}
	return 0, syscall.EADDRNOTAVAIL
}

type localListener struct {
	net.Listener
	addr *net.TCPAddr
}

func (l localListener) Addr() net.Addr { return l.addr }

func (l localListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if conn.LocalAddr().(*net.TCPAddr).IP.Equal(l.addr.IP) &&
			(!l.addr.IP.IsLoopback() || conn.RemoteAddr().(*net.TCPAddr).IP.IsLoopback()) {
			return conn, nil
		}
		conn.Close()
	}
}
