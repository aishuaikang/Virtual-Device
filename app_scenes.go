package main

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"virtual-device-ui/internal/config"
)

var errScenesUnavailable = errors.New("场景管理器未初始化")

func (a *App) nextCloseSaveSceneName(base string) string {
	if a.sceneManager == nil {
		return base
	}

	names, err := a.sceneManager.List()
	if err != nil {
		return base
	}

	existing := make(map[string]struct{}, len(names))
	for _, name := range names {
		existing[name] = struct{}{}
	}

	if _, exists := existing[base]; !exists {
		return base
	}

	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)", base, i)
		if _, exists := existing[candidate]; !exists {
			return candidate
		}
	}
}

func (a *App) ListScenes() ([]string, error) {
	if a.sceneManager == nil {
		return nil, errScenesUnavailable
	}
	return a.sceneManager.List()
}

func (a *App) LoadScene(name string) (config.Config, error) {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	// This lock also protects StartModule and StartEngine. A stale status
	// poll must never let a switch replace a running session's draft.
	if a.engine != nil && a.engine.IsRunning() {
		return config.Config{}, errors.New("请先停止模拟器，再切换场景")
	}
	var cfg *config.Config
	if name == "" {
		cfg = config.DefaultConfig()
	} else {
		if a.sceneManager == nil {
			return config.Config{}, errScenesUnavailable
		}
		var err error
		cfg, err = a.sceneManager.Load(name)
		if err != nil {
			return config.Config{}, err
		}
	}
	config.EnsureTargetProfiles(cfg)
	a.setConfigBaseline(cfg, name)
	return *cfg, nil
}

func (a *App) SaveScene(name string, cfg config.Config, overwrite bool) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	return a.saveScene(name, &cfg, overwrite)
}

func (a *App) saveScene(name string, cfg *config.Config, overwrite bool) error {
	if a.sceneManager == nil {
		return errScenesUnavailable
	}
	next, err := validateConfigCopy(cfg)
	if err != nil {
		return err
	}
	write := a.sceneManager.Save
	if overwrite {
		write = a.sceneManager.Replace
	}
	if err := write(name, next); err != nil {
		return err
	}
	a.setConfigBaseline(next, name)
	return nil
}

func (a *App) DeleteScene(name string) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	if a.sceneManager == nil {
		return errScenesUnavailable
	}
	if a.engine != nil && a.engine.IsRunning() {
		return errors.New("请先停止模拟器，再删除场景")
	}
	if err := a.sceneManager.Delete(name); err != nil {
		return err
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if a.selectedScene == strings.TrimSpace(name) {
		// A clean deletion restores defaults. Unsaved edits survive as a
		// nameless draft, compared to defaults for the exit confirmation.
		a.selectedScene = ""
		a.baselineCfg = normalizeConfigCopy(config.DefaultConfig())
		if !a.dirty {
			a.currentCfg = a.baselineCfg
		}
		a.dirty = !reflect.DeepEqual(a.currentCfg, a.baselineCfg)
	}
	return nil
}

func (a *App) RenameScene(oldName, newName string) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	if a.sceneManager == nil {
		return errScenesUnavailable
	}
	if a.engine != nil && a.engine.IsRunning() {
		return errors.New("请先停止模拟器，再重命名场景")
	}
	oldName, newName = strings.TrimSpace(oldName), strings.TrimSpace(newName)
	if oldName == newName {
		return nil
	}
	if err := a.sceneManager.Rename(oldName, newName); err != nil {
		return err
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if a.selectedScene == oldName {
		a.selectedScene = newName
	}
	return nil
}
