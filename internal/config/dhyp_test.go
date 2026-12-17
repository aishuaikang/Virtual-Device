package config

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestDHYPSceneDefaultsAndRoundTrip(t *testing.T) {
	cfg := DefaultConfig()
	want := DHYPConfig{Enabled: true, Host: "127.0.0.1", Port: 9098, DeviceID: "DHYP-001", Protocol: "modern"}
	if cfg.DHYP != want || !Enabled(cfg, "dhyp") {
		t.Fatalf("unexpected defaults: %+v", cfg.DHYP)
	}

	// Unmarshalling into a reused draft must also reset any existing selection.
	if err := json.Unmarshal([]byte(`{"gps":{"enabled":false}}`), cfg); err != nil {
		t.Fatal(err)
	}
	want.Enabled = false
	if cfg.DHYP != want || Enabled(cfg, "dhyp") {
		t.Fatalf("a legacy scene changed the module selection: %+v", cfg.DHYP)
	}
	if _, err := ForModule(cfg, "dhyp"); err == nil {
		t.Fatal("started a disabled module")
	}
	if err := json.Unmarshal([]byte(`{"dhyp":{"enabled":true}}`), cfg); err != nil {
		t.Fatal(err)
	}
	want.Enabled = true
	if cfg.DHYP != want {
		t.Fatalf("missing fields lost their defaults: %+v", cfg.DHYP)
	}

	const scene = `{"dhyp":{"enabled":true,"host":" example.test ","port":19098,"source_ip":" 127.0.0.1 ",
		"device_id":" 设备-01 ","protocol":"legacy","position":{"lat":0,"lng":0},"altitude":-12.5}}`
	if err := json.Unmarshal([]byte(scene), cfg); err != nil {
		t.Fatal(err)
	}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	want = DHYPConfig{
		Enabled: true, Host: "example.test", Port: 19098, SourceIP: "127.0.0.1",
		DeviceID: "设备-01", Protocol: DHYPProtocolLegacy, Position: &GPS{}, Altitude: -12.5,
	}
	if !reflect.DeepEqual(cfg.DHYP, want) {
		t.Fatalf("unexpected loaded settings: %+v", cfg.DHYP)
	}
	encoded, err := MarshalScene(*cfg)
	if err != nil {
		t.Fatal(err)
	}
	var restored Config
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.DHYP, want) {
		t.Fatalf("settings changed after saving: %+v", restored.DHYP)
	}
}

func TestDHYPUsesSharedGPSStationAndOwnEndpoint(t *testing.T) {
	cfg := DefaultConfig()
	EnsureTargetProfiles(cfg)
	cfg.AnalysisTargets.CenterPoint = GPS{Lat: 47, Lng: 12}
	cfg.GPS.Altitude = -13.75
	cfg.GPS.Host = "invalid draft"
	cfg.Analysis.Hosts = []string{"example.test"}
	cfg.DHYP.Position = &GPS{Lat: -90, Lng: 180}
	cfg.DHYP.Altitude = 100
	check := func(want GPS) {
		t.Helper()
		run, err := ForModule(cfg, "dhyp")
		if err != nil {
			t.Fatal(err)
		}
		if run.DHYP.Host != "127.0.0.1" || run.DHYP.Position == nil || *run.DHYP.Position != want || run.DHYP.Altitude != cfg.GPS.Altitude {
			t.Fatalf("got %s %+v, want loopback %+v", run.DHYP.Host, run.DHYP.Position, want)
		}
		run.DHYP.Position.Lat++
	}
	check(cfg.AnalysisTargets.CenterPoint)
	if cfg.DHYP.Position.Lat != -90 || cfg.AnalysisTargets.CenterPoint.Lat != 47 {
		t.Fatal("taking a snapshot mutated the scene")
	}
	cfg.Analysis.Enabled = false
	check(cfg.CenterPoint)
	cfg.CenterPoint.Lat = math.NaN()
	if _, err := ForModule(cfg, "dhyp"); err == nil {
		t.Fatal("accepted an invalid scene center")
	}
	cfg.GPS.Position = &GPS{Lat: 25, Lng: 31}
	check(*cfg.GPS.Position)
	Clone(cfg).DHYP.Position.Lat++
	if cfg.DHYP.Position.Lat != -90 || cfg.GPS.Position.Lat != 25 {
		t.Fatal("snapshot or draft shared an explicit position")
	}
}

func TestDHYPValidationIsScoped(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*DHYPConfig)
	}{
		{"empty host", func(d *DHYPConfig) { d.Host = " " }},
		{"host with port", func(d *DHYPConfig) { d.Host = "localhost:9098" }},
		{"IPv6", func(d *DHYPConfig) { d.Host = "::1" }},
		{"zero port", func(d *DHYPConfig) { d.Port = 0 }},
		{"port overflow", func(d *DHYPConfig) { d.Port = 65536 }},
		{"wildcard source", func(d *DHYPConfig) { d.SourceIP = "0.0.0.0" }},
		{"protocol", func(d *DHYPConfig) { d.Protocol = "unknown" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tc.change(&cfg.DHYP)
			if err := ValidateConfig(cfg); err == nil {
				t.Fatal("invalid scene accepted")
			}
			if _, err := ForModule(cfg, "dhyp"); err == nil {
				t.Fatal("invalid module started")
			}
			cfg.DHYP.Enabled = false
			if err := ValidateConfig(cfg); err != nil {
				t.Fatalf("inactive draft blocked the scene: %v", err)
			}
		})
	}
}

func TestDHYPDeviceIDWireFormat(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DHYP.DeviceID = " " + strings.Repeat("中", 10) + "1 "
	if err := ValidateConfig(cfg); err != nil || len(cfg.DHYP.DeviceID) != 31 {
		t.Fatalf("31-byte ID was not preserved: %q %v", cfg.DHYP.DeviceID, err)
	}
	for _, id := range []string{" ", cfg.DHYP.DeviceID + "2", "A,B", "A\nB", "A\x00B", "A\"B", "A\\B", "A&B", "A\u2028B", "A\xffB"} {
		cfg.DHYP.DeviceID = id
		if err := ValidateConfig(cfg); err == nil {
			t.Errorf("accepted unsafe device ID %q", id)
		}
	}
}
