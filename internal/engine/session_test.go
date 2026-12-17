package engine

import (
	"errors"
	"net"
	"sync"
	"syscall"
	"testing"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
)

const analysisSerial = "1581SIMULATED0001"

func dualSessionConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.GPS.Enabled, cfg.DHYP.Enabled = false, false
	cfg.FPV.Enabled, cfg.OmnidirectionalDefense.Enabled = false, false
	cfg.DirectionalDefense.Enabled, cfg.DirectionalNarrowbandDefense.Enabled, cfg.PrecisionDF.Enabled = false, false, false
	cfg.Detections = cfg.Detections[:1]
	d := &cfg.Detections[0]
	d.Host, d.Port, d.DroneCount = "127.0.0.1", reserveUDPPort(t), 1
	cfg.Analysis.Transport = config.AnalysisTransportUDPServer
	cfg.Analysis.EmptyPacketProbability = 0
	cfg.Analysis.ListenHost, cfg.Analysis.Port, cfg.Analysis.DroneCount = d.Host, reserveUDPPort(t), 1
	for cfg.Analysis.Port == d.Port {
		cfg.Analysis.Port = reserveUDPPort(t)
	}
	cfg.RandomDroneRefreshInterval = 0
	config.EnsureTargetProfiles(cfg)
	cfg.DetectionTargets.PredefinedDrones = []config.PredefinedDrone{{
		SignalType: "eWifi_5M", BandwidthMHz: 5, Freq: 5745, RSSI: -56,
	}}
	cfg.AnalysisTargets.PredefinedDrones = []config.PredefinedDrone{{
		Serial: analysisSerial, Model: "DJI Mini 3 Pro", Type: "RID", DroneGPS: cfg.CenterPoint,
	}}
	return cfg
}

func assertNoDroneControl(t *testing.T, e *Engine, id string) {
	t.Helper()
	speed := 5.0
	if e.SetDroneHeading(id, 90, true) == nil || e.SetDroneFlight(id, 90, &speed, true) == nil ||
		e.SetDroneHeading(id, 0, false) == nil || e.SetDroneReporting(id, "fixed", 5) == nil ||
		e.SetDroneProtocol(id, "RID") == nil || e.SetDroneSpeed(id, 4) == nil {
		t.Fatalf("unexpected control of target %q", id)
	}
}

func assertSignalOnly(t *testing.T, e *Engine, signal mocks.DroneSnapshot) {
	t.Helper()
	if signal.ID == "" || signal.Model == "" || signal.Freq <= 0 ||
		signal.Serial != "" || signal.Position != nil || signal.Heading != nil || signal.Speed != nil ||
		signal.Manual || signal.ReportMode != "" || signal.ReportHz != 0 || signal.Protocol != "" {
		t.Fatalf("invalid detection signal: %+v", signal)
	}
	if len(e.FlightTracks(map[string]int64{signal.ID: 0})) != 0 {
		t.Fatalf("signal %q has a flight track", signal.ID)
	}
	assertNoDroneControl(t, e, signal.ID)
}

func assertSessions(t *testing.T, e *Engine, expected ...string) Status {
	t.Helper()
	status := e.GetStatus()
	if status.Running != (len(expected) > 0) || e.IsRunning() != status.Running || len(status.Modules) != len(moduleOrder) {
		t.Fatalf("unexpected aggregate state for %v: %+v", expected, status)
	}
	active := map[string]bool{}
	for _, id := range expected {
		active[id] = true
	}
	for _, row := range status.Modules {
		if row.Running != active[row.Name] || row.Running != (row.StartedAt != "") {
			t.Fatalf("unexpected module state for %v: %+v", expected, row)
		}
		delete(active, row.Name)
	}
	if len(active) > 0 {
		t.Fatalf("missing modules: %v", active)
	}
	return status
}

