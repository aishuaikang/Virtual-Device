package engine

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/fpvvideo"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/modules"
)

type droneSource struct {
	module    string
	deviceIDs []int
	generator mocks.DroneGenerator
}

type worker struct {
	start func()
	stop  func()
}

type session struct {
	id           modules.ModuleType
	startedAt    time.Time
	workers      []worker
	wg           sync.WaitGroup
	sources      []droneSource
	analysis     mocks.AnalysisGenerator
	flightSpeed  int
	flightTicker *time.Ticker
	joint        *mocks.JointDirectionState
	omni         modules.OmnidirectionalDefenseModule
	dhyp         *modules.DHYPModule
	video        *fpvvideo.Server
	snapshot     func(*Status, *ModuleStatus)
}

func (run *session) add(start, stop func()) {
	run.workers = append(run.workers, worker{start, stop})
}

func (run *session) start() {
	run.startedAt = time.Now()
	if run.analysis != nil {
		run.analysis.SampleFlights()
		run.flightTicker = run.every(time.Second, run.analysis.SampleFlights)
	}
	for _, w := range run.workers {
		run.wg.Go(w.start)
	}
}

// Safe after partial preparation, even when no goroutine has been launched.
func (run *session) stop() {
	for _, w := range run.workers {
		w.stop()
	}
	run.wg.Wait()
}

func (run *session) every(interval time.Duration, tick func()) *time.Ticker {
	ctx, cancel := context.WithCancel(context.Background())
	ticker := time.NewTicker(interval)
	run.add(func() {
		for {
			select {
			case <-ticker.C:
				tick()
			case <-ctx.Done():
				return
			}
		}
	}, func() {
		ticker.Stop()
		cancel()
	})
	return ticker
}

