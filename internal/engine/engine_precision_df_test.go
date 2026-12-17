//go:build integration

package engine

import (
	"encoding/binary"
	"io"
	"math"
	"net"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/protocol"
)

func TestDetectionAndPrecisionDFReportTheSameStationWithoutGPS(t *testing.T) {
	cfg := precisionDFEngineConfig()
	cfg.GPS.Position, cfg.GPS.Altitude = &config.GPS{Lat: -33.856843, Lng: 151.215398}, -12.375
	d := &cfg.Detections[0]
	d.Enabled, d.Host, d.Port, d.HeartbeatInterval = true, "127.0.0.1", reserveUDPPort(t), 1
	e := New()
	if err := e.Start(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Stop)
	status := e.GetStatus()
	if status.GPS != nil || status.PrecisionDF == nil {
		t.Fatalf("unexpected station consumers: %+v", status)
	}
	detector := startLoopbackReports(t, d.Port)
	connect := func(address string) net.Conn {
		t.Helper()
		conn, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	command := connect(status.PrecisionDF.CommandAddress)
	if _, err := protocol.ReadPrecisionDFCommand(command); err != nil {
		t.Fatal(err)
	}
	data := connect(status.PrecisionDF.DataAddress)
	enable, err := protocol.EncodePrecisionDFCommand("GET:GNSS ON")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := command.Write(enable); err != nil {
		t.Fatal(err)
	}
	var header [288]byte
	if _, err := io.ReadFull(data, header[:]); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(header[28:32]) != 101 || binary.LittleEndian.Uint32(header[12:16]) != 40 {
		t.Fatalf("expected a GNSS frame, got header %x", header[:32])
	}
	var payload [40]byte
	if _, err := io.ReadFull(data, payload[:]); err != nil {
		t.Fatal(err)
	}
	if math.Float64frombits(binary.LittleEndian.Uint64(payload[4:12])) != cfg.GPS.Position.Lng ||
		math.Float64frombits(binary.LittleEndian.Uint64(payload[12:20])) != cfg.GPS.Position.Lat ||
		math.Float32frombits(binary.LittleEndian.Uint32(payload[20:24])) != float32(cfg.GPS.Altitude) {
		t.Fatalf("receiver ignored station: %x", payload)
	}
	if heartbeat := readLoopbackReport(t, detector, "Heart_Beat_"); !strings.Contains(heartbeat, "longi=151.215398, lati=-33.856843") {
		t.Fatalf("detector ignored station: %s", heartbeat)
	}
}

func precisionDFEngineConfig() *config.Config {
	cfg := config.DefaultConfig()
	cfg.GPS.Enabled, cfg.DHYP.Enabled = false, false
	cfg.Analysis.Enabled, cfg.FPV.Enabled, cfg.OmnidirectionalDefense.Enabled, cfg.DirectionalDefense.Enabled = false, false, false, false
	cfg.DirectionalNarrowbandDefense.Enabled = false
	for i := range cfg.Detections {
		cfg.Detections[i].Enabled = false
	}
	cfg.RandomDroneRefreshInterval = 0
	cfg.PrecisionDF.Enabled, cfg.PrecisionDF.Host = true, "127.0.0.1"
	cfg.PrecisionDF.CommandPort, cfg.PrecisionDF.DataPort = 0, 0
	return cfg
}

func TestEnginePrecisionDFStatusAndStop(t *testing.T) {
	e := New()
	if err := e.Start(precisionDFEngineConfig()); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	status := e.GetStatus()
	if !status.Running || status.PrecisionDF == nil || !status.PrecisionDF.Listening {
		t.Fatalf("receiver missing from engine status: %+v", status)
	}
	command, err := net.Dial("tcp", status.PrecisionDF.CommandAddress)
	if err != nil {
		t.Fatal(err)
	}
	defer command.Close()
	if _, err := protocol.ReadPrecisionDFCommand(command); err != nil {
		t.Fatal(err)
	}
	e.Stop()
	if e.GetStatus().Running {
		t.Fatal("engine still running after stop")
	}
	for _, address := range []string{status.PrecisionDF.CommandAddress, status.PrecisionDF.DataAddress} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatalf("engine stop left receiver listener open: %v", err)
		}
		_ = listener.Close()
	}
}

func TestEnginePrecisionDFFailureReleasesDirectionalDefense(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	directionalDefensePort, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := directionalDefensePort.Addr().String()
	port := directionalDefensePort.Addr().(*net.TCPAddr).Port
	_ = directionalDefensePort.Close()
	cfg := precisionDFEngineConfig()
	cfg.DirectionalDefense.Enabled, cfg.DirectionalDefense.Host, cfg.DirectionalDefense.Port = true, "127.0.0.1", port
	cfg.PrecisionDF.DataPort = busy.Addr().(*net.TCPAddr).Port
	e := New()
	if err := e.Start(cfg); err == nil {
		e.Stop()
		t.Fatal("engine accepted an occupied receiver data port")
	}
	if e.IsRunning() {
		t.Fatal("engine marked running after startup failure")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("startup failure leaked directional defense listener: %v", err)
	}
	_ = listener.Close()
}
