package modules

import (
	"context"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (a *analysis) startUDP() {
	cfg := a.config.Analysis
	address := net.JoinHostPort(cfg.ListenHost, strconv.Itoa(cfg.Port))
	addr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		log.Printf("设备ID=%v [%s] 解析 UDP 监听地址 %s 失败: %v", a.deviceIDs, a.title, address, err)
		return
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Printf("设备ID=%v [%s] UDP 监听 %s 失败: %v", a.deviceIDs, a.title, address, err)
		return
	}
	log.Printf("设备ID=%v [%s] UDP 监听 %s，等待启动命令", a.deviceIDs, a.title, conn.LocalAddr())
	a.serveUDP(conn)
}

func (a *analysis) serveUDP(conn *net.UDPConn) {
	defer conn.Close()
	stopClosing := context.AfterFunc(a.ctx, func() { conn.Close() })
	defer stopClosing()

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
				log.Printf("设备ID=%v [%s] 接收 UDP 命令失败: %v", a.deviceIDs, a.title, err)
			}
			return
		}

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
			log.Printf("设备ID=%v [%s] 收到来自 %s 的 UDP 启动命令，开始上报", a.deviceIDs, a.title, peer)
			reports.Go(func() {
				a.reportData(ctx, addr.String(), func(dataType, payload string) bool {
					return a.sendUDPReport(ctx, conn, addr, dataType, payload)
				})
			})
		case "reboot":
			delay := rebootOfflineDuration(a.config.Analysis.RebootOfflineSeconds)
			log.Printf("设备ID=%v [%s] 收到来自 %s 的 UDP 重启命令，暂停上报 %s", a.deviceIDs, a.title, addr, delay)
			disconnect()
			if !waitForReboot(a.ctx, delay) {
				return
			}
			log.Printf("设备ID=%v [%s] UDP 重启完成，等待启动命令", a.deviceIDs, a.title)
		}
	}
}

func (a *analysis) sendUDPReport(ctx context.Context, conn *net.UDPConn, addr *net.UDPAddr, dataType, payload string) bool {
	if err := conn.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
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
			log.Printf("设备ID=%v [%s] 发送 UDP %s到 %s 失败: %v", a.deviceIDs, a.title, dataType, addr, err)
			break
		}
	}
	return true
}
