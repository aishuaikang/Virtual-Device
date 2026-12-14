package engine

import (
	"context"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/modules"
)

// ModuleStatus 单个模块的连接状态
type ModuleStatus struct {
	Name            string   `json:"name"`
	Connected       bool     `json:"connected"`
	ConnectionCount int      `json:"connectionCount"`
	SentCount       int64    `json:"sentCount"`
	LastActivityAt  string   `json:"lastActivityAt,omitempty"`
	ClientAddresses []string `json:"clientAddresses,omitempty"`
}

type DroneGroup struct {
	Module    string                `json:"module"`
	DeviceIDs []int                 `json:"deviceIds"`
	Drones    []mocks.DroneSnapshot `json:"drones"`
}

// Status 整体引擎状态
type Status struct {
	Running                      bool                                          `json:"running"`
	Modules                      []ModuleStatus                                `json:"modules"`
	DroneCount                   int                                           `json:"droneCount"`
	DroneGroups                  []DroneGroup                                  `json:"droneGroups,omitempty"`
	DirectionalDefense           *modules.DirectionalDefenseSnapshot           `json:"directionalDefense,omitempty"`
	DirectionalNarrowbandDefense *modules.DirectionalNarrowbandDefenseSnapshot `json:"directionalNarrowbandDefense,omitempty"`
	PrecisionDF                  *modules.PrecisionDFSnapshot                  `json:"precisionDF,omitempty"`
}

type droneSource struct {
	module    string
	deviceIDs []int
	generator mocks.DroneGenerator
}

// Engine 统一管理所有模拟模块的生命周期
type Engine struct {
	mu      sync.Mutex
	running bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	analysis                     modules.AnalysisModule
	fpv                          modules.FPVModule
	detections                   []modules.DetectionUDPServerModule
	omnidirectionalDefense       modules.OmnidirectionalDefenseModule
	directionalDefense           modules.DirectionalDefenseModule
	directionalNarrowbandDefense *modules.DirectionalNarrowbandDefenseModule
	precisionDF                  *modules.PrecisionDFModule

	droneSources   []droneSource
	jointDirection *mocks.JointDirectionState
}

func New() *Engine {
	return &Engine{}
}

