package scenes

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"virtual-device-ui/internal/config"
)

func TestSceneFolderAfterRename(t *testing.T) {
	for _, tc := range []struct {
		name            string
		legacy, current bool
	}{
		{"fresh install", false, false},
		{"upgrade", true, false},
		{"both locations", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			legacy := filepath.Join(home, ".virtual-device-ui", "scenes")
			current := filepath.Join(home, ".drone-simulator", "scenes")
			for dir, present := range map[string]bool{legacy: tc.legacy, current: tc.current} {
				if present {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
				}
			}
			want := current
			if tc.legacy && !tc.current {
				want = legacy
			}
			manager, err := NewManager()
			if err != nil {
				t.Fatal(err)
			}
			if manager.dir != want {
				t.Fatalf("got scene directory %q, want %q", manager.dir, want)
			}
			if err := manager.Save("保留的场景", config.DefaultConfig()); err != nil {
				t.Fatal(err)
			}
			reopened, err := NewManager()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := reopened.Load("保留的场景"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSceneNamesNeverAliasAnotherFile(t *testing.T) {
	m := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	if err := m.Save("A_B", cfg); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"A/B", "A\\B", "../unknown"} {
		if err := m.Save(invalid, cfg); err == nil {
			t.Errorf("accepted non-portable new name %q", invalid)
		}
		if err := m.Replace(invalid, cfg); err == nil {
			t.Errorf("accepted non-portable replacement name %q", invalid)
		}
		if err := m.Rename("A_B", invalid); err == nil {
			t.Errorf("renamed to non-portable name %q", invalid)
		}
		if _, err := m.Load(invalid); err == nil {
			t.Errorf("silently opened another file for %q", invalid)
		}
		if err := m.Delete(invalid); err == nil {
			t.Errorf("deleted another file for %q", invalid)
		}
	}
	if names, err := m.List(); err != nil || !slices.Equal(names, []string{"A_B"}) {
		t.Fatalf("unexpected final scene list %q: %v", names, err)
	}
}

func TestExportAutoExtensionNeverOverwritesAnotherFile(t *testing.T) {
	m := &Manager{dir: t.TempDir()}
	if err := m.Save("demo", config.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, filename := range []string{"backup", "backup.txt"} {
		path := filepath.Join(dir, filename)
		target := path + ".json"
		if err := os.WriteFile(target, []byte("previous"), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := m.Export("demo", path); !errors.Is(err, os.ErrExist) || got != "" {
			t.Errorf("unconfirmed export to %q returned %q, %v", path, got, err)
		}
		if data, err := os.ReadFile(target); err != nil || string(data) != "previous" {
			t.Errorf("automatically added suffix replaced existing file %q: %v", target, err)
		}
		if got, err := m.Export("demo", target); err != nil || got != target {
			t.Fatalf("export to explicitly confirmed destination returned %q, %v", got, err)
		}
		if data, err := os.ReadFile(target); err != nil || string(data) == "previous" {
			t.Fatalf("confirmed export did not update %q: %v", target, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("unexpected temporary files: %v, %v", entries, err)
	}
}

func TestExportAddsJSONExtension(t *testing.T) {
	manager := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	if err := manager.Save("demo", cfg); err != nil {
		t.Fatalf("save scene: %v", err)
	}

	exportPath, err := manager.Export("demo", filepath.Join(t.TempDir(), "scene-backup"))
	if err != nil {
		t.Fatalf("export scene: %v", err)
	}

	if filepath.Ext(exportPath) != ".json" {
		t.Fatalf("expected .json extension, got %q", exportPath)
	}
	if _, err := os.Stat(exportPath); err != nil {
		t.Fatalf("exported file missing: %v", err)
	}
}

func TestImportUsesUniqueSceneName(t *testing.T) {
	manager := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	if err := manager.Save("backup", cfg); err != nil {
		t.Fatalf("save original scene: %v", err)
	}

	importFile := filepath.Join(t.TempDir(), "backup.json")
	if _, err := manager.Export("backup", importFile); err != nil {
		t.Fatalf("prepare import file: %v", err)
	}

	importedName, err := manager.Import(importFile)
	if err != nil {
		t.Fatalf("import scene: %v", err)
	}

	if importedName != "backup (1)" {
		t.Fatalf("unexpected imported scene name: %q", importedName)
	}
	if _, err := manager.Load(importedName); err != nil {
		t.Fatalf("imported scene not loadable: %v", err)
	}
}

func TestSaveRejectsDuplicateScene(t *testing.T) {
	manager := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	if err := manager.Save("demo", cfg); err != nil {
		t.Fatalf("save original scene: %v", err)
	}

	if err := manager.Save("demo", cfg); err == nil {
		t.Fatal("expected duplicate scene save to fail")
	}
}

func TestRenameRejectsExistingScene(t *testing.T) {
	manager := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	if err := manager.Save("alpha", cfg); err != nil {
		t.Fatalf("save alpha: %v", err)
	}
	if err := manager.Save("beta", cfg); err != nil {
		t.Fatalf("save beta: %v", err)
	}

	if err := manager.Rename("alpha", "beta"); err == nil {
		t.Fatal("expected rename to existing scene to fail")
	}
}

func TestListReturnsSortedScenes(t *testing.T) {
	manager := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	for _, name := range []string{"charlie", "alpha", "bravo"} {
		if err := manager.Save(name, cfg); err != nil {
			t.Fatalf("save %s: %v", name, err)
		}
	}

	names, err := manager.List()
	if err != nil {
		t.Fatalf("list scenes: %v", err)
	}

	expected := []string{"alpha", "bravo", "charlie"}
	for i, name := range expected {
		if names[i] != name {
			t.Fatalf("expected sorted scenes %v, got %v", expected, names)
		}
	}
}

func TestIndependentTargetProfilesSurviveSceneBackup(t *testing.T) {
	manager := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{{Serial: "legacy"}}
	if err := manager.Save("legacy", cfg); err != nil {
		t.Fatal(err)
	}
	draft, err := manager.Load("legacy")
	if err != nil {
		t.Fatal(err)
	}
	config.EnsureTargetProfiles(draft)
	draft.DetectionTargets.PredefinedDrones[0].Serial = "detector"
	draft.DetectionTargets.RandomDroneRefreshInterval = 0
	draft.AnalysisTargets.PredefinedDrones[0].Serial = "parser"
	draft.AnalysisTargets.CenterPoint = config.GPS{Lat: 1, Lng: 2}
	if err := manager.Save("separate", draft); err != nil {
		t.Fatal(err)
	}
	backup, err := manager.Export("separate", filepath.Join(t.TempDir(), "backup"))
	if err != nil {
		t.Fatal(err)
	}
	name, err := manager.Import(backup)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := manager.Load(name)
	if err != nil {
		t.Fatal(err)
	}
	detection, err := config.ForModule(loaded, "detection")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := config.ForModule(loaded, "analysis")
	if err != nil {
		t.Fatal(err)
	}
	if detection.PredefinedDrones[0].Serial != "detector" || analysis.PredefinedDrones[0].Serial != "parser" ||
		detection.RandomDroneRefreshInterval != 0 || analysis.RandomDroneRefreshInterval != cfg.RandomDroneRefreshInterval ||
		analysis.CenterPoint != draft.AnalysisTargets.CenterPoint || detection.CenterPoint != analysis.CenterPoint {
		t.Fatal("backup changed or combined independent target profiles")
	}
	old, err := manager.Load("legacy")
	if err != nil {
		t.Fatal(err)
	}
	if old.PredefinedDrones[0].Serial != "legacy" || old.DetectionTargets != nil || old.AnalysisTargets != nil {
		t.Fatal("editing a copy changed the original scene")
	}
}

func TestAtomicWriteLeavesExistingDestinationOnFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "existing.json")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(target, []byte("{}")); err == nil {
		t.Fatal("replaced a directory after the initial rename failed")
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		t.Fatalf("existing destination lost: %v, %v", info, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary scene not cleaned up: %v, %v", entries, err)
	}
}

func TestAtomicLogExportReplacesFileWithoutTruncatingOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "simulator.log")
	previous := filepath.Join(dir, "previous.log")
	if err := os.WriteFile(path, []byte("old log"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, previous); err != nil {
		t.Skipf("filesystem does not support a second link to the original file: %v", err)
	}
	if err := WriteFileAtomic(path, []byte("new log")); err != nil {
		t.Fatal(err)
	}
	for filename, want := range map[string]string{previous: "old log", path: "new log"} {
		if data, err := os.ReadFile(filename); err != nil || string(data) != want {
			t.Errorf("file %q contains %q, %v, want %q", filename, data, err, want)
		}
	}
}

func TestUniqueNameReturnsFilesystemErrors(t *testing.T) {
	m := &Manager{dir: t.TempDir()}
	// A NUL makes the path invalid on every supported OS, including as root.
	if name, err := m.uniqueName("invalid\x00name"); err == nil || name != "" {
		t.Fatalf("expected a filesystem error for an invalid path, got %q, %v", name, err)
	}
}

func TestDisabledDetectionGroupRetainsInactiveDraft(t *testing.T) {
	m := &Manager{dir: t.TempDir()}
	cfg := config.DefaultConfig()
	config.EnsureTargetProfiles(cfg)
	cfg.DetectionDisabled = true
	cfg.Detections = make([]config.DetectionConfig, 3)
	for i := range cfg.Detections {
		cfg.Detections[i] = cfg.Detection
		cfg.Detections[i].DeviceID = 2000 + i
		cfg.Detections[i].Port = 9024 + i*2
	}
	cfg.Detections[1].Enabled = false
	cfg.Detections[0].Port = 0
	cfg.DetectionTargets.MinPushSpeed = 0
	cfg.JointDirection.Enabled = true
	if err := m.Save("paused", cfg); err != nil {
		t.Fatalf("disabled draft blocked saving: %v", err)
	}
	loaded, err := m.Load("paused")
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.DetectionDisabled || config.Enabled(loaded, "detection") || !loaded.Detections[0].Enabled ||
		loaded.Detections[1].Enabled || !loaded.Detections[2].Enabled || loaded.Detections[0].Port != 0 ||
		loaded.DetectionTargets.MinPushSpeed != 0 || !loaded.JointDirection.Enabled {
		t.Fatal("saving changed the group or its inactive draft")
	}
	if _, err := config.ForModule(loaded, "analysis"); err != nil {
		t.Fatalf("disabled draft blocked analysis: %v", err)
	}
	loaded.DetectionDisabled = false
	if err := config.ValidateConfig(loaded); err == nil {
		t.Fatal("re-enabling detection skipped draft validation")
	}
	loaded.DetectionTargets.MinPushSpeed = cfg.MinPushSpeed
	loaded.JointDirection.Enabled = false
	if err := config.ValidateConfig(loaded); err == nil {
		t.Fatal("re-enabling detection skipped device validation")
	}
	loaded.Detections[0].Port = cfg.Detections[2].Port
	if err := config.ValidateConfig(loaded); err == nil {
		t.Fatal("re-enabling detection skipped duplicate address validation")
	}
	loaded.DetectionDisabled = true
	if err := config.ValidateConfig(loaded); err != nil {
		t.Fatalf("duplicate inactive addresses blocked saving: %v", err)
	}
}

func TestMigratedScenesDoNotExportDeletedTargets(t *testing.T) {
	for _, tc := range []struct {
		name                string
		detection, analysis []config.PredefinedDrone
	}{
		{"deleted in both", nil, nil},
		{"kept only in analysis", nil, []config.PredefinedDrone{{Serial: "A"}}},
		{"edited independently", []config.PredefinedDrone{{Serial: "D"}}, []config.PredefinedDrone{{Serial: "A"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &Manager{dir: t.TempDir()}
			legacy := config.DefaultConfig()
			legacy.PredefinedDrones = []config.PredefinedDrone{{Serial: "deleted-serial", Model: "deleted-model"}}
			if err := m.Save("old", legacy); err != nil {
				t.Fatal(err)
			}
			cfg, err := m.Load("old")
			if err != nil {
				t.Fatal(err)
			}
			config.EnsureTargetProfiles(cfg)
			cfg.DetectionTargets.PredefinedDrones = tc.detection
			cfg.DetectionTargets.CenterPoint.Lat = 10
			cfg.AnalysisTargets.PredefinedDrones = tc.analysis
			cfg.AnalysisTargets.MinPushSpeed++
			if err := m.Replace("old", cfg); err != nil {
				t.Fatal(err)
			}
			exported, err := m.Export("old", filepath.Join(t.TempDir(), "exported.json"))
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{m.path("old"), exported} {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(data, []byte("deleted-")) {
					t.Errorf("%s still contains deleted target data", path)
				}
				var saved config.Config
				if err := json.Unmarshal(data, &saved); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(saved.PredefinedDrones, tc.detection) ||
					!slices.Equal(saved.DetectionTargets.PredefinedDrones, tc.detection) ||
					!slices.Equal(saved.AnalysisTargets.PredefinedDrones, tc.analysis) ||
					saved.CenterPoint != legacy.CenterPoint || saved.MinPushSpeed != legacy.MinPushSpeed {
					t.Errorf("%s combined profiles or changed unrelated root settings", path)
				}
			}
			if !slices.Equal(cfg.PredefinedDrones, legacy.PredefinedDrones) {
				t.Fatal("saving changed the editor's in-memory legacy list")
			}
		})
	}
}

func TestExportPreviouslyMigratedSceneDoesNotExposeStaleTargets(t *testing.T) {
	m := &Manager{dir: t.TempDir()}
	for _, tc := range []struct {
		name      string
		input     string
		unchanged bool
	}{
		{"legacy", `{"predefined_drones":[{"serial":"legacy"}]}`, true},
		{"one profile", `{"predefined_drones":[{"serial":"legacy"}],"detection_targets":{"predefined_drones":[]}}`, true},
		{"both profiles", `{"predefined_drones":[{"serial":"stale"}],"detection_targets":{"predefined_drones":[]},"analysis_targets":{"predefined_drones":[{"serial":"A"}]},"other":{"flag":true}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := m.path(tc.name)
			if err := os.WriteFile(source, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := m.Export(tc.name, filepath.Join(t.TempDir(), "backup.json"))
			if err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(source); err != nil || string(data) != tc.input {
				t.Fatal("export modified the saved scene")
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if tc.unchanged {
				if string(data) != tc.input {
					t.Fatal("legacy scene changed during export")
				}
				return
			}
			var check struct {
				Analysis config.TargetSettings `json:"analysis_targets"`
				Other    struct{ Flag bool }   `json:"other"`
			}
			if err := json.Unmarshal(data, &check); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte("stale")) || !check.Other.Flag || check.Analysis.PredefinedDrones[0].Serial != "A" {
				t.Fatal("export exposed stale targets or discarded unrelated fields")
			}
		})
	}
}
