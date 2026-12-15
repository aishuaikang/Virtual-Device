package mocks

import (
	"fmt"
	"math"
	"strings"
	"time"
	"virtual-device-ui/internal/utils"

	"github.com/brianvoe/gofakeit/v7"
)

type GPS struct {
	Lat float64
	Lng float64
}

type DroneInfo struct {
	protocol string  // 每个解析目标独立选择 DID 或 RID
	Serial   string  // 无人机序列号（16个字符）
	Model    string  // 无人机产品型号  类型代号-类型， 代号可以不显示（代号 uint32整数，类型最大32个字符 ）
	Freq     float64 // 报文的频率，注意这个频率不是图传的频率，遥控器上设置的图传频率(浮点)
	RSSI     int     // 接收电平（int32整型数字）
	DroneGPS GPS     // 无人机坐标  （浮点）
	PilotGPS GPS     // 飞手坐标(浮点)

	runtimeID     string
	manualHeading bool
	manualSpeed   bool
	resumeSpeed   float64 // 悬停前的飞行速度，随本次目标保留
	lastMotionAt  time.Time
	sceneBound    bool // 从场景中心和活动半径自动生成的目标
	reportMode    string
	reportHz      int
	lastSample    droneSample
	flight        flightHistory
	motion        flightMotion

	// 运动状态信息（用于保持运动连续性）
	Direction float64 // 当前运动方向（角度，0-360度）
	Speed     float64 // 当前速度（米/秒）
	LastGPS   *GPS    // 上一次的GPS位置

	// 飞手运动状态信息
	PilotDirection  float64 // 飞手运动方向（角度，0-360度）
	PilotSpeed      float64 // 飞手移动速度（米/秒，通常比无人机慢）
	LastPilotGPS    *GPS    // 飞手上一次的GPS位置
	InitialPilotGPS *GPS    // 飞手初始位置（用于限制移动范围）
}

func (d *DroneInfo) rssiAt(receiver GPS) float64 {
	const distanceScaleMeters = 1000
	distance := utils.CalculateDistance(
		receiver.Lat,
		receiver.Lng,
		d.DroneGPS.Lat,
		d.DroneGPS.Lng,
	)
	// 基础 RSSI 是位于接收设备坐标时的读数。
	return float64(d.RSSI) - 20*math.Log10(1+distance/distanceScaleMeters)
}

func (d *DroneInfo) sample(faker *gofakeit.Faker, receiver GPS) *DroneInfo {
	return &DroneInfo{
		Serial:         d.Serial,
		Model:          d.Model,
		Freq:           faker.Float64Range(d.Freq-10.0, d.Freq+10.0),
		RSSI:           int(math.Round(d.rssiAt(receiver))),
		DroneGPS:       d.DroneGPS,
		PilotGPS:       d.PilotGPS,
		Direction:      d.Direction,
		Speed:          d.Speed,
		LastGPS:        d.LastGPS,
		PilotDirection: d.PilotDirection,
		PilotSpeed:     d.PilotSpeed,
		LastPilotGPS:   d.LastPilotGPS,
	}
}

// DetectionDataDid 无人机DID数据
type Did struct {
	Num    int
	Device int // 设备编号（uint32整型数字）
	*DroneInfo
	UUID     string  // 飞手执照代码，有可能为空
	HomeGPS  string  // 返航点坐标(浮点)
	Height   int     // 对地高度 m(浮点)
	Altitude float64 // 海拔 m(浮点)
	EastV    float64 // 向东速度 m/s(浮点)
	NorthV   float64 // 向北速度 m/s(浮点)
	UpV      float64 // 向上速度 m/s(浮点)
	Distance float64 // 距离(浮点)
}

