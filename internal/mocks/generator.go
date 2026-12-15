package mocks

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"
	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"
)

const ridSerialPrefix = "1581"

type MockDataGenerator interface {
	GenerateAnalysisData(deviceID int) fmt.Stringer
	GenerateDetectionData(deviceID int, command *utils.DetectionCommand) fmt.Stringer
	GenerateSpectrumFrame(command *utils.DetectionCommand) []byte
	GenerateDirectionHeartbeatData(deviceID int) fmt.Stringer
	GenerateFPVData() FPVData
	GenerateFPVWarningData() fmt.Stringer
	GenerateDeviceID() int
	RefreshRandomDrones() // 刷新随机无人机
	TotalDroneCount() int // 返回总无人机数量
}

// mockDataGenerator 只持有解析会话的飞行目标。
type mockDataGenerator struct {
	*deviceGenerator
	cfg *config.Config // 本次模拟的只读配置快照
	now func() time.Time

	droneList        []*DroneInfo
	droneOrder       []int
	droneIndex       int
	predefinedCount  int // 预定义无人机数量
	randomCount      int // 随机无人机数量
	reportingChanged chan struct{}
	clock            flightClock
	layoutPhase      float64 // stable slot placement when only random targets refresh

	batchCounter int // 批次计数器
}

// TotalDroneCount 返回当前模块的无人机总数
func (m *mockDataGenerator) TotalDroneCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.predefinedCount + m.randomCount
}

// NewMockDataGenerator 创建解析数据生成器。调用方需保证 cfg 在本次模拟期间只读。
func NewMockDataGenerator(cfg *config.Config, droneCount int) AnalysisGenerator {
	return newMockDataGenerator(cfg, droneCount)
}

func newMockDataGenerator(cfg *config.Config, droneCount int) *mockDataGenerator {
	count := max(0, droneCount)
	predefined := min(len(cfg.PredefinedDrones), count)
	m := &mockDataGenerator{
		deviceGenerator: newDeviceGenerator(cfg),
		cfg:             cfg, now: time.Now,
		droneList:       make([]*DroneInfo, count),
		droneOrder:      make([]int, count),
		predefinedCount: predefined, randomCount: count - predefined,
		reportingChanged: make(chan struct{}),
		clock:            flightClock{speed: 1},
		batchCounter:     1,
	}
	if count > 0 {
		m.layoutPhase = m.faker.Float64Range(0, 360)
		for i := range m.droneList {
			m.droneOrder[i] = i
			m.droneList[i] = m.newDrone(i)
		}
	}
	return m
}

// 新建和刷新共用同一份机型目录。协议随目标保存，重复的序列号也不会串用协议。
func (m *mockDataGenerator) newDrone(i int) *DroneInfo {
	var preset config.PredefinedDrone
	if i < m.predefinedCount {
		preset = m.cfg.PredefinedDrones[i]
		if preset.Serial == "" {
			preset.Serial = m.generateSerial()
		}
	} else {
		preset.Serial = m.generateSerialWithBatch(m.batchCounter, i-m.predefinedCount+1)
	}
	model := config.CanonicalModel(preset.Model)
	if model == "" {
		model = m.generateModel()
	}
	protocol := strings.ToUpper(strings.TrimSpace(preset.Type))
	if protocol != "DID" && protocol != "RID" {
		protocol = "RID"
		if m.isDJIModel(model) && m.faker.IntN(2) == 0 {
			protocol = "DID"
		}
	}
	freq, rssi := m.signalReadings(preset)
	drone := &DroneInfo{
		runtimeID: newDroneID(), protocol: protocol,
		Serial: preset.Serial, Model: model, Freq: freq, RSSI: rssi,
	}
	if old := m.droneList[i]; old != nil {
		drone.DroneGPS, drone.PilotGPS, drone.sceneBound = m.scenePosition(i), old.PilotGPS, true
	} else {
		drone.DroneGPS, drone.PilotGPS, drone.sceneBound = m.initialPositions(i)
	}
	m.initFlight(drone, i)
	return drone
}

// RefreshRandomDrones 只替换自动生成的目标，保留指定目标的运动和上报状态。
func (m *mockDataGenerator) RefreshRandomDrones() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.randomCount == 0 {
		return
	}
	m.batchCounter++
	now := m.now()
	for i := m.predefinedCount; i < len(m.droneList); i++ {
		m.droneList[i] = m.newDrone(i)
		// Publish the initial position with the new ID, even when refresh
		// is as frequent as the sample ticker and no client is connected.
		m.advanceDrone(m.droneList[i], now)
	}
	m.notifyReportingChanged()
}

