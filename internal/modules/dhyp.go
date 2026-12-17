package modules

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/protocol"
	"virtual-device-ui/internal/simlog"
	"virtual-device-ui/internal/utils"
)

type DHYPSnapshot struct {
	DeviceID         string     `json:"deviceID"`
	SourceIP         string     `json:"sourceIP"`
	Connected        bool       `json:"connected"`
	SentFrames       uint64     `json:"sentFrames"`
	Commands         uint64     `json:"commands"`
	LastCommand      int        `json:"lastCommand"`
	LastAccepted     bool       `json:"lastAccepted"`
	LastActivityAt   string     `json:"lastActivityAt,omitempty"`
	Active           bool       `json:"active"`
	Mode             string     `json:"mode"`
	Demo             bool       `json:"demo"`
	Station          config.GPS `json:"station"`
	Position         config.GPS `json:"position"`
	Altitude         float64    `json:"altitude"`
	OffsetMeters     float64    `json:"offsetMeters"`
	Bearing          float64    `json:"bearing"`
	Radius           float64    `json:"radius"`
	Cycle            float64    `json:"cycle"`
	CounterClockwise bool       `json:"counterClockwise"`
	Speed            float64    `json:"speed"`
	Heading          float64    `json:"heading"`
	MaxSpeed         float64    `json:"maxSpeed"`
	DelayNS          float64    `json:"delayNS"`
}

type DHYPModule struct {
	conn   net.Conn
	log    *simlog.Logger
	ctx    context.Context
	cancel context.CancelFunc

	mu            sync.Mutex
	state         dhypState
	stats         DHYPSnapshot
	lastCommandAt time.Time
}

func NewDHYPModule(cfg config.DHYPConfig) (*DHYPModule, error) {
	if cfg.Position == nil {
		return nil, fmt.Errorf("诱骗设备坐标无效")
	}
	// A connected UDP socket keeps a stable source port and restricts incoming
	// commands to the configured platform. Dialing alone proves no liveness.
	dialer := net.Dialer{Timeout: 2 * time.Second}
	if cfg.SourceIP != "" {
		ip := net.ParseIP(cfg.SourceIP).To4()
		if ip == nil || ip.IsUnspecified() {
			return nil, fmt.Errorf("诱骗本机 IP 无效")
		}
		dialer.LocalAddr = &net.UDPAddr{IP: ip}
	}
	conn, err := dialer.Dial("udp4", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &DHYPModule{
		conn: conn, ctx: ctx, cancel: cancel, log: ModuleTypeDHYP.Logger(),
		state: newDHYPState(cfg, time.Now()),
		stats: DHYPSnapshot{DeviceID: cfg.DeviceID, SourceIP: conn.LocalAddr().(*net.UDPAddr).IP.String()},
	}, nil
}

func (m *DHYPModule) Snapshot() DHYPSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	r := m.state.sample(now)
	s := m.stats
	s.Connected = !m.lastCommandAt.IsZero() && now.Sub(m.lastCommandAt) < 30*time.Second
	s.Active, s.Mode, s.Demo = r.Active, m.state.mode, m.state.demo
	if !s.Active {
		s.Mode = "off"
	}
	s.Station = config.GPS{Lat: r.FixLat, Lng: r.FixLon}
	s.Position, s.Altitude = config.GPS{Lat: r.Lat, Lng: r.Lon}, r.Alt
	s.OffsetMeters = utils.CalculateDistance(r.FixLat, r.FixLon, r.Lat, r.Lon)
	s.Bearing = utils.CalculateBearing(r.FixLat, r.FixLon, r.Lat, r.Lon)
	s.Radius, s.Cycle, s.CounterClockwise = r.Radius, r.Cycle, r.CounterClockwise
	s.Speed, s.Heading, s.MaxSpeed, s.DelayNS = r.Speed, r.Heading, r.MaxSpeed, r.Delay
	return s
}

func (m *DHYPModule) SetDemo(mode string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx.Err() != nil {
		return fmt.Errorf("诱骗模块未运行")
	}
	if !m.state.setDemo(mode, time.Now()) {
		return fmt.Errorf("未知的诱骗演示模式")
	}
	return nil
}

func (m *DHYPModule) Stop() {
	m.cancel()
	_ = m.conn.Close()
}

func (m *DHYPModule) Start() {
	defer m.log.Flush()
	defer m.Stop()
	peer := m.conn.RemoteAddr().String()
	m.log.Info("开始上报", "peer", peer, "local", m.conn.LocalAddr())
	// Read one byte beyond the maximum to reject truncated oversized datagrams.
	buf := make([]byte, protocol.DHYPMaxPacket+1)
	var due time.Time
	for m.ctx.Err() == nil {
		if !time.Now().Before(due) {
			m.report()
			due = time.Now().Add(time.Second)
			if err := m.conn.SetReadDeadline(due); err != nil {
				m.log.Issue("设置读取超时失败", peer, err)
				return
			}
		}
		n, err := m.conn.Read(buf)
		if err != nil {
			if m.ctx.Err() != nil {
				return
			}
			if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				continue
			}
			// ICMP port unreachable is common when the simulator starts first.
			// Keep this socket so the platform can discover it on the next tick.
			m.log.Issue("未收到平台数据", peer, err)
			select {
			case <-m.ctx.Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
			continue
		}
		cmd, accepted := protocol.ParseDHYPCommand(buf[:n])
		m.log.RX(peer, strconv.Itoa(cmd.ID), n)
		if cmd.ID == 0 {
			continue
		}
		m.mu.Lock()
		m.lastCommandAt = time.Now()
		m.stats.Commands++
		m.stats.LastCommand, m.stats.LastAccepted = cmd.ID, accepted
		m.stats.LastActivityAt = m.lastCommandAt.Format(time.RFC3339Nano)
		if accepted {
			m.state.apply(cmd, m.lastCommandAt)
		}
		m.mu.Unlock()
		ack, err := cmd.Ack(accepted)
		m.send("应答", ack, err)
		if accepted {
			m.report()
		}
	}
}

func (m *DHYPModule) report() {
	m.mu.Lock()
	r := m.state.sample(time.Now())
	m.mu.Unlock()
	packet, err := r.Packet()
	m.send("状态", packet, err)
}

func (m *DHYPModule) send(kind string, packet []byte, err error) {
	peer := m.conn.RemoteAddr().String()
	if err == nil {
		err = m.conn.SetWriteDeadline(time.Now().Add(time.Second))
	}
	if err == nil {
		_, err = m.conn.Write(packet)
	}
	if err != nil {
		m.log.Issue("发送"+kind+"失败", peer, err)
		return
	}
	m.log.TX(peer, kind, len(packet))
	m.mu.Lock()
	m.stats.SentFrames++
	m.stats.LastActivityAt = time.Now().Format(time.RFC3339Nano)
	m.mu.Unlock()
}