func (d *Did) String() string {
	// 根据注释中的格式构造字符串
	// result := fmt.Sprintf("num=%d, device=%d, serial=%s, model=%s, uuid=%s, drone_GPS=%s, home_GPS=%s, pilot_GPS=%s, Height=%d, Altitude=%.1f,EastV=%.1f, NothV=%.1f,UpV=%.1f, freq=%.1f, rssi=%d, distance=%.1fkm,\r\n",

	// 处理飞手GPS：如果没有飞手坐标（0,0），则输出空字符串
	pilotGPSStr := ""
	if d.PilotGPS.Lat != 0 || d.PilotGPS.Lng != 0 {
		pilotGPSStr = fmt.Sprintf("%.6f,%.6f", d.PilotGPS.Lng, d.PilotGPS.Lat)
	}

	result := fmt.Sprintf("num=%d, device=%d, serial=%s, model=%s, uuid=%s, drone_GPS=%s, home_GPS=%s, pilot_GPS=%s, Height=%d, Altitude=%.1f,EastV=%.1f, NothV=%.1f,UpV=%.1f, freq=%.1f, rssi=%d, distance=,\r\n",
		// result := fmt.Sprintf("num=%d, device=%d, serial=%s, model=%s, uuid=%s, drone_GPS=%s, home_GPS=%s, pilot_GPS=%s, Height=%d, Altitude=%.1f,EastV=%.1f, NothV=%.1f,UpV=%.1f, freq=%.1f, rssi=%d,\r\n",
		d.Num,
		d.Device,
		d.Serial,
		d.Model,
		d.UUID,
		fmt.Sprintf("%.6f,%.6f", d.DroneGPS.Lng, d.DroneGPS.Lat),
		d.HomeGPS,
		pilotGPSStr,
		d.Height,
		d.Altitude,
		d.EastV,
		d.NorthV,
		d.UpV,
		d.Freq,
		d.RSSI,
	)

	return result
}

// UATypeEnum 无人机类型枚举
type UATypeEnum int

// 0：未知或未定义
// 1：固定翼飞机
// 2：直升飞机（或多旋翼飞机）
// 3：自转旋翼机
// 4：垂直起降固定翼飞机
// 5：扑翼机
// 6：滑翔机
// 7：风筝
// 8：自由气球
// 9：系留气球
// 10：飞艇
// 11：自由落体/降落伞（无动力）
// 12：火箭
// 13：系留动力飞机
// 14：地面障碍物
// 15：其他
const (
	UATypeUnknown UATypeEnum = iota
	UATypeFixedWing
	UATypeRotaryWing
	UATypeTiltRotor
	UATypeFlappingWing
	UATypeGlider
	UATypeKite
	UATypeFreeBalloon
	UATypeTetheredBalloon
	UATypeAirship
	UATypeFreeFall
	UATypeRocket
	UATypeTetheredPowered
	UATypeGroundObstacle
	UATypeOther
)

// WiFiInfo WiFi信息（周围环境的WiFi热点）
type WiFiInfo struct {
	MAC  string  // MAC地址
	SSID string  // WiFi SSID（可能是Hidden）
	RSSI int     // 信号强度
	Freq float64 // 频率
}

// String 返回WiFi信息的字符串表示
func (w *WiFiInfo) String() string {
	return fmt.Sprintf("wifi mac=%s, ssid=%s, rssi=%d, freq=%.0f\r\n",
		w.MAC,
		w.SSID,
		w.RSSI,
		w.Freq,
	)
}

// MixedPacketData 混合数据包（可能包含多个数据+WiFi信息，模拟真实粘包情况）
type MixedPacketData struct {
	WiFiInfos []*WiFiInfo // WiFi信息列表
	RIDData   []*RID      // RID数据列表
	DIDData   []*Did      // DID数据列表
}

// String 返回混合数据包的字符串表示
func (m *MixedPacketData) String() string {
	var result string
	for _, wifi := range m.WiFiInfos {
		result += wifi.String()
	}
	for _, rid := range m.RIDData {
		result += rid.String()
	}
	for _, did := range m.DIDData {
		result += did.String()
	}
	return result
}

// DetectionDataRID 无人机RID数据
type RID struct {
	SSID string // 无人机wifi广播的ssid（长度为24，最大为100）
	*DroneInfo
	UAType    UATypeEnum
	Speed     float64 // 水平速度（米/秒）
	VSpeed    float64 // 垂直速度（米/秒）
	Direction int     // 方向（浮点）
	AltitudeP float64 // 气压高度 （浮点）
	AltitudeG float64 // 几何高度（浮点）
	HeightAGL float64 // 对地高度 （浮点）
	MAC       string  // MAC地址
}

