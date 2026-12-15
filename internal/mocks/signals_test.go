package mocks

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"
)

func TestDetectionExposesOnlySignalFields(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{{
		SignalType: "eWifi_5M", BandwidthMHz: 40, Freq: 2437, RSSI: -56,
		Serial: "PRIVATE-SERIAL", Model: "DJI Mini 3 Pro", Type: "RID",
		DroneGPS: config.GPS{Lat: 12, Lng: 34}, PilotGPS: config.GPS{Lat: 56, Lng: 78},
	}}
	g := NewDetectionDataGenerator(cfg, 1)
	if _, ok := g.(FlightSource); ok {
		t.Fatal("signal generator exposes flight sampling")
	}
	if g.GenerateAnalysisData(42) != nil || NewDroneReports(g) != nil {
		t.Fatal("signal generator exposes analysis or reporting")
	}
	row := g.DroneSnapshots(42)[0]
	if row.Model != "eWifi_5M" || row.BandwidthMHz != 5 || row.Freq != 2437 || row.RSSI != -56 || row.SignalID == "" || row.ID == "" {
		t.Fatalf("incorrect initial signal: %+v", row)
	}
	speed := 3.0
	if found, err := g.SetDroneFlight(row.ID, 90, &speed, true); found || err != nil {
		t.Fatalf("simulation accepted a signal flight command: found=%v err=%v", found, err)
	}
	if found, err := g.SetDroneReporting(row.ID, reportFixed, 3); found || err != nil {
		t.Fatalf("simulation accepted a reporting command: found=%v err=%v", found, err)
	}
	for _, cmd := range []*utils.DetectionCommand{nil, {Action: utils.ActionStart, Freq: 2437, Switch: 1}} {
		packet := g.GenerateDetectionData(42, cmd).(*SpectrumData)
		if packet.Model != row.Model || packet.Freq != row.Freq || (cmd == nil && packet.RSSI != row.RSSI) {
			t.Fatalf("unexpected detection packet: %s", packet)
		}
		fields := map[string]string{}
		for _, field := range packet.ExtraFields {
			fields[field.Key] = field.Value
		}
		if len(packet.ExtraFields) != 4 || fields["id"] != row.SignalID || fields["bw"] != "5M" || fields["gpio"] == "" || fields["seq"] == "" {
			t.Fatalf("unexpected protocol fields: %s", packet)
		}
		wire := packet.String()
		if strings.Contains(wire, "PRIVATE-SERIAL") || strings.Contains(wire, "DJI Mini") || strings.Contains(wire, "GPS") || strings.Contains(wire, "sn=") {
			t.Fatalf("analysis details leaked to the signal report: %s", wire)
		}
		row = g.DroneSnapshots(42)[0]
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]json.RawMessage
		if err := json.Unmarshal(data, &values); err != nil {
			t.Fatal(err)
		}
		keys := []string{"id", "signalId", "model", "freq", "rssi", "bandwidthMHz", "sampleAt"}
		if len(values) != len(keys) {
			t.Fatalf("unexpected signal snapshot fields: %s", data)
		}
		for _, key := range keys {
			if _, ok := values[key]; !ok {
				t.Fatalf("missing %q in signal snapshot %s", key, data)
			}
		}
	}
}

