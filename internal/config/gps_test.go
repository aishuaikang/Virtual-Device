package config

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestGPSSceneDefaultsAndLegacyOptIn(t *testing.T) {
	cfg := DefaultConfig()
	if !Enabled(cfg, "gps") || cfg.GPS.Port != 10001 || cfg.GPS.Host != "" || cfg.GPS.Position != nil {
		t.Fatalf("unexpected GPS defaults: %+v", cfg.GPS)
	}
	data, err := MarshalScene(*cfg)
	if err != nil {
		t.Fatal(err)
	}
	var old map[string]json.RawMessage
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	delete(old, "gps")
	data, err = json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		t.Fatal(err)
	}
	if Enabled(cfg, "gps") || cfg.GPS.Port != 10001 {
		t.Fatalf("older scenes must retain their module selection: %+v", cfg.GPS)
	}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	cfg.GPS = GPSConfig{
		Enabled: true, Host: " gps.example.test ", Port: 16001, SourceIP: " 127.0.0.1 ",
		Position: &GPS{Lat: -33.8, Lng: -70.7}, Altitude: -11.25,
	}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	data, err = MarshalScene(*cfg)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Config
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.GPS.Host != "gps.example.test" || loaded.GPS.SourceIP != "127.0.0.1" || !reflect.DeepEqual(loaded.GPS, cfg.GPS) {
		t.Fatalf("GPS did not survive saving and reloading: %+v", loaded.GPS)
	}
	cloned := Clone(cfg)
	cloned.GPS.Position.Lat = 20
	if cfg.GPS.Position.Lat != -33.8 {
		t.Fatal("GPS position shared with a draft")
	}
}

func TestGPSFollowsOnlyActiveAnalysisSettings(t *testing.T) {
	cfg := DefaultConfig()
	EnsureTargetProfiles(cfg)
	cfg.Analysis.Hosts = []string{"  ", " 192.0.2.9 ", "192.0.2.11"}
	cfg.AnalysisTargets.CenterPoint = GPS{Lat: 38.5, Lng: 119.25}
	cfg.DetectionTargets.CenterPoint = GPS{Lat: 8, Lng: 89}
	check := func(host string, point GPS) {
		t.Helper()
		run, err := ForModule(cfg, "gps")
		if err != nil {
			t.Fatal(err)
		}
		if run.GPS.Host != host || run.GPS.Position == nil || *run.GPS.Position != point {
			t.Fatalf("resolved %q %+v, want %q %+v", run.GPS.Host, run.GPS.Position, host, point)
		}
		run.GPS.Position.Lat++
	}
	check("192.0.2.9", cfg.AnalysisTargets.CenterPoint)
	if cfg.GPS.Host != "" || cfg.GPS.Position != nil || cfg.AnalysisTargets.CenterPoint.Lat != 38.5 {
		t.Fatal("starting a simulation overwrote auto mode")
	}
	cfg.Analysis.Transport = AnalysisTransportUDPServer
	cfg.Analysis.ListenHost = "0.0.0.0"
	check("127.0.0.1", cfg.AnalysisTargets.CenterPoint)
	cfg.Analysis.Transport = AnalysisTransportTCPClient
	cfg.Analysis.Enabled = false
	check("127.0.0.1", cfg.CenterPoint)
	cfg.GPS.Host = "localhost"
	cfg.GPS.Position = &GPS{Lat: 32, Lng: 101}
	check("localhost", *cfg.GPS.Position)
	if cfg.GPS.Position.Lat != 32 {
		t.Fatal("runtime mutated the custom position")
	}
}

func TestGPSRejectsUnusableFixesAndEndpointsOnlyWhenEnabled(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*GPSConfig)
	}{
		{"zero port", func(g *GPSConfig) { g.Port = 0 }},
		{"invalid port", func(g *GPSConfig) { g.Port = 65536 }},
		{"bad host", func(g *GPSConfig) { g.Host = "bad host" }},
		{"IPv6 host", func(g *GPSConfig) { g.Host = "::1" }},
		{"wildcard", func(g *GPSConfig) { g.Host = "0.0.0.0" }},
		{"host with port", func(g *GPSConfig) { g.Host = "127.0.0.1:10001" }},
		{"invalid source", func(g *GPSConfig) { g.SourceIP = "not.an.ip" }},
		{"multicast source", func(g *GPSConfig) { g.SourceIP = "224.0.0.1" }},
		{"non-finite altitude", func(g *GPSConfig) { g.Altitude = math.Inf(1) }},
		{"latitude", func(g *GPSConfig) { g.Position = &GPS{Lat: 91, Lng: 10} }},
		{"longitude", func(g *GPSConfig) { g.Position = &GPS{Lat: 45, Lng: math.NaN()} }},
		{"zero axis", func(g *GPSConfig) { g.Position = &GPS{Lng: 110} }},
		{"rounded to zero", func(g *GPSConfig) { g.Position = &GPS{Lat: 45, Lng: 1e-10} }},
		{"near origin", func(g *GPSConfig) { g.Position = &GPS{Lat: -0.02, Lng: 0.09} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tc.change(&cfg.GPS)
			if err := ValidateConfig(cfg); err == nil {
				t.Fatal("invalid GPS config accepted")
			}
			if _, err := ForModule(cfg, "gps"); err == nil {
				t.Fatal("invalid GPS allowed on individual session start")
			}
			cfg.GPS.Enabled = false
			if err := ValidateConfig(cfg); err != nil {
				t.Fatalf("inactive GPS blocked another module: %v", err)
			}
		})
	}
}
