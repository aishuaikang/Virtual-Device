package config

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type GPS struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// PredefinedDrone 预定义无人机配置
type PredefinedDrone struct {
	Serial   string  `json:"serial"`    // 无人机序列号
	Model    string  `json:"model"`     // 无人机型号
	Freq     float64 `json:"freq"`      // 频率
	RSSI     int     `json:"rssi"`      // 信号强度
	DroneGPS GPS     `json:"drone_gps"` // 无人机GPS坐标
	PilotGPS GPS     `json:"pilot_gps"` // 飞手GPS坐标
	Type     string  `json:"type"`      // 类型: "DID" 或 "RID" 或 "AUTO"(自动)
}

// AnalysisConfigPushType 分析配置推送类型
type AnalysisConfigPushType string

const (
	AnalysisTransportTCPClient = "tcp_client"
	AnalysisTransportUDPServer = "udp_server"
)

// DefaultRebootOfflineSeconds is the default time a simulated module stays offline during reboot.
const DefaultRebootOfflineSeconds = 45

// BaseConfig 基础配置（用于FPV模块）
type BaseConfig struct {
	Enabled  bool     `json:"enabled"`  // 是否启用模块
	DeviceID int      `json:"deviceID"` // 设备ID
	Hosts    []string `json:"hosts"`    // 多个服务器地址
	Port     int      `json:"port"`     // 端口
}

// AnalysisConfig 解析模块配置（带空包概率）
type AnalysisConfig struct {
	Enabled                bool     `json:"enabled"`     // 是否启用模块
	DeviceID               string   `json:"deviceID"`    // 设备ID，多个用逗号分隔
	DroneCount             int      `json:"drone_count"` // 解析模块无人机总数
	Transport              string   `json:"transport"`
	Hosts                  []string `json:"hosts"` // 多个服务器地址
	ListenHost             string   `json:"listen_host"`
	Port                   int      `json:"port"`                     // 端口
	RebootOfflineSeconds   uint32   `json:"reboot_offline_seconds"`   // 重启离线时长，单位秒
	EmptyPacketProbability int      `json:"empty_packet_probability"` // 空数据包出现概率（0-100）
	O3PlusO4DataFile       *string  `json:"o3_plus_o4_data_file"`     // O3+/O4预定义数据文件路径（可选，如果配置则按顺序发送）
}

// DetectionConfig 侦测模块配置
type DetectionConfig struct {
	Enabled              bool   `json:"enabled"`                // 是否启用模块
	DeviceID             int    `json:"deviceID"`               // 设备ID
	DroneCount           int    `json:"drone_count"`            // 侦测模块无人机总数
	Host                 string `json:"host"`                   // 服务器地址（单个）
	Port                 int    `json:"port"`                   // 端口
	HeartbeatInterval    int    `json:"heartbeat_interval"`     // 心跳间隔，单位秒
	RebootOfflineSeconds uint32 `json:"reboot_offline_seconds"` // 重启离线时长，单位秒
}

// DirectionalDefenseConfig configures the simulated directional defense TCP device.
type DirectionalDefenseConfig struct {
	Enabled         bool   `json:"enabled"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	ResponseDelayMS int    `json:"response_delay_ms"`
}

// DirectionalNarrowbandDefenseConfig configures the independent type-12 Modbus TCP simulator.
type DirectionalNarrowbandDefenseConfig struct {
	Enabled         bool   `json:"enabled"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	ResponseDelayMS int    `json:"response_delay_ms"`
}

// PrecisionDFConfig configures the receiver's command and data TCP listeners.
type PrecisionDFConfig struct {
	Enabled     bool    `json:"enabled"`
	Host        string  `json:"host"`
	CommandPort int     `json:"command_port"`
	DataPort    int     `json:"data_port"`
	IntervalMS  int     `json:"interval_ms"`
	BearingDeg  float64 `json:"bearing_deg"`
	CompassDeg  float64 `json:"compass_deg"`
	LevelDBUV   float64 `json:"level_dbuv"`
	Quality     int     `json:"quality"`
}

func (c *BaseConfig) UnmarshalJSON(data []byte) error {
	type rawBaseConfig struct {
		Enabled  *bool    `json:"enabled"`
		DeviceID int      `json:"deviceID"`
		Hosts    []string `json:"hosts"`
		Port     int      `json:"port"`
	}

	var raw rawBaseConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	c.Enabled = true
	if raw.Enabled != nil {
		c.Enabled = *raw.Enabled
	}
	c.DeviceID = raw.DeviceID
	c.Hosts = raw.Hosts
	c.Port = raw.Port
	return nil
}

