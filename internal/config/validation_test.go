package config

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestValidationErrorSections(t *testing.T) {
	for _, tc := range []struct {
		module  string
		section string
		message string
		edit    func(*Config)
	}{
		{"detection", "detection", "detection[0]", func(c *Config) { c.Detections[0].Host = "" }},
		{"detection", "detection", "监听地址重复", func(c *Config) {
			c.Detections = append(c.Detections, c.Detections[0])
		}},
		{"detection", "detection", "联合测向", func(c *Config) { c.JointDirection.Enabled = true }},
		{"detection", "detection_targets", "侦测目标", func(c *Config) { c.DetectionTargets.MinPushSpeed = 0 }},
		{"detection", "detection_targets", "带宽", func(c *Config) {
			c.DetectionTargets.PredefinedDrones = []PredefinedDrone{{BandwidthMHz: 3}}
		}},
		{"analysis", "analysis", "analysis配置错误", func(c *Config) { c.Analysis.Hosts = nil }},
		{"analysis", "analysis_targets", "解析目标配置错误", func(c *Config) { c.AnalysisTargets.MinPushSpeed = 0 }},
		{"gps", "gps", "GPS 本机 IP", func(c *Config) { c.GPS.SourceIP = "0.0.0.0" }},
		{"dhyp", "dhyp", "诱骗设备 ID", func(c *Config) { c.DHYP.DeviceID = "" }},
		{"fpv", "fpv", "FPV配置错误", func(c *Config) { c.FPV.Hosts = nil }},
		{"fpv", "fpv", "FPV RTSP 监听 IP", func(c *Config) { c.FPV.RTSPHost = "" }},
		{"fpv", "fpv", "FPV RTSP", func(c *Config) { c.FPV.RTSPPort = 0 }},
		{"fpv", "fpv", "FPV 视频预设", func(c *Config) { c.FPV.VideoPreset = "unknown" }},
		{"omnidirectional_defense", "omnidirectional_defense", "全向防御", func(c *Config) { c.OmnidirectionalDefense.Port = 0 }},
		{"directional_defense", "directional_defense", "定向防御", func(c *Config) { c.DirectionalDefense.Port = 0 }},
		{"directional_narrowband_defense", "directional_narrowband_defense", "定向窄带防御", func(c *Config) { c.DirectionalNarrowbandDefense.Port = 0 }},
		{"precision_df", "precision_df", "精准测向", func(c *Config) { c.PrecisionDF.CommandPort = c.PrecisionDF.DataPort }},
		{"gps", "station", "GPS 站点坐标", func(c *Config) { c.GPS.Position = &GPS{Lng: 120} }},
		{"dhyp", "station", "诱骗设备海拔", func(c *Config) {
			c.GPS.Enabled = false
			c.GPS.Altitude = math.Inf(1)
		}},
		{"analysis", "station", "GPS 站点坐标", func(c *Config) { c.GPS.Position = &GPS{Lat: 95} }},
		{"detection", "station", "GPS 站点坐标", func(c *Config) { c.GPS.Position = &GPS{Lng: -181} }},
		{"precision_df", "station", "GPS 海拔超出", func(c *Config) { c.GPS.Altitude = math.MaxFloat64 }},
		{"fpv", "timing", "最小推送速度", func(c *Config) { c.MinPushSpeed = 0 }},
		{"omnidirectional_defense", "timing", "最大推送速度", func(c *Config) { c.MaxPushSpeed = 0 }},
	} {
		t.Run(tc.module+"/"+tc.message, func(t *testing.T) {
			cfg := DefaultConfig()
			EnsureTargetProfiles(cfg)
			tc.edit(cfg)
			check := func(err error) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), tc.message) || errors.Unwrap(err) == nil {
					t.Fatalf("missing validation detail %q or underlying cause: %v", tc.message, err)
				}
				// Wails marshals the error interface into the JavaScript error's cause.
				data, marshalErr := json.Marshal(&err)
				if marshalErr != nil || string(data) != `{"section":"`+tc.section+`"}` {
					t.Fatalf("section for %v: got %s, want %q (marshal error: %v)", err, data, tc.section, marshalErr)
				}
			}
			check(ValidateConfig(cfg))
			_, err := ForModule(cfg, tc.module)
			check(err)
		})
	}
}
