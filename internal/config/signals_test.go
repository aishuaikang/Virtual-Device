package config

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestDetectionSignalCatalog(t *testing.T) {
	want := []string{
		"DJI_ID", "Lightbridge type1", "Lightbridge type2", "eWifi_5M", "eWifi_10M",
		"PAL Analog", "NTSC Analog", "DJI_OC123 10M", "DJI_OC123 20M", "DJI_O3+",
		"DJI_O4_type", "Autel_type1", "Autel_type2", "Autel_type3", "Autel_type4",
		"Datalink", "O3+_ofdm_datalink", "LTE_type0", "LORA", "Walksnail",
	}
	got := DetectionSignalTypes()
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected signal labels or display order: %q", got)
	}
	got[0] = "changed"
	if !slices.Equal(DetectionSignalTypes(), want) {
		t.Fatal("catalog is shared with its caller")
	}
}

func TestTargetLabelMigration(t *testing.T) {
	for _, test := range []struct{ model, signal, wantModel, wantSignal string }{
		{"  Mini 3 Pro ", "", "DJI Mini 3 Pro", ""},
		{"  自定义 产品 ", "  测试信号 / A+ ", "", ""},
		{"evo nano+", " dji_o4 ", "Autel EVO Nano+", "DJI_O4_type"},
		{"Air 2", "Datalink type1", "DJI Mavic Air 2", "Datalink"},
		{"DJI_OC123 10M", "", "", "DJI_OC123 10M"},
		{"DJI_OC123_10M", "", "", "DJI_OC123 10M"},
		{"DJI_OC123_20M", "", "", "DJI_OC123 20M"},
		{"Datalink type2", "DJI_ID", "", "DJI_ID"},
		{"Datalink type2", "", "", "Datalink"},
		{"Datalink_type3", "", "", "Datalink"},
		{"DJI_O4", "", "", "DJI_O4_type"},
		{"O4", "unknown", "", ""},
		{"Mavic_O4", "", "", ""},
		{"Walksnail", "", "", "Walksnail"},
	} {
		t.Run(test.model, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.PredefinedDrones = []PredefinedDrone{{Model: test.model, SignalType: test.signal, Type: "rid"}}
			EnsureTargetProfiles(cfg)
			if err := ValidateConfig(cfg); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), `"signal_type"`) != (test.wantSignal != "") {
				t.Fatalf("unexpected signal_type presence for %q", test.signal)
			}
			var restored Config
			if err := json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
			NormalizeConfig(&restored)
			want := PredefinedDrone{Model: test.wantModel, SignalType: test.wantSignal, Type: "RID"}
			for _, profile := range []*TargetSettings{restored.DetectionTargets, restored.AnalysisTargets} {
				if profile == nil || !slices.Equal(profile.PredefinedDrones, []PredefinedDrone{want}) {
					t.Fatalf("profile after migration and reloading: %+v, want %+v", profile, want)
				}
			}
		})
	}
}

func TestTargetLabelValidationIsScoped(t *testing.T) {
	for _, label := range []string{"a,b", "a=b", "a\nb", "a\rb", "a\x00b", "a\u2028b", "\u2029O4", "Mini 3 Pro\n", "\tDJI_ID"} {
		if signal, model := (PredefinedDrone{SignalType: label, Model: label}).TargetLabels(); signal != "" || model != "" {
			t.Fatalf("unsafe label reached generator %q, %q", signal, model)
		}
		cfg := DefaultConfig()
		EnsureTargetProfiles(cfg)
		cfg.DetectionTargets.PredefinedDrones = []PredefinedDrone{{SignalType: label}}
		if _, err := ForModule(cfg, "detection"); err == nil {
			t.Fatalf("accepted delimiter in signal name %q", label)
		}
		if _, err := ForModule(cfg, "analysis"); err != nil {
			t.Fatalf("unrelated invalid label blocked analysis: %v", err)
		}
		cfg.AnalysisTargets.PredefinedDrones = []PredefinedDrone{{Model: label}}
		if _, err := ForModule(cfg, "analysis"); err == nil {
			t.Fatalf("accepted delimiter in product name %q", label)
		}
	}
}

