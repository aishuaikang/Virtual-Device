package engine

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/protocol"
	"virtual-device-ui/internal/utils"
)

func dhypPlatform(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestDHYPDemoIsScopedToOneSession(t *testing.T) {
	platform := dhypPlatform(t)
	cfg := config.DefaultConfig()
	cfg.DHYP.Port = platform.LocalAddr().(*net.UDPAddr).Port
	cfg.Analysis.Port = -1 // An unrelated, unfinished edit must not block standalone use.
	e := New()
	t.Cleanup(e.Stop)
	if err := e.SetDHYPDemo("circle"); err == nil {
		t.Fatal("accepted a demo before startup")
	}
	if err := e.StartModule("dhyp", cfg); err != nil {
		t.Fatal(err)
	}
	originalID := cfg.DHYP.DeviceID
	cfg.DHYP.DeviceID = "NEXT"
	for _, mode := range []string{"circle", "linear", "off", "fixed"} {
		if err := e.SetDHYPDemo(mode); err != nil {
			t.Fatal(err)
		}
		s := assertSessions(t, e, "dhyp")
		if s.DHYP == nil || s.DHYP.DeviceID != originalID || s.DHYP.Connected ||
			s.DHYP.Active != (mode != "off") || s.DHYP.Active && s.DHYP.Mode != mode {
			t.Fatalf("unexpected %s demo: %+v", mode, s.DHYP)
		}
		if len(s.DroneGroups) != 0 || s.DroneCount != 0 || s.GPS != nil {
			t.Fatalf("demo added unrelated targets or GPS data: %+v", s)
		}
	}
	if err := e.SetDHYPDemo("unknown"); err == nil || !e.GetStatus().DHYP.Active {
		t.Fatal("invalid demo changed the running device")
	}
	if err := e.StopModule("dhyp"); err != nil {
		t.Fatal(err)
	}
	if assertSessions(t, e).DHYP != nil || e.SetDHYPDemo("off") == nil {
		t.Fatal("stale device after stop")
	}
	if err := e.StartModule("dhyp", cfg); err != nil {
		t.Fatal(err)
	}
	if d := assertSessions(t, e, "dhyp").DHYP; d == nil || d.DeviceID != "NEXT" || d.Active || d.Connected {
		t.Fatalf("restart did not reset the device: %+v", d)
	}
}

func TestDHYPJoinsSceneAndReportsPlatformActivity(t *testing.T) {
	platform := dhypPlatform(t)
	cfg := dualSessionConfig(t)
	cfg.GPS.Position = &config.GPS{Lat: -33.8568, Lng: 151.2153}
	cfg.GPS.Altitude = 42.125
	cfg.AnalysisTargets.PredefinedDrones[0].DroneGPS = config.GPS{} // Use the automatic orbit around the station.
	cfg.DHYP.Enabled = true
	cfg.DHYP.Position = &config.GPS{Lat: 32, Lng: 118}
	cfg.DHYP.Port = platform.LocalAddr().(*net.UDPAddr).Port
	cfg.DHYP.SourceIP = "127.0.0.1"
	e := New()
	t.Cleanup(e.Stop)
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	if err := platform.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var buf [protocol.DHYPMaxPacket]byte
	n, device, err := platform.ReadFromUDP(buf[:])
	if err != nil || n < 9 || string(buf[6:9]) != "600" {
		t.Fatalf("expected an initial status report, got %d bytes, %v", n, err)
	}
	s := assertSessions(t, e, "detection", "analysis", "dhyp")
	if s.DHYP == nil || s.DHYP.Connected || s.DHYP.SourceIP != cfg.DHYP.SourceIP || s.DroneCount != 2 {
		t.Fatalf("unexpected initial scene: %+v", s)
	}
	if s.GPS != nil || s.DHYP.Station != *cfg.GPS.Position || s.DHYP.Position != s.DHYP.Station || s.DHYP.Altitude != cfg.GPS.Altitude {
		t.Fatalf("DHYP lost the station with GPS reporting disabled: %+v", s.DHYP)
	}
	drone := s.DroneGroups[1].Drones[0].Position
	if drone == nil || utils.CalculateDistance(s.DHYP.Station.Lat, s.DHYP.Station.Lng, drone.Lat, drone.Lng) > cfg.AnalysisTargets.MaxDistanceFromCenterPoint {
		t.Fatalf("target outside the shared station's flight radius: %+v", drone)
	}
	if err := e.SetDHYPDemo("circle"); err != nil {
		t.Fatal(err)
	}
	body := `{"sKey":"0123456789abcdef","iSwitch":0,"iWorkMode":0}`
	if _, err := platform.WriteToUDP(fmt.Appendf(nil, "FF%04d602%s", len(body), body), device); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		s = e.GetStatus()
		if s.DHYP.Connected && !s.DHYP.Active && s.DHYP.SentFrames >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("platform command not reflected in status: %+v", s.DHYP)
		}
		time.Sleep(time.Millisecond)
	}
	for _, row := range s.Modules {
		if row.Name == "dhyp" && (!row.Connected || row.ConnectionCount != 1 || row.SentCount != int64(s.DHYP.SentFrames) ||
			row.LastActivityAt == "" || row.LastActivityAt != s.DHYP.LastActivityAt) {
			t.Fatalf("inconsistent activity: %+v vs %+v", row, s.DHYP)
		}
	}
	e.Stop()
	if assertSessions(t, e).DHYP != nil {
		t.Fatal("DHYP snapshot survived scene stop")
	}
}

func TestDHYPStartupFailureRollsBackScene(t *testing.T) {
	cfg := dualSessionConfig(t)
	cfg.DHYP.Enabled = true
	cfg.DHYP.SourceIP = "192.0.2.123" // TEST-NET-1, not assigned to a local interface.
	e := New()
	t.Cleanup(e.Stop)
	if err := e.Start(cfg); err == nil || !strings.Contains(err.Error(), "dhyp:") {
		t.Fatalf("expected startup failure for unavailable source address, got %v", err)
	}
	assertSessions(t, e)
	cfg.DHYP.Enabled = false
	if err := e.Start(cfg); err != nil {
		t.Fatalf("failed startup left listeners open: %v", err)
	}
	assertSessions(t, e, "detection", "analysis")
}