func (c *AnalysisConfig) UnmarshalJSON(data []byte) error {
	type rawAnalysisConfig struct {
		Enabled                *bool           `json:"enabled"`
		DeviceID               json.RawMessage `json:"deviceID"`
		DroneCount             int             `json:"drone_count"`
		Transport              string          `json:"transport"`
		Hosts                  []string        `json:"hosts"`
		ListenHost             string          `json:"listen_host"`
		Port                   int             `json:"port"`
		RebootOfflineSeconds   uint32          `json:"reboot_offline_seconds"`
		EmptyPacketProbability int             `json:"empty_packet_probability"`
		O3PlusO4DataFile       *string         `json:"o3_plus_o4_data_file"`
	}

	var raw rawAnalysisConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	c.Enabled = true
	if raw.Enabled != nil {
		c.Enabled = *raw.Enabled
	}
	c.DeviceID = ""
	if len(raw.DeviceID) > 0 {
		if err := json.Unmarshal(raw.DeviceID, &c.DeviceID); err != nil {
			// 兼容旧配置中使用数字保存的单个设备ID。
			var deviceID int
			if err := json.Unmarshal(raw.DeviceID, &deviceID); err != nil {
				return fmt.Errorf("Analysis模块设备ID格式错误: %w", err)
			}
			c.DeviceID = strconv.Itoa(deviceID)
		}
	}
	c.DroneCount = raw.DroneCount
	c.Transport = raw.Transport
	c.Hosts = raw.Hosts
	c.ListenHost = raw.ListenHost
	c.Port = raw.Port
	c.RebootOfflineSeconds = raw.RebootOfflineSeconds
	c.EmptyPacketProbability = raw.EmptyPacketProbability
	c.O3PlusO4DataFile = raw.O3PlusO4DataFile
	return nil
}

// DeviceIDs returns the distinct positive device IDs in their configured order.
func (c *AnalysisConfig) DeviceIDs() ([]int, error) {
	parts := strings.Split(c.DeviceID, ",")
	deviceIDs := make([]int, 0, len(parts))
	seen := make(map[int]bool, len(parts))
	for _, part := range parts {
		deviceID, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || deviceID <= 0 {
			return nil, fmt.Errorf("Analysis模块设备ID必须为逗号分隔的正整数")
		}
		if seen[deviceID] {
			return nil, fmt.Errorf("Analysis模块设备ID不能重复: %d", deviceID)
		}
		seen[deviceID] = true
		deviceIDs = append(deviceIDs, deviceID)
	}
	return deviceIDs, nil
}

func (c *DetectionConfig) UnmarshalJSON(data []byte) error {
	type rawDetectionConfig struct {
		Enabled              *bool  `json:"enabled"`
		DeviceID             int    `json:"deviceID"`
		DroneCount           int    `json:"drone_count"`
		Host                 string `json:"host"`
		Port                 int    `json:"port"`
		HeartbeatInterval    int    `json:"heartbeat_interval"`
		RebootOfflineSeconds uint32 `json:"reboot_offline_seconds"`
	}

	var raw rawDetectionConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	c.Enabled = true
	if raw.Enabled != nil {
		c.Enabled = *raw.Enabled
	}
	c.DeviceID = raw.DeviceID
	c.DroneCount = raw.DroneCount
	c.Host = raw.Host
	c.Port = raw.Port
	c.HeartbeatInterval = raw.HeartbeatInterval
	c.RebootOfflineSeconds = raw.RebootOfflineSeconds
	return nil
}