// String 返回RID数据的字符串表示 RID ssid=RID-1581F6Z9C244V003SB1F, serial=1581F6Z9C244V003SB1F, model=DJI Mini 4 pro, UA_type=2, drone_GPS=121.513382,31.335012, pilot_GPS=0.000000,0.000000, speed=0.0, Vspeed=0, direc=-181, AltitudeP=-128.5, AltitudeG=27.0, Height_AGL=0, MAC=60:60:1f:34:be:99, rssi=-93, freq=2437
func (d *RID) String() string {
	// 处理飞手GPS：如果没有飞手坐标（0,0），则输出空字符串
	pilotGPSStr := ""
	if d.PilotGPS.Lat != 0 || d.PilotGPS.Lng != 0 {
		pilotGPSStr = fmt.Sprintf("%.6f,%.6f", d.PilotGPS.Lng, d.PilotGPS.Lat)
	}

	return fmt.Sprintf("RID ssid=%s, serial=%s, model=%s, UA_type=%d, drone_GPS=%s, pilot_GPS=%s, speed=%.1f, Vspeed=%.1f, direc=%d, AltitudeP=%.1f, AltitudeG=%.1f, Height_AGL=%.1f, MAC=%s, rssi=%d, freq=%.1f\r\n",
		d.SSID,
		d.Serial,
		d.Model,
		d.UAType,
		fmt.Sprintf("%.6f,%.6f", d.DroneGPS.Lng, d.DroneGPS.Lat),
		pilotGPSStr,
		d.Speed,
		d.VSpeed,
		d.Direction,
		d.AltitudeP,
		d.AltitudeG,
		d.HeightAGL,
		d.MAC,
		d.RSSI,
		d.Freq,
	)
}

// SpectrumData 频谱数据
type SpectrumExtraField struct {
	Key   string
	Value string
}

type SpectrumData struct {
	Device      int                  // 设备
	Model       string               // 无人机型号
	Freq        float64              // 无人机频率
	RSSI        float64              // 接收信号强度
	ExtraFields []SpectrumExtraField // 随机扩展字段
}

// String 返回频谱数据的字符串表示
// device=4453, model=Autel_type2, freq=5753.5, rssi=-46.4, id=19742, seq=2, bw=20M, gpio=3,
func (s *SpectrumData) String() string {
	parts := []string{
		fmt.Sprintf("device=%d", s.Device),
		fmt.Sprintf("model=%s", s.Model),
		fmt.Sprintf("freq=%.1f", s.Freq),
		fmt.Sprintf("rssi=%.1f", s.RSSI),
	}

	for _, field := range s.ExtraFields {
		if field.Key == "" || field.Value == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s", field.Key, field.Value))
	}

	return strings.Join(parts, ", ") + ",\r\n"
}

type DirectionData string

func (d DirectionData) String() string {
	return string(d)
}

// EmptyPacketData 空数据包（在指定频率上检测到信号但没有有效载荷）
type EmptyPacketData struct {
	Freq float64 // 频率
	RSSI int     // 接收信号强度
}

// String 返回空数据包的字符串表示 Empty packet, freq=2414.5, rssi=-47
func (e *EmptyPacketData) String() string {
	return fmt.Sprintf("Empty packet, freq=%.1f, rssi=%d\r\n",
		e.Freq,
		e.RSSI,
	)
}

type FPVData string

func (f FPVData) String() string {
	return string(f)
}

// FPVWarningData FPV告警数据类型
type FPVWarningData string

func (f FPVWarningData) String() string {
	return string(f)
}

// DirectionHeart #=1677, device=2942, Heart_Beat_#=1678, longi=0.000000, lati=0.000000,
type DirectionHeart struct {
	Num       int
	Device    int
	HeartBeat int
	Longitude float64
	Latitude  float64
}

func (d *DirectionHeart) String() string {
	return fmt.Sprintf("#=%d, device=%d, Heart_Beat_#=%d, longi=%.6f, lati=%.6f\r\n",
		d.Num,
		d.Device,
		d.HeartBeat,
		d.Longitude,
		d.Latitude,
	)
}
