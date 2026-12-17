package engine

import (
	"fmt"
	"math"
	"net"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"
)

func reserveUDPPort(t *testing.T) int {
	t.Helper()

	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("reserve udp port: %v", err)
	}
	port := listener.LocalAddr().(*net.UDPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("close reserved udp port: %v", err)
	}
	return port
}

func writeUDPCommand(t *testing.T, conn *net.UDPConn, command []byte, label string) {
	t.Helper()

	if _, err := conn.Write(command); err != nil {
		if strings.Contains(err.Error(), "connection refused") {
			return
		}
		t.Fatalf("send detection command %s: %v", label, err)
	}
}

func TestGetStatusMarksDetectionConnectedAfterUDPCommand(t *testing.T) {
	portA := reserveUDPPort(t)
	portB := reserveUDPPort(t)
	for portB == portA {
		portB = reserveUDPPort(t)
	}

	cfg := config.DefaultConfig()
	cfg.GPS.Enabled, cfg.DHYP.Enabled = false, false
	cfg.Analysis.Enabled = false
	cfg.FPV.Enabled = false
	cfg.OmnidirectionalDefense.Enabled = false
	cfg.DirectionalDefense.Enabled = false
	cfg.PrecisionDF.Enabled = false
	cfg.DirectionalNarrowbandDefense.Enabled = false
	cfg.Detections = []config.DetectionConfig{
		{
			Enabled:           true,
			DeviceID:          2000,
			DroneCount:        1,
			Host:              "127.0.0.1",
			Port:              portA,
			HeartbeatInterval: 1,
		},
		{
			Enabled:           true,
			DeviceID:          2001,
			DroneCount:        1,
			Host:              "127.0.0.1",
			Port:              portB,
			HeartbeatInterval: 1,
		},
	}

	e := New()
	if err := e.Start(cfg); err != nil {
		t.Fatalf("start engine: %v", err)
	}
	defer e.Stop()

	connA, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: portA})
	if err != nil {
		t.Fatalf("dial udp server a: %v", err)
	}
	defer connA.Close()

	connB, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: portB})
	if err != nil {
		t.Fatalf("dial udp server b: %v", err)
	}
	defer connB.Close()

	command := []byte("start -freq 5840 -set_ant 255 -turn_on_gpio 3")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		writeUDPCommand(t, connA, command, "a")
		writeUDPCommand(t, connB, []byte("st -freq 3,-fpv_only 1,-rx2 2 -gain 70,-switch 1"), "b")

		status := e.GetStatus()
		for _, mod := range status.Modules {
			if mod.Name != "detection" {
				continue
			}
			if mod.ConnectionCount >= 2 && mod.Connected && len(mod.ClientAddresses) >= 2 && mod.LastActivityAt != "" {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}

	status := e.GetStatus()
	t.Fatalf("expected detection module to become connected after udp command, got %#v", status)
}

func startLoopbackReports(t *testing.T, port int) *net.UDPConn {
	t.Helper()
	conn, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("start")); err != nil {
		t.Fatal(err)
	}
	return conn
}

func readLoopbackReport(t *testing.T, conn *net.UDPConn, marker string) string {
	t.Helper()
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			t.Fatalf("waiting for %q: %v", marker, err)
		}
		if packet := string(buf[:n]); strings.Contains(packet, marker) {
			return packet
		}
	}
}

