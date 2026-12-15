package modules

import (
	"net"
	"testing"
	"time"
	"virtual-device-ui/internal/config"
)

func TestAnalysisUDPRebootsSilently(t *testing.T) {
	const report = "num=1, device=2222, serial=drone-1, freq=2437.0, rssi=-65,\r\n"
	generator := &analysisReportGenerator{report: func(_, _ int) string { return report }}
	cfg := &config.Config{
		MinPushSpeed: 30,
		MaxPushSpeed: 30,
		Analysis: config.AnalysisConfig{
			Transport:            config.AnalysisTransportUDPServer,
			ListenHost:           "127.0.0.1",
			RebootOfflineSeconds: testUDPRebootOfflineSeconds,
		},
	}
	module := NewAnalysisModule(cfg, []int{2222}, generator).(*analysis)
	module.heartbeatInterval = time.Hour
	client := startUDPTestServer(t, module, &module.udp, module.Start)
	writeRebootProbe(t, client, "start")
	isReport := func(message string) bool { return message == report }
	if message := waitForUDPText(t, client, time.Second, isReport); message == "" {
		t.Fatal("expected parser reports before reboot")
	}

	rebootStarted := time.Now()
	writeRebootProbe(t, client, "reboot")
	waitForRebootProbeConnections(t, module.ConnectedCount, 0)
	newClient := dialUDPTestClient(t, client.RemoteAddr().(*net.UDPAddr))
	writeRebootProbe(t, newClient, "start")
	assertRebootUDPSilence(t, client, func(data []byte) bool { return isReport(string(data)) })
	assertRebootUDPSilence(t, newClient, func([]byte) bool { return false })
	if message := waitForUDPText(t, newClient, 2*time.Second, isReport); message == "" {
		t.Fatal("expected parser reports after the edge client sent a new start command")
	}
	if elapsed := time.Since(rebootStarted); elapsed < testUDPRebootOfflineSeconds*time.Second {
		t.Fatalf("parser reported too soon after reboot: %v", elapsed)
	}
	if count := module.ConnectedCount(); count != 1 {
		t.Fatalf("connection count after reboot = %d, want 1", count)
	}

	writeRebootProbe(t, newClient, "reboot")
	waitForRebootProbeConnections(t, module.ConnectedCount, 0)
}
