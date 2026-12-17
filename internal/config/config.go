package config

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"virtual-device-ui/internal/simlog"
)

type GPS struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// PredefinedDrone 预定义无人机配置
type PredefinedDrone struct {
	Serial       string  `json:"serial"`                  // 无人机序列号
	Model        string  `json:"model"`                   // 解析产品型号
	SignalType   string  `json:"signal_type,omitempty"`   // 侦测信号类型
	BandwidthMHz int     `json:"bandwidth_mhz,omitempty"` // 侦测模拟带宽，0 表示自动
	Freq         float64 `json:"freq"`                    // 频率
	RSSI         int     `json:"rssi"`                    // 信号强度
	DroneGPS     GPS     `json:"drone_gps"`               // 无人机GPS坐标
	PilotGPS     GPS     `json:"pilot_gps"`               // 飞手GPS坐标
	Type         string  `json:"type"`                    // 类型: "DID" 或 "RID" 或 "AUTO"(自动)
}

// AnalysisConfigPushType 分析配置推送类型
type AnalysisConfigPushType string

const (
	AnalysisTransportTCPClient = "tcp_client"
	AnalysisTransportUDPServer = "udp_server"
)

// DefaultRebootOfflineSeconds is the default time a simulated module stays offline during reboot.
const DefaultRebootOfflineSeconds = 45

const (
	DefaultFPVRTSPHost = "127.0.0.1"
	DefaultFPVRTSPPort = 554
	DefaultFPVPreset   = "coast"
)

func ValidateFPVPreset(preset string) error {
	switch preset {
	case DefaultFPVPreset, "forest", "ridge", "vineyard":
		return nil
	default:
		return invalid("fpv", "FPV 视频预设无效")
	}
}

