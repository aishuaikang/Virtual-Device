package modules

import (
	"context"
	"net"
	"strconv"
	"sync"
)

// A session reserves its socket before launch, so the engine can roll back a
// batch without starting any readers. A successful prepare publishes conn once.
// Closing never replaces it, even if Stop races the reader's first instruction.
type udpListener struct {
	mu   sync.Mutex
	conn *net.UDPConn
}

func (l *udpListener) prepare(ctx context.Context, host string, port int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if l.conn != nil {
		return nil
	}

	address := net.JoinHostPort(host, strconv.Itoa(port))
	var lc net.ListenConfig
	conn, err := lc.ListenPacket(ctx, "udp", address)
	if err != nil {
		return err
	}
	l.conn = conn.(*net.UDPConn)
	return nil
}

func (l *udpListener) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn != nil {
		l.conn.Close()
	}
}
