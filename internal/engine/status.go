package engine

import (
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/modules"
)

// FlightTracks returns new points for the requested IDs of the current analysis session.
func (e *Engine) FlightTracks(after map[string]int64) map[string][]mocks.FlightPoint {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if run := e.runs[modules.ModuleTypeAnalysis]; run != nil && run.analysis != nil {
		return run.analysis.FlightTracks(after)
	}
	return map[string][]mocks.FlightPoint{}
}

// ModuleStatus 单个模块的连接状态
type ModuleStatus struct {
	Running         bool     `json:"running"`
	StartedAt       string   `json:"startedAt,omitempty"`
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

// GPSStatus describes the station on the active connection, not a flight target.
type GPSStatus struct {
	SourceIP string     `json:"sourceIP"`
	Position config.GPS `json:"position"`
	Altitude float64    `json:"altitude"`
	Host     string     `json:"host"`
	Port     int        `json:"port"`
}

// Status 整体引擎状态
type Status struct {
	Running                      bool                                          `json:"running"`
	FlightSpeed                  int                                           `json:"flightSpeed"`
	Modules                      []ModuleStatus                                `json:"modules"`
	DroneCount                   int                                           `json:"droneCount"`
	DroneGroups                  []DroneGroup                                  `json:"droneGroups,omitempty"`
	GPS                          *GPSStatus                                    `json:"gps,omitempty"`
	FPVRTSPURL                   string                                        `json:"fpvRTSPURL,omitempty"`
	DirectionalDefense           *modules.DirectionalDefenseSnapshot           `json:"directionalDefense,omitempty"`
	DirectionalNarrowbandDefense *modules.DirectionalNarrowbandDefenseSnapshot `json:"directionalNarrowbandDefense,omitempty"`
	PrecisionDF                  *modules.PrecisionDFSnapshot                  `json:"precisionDF,omitempty"`
	DHYP                         *modules.DHYPSnapshot                         `json:"dhyp,omitempty"`
}

// GetStatus always returns every module, including stopped modules. A running
// session can be waiting for a peer, so connected is independent of running.
func (e *Engine) GetStatus() Status {
	e.mu.RLock()
	defer e.mu.RUnlock()
	status := Status{
		Running:     len(e.runs) > 0,
		FlightSpeed: 1,
		Modules:     make([]ModuleStatus, 0, len(moduleOrder)),
	}
	for _, id := range moduleOrder {
		row := ModuleStatus{Name: string(id)}
		if run := e.runs[id]; run != nil {
			if run.analysis != nil {
				status.FlightSpeed = run.flightSpeed
			}
			row.Running = true
			row.StartedAt = run.startedAt.Format(time.RFC3339Nano)
			run.snapshot(&status, &row)
			for _, source := range run.sources {
				drones := source.generator.DroneSnapshots(source.deviceIDs[0])
				status.DroneCount += len(drones)
				if len(drones) > 0 {
					status.DroneGroups = append(status.DroneGroups, DroneGroup{
						Module:    source.module,
						DeviceIDs: append([]int(nil), source.deviceIDs...),
						Drones:    drones,
					})
				}
			}
		}
		status.Modules = append(status.Modules, row)
	}
	return status
}

func connectionCount(count func() int) func(*Status, *ModuleStatus) {
	return func(_ *Status, row *ModuleStatus) {
		row.ConnectionCount = count()
		row.Connected = row.ConnectionCount > 0
	}
}

func detectionStatus(devices []modules.DetectionUDPServerModule) func(*Status, *ModuleStatus) {
	return func(_ *Status, row *ModuleStatus) {
		var lastActivity time.Time
		for _, device := range devices {
			s := device.Snapshot()
			row.ClientAddresses = append(row.ClientAddresses, s.ClientAddresses...)
			if s.LastActivity.After(lastActivity) {
				lastActivity = s.LastActivity
			}
		}
		row.ConnectionCount = len(row.ClientAddresses)
		row.Connected = row.ConnectionCount > 0
		if !lastActivity.IsZero() {
			row.LastActivityAt = lastActivity.Format(time.RFC3339)
		}
	}
}
