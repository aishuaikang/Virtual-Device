package config

import (
	"encoding/json"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestLegacyTargetProfilesAreSeededOnceAndIsolated(t *testing.T) {
	old := DefaultConfig()
	old.PredefinedDrones = []PredefinedDrone{{Serial: " S1 ", Model: " Mini 3 Pro ", Type: "rid"}}
	legacy, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(legacy), "_targets") {
		t.Fatal("default settings must retain the legacy form until opened in the editor")
	}
	var cfg Config
	if err := json.Unmarshal(legacy, &cfg); err != nil {
		t.Fatal(err)
	}
	NormalizeConfig(&cfg)
	if cfg.DetectionTargets != nil || cfg.AnalysisTargets != nil {
		t.Fatal("normalizing alone must not freeze the legacy defaults")
	}
	EnsureTargetProfiles(&cfg)
	for _, profile := range []*TargetSettings{cfg.DetectionTargets, cfg.AnalysisTargets} {
		if profile == nil || !reflect.DeepEqual(*profile, cfg.targets()) {
			t.Fatalf("profile did not inherit all shared settings: %+v", profile)
		}
	}
	cfg.DetectionTargets.PredefinedDrones[0].Model = " EVO Nano+ "
	cfg.DetectionTargets.MinPushSpeed++
	cfg.AnalysisTargets.PredefinedDrones[0].Type = " did "
	cfg.AnalysisTargets.CenterPoint.Lat = 0
	EnsureTargetProfiles(&cfg)
	NormalizeConfig(&cfg)
	if cfg.DetectionTargets.PredefinedDrones[0].Model != "Autel EVO Nano+" || cfg.DetectionTargets.PredefinedDrones[0].Type != "RID" ||
		cfg.AnalysisTargets.PredefinedDrones[0].Model != "DJI Mini 3 Pro" || cfg.AnalysisTargets.PredefinedDrones[0].Type != "DID" ||
		cfg.PredefinedDrones[0] != (PredefinedDrone{Serial: "S1", Model: "DJI Mini 3 Pro", Type: "RID"}) {
		t.Fatalf("normalization or an edit leaked between target lists: %+v", cfg)
	}
	if cfg.DetectionTargets.MinPushSpeed != cfg.MinPushSpeed+1 || cfg.AnalysisTargets.CenterPoint.Lat != 0 {
		t.Fatal("a second migration replaced explicit target settings")
	}

	saved, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var restored Config
	if err := json.Unmarshal(saved, &restored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.DetectionTargets, cfg.DetectionTargets) || !reflect.DeepEqual(restored.AnalysisTargets, cfg.AnalysisTargets) {
		t.Fatal("target profiles changed on a JSON round trip")
	}
	if err := json.Unmarshal(legacy, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.DetectionTargets != nil || restored.AnalysisTargets != nil {
		t.Fatal("opening a legacy scene kept the previous scene's profiles")
	}
}

func TestOptionalTargetListsShareCanonicalEmptyRepresentation(t *testing.T) {
	cfg := DefaultConfig()
	EnsureTargetProfiles(cfg)
	cfg.PredefinedDrones = []PredefinedDrone{}
	cfg.DetectionTargets.PredefinedDrones = []PredefinedDrone{}
	cfg.AnalysisTargets.PredefinedDrones = []PredefinedDrone{}
	cfg.JointDirection.Targets = []JointDirectionTarget{}
	NormalizeConfig(cfg)
	if cfg.PredefinedDrones != nil || cfg.DetectionTargets.PredefinedDrones != nil ||
		cfg.AnalysisTargets.PredefinedDrones != nil || cfg.JointDirection.Targets != nil {
		t.Fatal("empty webview arrays must be equivalent to missing optional lists")
	}
	cfg.JointDirection.Targets = []JointDirectionTarget{{Frequencies: []float64{}}}
	NormalizeConfig(cfg)
	if cfg.JointDirection.Targets[0].Frequencies != nil {
		t.Fatal("expected missing and empty frequency lists to be equivalent")
	}
}

func TestTargetProfileValidationIsScoped(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*TargetSettings)
	}{
		{"negative refresh", func(s *TargetSettings) { s.RandomDroneRefreshInterval = -1 }},
		{"interval order", func(s *TargetSettings) { s.MinPushSpeed = s.MaxPushSpeed + 1 }},
		{"zero interval", func(s *TargetSettings) { s.MinPushSpeed = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			EnsureTargetProfiles(cfg)
			tc.change(cfg.DetectionTargets)
			if err := ValidateConfig(cfg); err == nil {
				t.Fatal("scene accepted invalid active target settings")
			}
			if _, err := ForModule(cfg, "detection"); err == nil {
				t.Fatal("selected module accepted invalid target settings")
			}
			if _, err := ForModule(cfg, "analysis"); err != nil {
				t.Fatalf("inactive draft blocked analysis: %v", err)
			}
			for i := range cfg.Detections {
				cfg.Detections[i].Enabled = false
			}
			if err := ValidateConfig(cfg); err != nil {
				t.Fatalf("disabled module blocked validation: %v", err)
			}
		})
	}
}