// BaseConfig 基础配置（用于FPV模块）
type BaseConfig struct {
	Enabled     bool     `json:"enabled"`      // 是否启用模块
	DeviceID    int      `json:"deviceID"`     // 设备ID
	Hosts       []string `json:"hosts"`        // 多个服务器地址
	Port        int      `json:"port"`         // 平台告警端口
	RTSPEnabled bool     `json:"rtsp_enabled"` // 是否开启视频流
	RTSPHost    string   `json:"rtsp_host"`    // 本机 RTSP 监听 IP，与平台告警地址独立
	RTSPPort    int      `json:"rtsp_port"`    // 本机 RTSP 监听端口
	VideoPreset string   `json:"video_preset"` // 内置实拍画面
	VideoFile   string   `json:"video_file"`   // 本地视频路径，留空使用内置实拍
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
	// Older FPV scenes have no RTSP fields. Preserve explicit opt-outs on reload.
	type rawBaseConfig BaseConfig
	raw := rawBaseConfig{
		Enabled: true, RTSPEnabled: true, RTSPHost: DefaultFPVRTSPHost,
		RTSPPort: DefaultFPVRTSPPort, VideoPreset: DefaultFPVPreset,
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*c = BaseConfig(raw)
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
	DetectionDisabled            bool                               `json:"detection_disabled,omitempty"` // 暂停整组，保留各设备的启用状态
	DetectionTargets             *TargetSettings                    `json:"detection_targets,omitempty"`
	AnalysisTargets              *TargetSettings                    `json:"analysis_targets,omitempty"`
	MinPushSpeed                 int                                `json:"min_push_speed"`                 // 全局最小推送间隔（毫秒）
	MaxPushSpeed                 int                                `json:"max_push_speed"`                 // 全局最大推送间隔（毫秒）
	PredefinedDrones             []PredefinedDrone                  `json:"predefined_drones"`              // 预定义的无人机列表（与模块内drone_count可同时使用）
	RandomDroneRefreshInterval   int                                `json:"random_drone_refresh_interval"`  // 随机无人机刷新间隔（秒），0表示不刷新
	MaxDirectionChange           float64                            `json:"max_direction_change"`           // 最大方向变化，单位度
	MaxDistanceFromCenterPoint   float64                            `json:"max_distance_from_center_point"` // 最大距离中心点距离，单位米
	CenterPoint                  GPS                                `json:"center_point"`                   // 中心点
	Analysis                     AnalysisConfig                     `json:"analysis"`                       // 解析模块配置
	GPS                          GPSConfig                          `json:"gps"`                            // 固定站点定位
	DHYP                         DHYPConfig                         `json:"dhyp"`                           // 导航诱骗模拟器配置
	Detection                    DetectionConfig                    `json:"detection"`                      // 侦测模块配置
	Detections                   []DetectionConfig                  `json:"detections"`                     // 多侦测模块配置
	JointDirection               JointDirectionConfig               `json:"joint_direction"`                // 联合测向共享侦测目标
	FPV                          BaseConfig                         `json:"fpv"`                            // FPV模块配置
	OmnidirectionalDefense       OmnidirectionalDefenseConfig       `json:"omnidirectional_defense"`        // 全向防御模块配置
	DirectionalDefense           DirectionalDefenseConfig           `json:"directional_defense"`            // 定向防御设备模拟器配置
	DirectionalNarrowbandDefense DirectionalNarrowbandDefenseConfig `json:"directional_narrowband_defense"` // 定向窄带防御继电器模拟器配置
	PrecisionDF                  PrecisionDFConfig                  `json:"precision_df"`                   // 精准测向接收机模拟器配置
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
	cfg.GPS.Host = strings.TrimSpace(cfg.GPS.Host)
	cfg.GPS.SourceIP = strings.TrimSpace(cfg.GPS.SourceIP)
	cfg.DHYP.normalize()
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
	cfg.FPV.RTSPHost = strings.TrimSpace(cfg.FPV.RTSPHost)
	if cfg.FPV.VideoPreset == "" {
		cfg.FPV.VideoPreset = DefaultFPVPreset
	}
	cfg.OmnidirectionalDefense.normalize()
	cfg.DirectionalDefense.Host = strings.TrimSpace(cfg.DirectionalDefense.Host)
	cfg.DirectionalNarrowbandDefense.Host = strings.TrimSpace(cfg.DirectionalNarrowbandDefense.Host)
	cfg.PrecisionDF.Host = strings.TrimSpace(cfg.PrecisionDF.Host)

	if len(cfg.Detections) == 0 {
		cfg.Detections = []DetectionConfig{cfg.Detection}
	} else {
		for i := range cfg.Detections {
			normalizeDetectionConfig(&cfg.Detections[i])
		}
		cfg.Detection = cfg.Detections[0]
	}

	cfg.PredefinedDrones = normalizeDrones(cfg.PredefinedDrones)
	for _, profile := range []*TargetSettings{cfg.DetectionTargets, cfg.AnalysisTargets} {
		if profile != nil {
			profile.PredefinedDrones = normalizeDrones(profile.PredefinedDrones)
		}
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
		TargetSettings
		DetectionDisabled                  bool              `json:"detection_disabled"`
		DetectionTargets                   *TargetSettings   `json:"detection_targets"`
		AnalysisTargets                    *TargetSettings   `json:"analysis_targets"`
		LegacyDroneCount                   *int              `json:"drone_count"`
		Analysis                           json.RawMessage   `json:"analysis"`
		GPS                                GPSConfig         `json:"gps"`
		DHYP                               DHYPConfig        `json:"dhyp"`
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
	// Modules added after a scene was saved stay disabled until explicitly enabled.
	raw.GPS.Port = DefaultGPSPort
	raw.DHYP = defaultDHYPConfig(false)
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	*c = Config{
		DetectionDisabled: raw.DetectionDisabled,
		DetectionTargets:  raw.DetectionTargets,
		AnalysisTargets:   raw.AnalysisTargets,
		GPS:               raw.GPS,
		DHYP:              raw.DHYP,
		FPV:               raw.FPV,
		JointDirection:    JointDirectionConfig{HopIntervalMS: 1500},
	}
	c.setTargets(raw.TargetSettings)
	if len(raw.JointDirection) > 0 {
		if err := json.Unmarshal(raw.JointDirection, &c.JointDirection); err != nil {
			return err
		}
	}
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
		MaxDirectionChange:         120.0,
		MaxDistanceFromCenterPoint: 100.0,
		CenterPoint: GPS{
			Lat: 28.2378405,
			Lng: 117.1143221,
		},
		MinPushSpeed: 300,
		MaxPushSpeed: 1000,
		GPS:          GPSConfig{Enabled: true, Port: DefaultGPSPort},
		DHYP:         defaultDHYPConfig(true),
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
		FPV: BaseConfig{
			Enabled:     true,
			DeviceID:    2000,
			Hosts:       []string{"127.0.0.1"},
			Port:        10000,
			RTSPEnabled: true,
			RTSPHost:    DefaultFPVRTSPHost,
			RTSPPort:    DefaultFPVRTSPPort,
			VideoPreset: DefaultFPVPreset,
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

// LoadConfig 从文件加载配置
func LoadConfig(configPath string) (*Config, error) {
	// 如果配置文件不存在，创建默认配置文件
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if err := createDefaultConfigFile(configPath); err != nil {
			return nil, fmt.Errorf("创建默认配置文件失败: %v", err)
		}
		simlog.New("config", "配置").Info("已创建默认配置", "path", configPath)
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

	return config, nil
}

// MarshalScene keeps the legacy target list usable by older readers without
// persisting a third, stale copy of deleted targets. Only a fully migrated
// scene can stop using the root list as a fallback for the missing profile.
// Take a value copy so saving does not change the editor or running sessions.
func MarshalScene(cfg Config) ([]byte, error) {
	if cfg.DetectionTargets != nil && cfg.AnalysisTargets != nil {
		cfg.PredefinedDrones = cfg.DetectionTargets.PredefinedDrones
	}
	return json.MarshalIndent(cfg, "", "  ")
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

	data, err := MarshalScene(*config)
	if err != nil {
		return fmt.Errorf("序列化配置失败: %v", err)
	}

	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("写入配置文件失败: %v", err)
	}

	return nil
}

// createDefaultConfigFile 创建默认配置文件
func createDefaultConfigFile(configPath string) error {
	defaultConfig := DefaultConfig()
	return SaveConfig(defaultConfig, configPath)
}

// Wails sends the JSON representation of a returned error as Error.cause.
// Keep the editor section separate from the message shown in logs and details.
type validationError struct {
	Section string `json:"section"`
	err     error
}

func (e *validationError) Error() string { return e.err.Error() }
func (e *validationError) Unwrap() error { return e.err }

func invalid(section, format string, args ...any) error {
	return &validationError{Section: section, err: fmt.Errorf(format, args...)}
}

// validateConfig 验证配置
func validateConfig(config *Config) error {
	if config == nil {
		return fmt.Errorf("配置不能为空")
	}

	// A migrated scene can have inactive legacy settings. Validate only the
	// values actually used by an enabled module or its legacy fallback.
	root := config.targets()
	if config.FPV.Enabled || config.OmnidirectionalDefense.Enabled {
		if err := root.validateTiming(); err != nil {
			return invalid("timing", "%w", err)
		}
	}
	if (config.PrecisionDF.Enabled || config.Analysis.Enabled || Enabled(config, "detection")) && !config.stationPosition().validCoordinates() {
		return invalid("station", "GPS 站点坐标无效")
	}
	if err := validateDetectionGroup(config); err != nil {
		return err
	}
	if config.Analysis.Enabled {
		targets := config.AnalysisTargets
		if targets == nil {
			targets = &root
		}
		if err := targets.validate(true); err != nil {
			return invalid("analysis_targets", "解析目标配置错误: %w", err)
		}
	}

	// 验证Analysis配置
	if err := validateAnalysisConfig(&config.Analysis); err != nil {
		return invalid("analysis", "analysis配置错误: %w", err)
	}
	if config.GPS.Enabled {
		if err := config.resolvedGPS().validate(); err != nil {
			return err
		}
	}
	if config.DHYP.Enabled {
		if err := config.resolvedDHYP().validate(); err != nil {
			return err
		}
	}

	// 验证FPV配置
	if err := validateBaseConfig(&config.FPV, "FPV"); err != nil {
		return invalid("fpv", "FPV配置错误: %w", err)
	}
	if fpv := config.FPV; fpv.Enabled && fpv.RTSPEnabled {
		if fpv.RTSPHost != "0.0.0.0" && !usableIPv4(fpv.RTSPHost) {
			return invalid("fpv", "FPV RTSP 监听 IP 无效")
		}
		if fpv.RTSPPort < 1 || fpv.RTSPPort > 65535 {
			return invalid("fpv", "FPV RTSP 端口必须在1-65535范围内")
		}
		if fpv.VideoFile == "" {
			if err := ValidateFPVPreset(fpv.VideoPreset); err != nil {
				return err
			}
		}
	}

	// 验证全向防御配置
	if err := validateOmnidirectionalDefenseConfig(config.OmnidirectionalDefense); err != nil {
		return invalid("omnidirectional_defense", "全向防御模拟器配置错误: %w", err)
	}

	if err := validateDirectionalDefenseConfig(&config.DirectionalDefense); err != nil {
		return invalid("directional_defense", "定向防御模拟器配置错误: %w", err)
	}
	if err := validateDirectionalNarrowbandDefenseConfig(&config.DirectionalNarrowbandDefense); err != nil {
		return invalid("directional_narrowband_defense", "定向窄带防御模拟器配置错误: %w", err)
	}
	// The receiver's binary GNSS frame encodes altitude as a 32-bit float.
	if config.PrecisionDF.Enabled && (math.IsNaN(config.GPS.Altitude) || math.Abs(config.GPS.Altitude) > math.MaxFloat32) {
		return invalid("station", "GPS 海拔超出精准测向上报范围")
	}
	if err := validatePrecisionDFConfig(&config.PrecisionDF); err != nil {
		return invalid("precision_df", "精准测向模拟器配置错误: %w", err)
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

func validateDetectionGroup(cfg *Config) error {
	if !Enabled(cfg, "detection") {
		return nil
	}
	targets := cfg.targets()
	if cfg.DetectionTargets != nil {
		targets = *cfg.DetectionTargets
	}
	if err := targets.validate(false); err != nil {
		return invalid("detection_targets", "侦测目标配置错误: %w", err)
	}
	for i, drone := range targets.PredefinedDrones {
		if !validBandwidth(drone.BandwidthMHz) {
			return invalid("detection_targets", "侦测目标 %d 的带宽只能设为自动、5、10、20 或 40 MHz", i+1)
		}
	}
	seen := make(map[string]int)
	for i := range cfg.Detections {
		device := &cfg.Detections[i]
		if !device.Enabled {
			continue
		}
		if err := validateDetectionConfig(device); err != nil {
			return invalid("detection", "detection[%d]配置错误: %w", i, err)
		}
		addr := fmt.Sprintf("%s:%d", device.Host, device.Port)
		if first, ok := seen[addr]; ok {
			return invalid("detection", "detection[%d]与detection[%d]监听地址重复: %s", i, first, addr)
		}
		seen[addr] = i
	}
	if err := validateJointDirection(cfg); err != nil {
		return invalid("detection", "%w", err)
	}
	return nil
}

// validateDetectionConfig 验证侦测模块配置
func validateDetectionConfig(config *DetectionConfig) error {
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
	if int64(config.HeartbeatInterval) > maxTimerSeconds {
		return fmt.Errorf("心跳间隔过长")
	}

	return nil
}
