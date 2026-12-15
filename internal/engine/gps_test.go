package engine

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

func TestGPSJoinsTheSceneWithoutAddingFlightTargets(t *testing.T) {
	receiver, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	cfg := dualSessionConfig(t)
	cfg.GPS = config.GPSConfig{
		Enabled: true, Host: "127.0.0.1", Port: receiver.Addr().(*net.TCPAddr).Port,
		SourceIP: "127.0.0.1", Altitude: 42.125,
	}
	cfg.AnalysisTargets.CenterPoint = config.GPS{Lat: -33.85, Lng: -70.75}
	if err := config.ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	e := New()
	defer e.Stop()
	for range 2 {
		if err := e.Start(cfg); err != nil {
			t.Fatal(err)
		}
		if err := receiver.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		conn, err := receiver.AcceptTCP()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(conn)
		message, err := reader.ReadString('\n')
		if err != nil || !strings.HasPrefix(message, "$GNGGA,") ||
			!strings.Contains(message, ",3351.000000,S,07045.000000,W,1,08,0.9,42.125,M,") {
			t.Fatalf("unexpected GPS fix %q, %v", message, err)
		}
		if err := e.SetFlightSpeed(10); err != nil {
			t.Fatal(err)
		}
		s := assertSessions(t, e, "detection", "analysis", "gps")
		if len(s.DroneGroups) != 2 || s.DroneCount != 2 || s.FlightSpeed != 10 || s.GPS == nil ||
			s.GPS.SourceIP != "127.0.0.1" || s.GPS.Position != cfg.AnalysisTargets.CenterPoint || s.GPS.Altitude != 42.125 {
			t.Fatalf("mixed station and aircraft data: %+v", s)
		}
		for _, row := range s.Modules {
			if row.Name == "gps" && (!row.Connected || row.ConnectionCount != 1) {
				t.Fatalf("unexpected connection state %+v", row)
			}
		}
		s.GPS.Position.Lat = 55
		if e.GetStatus().GPS.Position.Lat != -33.85 || cfg.GPS.Position != nil {
			t.Fatal("shared mutable GPS snapshot")
		}
		e.Stop()
		if stopped := assertSessions(t, e); stopped.GPS != nil {
			t.Fatal("GPS survived stop")
		}
		if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
			t.Fatalf("GPS socket still open: %v", err)
		}
		conn.Close()
	}
}

func TestMissingSourceIPRollsBackGPSBeforeSending(t *testing.T) {
	cfg := dualSessionConfig(t)
	// A multicast address cannot be a local unicast address. Engine.Start is
	// intentionally exercised without the editor's earlier validation pass.
	cfg.GPS = config.GPSConfig{Enabled: true, Host: "127.0.0.1", Port: cfg.Analysis.Port, SourceIP: "224.0.0.1"}
	e := New()
	defer e.Stop()
	if err := e.Start(cfg); err == nil || !strings.Contains(err.Error(), "GPS 本机 IP") {
		t.Fatalf("source validation: %v", err)
	}
	assertSessions(t, e)
	cfg.GPS.Enabled = false
	if err := e.Start(cfg); err != nil {
		t.Fatal("rolled back listeners still busy:", err)
	}
	assertSessions(t, e, "detection", "analysis")
}
