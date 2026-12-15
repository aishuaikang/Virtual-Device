package modules

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"slices"
	"sync"
	"time"
	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/protocol"
	"virtual-device-ui/internal/simlog"
)

// OmnidirectionalDefenseModule TCP客户端接口
type OmnidirectionalDefenseModule interface {
	Start()
	Stop()
	ConnectedCount() int
	UpdateSimulation(settings config.OmnidirectionalDefenseConfig) error
}

type omnidirectionalDefenseClientSession struct {
	mu       sync.RWMutex
	writeMu  sync.Mutex
	conn     net.Conn
	ctx      context.Context
	cancel   context.CancelFunc
	isActive bool
}

func (s *omnidirectionalDefenseClientSession) activeConn() net.Conn {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.isActive || s.ctx.Err() != nil {
		return nil
	}
	return s.conn
}

func (s *omnidirectionalDefenseClientSession) write(data []byte) error {
	// Serialize packets without holding the session lock during network I/O,
	// so Stop can close the connection and interrupt a blocked read or write.
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	connection := s.activeConn()
	if connection == nil {
		return net.ErrClosed
	}
	if err := connection.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	_, err := connection.Write(data)
	return err
}

type omnidirectionalDefense struct {
	log *simlog.Logger

	config     *config.Config
	generator  *mocks.OmnidirectionalDefenseDataGenerator
	ctx        context.Context
	cancel     context.CancelFunc
	clients    map[string]*omnidirectionalDefenseClientSession
	simulation config.OmnidirectionalDefenseConfig
	mu         sync.RWMutex
}

func NewOmnidirectionalDefenseModule(cfg *config.Config, deviceID int) OmnidirectionalDefenseModule {
	ctx, cancel := context.WithCancel(context.Background())
	module := &omnidirectionalDefense{
		log:        ModuleTypeOmnidirectionalDefense.Logger(deviceID),
		config:     cfg,
		generator:  mocks.NewOmnidirectionalDefenseDataGenerator(deviceID, 10),
		ctx:        ctx,
		cancel:     cancel,
		clients:    make(map[string]*omnidirectionalDefenseClientSession),
		simulation: cfg.OmnidirectionalDefense,
	}
	module.simulation.Hosts = slices.Clone(cfg.OmnidirectionalDefense.Hosts)
	if module.simulation.FaultMode == config.OmnidirectionalDefenseFaultStuckOn {
		module.generator.SetStuckChannel(module.simulation.FaultChannel)
	}
	return module
}

// UpdateSimulation changes faults without resetting physical channel state.
func (o *omnidirectionalDefense) UpdateSimulation(settings config.OmnidirectionalDefenseConfig) error {
	if err := config.ValidateOmnidirectionalDefenseSimulation(settings); err != nil {
		return err
	}
	o.mu.Lock()
	current := o.simulation
	if settings.Enabled != current.Enabled || settings.DeviceID != current.DeviceID ||
		settings.Port != current.Port || !slices.Equal(settings.Hosts, current.Hosts) {
		o.mu.Unlock()
		return fmt.Errorf("请先停止模拟器再修改全向防御连接配置")
	}
	o.simulation = settings
	o.simulation.Hosts = slices.Clone(settings.Hosts)
	channel := 0
	if settings.FaultMode == config.OmnidirectionalDefenseFaultStuckOn {
		channel = settings.FaultChannel
	}
	o.generator.SetStuckChannel(channel)
	var disconnected []*omnidirectionalDefenseClientSession
	if settings.FaultMode == config.OmnidirectionalDefenseFaultDisconnected {
		for _, session := range o.clients {
			disconnected = append(disconnected, session)
		}
		o.clients = make(map[string]*omnidirectionalDefenseClientSession)
	}
	o.mu.Unlock()
	for _, session := range disconnected {
		closeOmnidirectionalDefenseSession(session)
	}
	return nil
}

func (o *omnidirectionalDefense) ConnectedCount() int {
	o.mu.RLock()
	defer o.mu.RUnlock()
	count := 0
	for _, s := range o.clients {
		s.mu.RLock()
		active := s.isActive && s.conn != nil
		s.mu.RUnlock()
		if active {
			count++
		}
	}
	return count
}

func (o *omnidirectionalDefense) Start() {
	defer o.log.Flush()
	runTCPClient(o.ctx, o.tryConnect, nil)
}

