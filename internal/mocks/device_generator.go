package mocks

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"sync"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"

	"github.com/brianvoe/gofakeit/v7"
)

// deviceGenerator 持有模拟设备自身的状态。FPV 只需要设备，不创建任何信号或飞行目标。
type deviceGenerator struct {
	mu                  sync.RWMutex
	faker               *gofakeit.Faker
	deviceGPS           GPS
	spectrumScanOffsets map[string]int
}

func newDeviceGenerator(cfg *config.Config) *deviceGenerator {
	return &deviceGenerator{faker: gofakeit.New(uint64(rand.Int63())), deviceGPS: GPS(cfg.CenterPoint)}
}

func NewFPVDataGenerator(cfg *config.Config) MockDataGenerator {
	return newDeviceGenerator(cfg)
}

// 模块共用 MockDataGenerator 接口。未启用对应功能时不产生跨模块报文或目标。
func (*deviceGenerator) GenerateAnalysisData(int) fmt.Stringer                           { return nil }
func (*deviceGenerator) GenerateDetectionData(int, *utils.DetectionCommand) fmt.Stringer { return nil }
func (*deviceGenerator) TotalDroneCount() int                                            { return 0 }
func (*deviceGenerator) RefreshRandomDrones()                                            {}

func (m *deviceGenerator) signalReadings(preset config.PredefinedDrone) (float64, int) {
	if preset.Freq == 0 {
		preset.Freq = m.generateFreq()
	}
	if preset.RSSI == 0 {
		preset.RSSI = m.generateRSSI()
	}
	return preset.Freq, preset.RSSI
}

// generateRSSI 生成随机的RSSI值
func (m *deviceGenerator) generateRSSI() int {
	// RSSI取值范围-60dBm至-90dBm
	return m.faker.IntRange(-90, -60)
}

// generateFreq 生成随机的频率值（真实频段）
func (m *deviceGenerator) generateFreq() float64 {
	// 真实无人机频段：2.4GHz (2400-2500) 和 5GHz (5150-5900)
	if m.faker.IntRange(0, 10) < 4 { // 40% 概率2.4GHz
		return m.faker.Float64Range(2400.0, 2500.0)
	}
	// 60% 概率5GHz
	return m.faker.Float64Range(5150.0, 5900.0)
}

func (m *deviceGenerator) GenerateSpectrumFrame(command *utils.DetectionCommand) []byte {
	const fftSize = 64

	frame := make([]byte, 4+fftSize*2)
	startFreqKHz := m.nextSpectrumFrameStartKHz(command)

	binary.BigEndian.PutUint32(frame[:4], uint32(startFreqKHz))

	for i := 0; i < fftSize; i++ {
		power := m.realisticSpectrumPower(startFreqKHz, i, fftSize)

		raw := (power + 180) * 100
		if raw < 0 {
			raw = 0
		}
		binary.BigEndian.PutUint16(frame[4+i*2:6+i*2], uint16(raw))
	}

	return frame
}

func (m *deviceGenerator) nextSpectrumFrameStartKHz(command *utils.DetectionCommand) int {
	const (
		defaultBandStartMHz = 3600
		defaultBandStopMHz  = 5800
		frameStepMHz        = 30
		headerOffsetKHz     = 2320
	)

	bandStart := defaultBandStartMHz
	bandStop := defaultBandStopMHz
	key := "default"
	if command != nil {
		if command.BandStart > 0 {
			bandStart = command.BandStart
		}
		if command.BandStop > bandStart {
			bandStop = command.BandStop
		}
		key = command.TaskKey()
	}

	maxStart := bandStop - frameStepMHz
	if maxStart < bandStart {
		maxStart = bandStart
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.spectrumScanOffsets == nil {
		m.spectrumScanOffsets = make(map[string]int)
	}

	offset := m.spectrumScanOffsets[key]
	start := bandStart + offset*frameStepMHz
	if start > maxStart {
		offset = 0
		start = bandStart
	}
	m.spectrumScanOffsets[key] = offset + 1

	return start*1000 + headerOffsetKHz
}

func (m *deviceGenerator) realisticSpectrumPower(startFreqKHz int, pointIndex int, fftSize int) int {
	const (
		lowBandHighNoiseMaxKHz = 350000
		highBandHotStartKHz    = 5200000
		highBandHotStopKHz     = 5900000
	)

	freqKHz := startFreqKHz + int(math.Round(float64(pointIndex)*240))
	base := -94 + m.faker.IntRange(-2, 2)
	slopeBoost := 0
	if pointIndex < 6 {
		slopeBoost = 3 - pointIndex/2
	}

	switch {
	case freqKHz >= highBandHotStartKHz && freqKHz <= highBandHotStopKHz:
		base = -78 + m.faker.IntRange(-4, 4)
	case freqKHz <= lowBandHighNoiseMaxKHz:
		base = -95 + m.faker.IntRange(-3, 3)
	}

	peak := 0
	center := fftSize / 2
	if freqKHz >= highBandHotStartKHz && freqKHz <= highBandHotStopKHz {
		peak = max(0, 24-int(math.Abs(float64(pointIndex-center))*1.2))
	}

	power := base + slopeBoost + peak
	if power > -30 {
		return -30
	}
	if power < -105 {
		return -105
	}
	return power
}

// GenerateFPVData
func (m *deviceGenerator) GenerateFPVData() FPVData {
	return "SET+OK\n"
}

// GenerateFPVWarningData 生成FPV告警数据
func (m *deviceGenerator) GenerateFPVWarningData() fmt.Stringer {
	freq := m.faker.IntRange(400, 6000)
	rssi := m.faker.Float64Range(0.40, 0.90)
	return FPVWarningData(fmt.Sprintf("Waring,Freq %4d,RSSI %4.2f\r\n", freq, rssi))
}

// GenerateDeviceID 生成设备ID
func (m *deviceGenerator) GenerateDeviceID() int {
	return m.faker.IntRange(1000, 9999)
}

// GenerateDirectionHeartbeatData 生成方向心跳数据
func (m *deviceGenerator) GenerateDirectionHeartbeatData(deviceID int) fmt.Stringer {
	m.mu.Lock()
	defer m.mu.Unlock()

	num := m.faker.IntRange(1, 1000)

	// 计算位移
	distance := m.faker.Float64Range(5.0, 20.0)
	deviceDirectionChange := m.faker.Float64Range(-90.0, 90.0)

	newLat, newLng := utils.CalculateDestination(m.deviceGPS.Lat, m.deviceGPS.Lng, distance, deviceDirectionChange)

	m.deviceGPS = GPS{Lat: newLat, Lng: newLng}

	return &DirectionHeart{
		Num:       num,
		Device:    deviceID,
		HeartBeat: num + 1,
		Longitude: newLng,
		Latitude:  newLat,
	}
}
