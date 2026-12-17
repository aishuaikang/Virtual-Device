package main

import (
	"maps"
	"net"
	"reflect"
	"slices"
	"testing"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/engine"
)

func TestEditorOffersOnlySupportedSignalsAndAircraft(t *testing.T) {
	app := NewApp()
	catalog := app.GetTargetCatalog()
	if !slices.Equal(catalog.Detection, config.DetectionSignalTypes()) || !slices.Equal(catalog.Analysis, config.AnalysisModels()) ||
		len(catalog.Detection) != 20 || len(catalog.Analysis) != 37 {
		t.Fatal("editor catalogs differ from the available simulator targets")
	}
	if !maps.Equal(catalog.FixedBandwidthMHz, map[string]int{"eWifi_5M": 5, "eWifi_10M": 10, "DJI_OC123 10M": 10, "DJI_OC123 20M": 20}) ||
		!slices.Equal(catalog.BandwidthOptionsMHz, []int{5, 10, 20, 40}) {
		t.Fatal("fixed or selectable signal widths are incorrect")
	}
	catalog.BandwidthOptionsMHz[0] = 99
	catalog.FixedBandwidthMHz["eWifi_5M"] = 99
	if fresh := app.GetTargetCatalog(); fresh.BandwidthOptionsMHz[0] != 5 || fresh.FixedBandwidthMHz["eWifi_5M"] != 5 {
		t.Fatal("catalog mutations escaped into another window")
	}
}

func TestOneRunUsesBothProfilesAndKeepsSpeedOutOfTheScene(t *testing.T) {
	app := sceneTestApp(t)
	app.engine = engine.New()
	t.Cleanup(app.StopEngine)
	cfg := app.GetEditorState().Config
	if len(cfg.Detections) != 1 || cfg.Detections[0].DroneCount != 3 || cfg.Analysis.DroneCount != 3 {
		t.Fatal("unexpected initial device or target counts")
	}
	for _, row := range app.GetStatus().Modules {
		if !config.Enabled(&cfg, row.Name) {
			t.Fatalf("default scene left %s disabled", row.Name)
		}
	}
	cfg.GPS.Enabled, cfg.DHYP.Enabled = false, false
	cfg.FPV.Enabled, cfg.OmnidirectionalDefense.Enabled = false, false
	cfg.DirectionalDefense.Enabled, cfg.DirectionalNarrowbandDefense.Enabled, cfg.PrecisionDF.Enabled = false, false, false
	// Hold the first reservation until the second is acquired.
	var reservations []net.PacketConn
	for _, port := range []*int{&cfg.Detections[0].Port, &cfg.Analysis.Port} {
		conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		reservations = append(reservations, conn)
		*port = conn.LocalAddr().(*net.UDPAddr).Port
	}
	cfg.Detections[0].Host, cfg.Detections[0].DroneCount = "127.0.0.1", 1
	cfg.Analysis.Transport, cfg.Analysis.ListenHost, cfg.Analysis.DroneCount = config.AnalysisTransportUDPServer, "127.0.0.1", 1
	cfg.DetectionTargets.PredefinedDrones = []config.PredefinedDrone{{Model: "DJI_OC123_20M", Freq: 2452.5, RSSI: -62}}
	cfg.AnalysisTargets.PredefinedDrones = []config.PredefinedDrone{{Model: "Mini 3 Pro", Type: "RID"}}
	if err := app.SaveScene("Demo", cfg, false); err != nil {
		t.Fatal(err)
	}
	saved := app.GetEditorState()
	if err := app.StartEngine(saved.Config); err == nil || app.GetStatus().Running {
		t.Fatal("failed combined start published a partial run")
	}
	for _, conn := range reservations {
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := app.StartEngine(saved.Config); err != nil {
			t.Fatal(err)
		}
		status := app.GetStatus()
		if !status.Running || status.FlightSpeed != 1 || len(status.DroneGroups) != 2 {
			t.Fatalf("expected one combined run with two groups: %+v", status)
		}
		for _, module := range status.Modules {
			if module.Running != (module.Name == "detection" || module.Name == "analysis") {
				t.Fatalf("wrong module selection: %+v", module)
			}
		}
		for _, group := range status.DroneGroups {
			if len(group.Drones) != 1 {
				t.Fatalf("wrong group count: %+v", group)
			}
			row := group.Drones[0]
			points := app.GetFlightTracks(map[string]int64{row.ID: 0})
			switch group.Module {
			case "detection":
				if row.Model != "DJI_OC123 20M" || row.Freq != 2452.5 || row.RSSI != -62 ||
					row.BandwidthMHz != 20 || row.Position != nil || len(points) != 0 {
					t.Fatalf("unexpected signal: %+v", row)
				}
			case "analysis":
				if row.Model != "DJI Mini 3 Pro" || len(points[row.ID]) == 0 {
					t.Fatalf("missing aircraft or initial track: %+v", row)
				}
			default:
				t.Fatalf("unexpected group: %q", group.Module)
			}
		}
		for _, speed := range []int{1, 2, 5, 10} {
			if err := app.SetFlightSpeed(speed); err != nil || app.GetStatus().FlightSpeed != speed {
				t.Fatalf("cannot select %d×: %v", speed, err)
			}
		}
		if err := app.SetFlightSpeed(3); err == nil || app.GetStatus().FlightSpeed != 10 {
			t.Fatal("unsupported multiplier changed the active speed")
		}
		app.StopEngine()
		if stopped := app.GetStatus(); stopped.Running || stopped.FlightSpeed != 1 || len(stopped.DroneGroups) != 0 {
			t.Fatalf("stopping the scene left a simulation active: %+v", stopped)
		}
		if state := app.GetEditorState(); state.Dirty || !reflect.DeepEqual(state, saved) {
			t.Fatal("running, changing speed or stopping modified a saved scene")
		}
	}
}
