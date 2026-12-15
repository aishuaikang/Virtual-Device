package mocks

import (
	"fmt"
	"math"
	"strconv"
	"sync/atomic"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"
)

const maxManualDroneSpeed = 30.0 // m/s

// DroneGenerator exposes the live targets of a simulated reporting device.
type DroneGenerator interface {
	MockDataGenerator
	DroneSnapshots(deviceID int) []DroneSnapshot
	SetDroneFlight(id string, heading float64, speed *float64, manual bool) (found bool, err error)
	SetDroneReporting(id string, mode string, frequency int) (found bool, err error)
}

// AnalysisGenerator 仅为解析会话提供飞行轨迹和上报类型切换。
type AnalysisGenerator interface {
	DroneGenerator
	FlightSource
	SetDroneProtocol(id, protocol string) (found bool, err error)
	SetDroneSpeed(id string, speed float64) (found bool, err error)
}

// DroneSnapshot copies the latest generated sample, or the initial target before reporting.
type DroneSnapshot struct {
	ID           string      `json:"id"`
	Serial       string      `json:"serial,omitempty"`
	SignalID     string      `json:"signalId,omitempty"`
	Model        string      `json:"model"`
	Protocol     string      `json:"protocol,omitempty"`
	Freq         float64     `json:"freq"`
	RSSI         float64     `json:"rssi"`
	BandwidthMHz int         `json:"bandwidthMHz,omitempty"`
	Position     *config.GPS `json:"position,omitempty"`
	Heading      *float64    `json:"heading,omitempty"`
	Speed        *float64    `json:"speed,omitempty"`
	ResumeSpeed  float64     `json:"resumeSpeed,omitempty"`
	Manual       bool        `json:"manual,omitempty"`
	SampleAt     string      `json:"sampleAt,omitempty"`
	ReportMode   string      `json:"reportMode,omitempty"`
	ReportHz     int         `json:"reportHz,omitempty"`
}

type droneSample struct {
	serial, model, protocol string
	freq, rssi              float64
	positioned              bool
	position                GPS
	at                      time.Time
}

var droneIDSequence atomic.Uint64

func newDroneID() string {
	return strconv.FormatUint(droneIDSequence.Add(1), 10)
}

func analysisDroneSample(packet fmt.Stringer) droneSample {
	var sample droneSample
	switch data := packet.(type) {
	case *RID:
		sample = droneSample{serial: data.Serial, model: data.Model, protocol: "RID", freq: data.Freq, rssi: float64(data.RSSI), positioned: true, position: data.DroneGPS}
	case *Did:
		sample = droneSample{serial: data.Serial, model: data.Model, protocol: "DID", freq: data.Freq, rssi: float64(data.RSSI), positioned: true, position: data.DroneGPS}
	case *MixedPacketData:
		switch {
		case len(data.DIDData) > 0:
			return analysisDroneSample(data.DIDData[len(data.DIDData)-1])
		case len(data.RIDData) > 0:
			return analysisDroneSample(data.RIDData[len(data.RIDData)-1])
		}
	default:
		return sample
	}
	return sample
}

func (m *mockDataGenerator) sampleForDrone(drone *DroneInfo) droneSample {
	if !drone.lastSample.at.IsZero() {
		return drone.lastSample
	}
	rssi := drone.rssiAt(m.deviceGPS)

	sample := droneSample{
		serial: drone.Serial, model: drone.Model, protocol: drone.protocol, freq: drone.Freq,
		rssi: math.Round(rssi), positioned: true, position: drone.DroneGPS,
	}
	if drone.protocol == "RID" {
		sample.serial = m.ridSerial(drone)
	}
	return sample
}

func (m *mockDataGenerator) DroneSnapshots(_ int) []DroneSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	drones := make([]DroneSnapshot, 0, len(m.droneList))
	for _, drone := range m.droneList {
		sample := m.sampleForDrone(drone)
		status := DroneSnapshot{
			ID: drone.runtimeID, Serial: sample.serial,
			Model: sample.model, Protocol: sample.protocol, Freq: sample.freq, RSSI: sample.rssi,
			Manual: drone.manualHeading,
		}
		if sample.positioned {
			status.ReportMode = drone.reportMode
			if status.ReportMode == "" {
				status.ReportMode = reportByModule
			}
			status.ReportHz = drone.reportFrequency()
			status.Position = &config.GPS{Lat: sample.position.Lat, Lng: sample.position.Lng}
			if drone.LastGPS != nil || drone.manualHeading {
				heading := utils.NormalizeAngle(drone.Direction)
				speed := drone.Speed
				status.Heading = &heading
				status.Speed = &speed
				if drone.manualHeading && speed == 0 {
					status.ResumeSpeed = drone.resumeSpeed
				}
			}
		}
		if !sample.at.IsZero() {
			status.SampleAt = sample.at.Format(time.RFC3339Nano)
		}
		drones = append(drones, status)
	}
	return drones
}

func (m *mockDataGenerator) SetDroneFlight(id string, heading float64, speed *float64, manual bool) (bool, error) {
	return m.setDroneFlight(id, &heading, speed, manual)
}

// SetDroneSpeed keeps the heading at command time, including when the
// automatic route has turned since the last status update.
func (m *mockDataGenerator) SetDroneSpeed(id string, speed float64) (bool, error) {
	return m.setDroneFlight(id, nil, &speed, true)
}

func (m *mockDataGenerator) setDroneFlight(id string, heading, speed *float64, manual bool) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, drone := range m.droneList {
		if drone.runtimeID != id {
			continue
		}
		if manual {
			if !m.sampleForDrone(drone).positioned {
				return true, fmt.Errorf("目标无定位数据")
			}
			if heading != nil && (math.IsNaN(*heading) || *heading < 0 || *heading > 360) {
				return true, fmt.Errorf("航向必须在 0 到 360 度之间")
			}
			if speed != nil && (math.IsNaN(*speed) || *speed < 0 || *speed > maxManualDroneSpeed) {
				return true, fmt.Errorf("飞行速度必须在 0 到 %.0f m/s 之间", maxManualDroneSpeed)
			}
		}

		// 先按旧指令飞到当前时刻，让新航向和速度只影响之后的位移。
		m.advanceDrone(drone, m.now())
		if manual {
			if heading != nil {
				drone.Direction = utils.NormalizeAngle(*heading)
			}
			if speed != nil {
				if *speed == 0 && drone.Speed > 0 {
					drone.resumeSpeed = drone.Speed
				}
				drone.Speed = *speed
				drone.manualSpeed = true
				if drone.reportMode == "" {
					drone.reportMode = reportBySpeed
				}
			}
		} else if drone.manualSpeed {
			drone.Speed = utils.Clamp(drone.Speed, 1, 10)
			drone.manualSpeed = false
		}
		drone.changeFlightMode(manual)
		m.notifyReportingChanged()
		return true, nil
	}
	return false, nil
}
