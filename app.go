package main

import (
	"context"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/engine"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/scenes"
	"virtual-device-ui/internal/simlog"
)

var appLog = simlog.New("app", "应用")

// App is the Wails service for one editor and its running simulations.
type App struct {
	engine       *engine.Engine
	sceneManager *scenes.Manager
	window       application.Window
	views        desktopViews
	emit         func(name, data string)
	quit         func()

	// Wails dispatches calls concurrently. Serialize editor transactions while
	// leaving window close hooks and status polling independent of file I/O.
	editMu        sync.Mutex
	shuttingDown  bool
	stateMu       sync.RWMutex
	currentCfg    *config.Config
	baselineCfg   *config.Config
	selectedScene string
	dirty         bool
	lang          string
	editorReady   bool
	closeApproved bool
}

func NewApp() *App {
	a := &App{engine: engine.New()}
	a.setConfigBaseline(config.DefaultConfig(), "")
	return a
}

func (a *App) ServiceStartup(_ context.Context, _ application.ServiceOptions) error {
	var err error
	a.sceneManager, err = scenes.NewManager()
	if err != nil {
		appLog.Error("初始化场景管理器失败", "err", err)
	}
	return nil
}

func (a *App) ServiceShutdown() error {
	a.editMu.Lock()
	a.shuttingDown = true
	a.engine.Stop()
	a.editMu.Unlock()
	return nil
}

func (a *App) StartModule(id string, cfg config.Config) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	if a.shuttingDown {
		return context.Canceled
	}
	// Only the selected simulation is validated. Other drafts can be incomplete.
	next := normalizeConfigCopy(&cfg)
	if err := a.engine.StartModule(id, next); err != nil {
		return err
	}
	a.storeDraft(next)
	return nil
}

func (a *App) StopModule(id string) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	return a.engine.StopModule(id)
}

func (a *App) StartEngine(cfg config.Config) error {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	if a.shuttingDown {
		return context.Canceled
	}
	next, err := validateConfigCopy(&cfg)
	if err != nil {
		appLog.Warn("无法启动模拟，场景校验失败", "err", err)
		return err
	}
	if err := a.engine.Start(next); err != nil {
		return err
	}
	a.storeDraft(next)
	return nil
}

func (a *App) StopEngine() {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	a.engine.Stop()
}

func (a *App) GetStatus() engine.Status {
	return a.engine.GetStatus()
}

func (a *App) GetFlightTracks(after map[string]int64) map[string][]mocks.FlightPoint {
	return a.engine.FlightTracks(after)
}

func (a *App) SetDHYPDemo(mode string) error {
	return a.engine.SetDHYPDemo(mode)
}

func (a *App) SetFlightSpeed(multiplier int) error {
	return a.engine.SetFlightSpeed(multiplier)
}

func (a *App) SetDroneHeading(id string, heading float64, manual bool) error {
	return a.engine.SetDroneHeading(id, heading, manual)
}

func (a *App) SetDroneFlight(id string, heading, speed float64, manual bool) error {
	return a.engine.SetDroneFlight(id, heading, &speed, manual)
}

func (a *App) SetDroneSpeed(id string, speed float64) error {
	return a.engine.SetDroneSpeed(id, speed)
}

func (a *App) SetDroneReporting(id, mode string, frequency int) error {
	return a.engine.SetDroneReporting(id, mode, frequency)
}

func (a *App) SetDroneProtocol(id, protocol string) error {
	return a.engine.SetDroneProtocol(id, protocol)
}