// getOrCreateSession 获取或创建客户端会话
func (o *omnidirectionalDefense) getOrCreateSession(serverAddr string) (*omnidirectionalDefenseClientSession, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ctx.Err() != nil || o.simulation.FaultMode == config.OmnidirectionalDefenseFaultDisconnected {
		return nil, false
	}

	session, exists := o.clients[serverAddr]
	if exists {
		session.mu.Lock()
		if session.isActive {
			session.mu.Unlock()
			return session, false
		}
		session.mu.Unlock()
	}

	// 创建新会话
	ctx, cancel := context.WithCancel(o.ctx)
	session = &omnidirectionalDefenseClientSession{
		ctx:      ctx,
		cancel:   cancel,
		isActive: true,
	}
	o.clients[serverAddr] = session

	return session, true
}

func (o *omnidirectionalDefense) hasActiveSession(serverAddr string) bool {
	o.mu.RLock()
	defer o.mu.RUnlock()

	session, exists := o.clients[serverAddr]
	if !exists || session == nil {
		return false
	}

	session.mu.RLock()
	defer session.mu.RUnlock()
	return session.isActive && session.conn != nil
}

func (o *omnidirectionalDefense) attachSessionConn(serverAddr string, session *omnidirectionalDefenseClientSession, conn net.Conn) bool {
	o.mu.RLock()
	current, exists := o.clients[serverAddr]
	if !exists || current != session || o.simulation.FaultMode == config.OmnidirectionalDefenseFaultDisconnected {
		o.mu.RUnlock()
		return false
	}

	session.mu.Lock()
	o.mu.RUnlock()
	defer session.mu.Unlock()
	if !session.isActive || session.ctx.Err() != nil || o.ctx.Err() != nil {
		return false
	}

	session.conn = conn
	session.isActive = true
	return true
}

// tryConnect 尝试连接到所有配置的服务器
func (o *omnidirectionalDefense) tryConnect(workers *sync.WaitGroup) {
	o.mu.RLock()
	disconnected := o.simulation.FaultMode == config.OmnidirectionalDefenseFaultDisconnected
	o.mu.RUnlock()
	if disconnected || o.ctx.Err() != nil {
		return
	}
	for _, host := range o.config.OmnidirectionalDefense.Hosts {
		if o.ctx.Err() != nil {
			return
		}
		serverAddr := net.JoinHostPort(host, fmt.Sprintf("%d", o.config.OmnidirectionalDefense.Port))

		// 检查是否已经有活跃连接
		if o.hasActiveSession(serverAddr) {
			continue
		}

		// 需要建立连接，使用写锁防止并发
		o.mu.Lock()
		// 再次检查，防止竞态
		session, exists := o.clients[serverAddr]
		if exists && session != nil {
			session.mu.RLock()
			active := session.isActive && session.conn != nil
			session.mu.RUnlock()
			if active {
				o.mu.Unlock()
				continue
			}
		}
		o.mu.Unlock()

		dialer := net.Dialer{Timeout: time.Second}
		conn, err := dialer.DialContext(o.ctx, "tcp", serverAddr)
		if err != nil {
			o.log.DialFailed(serverAddr, err)
			continue
		}

		session, isNew := o.getOrCreateSession(serverAddr)
		if !isNew {
			conn.Close()
			continue
		}

		if !o.attachSessionConn(serverAddr, session, conn) {
			conn.Close()
			continue
		}

		o.log.Connected(serverAddr)
		workers.Go(func() { o.handleDataReception(serverAddr, session) })
	}
}

// markSessionDisconnected 标记会话断开
func (o *omnidirectionalDefense) markSessionDisconnected(serverAddr string, session *omnidirectionalDefenseClientSession) {
	o.mu.Lock()
	if s, exists := o.clients[serverAddr]; exists && s == session {
		delete(o.clients, serverAddr)
	}
	o.mu.Unlock()
	closeOmnidirectionalDefenseSession(session)
}

func closeOmnidirectionalDefenseSession(session *omnidirectionalDefenseClientSession) {
	session.mu.Lock()
	defer session.mu.Unlock()
	session.isActive = false
	session.cancel()
	if session.conn != nil {
		session.conn.Close()
		session.conn = nil
	}
}