func TestDistinctSignalAndProductCatalogs(t *testing.T) {
	for _, signal := range DetectionSignalTypes() {
		if CanonicalSignal(" "+strings.ToLower(signal)+" ") != signal || CanonicalModel(signal) != "" {
			t.Fatalf("signal escaped its catalog: %q", signal)
		}
	}
	models := AnalysisModels()
	if len(models) == 0 || !slices.IsSorted(models) {
		t.Fatal("expected sorted product labels")
	}
	for i, label := range models {
		if !strings.HasPrefix(label, "DJI ") && !strings.HasPrefix(label, "Autel ") {
			t.Fatalf("missing product brand: %q", label)
		}
		if i > 0 && models[i-1] == label {
			t.Fatalf("duplicate product: %q", label)
		}
		_, short, _ := strings.Cut(label, " ")
		if CanonicalModel(label) != label || CanonicalModel(" "+strings.ToLower(short)+" ") != label || CanonicalSignal(label) != "" {
			t.Fatalf("bad product label or alias: %q", label)
		}
	}
	models[0] = "changed"
	if AnalysisModels()[0] == "changed" {
		t.Fatal("mutable model catalog exposed to caller")
	}
	for _, unknown := range []string{"", "Mavic 2", "DJI Matrice 4", "FPV Mini", "DJI FPV Pro", "Mavic_O4", "Autel Mini 3", "Mini 3 Pro extra", "custom DJI_O4", "custom 10M"} {
		if CanonicalSignal(unknown) != "" || CanonicalModel(unknown) != "" {
			t.Errorf("unknown label %q did not select automatic generation", unknown)
		}
	}
}

func TestSignalBandwidth(t *testing.T) {
	for _, test := range []struct {
		signal         string
		selected, want int
	}{
		{"eWifi_5M", 40, 5}, {"eWifi_10M", 5, 10}, {"DJI_OC123 10M", 0, 10},
		{" dji_oc123_20m ", 5, 20}, {"DJI_OC123_10M", 40, 10}, {"DJI_OC123 20M", 0, 20},
		{"DJI_ID", 40, 40}, {"O4", 0, 0}, {"Walksnail", -1, 0},
		{"", 5, 5}, {"custom 10M", 20, 20}, {"custom 10M", 11, 0},
	} {
		if got := SignalBandwidth(test.signal, test.selected); got != test.want {
			t.Errorf("SignalBandwidth(%q, %d) = %d, want %d", test.signal, test.selected, got, test.want)
		}
	}
}

func TestBandwidthOnlyValidatesActiveDetectionTargets(t *testing.T) {
	for _, width := range []int{-1, 0, 5, 10, 20, 25, 40, 80} {
		cfg := DefaultConfig()
		cfg.PredefinedDrones = []PredefinedDrone{{SignalType: "eWifi_5M", BandwidthMHz: width}}
		wantErr := !slices.Contains([]int{0, 5, 10, 20, 40}, width)
		if err := ValidateConfig(cfg); (err != nil) != wantErr {
			t.Fatalf("legacy width %d, got %v, wantErr %v", width, err, wantErr)
		}
		EnsureTargetProfiles(cfg)
		cfg.PredefinedDrones[0].BandwidthMHz = 99
		if err := ValidateConfig(cfg); (err != nil) != wantErr {
			t.Fatalf("profile width %d, got %v, wantErr %v", width, err, wantErr)
		}
		if _, err := ForModule(cfg, "detection"); (err != nil) != wantErr {
			t.Fatalf("projected width %d, got %v, wantErr %v", width, err, wantErr)
		}
		if _, err := ForModule(cfg, "analysis"); err != nil {
			t.Fatalf("analysis blocked by width %d: %v", width, err)
		}
		cfg.DetectionDisabled = true
		if err := ValidateConfig(cfg); err != nil {
			t.Fatalf("inactive detection blocked scene: %v", err)
		}
	}
}

func TestBandwidthRoundTrip(t *testing.T) {
	for _, width := range []int{0, 5, 10, 20, 40} {
		drone := PredefinedDrone{SignalType: "DJI_ID", BandwidthMHz: width}
		data, err := json.Marshal(drone)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"bandwidth_mhz"`) != (width != 0) {
			t.Fatalf("unexpected bandwidth field for %d: %s", width, data)
		}
		var loaded PredefinedDrone
		if err := json.Unmarshal(data, &loaded); err != nil || loaded != drone {
			t.Fatalf("round trip width %d: %+v, %v", width, loaded, err)
		}
	}
}