// Config 配置结构体
type Config struct {
	MinPushSpeed                 int                                `json:"min_push_speed"`                 // 全局最小推送间隔（毫秒）
	MaxPushSpeed                 int                                `json:"max_push_speed"`                 // 全局最大推送间隔（毫秒）
	PredefinedDrones             []PredefinedDrone                  `json:"predefined_drones"`              // 预定义的无人机列表（与模块内drone_count可同时使用）
	RandomDroneRefreshInterval   int                                `json:"random_drone_refresh_interval"`  // 随机无人机刷新间隔（秒），0表示不刷新
	MaxDirectionChange           float64                            `json:"max_direction_change"`           // 最大方向变化，单位度
	MaxDistanceFromCenterPoint   float64                            `json:"max_distance_from_center_point"` // 最大距离中心点距离，单位米
	CenterPoint                  GPS                                `json:"center_point"`                   // 中心点
	Analysis                     AnalysisConfig                     `json:"analysis"`                       // 解析模块配置
	Detection                    DetectionConfig                    `json:"detection"`                      // 侦测模块配置
	Detections                   []DetectionConfig                  `json:"detections"`                     // 多侦测模块配置
	JointDirection               JointDirectionConfig               `json:"joint_direction"`                // 联合测向共享侦测目标
	FPV                          BaseConfig                         `json:"fpv"`                            // FPV模块配置
	OmnidirectionalDefense       OmnidirectionalDefenseConfig       `json:"omnidirectional_defense"`        // 全向防御模块配置
	DirectionalDefense           DirectionalDefenseConfig           `json:"directional_defense"`            // 定向防御设备模拟器配置
	DirectionalNarrowbandDefense DirectionalNarrowbandDefenseConfig `json:"directional_narrowband_defense"` // 定向窄带防御继电器模拟器配置
	PrecisionDF                  PrecisionDFConfig                  `json:"precision_df"`                   // 精准测向接收机模拟器配置
}

func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}

func normalizeHosts(hosts []string) []string {
	if len(hosts) == 0 {
		return nil
	}

	normalized := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if trimmed := strings.TrimSpace(host); trimmed != "" {
			normalized = append(normalized, trimmed)
		}
	}

	if len(normalized) == 0 {
		return nil
	}

	return normalized
}

func normalizeDroneType(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "DID":
		return "DID"
	case "RID":
		return "RID"
	default:
		return "AUTO"
	}
}

func normalizeDetectionConfig(cfg *DetectionConfig) {
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.RebootOfflineSeconds == 0 {
		cfg.RebootOfflineSeconds = DefaultRebootOfflineSeconds
	}
}

// NormalizeConfig normalizes user-provided values into a stable in-memory form.
func NormalizeConfig(cfg *Config) {
	if cfg == nil {
		return
	}

	cfg.Analysis.Hosts = normalizeHosts(cfg.Analysis.Hosts)
	if cfg.Analysis.Transport == "" {
		cfg.Analysis.Transport = AnalysisTransportTCPClient
	}
	cfg.Analysis.ListenHost = strings.TrimSpace(cfg.Analysis.ListenHost)
	if cfg.Analysis.ListenHost == "" {
		cfg.Analysis.ListenHost = "127.0.0.1"
	}
	if cfg.Analysis.RebootOfflineSeconds == 0 {
		cfg.Analysis.RebootOfflineSeconds = DefaultRebootOfflineSeconds
	}
	normalizeDetectionConfig(&cfg.Detection)
	cfg.FPV.Hosts = normalizeHosts(cfg.FPV.Hosts)
	cfg.OmnidirectionalDefense.normalize()
	cfg.DirectionalDefense.Host = strings.TrimSpace(cfg.DirectionalDefense.Host)
	cfg.DirectionalNarrowbandDefense.Host = strings.TrimSpace(cfg.DirectionalNarrowbandDefense.Host)
	cfg.PrecisionDF.Host = strings.TrimSpace(cfg.PrecisionDF.Host)
	cfg.Analysis.O3PlusO4DataFile = normalizeOptionalString(cfg.Analysis.O3PlusO4DataFile)

	if len(cfg.Detections) == 0 {
		cfg.Detections = []DetectionConfig{cfg.Detection}
	} else {
		for i := range cfg.Detections {
			normalizeDetectionConfig(&cfg.Detections[i])
		}
		cfg.Detection = cfg.Detections[0]
	}

	for i := range cfg.PredefinedDrones {
		cfg.PredefinedDrones[i].Serial = strings.TrimSpace(cfg.PredefinedDrones[i].Serial)
		cfg.PredefinedDrones[i].Model = strings.TrimSpace(cfg.PredefinedDrones[i].Model)
		cfg.PredefinedDrones[i].Type = normalizeDroneType(cfg.PredefinedDrones[i].Type)
	}
	normalizeJointDirection(cfg)
}

// ValidateConfig validates a config after first normalizing optional values.
func ValidateConfig(cfg *Config) error {
	NormalizeConfig(cfg)
	return validateConfig(cfg)
}