func TestSignalWidthsAndReadingsSurviveScansAndRefresh(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{SignalType: "eWifi_5M", BandwidthMHz: 5},
		{SignalType: "eWifi_10M", BandwidthMHz: 20},
		{SignalType: "DJI_OC123_20M", BandwidthMHz: 10},
		{SignalType: "DJI_ID", BandwidthMHz: 40},
		{BandwidthMHz: 40},
	}
	const count = 23
	g := NewDetectionDataGenerator(cfg, count)
	for round := range 4 {
		rows := g.DroneSnapshots(7)
		for i, want := range []int{5, 10, 20, 40, 40} {
			if rows[i].BandwidthMHz != want {
				t.Fatalf("configured target %d: width=%d, want %d", i, rows[i].BandwidthMHz, want)
			}
		}
		signals := make(map[string]DroneSnapshot, count)
		for _, row := range rows {
			if row.SignalID == "" || signals[row.SignalID].ID != "" || config.CanonicalSignal(row.Model) != row.Model || row.Model == "" ||
				!slices.Contains([]int{5, 10, 20, 40}, row.BandwidthMHz) || config.SignalBandwidth(row.Model, row.BandwidthMHz) != row.BandwidthMHz {
				t.Fatalf("invalid target in round %d: %+v", round, row)
			}
			signals[row.SignalID] = row
		}
		for range 3 {
			seen := make(map[string]bool, count)
			for range count {
				packet := g.GenerateDetectionData(7, nil).(*SpectrumData)
				fields := make(map[string]string)
				for _, field := range packet.ExtraFields {
					fields[field.Key] = field.Value
				}
				row, ok := signals[fields["id"]]
				if !ok || seen[row.ID] || row.Model != packet.Model || row.Freq != packet.Freq || row.RSSI != packet.RSSI ||
					len(fields) != 4 || fields["bw"] != strconv.Itoa(row.BandwidthMHz)+"M" {
					t.Fatalf("round %d: expected %+v, got %s", round, row, packet)
				}
				prefix := fmt.Sprintf("device=7, model=%s, freq=%.1f, rssi=%.1f, id=%s,", row.Model, row.Freq, row.RSSI, row.SignalID)
				if !strings.HasPrefix(packet.String(), prefix) {
					t.Fatalf("signal fields changed on serialization: %s", packet)
				}
				seen[row.ID] = true
			}
		}
		before := g.DroneSnapshots(7)
		g.RefreshRandomDrones()
		for i, row := range g.DroneSnapshots(7) {
			if i < len(cfg.PredefinedDrones) {
				if row != before[i] {
					t.Fatalf("refresh changed preset %d: %+v -> %+v", i, before[i], row)
				}
			} else if row.ID == before[i].ID || row.SignalID == before[i].SignalID || row.SampleAt != "" {
				t.Fatalf("refresh kept old random signal %d: %+v -> %+v", i, before[i], row)
			}
		}
	}
}

func TestNoTargetsAndNoCrossModuleData(t *testing.T) {
	cfg := config.DefaultConfig()
	detection := NewDetectionDataGenerator(cfg, 0)
	detection.RefreshRandomDrones()
	if detection.TotalDroneCount() != 0 || len(detection.DroneSnapshots(42)) != 0 || detection.GenerateDetectionData(42, nil) != nil ||
		detection.GenerateDetectionData(42, &utils.DetectionCommand{Action: utils.ActionStart, Freq: 2437}) != nil {
		t.Fatal("zero-target detection created a signal")
	}
	if NewMockDataGenerator(cfg, 1).GenerateDetectionData(42, nil) != nil {
		t.Fatal("analysis emitted a detection report")
	}
	fpv := NewFPVDataGenerator(cfg)
	if _, ok := fpv.(DroneGenerator); ok || fpv.TotalDroneCount() != 0 || fpv.GenerateAnalysisData(42) != nil || fpv.GenerateDetectionData(42, nil) != nil || NewDroneReports(fpv) != nil {
		t.Fatal("FPV created signals or flight targets")
	}
	if fpv.GenerateFPVData().String() != "SET+OK\n" || !strings.HasPrefix(fpv.GenerateFPVWarningData().String(), "Waring,Freq ") {
		t.Fatal("FPV protocol changed")
	}
}

func TestSignalGeneratorConcurrentRefreshAndSampling(t *testing.T) {
	g := NewDetectionDataGenerator(config.DefaultConfig(), 8)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for range 100 {
				g.GenerateDetectionData(1, nil)
				g.GenerateDirectionHeartbeatData(1)
				g.GenerateSpectrumFrame(nil)
				if len(g.DroneSnapshots(1)) != g.TotalDroneCount() {
					t.Error("refresh changed the target count")
				}
			}
		})
	}
	wg.Go(func() {
		for range 50 {
			g.RefreshRandomDrones()
		}
	})
	wg.Wait()
}