// handleReportData 定时上报模块信息
func (o *omnidirectionalDefense) handleReportData(serverAddr string, session *omnidirectionalDefenseClientSession) {
	minSpeed := o.config.MinPushSpeed
	maxSpeed := o.config.MaxPushSpeed

	for {
		interval := minSpeed + rand.Intn(maxSpeed-minSpeed+1)
		select {
		case <-session.ctx.Done():
			return
		case <-time.After(time.Duration(interval) * time.Millisecond):
			session.mu.RLock()
			if !session.isActive || session.conn == nil {
				session.mu.RUnlock()
				o.markSessionDisconnected(serverAddr, session)
				return
			}
			session.mu.RUnlock()

			// 检查 generator 是否为 nil
			if o.generator == nil {
				o.log.Issue("数据生成器不可用", serverAddr, nil)
				continue
			}

			// 发送模块信息上报
			pkt := o.generator.GenerateModuleInfoPacket()
			if pkt == nil {
				o.log.Issue("生成的数据包为空", serverAddr, nil)
				continue
			}

			data := pkt.ToBytes()
			if data == nil {
				o.log.Issue("编码数据包失败", serverAddr, nil)
				continue
			}

			if writeErr := session.write(data); writeErr != nil {
				o.log.Issue("发送数据失败", serverAddr, writeErr)
				o.markSessionDisconnected(serverAddr, session)
				return
			}
			o.log.TX(serverAddr, "数据", len(data))
		}
	}
}

// handleDataReception 处理接收与响应
func (o *omnidirectionalDefense) handleDataReception(serverAddr string, session *omnidirectionalDefenseClientSession) {
	defer o.markSessionDisconnected(serverAddr, session)
	buf := make([]byte, 2048)
	var decoder protocol.OmnidirectionalDefenseStreamDecoder
	for session.ctx.Err() == nil {
		connection := session.activeConn()
		if connection == nil {
			return
		}
		if err := connection.SetReadDeadline(time.Now().Add(60 * time.Second)); err != nil {
			return
		}
		n, readErr := connection.Read(buf)
		if n > 0 {
			o.log.RX(serverAddr, "数据", n)
			for _, packet := range decoder.Feed(buf[:n]) {
				if session.ctx.Err() != nil {
					return
				}
				response := o.handleCommand(packet)
				if response == nil {
					continue
				}
				o.mu.RLock()
				delay := o.simulation.ResponseDelayMS
				o.mu.RUnlock()
				if delay > 0 {
					timer := time.NewTimer(time.Duration(delay) * time.Millisecond)
					select {
					case <-session.ctx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}
				data := response.ToBytes()
				if err := session.write(data); err != nil {
					o.log.Issue("发送响应失败", serverAddr, err)
					return
				}
				o.log.TX(serverAddr, "响应", len(data))
			}
		}
		if readErr != nil {
			if netErr, ok := readErr.(net.Error); ok && netErr.Timeout() {
				continue
			}
			if session.ctx.Err() == nil {
				if errors.Is(readErr, io.EOF) {
					o.log.Info("对端已断开", "peer", serverAddr)
				} else {
					o.log.Issue("读取数据失败", serverAddr, readErr)
				}
			}
			return
		}
	}
}

func (o *omnidirectionalDefense) handleCommand(packet *protocol.OmnidirectionalDefensePacket) *protocol.OmnidirectionalDefensePacket {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if o.generator == nil || o.simulation.FaultMode == config.OmnidirectionalDefenseFaultDisconnected {
		return nil
	}
	var response *protocol.OmnidirectionalDefensePacket
	switch packet.Cmd {
	case protocol.CmdSetPower:
		response = o.generator.HandleSetPowerCommand(packet)
	case protocol.CmdQueryModules:
		if len(packet.Data) != 0 {
			return nil
		}
		response = o.generator.GenerateModuleInfoPacket()
		if o.simulation.FaultMode == config.OmnidirectionalDefenseFaultPartialStatus {
			response.Data = response.Data[:9*11]
			response.Length = uint8(6 + len(response.Data))
		}
	case protocol.CmdDownloadAddr, protocol.CmdQueryAddr:
		response = o.generator.HandleAddressListCommand(packet)
	default:
		o.log.Issue("忽略未知命令", "", nil)
		return nil
	}
	if o.simulation.FaultMode == config.OmnidirectionalDefenseFaultSilent ||
		(o.simulation.FaultMode == config.OmnidirectionalDefenseFaultDropACK && packet.Cmd == protocol.CmdSetPower) ||
		(o.simulation.FaultMode == config.OmnidirectionalDefenseFaultDropStatus && packet.Cmd == protocol.CmdQueryModules) {
		o.log.Debug("已按模拟设置跳过响应")
		return nil
	}
	return response
}

// Stop 停止全向防御模块
func (o *omnidirectionalDefense) Stop() {
	// 取消context，通知所有goroutines停止
	o.cancel()

	// Detach sessions before closing sockets; network I/O never holds the module lock.
	o.mu.Lock()
	sessions := o.clients
	o.clients = make(map[string]*omnidirectionalDefenseClientSession)
	o.mu.Unlock()
	for _, session := range sessions {
		closeOmnidirectionalDefenseSession(session)
	}
}
