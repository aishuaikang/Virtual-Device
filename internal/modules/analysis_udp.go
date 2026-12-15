package modules

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"

	"virtual-device-ui/internal/config"
)

func (a *analysis) Prepare() error {
	cfg := a.config.Analysis
	if cfg.Transport != config.AnalysisTransportUDPServer {
		return a.ctx.Err()
	}
	return a.udp.prepare(a.ctx, cfg.ListenHost, cfg.Port)
}

func (a *analysis) startUDP() {
	if err := a.Prepare(); err != nil {
		if a.ctx.Err() == nil {
			a.log.Error("UDP 监听失败", "err", err)
		}
		return
	}
	conn := a.udp.conn
	a.log.Info("UDP 监听就绪", "local", conn.LocalAddr())
	a.serveUDP(conn)
}

func (a *analysis) serveUDP(conn *net.UDPConn) {
	defer conn.Close()

	var reports sync.WaitGroup
	var cancelReports context.CancelFunc
	var peer string
	disconnect := func() {
		if cancelReports == nil {
			return
		}
		cancelReports()
		reports.Wait()
		cancelReports = nil
		peer = ""
		a.mu.Lock()
		a.udpConnected = false
		a.mu.Unlock()
	}
	defer disconnect()

	buf := make([]byte, 1024)
	for a.ctx.Err() == nil {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if a.ctx.Err() == nil {
				a.log.Error("接收 UDP 命令失败", "err", err)
			}
			return
		}

		a.log.RX(addr.String(), "命令", n)
		switch strings.TrimSpace(string(buf[:n])) {
		case "start":
			if peer == addr.String() {
				continue
			}
			disconnect()
			ctx, cancel := context.WithCancel(a.ctx)
			cancelReports = cancel
			peer = addr.String()
			a.mu.Lock()
			a.udpConnected = true
			a.mu.Unlock()
			a.log.Info("开始上报", "peer", peer)
			reports.Go(func() {
				a.reportData(ctx, func(dataType, payload string) bool {
					return a.sendUDPReport(ctx, conn, addr, dataType, payload)
				})
			})
		case "reboot":
			delay := rebootOfflineDuration(a.config.Analysis.RebootOfflineSeconds)
			a.log.Info("重启，暂停上报", "peer", addr, "delay", delay)
			disconnect()
			if !waitForReboot(a.ctx, delay) {
				return
			}
			a.log.Info("重启完成，等待启动命令")
		}
	}
}

func (a *analysis) sendUDPReport(ctx context.Context, conn *net.UDPConn, addr *net.UDPAddr, dataType, payload string) bool {
	if err := conn.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		a.log.Issue("设置写入超时失败", addr.String(), err)
		return false
	}
	for message := range strings.SplitAfterSeq(payload, "\n") {
		if ctx.Err() != nil {
			return false
		}
		if message == "" {
			continue
		}
		if _, err := conn.WriteToUDP([]byte(message), addr); err != nil {
			a.log.Issue("发送"+dataType+"失败", addr.String(), err)
			break
		}
		a.log.TX(addr.String(), dataType, len(message))
	}
	return true
}