// nextDrone rotates targets using the module's reporting interval. The caller holds m.mu.
func (m *mockDataGenerator) nextDrone() *DroneInfo {
	// The remaining part of this round and one full shuffled round cover every target.
	for range 2 * len(m.droneList) {
		drone := m.droneList[m.droneOrder[m.droneIndex]]
		m.droneIndex++
		if m.droneIndex == len(m.droneOrder) {
			rand.Shuffle(len(m.droneOrder), func(i, j int) {
				m.droneOrder[i], m.droneOrder[j] = m.droneOrder[j], m.droneOrder[i]
			})
			m.droneIndex = 0
		}
		if drone.reportFrequency() == 0 {
			return drone
		}
	}
	return nil
}

// generateSerial 生成类似真实的设备序列号（不带批次序号，用于预定义无人机）
func (m *mockDataGenerator) generateSerial() string {
	serial := fmt.Sprintf("%s%s%s%03d%s",
		m.faker.LetterN(2),       // 2个字母
		m.faker.DigitN(2),        // 2个数字
		m.faker.LetterN(3),       // 3个字母
		m.faker.IntRange(0, 999), // 3位数字
		m.faker.LetterN(4),       // 4个字母
	)

	return serial
}

// generateSerialWithBatch 生成带批次号和序号的序列号（用于随机无人机）
// 格式: B{批次号6位}S{序号4位}，保持 RID 后缀为至少 12 位 ASCII 字母数字。
// 例如: B000001S0001
func (m *mockDataGenerator) generateSerialWithBatch(batchNo, seqNo int) string {
	serial := fmt.Sprintf("B%06dS%04d", batchNo, seqNo)
	return serial
}

// generateModel 生成随机的无人机产品型号（用于DID/RID数据）
func (m *mockDataGenerator) generateModel() string {
	// 从 drone_models.go 中获取所有型号
	allModels := GetAllModels()

	// 随机选择一个型号
	if len(allModels) > 0 {
		return allModels[m.faker.IntRange(0, len(allModels)-1)]
	}

	// 如果没有型号数据，返回空字符串
	return ""
}

// generateHeight 生成随机的高度值
func (m *mockDataGenerator) generateHeight() int {
	// 无人机高度在50~300m内随机选择
	return m.faker.IntRange(50, 300)
}

// generateWiFiInfo 生成周围环境的WiFi信息
func (m *mockDataGenerator) generateWiFiInfo() *WiFiInfo {
	// 生成MAC地址
	mac := fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x",
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
	)

	// 生成SSID（20% Hidden，80% 普通SSID）
	var ssid string
	if m.faker.IntRange(0, 10) < 2 {
		ssid = "Hidden"
	} else {
		// 生成随机的WiFi名称
		ssidNames := []string{
			"hx1103", "NSGW_YW", "NSGW_TY", "hkjs", "YZB-office", "BJ_WLAN",
			"FAST_2.4G_CC71", "FAST_2.4G_CC8F", "3-807",
			m.faker.LetterN(6),
			fmt.Sprintf("%s-%d", m.faker.LetterN(4), m.faker.IntRange(100, 999)),
		}
		ssid = ssidNames[m.faker.IntRange(0, len(ssidNames)-1)]
	}

	// 生成频率：2.4GHz 和 5GHz
	var freq float64
	if m.faker.IntRange(0, 10) < 5 { // 50% 2.4GHz
		freq = float64(m.faker.IntRange(2412, 2484)) // 2.4GHz频段
	} else { // 50% 5GHz
		freq = float64(m.faker.IntRange(5170, 5825)) // 5GHz频段
	}

	// 生成RSSI（-80到-30）
	rssi := m.faker.IntRange(-80, -30)

	return &WiFiInfo{
		MAC:  mac,
		SSID: ssid,
		RSSI: rssi,
		Freq: freq,
	}
}

// GenerateAnalysisData 随机生成DID和RID数据，包括混合数据包（粘包）
func (m *mockDataGenerator) GenerateAnalysisData(deviceID int) fmt.Stringer {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 根据配置的概率生成空数据包
	emptyPacketProbability := m.cfg.Analysis.EmptyPacketProbability
	if emptyPacketProbability < 0 {
		emptyPacketProbability = 0
	}
	if emptyPacketProbability > 100 {
		emptyPacketProbability = 100
	}

	if m.faker.IntRange(0, 100) < emptyPacketProbability {
		return &EmptyPacketData{
			Freq: m.generateFreq(),
			RSSI: m.faker.IntRange(-90, -30),
		}
	}

	droneInfo := m.nextDrone()
	if droneInfo == nil {
		if len(m.droneList) != 0 {
			return nil
		}
		return &EmptyPacketData{
			Freq: m.generateFreq(),
			RSSI: m.faker.IntRange(-90, -30),
		}
	}
	return m.generateDroneAnalysisData(deviceID, droneInfo, m.now(), true)
}

