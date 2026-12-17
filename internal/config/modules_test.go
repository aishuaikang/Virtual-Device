package config

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestForModuleUsesOnlyItsOwnSettings(t *testing.T) {
	cfg := jointDirectionTestConfig()
	cfg.PredefinedDrones = []PredefinedDrone{{Serial: "legacy"}}
	EnsureTargetProfiles(cfg)
	cfg.DetectionTargets.PredefinedDrones[0].Serial = "D"
	cfg.AnalysisTargets.PredefinedDrones[0].Serial = "A"
	cfg.DetectionTargets.CenterPoint.Lat = 25
	cfg.AnalysisTargets.CenterPoint.Lat = 35
	cfg.DetectionTargets.RandomDroneRefreshInterval = 0
	cfg.AnalysisTargets.MinPushSpeed = 50
	cfg.Detections[0].Enabled = false
	cfg.Analysis.Hosts[0] = " 127.0.0.1 "
	ids := []string{"detection", "analysis", "gps", "dhyp", "precision_df", "fpv", "directional_defense", "directional_narrowband_defense", "omnidirectional_defense"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			one, err := ForModule(cfg, id)
			if err != nil {
				t.Fatal(err)
			}
			for _, candidate := range ids {
				if Enabled(one, candidate) != (id == candidate) {
					t.Fatalf("unexpected selection %s in %s", candidate, id)
				}
			}
			if one.JointDirection.Enabled != (id == "detection") {
				t.Fatal("joint settings must only affect detection")
			}
			if one.AnalysisTargets != nil || one.DetectionTargets != nil {
				t.Fatal("runtime should have only one source of target settings")
			}
			want := cfg.targets()
			switch id {
			case "detection":
				want = *cfg.DetectionTargets
				if one.Detections[0].Enabled || !one.Detections[1].Enabled {
					t.Fatal("projection changed the active detection devices")
				}
				one.JointDirection.Targets[0].Frequencies[0]++
				one.JointDirection.Targets[0].Faces[0].RSSI++
			case "analysis":
				want = *cfg.AnalysisTargets
				if one.Analysis.Hosts[0] != "127.0.0.1" {
					t.Fatal("runtime config must be normalized")
				}
			}
			want.CenterPoint = cfg.AnalysisTargets.CenterPoint // Legacy automatic GPS position.
			want.PredefinedDrones = []PredefinedDrone{{Serial: want.PredefinedDrones[0].Serial, Type: "AUTO"}}
			if !reflect.DeepEqual(one.targets(), want) {
				t.Fatalf("runtime target settings = %+v, want %+v", one.targets(), want)
			}
			one.PredefinedDrones[0].Serial = "mutated"
		})
	}
	if cfg.DetectionTargets.PredefinedDrones[0].Serial != "D" || cfg.AnalysisTargets.PredefinedDrones[0].Serial != "A" ||
		cfg.PredefinedDrones[0].Serial != "legacy" || cfg.Analysis.Hosts[0] != " 127.0.0.1 " ||
		!reflect.DeepEqual(cfg.JointDirection, jointDirectionTestConfig().JointDirection) {
		t.Fatal("runtime projection mutated the original config")
	}
}

func TestEveryModuleUsesGPSStationEvenWithoutReporting(t *testing.T) {
	cfg := DefaultConfig()
	EnsureTargetProfiles(cfg)
	station := GPS{Lat: -33.8568, Lng: 151.2153}
	cfg.GPS = GPSConfig{Position: &station, Altitude: 42.125}
	cfg.DetectionTargets.CenterPoint = GPS{Lat: 10, Lng: 20}
	cfg.AnalysisTargets.CenterPoint = GPS{Lat: 30, Lng: 40}
	cfg.DHYP.Position, cfg.DHYP.Altitude = &GPS{Lat: 50, Lng: 60}, -11
	cfg.AnalysisTargets.PredefinedDrones = []PredefinedDrone{{
		DroneGPS: GPS{Lat: 31, Lng: 41}, PilotGPS: GPS{Lat: 32, Lng: 42}, Type: "RID",
	}}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	before := Clone(cfg)
	for _, id := range []string{"detection", "analysis", "dhyp", "precision_df", "fpv", "directional_defense", "directional_narrowband_defense", "omnidirectional_defense"} {
		t.Run(id, func(t *testing.T) {
			run, err := ForModule(cfg, id)
			if err != nil {
				t.Fatal(err)
			}
			// Engine.Start can also receive the result of a standalone projection.
			again, err := ModuleSnapshot(run, id)
			if err != nil {
				t.Fatal(err)
			}
			for _, snapshot := range []*Config{run, again} {
				if snapshot.GPS.Enabled || snapshot.CenterPoint != station {
					t.Fatalf("unexpected station %+v (GPS reporting %v)", snapshot.CenterPoint, snapshot.GPS.Enabled)
				}
				if id == "dhyp" && (snapshot.DHYP.Position == nil || *snapshot.DHYP.Position != station || snapshot.DHYP.Altitude != cfg.GPS.Altitude) {
					t.Fatalf("DHYP ignored shared GPS station: %+v", snapshot.DHYP)
				}
				if id == "analysis" && !reflect.DeepEqual(snapshot.PredefinedDrones, cfg.AnalysisTargets.PredefinedDrones) {
					t.Fatal("shared station overwrote explicit drone or pilot coordinates")
				}
			}
		})
	}
	if !reflect.DeepEqual(cfg, before) {
		t.Fatal("taking module snapshots changed the scene")
	}
}

