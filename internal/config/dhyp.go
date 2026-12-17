package config

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultDHYPPort    = 9098
	DHYPProtocolModern = "modern"
	DHYPProtocolLegacy = "legacy"
)

// DHYPConfig describes a simulated navigation deception device. Position and
// altitude are retained for older scenes and resolved from GPS at startup.
type DHYPConfig struct {
	Enabled  bool    `json:"enabled"`
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	SourceIP string  `json:"source_ip"`
	DeviceID string  `json:"device_id"`
	Protocol string  `json:"protocol"`
	Position *GPS    `json:"position,omitempty"`
	Altitude float64 `json:"altitude"`
}

func defaultDHYPConfig(enabled bool) DHYPConfig {
	return DHYPConfig{
		Enabled:  enabled,
		Host:     "127.0.0.1",
		Port:     DefaultDHYPPort,
		DeviceID: "DHYP-001",
		Protocol: DHYPProtocolModern,
	}
}

func (d *DHYPConfig) normalize() {
	d.Host = strings.TrimSpace(d.Host)
	d.SourceIP = strings.TrimSpace(d.SourceIP)
	d.DeviceID = strings.TrimSpace(d.DeviceID)
	d.Protocol = strings.TrimSpace(d.Protocol)
	if d.Protocol == "" {
		d.Protocol = DHYPProtocolModern
	}
}

func (c *Config) resolvedDHYP() DHYPConfig {
	d := c.DHYP
	d.Position = c.stationPosition()
	d.Altitude = c.GPS.Altitude
	return d
}

func (d DHYPConfig) validate() error {
	if !validGPSHost(d.Host) {
		return invalid("dhyp", "诱骗平台地址无效")
	}
	if d.Port < 1 || d.Port > 65535 {
		return invalid("dhyp", "诱骗端口必须在 1 到 65535 之间")
	}
	if d.SourceIP != "" && !usableIPv4(d.SourceIP) {
		return invalid("dhyp", "诱骗本机 IP 无效")
	}
	if len(d.DeviceID) == 0 || len(d.DeviceID) > 31 {
		return invalid("dhyp", "诱骗设备 ID 长度必须为 1 到 31 字节")
	}
	// The platform matches the ID in compact JSON. It must survive encoding
	// without escaping or splitting the comma-separated fields.
	if !utf8.ValidString(d.DeviceID) || strings.ContainsAny(d.DeviceID, ",\"\\<>&\u2028\u2029") ||
		strings.IndexFunc(d.DeviceID, unicode.IsControl) != -1 {
		return invalid("dhyp", "诱骗设备 ID 不能包含英文逗号、双引号、反斜线、<、>、& 或控制字符")
	}
	if d.Protocol != DHYPProtocolModern && d.Protocol != DHYPProtocolLegacy {
		return invalid("dhyp", "诱骗协议无效")
	}
	if !d.Position.validCoordinates() {
		return invalid("station", "诱骗设备坐标无效")
	}
	if math.IsNaN(d.Altitude) || math.IsInf(d.Altitude, 0) {
		return invalid("station", "诱骗设备海拔无效")
	}
	return nil
}