func (m *mockDataGenerator) generateDroneAnalysisData(deviceID int, droneInfo *DroneInfo, now time.Time, mixed bool) (packet fmt.Stringer) {
	m.advanceDrone(droneInfo, now)
	if mixed && m.faker.IntRange(0, 10) < 3 {
		packet = m.generateMixedPacket(droneInfo, deviceID)
	} else if droneInfo.protocol == "RID" {
		packet = m.generateRID(droneInfo)
	} else {
		packet = m.generateDID(deviceID, droneInfo)
	}
	droneInfo.lastSample = analysisDroneSample(packet)
	droneInfo.lastSample.at = now
	return packet
}

// generateDID 生成单个Did数据
func (m *mockDataGenerator) generateDID(deviceID int, droneInfo *DroneInfo) *Did {

	// Preserve the separate home field's 50 km range at high latitudes.
	center := m.cfg.CenterPoint
	homeLat, homeLng := utils.CalculateDestination(center.Lat, center.Lng, m.faker.Float64Range(0, 50000), m.faker.Float64Range(0, 360))
	homeGPS := fmt.Sprintf("%.6f,%.6f", homeLng, homeLat)

	east, north := math.Sincos(droneInfo.Direction * math.Pi / 180)
	return &Did{
		Num:       m.faker.IntRange(1, 100),
		Device:    deviceID,
		DroneInfo: droneInfo.sample(m.faker, m.deviceGPS),
		UUID:      m.faker.UUID(),
		HomeGPS:   homeGPS,
		Height:    m.generateHeight(),
		Altitude:  m.faker.Float64Range(0.0, 120.0),
		EastV:     droneInfo.Speed * east,
		NorthV:    droneInfo.Speed * north,
		Distance:  m.faker.Float64Range(0.0, 10.0),
	}
}

func (m *mockDataGenerator) isDJIModel(model string) bool {
	return IsDJIModel(model)
}

// generateRID 生成单个RID数据
func (m *mockDataGenerator) generateRID(droneInfo *DroneInfo) *RID {
	// 生成MAC地址
	mac := fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x",
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
		m.faker.IntRange(0, 255),
	)

	newDroneInfo := droneInfo.sample(m.faker, m.deviceGPS)

	newDroneInfo.Serial = m.ridSerial(newDroneInfo)

	return &RID{
		SSID:      newDroneInfo.Serial,
		DroneInfo: newDroneInfo,
		UAType:    UATypeEnum(m.faker.IntRange(0, 15)),
		Speed:     newDroneInfo.Speed,
		Direction: int(math.Round(utils.NormalizeAngle(newDroneInfo.Direction))) % 360,
		AltitudeP: m.faker.Float64Range(-200.0, 500.0),
		AltitudeG: m.faker.Float64Range(0.0, 500.0),
		HeightAGL: float64(m.generateHeight()),
		MAC:       mac,
	}
}

func (m *mockDataGenerator) ridSerial(drone *DroneInfo) string {
	if m.isDJIModel(drone.Model) && !strings.HasPrefix(drone.Serial, ridSerialPrefix) {
		return ridSerialPrefix + drone.Serial
	}
	return drone.Serial
}

// generateMixedPacket 生成混合数据包（模拟粘包情况）
func (m *mockDataGenerator) generateMixedPacket(droneInfo *DroneInfo, deviceID int) *MixedPacketData {
	// 生成1-4个WiFi信息
	wifiCount := m.faker.IntRange(1, 4)
	wifiInfos := make([]*WiFiInfo, wifiCount)
	for i := 0; i < wifiCount; i++ {
		wifiInfos[i] = m.generateWiFiInfo()
	}

	mixedData := &MixedPacketData{
		WiFiInfos: wifiInfos,
	}

	// 根据类型生成对应的数据
	if droneInfo.protocol == "RID" {
		// 生成1-2个RID数据（同一架无人机的多次报文）
		ridCount := m.faker.IntRange(1, 2)
		ridData := make([]*RID, ridCount)
		for i := 0; i < ridCount; i++ {
			ridData[i] = m.generateRID(droneInfo)
		}
		mixedData.RIDData = ridData
	} else {
		mixedData.DIDData = []*Did{m.generateDID(deviceID, droneInfo)}
	}

	return mixedData
}
