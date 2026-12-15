package modules

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"strings"
	"sync"
	"time"
	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/simlog"
)

type FPVModule interface {
	Start()
	Stop()
	ConnectedCount() int
}

type fpvClientSession struct {
	conn     net.Conn
	ctx      context.Context
	cancel   context.CancelFunc
	lastSeen time.Time
	isActive bool
	writeMu  sync.Mutex
}

type fpv struct {
	log *simlog.Logger

	config  *config.Config
	mock    mocks.MockDataGenerator
	ctx     context.Context
	cancel  context.CancelFunc
	clients map[string]*fpvClientSession
	mu      sync.RWMutex
}

func NewFPVModule(cfg *config.Config, deviceId int, mock mocks.MockDataGenerator) FPVModule {
	ctx, cancel := context.WithCancel(context.Background())

	return &fpv{
		log:     ModuleTypeFPV.Logger(deviceId),
		config:  cfg,
		mock:    mock,
		ctx:     ctx,
		cancel:  cancel,
		clients: make(map[string]*fpvClientSession),
	}
}

func (f *fpv) ConnectedCount() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	count := 0
	for _, s := range f.clients {
		if s.isActive && s.conn != nil {
			count++
		}
	}
	return count
}

func (f *fpv) Stop() {
	f.cancel()
	f.mu.Lock()
	for addr, session := range f.clients {
		session.isActive = false
		session.cancel()
		if session.conn != nil {
			session.conn.Close()
			session.conn = nil
		}
		delete(f.clients, addr)
	}
	f.mu.Unlock()
}

func (f *fpv) Start() {
	defer f.log.Flush()
	runTCPClient(f.ctx, f.tryConnect, f.cleanupInactiveClients)
}

// getOrCreateSession 获取或创建客户端会话
func (f *fpv) getOrCreateSession(clientAddr string) (*fpvClientSession, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.ctx.Err() != nil {
		return nil, false
	}
	session, exists := f.clients[clientAddr]
	if exists && session.isActive {
		session.lastSeen = time.Now()
		return session, false
	}

	// 创建新会话
	ctx, cancel := context.WithCancel(f.ctx)
	session = &fpvClientSession{
		ctx:      ctx,
		cancel:   cancel,
		lastSeen: time.Now(),
		isActive: true,
	}
	f.clients[clientAddr] = session

	return session, true
}

func (f *fpv) hasActiveSession(clientAddr string) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()

	session, exists := f.clients[clientAddr]
	return exists && session != nil && session.isActive && session.conn != nil
}

func (f *fpv) attachSessionConn(clientAddr string, session *fpvClientSession, conn net.Conn) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	current, exists := f.clients[clientAddr]
	if !exists || current != session || f.ctx.Err() != nil {
		return false
	}

	session.conn = conn
	session.isActive = true
	session.lastSeen = time.Now()
	return true
}

func (f *fpv) snapshotSession(clientAddr string, session *fpvClientSession) (net.Conn, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	current, exists := f.clients[clientAddr]
	if !exists || current != session {
		return nil, false
	}

	return session.conn, session.isActive && session.conn != nil
}

func (f *fpv) markSessionDisconnected(clientAddr string, session *fpvClientSession) {
	f.mu.Lock()
	defer f.mu.Unlock()

	current, exists := f.clients[clientAddr]
	if !exists || current != session {
		return
	}

	session.isActive = false
	session.cancel()
	if session.conn != nil {
		session.conn.Close()
		session.conn = nil
	}
	delete(f.clients, clientAddr)
}

// tryConnect 尝试连接到所有配置的服务器
func (f *fpv) tryConnect(workers *sync.WaitGroup) {
	dialer := net.Dialer{Timeout: time.Second}
	for _, host := range f.config.FPV.Hosts {
		if f.ctx.Err() != nil {
			return
		}
		serverAddr := net.JoinHostPort(host, fmt.Sprintf("%d", f.config.FPV.Port))

		// 检查是否已经有活跃连接
		if f.hasActiveSession(serverAddr) {
			continue
		}

		conn, err := dialer.DialContext(f.ctx, "tcp", serverAddr)
		if err != nil {
			if f.ctx.Err() != nil {
				return
			}
			f.log.DialFailed(serverAddr, err)
			continue
		}

		session, isNew := f.getOrCreateSession(serverAddr)
		if !isNew {
			conn.Close()
			continue
		}

		if !f.attachSessionConn(serverAddr, session, conn) {
			conn.Close()
			continue
		}

		// uav_defender 平台建立连接后会忽略第一条响应，因此这里主动发送一个初始化回包，
		// 让后续 AT / 点频 / 恢复默认 等同步命令不被“首包忽略”吞掉。
		const initial = "AT+OK\r\n"
		if err := f.writeSessionPayload(serverAddr, session, initial); err != nil {
			f.log.Issue("发送初始化响应失败", serverAddr, err)
			f.markSessionDisconnected(serverAddr, session)
			continue
		}
		f.touchSession(serverAddr, session)

		f.log.Connected(serverAddr)
		f.log.TX(serverAddr, "初始化响应", len(initial))
		workers.Go(func() { f.handleReportData(serverAddr, session) })
		workers.Go(func() { f.handleDataReception(serverAddr, session) })
	}
}

