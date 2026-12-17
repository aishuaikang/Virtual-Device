// Package engine owns simulator sessions. One session is one independently
// startable module, including all of its listeners and generated targets.
package engine

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/modules"
	"virtual-device-ui/internal/simlog"
)

var moduleOrder = []modules.ModuleType{
	modules.ModuleTypeDetection,
	modules.ModuleTypeAnalysis,
	modules.ModuleTypeGPS,
	modules.ModuleTypeFPV,
	modules.ModuleTypeOmnidirectionalDefense,
	modules.ModuleTypeDirectionalDefense,
	modules.ModuleTypePrecisionDF,
	modules.ModuleTypeDirectionalNarrowbandDefense,
	modules.ModuleTypeDHYP,
}

type Engine struct {
	mu   sync.RWMutex
	runs map[modules.ModuleType]*session
}

func New() *Engine {
	return &Engine{runs: make(map[modules.ModuleType]*session)}
}

// Start prepares all enabled modules from a validated scene. Previously started
// sessions are preserved, including when a new listener cannot be acquired.
func (e *Engine) Start(cfg *config.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if cfg == nil {
		return fmt.Errorf("配置不能为空")
	}
	var pending []*session
	for _, id := range moduleOrder {
		if e.runs[id] != nil || !config.Enabled(cfg, string(id)) {
			continue
		}
		// The app validates the full scene. Direct callers may use port 0 to
		// request an OS-assigned listener in loopback integration tests.
		snapshot, err := config.ModuleSnapshot(cfg, string(id))
		if err == nil {
			var run *session
			run, err = prepare(id, snapshot)
			if err == nil {
				pending = append(pending, run)
				continue
			}
		}
		for _, run := range pending {
			run.stop()
		}
		id.Logger().Error("启动失败", "rollback", len(pending), "err", err)
		return fmt.Errorf("%s: %w", id, err)
	}
	if len(pending) == 0 && len(e.runs) == 0 {
		return fmt.Errorf("请先启用一个模块")
	}
	e.launch(pending...)
	return nil
}

// StartModule validates only the requested module. Incomplete drafts on other
// pages must never prevent starting, or replace a running session's settings.
func (e *Engine) StartModule(name string, cfg *config.Config) error {
	id := modules.ModuleType(name)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.runs[id] != nil {
		return nil
	}
	snapshot, err := config.ForModule(cfg, name)
	if err != nil {
		id.Logger().Warn("配置校验失败", "err", err)
		return err
	}
	run, err := prepare(id, snapshot)
	if err != nil {
		id.Logger().Error("启动失败", "err", err)
		return fmt.Errorf("%s: %w", id, err)
	}
	e.launch(run)
	return nil
}

// Emit one lifecycle event for a batch, after all listeners are acquired.
// Never announce rolled-back preparations or modules that were already running.
func (e *Engine) launch(runs ...*session) {
	if len(runs) == 0 {
		return
	}
	batchLogger(runs).Info("已启动")
	for _, run := range runs {
		e.runs[run.id] = run
		run.start()
	}
}

func batchLogger(runs []*session) *simlog.Logger {
	if len(runs) == 1 {
		return runs[0].id.Logger()
	}
	names := make([]string, len(runs))
	for i, run := range runs {
		names[i] = run.id.Label()
	}
	return simlog.New("engine", "模拟", "count", len(runs), "modules", strings.Join(names, "、"))
}

func (e *Engine) StopModule(name string) error {
	id := modules.ModuleType(name)
	if !slices.Contains(moduleOrder, id) {
		return fmt.Errorf("未知模块 %q", name)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stop(id)
	return nil
}

func (e *Engine) stop(ids ...modules.ModuleType) {
	var stopped []*session
	var first time.Time
	for _, id := range ids {
		if run := e.runs[id]; run != nil {
			run.stop()
			delete(e.runs, id)
			stopped = append(stopped, run)
			if first.IsZero() || run.startedAt.Before(first) {
				first = run.startedAt
			}
		}
	}
	if len(stopped) != 0 {
		batchLogger(stopped).Info("已停止", "duration", time.Since(first).Round(time.Millisecond))
	}
}

func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stop(moduleOrder...)
}

func (e *Engine) IsRunning() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.runs) > 0
}