// Bind listeners before publishing a running state. Each session owns a private
// snapshot of the scene, including its targets and refresh interval.
func prepare(id modules.ModuleType, cfg *config.Config) (*session, error) {
	run := &session{id: id}
	switch id {
	case modules.ModuleTypeDetection:
		if err := run.prepareDetection(cfg); err != nil {
			run.stop()
			return nil, err
		}
	case modules.ModuleTypeAnalysis:
		ids, err := cfg.Analysis.DeviceIDs()
		if err != nil {
			return nil, err
		}
		generator := mocks.NewMockDataGenerator(cfg, cfg.Analysis.DroneCount)
		run.analysis, run.flightSpeed = generator, 1
		m := modules.NewAnalysisModule(cfg, ids, generator)
		if err := m.Prepare(); err != nil {
			m.Stop()
			return nil, err
		}
		run.sources = []droneSource{{string(id), ids, generator}}
		run.add(m.Start, m.Stop)
		run.snapshot = connectionCount(m.ConnectedCount)
	case modules.ModuleTypeGPS:
		settings := cfg.GPS
		if err := checkGPSSource(settings.SourceIP); err != nil {
			return nil, err
		}
		m := modules.NewGPSModule(settings.Host, settings.Port, settings.SourceIP, *settings.Position, settings.Altitude)
		run.add(m.Start, m.Stop)
		run.snapshot = func(status *Status, row *ModuleStatus) {
			s := m.Snapshot()
			status.GPS = &GPSStatus{
				SourceIP: s.SourceIP, Position: *settings.Position, Altitude: settings.Altitude,
				Host: settings.Host, Port: settings.Port,
			}
			row.Connected = s.Connected
			if s.Connected {
				row.ConnectionCount = 1
			}
			row.SentCount = int64(s.Sent)
			if s.LastSentAt > 0 {
				row.LastActivityAt = time.UnixMilli(s.LastSentAt).Format(time.RFC3339Nano)
			}
		}
	case modules.ModuleTypeFPV:
		if cfg.FPV.RTSPEnabled {
			video, err := fpvvideo.Listen(cfg.FPV.RTSPHost, cfg.FPV.RTSPPort, cfg.FPV.VideoFile, cfg.FPV.VideoPreset)
			if err != nil {
				return nil, err
			}
			run.video = video
			run.add(video.Run, video.Stop)
		}
		m := modules.NewFPVModule(cfg, cfg.FPV.DeviceID, mocks.NewFPVDataGenerator(cfg))
		run.add(m.Start, m.Stop)
		run.snapshot = func(status *Status, row *ModuleStatus) {
			// RTSP viewers are independent of the existing TCP platform connections.
			row.ConnectionCount = m.ConnectedCount()
			row.Connected = row.ConnectionCount > 0
			if run.video != nil {
				status.FPVRTSPURL = run.video.URL()
			}
		}
	case modules.ModuleTypeOmnidirectionalDefense:
		m := modules.NewOmnidirectionalDefenseModule(cfg, cfg.OmnidirectionalDefense.DeviceID)
		run.omni = m
		run.add(m.Start, m.Stop)
		run.snapshot = connectionCount(m.ConnectedCount)
	case modules.ModuleTypeDirectionalDefense:
		settings := cfg.DirectionalDefense
		addr := net.JoinHostPort(settings.Host, strconv.Itoa(settings.Port))
		m, err := modules.NewDirectionalDefenseModule(addr, time.Duration(settings.ResponseDelayMS)*time.Millisecond)
		if err != nil {
			return nil, err
		}
		run.add(m.Start, m.Stop)
		run.snapshot = func(status *Status, row *ModuleStatus) {
			s := m.Snapshot()
			status.DirectionalDefense = &s
			row.ConnectionCount = s.ActiveConnections
			row.Connected = s.ActiveConnections > 0
			row.SentCount = int64(s.SentFrames)
			row.LastActivityAt = s.LastActivityAt
			row.ClientAddresses = s.ClientAddresses
		}
	case modules.ModuleTypePrecisionDF:
		m, err := modules.NewPrecisionDFModule(cfg.PrecisionDF, cfg.CenterPoint, cfg.GPS.Altitude)
		if err != nil {
			return nil, err
		}
		run.add(m.Start, m.Stop)
		run.snapshot = func(status *Status, row *ModuleStatus) {
			s := m.Snapshot()
			status.PrecisionDF = &s
			row.Connected = s.CommandConnected && s.DataConnected
			if s.CommandConnected {
				row.ConnectionCount = 1
			}
			row.SentCount = int64(s.SentFrames)
			row.LastActivityAt = s.LastActivityAt
			row.ClientAddresses = s.ClientAddresses
		}
	case modules.ModuleTypeDirectionalNarrowbandDefense:
		m, err := modules.NewDirectionalNarrowbandDefenseModule(cfg.DirectionalNarrowbandDefense)
		if err != nil {
			return nil, err
		}
		run.add(m.Start, m.Stop)
		run.snapshot = func(status *Status, row *ModuleStatus) {
			s := m.Snapshot()
			status.DirectionalNarrowbandDefense = &s
			row.ConnectionCount = s.ActiveConnections
			row.Connected = s.Connected
			row.SentCount = int64(s.SentFrames)
			row.LastActivityAt = s.LastActivityAt
			row.ClientAddresses = s.ClientAddresses
		}
	case modules.ModuleTypeDHYP:
		m, err := modules.NewDHYPModule(cfg.DHYP)
		if err != nil {
			return nil, err
		}
		run.dhyp = m
		run.add(m.Start, m.Stop)
		run.snapshot = func(status *Status, row *ModuleStatus) {
			s := m.Snapshot()
			status.DHYP = &s
			row.Connected = s.Connected
			if s.Connected {
				row.ConnectionCount = 1
			}
			row.SentCount = int64(s.SentFrames)
			row.LastActivityAt = s.LastActivityAt
		}
	default:
		return nil, fmt.Errorf("未知模块 %q", id)
	}
	if seconds := cfg.RandomDroneRefreshInterval; seconds > 0 && len(run.sources) > 0 {
		run.every(time.Duration(seconds)*time.Second, func() {
			for _, source := range run.sources {
				source.generator.RefreshRandomDrones()
			}
		})
	}
	return run, nil
}

func (run *session) prepareDetection(cfg *config.Config) error {
	var devices []modules.DetectionUDPServerModule
	startedAt := time.Now()
	if cfg.JointDirection.Enabled {
		run.joint = mocks.NewJointDirectionState(cfg.JointDirection)
	}
	for i, device := range cfg.Detections {
		if !device.Enabled {
			continue
		}
		generator := mocks.NewDetectionDataGenerator(cfg, device.DroneCount)
		group := string(run.id)
		if run.joint != nil {
			generator = mocks.NewJointDirectionGenerator(generator, run.joint, i, startedAt)
			group = "joint_direction"
		}
		m := modules.NewDetectionUDPModule(cfg, device, generator)
		if err := m.Prepare(); err != nil {
			m.Stop()
			return fmt.Errorf("设备 %d: %w", device.DeviceID, err)
		}
		run.sources = append(run.sources, droneSource{group, []int{device.DeviceID}, generator})
		devices = append(devices, m)
		run.add(func() {
			if err := m.Start(); err != nil {
				run.id.Logger(device.DeviceID).Error("启动监听失败", "err", err)
			}
		}, m.Stop)
	}
	run.snapshot = detectionStatus(devices)
	return nil
}
