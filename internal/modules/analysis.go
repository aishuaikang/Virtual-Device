package modules

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"math/rand"
	"net"
	"strings"
	"sync"
	"time"
	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"

	"github.com/sourcegraph/conc"
)

const (
	analysisHeartbeatInterval = 10 * time.Second
	analysisReconnectInterval = 5 * time.Second
)

type AnalysisModule interface {
	Start()
	Stop()
	ConnectedCount() int
}

type analysisClientSession struct {
	conn     net.Conn
	ctx      context.Context
	cancel   context.CancelFunc
	lastSeen time.Time
}

type analysis struct {
	deviceIDs         []int
	title             string
	heartbeatInterval time.Duration

	config       *config.Config
	mock         mocks.MockDataGenerator
	ctx          context.Context
	cancel       context.CancelFunc
	clients      map[string]*analysisClientSession
	rebootUntil  time.Time
	udpConnected bool
	mu           sync.RWMutex
}

func NewAnalysisModule(deviceIDs []int, mock mocks.MockDataGenerator) AnalysisModule {
	ctx, cancel := context.WithCancel(context.Background())

	return &analysis{
		deviceIDs:         deviceIDs,
		title:             "解析模块",
		heartbeatInterval: analysisHeartbeatInterval,
		config:            config.GetConfig(),
		mock:              mock,
		ctx:               ctx,
		cancel:            cancel,
		clients:           make(map[string]*analysisClientSession),
	}
}

func (a *analysis) ConnectedCount() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.ctx.Err() != nil {
		return 0
	}
	if a.udpConnected {
		return 1
	}
	return len(a.clients)
}

func (a *analysis) Stop() {
	a.cancel()
	a.mu.Lock()
	for addr, session := range a.clients {
		a.closeSessionLocked(addr, session)
	}
	a.mu.Unlock()
	log.Printf("设备ID=%v [%s] 模块已停止", a.deviceIDs, a.title)
}

func (a *analysis) Start() {
	log.Printf("设备ID=%v [%s] 模块启动", a.deviceIDs, a.title)
	if a.config.Analysis.Transport == config.AnalysisTransportUDPServer {
		a.startUDP()
		return
	}

	var wg conc.WaitGroup
	defer wg.Wait()
	wg.Go(a.cleanupInactiveClients)
	a.connectToClients(&wg)
}

func (a *analysis) addSession(clientAddr string, conn net.Conn) *analysisClientSession {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now()
	if a.ctx.Err() != nil || now.Before(a.rebootUntil) || a.clients[clientAddr] != nil {
		return nil
	}

	ctx, cancel := context.WithCancel(a.ctx)
	session := &analysisClientSession{
		conn:     conn,
		ctx:      ctx,
		cancel:   cancel,
		lastSeen: now,
	}
	a.clients[clientAddr] = session
	return session
}

func (a *analysis) canConnect(clientAddr string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.ctx.Err() != nil || time.Now().Before(a.rebootUntil) || a.clients[clientAddr] != nil {
		return false
	}
	if !a.rebootUntil.IsZero() {
		a.rebootUntil = time.Time{}
		log.Printf("设备ID=%v [%s] 重启完成，开始重连", a.deviceIDs, a.title)
	}
	return true
}

func (a *analysis) closeSessionLocked(clientAddr string, session *analysisClientSession) {
	session.cancel()
	session.conn.Close()
	delete(a.clients, clientAddr)
}

func (a *analysis) markSessionDisconnected(clientAddr string, session *analysisClientSession) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.clients[clientAddr] == session {
		a.closeSessionLocked(clientAddr, session)
	}
}

func (a *analysis) handleTCPCommands(clientAddr string, session *analysisClientSession) {
	defer a.markSessionDisconnected(clientAddr, session)

	scanner := bufio.NewScanner(session.conn)
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) == "reboot" {
			a.rebootTCP(clientAddr, session)
			return
		}
	}
}

func (a *analysis) rebootTCP(clientAddr string, source *analysisClientSession) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx.Err() != nil || a.clients[clientAddr] != source {
		return
	}

	delay := rebootOfflineDuration(a.config.Analysis.RebootOfflineSeconds)
	a.rebootUntil = time.Now().Add(delay)
	for addr, session := range a.clients {
		a.closeSessionLocked(addr, session)
	}
	log.Printf("设备ID=%v [%s] 收到来自 %s 的重启命令，断开连接 %s", a.deviceIDs, a.title, clientAddr, delay)
}

// connectToClients 连接到配置的服务器
func (a *analysis) connectToClients(wg *conc.WaitGroup) {
	a.tryConnect(wg)
	ticker := time.NewTicker(analysisReconnectInterval)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.tryConnect(wg)
		}
	}
}

// tryConnect 尝试连接到所有配置的服务器
func (a *analysis) tryConnect(wg *conc.WaitGroup) {
	dialer := net.Dialer{Timeout: time.Second}
	for _, host := range a.config.Analysis.Hosts {
		serverAddr := net.JoinHostPort(host, fmt.Sprintf("%d", a.config.Analysis.Port))
		if !a.canConnect(serverAddr) {
			continue
		}

		conn, err := dialer.DialContext(a.ctx, "tcp", serverAddr)
		if err != nil {
			log.Printf("设备ID=%v\thost=%s\tport=%d [%s] 连接失败: %v", a.deviceIDs, host, a.config.Analysis.Port, a.title, err)
			continue
		}

		session := a.addSession(serverAddr, conn)
		if session == nil {
			conn.Close()
			continue
		}

		log.Printf("设备ID=%v\thost=%s\tport=%d [%s] 连接成功", a.deviceIDs, host, a.config.Analysis.Port, a.title)
		wg.Go(func() { a.handleReportData(serverAddr, session) })
		wg.Go(func() { a.handleTCPCommands(serverAddr, session) })
	}
}