func TestSeparateSimulationSessions(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	originalPort := cfg.Analysis.Port
	cfg.Analysis.Port = -1 // incomplete draft must not block detection
	if err := e.StartModule("detection", cfg); err != nil {
		t.Fatal(err)
	}
	one := assertSessions(t, e, "detection")
	if len(one.DroneGroups) != 1 || one.DroneCount != 1 || one.DroneGroups[0].Drones[0].Model != "eWifi_5M" ||
		one.DroneGroups[0].Drones[0].BandwidthMHz != 5 {
		t.Fatalf("wrong detection profile: %+v", one.DroneGroups)
	}
	assertSignalOnly(t, e, one.DroneGroups[0].Drones[0])
	firstID := one.DroneGroups[0].Drones[0].ID
	if err := e.StartModule("analysis", cfg); err == nil {
		t.Fatal("invalid analysis draft started")
	}
	assertSessions(t, e, "detection")
	cfg.Analysis.Port = originalPort
	edited := &cfg.DetectionTargets.PredefinedDrones[0]
	edited.SignalType, edited.BandwidthMHz = "eWifi_10M", 10
	if err := e.StartModule("analysis", cfg); err != nil {
		t.Fatal(err)
	}
	both := assertSessions(t, e, "detection", "analysis")
	if len(both.DroneGroups) != 2 || both.DroneCount != 2 || both.DroneGroups[0].Drones[0].ID != firstID ||
		both.DroneGroups[0].Drones[0].Model != "eWifi_5M" || both.DroneGroups[1].Drones[0].Serial != analysisSerial ||
		both.DroneGroups[1].Drones[0].Model != "DJI Mini 3 Pro" {
		t.Fatalf("active profile changed or sessions crossed: %+v", both.DroneGroups)
	}
	assertSignalOnly(t, e, both.DroneGroups[0].Drones[0])
	secondID := both.DroneGroups[1].Drones[0].ID
	if err := e.StopModule("detection"); err != nil {
		t.Fatal(err)
	}
	remaining := assertSessions(t, e, "analysis")
	if len(remaining.DroneGroups) != 1 || remaining.DroneGroups[0].Drones[0].ID != secondID {
		t.Fatal("stopping detection replaced analysis targets")
	}
	assertNoDroneControl(t, e, firstID)
	if err := e.StartModule("detection", cfg); err != nil {
		t.Fatal(err)
	}
	restarted := assertSessions(t, e, "detection", "analysis")
	if restarted.DroneGroups[0].Drones[0].Model != "eWifi_10M" || restarted.DroneGroups[0].Drones[0].BandwidthMHz != 10 ||
		restarted.DroneGroups[1].Drones[0].ID != secondID {
		t.Fatal("restart did not apply only the new detection profile")
	}
	if err := e.StopModule("analysis"); err != nil {
		t.Fatal(err)
	}
	assertSessions(t, e, "detection")
	e.Stop()
	assertSessions(t, e)
}

func TestDroneProtocolOverrideEndsWithSession(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	start := func() mocks.DroneSnapshot {
		t.Helper()
		if err := e.StartModule("analysis", cfg); err != nil {
			t.Fatal(err)
		}
		row := assertSessions(t, e, "analysis").DroneGroups[0].Drones[0]
		if row.Protocol != "RID" || row.Position == nil {
			t.Fatalf("expected the saved RID preset on startup: %+v", row)
		}
		return row
	}
	first := start()
	if err := e.SetDroneProtocol(first.ID, "DID"); err != nil {
		t.Fatal(err)
	}
	if err := e.SetDroneProtocol(first.ID, "AUTO"); err == nil {
		t.Fatal("accepted a setup option as an active report type")
	}
	if row := e.GetStatus().DroneGroups[0].Drones[0]; row.Protocol != "DID" || row.ID != first.ID || row.Serial != first.Serial {
		t.Fatalf("unexpected active target: %+v", row)
	}
	e.Stop()
	assertNoDroneControl(t, e, first.ID)
	if second := start(); second.ID == first.ID {
		t.Fatal("reused target ID after restart")
	}
	assertNoDroneControl(t, e, first.ID)
}

