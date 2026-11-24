package mocks

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

func TestDroneReportsScheduleTargetsIndependently(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{Serial: "SIM-FAST", Model: "Air 2S", Freq: 2437, RSSI: -60},
		{Serial: "SIM-REGULAR", Model: "Air 2S", Freq: 2450, RSSI: -60},
		{Serial: "SIM-HOVER", Model: "Air 2S", Freq: 5800, RSSI: -60},
	}
	config.SetGlobalConfig(cfg)
	g := newMockDataGenerator(3, true)
	start := time.Unix(100, 0)
	now := start
	g.now = func() time.Time { return now }
	drones := g.DroneSnapshots(2000)
	fast, hover := drones[0].ID, drones[2].ID

	setFlight := func(id string, speed float64, manual bool) {
		t.Helper()
		if found, err := g.SetDroneFlight(id, 90, &speed, manual); !found || err != nil {
			t.Fatalf("set flight: found=%v err=%v", found, err)
		}
	}
	if found, err := g.SetDroneReporting(hover, reportFixed, 0); !found || err == nil {
		t.Fatalf("zero hertz should be rejected: found=%v err=%v", found, err)
	}
	if found, err := g.SetDroneReporting(hover, reportFixed, 4); !found || err != nil {
		t.Fatalf("set fixed rate: found=%v err=%v", found, err)
	}
	setFlight(fast, 30, true)
	setFlight(hover, 0, true)
	if live := g.DroneSnapshots(2000); live[0].ReportHz != 10 || live[2].ReportHz != 4 {
		t.Fatalf("unexpected automatic and fixed rates: %v, %v", live[0].ReportHz, live[2].ReportHz)
	}
	for range 6 {
		if packet := g.GenerateDetectionData(2000, nil); packet == nil || !strings.Contains(packet.String(), "freq=2450.0,") {
			t.Fatalf("module scan should report only the unconfigured target: %v", packet)
		}
	}

	expectReport := func(reports *DroneReports, serial string) {
		t.Helper()
		packet := reports.Generate(2000)
		if serial == "" {
			if packet != nil {
				t.Fatalf("unexpected report at %s: %s", now.Sub(start), packet)
			}
			return
		}
		if packet == nil || !strings.Contains(packet.String(), fmt.Sprintf("sn=%s,", serial)) {
			t.Fatalf("expected %s at %s, got %v", serial, now.Sub(start), packet)
		}
	}
	reports := NewDroneReports(g)
	expectReport(reports, "SIM-FAST")
	expectReport(reports, "SIM-HOVER")
	expectReport(reports, "")
	// Connecting a second receiver doesn't wait on the first receiver's deadlines.
	expectReport(NewDroneReports(g), "SIM-FAST")

	now = start.Add(100 * time.Millisecond)
	expectReport(reports, "SIM-FAST")
	expectReport(reports, "")
	setFlight(fast, 6, true)
	setFlight(hover, 0, false)
	now = start.Add(250 * time.Millisecond)
	expectReport(reports, "SIM-HOVER")
	expectReport(reports, "")
	now = start.Add(500 * time.Millisecond)
	expectReport(reports, "SIM-HOVER")
	expectReport(reports, "")
	now = start.Add(600 * time.Millisecond)
	expectReport(reports, "SIM-FAST")
	if live := g.DroneSnapshots(2000); live[0].ReportHz != 2 || live[2].ReportHz != 4 {
		t.Fatalf("changed flight affected the wrong rate: %v, %v", live[0].ReportHz, live[2].ReportHz)
	}
}
