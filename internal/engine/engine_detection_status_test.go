package engine

import (
	"fmt"
	"math"
	"net"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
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

func TestLiveDroneStatusMatchesControlledUDPReport(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.Analysis.Enabled = false
	cfg.FPV.Enabled = false
	cfg.OmnidirectionalDefense.Enabled = false
	cfg.DirectionalDefense.Enabled = false
	cfg.PrecisionDF.Enabled = false
	cfg.DirectionalNarrowbandDefense.Enabled = false
	cfg.JointDirection.Enabled = false
	cfg.RandomDroneRefreshInterval = 0
	cfg.MinPushSpeed, cfg.MaxPushSpeed = 200, 200
	const serial = "SIMULATED-0001"
	position := config.GPS{Lng: 121.513321, Lat: 31.334805}
	cfg.PredefinedDrones = []config.PredefinedDrone{{Serial: serial, Model: "Mini 3 Pro", Freq: 5745, RSSI: -56, DroneGPS: position}}
	port := reserveUDPPort(t)
	cfg.Detections = []config.DetectionConfig{{Enabled: true, DeviceID: 2000, Host: "127.0.0.1", Port: port, DroneCount: 1, HeartbeatInterval: 1}}

	e := New()
	if err := e.Start(cfg); err != nil {
		t.Fatalf("start engine: %v", err)
	}
	t.Cleanup(e.Stop)
	groups := e.GetStatus().DroneGroups
	if len(groups) != 1 || groups[0].Module != "detection" || len(groups[0].DeviceIDs) != 1 || groups[0].DeviceIDs[0] != 2000 || len(groups[0].Drones) != 1 {
		t.Fatalf("unexpected initial drone groups: %+v", groups)
	}
	drone := groups[0].Drones[0]
	if drone.Serial != serial || drone.Position == nil || *drone.Position != position {
		t.Fatalf("expected initial drone position and serial: %+v", drone)
	}
	speed := 20.0
	if err := e.SetDroneFlight(drone.ID, 90, &speed, true); err != nil {
		t.Fatalf("set eastbound flight: %v", err)
	}

	conn, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: port})
	if err != nil {
		t.Fatalf("dial simulator: %v", err)
	}
	defer conn.Close()
	buf := make([]byte, 1024)
	deadline := time.Now().Add(3 * time.Second)
	started := false
	for time.Now().Before(deadline) {
		if !started {
			writeUDPCommand(t, conn, []byte("start"), "scan")
		}
		if err := conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		n, err := conn.Read(buf)
		if err != nil {
			continue
		}
		started = true
		payload := string(buf[:n])
		if !strings.Contains(payload, "sn="+serial+",") {
			continue
		}
		live := e.GetStatus().DroneGroups[0].Drones[0]
		if live.Position == nil || live.Heading == nil || *live.Heading != 90 || !live.Manual || live.SampleAt == "" || live.Speed == nil || *live.Speed != speed {
			t.Fatalf("manual flight or GPS missing from live status: %+v", live)
		}
		if live.Position.Lng <= position.Lng || math.Abs(live.Position.Lat-position.Lat) > 0.000001 {
			t.Fatalf("drone did not advance east: start=%+v live=%+v", position, *live.Position)
		}
		for _, field := range []string{
			fmt.Sprintf("drone_GPS=%.6f,%.6f,", live.Position.Lng, live.Position.Lat),
			fmt.Sprintf("freq=%.1f, rssi=%.1f, id=%s,", live.Freq, live.RSSI, live.SignalID),
			"model=" + live.Model + ",",
		} {
			if !strings.Contains(payload, field) {
				t.Fatalf("status did not match %q in %q", field, payload)
			}
		}
		e.Stop()
		if len(e.GetStatus().DroneGroups) != 0 || e.SetDroneHeading(drone.ID, 180, true) == nil {
			t.Fatal("stopped simulator still exposes controllable drones")
		}
		return
	}
	t.Fatal("no simulated drone report received over loopback")
}