func TestForModuleIgnoresUnrelatedErrors(t *testing.T) {
	cfg := DefaultConfig()
	EnsureTargetProfiles(cfg)
	cfg.Analysis.DeviceID = ""
	cfg.AnalysisTargets.MinPushSpeed = 0
	cfg.FPV.Hosts = nil
	cfg.MinPushSpeed = 0
	if _, err := ForModule(cfg, "detection"); err != nil {
		t.Fatalf("unrelated draft blocked detection: %v", err)
	}
	cfg = DefaultConfig()
	cfg.Detections[0].Port = 0
	cfg.JointDirection.Enabled = true
	if _, err := ForModule(cfg, "analysis"); err != nil {
		t.Fatalf("unrelated draft blocked analysis: %v", err)
	}
	cfg.Analysis.Enabled = false
	for _, id := range []string{"analysis", "unknown", ""} {
		if _, err := ForModule(cfg, id); err == nil {
			t.Fatalf("accepted unavailable module %q", id)
		}
	}
	if _, err := ForModule(nil, "detection"); err == nil {
		t.Fatal("accepted a nil config")
	}
	cfg = DefaultConfig()
	cfg.Detections = nil
	if !Enabled(cfg, "detection") {
		t.Fatal("legacy detection was ignored")
	}
	cfg.Detection.Port = 0
	if _, err := ModuleSnapshot(cfg, "detection"); err != nil {
		t.Fatalf("low-level snapshot must allow ephemeral ports: %v", err)
	}
	if _, err := ForModule(cfg, "detection"); err == nil {
		t.Fatal("editor allowed an invalid port")
	}
}

func TestCloneOwnsAllMutableState(t *testing.T) {
	cfg := jointDirectionTestConfig()
	cfg.PredefinedDrones = []PredefinedDrone{{Serial: "demo"}}
	EnsureTargetProfiles(cfg)
	copy := Clone(cfg)
	if !reflect.DeepEqual(cfg, copy) {
		t.Fatal("clone changed input")
	}
	copy.PredefinedDrones[0].Serial = "base"
	copy.DetectionTargets.PredefinedDrones[0].Serial = "detection"
	copy.AnalysisTargets.PredefinedDrones[0].Serial = "analysis"
	copy.Detections[0].Port++
	copy.FPV.Hosts[0] = "fpv"
	copy.OmnidirectionalDefense.Hosts[0] = "omni"
	copy.Analysis.Hosts[0] = "analysis"
	copy.JointDirection.Targets[0].Model = "new"
	copy.JointDirection.Targets[0].Frequencies[0]++
	copy.JointDirection.Targets[0].Faces[0].RSSI++
	original := jointDirectionTestConfig()
	if cfg.PredefinedDrones[0].Serial != "demo" || cfg.DetectionTargets.PredefinedDrones[0].Serial != "demo" ||
		cfg.AnalysisTargets.PredefinedDrones[0].Serial != "demo" || cfg.Detections[0] != original.Detections[0] ||
		cfg.FPV.Hosts[0] != original.FPV.Hosts[0] || cfg.OmnidirectionalDefense.Hosts[0] != original.OmnidirectionalDefense.Hosts[0] ||
		cfg.Analysis.Hosts[0] != original.Analysis.Hosts[0] || !reflect.DeepEqual(cfg.JointDirection, original.JointDirection) {
		t.Fatal("deep copy retained mutable references")
	}
}

func TestDisabledDetectionDoesNotValidateItsJointDraft(t *testing.T) {
	cfg := DefaultConfig()
	for i := range cfg.Detections {
		cfg.Detections[i].Enabled = false
	}
	cfg.JointDirection.Enabled = true
	if err := ValidateConfig(cfg); err != nil {
		t.Fatalf("inactive module blocked the rest of the scene: %v", err)
	}
	cfg.Detections[0].Enabled = true
	if err := ValidateConfig(cfg); err == nil {
		t.Fatal("active module should validate its draft")
	}
}

func TestDetectionGroupSwitchPreservesDeviceSelection(t *testing.T) {
	cfg := threeDetectorConfig()
	cfg.Detections[0].Enabled = false
	cfg.Detections[2].Enabled = false
	NormalizeConfig(cfg)
	legacy, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("detection_disabled")) {
		t.Fatal("the default should keep the old JSON shape")
	}
	cfg.DetectionDisabled = true
	if Enabled(cfg, "detection") {
		t.Fatal("disabled group reported as enabled")
	}
	if _, err := ForModule(cfg, "detection"); err == nil {
		t.Fatal("disabled group started")
	}
	if _, err := ForModule(cfg, "analysis"); err != nil {
		t.Fatalf("disabled group blocked analysis: %v", err)
	}
	if err := json.Unmarshal(legacy, cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.DetectionDisabled || !Enabled(cfg, "detection") {
		t.Fatal("legacy scene inherited a disabled group from the previous scene")
	}
	one, err := ForModule(cfg, "detection")
	if err != nil {
		t.Fatal(err)
	}
	if one.Detections[0].Enabled || !one.Detections[1].Enabled || one.Detections[2].Enabled {
		t.Fatal("device selection was not preserved")
	}
	cfg.Detections = nil
	cfg.Detection.Enabled = true
	cfg.DetectionDisabled = true
	if Enabled(cfg, "detection") {
		t.Fatal("legacy single-device settings bypassed the group switch")
	}
}