// 旧场景只在新键缺失时回退。先选键再解码，避免旧值覆盖显式关闭的模块。
func decodeRenamedModule[T any](current, legacy json.RawMessage, dst *T) error {
	if current == nil {
		current = legacy
	}
	if current == nil {
		return nil
	}
	return json.Unmarshal(current, dst)
}

func (c *Config) UnmarshalJSON(data []byte) error {
	type rawConfig struct {
		MinPushSpeed                       int               `json:"min_push_speed"`
		MaxPushSpeed                       int               `json:"max_push_speed"`
		LegacyDroneCount                   *int              `json:"drone_count"`
		PredefinedDrones                   []PredefinedDrone `json:"predefined_drones"`
		RandomDroneRefreshInterval         int               `json:"random_drone_refresh_interval"`
		MaxDirectionChange                 float64           `json:"max_direction_change"`
		MaxDistanceFromCenterPoint         float64           `json:"max_distance_from_center_point"`
		CenterPoint                        GPS               `json:"center_point"`
		Analysis                           json.RawMessage   `json:"analysis"`
		Detection                          json.RawMessage   `json:"detection"`
		Detections                         []json.RawMessage `json:"detections"`
		JointDirection                     json.RawMessage   `json:"joint_direction"`
		FPV                                BaseConfig        `json:"fpv"`
		OmnidirectionalDefense             json.RawMessage   `json:"omnidirectional_defense"`
		DirectionalDefense                 json.RawMessage   `json:"directional_defense"`
		DirectionalNarrowbandDefense       json.RawMessage   `json:"directional_narrowband_defense"`
		LegacyOmnidirectionalDefense       json.RawMessage   `json:"jamming"`
		LegacyDirectionalDefense           json.RawMessage   `json:"directed_strike"`
		LegacyDirectionalNarrowbandDefense json.RawMessage   `json:"relay16"`
		PrecisionDF                        json.RawMessage   `json:"precision_df"`
	}

	type moduleCount struct {
		DroneCount *int `json:"drone_count"`
	}

	var raw rawConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	c.MinPushSpeed = raw.MinPushSpeed
	c.MaxPushSpeed = raw.MaxPushSpeed
	c.PredefinedDrones = raw.PredefinedDrones
	c.RandomDroneRefreshInterval = raw.RandomDroneRefreshInterval
	c.MaxDirectionChange = raw.MaxDirectionChange
	c.MaxDistanceFromCenterPoint = raw.MaxDistanceFromCenterPoint
	c.CenterPoint = raw.CenterPoint
	c.FPV = raw.FPV
	c.JointDirection = JointDirectionConfig{HopIntervalMS: 1500}
	if len(raw.JointDirection) > 0 {
		if err := json.Unmarshal(raw.JointDirection, &c.JointDirection); err != nil {
			return err
		}
	}
	c.OmnidirectionalDefense = OmnidirectionalDefenseConfig{}
	if err := decodeRenamedModule(raw.OmnidirectionalDefense, raw.LegacyOmnidirectionalDefense, &c.OmnidirectionalDefense); err != nil {
		return err
	}
	var directional *DirectionalDefenseConfig
	if err := decodeRenamedModule(raw.DirectionalDefense, raw.LegacyDirectionalDefense, &directional); err != nil {
		return err
	}
	if directional != nil {
		c.DirectionalDefense = *directional
	} else {
		c.DirectionalDefense = defaultDirectionalDefenseConfig(false)
	}
	c.DirectionalNarrowbandDefense = defaultDirectionalNarrowbandDefenseConfig()
	if err := decodeRenamedModule(raw.DirectionalNarrowbandDefense, raw.LegacyDirectionalNarrowbandDefense, &c.DirectionalNarrowbandDefense); err != nil {
		return err
	}
	c.PrecisionDF = defaultPrecisionDFConfig()
	if len(raw.PrecisionDF) > 0 {
		if err := json.Unmarshal(raw.PrecisionDF, &c.PrecisionDF); err != nil {
			return err
		}
	}

	if len(raw.Analysis) > 0 {
		if err := json.Unmarshal(raw.Analysis, &c.Analysis); err != nil {
			return err
		}
	}

	if len(raw.Detection) > 0 {
		if err := json.Unmarshal(raw.Detection, &c.Detection); err != nil {
			return err
		}
	}

	if len(raw.Detections) > 0 {
		c.Detections = make([]DetectionConfig, 0, len(raw.Detections))
		for _, rawDetection := range raw.Detections {
			var detection DetectionConfig
			if err := json.Unmarshal(rawDetection, &detection); err != nil {
				return err
			}
			c.Detections = append(c.Detections, detection)
		}
	}

	if raw.LegacyDroneCount != nil {
		legacyTotal := *raw.LegacyDroneCount + len(raw.PredefinedDrones)

		var analysisCount moduleCount
		if len(raw.Analysis) > 0 && json.Unmarshal(raw.Analysis, &analysisCount) == nil && analysisCount.DroneCount == nil {
			c.Analysis.DroneCount = legacyTotal
		}

		var detectionCount moduleCount
		if len(raw.Detection) > 0 && json.Unmarshal(raw.Detection, &detectionCount) == nil && detectionCount.DroneCount == nil {
			c.Detection.DroneCount = legacyTotal
		}
		for i, rawDetection := range raw.Detections {
			var detectionCount moduleCount
			if json.Unmarshal(rawDetection, &detectionCount) == nil && detectionCount.DroneCount == nil {
				c.Detections[i].DroneCount = legacyTotal
			}
		}
	}

	if len(raw.Detections) == 0 && len(raw.Detection) > 0 {
		c.Detections = []DetectionConfig{c.Detection}
	}
	if len(c.Detections) > 0 {
		c.Detection = c.Detections[0]
	}

	return nil
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	cfg := &Config{
		RandomDroneRefreshInterval: 1800,
		PredefinedDrones:           []PredefinedDrone{
			// {
			// 	Serial:   "Tm11AGd802DpIv",
			// 	Model:    "Autel_type2",
			// 	Freq:     708.64,
			// 	RSSI:     -76,
			// 	DroneGPS: GPS{Lat: 31.255322, Lng: 121.435805},
			// 	PilotGPS: GPS{Lat: 31.17249, Lng: 121.509564},
			// 	Type:     "RID",
			// },
			// {
			// 	Serial:   "Gl92rjO756XUcG",
			// 	Model:    "Lightbridge type2",
			// 	Freq:     1581.84,
			// 	RSSI:     -74,
			// 	DroneGPS: GPS{Lat: 31.178708, Lng: 121.465696},
			// 	PilotGPS: GPS{Lat: 31.220948, Lng: 121.480806},
			// 	Type:     "RID",
			// },
			// {
			// 	Serial:   "Ys39YBI809RrmD",
			// 	Model:    "PAL Analog",
			// 	Freq:     1732.28,
			// 	RSSI:     -76,
			// 	DroneGPS: GPS{Lat: 31.295621, Lng: 121.401178},
			// 	PilotGPS: GPS{Lat: 31.22873, Lng: 121.408957},
			// 	Type:     "RID",
			// },
			// {
			// 	Serial:   "1581F6A9B234C005DA2E",
			// 	Model:    "DJI Mini 3 Pro",
			// 	Freq:     2437.0,
			// 	RSSI:     -72,
			// 	DroneGPS: GPS{Lat: 31.2320, Lng: 121.4750},
			// 	PilotGPS: GPS{Lat: 31.2315, Lng: 121.4745},
			// 	Type:     "DID",
			// },
			// {
			// 	Serial:   "1581F7Z8C456D789EB3F",
			// 	Model:    "DJI_O3+",
			// 	Freq:     5800.0,
			// 	RSSI:     -78,
			// 	DroneGPS: GPS{Lat: 31.2380, Lng: 121.4820},
			// 	PilotGPS: GPS{Lat: 31.2375, Lng: 121.4815},
			// 	Type:     "DID",
			// },
			// {
			// 	Serial:   "WALK001XY",
			// 	Model:    "Walksnail",
			// 	Freq:     5658.0,
			// 	RSSI:     -68,
			// 	DroneGPS: GPS{Lat: 31.2260, Lng: 121.4700},
			// 	PilotGPS: GPS{Lat: 31.2255, Lng: 121.4695},
			// 	Type:     "AUTO",
			// },
			// {
			// 	Serial:   "1581F8M9N678P012QC4G",
			// 	Model:    "DJI_O4",
			// 	Freq:     5950.0,
			// 	RSSI:     -71,
			// 	DroneGPS: GPS{Lat: 31.2340, Lng: 121.4780},
			// 	PilotGPS: GPS{Lat: 31.2335, Lng: 121.4775},
			// 	Type:     "AUTO",
			// },
		},
		MaxDirectionChange:         120.0,
		MaxDistanceFromCenterPoint: 100.0,
		CenterPoint: GPS{
			Lat: 28.2378405,
			Lng: 117.1143221,
		},
		MinPushSpeed: 300,
		MaxPushSpeed: 1000,
		Analysis: AnalysisConfig{
			Enabled:                true,
			DeviceID:               "3000",
			DroneCount:             3,
			Transport:              AnalysisTransportTCPClient,
			Hosts:                  []string{"127.0.0.1"},
			ListenHost:             "127.0.0.1",
			Port:                   10002,
			EmptyPacketProbability: 10,
		},
		Detection: DetectionConfig{
			Enabled:           true,
			DeviceID:          2000,
			DroneCount:        3,
			Host:              "0.0.0.0",
			Port:              9024,
			HeartbeatInterval: 5,
		},
		Detections: []DetectionConfig{
			{
				Enabled:           true,
				DeviceID:          2000,
				DroneCount:        3,
				Host:              "0.0.0.0",
				Port:              9024,
				HeartbeatInterval: 5,
			},
			{
				Enabled:           true,
				DeviceID:          2001,
				DroneCount:        3,
				Host:              "0.0.0.0",
				Port:              9026,
				HeartbeatInterval: 5,
			},
			{
				Enabled:           true,
				DeviceID:          2002,
				DroneCount:        3,
				Host:              "0.0.0.0",
				Port:              9028,
				HeartbeatInterval: 5,
			},
		},
		FPV: BaseConfig{
			Enabled:  true,
			DeviceID: 2000,
			Hosts:    []string{"127.0.0.1"},
			Port:     10000,
		},
		OmnidirectionalDefense: OmnidirectionalDefenseConfig{
			Enabled:  true,
			DeviceID: 2345,
			Hosts:    []string{"127.0.0.1"},
			Port:     10003,
		},
		DirectionalDefense:           defaultDirectionalDefenseConfig(true),
		DirectionalNarrowbandDefense: defaultDirectionalNarrowbandDefenseConfig(),
		PrecisionDF:                  defaultPrecisionDFConfig(),
		JointDirection:               JointDirectionConfig{HopIntervalMS: 1500},
	}
	cfg.DirectionalNarrowbandDefense.Enabled = true
	cfg.PrecisionDF.Enabled = true
	NormalizeConfig(cfg)
	return cfg
}

