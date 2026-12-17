package engine

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

func TestFPVVideoAndReportsHaveIndependentPorts(t *testing.T) {
	platform, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer platform.Close()
	cfg := config.DefaultConfig()
	cfg.FPV.Port = platform.Addr().(*net.TCPAddr).Port
	cfg.FPV.RTSPPort = 0 // Engine.Start allows OS-selected ports in loopback tests.
	cfg.MinPushSpeed, cfg.MaxPushSpeed = 20, 20
	onlyFPV, err := config.ModuleSnapshot(cfg, "fpv")
	if err != nil {
		t.Fatal(err)
	}
	e := New()
	defer e.Stop()
	if err := e.Start(onlyFPV); err != nil {
		t.Fatal(err)
	}
	url := assertSessions(t, e, "fpv").FPVRTSPURL
	var port int
	if _, err := fmt.Sscanf(url, "rtsp://127.0.0.1:%d/live/1_1", &port); err != nil || port <= 0 || port == cfg.FPV.Port {
		t.Fatalf("invalid FPV URL %q, platform port %d", url, cfg.FPV.Port)
	}
	deadline := time.Now().Add(3 * time.Second)
	platform.SetDeadline(deadline)
	conn, err := platform.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetReadDeadline(deadline)
	reader := bufio.NewReader(conn)
	if init, err := reader.ReadString('\n'); err != nil || init != "AT+OK\r\n" {
		t.Fatalf("platform initialization %q, %v", init, err)
	}
	if report, err := reader.ReadString('\n'); err != nil || !strings.HasPrefix(report, "Waring,Freq ") {
		t.Fatalf("platform report %q, %v", report, err)
	}
	for _, preset := range []string{"ridge", "vineyard", "coast", "forest"} {
		onlyFPV.FPV.VideoPreset = preset
		if err := e.UpdateRuntimeConfig(*onlyFPV); err != nil {
			t.Fatalf("switching to %s: %v", preset, err)
		}
		if got := e.GetStatus().FPVRTSPURL; got != url {
			t.Fatalf("changed URL after switching to %s: %q", preset, got)
		}
	}
	onlyFPV.FPV.VideoPreset = "../missing"
	if err := e.UpdateRuntimeConfig(*onlyFPV); err == nil || e.GetStatus().FPVRTSPURL != url {
		t.Fatal("invalid preset was accepted or broke the existing session")
	}
	if report, err := reader.ReadString('\n'); err != nil || !strings.HasPrefix(report, "Waring,Freq ") {
		t.Fatalf("changing video interrupted the original platform connection: %q, %v", report, err)
	}
	if err := e.StopModule("fpv"); err != nil {
		t.Fatal(err)
	}
	if got := assertSessions(t, e).FPVRTSPURL; got != "" {
		t.Fatalf("stale URL after stop: %s", got)
	}
	cfg.FPV.RTSPPort = port
	if err := e.StartModule("fpv", cfg); err != nil {
		t.Fatal(err)
	}
	if got := e.GetStatus().FPVRTSPURL; got != url {
		t.Fatalf("unexpected URL after restart: %q", got)
	}
	e.Stop()
}

func TestFPVVideoBindConflictAndOptOut(t *testing.T) {
	busy, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	cfg := dualSessionConfig(t)
	cfg.FPV.Enabled = true
	cfg.FPV.RTSPHost = "0.0.0.0"
	cfg.FPV.RTSPPort = busy.Addr().(*net.TCPAddr).Port
	e := New()
	defer e.Stop()
	if err := e.StartModule("detection", cfg); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("FPV RTSP 监听 0.0.0.0:%d", cfg.FPV.RTSPPort)
	if err := e.Start(cfg); !errors.Is(err, syscall.EADDRINUSE) || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected FPV listener error, got %v", err)
	}
	if status := assertSessions(t, e, "detection"); status.FPVRTSPURL != "" {
		t.Fatalf("published unavailable URL: %s", status.FPVRTSPURL)
	}
	cfg.FPV.RTSPEnabled = false
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	if status := assertSessions(t, e, "detection", "analysis", "fpv"); status.FPVRTSPURL != "" {
		t.Fatalf("video enabled despite opt-out: %s", status.FPVRTSPURL)
	}
	if err := e.StopModule("fpv"); err != nil {
		t.Fatal(err)
	}
	assertSessions(t, e, "detection", "analysis")
	cfg.FPV.RTSPEnabled = true
	if err := busy.Close(); err != nil {
		t.Fatal(err)
	}
	if err := e.StartModule("fpv", cfg); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("rtsp://127.0.0.1:%d/live/1_1", cfg.FPV.RTSPPort)
	if got := assertSessions(t, e, "detection", "analysis", "fpv").FPVRTSPURL; got != url {
		t.Fatalf("unexpected URL after the port became available: %q", got)
	}
	if err := e.StopModule("fpv"); err != nil {
		t.Fatal(err)
	}
	if assertSessions(t, e, "detection", "analysis").FPVRTSPURL != "" {
		t.Fatal("stale video URL while other modules are running")
	}
}