// Start 使用给定配置启动所有模块
func (e *Engine) Start(cfg *config.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.running {
		return nil
	}

	config.NormalizeConfig(cfg)
	config.SetGlobalConfig(cfg)
	e.droneSources = nil
	e.analysis = nil
	e.fpv = nil
	e.detections = nil
	e.omnidirectionalDefense = nil
	e.directionalDefense = nil
	e.directionalNarrowbandDefense = nil
	e.precisionDF = nil
	e.jointDirection = nil
	if cfg.JointDirection.Enabled {
		e.jointDirection = mocks.NewJointDirectionState(cfg.JointDirection)
	}

	if cfg.Analysis.Enabled {
		deviceIDs, err := cfg.Analysis.DeviceIDs()
		if err != nil {
			return err
		}
		log.Printf("[Engine] 创建解析模块，设备ID=%v", deviceIDs)
		generator := mocks.NewMockDataGenerator(cfg.Analysis.DroneCount)
		e.droneSources = append(e.droneSources, droneSource{module: "analysis", deviceIDs: deviceIDs, generator: generator})
		e.analysis = modules.NewAnalysisModule(deviceIDs, generator)
	} else {
		log.Printf("[Engine] 解析模块未启用")
	}
	startedAt := time.Now()
	for i := range cfg.Detections {
		detectionCfg := cfg.Detections[i]
		if !detectionCfg.Enabled {
			log.Printf("[Engine] 侦测模块[%d]未启用", i)
			continue
		}
		log.Printf("[Engine] 创建侦测模块[%d]，设备ID=%d host=%s port=%d", i, detectionCfg.DeviceID, detectionCfg.Host, detectionCfg.Port)
		generator := mocks.NewDetectionDataGenerator(detectionCfg.DroneCount)
		module := "detection"
		if cfg.JointDirection.Enabled {
			generator = mocks.NewJointDirectionGenerator(generator, e.jointDirection, i, startedAt)
			module = "joint_direction"
		}
		e.droneSources = append(e.droneSources, droneSource{module: module, deviceIDs: []int{detectionCfg.DeviceID}, generator: generator})
		e.detections = append(e.detections, modules.NewDetectionUDPModule(detectionCfg, generator))
	}
	if cfg.FPV.Enabled {
		log.Printf("[Engine] 创建FPV模块，设备ID=%d", cfg.FPV.DeviceID)
		var fpvMock mocks.MockDataGenerator
		if len(e.droneSources) > 0 {
			fpvMock = e.droneSources[0].generator
		} else {
			fpvMock = mocks.NewMockDataGenerator(0)
		}
		e.fpv = modules.NewFPVModule(cfg.FPV.DeviceID, fpvMock)
	}
	if cfg.OmnidirectionalDefense.Enabled {
		log.Printf("[Engine] 创建全向防御模块，设备ID=%d", cfg.OmnidirectionalDefense.DeviceID)
		e.omnidirectionalDefense = modules.NewOmnidirectionalDefenseModule(cfg.OmnidirectionalDefense.DeviceID)
	}
	if cfg.DirectionalDefense.Enabled {
		listenAddress := net.JoinHostPort(cfg.DirectionalDefense.Host, fmt.Sprintf("%d", cfg.DirectionalDefense.Port))
		log.Printf("[Engine] 创建定向防御模拟器，监听地址=%s", listenAddress)
		directionalDefense, err := modules.NewDirectionalDefenseModule(
			listenAddress,
			time.Duration(cfg.DirectionalDefense.ResponseDelayMS)*time.Millisecond,
		)
		if err != nil {
			return fmt.Errorf("启动定向防御模拟器: %w", err)
		}
		e.directionalDefense = directionalDefense
	}
	if cfg.PrecisionDF.Enabled {
		precisionDF, err := modules.NewPrecisionDFModule(cfg.PrecisionDF, cfg.CenterPoint)
		if err != nil {
			if e.directionalDefense != nil {
				e.directionalDefense.Stop()
				e.directionalDefense = nil
			}
			return fmt.Errorf("启动精准测向模拟器: %w", err)
		}
		e.precisionDF = precisionDF
	}
	if cfg.DirectionalNarrowbandDefense.Enabled {
		directionalNarrowbandDefense, err := modules.NewDirectionalNarrowbandDefenseModule(cfg.DirectionalNarrowbandDefense)
		if err != nil {
			if e.directionalDefense != nil {
				e.directionalDefense.Stop()
				e.directionalDefense = nil
			}
			if e.precisionDF != nil {
				e.precisionDF.Stop()
				e.precisionDF = nil
			}
			return fmt.Errorf("启动定向窄带防御模拟器: %w", err)
		}
		e.directionalNarrowbandDefense = directionalNarrowbandDefense
	}

	ctx, cancel := context.WithCancel(context.Background())
	e.ctx = ctx
	e.cancel = cancel
	e.running = true

	if e.analysis != nil {
		e.wg.Add(1)
		go func() { defer e.wg.Done(); e.analysis.Start() }()
	}
	if e.fpv != nil {
		e.wg.Add(1)
		go func() { defer e.wg.Done(); e.fpv.Start() }()
	}
	for i, detection := range e.detections {
		e.wg.Add(1)
		go func(index int, module modules.DetectionUDPServerModule) {
			defer e.wg.Done()
			if err := module.Start(); err != nil {
				log.Printf("[侦测模块%d] 启动失败: %v", index, err)
			}
		}(i, detection)
	}
	if e.omnidirectionalDefense != nil {
		e.wg.Add(1)
		go func() { defer e.wg.Done(); e.omnidirectionalDefense.Start() }()
	}
	if e.directionalDefense != nil {
		e.wg.Add(1)
		go func() { defer e.wg.Done(); e.directionalDefense.Start() }()
	}
	if e.precisionDF != nil {
		e.wg.Add(1)
		go func() { defer e.wg.Done(); e.precisionDF.Start() }()
	}
	if e.directionalNarrowbandDefense != nil {
		e.wg.Add(1)
		go func() { defer e.wg.Done(); e.directionalNarrowbandDefense.Start() }()
	}

	if cfg.RandomDroneRefreshInterval > 0 {
		sources := e.droneSources
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			ticker := time.NewTicker(time.Duration(cfg.RandomDroneRefreshInterval) * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					for _, source := range sources {
						source.generator.RefreshRandomDrones()
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	log.Printf("[Engine] 所有模块已启动")
	return nil
}

// UpdateJointDirection updates scan samples while preserving sockets, hops and sequences.
func (e *Engine) UpdateJointDirection(settings config.JointDirectionConfig) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running {
		return nil
	}
	if err := e.validateJointDirectionUpdate(settings); err != nil {
		return err
	}
	if e.jointDirection != nil {
		e.jointDirection.Update(settings)
	}
	return nil
}

func (e *Engine) validateJointDirectionUpdate(settings config.JointDirectionConfig) error {
	if e.jointDirection == nil {
		if settings.Enabled {
			return fmt.Errorf("请先停止模拟器再开启联合测向测试")
		}
		return nil
	}
	return config.ValidateJointDirectionUpdate(*e.jointDirection.Snapshot(), settings)
}

// UpdateRuntimeConfig validates all runtime edits before applying any of them.
func (e *Engine) UpdateRuntimeConfig(cfg config.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running {
		return nil
	}
	if err := e.validateJointDirectionUpdate(cfg.JointDirection); err != nil {
		return err
	}
	if e.omnidirectionalDefense == nil {
		if cfg.OmnidirectionalDefense.Enabled {
			return fmt.Errorf("请先停止模拟器再开启全向防御模块")
		}
	} else if err := e.omnidirectionalDefense.UpdateSimulation(cfg.OmnidirectionalDefense); err != nil {
		return err
	}
	if e.jointDirection != nil {
		e.jointDirection.Update(cfg.JointDirection)
	}
	return nil
}

// Stop 停止所有模块
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.running {
		return
	}

	e.cancel()
	if e.analysis != nil {
		e.analysis.Stop()
	}
	if e.fpv != nil {
		e.fpv.Stop()
	}
	for _, detection := range e.detections {
		detection.Stop()
	}
	if e.omnidirectionalDefense != nil {
		e.omnidirectionalDefense.Stop()
	}
	if e.directionalDefense != nil {
		e.directionalDefense.Stop()
	}
	if e.precisionDF != nil {
		e.precisionDF.Stop()
	}
	if e.directionalNarrowbandDefense != nil {
		e.directionalNarrowbandDefense.Stop()
	}
	e.running = false

	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		log.Printf("[Engine] 等待模块停止超时")
	}
	log.Printf("[Engine] 所有模块已停止")
}