func defaultDirectionalDefenseConfig(enabled bool) DirectionalDefenseConfig {
	return DirectionalDefenseConfig{
		Enabled:         enabled,
		Host:            "0.0.0.0",
		Port:            19000,
		ResponseDelayMS: 0,
	}
}

func defaultDirectionalNarrowbandDefenseConfig() DirectionalNarrowbandDefenseConfig {
	return DirectionalNarrowbandDefenseConfig{Host: "0.0.0.0", Port: 1030}
}

func defaultPrecisionDFConfig() PrecisionDFConfig {
	return PrecisionDFConfig{
		Host:        "0.0.0.0",
		CommandPort: 10087,
		DataPort:    10088,
		IntervalMS:  200,
		BearingDeg:  45,
		LevelDBUV:   65,
		Quality:     85,
	}
}

var globalConfig *Config

// SetGlobalConfig 直接设置全局配置（供外部调用，如 Wails UI）
func SetGlobalConfig(cfg *Config) {
	globalConfig = cfg
}

// LoadConfig 从文件加载配置
func LoadConfig(configPath string) (*Config, error) {
	// 如果配置文件不存在，创建默认配置文件
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		fmt.Printf("配置文件不存在，创建默认配置文件: %s\n", configPath)
		if err := createDefaultConfigFile(configPath); err != nil {
			return nil, fmt.Errorf("创建默认配置文件失败: %v", err)
		}
	}

	// 读取配置文件
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %v", err)
	}

	config := &Config{}
	if err := json.Unmarshal(data, config); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %v", err)
	}

	// 验证配置
	if err := ValidateConfig(config); err != nil {
		return nil, fmt.Errorf("配置验证失败: %v", err)
	}

	globalConfig = config
	return config, nil
}