func TestFlightOnlySettingsNeverBlockDetection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*TargetSettings)
	}{
		{"radius", func(s *TargetSettings) { s.MaxDistanceFromCenterPoint = 0 }},
		{"turn", func(s *TargetSettings) { s.MaxDirectionChange = 361 }},
		{"invalid latitude", func(s *TargetSettings) { s.CenterPoint.Lat = math.NaN() }},
		{"invalid longitude", func(s *TargetSettings) { s.CenterPoint.Lng = 181 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			EnsureTargetProfiles(cfg)
			tc.change(cfg.DetectionTargets)
			if err := ValidateConfig(cfg); err != nil {
				t.Fatalf("hidden flight setting blocked a valid scene: %v", err)
			}
			tc.change(cfg.AnalysisTargets)
			// The detector's heartbeat uses the station, not the flight profile.
			// Pin a valid fix before testing an invalid legacy automatic center.
			cfg.GPS.Position = &cfg.CenterPoint
			if _, err := ForModule(cfg, "detection"); err != nil {
				t.Fatalf("hidden flight setting blocked detection: %v", err)
			}
			cfg.GPS.Position = nil
			if err := ValidateConfig(cfg); err == nil {
				t.Fatal("accepted active invalid flight settings")
			}
			if _, err := ForModule(cfg, "analysis"); err == nil {
				t.Fatal("accepted invalid analysis flight settings")
			}
			cfg.Analysis.Enabled = false
			if err := ValidateConfig(cfg); err != nil {
				t.Fatalf("disabled analysis blocked detection: %v", err)
			}
		})
	}
}

func TestOnlyConsumersOfLegacySettingsCanBlockACombinedStart(t *testing.T) {
	cfg := DefaultConfig()
	EnsureTargetProfiles(cfg)
	cfg.FPV.Enabled = false
	cfg.OmnidirectionalDefense.Enabled = false
	cfg.MinPushSpeed = cfg.MaxPushSpeed + 1
	// Precision DF follows the active GPS fix, which comes from analysis here.
	cfg.CenterPoint.Lat = 91
	if err := ValidateConfig(cfg); err != nil {
		t.Fatalf("unused shared values blocked independent profiles: %v", err)
	}
	for name, enable := range map[string]*bool{
		"fpv": &cfg.FPV.Enabled, "secondary": &cfg.OmnidirectionalDefense.Enabled,
	} {
		*enable = true
		if err := ValidateConfig(cfg); err == nil {
			t.Errorf("%s accepted invalid shared values", name)
		}
		*enable = false
	}
	cfg.DetectionTargets = nil
	if err := ValidateConfig(cfg); err == nil {
		t.Fatal("invalid legacy timing was ignored")
	}
}

func TestTimerIntervalsMustFitInDuration(t *testing.T) {
	if math.MaxInt <= math.MaxInt32 {
		t.Skip("32-bit intervals always fit")
	}
	for _, tc := range []struct {
		name   string
		change func(*Config)
	}{
		{"refresh", func(c *Config) { c.DetectionTargets.RandomDroneRefreshInterval = math.MaxInt }},
		{"push", func(c *Config) { c.DetectionTargets.MaxPushSpeed = math.MaxInt }},
		{"heartbeat", func(c *Config) { c.Detections[0].HeartbeatInterval = math.MaxInt }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			EnsureTargetProfiles(cfg)
			tc.change(cfg)
			if _, err := ForModule(cfg, "detection"); err == nil {
				t.Fatal("accepted an interval that overflows time.Duration")
			}
		})
	}
}

func TestSaveConfigOnlyReplacesLegacyTargetsAfterBothProfilesExist(t *testing.T) {
	for _, tc := range []struct {
		name                string
		detection, analysis bool
	}{
		{"legacy", false, false}, {"only detection", true, false},
		{"only analysis", false, true}, {"both", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.PredefinedDrones = []PredefinedDrone{{Serial: "legacy", Type: "AUTO"}}
			EnsureTargetProfiles(cfg)
			cfg.DetectionTargets.PredefinedDrones[0].Serial = "D"
			cfg.AnalysisTargets.PredefinedDrones[0].Serial = "A"
			if !tc.detection {
				cfg.DetectionTargets = nil
			}
			if !tc.analysis {
				cfg.AnalysisTargets = nil
			}
			path := filepath.Join(t.TempDir(), "scene.json")
			if err := SaveConfig(cfg, path); err != nil {
				t.Fatal(err)
			}
			loaded, err := LoadConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			want := cfg.PredefinedDrones
			if tc.detection && tc.analysis {
				want = cfg.DetectionTargets.PredefinedDrones
			}
			if cfg.PredefinedDrones[0].Serial != "legacy" || !slices.Equal(loaded.PredefinedDrones, want) ||
				!reflect.DeepEqual(loaded.DetectionTargets, cfg.DetectionTargets) || !reflect.DeepEqual(loaded.AnalysisTargets, cfg.AnalysisTargets) {
				t.Fatal("saving changed the draft, profile, or fallback targets")
			}
		})
	}
}
