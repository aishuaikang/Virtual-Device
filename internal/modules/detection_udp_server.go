package modules

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/simlog"
	"virtual-device-ui/internal/utils"
)

type DetectionUDPServerModule interface {
	Prepare() error
	Start() error
	Stop()
	ClientCount() int
	Snapshot() DetectionStatusSnapshot
}

type DetectionStatusSnapshot struct {
	LastActivity    time.Time
	ClientAddresses []string
}

// clientSession 客户端会话
type clientSession struct {
	addr                *net.UDPAddr
	ctx                 context.Context
	cancel              context.CancelFunc
	lastSeen            time.Time
	isActive            bool
	mu                  sync.Mutex              // 保护会话的并发操作
	isRunning           bool                    // 标记任务是否已启动
	lastCommand         *utils.DetectionCommand // 保存最后一次命令
	fingerprintTraining bool
}

type detectionUDPServer struct {
	deviceId     int
	log          *simlog.Logger
	detectionCfg config.DetectionConfig

	udp    udpListener
	config *config.Config
	mock   mocks.MockDataGenerator

	clients               map[string]*clientSession // key: addr.String()
	clientMu              sync.RWMutex
	fingerprintMu         sync.RWMutex
	fingerprintAuthorized bool
	fingerprints          []string
	ctx                   context.Context
	cancel                context.CancelFunc
}

func NewDetectionUDPModule(cfg *config.Config, detectionCfg config.DetectionConfig, mock mocks.MockDataGenerator) DetectionUDPServerModule {
	ctx, cancel := context.WithCancel(context.Background())

	return &detectionUDPServer{
		deviceId:     detectionCfg.DeviceID,
		log:          ModuleTypeDetection.Logger(detectionCfg.DeviceID),
		detectionCfg: detectionCfg,
		config:       cfg,
		mock:         mock,
		clients:      make(map[string]*clientSession),
		ctx:          ctx,
		cancel:       cancel,
	}
}

func (f *detectionUDPServer) ClientCount() int {
	f.clientMu.RLock()
	defer f.clientMu.RUnlock()
	count := 0
	for _, s := range f.clients {
		if s.isActive {
			count++
		}
	}
	return count
}

func (f *detectionUDPServer) Snapshot() DetectionStatusSnapshot {
	f.clientMu.RLock()
	defer f.clientMu.RUnlock()

	snapshot := DetectionStatusSnapshot{
		ClientAddresses: make([]string, 0, len(f.clients)),
	}

	for addr, session := range f.clients {
		if !session.isActive {
			continue
		}

		snapshot.ClientAddresses = append(snapshot.ClientAddresses, fmt.Sprintf("device=%d %s:%d <- %s", f.deviceId, f.detectionCfg.Host, f.detectionCfg.Port, addr))
		if session.lastSeen.After(snapshot.LastActivity) {
			snapshot.LastActivity = session.lastSeen
		}
	}

	sort.Strings(snapshot.ClientAddresses)
	return snapshot
}

func (f *detectionUDPServer) touchSession(session *clientSession) {
	f.clientMu.Lock()
	defer f.clientMu.Unlock()

	session.lastSeen = time.Now()
	session.isActive = true
}

func (f *detectionUDPServer) Stop() {
	f.cancel()
	f.udp.close()
	f.clearSessions()
}

func (f *detectionUDPServer) clearSessions() {
	f.clientMu.Lock()
	sessions := f.clients
	f.clients = make(map[string]*clientSession)
	f.clientMu.Unlock()

	for _, session := range sessions {
		session.mu.Lock()
		session.isRunning = false
		if session.cancel != nil {
			session.cancel()
		}
		session.ctx = nil
		session.cancel = nil
		session.lastCommand = nil
		session.fingerprintTraining = false
		session.mu.Unlock()
	}
}

func (f *detectionUDPServer) Prepare() error {
	return f.udp.prepare(f.ctx, f.detectionCfg.Host, f.detectionCfg.Port)
}

func (f *detectionUDPServer) Start() error {
	if err := f.Prepare(); err != nil {
		if f.ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("启动 UDP 监听失败: %w", err)
	}

	defer f.log.Flush()
	f.log.Info("UDP 监听就绪", "local", f.udp.conn.LocalAddr())
	f.serveUDP(f.udp.conn)
	return nil
}