// GetConfig 获取全局配置
func GetConfig() *Config {
	if globalConfig == nil {
		return DefaultConfig()
	}
	return globalConfig
}

// SaveConfig 保存配置到文件
func SaveConfig(config *Config, configPath string) error {
	if err := ValidateConfig(config); err != nil {
		return fmt.Errorf("配置验证失败: %v", err)
	}

	// 确保目录存在
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %v", err)
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %v", err)
	}

	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("写入配置文件失败: %v", err)
	}

	globalConfig = config
	return nil
}

// createDefaultConfigFile 创建默认配置文件
func createDefaultConfigFile(configPath string) error {
	defaultConfig := DefaultConfig()
	return SaveConfig(defaultConfig, configPath)
}

// validateConfig 验证配置
func validateConfig(config *Config) error {
	if config == nil {
		return fmt.Errorf("配置不能为空")
	}

	// 验证刷新间隔
	if config.RandomDroneRefreshInterval < 0 {
		return fmt.Errorf("随机无人机刷新间隔不能为负数")
	}

	// 验证最大方向变化
	if config.MaxDirectionChange < 0 || config.MaxDirectionChange > 360 {
		return fmt.Errorf("最大方向变化必须在0到360度之间")
	}

	// 验证最大距离中心点距离
	if config.MaxDistanceFromCenterPoint <= 0 {
		return fmt.Errorf("最大距离中心点距离必须大于0")
	}

	// 验证中心点坐标
	if config.CenterPoint.Lat < -90 || config.CenterPoint.Lat > 90 {
		return fmt.Errorf("中心点纬度必须在-90到90之间")
	}
	if config.CenterPoint.Lng < -180 || config.CenterPoint.Lng > 180 {
		return fmt.Errorf("中心点经度必须在-180到180之间")
	}

	// 验证推送速度
	if config.MinPushSpeed <= 0 {
		return fmt.Errorf("最小推送速度必须大于0")
	}
	if config.MaxPushSpeed <= 0 {
		return fmt.Errorf("最大推送速度必须大于0")
	}
	if config.MinPushSpeed > config.MaxPushSpeed {
		return fmt.Errorf("最小推送速度不能大于最大推送速度")
	}

	// 验证Analysis配置
	if err := validateAnalysisConfig(&config.Analysis); err != nil {
		return fmt.Errorf("analysis配置错误: %v", err)
	}

	// 验证Detection配置
	seenDetectionAddrs := make(map[string]int)
	for i := range config.Detections {
		if err := validateDetectionConfig(&config.Detections[i]); err != nil {
			return fmt.Errorf("detection[%d]配置错误: %v", i, err)
		}
		if !config.Detections[i].Enabled {
			continue
		}
		addr := fmt.Sprintf("%s:%d", config.Detections[i].Host, config.Detections[i].Port)
		if first, ok := seenDetectionAddrs[addr]; ok {
			return fmt.Errorf("detection[%d]与detection[%d]监听地址重复: %s", i, first, addr)
		}
		seenDetectionAddrs[addr] = i
	}

	if err := validateJointDirection(config); err != nil {
		return err
	}

	// 验证FPV配置
	if err := validateBaseConfig(&config.FPV, "FPV"); err != nil {
		return fmt.Errorf("FPV配置错误: %v", err)
	}

	// 验证全向防御配置
	if err := validateOmnidirectionalDefenseConfig(config.OmnidirectionalDefense); err != nil {
		return fmt.Errorf("全向防御模拟器配置错误: %v", err)
	}

	if err := validateDirectionalDefenseConfig(&config.DirectionalDefense); err != nil {
		return fmt.Errorf("定向防御模拟器配置错误: %v", err)
	}
	if err := validateDirectionalNarrowbandDefenseConfig(&config.DirectionalNarrowbandDefense); err != nil {
		return fmt.Errorf("定向窄带防御模拟器配置错误: %v", err)
	}
	if err := validatePrecisionDFConfig(&config.PrecisionDF); err != nil {
		return fmt.Errorf("精准测向模拟器配置错误: %v", err)
	}

	return nil
}

