package main

import (
	"log"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/engine"
)

func TestEditorStatePreservesDraftAcrossWebviewReload(t *testing.T) {
	app := NewApp()
	initial := app.GetEditorState()
	if initial.Dirty || initial.Scene != "" || initial.Config.DetectionTargets == nil || initial.Config.AnalysisTargets == nil {
		t.Fatalf("invalid initial state: %+v", initial)
	}

	// The generated Wails classes convert null slices to empty arrays.
	cfg := initial.Config
	cfg.JointDirection.Targets = []config.JointDirectionTarget{}
	cfg.PredefinedDrones = []config.PredefinedDrone{}
	cfg.DetectionTargets.PredefinedDrones = []config.PredefinedDrone{}
	cfg.AnalysisTargets.PredefinedDrones = []config.PredefinedDrone{}
	if err := app.SyncCurrentConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if app.GetEditorState().Dirty {
		t.Fatal("Wails array round trip marked a clean draft dirty")
	}

	cfg.DetectionTargets.MinPushSpeed++
	if err := app.SyncCurrentConfig(cfg); err != nil {
		t.Fatal(err)
	}
	draft := app.GetEditorState()
	if !draft.Dirty || draft.Config.DetectionTargets.MinPushSpeed != cfg.DetectionTargets.MinPushSpeed ||
		draft.Config.AnalysisTargets.MinPushSpeed != initial.Config.MinPushSpeed {
		t.Fatalf("reloaded draft lost per-simulation values: %+v", draft)
	}
	draft.Config.DetectionTargets.MinPushSpeed++
	cfg.DetectionTargets.MinPushSpeed++
	if latest := app.GetEditorState(); latest.Config.DetectionTargets.MinPushSpeed != initial.Config.MinPushSpeed+1 {
		t.Fatal("a caller mutated an internal editor snapshot")
	}
	app.GetDefaultConfig()
	if app.GetEditorState().Dirty {
		t.Fatal("explicit reset did not clear the draft")
	}
}

func TestCloseFlushesPendingEditsBeforePrompt(t *testing.T) {
	app := sceneTestApp(t)
	app.engine = engine.New()
	cfg := config.DefaultConfig()
	if err := app.SaveScene("Demo", *cfg, false); err != nil {
		t.Fatal(err)
	}
	var events, quits int
	app.emit = func(event, scene string) {
		events++
		if event != "close-requested" || scene != "Demo" {
			t.Errorf("unexpected event %q for scene %q", event, scene)
		}
	}
	app.quit = func() { quits++ }
	app.EditorReady()
	if !app.beforeClose(t.Context()) || events != 1 || quits != 0 {
		t.Fatal("a native close bypassed the editor flush")
	}

	// Simulate an input losing focus in response to the close event.
	cfg.MinPushSpeed++
	if err := app.SyncCurrentConfig(*cfg); err != nil {
		t.Fatal(err)
	}
	if !app.CheckClose() || quits != 0 {
		t.Fatal("a pending edit did not request confirmation")
	}
	if err := app.ConfirmClose(true); err != nil {
		t.Fatal(err)
	}
	if quits != 1 || app.beforeClose(t.Context()) {
		t.Fatal("confirmed quit was intercepted a second time")
	}
	stored, err := app.sceneManager.Load("Demo")
	if err != nil || stored.MinPushSpeed != cfg.MinPushSpeed {
		t.Fatalf("save did not include the last edit: %v", err)
	}
}

func TestCleanCloseWithoutMountOrConfirmation(t *testing.T) {
	app := NewApp()
	if app.beforeClose(t.Context()) {
		t.Fatal("a failed frontend startup would trap the user")
	}
	var quits int
	app.emit = func(_, _ string) {}
	app.quit = func() { quits++ }
	app.EditorReady()
	if !app.beforeClose(t.Context()) || app.CheckClose() || app.CheckClose() || quits != 1 {
		t.Fatalf("clean close quit %d times, want once", quits)
	}
}

func TestServiceLifecycleLeavesProcessLoggerAlone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := NewApp()
	previous, flags := log.Writer(), log.Flags()
	if err := app.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if log.Writer() != previous || log.Flags() != flags {
		t.Fatal("the service must not install a log forwarder")
	}
	if err := app.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if log.Writer() != previous || log.Flags() != flags {
		t.Fatal("service leaked its process logger")
	}
	if err := app.StartModule("analysis", app.GetEditorState().Config); err == nil {
		app.StopEngine()
		t.Fatal("a late start request reopened a session after shutdown")
	}
}

func TestLoadLegacySceneLeavesOriginalIntact(t *testing.T) {
	app := sceneTestApp(t)
	// Write the original format directly. Saving with today's defaults would
	// add a DHYP selection that did not exist when this scene was created.
	const legacy = `{"min_push_speed":125,"gps":{"enabled":true,"position":{"lat":12,"lng":34}}}`
	path := filepath.Join(os.Getenv("HOME"), ".drone-simulator", "scenes", "v2.json")
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := app.LoadScene("v2")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AnalysisTargets == nil || cfg.DetectionTargets == nil || cfg.DetectionTargets.MinPushSpeed != 125 {
		t.Fatal("legacy values were not applied to both simulation profiles")
	}
	if state := app.GetEditorState(); state.Dirty || state.Scene != "v2" || !cfg.GPS.Enabled || cfg.DHYP.Enabled || state.Config.DHYP.Enabled {
		t.Fatal("opening a legacy scene changed its selection or marked it dirty")
	}
	cfg.AnalysisTargets.MinPushSpeed = 250
	cfg.DHYP.Enabled = true
	if cfg.DetectionTargets.MinPushSpeed != 125 || app.GetEditorState().Config.AnalysisTargets.MinPushSpeed != 125 {
		t.Fatal("simulation profiles or editor draft shared mutable state")
	}
	if err := app.SaveScene("v3", cfg, false); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil || string(original) != legacy {
		t.Fatalf("loading and saving a copy changed the original scene: %v", err)
	}
	stored, err := app.LoadScene("v3")
	if err != nil || !stored.DHYP.Enabled || !stored.GPS.Enabled || stored.AnalysisTargets.MinPushSpeed != 250 || stored.DetectionTargets.MinPushSpeed != 125 {
		t.Fatalf("module selection or per-simulation profiles lost after save: %v", err)
	}
}

func TestModuleStartValidatesOnlySelectedSimulation(t *testing.T) {
	app := NewApp()
	t.Cleanup(app.StopEngine)
	cfg := app.GetEditorState().Config
	cfg.DetectionTargets.MinPushSpeed = 0
	cfg.Analysis.Transport = config.AnalysisTransportUDPServer
	cfg.Analysis.ListenHost = "127.0.0.1"
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Analysis.Port = conn.LocalAddr().(*net.UDPAddr).Port
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := app.StartModule("analysis", cfg); err != nil {
		t.Fatalf("unrelated draft prevented start: %v", err)
	}
	if err := app.StartModule("detection", cfg); err == nil {
		t.Fatal("invalid target settings passed validation")
	}
	status := app.GetStatus()
	if !status.Running {
		t.Fatal("failed start stopped another simulation")
	}
	for _, module := range status.Modules {
		if module.Running != (module.Name == "analysis") {
			t.Fatalf("wrong module running state: %+v", module)
		}
	}
	if err := app.StopModule("analysis"); err != nil || app.GetStatus().Running {
		t.Fatalf("single-module stop failed: %v", err)
	}
}
