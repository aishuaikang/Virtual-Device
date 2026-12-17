package config

import (
	"math"
	"net/netip"
	"strings"
)

const DefaultGPSPort = 10001

// GPSConfig holds the scene's shared station. Enabled controls GPS reporting
// only. Empty host and source addresses retain their automatic behavior.
type GPSConfig struct {
	Enabled  bool    `json:"enabled"`
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	SourceIP string  `json:"source_ip"`
	Position *GPS    `json:"position,omitempty"`
	Altitude float64 `json:"altitude"`
}

// Resolve only when taking a module snapshot. A UDP listener is not a platform
// address, and an inactive analysis draft must not redirect the GPS connection.
func (c *Config) resolvedGPS() GPSConfig {
	g := c.GPS
	g.Host = strings.TrimSpace(g.Host)
	g.SourceIP = strings.TrimSpace(g.SourceIP)
	if g.Host == "" {
		g.Host = "127.0.0.1"
		if c.Analysis.Enabled && c.Analysis.Transport != AnalysisTransportUDPServer {
			for _, host := range c.Analysis.Hosts {
				if host = strings.TrimSpace(host); host != "" {
					g.Host = host
					break
				}
			}
		}
	}
	g.Position = c.stationPosition()
	return g
}

// EnsureStationPosition pins a legacy scene's automatic GPS fix in the editor.
// Changing which modules are enabled must never move the station.
func EnsureStationPosition(cfg *Config) {
	if cfg != nil && cfg.GPS.Position == nil {
		cfg.GPS.Position = cfg.stationPosition()
	}
}

func (c *Config) stationPosition() *GPS {
	if c.GPS.Position != nil {
		return c.GPS.Position
	}
	// Older scenes used the active analysis center, then the scene center.
	// Copy the fallback so edits cannot overwrite a saved legacy setting.
	center := c.CenterPoint
	if c.Analysis.Enabled && c.AnalysisTargets != nil {
		center = c.AnalysisTargets.CenterPoint
	}
	return &center
}

func (p *GPS) validCoordinates() bool {
	return p != nil && math.Abs(p.Lat) <= 90 && math.Abs(p.Lng) <= 180
}

func (g GPSConfig) validate() error {
	if !validGPSHost(g.Host) {
		return invalid("gps", "GPS 平台地址无效")
	}
	if g.Port < 1 || g.Port > 65535 {
		return invalid("gps", "GPS 端口必须在 1 到 65535 之间")
	}
	if g.SourceIP != "" && !usableIPv4(g.SourceIP) {
		return invalid("gps", "GPS 本机 IP 无效")
	}
	p := g.Position
	if !p.validCoordinates() {
		return invalid("station", "GPS 站点坐标无效")
	}
	// The platform excludes fixes on either zero axis or within 0.1° of
	// the origin. Apply that rule at the transmitted precision (µmin).
	lat := math.Round(math.Abs(p.Lat) * 60 * 1e6)
	lng := math.Round(math.Abs(p.Lng) * 60 * 1e6)
	if lat == 0 || lng == 0 || (lat < 6e6 && lng < 6e6) {
		return invalid("station", "GPS 站点坐标无效")
	}
	if math.IsNaN(g.Altitude) || math.IsInf(g.Altitude, 0) {
		return invalid("station", "GPS 海拔无效")
	}
	return nil
}

func usableIPv4(value string) bool {
	ip, err := netip.ParseAddr(value)
	return err == nil && ip.Is4() && (ip.IsLoopback() || ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast())
}

func validGPSHost(host string) bool {
	// The platform looks up a station by an IPv4 string. Let the TCP dialer
	// resolve hostnames so saving a scene also works without a network.
	if strings.Trim(host, "0123456789.") == "" {
		return usableIPv4(host)
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}