func validatePrecisionDFConfig(c *PrecisionDFConfig) error {
	if !c.Enabled {
		return nil
	}
	if c.Host == "" {
		return fmt.Errorf("监听地址不能为空")
	}
	if c.CommandPort < 1 || c.CommandPort > 65535 || c.DataPort < 1 || c.DataPort > 65535 || c.CommandPort == c.DataPort {
		return fmt.Errorf("指令与数据端口必须在1到65535之间且不能相同")
	}
	if c.IntervalMS < 20 || c.IntervalMS > 60000 {
		return fmt.Errorf("数据间隔必须在20到60000毫秒之间")
	}
	if math.IsNaN(c.BearingDeg) || math.IsInf(c.BearingDeg, 0) || (c.BearingDeg != -1 && (c.BearingDeg < 0 || c.BearingDeg >= 360)) {
		return fmt.Errorf("模拟方位必须为-1（无效角）或0到360度之间")
	}
	if math.IsNaN(c.CompassDeg) || math.IsInf(c.CompassDeg, 0) || c.CompassDeg < 0 || c.CompassDeg >= 360 {
		return fmt.Errorf("罗盘航向必须在0到360度之间")
	}
	if math.IsNaN(c.LevelDBUV) || math.IsInf(c.LevelDBUV, 0) || c.LevelDBUV < -100 || c.LevelDBUV > 200 {
		return fmt.Errorf("模拟电平必须在-100到200 dBμV之间")
	}
	if c.Quality < 0 || c.Quality > 100 {
		return fmt.Errorf("测向质量必须在0到100之间")
	}
	return nil
}

