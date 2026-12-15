package mocks

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"
)

// 侦测只有信号读数。与解析目标分开存储，避免引入序列号、位置、运动或上报调度。
type detectedSignal struct {
	id, signalID, label string
	freq, rssi          float64
	width               int
	sampledAt           time.Time
}

type signalGenerator struct {
	*deviceGenerator
	signals            []detectedSignal
	predefined         int
	order              []int
	next, directionSeq int
}

func NewDetectionDataGenerator(cfg *config.Config, count int) DroneGenerator {
	count = max(0, count)
	g := &signalGenerator{
		deviceGenerator: newDeviceGenerator(cfg),
		signals:         make([]detectedSignal, count),
		predefined:      min(count, len(cfg.PredefinedDrones)),
		order:           make([]int, count),
	}
	for i := range g.signals {
		var preset config.PredefinedDrone
		if i < g.predefined {
			preset = cfg.PredefinedDrones[i]
		}
		g.signals[i] = g.newSignal(preset)
		g.order[i] = i
	}
	return g
}

func (g *signalGenerator) newSignal(preset config.PredefinedDrone) detectedSignal {
	label, _ := preset.TargetLabels()
	if label == "" {
		label = g.generateDetectionModel(preset.BandwidthMHz)
	}
	width := config.SignalBandwidth(label, preset.BandwidthMHz)
	if width == 0 {
		widths := config.SignalBandwidthOptions()
		width = widths[g.faker.IntN(len(widths))]
	}
	freq, rssi := g.signalReadings(preset)
	// 信号标识仅用于匹配同一条报文和快照，与机身序列号、机型无关。
	id := droneIDSequence.Add(1)
	return detectedSignal{
		id: strconv.FormatUint(id, 10), signalID: strconv.FormatUint(10000+id%90000, 10),
		label: label, freq: math.Round(freq*10) / 10, rssi: float64(rssi), width: width,
	}
}

func (g *signalGenerator) generateDetectionModel(selectedWidth int) string {
	signals := config.DetectionSignalTypes()
	if width := config.SignalBandwidth("", selectedWidth); width != 0 {
		// 用户只指定带宽时，自动挑选与带宽相符的信号。
		compatible := signals[:0]
		for _, signal := range signals {
			if config.SignalBandwidth(signal, width) == width {
				compatible = append(compatible, signal)
			}
		}
		signals = compatible
	}
	return signals[g.faker.IntN(len(signals))]
}

func (g *signalGenerator) TotalDroneCount() int { return len(g.signals) }

func (g *signalGenerator) RefreshRandomDrones() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := g.predefined; i < len(g.signals); i++ {
		g.signals[i] = g.newSignal(config.PredefinedDrone{})
	}
}

func (g *signalGenerator) DroneSnapshots(_ int) []DroneSnapshot {
	g.mu.RLock()
	defer g.mu.RUnlock()
	rows := make([]DroneSnapshot, len(g.signals))
	for i, signal := range g.signals {
		rows[i] = DroneSnapshot{
			ID: signal.id, SignalID: signal.signalID, Model: signal.label,
			Freq: signal.freq, RSSI: signal.rssi, BandwidthMHz: signal.width,
		}
		if !signal.sampledAt.IsZero() {
			rows[i].SampleAt = signal.sampledAt.Format(time.RFC3339Nano)
		}
	}
	return rows
}

func (*signalGenerator) SetDroneFlight(string, float64, *float64, bool) (bool, error) {
	return false, nil
}

func (*signalGenerator) SetDroneReporting(string, string, int) (bool, error) {
	return false, nil
}

func (g *signalGenerator) GenerateDetectionData(deviceID int, command *utils.DetectionCommand) fmt.Stringer {
	g.mu.Lock()
	defer g.mu.Unlock()

	direction := command != nil && command.UsesDirectionData()
	if len(g.signals) == 0 {
		return nil // No signal sample. The independent heartbeat continues.
	}

	var signal *detectedSignal
	var seq, gpio int
	var freq, rssi float64
	if direction {
		freq = float64(command.Freq)
		signal = g.closestSignal(freq)
		g.directionSeq++
		seq, gpio = g.directionSeq, g.directionSeq%8
		// 模拟设备轮询天线时的功率差异，不需要目标坐标。
		bearing, _ := strconv.Atoi(signal.signalID)
		diff := math.Abs(math.Remainder(float64(bearing-gpio*45), 360))
		rssi = signal.rssi + 8 - (diff/45)*4
	} else {
		signal = &g.signals[g.order[g.next]]
		g.next++
		if g.next == len(g.order) {
			rand.Shuffle(len(g.order), func(i, j int) { g.order[i], g.order[j] = g.order[j], g.order[i] })
			g.next = 0
		}
		freq, rssi = signal.freq, signal.rssi
		seq, gpio = g.faker.IntRange(1, 4), g.faker.IntRange(1, 8)
	}
	signal.sampledAt = time.Now()
	return &SpectrumData{
		Device: deviceID, Model: signal.label, Freq: freq, RSSI: rssi,
		ExtraFields: []SpectrumExtraField{
			{Key: "id", Value: signal.signalID},
			{Key: "seq", Value: strconv.Itoa(seq)},
			{Key: "bw", Value: strconv.Itoa(signal.width) + "M"},
			{Key: "gpio", Value: strconv.Itoa(gpio)},
		},
	}
}

// 调用方已持锁且至少存在一条信号。
func (g *signalGenerator) closestSignal(freq float64) *detectedSignal {
	best := &g.signals[0]
	bestDiff := math.MaxFloat64
	for i := range g.signals {
		signal := &g.signals[i]
		diff := math.Abs(signal.freq - freq)
		if signal.freq >= 950 && signal.freq <= 1010 {
			diff = math.Min(diff, math.Abs(signal.freq+6200-freq))
		}
		if diff < bestDiff {
			best, bestDiff = signal, diff
		}
	}
	return best
}
