package config

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFPVRTSPSceneSettings(t *testing.T) {
	cfg := DefaultConfig()
	if !cfg.FPV.RTSPEnabled || cfg.FPV.RTSPHost != "127.0.0.1" || cfg.FPV.RTSPPort != 554 || cfg.FPV.Port != 10000 || cfg.FPV.VideoPreset != "coast" {
		t.Fatalf("unexpected FPV defaults: %+v", cfg.FPV)
	}
	var old Config
	if err := json.Unmarshal([]byte(`{"fpv":{"hosts":["127.0.0.1"],"port":10000,"deviceID":321}}`), &old); err != nil {
		t.Fatal(err)
	}
	if !old.FPV.Enabled || !old.FPV.RTSPEnabled || old.FPV.RTSPHost != "127.0.0.1" || old.FPV.RTSPPort != 554 || old.FPV.DeviceID != 321 || old.FPV.VideoPreset != "coast" {
		t.Fatalf("unexpected migrated FPV settings: %+v", old.FPV)
	}
	cfg.FPV.VideoPreset, cfg.FPV.VideoFile = "ridge", "/videos/本地 实拍.mp4"
	cfg.FPV.RTSPHost = "192.0.2.123"
	for _, enabled := range []bool{false, true} {
		cfg.FPV.RTSPEnabled, cfg.FPV.RTSPPort = enabled, 8554
		data, err := MarshalScene(*cfg)
		if err != nil {
			t.Fatal(err)
		}
		var restored Config
		if err := json.Unmarshal(data, &restored); err != nil {
			t.Fatal(err)
		}
		if restored.FPV.RTSPEnabled != enabled || restored.FPV.RTSPHost != cfg.FPV.RTSPHost || restored.FPV.RTSPPort != 8554 ||
			restored.FPV.Port != 10000 || restored.FPV.Hosts[0] != "127.0.0.1" {
			t.Fatalf("lost FPV settings: %+v", restored.FPV)
		}
		if restored.FPV.VideoPreset != "ridge" || restored.FPV.VideoFile != cfg.FPV.VideoFile {
			t.Fatalf("lost video selection: %+v", restored.FPV)
		}
	}
}

func TestFPVRTSPHostValidation(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "0.0.0.0", "192.0.2.33", "169.254.1.2"} {
		cfg := DefaultConfig()
		cfg.FPV.RTSPHost = " " + host + " "
		snapshot, err := ForModule(cfg, "fpv")
		if err != nil || snapshot.FPV.RTSPHost != host {
			t.Fatalf("valid RTSP address %q: %+v, %v", host, snapshot, err)
		}
	}
	for _, host := range []string{"", " ", "bad", "255.255.255.255", "224.0.0.1", "::1", "127.0.0.1:554", "192.0.2.256"} {
		cfg := DefaultConfig()
		cfg.FPV.RTSPHost = host
		if _, err := ForModule(cfg, "fpv"); err == nil || !strings.Contains(err.Error(), "FPV RTSP 监听 IP") {
			t.Fatalf("invalid RTSP address %q: %v", host, err)
		}
		cfg.FPV.RTSPEnabled = false
		if err := ValidateConfig(cfg); err != nil {
			t.Fatalf("disabled stream blocked alerts: %v", err)
		}
		cfg.FPV.Enabled, cfg.FPV.RTSPEnabled = false, true
		if err := ValidateConfig(cfg); err != nil {
			t.Fatalf("disabled FPV blocked other modules: %v", err)
		}
	}
}

func TestFPVPresetValidation(t *testing.T) {
	cfg := DefaultConfig()
	for _, preset := range []string{"", "coast", "forest", "ridge", "vineyard"} {
		cfg.FPV.VideoPreset = preset
		snapshot, err := ForModule(cfg, "fpv")
		if err != nil || snapshot.FPV.VideoPreset == "" {
			t.Fatalf("invalid normalized preset %q: %v", preset, err)
		}
	}
	cfg.FPV.VideoPreset = "../unknown"
	if _, err := ForModule(cfg, "fpv"); err == nil || !strings.Contains(err.Error(), "FPV 视频预设无效") {
		t.Fatalf("expected preset error, got %v", err)
	}
	cfg.FPV.VideoFile = "/videos/local.mp4"
	if err := ValidateConfig(cfg); err != nil {
		t.Fatalf("inactive preset should not block a local video: %v", err)
	}
	cfg.FPV.VideoFile, cfg.FPV.RTSPEnabled = "", false
	if err := ValidateConfig(cfg); err != nil {
		t.Fatalf("inactive preset should not block reporting: %v", err)
	}
}

func TestFPVRTSPPortValidation(t *testing.T) {
	for _, port := range []int{-1, 0, 1, 554, 65535, 65536} {
		cfg := DefaultConfig()
		cfg.FPV.RTSPPort = port
		_, err := ForModule(cfg, "fpv")
		if port > 0 && port <= 65535 {
			if err != nil {
				t.Fatalf("valid port %d: %v", port, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "FPV RTSP") {
			t.Fatalf("invalid port %d: %v", port, err)
		}
		cfg.FPV.RTSPEnabled = false
		if err := ValidateConfig(cfg); err != nil {
			t.Fatalf("disabled video should not block FPV reports: %v", err)
		}
		cfg.FPV.Enabled, cfg.FPV.RTSPEnabled = false, true
		if err := ValidateConfig(cfg); err != nil {
			t.Fatalf("disabled FPV should not block other modules: %v", err)
		}
	}
}