func validateDirectionalDefenseConfig(config *DirectionalDefenseConfig) error {
	if !config.Enabled {
		return nil
	}
	if config.Host == "" {
		return fmt.Errorf("监听地址不能为空")
	}
	if config.Port < 1 || config.Port > 65535 {
		return fmt.Errorf("监听端口必须在1到65535之间")
	}
	if config.ResponseDelayMS < 0 || config.ResponseDelayMS > 10000 {
		return fmt.Errorf("回执延迟必须在0到10000毫秒之间")
	}
	return nil
}

func validateDirectionalNarrowbandDefenseConfig(c *DirectionalNarrowbandDefenseConfig) error {
	if !c.Enabled {
		return nil
	}
	if c.Host == "" {
		return fmt.Errorf("监听地址不能为空")
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("监听端口必须在1到65535之间")
	}
	if c.ResponseDelayMS < 0 || c.ResponseDelayMS > 10000 {
		return fmt.Errorf("回执延迟必须在0到10000毫秒之间")
	}
	return nil
}

// validateBaseConfig 验证基础配置
func validateBaseConfig(config *BaseConfig, moduleName string) error {
	if !config.Enabled {
		return nil
	}

	if config.DeviceID <= 0 {
		return fmt.Errorf("%s模块设备ID必须大于0", moduleName)
	}

	if len(config.Hosts) == 0 {
		return fmt.Errorf("%s模块主机地址列表不能为空", moduleName)
	}

	for i, host := range config.Hosts {
		if host == "" {
			return fmt.Errorf("%s模块第%d个主机地址不能为空", moduleName, i+1)
		}
	}

	if config.Port <= 0 || config.Port > 65535 {
		return fmt.Errorf("%s模块端口必须在1-65535范围内", moduleName)
	}

	return nil
}

// validateAnalysisConfig 验证分析模块配置
func validateAnalysisConfig(config *AnalysisConfig) error {
	if !config.Enabled {
		return nil
	}

	if config.DroneCount < 0 {
		return fmt.Errorf("Analysis模块无人机数量不能为负数")
	}

	if _, err := config.DeviceIDs(); err != nil {
		return err
	}

	switch config.Transport {
	case AnalysisTransportTCPClient:
		if len(config.Hosts) == 0 {
			return fmt.Errorf("Analysis模块至少需要配置一个主机地址")
		}
	case AnalysisTransportUDPServer:
	default:
		return fmt.Errorf("Analysis模块传输方式无效: %s", config.Transport)
	}

	if config.Port <= 0 || config.Port > 65535 {
		return fmt.Errorf("Analysis模块端口必须在1-65535范围内")
	}

	if config.EmptyPacketProbability < 0 || config.EmptyPacketProbability > 100 {
		return fmt.Errorf("Analysis模块空包概率必须在0-100范围内")
	}

	return nil
}

// validateDetectionConfig 验证侦测模块配置
func validateDetectionConfig(config *DetectionConfig) error {
	if !config.Enabled {
		return nil
	}

	if config.DroneCount < 0 {
		return fmt.Errorf("Detection模块无人机数量不能为负数")
	}

	if config.DeviceID <= 0 {
		return fmt.Errorf("Detection模块设备ID必须大于0")
	}

	if config.Host == "" {
		return fmt.Errorf("Detection模块主机地址不能为空")
	}

	if config.Port <= 0 || config.Port > 65535 {
		return fmt.Errorf("Detection模块端口必须在1-65535范围内")
	}

	if config.HeartbeatInterval <= 0 {
		return fmt.Errorf("心跳间隔必须大于0秒")
	}

	return nil
}