func TestStartRollbackLeavesPreviousSessionsAlone(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	cfg.Analysis.Port = cfg.Detections[0].Port
	if err := e.Start(cfg); !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("expected synchronous bind conflict, got %v", err)
	}
	assertSessions(t, e)
	if err := e.StartModule("analysis", cfg); err != nil {
		t.Fatalf("rollback leaked the port: %v", err)
	}
	previous := e.GetStatus().DroneGroups[0].Drones[0].ID
	for _, start := range []func() error{func() error { return e.StartModule("detection", cfg) }, func() error { return e.Start(cfg) }} {
		if err := start(); !errors.Is(err, syscall.EADDRINUSE) {
			t.Fatalf("expected bind failure, got %v", err)
		}
		if left := assertSessions(t, e, "analysis"); left.DroneGroups[0].Drones[0].ID != previous {
			t.Fatal("failed start replaced the existing session")
		}
	}
	e.Stop()
	busy, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	next := cfg.Detections[0]
	next.DeviceID++
	next.Port = busy.LocalAddr().(*net.UDPAddr).Port
	cfg.Detections = append(cfg.Detections, next)
	if err := e.StartModule("detection", cfg); !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("second listener failure ignored: %v", err)
	}
	assertSessions(t, e)
	cfg.Detections = cfg.Detections[:1]
	if err := e.StartModule("detection", cfg); err != nil {
		t.Fatalf("first listener not released: %v", err)
	}
}

func TestGlobalStartUsesEnabledModules(t *testing.T) {
	for _, test := range []struct {
		name                string
		detection, analysis bool
		running             []string
	}{
		{"neither", false, false, nil},
		{"detection", true, false, []string{"detection"}},
		{"analysis", false, true, []string{"analysis"}},
		{"both", true, true, []string{"detection", "analysis"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := dualSessionConfig(t)
			cfg.DetectionDisabled, cfg.Analysis.Enabled = !test.detection, test.analysis
			e := New()
			t.Cleanup(e.Stop)
			if err := e.Start(cfg); (err != nil) != (len(test.running) == 0) {
				t.Fatalf("start %v: %v", test.running, err)
			}
			initial := assertSessions(t, e, test.running...)
			if !initial.Running {
				return
			}
			if err := e.Start(cfg); err != nil {
				t.Fatal(err)
			}
			again := assertSessions(t, e, test.running...)
			if len(again.DroneGroups) != len(test.running) {
				t.Fatalf("unexpected groups after repeated start: %+v", again.DroneGroups)
			}
			for i, group := range again.DroneGroups {
				if group.Module != test.running[i] || group.Drones[0].ID != initial.DroneGroups[i].Drones[0].ID {
					t.Fatalf("repeated global start replaced %s targets", group.Module)
				}
			}
			e.Stop()
			e.Stop()
			assertSessions(t, e)
			for _, port := range []int{cfg.Detections[0].Port, cfg.Analysis.Port} {
				listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
				if err != nil {
					t.Fatalf("global stop did not release UDP port %d: %v", port, err)
				}
				listener.Close()
			}
		})
	}
}

func TestConcurrentModuleLifecycle(t *testing.T) {
	cfg := dualSessionConfig(t)
	e := New()
	t.Cleanup(e.Stop)
	for _, id := range []string{"", "unknown"} {
		if e.StartModule(id, cfg) == nil || e.StopModule(id) == nil {
			t.Fatalf("accepted invalid module %q", id)
		}
	}
	var wg sync.WaitGroup
	for _, id := range []string{"analysis", "detection"} {
		wg.Go(func() {
			for range 12 {
				for range 2 {
					if err := e.StartModule(id, cfg); err != nil {
						t.Errorf("start %s: %v", id, err)
						return
					}
					_ = e.GetStatus()
				}
				for range 2 {
					if err := e.StopModule(id); err != nil {
						t.Errorf("stop %s: %v", id, err)
					}
				}
			}
		})
	}
	wg.Wait()
	assertSessions(t, e)
}
