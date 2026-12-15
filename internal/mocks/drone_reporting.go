package mocks

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	reportByModule = "module"
	reportBySpeed  = "speed"
	reportFixed    = "fixed"
	maxReportHz    = 10
)

func (d *DroneInfo) reportFrequency() int {
	switch d.reportMode {
	case reportBySpeed:
		return max(1, min(maxReportHz, int(math.Ceil(d.Speed/3))))
	case reportFixed:
		return d.reportHz
	default:
		return 0
	}
}

// SetDroneProtocol changes only the active target. Its flight and reporting
// schedule continue, and saved scene presets are left untouched.
func (m *mockDataGenerator) SetDroneProtocol(id, protocol string) (bool, error) {
	protocol = strings.ToUpper(strings.TrimSpace(protocol))
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, drone := range m.droneList {
		if drone.runtimeID != id {
			continue
		}
		if protocol != "DID" && protocol != "RID" {
			return true, fmt.Errorf("上报类型必须为 DID 或 RID")
		}
		if drone.protocol != protocol {
			drone.protocol = protocol
			// The previous sample carries the old format's identity and time.
			// Show the new identity immediately without inventing a report.
			drone.lastSample = droneSample{}
		}
		return true, nil
	}
	return false, nil
}

func (m *mockDataGenerator) SetDroneReporting(id string, mode string, frequency int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, drone := range m.droneList {
		if drone.runtimeID != id {
			continue
		}
		if !m.sampleForDrone(drone).positioned {
			return true, fmt.Errorf("目标无定位数据")
		}
		switch mode {
		case reportByModule, reportBySpeed:
			frequency = 0
		case reportFixed:
			if frequency < 1 || frequency > maxReportHz {
				return true, fmt.Errorf("上报频率必须在 1 到 %d Hz 之间", maxReportHz)
			}
		default:
			return true, fmt.Errorf("无效的上报模式")
		}
		drone.reportMode, drone.reportHz = mode, frequency
		m.notifyReportingChanged()
		return true, nil
	}
	return false, nil
}

// All active sessions must recalculate deadlines when a command changes a rate.
func (m *mockDataGenerator) notifyReportingChanged() {
	close(m.reportingChanged)
	m.reportingChanged = make(chan struct{})
}

type droneReportTime struct {
	id string
	at time.Time
}

// DroneReports keeps separate reporting deadlines for one connected receiver.
// The receiver's normal scan timer continues to serve targets using the module rate.
type DroneReports struct {
	generator *mockDataGenerator
	last      []droneReportTime
	timer     *time.Timer
}

func NewDroneReports(generator MockDataGenerator) *DroneReports {
	m, ok := generator.(*mockDataGenerator)
	if !ok {
		return nil
	}
	return &DroneReports{generator: m, last: make([]droneReportTime, len(m.droneList))}
}

func (r *DroneReports) next(now time.Time) (int, time.Time) {
	index := -1
	var next time.Time
	for i, drone := range r.generator.droneList {
		hz := drone.reportFrequency()
		if hz == 0 {
			continue
		}
		deadline := now
		if last := r.last[i]; last.id == drone.runtimeID {
			deadline = last.at.Add(time.Second / time.Duration(hz))
		}
		if index < 0 || deadline.Before(next) {
			index, next = i, deadline
		}
	}
	return index, next
}

func (r *DroneReports) Wait() (<-chan time.Time, <-chan struct{}) {
	if r == nil {
		return nil, nil
	}
	m := r.generator
	m.mu.RLock()
	_, deadline := r.next(m.now())
	changed := m.reportingChanged
	m.mu.RUnlock()
	if deadline.IsZero() {
		r.Stop()
		return nil, changed
	}
	if r.timer == nil {
		r.timer = time.NewTimer(time.Until(deadline))
	} else {
		r.timer.Reset(time.Until(deadline))
	}
	return r.timer.C, changed
}

func (r *DroneReports) Stop() {
	if r != nil && r.timer != nil {
		r.timer.Stop()
	}
}

func (r *DroneReports) Generate(deviceID int) fmt.Stringer {
	if r == nil {
		return nil
	}
	m := r.generator
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	index, deadline := r.next(now)
	if index < 0 || deadline.After(now) {
		return nil
	}
	drone := m.droneList[index]
	r.last[index] = droneReportTime{id: drone.runtimeID, at: now}
	return m.generateDroneAnalysisData(deviceID, drone, now, false)
}