// cleanupInactiveClients 清理不活跃的客户端连接
func (a *analysis) cleanupInactiveClients() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.mu.Lock()
			now := time.Now()
			for addr, session := range a.clients {
				if now.Sub(session.lastSeen) > 60*time.Second {
					a.closeSessionLocked(addr, session)
					log.Printf("设备ID=%v [%s] 清理不活跃客户端: %s", a.deviceIDs, a.title, addr)
				}
			}
			a.mu.Unlock()
		}
	}
}

// handleReportData 处理上报解析数据
func (a *analysis) handleReportData(clientAddr string, session *analysisClientSession) {
	a.reportData(session.ctx, clientAddr, func(dataType, payload string) bool {
		return a.sendSessionData(clientAddr, session, dataType, payload)
	})
}

func (a *analysis) reportData(ctx context.Context, clientAddr string, send func(dataType, payload string) bool) {
	minSpeed := a.config.MinPushSpeed
	maxSpeed := a.config.MaxPushSpeed
	heartbeatInterval := a.heartbeatInterval
	if heartbeatInterval <= 0 {
		heartbeatInterval = analysisHeartbeatInterval
	}

	log.Printf("设备ID=%v [%s] 数据发送协程开始运行，目标: %s, 发送间隔: %d-%dms, 心跳间隔: %s", a.deviceIDs, a.title, clientAddr, minSpeed, maxSpeed, heartbeatInterval)

	sendCount := 0
	heartbeatSequence := 0
	reportTimer := time.NewTimer(a.nextReportInterval(minSpeed, maxSpeed))
	heartbeatTicker := time.NewTicker(heartbeatInterval)
	defer reportTimer.Stop()
	defer heartbeatTicker.Stop()

	flightReports := mocks.NewDroneReports(a.mock)
	defer flightReports.Stop()
	deviceField := fmt.Sprintf("device=%d,", a.deviceIDs[0])
	sendData := func(packet fmt.Stringer) bool {
		if packet == nil {
			return true
		}
		// 每轮只生成一次，逐设备复制报文，保持无人机数据与加密内容一致。
		data := packet.String()
		for _, deviceID := range a.deviceIDs {
			payload := strings.ReplaceAll(data, deviceField, fmt.Sprintf("device=%d,", deviceID))
			if !send("业务数据", payload) {
				return false
			}
			sendCount++
			if sendCount%100 == 0 {
				log.Printf("设备ID=%v [%s] 已发送 %d 条数据到 %s", a.deviceIDs, a.title, sendCount, clientAddr)
			}
		}
		return true
	}

	for {
		flightReady, reportingChanged := flightReports.Wait()
		select {
		case <-ctx.Done():
			log.Printf("设备ID=%v [%s] 数据发送协程退出（session取消），目标: %s, 已发送: %d条", a.deviceIDs, a.title, clientAddr, sendCount)
			return
		case <-reportingChanged:
			continue
		case <-flightReady:
			if !sendData(flightReports.Generate(a.deviceIDs[0])) {
				return
			}
		case <-reportTimer.C:
			if !sendData(a.mock.GenerateAnalysisData(a.deviceIDs[0])) {
				return
			}
			reportTimer.Reset(a.nextReportInterval(minSpeed, maxSpeed))
		case <-heartbeatTicker.C:
			heartbeatSequence++
			frequencyMHz := 1900 + rand.Intn(51)
			temperature := 18 + rand.Intn(38)
			for _, deviceID := range a.deviceIDs {
				heartbeat := formatAnalysisHeartbeat(deviceID, heartbeatSequence, frequencyMHz, temperature)
				if !send("心跳", heartbeat) {
					return
				}
			}
		}
	}
}

func (a *analysis) nextReportInterval(minSpeed, maxSpeed int) time.Duration {
	return time.Duration(minSpeed+rand.Intn(maxSpeed-minSpeed+1)) * time.Millisecond
}

func (a *analysis) sendSessionData(clientAddr string, session *analysisClientSession, dataType, payload string) bool {
	if session.ctx.Err() != nil {
		return false
	}
	conn := session.conn

	if err := conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		log.Printf("设备ID=%v [%s] 设置%s写入超时失败，目标: %s, 错误: %v", a.deviceIDs, a.title, dataType, clientAddr, err)
		a.markSessionDisconnected(clientAddr, session)
		return false
	}
	if _, err := conn.Write([]byte(payload)); err != nil {
		log.Printf("设备ID=%v [%s] 发送%s到 %s 失败: %v", a.deviceIDs, a.title, dataType, clientAddr, err)
		a.markSessionDisconnected(clientAddr, session)
		return false
	}

	a.mu.Lock()
	current, exists := a.clients[clientAddr]
	if exists && current == session {
		session.lastSeen = time.Now()
	}
	a.mu.Unlock()
	return true
}

func formatAnalysisHeartbeat(deviceID, sequence, frequencyMHz, temperature int) string {
	return fmt.Sprintf("#=%d, device=%d, Heart Beat, %d-%d\r\n", sequence, deviceID, frequencyMHz, temperature)
}