// SetDroneHeading changes one live simulated target, returning it to automatic flight when manual is false.
func (e *Engine) SetDroneHeading(id string, heading float64, manual bool) error {
	return e.SetDroneFlight(id, heading, nil, manual)
}

// SetDroneFlight controls the heading and optional fixed speed of one live simulated target.
func (e *Engine) SetDroneFlight(id string, heading float64, speed *float64, manual bool) error {
	return e.controlDrone(func(generator mocks.DroneGenerator) (bool, error) {
		return generator.SetDroneFlight(id, heading, speed, manual)
	})
}

func (e *Engine) SetDroneReporting(id string, mode string, frequency int) error {
	return e.controlDrone(func(generator mocks.DroneGenerator) (bool, error) {
		return generator.SetDroneReporting(id, mode, frequency)
	})
}

func (e *Engine) controlDrone(apply func(mocks.DroneGenerator) (bool, error)) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running {
		return fmt.Errorf("请先启动模拟器")
	}
	for _, source := range e.droneSources {
		if found, err := apply(source.generator); found {
			return err
		}
	}
	return fmt.Errorf("模拟目标已不存在，请重新选择")
}

// IsRunning 返回引擎是否运行中
func (e *Engine) IsRunning() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// GetStatus 返回引擎及各模块的实时状态
func (e *Engine) GetStatus() Status {
	e.mu.Lock()
	running := e.running
	analysis := e.analysis
	fpv := e.fpv
	detections := append([]modules.DetectionUDPServerModule(nil), e.detections...)
	omnidirectionalDefense := e.omnidirectionalDefense
	directionalDefense := e.directionalDefense
	directionalNarrowbandDefense := e.directionalNarrowbandDefense
	precisionDF := e.precisionDF
	droneSources := e.droneSources
	e.mu.Unlock()

	if !running {
		return Status{
			Running: false,
			Modules: []ModuleStatus{
				{Name: "analysis"},
				{Name: "detection"},
				{Name: "fpv"},
				{Name: string(modules.ModuleTypeOmnidirectionalDefense)},
				{Name: string(modules.ModuleTypeDirectionalDefense)},
				{Name: string(modules.ModuleTypeDirectionalNarrowbandDefense)},
				{Name: "precision_df"},
			},
		}
	}

	droneCount := 0
	groups := make([]DroneGroup, 0, len(droneSources))
	for _, source := range droneSources {
		droneCount += source.generator.TotalDroneCount()
		drones := source.generator.DroneSnapshots(source.deviceIDs[0])
		if len(drones) > 0 {
			groups = append(groups, DroneGroup{Module: source.module, DeviceIDs: append([]int(nil), source.deviceIDs...), Drones: drones})
		}
	}

	analysisCount := 0
	if analysis != nil {
		analysisCount = analysis.ConnectedCount()
	}
	fpvCount := 0
	if fpv != nil {
		fpvCount = fpv.ConnectedCount()
	}
	detectionCount := 0
	detectionLastActivity := ""
	var detectionLastActivityAt time.Time
	var detectionClients []string
	for _, detection := range detections {
		snapshot := detection.Snapshot()
		detectionClients = append(detectionClients, snapshot.ClientAddresses...)
		if !snapshot.LastActivity.IsZero() && snapshot.LastActivity.After(detectionLastActivityAt) {
			detectionLastActivityAt = snapshot.LastActivity
		}
	}
	detectionCount = len(detectionClients)
	if !detectionLastActivityAt.IsZero() {
		detectionLastActivity = detectionLastActivityAt.Format(time.RFC3339)
	}
	omnidirectionalDefenseCount := 0
	if omnidirectionalDefense != nil {
		omnidirectionalDefenseCount = omnidirectionalDefense.ConnectedCount()
	}
	var directionalDefenseSnapshot *modules.DirectionalDefenseSnapshot
	directionalDefenseStatus := ModuleStatus{Name: string(modules.ModuleTypeDirectionalDefense)}
	if directionalDefense != nil {
		snapshot := directionalDefense.Snapshot()
		directionalDefenseSnapshot = &snapshot
		directionalDefenseStatus.Connected = snapshot.ActiveConnections > 0
		directionalDefenseStatus.ConnectionCount = snapshot.ActiveConnections
		directionalDefenseStatus.SentCount = int64(snapshot.SentFrames)
		directionalDefenseStatus.LastActivityAt = snapshot.LastActivityAt
		directionalDefenseStatus.ClientAddresses = append([]string(nil), snapshot.ClientAddresses...)
	}
	var directionalNarrowbandDefenseSnapshot *modules.DirectionalNarrowbandDefenseSnapshot
	directionalNarrowbandDefenseStatus := ModuleStatus{Name: string(modules.ModuleTypeDirectionalNarrowbandDefense)}
	if directionalNarrowbandDefense != nil {
		snapshot := directionalNarrowbandDefense.Snapshot()
		directionalNarrowbandDefenseSnapshot = &snapshot
		directionalNarrowbandDefenseStatus.Connected = snapshot.Connected
		directionalNarrowbandDefenseStatus.ConnectionCount = snapshot.ActiveConnections
		directionalNarrowbandDefenseStatus.SentCount = int64(snapshot.SentFrames)
		directionalNarrowbandDefenseStatus.LastActivityAt = snapshot.LastActivityAt
		directionalNarrowbandDefenseStatus.ClientAddresses = snapshot.ClientAddresses
	}
	var precisionDFSnapshot *modules.PrecisionDFSnapshot
	precisionDFStatus := ModuleStatus{Name: "precision_df"}
	if precisionDF != nil {
		snapshot := precisionDF.Snapshot()
		precisionDFSnapshot = &snapshot
		precisionDFStatus.Connected = snapshot.CommandConnected && snapshot.DataConnected
		if snapshot.CommandConnected {
			precisionDFStatus.ConnectionCount = 1
		}
		precisionDFStatus.SentCount = int64(snapshot.SentFrames)
		precisionDFStatus.LastActivityAt = snapshot.LastActivityAt
		precisionDFStatus.ClientAddresses = snapshot.ClientAddresses
	}

	return Status{
		Running:                      true,
		DroneCount:                   droneCount,
		DroneGroups:                  groups,
		DirectionalDefense:           directionalDefenseSnapshot,
		DirectionalNarrowbandDefense: directionalNarrowbandDefenseSnapshot,
		PrecisionDF:                  precisionDFSnapshot,
		Modules: []ModuleStatus{
			{Name: "analysis", Connected: analysisCount > 0, ConnectionCount: analysisCount},
			{Name: "detection", Connected: detectionCount > 0, ConnectionCount: detectionCount, LastActivityAt: detectionLastActivity, ClientAddresses: detectionClients},
			{Name: "fpv", Connected: fpvCount > 0, ConnectionCount: fpvCount},
			{Name: string(modules.ModuleTypeOmnidirectionalDefense), Connected: omnidirectionalDefenseCount > 0, ConnectionCount: omnidirectionalDefenseCount},
			directionalDefenseStatus,
			directionalNarrowbandDefenseStatus,
			precisionDFStatus,
		},
	}
}