func TestDetectionSignalMatchesUDPReport(t *testing.T) {
	cfg := dualSessionConfig(t)
	cfg.DetectionTargets.MinPushSpeed, cfg.DetectionTargets.MaxPushSpeed = 200, 200
	e := New()
	t.Cleanup(e.Stop)
	if err := e.StartModule("detection", cfg); err != nil {
		t.Fatal(err)
	}
	group := e.GetStatus().DroneGroups[0]
	if group.Module != "detection" || len(group.DeviceIDs) != 1 || group.DeviceIDs[0] != cfg.Detections[0].DeviceID || len(group.Drones) != 1 {
		t.Fatalf("unexpected detection group: %+v", group)
	}
	assertSignalOnly(t, e, group.Drones[0])
	conn := startLoopbackReports(t, cfg.Detections[0].Port)
	packet := readLoopbackReport(t, conn, "model=")
	live := e.GetStatus().DroneGroups[0].Drones[0]
	assertSignalOnly(t, e, live)
	if live.ID != group.Drones[0].ID || live.SignalID == "" || live.Model != "eWifi_5M" || live.BandwidthMHz != 5 || live.Freq != 5745 {
		t.Fatalf("wrong detector sample: %+v", live)
	}
	for _, field := range []string{
		"model=" + live.Model + ",", fmt.Sprintf("freq=%.1f, rssi=%.1f,", live.Freq, live.RSSI),
		"id=" + live.SignalID + ",", "seq=", "bw=5M,", "gpio=",
	} {
		if !strings.Contains(packet, field) {
			t.Fatalf("expected %q in %q", field, packet)
		}
	}
	for _, field := range []string{"sn=", "serial=", "GPS=", "speed=", "direc="} {
		if strings.Contains(packet, field) {
			t.Fatalf("unexpected analysis field %q in %q", field, packet)
		}
	}
}

func TestLiveDroneStatusMatchesControlledUDPReport(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	drone := e.GetStatus().DroneGroups[1].Drones[0]
	if drone.Serial != analysisSerial || drone.Model != "DJI Mini 3 Pro" || drone.Position == nil || *drone.Position != cfg.CenterPoint {
		t.Fatalf("unexpected initial analysis sample: %+v", drone)
	}
	speed := 20.0
	if err := e.SetDroneFlight(drone.ID, 90, &speed, true); err != nil {
		t.Fatal(err)
	}
	if err := e.SetDroneReporting(drone.ID, "fixed", 5); err != nil {
		t.Fatal(err)
	}
	const multiplier = 5
	if err := e.SetFlightSpeed(multiplier); err != nil {
		t.Fatal(err)
	}
	conn := startLoopbackReports(t, cfg.Analysis.Port)
	readLoopbackReport(t, conn, "RID ssid=")
	first := e.GetStatus().DroneGroups[1].Drones[0]
	if first.Position == nil {
		t.Fatal("missing first report position")
	}
	if err := e.StopModule("detection"); err != nil {
		t.Fatal(err)
	}
	packet := readLoopbackReport(t, conn, "RID ssid=")
	live := e.GetStatus().DroneGroups[0].Drones[0]
	if live.ID != drone.ID || live.Position == nil || live.Heading == nil || *live.Heading != 90 || !live.Manual ||
		live.Speed == nil || *live.Speed != speed || live.Protocol != "RID" || live.ReportHz != 5 {
		t.Fatalf("manual flight or GPS missing from live status: %+v", live)
	}
	from, err := time.Parse(time.RFC3339Nano, first.SampleAt)
	if err != nil {
		t.Fatal(err)
	}
	to, err := time.Parse(time.RFC3339Nano, live.SampleAt)
	if err != nil {
		t.Fatal(err)
	}
	// 5x advances motion by five simulated seconds per wall second, while
	// the independently scheduled 5 Hz reports stay 200 ms apart.
	elapsed := to.Sub(from)
	distance := utils.CalculateDistance(first.Position.Lat, first.Position.Lng, live.Position.Lat, live.Position.Lng)
	if elapsed < 190*time.Millisecond || math.Abs(distance-speed*multiplier*elapsed.Seconds()) > 0.25 ||
		live.Position.Lng <= first.Position.Lng || math.Abs(live.Position.Lat-first.Position.Lat) > 0.000001 {
		t.Fatalf("unexpected eastbound flight over %v: %.2f m from %+v to %+v", elapsed, distance, first.Position, live.Position)
	}
	for _, field := range []string{
		"serial=" + analysisSerial + ",", "model=" + live.Model + ",",
		fmt.Sprintf("drone_GPS=%.6f,%.6f,", live.Position.Lng, live.Position.Lat),
		fmt.Sprintf("rssi=%.0f, freq=%.1f", live.RSSI, live.Freq), "speed=20.0,", "direc=90,",
	} {
		if !strings.Contains(packet, field) {
			t.Fatalf("status did not match %q in %q", field, packet)
		}
	}
}
