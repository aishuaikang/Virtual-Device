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

// DroneSnapshot copies the latest generated sample, or the initial target before reporting.
type DroneSnapshot struct {
	ID         string      `json:"id"`
	Serial     string      `json:"serial,omitempty"`
	SignalID   string      `json:"signalId,omitempty"`
	Model      string      `json:"model"`
	Protocol   string      `json:"protocol,omitempty"`
	Freq       float64     `json:"freq"`
	RSSI       float64     `json:"rssi"`
	Position   *config.GPS `json:"position,omitempty"`
	Heading    *float64    `json:"heading,omitempty"`
	Speed      *float64    `json:"speed,omitempty"`
	Manual     bool        `json:"manual"`
	SampleAt   string      `json:"sampleAt,omitempty"`
	ReportMode string      `json:"reportMode,omitempty"`
	ReportHz   int         `json:"reportHz,omitempty"`
}

type droneSample struct {
	serial, signalID, model, protocol string
	freq, rssi                        float64
	positioned                        bool
	position                          GPS
	at                                time.Time
}

var droneIDSequence atomic.Uint64

func newDroneID() string {
	return strconv.FormatUint(droneIDSequence.Add(1), 10)
}

func spectrumSignalID(seed uint32) string {
	return strconv.FormatUint(uint64(10000+seed%90000), 10)
}

func detectionDroneSample(drone *DroneInfo, rssi float64) droneSample {
	sample := droneSample{
		model: drone.DetectionModel, freq: drone.Freq, rssi: rssi,
		signalID:   spectrumSignalID(spectrumSeed(drone.Serial, drone.Model)),
		positioned: drone.detectionGPS && drone.Serial != "",
		position:   drone.DroneGPS,
	}
	if sample.positioned {
		sample.serial = drone.Serial
	}
	return sample
}

func analysisDroneSample(packet fmt.Stringer) droneSample {
	var sample droneSample
	switch data := packet.(type) {
	case *RID:
		sample = droneSample{serial: data.Serial, model: data.Model, protocol: "RID", freq: data.Freq, rssi: float64(data.RSSI), positioned: true, position: data.DroneGPS}
	case *Did:
		sample = droneSample{serial: data.Serial, model: data.Model, protocol: "DID", freq: data.Freq, rssi: float64(data.RSSI), positioned: true, position: data.DroneGPS}
	case *EncryptedDID:
		sample = droneSample{signalID: data.EncryptedID, model: data.Model, protocol: "Encrypted DID", freq: data.Freq, rssi: float64(data.RSSI)}
	case *MixedPacketData:
		switch {
		case len(data.EncryptedData) > 0:
			return analysisDroneSample(data.EncryptedData[len(data.EncryptedData)-1])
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

func (m *mockDataGenerator) sampleForDrone(index int, drone *DroneInfo) droneSample {
	if !drone.lastSample.at.IsZero() {
		return drone.lastSample
	}
	rssi := drone.rssiAt(m.deviceGPS)
	if m.detection {
		return detectionDroneSample(drone, rssi)
	}

	sample := droneSample{
		serial: drone.Serial, model: drone.Model, freq: drone.Freq,
		rssi: math.Round(rssi), positioned: true, position: drone.DroneGPS,
	}
	switch {
	case m.droneDidList[index] != "" && m.isEncryptedModel(drone.Model):
		sample.serial, sample.signalID, sample.protocol, sample.positioned = "", drone.EncryptedID, "Encrypted DID", false
	case m.droneDidList[index] != "":
		sample.protocol = "DID"
	case m.droneRidList[index] != "":
		sample.serial, sample.protocol = m.ridSerial(drone), "RID"
	}
	return sample
}

func (m *mockDataGenerator) DroneSnapshots(_ int) []DroneSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	drones := make([]DroneSnapshot, 0, len(m.droneList))
	for index, drone := range m.droneList {
		sample := m.sampleForDrone(index, drone)
		status := DroneSnapshot{
			ID: drone.runtimeID, Serial: sample.serial, SignalID: sample.signalID,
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
	m.mu.Lock()
	defer m.mu.Unlock()

	for index, drone := range m.droneList {
		if drone.runtimeID != id {
			continue
		}
		if manual {
			if !m.sampleForDrone(index, drone).positioned {
				return true, fmt.Errorf("目标无定位数据")
			}
			if math.IsNaN(heading) || heading < 0 || heading > 360 {
				return true, fmt.Errorf("航向必须在 0 到 360 度之间")
			}
			if speed != nil && (math.IsNaN(*speed) || *speed < 0 || *speed > maxManualDroneSpeed) {
				return true, fmt.Errorf("飞行速度必须在 0 到 %.0f m/s 之间", maxManualDroneSpeed)
			}
		}

		// 先按旧指令飞到当前时刻，让新航向和速度只影响之后的位移。
		m.advanceDrone(drone, m.now())
		if manual {
			drone.Direction = utils.NormalizeAngle(heading)
			if speed != nil {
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
		drone.manualHeading = manual
		m.notifyReportingChanged()
		return true, nil
	}
	return false, nil
}