func (f *detectionUDPServer) serveUDP(conn *net.UDPConn) {
	defer conn.Close()

	var wg sync.WaitGroup
	wg.Go(f.cleanupInactiveClients)
	defer func() {
		f.cancel()
		wg.Wait()
	}()

	f.handleUDPConnection(conn)
}

// All datagrams, including replies and heartbeats, share the same accounting.
// Never send the payload to the logger, even when a reply echoes a command.
func (f *detectionUDPServer) sendDatagram(conn *net.UDPConn, addr *net.UDPAddr, kind string, payload []byte) bool {
	n, err := conn.WriteToUDP(payload, addr)
	if err != nil {
		f.log.Issue("发送"+kind+"失败", addr.String(), err)
		return false
	}
	f.log.TX(addr.String(), kind, n)
	return true
}

// handleUDPConnection 处理特定 UDP 连接的数据接收
func (f *detectionUDPServer) handleUDPConnection(conn *net.UDPConn) {
	var wg sync.WaitGroup
	defer func() {
		f.clearSessions()
		wg.Wait()
	}()

	buf := make([]byte, 1024)
	for {
		select {
		case <-f.ctx.Done():
			return
		default:
			n, addr, err := conn.ReadFromUDP(buf)
			if err != nil {
				if f.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
					return
				}
				f.log.Issue("接收 UDP 数据失败", "", err)
				continue
			}
			if f.ctx.Err() != nil {
				return
			}

			addrStr := addr.String()
			f.log.RX(addrStr, redactDetectionCommandForLog(buf[:n]), n)
			dataStr := utils.DetectionCommandString(buf[:n])
			if strings.TrimSpace(string(dataStr)) == "reboot" {
				delay := rebootOfflineDuration(f.detectionCfg.RebootOfflineSeconds)
				f.log.Info("重启，暂停上报", "peer", addrStr, "delay", delay)
				f.clearSessions()
				wg.Wait()
				if !waitForReboot(f.ctx, delay) {
					return
				}
				f.log.Info("重启完成，等待启动命令")
				continue
			}

			// 收到任意数据包都视为客户端活跃，避免首包解析失败时连接数一直为 0。
			session := f.getOrCreateSession(addr)
			if session == nil {
				return
			}
			f.touchSession(session)

			// 解析命令
			if f.handleFingerprintCommand(conn, addr, session, string(dataStr), &wg) {
				continue
			}
			command, err := dataStr.ParseCommand()
			if err != nil {
				// Parser errors may contain untrusted command arguments.
				f.log.Issue("命令格式无效", addrStr, nil)
				// 接收到后回复对方
				f.sendDatagram(conn, addr, "回显", buf[:n])
				continue
			}

			ack := buildDetectorCommandAck(f.deviceId, strings.TrimSpace(string(dataStr)))
			if !f.sendDatagram(conn, addr, "回执", []byte(ack)) {
				continue
			}

			// 使用会话锁防止并发操作
			session.mu.Lock()
			if session.fingerprintTraining && session.cancel != nil {
				session.cancel()
				session.fingerprintTraining = false
				session.isRunning = false
			}

			if command.Action == utils.ActionStop {
				if session.cancel != nil {
					session.cancel()
					f.log.Info("已停止上报", "peer", addrStr)
				} else {
					f.log.Debug("忽略重复停止命令", "peer", addrStr)
				}
				session.ctx = nil
				session.cancel = nil
				session.isRunning = false
				session.lastCommand = nil
				session.mu.Unlock()
				continue
			}

			// 检查是否需要重启任务
			needRestart := false
			if !session.isRunning {
				// 首次启动
				needRestart = true
				f.log.Info("开始上报", "peer", addrStr)
			} else if session.lastCommand != nil && command.TaskKey() != session.lastCommand.TaskKey() {
				// 命令变化，需要重启
				needRestart = true
				f.log.Info("上报任务已更新", "peer", addrStr)
				if session.cancel != nil {
					session.cancel()
					time.Sleep(10 * time.Millisecond) // 等待旧任务退出
				}
			} else {
				// 相同命令，只更新时间，不重启
				session.mu.Unlock()
				continue
			}

			// 启动或重启任务
			if needRestart {
				taskCtx, taskCancel := context.WithCancel(f.ctx)
				session.ctx = taskCtx
				session.cancel = taskCancel
				session.isRunning = true
				session.lastCommand = command

				// 启动心跳和命令处理 goroutine
				wg.Go(func() {
					f.handleHeartbeat(taskCtx, session, addr, conn)
				})

				wg.Go(func() {
					f.handleCommand(taskCtx, session, command, addr, conn)
				})
			}

			session.mu.Unlock()
		}
	}
}

