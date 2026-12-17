package main

import (
	"net"
	"reflect"
	"testing"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/engine"
)

func TestEditorPinsLegacyGPSPositionWhenOpeningAScene(t *testing.T) {
	app := sceneTestApp(t)
	app.engine = engine.New()
	for _, tc := range []struct {
		name     string
		analysis bool
	}{
		{"analysis center", true},
		{"scene center", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			legacy := config.DefaultConfig()
			config.EnsureTargetProfiles(legacy)
			legacy.GPS.Enabled = false
			legacy.Analysis.Enabled = tc.analysis
			legacy.AnalysisTargets.CenterPoint = config.GPS{Lat: -33.8568, Lng: 151.2153}
			legacy.DHYP.Position = &config.GPS{Lat: 40, Lng: 80}
			want := legacy.CenterPoint
			if tc.analysis {
				want = legacy.AnalysisTargets.CenterPoint
			}
			if err := app.sceneManager.Save(tc.name, legacy); err != nil {
				t.Fatal(err)
			}
			cfg, err := app.LoadScene(tc.name)
			if err != nil {
				t.Fatal(err)
			}
			state := app.GetEditorState()
			if state.Dirty || !reflect.DeepEqual(state.Config, cfg) || cfg.GPS.Position == nil || *cfg.GPS.Position != want {
				t.Fatalf("editor failed to load the original GPS station: %+v", cfg.GPS)
			}
			cfg.Analysis.Enabled = !cfg.Analysis.Enabled
			if err := app.SyncCurrentConfig(cfg); err != nil {
				t.Fatal(err)
			}
			if got := app.GetEditorState().Config.GPS.Position; got == nil || *got != want {
				t.Fatal("changing the module selection moved the station")
			}
			*cfg.GPS.Position = config.GPS{Lat: 15, Lng: -76}
			cfg.GPS.Altitude = 12.75
			if err := app.SaveScene(tc.name+" edited", cfg, false); err != nil {
				t.Fatal(err)
			}
			saved, err := app.LoadScene(tc.name + " edited")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(saved.GPS, cfg.GPS) || !reflect.DeepEqual(saved.DHYP, legacy.DHYP) ||
				saved.AnalysisTargets.CenterPoint != legacy.AnalysisTargets.CenterPoint || saved.CenterPoint != legacy.CenterPoint {
				t.Fatal("saving lost the station or changed a legacy setting")
			}
		})
	}
}

func TestDeletingSelectedSceneRestoresDefaultsOrKeepsEdits(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		app := sceneTestApp(t)
		app.engine = engine.New()
		defaults := app.GetEditorState()
		cfg := defaults.Config
		cfg.Analysis.DroneCount = 8
		if err := app.SaveScene("custom", cfg, false); err != nil {
			t.Fatal(err)
		}
		if dirty {
			cfg.Analysis.DroneCount = 11
			if err := app.SyncCurrentConfig(cfg); err != nil {
				t.Fatal(err)
			}
		}
		if err := app.DeleteScene("custom"); err != nil {
			t.Fatal(err)
		}
		state := app.GetEditorState()
		if !dirty && !reflect.DeepEqual(state, defaults) {
			t.Fatal("deleted selection still applied saved settings")
		}
		if dirty && (!state.Dirty || state.Scene != "" || state.Config.Analysis.DroneCount != 11) {
			t.Fatal("unsaved edits were lost or still point to a deleted selection")
		}
		if err := app.SyncCurrentConfig(defaults.Config); err != nil || app.GetEditorState().Dirty {
			t.Fatalf("deletion did not restore a default baseline: %v", err)
		}
	}
}

func TestSceneSwitchWhileRunningKeepsDraft(t *testing.T) {
	app := sceneTestApp(t)
	app.engine = engine.New()
	t.Cleanup(app.StopEngine)
	cfg := app.GetEditorState().Config
	if err := app.SaveScene("Other", cfg, false); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveScene("Current", cfg, false); err != nil {
		t.Fatal(err)
	}
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Analysis.Transport = config.AnalysisTransportUDPServer
	cfg.Analysis.ListenHost = "127.0.0.1"
	cfg.Analysis.Port = conn.LocalAddr().(*net.UDPAddr).Port
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := app.StartModule("analysis", cfg); err != nil {
		t.Fatal(err)
	}
	before := app.GetEditorState()
	if !before.Dirty || before.Scene != "Current" {
		t.Fatal("expected a modified named scene")
	}
	for _, name := range []string{"Other", ""} {
		if _, err := app.LoadScene(name); err == nil {
			t.Errorf("allowed scene switch to %q while running", name)
		}
	}
	if err := app.DeleteScene("Current"); err == nil {
		t.Error("deletion of the current scene allowed during simulation")
	}
	if err := app.RenameScene("Current", "Renamed"); err == nil {
		t.Error("rename of the current scene allowed during simulation")
	}
	if got := app.GetDefaultConfig(); !reflect.DeepEqual(got, before.Config) {
		t.Error("legacy reset returned a different config while running")
	}
	if !reflect.DeepEqual(app.GetEditorState(), before) || !app.GetStatus().Running {
		t.Error("rejected switch changed active draft, selection or simulation")
	}
	if err := app.SaveScene("Snapshot", cfg, false); err != nil {
		t.Fatalf("saving a snapshot during a run must remain possible: %v", err)
	}
	app.StopEngine()
	if _, err := app.LoadScene("Other"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.LoadScene(""); err != nil {
		t.Fatal(err)
	}
	if state := app.GetEditorState(); state.Scene != "" || state.Dirty || state.Config.DetectionTargets == nil || state.Config.AnalysisTargets == nil {
		t.Fatal("default scene was not restored after stopping")
	}
}