func (e *Engine) UpdateJointDirection(settings config.JointDirectionConfig) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	run := e.runs[modules.ModuleTypeDetection]
	if err := run.validateJoint(settings); err != nil {
		return err
	}
	if run != nil && run.joint != nil {
		run.joint.Update(settings)
	}
	return nil
}

func (run *session) validateJoint(settings config.JointDirectionConfig) error {
	if run == nil {
		return nil
	}
	if run.joint == nil {
		if settings.Enabled {
			return fmt.Errorf("请先停止侦测模拟再开启联合测向测试")
		}
		return nil
	}
	return config.ValidateJointDirectionUpdate(*run.joint.Snapshot(), settings)
}

// UpdateRuntimeConfig applies only live-editable settings. A stopped module's
// draft can be changed freely while a different module continues running.
func (e *Engine) UpdateRuntimeConfig(cfg config.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	detection := e.runs[modules.ModuleTypeDetection]
	if err := detection.validateJoint(cfg.JointDirection); err != nil {
		return err
	}
	fpv := e.runs[modules.ModuleTypeFPV]
	updateVideo := fpv != nil && fpv.video != nil && cfg.FPV.Enabled && cfg.FPV.RTSPEnabled && cfg.FPV.VideoFile == ""
	if updateVideo {
		if err := config.ValidateFPVPreset(cfg.FPV.VideoPreset); err != nil {
			return err
		}
	}
	if run := e.runs[modules.ModuleTypeOmnidirectionalDefense]; run != nil {
		if err := run.omni.UpdateSimulation(cfg.OmnidirectionalDefense); err != nil {
			return err
		}
	}
	if detection != nil && detection.joint != nil {
		detection.joint.Update(cfg.JointDirection)
	}
	if updateVideo {
		return fpv.video.SetPreset(cfg.FPV.VideoPreset)
	}
	return nil
}

// SetDHYPDemo changes the running device without editing the scene.
func (e *Engine) SetDHYPDemo(mode string) error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	run := e.runs[modules.ModuleTypeDHYP]
	if run == nil || run.dhyp == nil {
		return fmt.Errorf("导航诱骗模块未运行")
	}
	return run.dhyp.SetDemo(mode)
}

// SetFlightSpeed publishes one position per simulated second at every rate.
// Report intervals stay on the wall clock.
func (e *Engine) SetFlightSpeed(multiplier int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	run := e.runs[modules.ModuleTypeAnalysis]
	if run == nil || run.analysis == nil {
		return fmt.Errorf("请先启动解析模拟")
	}
	if err := run.analysis.SetFlightSpeed(multiplier); err != nil {
		return err
	}
	run.flightSpeed = multiplier
	run.flightTicker.Reset(time.Second / time.Duration(multiplier))
	return nil
}

func (e *Engine) SetDroneHeading(id string, heading float64, manual bool) error {
	return e.SetDroneFlight(id, heading, nil, manual)
}

func (e *Engine) SetDroneFlight(id string, heading float64, speed *float64, manual bool) error {
	return e.controlDrone(func(generator mocks.AnalysisGenerator) (bool, error) {
		return generator.SetDroneFlight(id, heading, speed, manual)
	})
}

func (e *Engine) SetDroneSpeed(id string, speed float64) error {
	return e.controlDrone(func(generator mocks.AnalysisGenerator) (bool, error) {
		return generator.SetDroneSpeed(id, speed)
	})
}

func (e *Engine) SetDroneProtocol(id, protocol string) error {
	return e.controlDrone(func(generator mocks.AnalysisGenerator) (bool, error) {
		return generator.SetDroneProtocol(id, protocol)
	})
}

func (e *Engine) SetDroneReporting(id string, mode string, frequency int) error {
	return e.controlDrone(func(generator mocks.AnalysisGenerator) (bool, error) {
		return generator.SetDroneReporting(id, mode, frequency)
	})
}

func (e *Engine) controlDrone(apply func(mocks.AnalysisGenerator) (bool, error)) error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	run := e.runs[modules.ModuleTypeAnalysis]
	if run == nil || run.analysis == nil {
		return fmt.Errorf("请先启动解析模拟")
	}
	if found, err := apply(run.analysis); found {
		return err
	}
	return fmt.Errorf("模拟目标已不存在，请重新选择")
}
