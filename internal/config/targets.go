package config

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Timer conversions must not wrap a large positive value into a negative
// duration. Compare before multiplying by time.Second or time.Millisecond.
const (
	maxTimerSeconds = math.MaxInt64 / int64(time.Second)
	maxTimerMillis  = math.MaxInt64 / int64(time.Millisecond)
)

// TargetSettings belongs to one simulation. Legacy scenes store these fields at
// the top level, where they still supply defaults for the other simulators.
type TargetSettings struct {
	MinPushSpeed               int               `json:"min_push_speed"`
	MaxPushSpeed               int               `json:"max_push_speed"`
	PredefinedDrones           []PredefinedDrone `json:"predefined_drones"`
	RandomDroneRefreshInterval int               `json:"random_drone_refresh_interval"`
	MaxDirectionChange         float64           `json:"max_direction_change"`
	MaxDistanceFromCenterPoint float64           `json:"max_distance_from_center_point"`
	CenterPoint                GPS               `json:"center_point"`
}

// EnsureTargetProfiles materializes independent editor defaults when opening a
// legacy scene. Repeated calls must not reset a profile the user has edited.
func EnsureTargetProfiles(cfg *Config) {
	if cfg == nil {
		return
	}
	legacy := cfg.targets()
	if cfg.DetectionTargets == nil {
		cfg.DetectionTargets = legacy.clone()
	}
	if cfg.AnalysisTargets == nil {
		cfg.AnalysisTargets = legacy.clone()
	}
}

func (s *TargetSettings) clone() *TargetSettings {
	if s == nil {
		return nil
	}
	copy := *s
	copy.PredefinedDrones = slices.Clone(s.PredefinedDrones)
	return &copy
}

func (c *Config) targets() TargetSettings {
	return TargetSettings{
		MinPushSpeed:               c.MinPushSpeed,
		MaxPushSpeed:               c.MaxPushSpeed,
		PredefinedDrones:           c.PredefinedDrones,
		RandomDroneRefreshInterval: c.RandomDroneRefreshInterval,
		MaxDirectionChange:         c.MaxDirectionChange,
		MaxDistanceFromCenterPoint: c.MaxDistanceFromCenterPoint,
		CenterPoint:                c.CenterPoint,
	}
}

func (c *Config) setTargets(s TargetSettings) {
	c.MinPushSpeed = s.MinPushSpeed
	c.MaxPushSpeed = s.MaxPushSpeed
	c.PredefinedDrones = s.PredefinedDrones
	c.RandomDroneRefreshInterval = s.RandomDroneRefreshInterval
	c.MaxDirectionChange = s.MaxDirectionChange
	c.MaxDistanceFromCenterPoint = s.MaxDistanceFromCenterPoint
	c.CenterPoint = s.CenterPoint
}

func normalizeDrones(drones []PredefinedDrone) []PredefinedDrone {
	if len(drones) == 0 {
		return nil
	}
	for i := range drones {
		drones[i].Serial = strings.TrimSpace(drones[i].Serial)
		// Keep unsafe input visible to validation, even at the edges of a label.
		signal, model := drones[i].TargetLabels()
		if safeTargetLabel(drones[i].SignalType) {
			drones[i].SignalType = signal
		}
		if safeTargetLabel(drones[i].Model) {
			drones[i].Model = model
		}
		drones[i].Type = normalizeDroneType(drones[i].Type)
	}
	return drones
}

func (s TargetSettings) validateTiming() error {
	switch {
	case s.MinPushSpeed <= 0:
		return fmt.Errorf("最小推送速度必须大于0")
	case s.MaxPushSpeed <= 0:
		return fmt.Errorf("最大推送速度必须大于0")
	case int64(s.MaxPushSpeed) > maxTimerMillis:
		return fmt.Errorf("最大推送间隔过长")
	case s.MinPushSpeed > s.MaxPushSpeed:
		return fmt.Errorf("最小推送速度不能大于最大推送速度")
	}
	return nil
}

func (s TargetSettings) validateCenter() error {
	switch {
	case math.IsNaN(s.CenterPoint.Lat) || s.CenterPoint.Lat < -90 || s.CenterPoint.Lat > 90:
		return fmt.Errorf("中心点纬度必须在-90到90之间")
	case math.IsNaN(s.CenterPoint.Lng) || s.CenterPoint.Lng < -180 || s.CenterPoint.Lng > 180:
		return fmt.Errorf("中心点经度必须在-180到180之间")
	}
	return nil
}

// Detection consumes only the timing and signal fields of legacy presets.
func (s TargetSettings) validate(includeFlight bool) error {
	if err := s.validateTiming(); err != nil {
		return err
	}
	switch {
	case s.RandomDroneRefreshInterval < 0:
		return fmt.Errorf("随机无人机刷新间隔不能为负数")
	case int64(s.RandomDroneRefreshInterval) > maxTimerSeconds:
		return fmt.Errorf("随机无人机刷新间隔过长")
	}
	for i, drone := range s.PredefinedDrones {
		if !safeTargetLabel(drone.SignalType) || !safeTargetLabel(drone.Model) {
			return fmt.Errorf("目标 %d 的信号类型或机型不能包含逗号、等号或控制字符", i+1)
		}
	}
	if !includeFlight {
		return nil
	}
	switch {
	case math.IsNaN(s.MaxDirectionChange) || s.MaxDirectionChange < 0 || s.MaxDirectionChange > 360:
		return fmt.Errorf("最大方向变化必须在0到360度之间")
	case math.IsNaN(s.MaxDistanceFromCenterPoint) || math.IsInf(s.MaxDistanceFromCenterPoint, 0) || s.MaxDistanceFromCenterPoint <= 0:
		return fmt.Errorf("最大距离中心点距离必须大于0")
	}
	return s.validateCenter()
}