// getOrCreateSession 获取或创建客户端会话
func (f *detectionUDPServer) getOrCreateSession(addr *net.UDPAddr) *clientSession {
	addrStr := addr.String()

	f.clientMu.Lock()
	defer f.clientMu.Unlock()

	if f.ctx.Err() != nil {
		return nil
	}
	session, exists := f.clients[addrStr]
	if !exists {
		session = &clientSession{
			addr:     addr,
			lastSeen: time.Now(),
			isActive: true,
		}
		f.clients[addrStr] = session
		f.log.Debug("新增客户端", "peer", addrStr, "clients", len(f.clients))
	}

	return session
}

// cleanupInactiveClients 清理不活跃的客户端
func (f *detectionUDPServer) cleanupInactiveClients() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-f.ctx.Done():
			return
		case <-ticker.C:
			sessionsToCancel := make([]*clientSession, 0)

			f.clientMu.Lock()
			now := time.Now()
			for addrStr, session := range f.clients {
				// 如果客户端超过60秒没有活动，则清理
				if now.Sub(session.lastSeen) > 60*time.Second {
					session.isActive = false
					delete(f.clients, addrStr)
					sessionsToCancel = append(sessionsToCancel, session)
					f.log.Debug("客户端超时", "peer", addrStr, "clients", len(f.clients))
				}
			}
			f.clientMu.Unlock()

			for _, session := range sessionsToCancel {
				session.mu.Lock()
				session.isRunning = false
				if session.cancel != nil {
					session.cancel()
				}
				session.ctx = nil
				session.cancel = nil
				session.lastCommand = nil
				session.mu.Unlock()
			}
		}
	}
}

// handleHeartbeat 处理心跳
func (f *detectionUDPServer) handleHeartbeat(ctx context.Context, session *clientSession, addr *net.UDPAddr, conn *net.UDPConn) {
	for {
		timer := time.NewTimer(time.Duration(f.detectionCfg.HeartbeatInterval) * time.Second)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return
		case <-timer.C:
			data := f.mock.GenerateDirectionHeartbeatData(f.deviceId)
			if !f.sendDatagram(conn, addr, "心跳", []byte(data.String())) {
				continue
			}
			f.touchSession(session)
		}
	}
}

// 处理命令
func (f *detectionUDPServer) handleCommand(ctx context.Context, session *clientSession, command *utils.DetectionCommand, addr *net.UDPAddr, conn *net.UDPConn) {
	minSpeed := f.config.MinPushSpeed
	maxSpeed := f.config.MaxPushSpeed
	nextInterval := func() time.Duration {
		return time.Duration(nextDetectionPushInterval(command, minSpeed, maxSpeed)) * time.Millisecond
	}
	timer := time.NewTimer(nextInterval())
	defer timer.Stop()

	// Saved fingerprint names belong to the library, never to the signal catalog.
	sendData := func(data fmt.Stringer) {
		if data == nil {
			return
		}
		// The receiver parses one target per datagram, including in a shared scan round.
		for _, payload := range strings.SplitAfter(data.String(), "\n") {
			if strings.TrimSpace(payload) == "" {
				continue
			}
			if !f.sendDatagram(conn, addr, "侦测数据", []byte(payload)) {
				continue
			}
			f.touchSession(session)
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if command.IsSpectrumAnalysis() {
				data := f.mock.GenerateSpectrumFrame(command)
				if f.sendDatagram(conn, addr, "频谱数据", data) {
					f.touchSession(session)
				}
			} else {
				sendData(f.mock.GenerateDetectionData(f.deviceId, command))
			}
			timer.Reset(nextInterval())
		}
	}
}

func nextDetectionPushInterval(command *utils.DetectionCommand, minSpeed int, maxSpeed int) int {
	if command != nil && command.IsSpectrumAnalysis() {
		// Real detector FFT packets are usually around 38-45ms apart, with
		// occasional longer gaps around 70-90ms.
		if rand.Intn(10) < 2 {
			return 70 + rand.Intn(21)
		}
		return 38 + rand.Intn(8)
	}

	if maxSpeed < minSpeed {
		maxSpeed = minSpeed
	}
	return minSpeed + rand.Intn(maxSpeed-minSpeed+1)
}