// cleanupInactiveClients 清理不活跃的客户端连接
func (f *fpv) cleanupInactiveClients() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-f.ctx.Done():
			return
		case <-ticker.C:
			f.mu.Lock()
			now := time.Now()
			for addr, session := range f.clients {
				if now.Sub(session.lastSeen) > 60*time.Second {
					session.isActive = false
					session.cancel()
					if session.conn != nil {
						session.conn.Close()
						session.conn = nil
					}
					delete(f.clients, addr)
					f.log.Info("连接空闲超时", "peer", addr)
				}
			}
			f.mu.Unlock()
		}
	}
}

// handleReportData 处理上报告警数据
func (f *fpv) handleReportData(clientAddr string, session *fpvClientSession) {
	minSpeed := f.config.MinPushSpeed
	maxSpeed := f.config.MaxPushSpeed

	for {
		randomInterval := minSpeed + rand.Intn(maxSpeed-minSpeed+1)

		select {
		case <-session.ctx.Done():
			return
		case <-f.ctx.Done():
			return
		case <-time.After(time.Duration(randomInterval) * time.Millisecond):
			if _, active := f.snapshotSession(clientAddr, session); !active {
				return
			}

			data := f.mock.GenerateFPVWarningData().String()
			if err := f.writeSessionPayload(clientAddr, session, data); err != nil {
				f.log.Issue("发送告警数据失败", clientAddr, err)
				f.markSessionDisconnected(clientAddr, session)
				return
			}

			f.log.TX(clientAddr, "告警数据", len(data))

			// 更新最后活跃时间
			f.touchSession(clientAddr, session)
		}
	}
}

func (f *fpv) handleDataReception(clientAddr string, session *fpvClientSession) {
	conn, active := f.snapshotSession(clientAddr, session)
	if !active || conn == nil {
		return
	}

	reader := bufio.NewReader(conn)
	for {
		select {
		case <-session.ctx.Done():
			return
		case <-f.ctx.Done():
			return
		default:
			_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			line, err := reader.ReadString('\n')
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue
				}
				if session.ctx.Err() == nil {
					if errors.Is(err, io.EOF) {
						f.log.Info("对端已断开", "peer", clientAddr)
					} else {
						f.log.Issue("接收命令失败", clientAddr, err)
					}
				}
				f.markSessionDisconnected(clientAddr, session)
				return
			}

			command := strings.TrimSpace(line)
			if command == "" {
				continue
			}

			f.touchSession(clientAddr, session)
			f.log.RX(clientAddr, "命令", len(line))

			response, ok := f.buildCommandResponse(command)
			if !ok {
				f.log.Issue("忽略未知命令", clientAddr, nil)
				continue
			}

			if err := f.writeSessionPayload(clientAddr, session, response); err != nil {
				f.log.Issue("发送命令响应失败", clientAddr, err)
				f.markSessionDisconnected(clientAddr, session)
				return
			}

			f.touchSession(clientAddr, session)
			f.log.TX(clientAddr, "响应", len(response))
		}
	}
}

func (f *fpv) buildCommandResponse(command string) (string, bool) {
	switch {
	case command == "AT":
		return "AT+OK\r\n", true
	case strings.HasPrefix(command, "AT+POINT_FREQ="):
		return normalizeFPVResponse(f.mock.GenerateFPVData().String()), true
	case command == "AT+DEFAULT":
		return normalizeFPVResponse(f.mock.GenerateFPVData().String()), true
	default:
		return "", false
	}
}

func (f *fpv) writeSessionPayload(clientAddr string, session *fpvClientSession, payload string) error {
	conn, active := f.snapshotSession(clientAddr, session)
	if !active || conn == nil {
		return net.ErrClosed
	}

	session.writeMu.Lock()
	defer session.writeMu.Unlock()

	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := conn.Write([]byte(payload))
	return err
}

func (f *fpv) touchSession(clientAddr string, session *fpvClientSession) {
	f.mu.Lock()
	defer f.mu.Unlock()

	current, exists := f.clients[clientAddr]
	if !exists || current != session {
		return
	}

	session.lastSeen = time.Now()
}

func normalizeFPVResponse(response string) string {
	trimmed := strings.TrimRight(response, "\r\n")
	if trimmed == "" {
		return "\r\n"
	}
	return trimmed + "\r\n"
}
