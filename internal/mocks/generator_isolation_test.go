package mocks

import (
	"math"
	"sync"
	"testing"

	"virtual-device-ui/internal/config"
)

func TestConcurrentGeneratorsKeepIndependentTargets(t *testing.T) {
	// Even matching device IDs and serial numbers must not alias live targets.
	const deviceID = 42
	const serial = "SHARED-TEST-ID"
	settings := func(lat float64) *config.Config {
		cfg := config.DefaultConfig()
		cfg.CenterPoint = config.GPS{Lat: lat, Lng: 10}
		cfg.PredefinedDrones = []config.PredefinedDrone{{
			Serial: serial, Model: "DJI Air 2S", Type: "DID", DroneGPS: cfg.CenterPoint,
		}}
		return cfg
	}
	detectionCfg, analysisCfg := settings(30), settings(-30)
	detectionCfg.Analysis.EmptyPacketProbability = 100
	analysisCfg.Analysis.EmptyPacketProbability = 0
	detection := NewDetectionDataGenerator(detectionCfg, 1)
	analysis := NewMockDataGenerator(analysisCfg, 1)
	detectionID := detection.DroneSnapshots(deviceID)[0].ID
	analysisID := analysis.DroneSnapshots(deviceID)[0].ID
	if detectionID == analysisID || detectionID == "" || analysisID == "" {
		t.Fatalf("non-unique runtime IDs: detection=%q analysis=%q", detectionID, analysisID)
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		for range 32 {
			detection.GenerateDetectionData(deviceID, nil)
			row := detection.DroneSnapshots(deviceID)[0]
			if row.ID != detectionID || row.SignalID == "" || row.Serial != "" || row.SampleAt == "" || row.Position != nil || row.BandwidthMHz == 0 {
				t.Errorf("unexpected detection sample: %+v", row)
				return
			}
		}
	})
	wg.Go(func() {
		for range 32 {
			analysis.GenerateAnalysisData(deviceID)
			row := analysis.DroneSnapshots(deviceID)[0]
			if row.ID != analysisID || row.Serial != serial || row.SampleAt == "" || row.Position == nil || math.Abs(row.Position.Lat-analysisCfg.CenterPoint.Lat) > 0.01 || row.BandwidthMHz != 0 {
				t.Errorf("unexpected analysis sample: %+v", row)
				return
			}
		}
	})
	wg.Wait()

	if found, err := detection.SetDroneReporting(analysisID, reportFixed, 2); found || err != nil {
		t.Fatalf("accepted another session's ID: found=%v err=%v", found, err)
	}
	if found, err := detection.SetDroneReporting(detectionID, reportFixed, 2); found || err != nil {
		t.Fatalf("signal accepted a reporting schedule: found=%v err=%v", found, err)
	}
	if found, err := analysis.SetDroneReporting(analysisID, reportFixed, 2); !found || err != nil {
		t.Fatalf("failed to update analysis session: found=%v err=%v", found, err)
	}
	if detection.DroneSnapshots(deviceID)[0].ReportHz != 0 || analysis.DroneSnapshots(deviceID)[0].ReportHz != 2 {
		t.Fatal("report setting leaked between sessions")
	}
}
