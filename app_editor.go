package main

import (
	"context"
	"reflect"
	"strings"
	"time"

	"virtual-device-ui/internal/config"
)

// EditorState restores a remounted webview without resetting a running session.
type EditorState struct {
	Config config.Config `json:"config"`
	Scene  string        `json:"scene"`
	Dirty  bool          `json:"dirty"`
}

func cloneConfig(cfg *config.Config) *config.Config {
	return config.Clone(cfg)
}

func normalizeConfigCopy(cfg *config.Config) *config.Config {
	next := cloneConfig(cfg)
	config.NormalizeConfig(next)
	config.EnsureStationPosition(next)
	config.EnsureTargetProfiles(next)
	return next
}

func validateConfigCopy(cfg *config.Config) (*config.Config, error) {
	next := normalizeConfigCopy(cfg)
	if err := config.ValidateConfig(next); err != nil {
		return nil, err
	}
	return next, nil
}

func (a *App) GetEditorState() EditorState {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return EditorState{
		Config: *cloneConfig(a.currentCfg),
		Scene:  a.selectedScene,
		Dirty:  a.dirty,
	}
}

// GetDefaultConfig explicitly resets the editor. Initial loads use GetEditorState.
func (a *App) GetDefaultConfig() config.Config {
	// The legacy API cannot return a switch error. Leave the editor intact
	// when the requested reset races a newly started simulation.
	cfg, err := a.LoadScene("")
	if err != nil {
		return a.GetEditorState().Config
	}
	return cfg
}

func (a *App) SyncCurrentConfig(cfg config.Config) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	// Keep the draft even when a live update is rejected. It must still
	// trigger the close dialog and remain available for correction.
	next := a.setCurrentConfig(&cfg)
	return a.engine.UpdateRuntimeConfig(*next)
}

func (a *App) setCurrentConfig(cfg *config.Config) *config.Config {
	next := normalizeConfigCopy(cfg)
	a.storeDraft(next)
	return next
}

// Published snapshots are immutable. Only replace the current pointer on edits.
func (a *App) storeDraft(next *config.Config) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	a.currentCfg = next
	a.dirty = !reflect.DeepEqual(next, a.baselineCfg)
}

func (a *App) setConfigBaseline(cfg *config.Config, selectedScene string) {
	next := normalizeConfigCopy(cfg)
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	a.currentCfg, a.baselineCfg = next, next
	a.selectedScene = strings.TrimSpace(selectedScene)
	a.dirty = false
}

// EditorReady opts into close handling once the frontend listener is attached.
// A startup failure before that point must not leave an unclosable window.
func (a *App) EditorReady() {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	a.editorReady = true
}

// A native close or application quit can arrive before the last input blur.
// Defer the decision until the editor has flushed all pending changes.
func (a *App) beforeClose(ctx context.Context) bool {
	a.stateMu.RLock()
	intercept := a.editorReady && !a.closeApproved && ctx.Err() == nil
	scene := a.selectedScene
	a.stateMu.RUnlock()
	if intercept {
		a.emit("close-requested", scene)
	}
	return intercept
}

// CheckClose returns true when the editor should ask whether to save.
// A clean draft exits directly, without a second native confirmation.
func (a *App) CheckClose() bool {
	a.editMu.Lock()
	a.stateMu.Lock()
	dirty := a.dirty
	quit := !dirty && !a.closeApproved
	if quit {
		a.closeApproved = true
	}
	a.stateMu.Unlock()
	a.editMu.Unlock()
	if quit {
		a.quit()
	}
	return dirty
}

func (a *App) prepareClose(save bool) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	if save {
		state := a.GetEditorState()
		if state.Dirty {
			name := state.Scene
			if name == "" {
				name = a.nextCloseSaveSceneName(a.dialogMessages().saveName + " " + time.Now().Format("2006-01-02 15-04-05"))
			}
			if err := a.saveScene(name, &state.Config, state.Scene != ""); err != nil {
				return err
			}
		}
	}
	a.stateMu.Lock()
	a.closeApproved = true
	a.stateMu.Unlock()
	return nil
}

func (a *App) ConfirmClose(save bool) error {
	if err := a.prepareClose(save); err != nil {
		return err
	}
	a.quit()
	return nil
}
