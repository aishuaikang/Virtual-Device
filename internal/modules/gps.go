package modules

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/protocol"
	"virtual-device-ui/internal/simlog"
)

// GPSSnapshot keeps the most recent source address and send counts across
// reconnects. Sent counts completed writes, not acknowledgements from the peer.
type GPSSnapshot struct {
	Connected  bool   `json:"connected"`
	SourceIP   string `json:"sourceIP"`
	Sent       uint64 `json:"sent"`
	LastSentAt int64  `json:"lastSentAt"`
}

// GPSModule reports the station's own position independently of aircraft and
// their simulated flight clock. The receiver identifies a station by source IP.
type GPSModule struct {
	log      *simlog.Logger
	ctx      context.Context
	cancel   context.CancelFunc
	address  string
	dialer   net.Dialer
	position config.GPS
	altitude float64

	mu       sync.Mutex
	conn     net.Conn
	snapshot GPSSnapshot
}

func NewGPSModule(host string, port int, sourceIP string, position config.GPS, altitude float64) *GPSModule {
	ctx, cancel := context.WithCancel(context.Background())
	m := &GPSModule{
		log:      ModuleTypeGPS.Logger(),
		ctx:      ctx,
		cancel:   cancel,
		address:  net.JoinHostPort(host, strconv.Itoa(port)),
		dialer:   net.Dialer{Timeout: 2 * time.Second},
		position: position,
		altitude: altitude,
	}
	if sourceIP != "" {
		ip := net.ParseIP(sourceIP).To4()
		if ip == nil || ip.IsUnspecified() {
			// Never silently switch a requested source to automatic selection.
			cancel()
			return m
		}
		m.dialer.LocalAddr = &net.TCPAddr{IP: ip}
		m.snapshot.SourceIP = ip.String()
	}
	return m
}

func (m *GPSModule) Snapshot() GPSSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshot
}

func (m *GPSModule) Start() {
	defer m.log.Flush()
	runTCPClient(m.ctx, m.connect, nil)
}

func (m *GPSModule) Stop() {
	m.cancel()
	m.disconnect()
}

func (m *GPSModule) disconnect() {
	m.mu.Lock()
	conn := m.conn
	m.conn = nil
	m.snapshot.Connected = false
	m.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

func (m *GPSModule) connect(workers *sync.WaitGroup) {
	if m.Snapshot().Connected {
		return
	}
	conn, err := m.dialer.DialContext(m.ctx, "tcp4", m.address)
	if err != nil {
		m.log.DialFailed(m.address, err)
		m.rememberSource(err)
		return
	}
	m.mu.Lock()
	if m.ctx.Err() != nil || m.conn != nil {
		m.mu.Unlock()
		_ = conn.Close()
		return
	}
	m.conn = conn
	m.snapshot.Connected = true
	m.snapshot.SourceIP = conn.LocalAddr().(*net.TCPAddr).IP.String()
	m.mu.Unlock()
	m.log.Connected(m.address)

	// The server may immediately reject an unregistered IP. Observe EOF even
	// while waiting for the next fix instead of relying on a later write error.
	ctx, cancel := context.WithCancel(m.ctx)
	workers.Go(func() {
		defer cancel()
		_, err := io.Copy(io.Discard, conn)
		if m.ctx.Err() == nil {
			if err != nil {
				m.log.Issue("连接中断", m.address, err)
			} else {
				m.log.Info("对端已断开", "peer", m.address)
			}
		}
	})
	workers.Go(func() {
		defer m.disconnect()
		m.sendFixes(ctx, conn)
	})
}

// A refused TCP connection has no local socket to inspect. Ask the OS which
// address it would route to that same IPv4 destination, without sending data.
func (m *GPSModule) rememberSource(err error) {
	var op *net.OpError
	if m.ctx.Err() != nil || m.Snapshot().SourceIP != "" || !errors.As(err, &op) {
		return
	}
	target, ok := op.Addr.(*net.TCPAddr)
	if !ok {
		return
	}
	route, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: target.IP, Port: target.Port})
	if err != nil {
		return
	}
	defer route.Close()
	m.mu.Lock()
	if m.snapshot.SourceIP == "" {
		m.snapshot.SourceIP = route.LocalAddr().(*net.UDPAddr).IP.String()
	}
	m.mu.Unlock()
}

func (m *GPSModule) sendFixes(ctx context.Context, conn net.Conn) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		now := time.Now()
		if err := conn.SetWriteDeadline(now.Add(time.Second)); err != nil {
			m.log.Issue("设置写入超时失败", m.address, err)
			return
		}
		fix := protocol.FormatGNGGA(now, m.position.Lat, m.position.Lng, m.altitude)
		if _, err := io.WriteString(conn, fix); err != nil {
			m.log.Issue("发送定位失败", m.address, err)
			return
		}
		m.log.TX(m.address, "定位", len(fix))
		m.mu.Lock()
		m.snapshot.Sent++
		m.snapshot.LastSentAt = now.UnixMilli()
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
