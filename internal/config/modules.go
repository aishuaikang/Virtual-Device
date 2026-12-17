package config

import "slices"

// Clone detaches every mutable part of a draft without validating or normalizing
// it. This also preserves incomplete values while a field is being edited.
func Clone(cfg *Config) *Config {
	if cfg == nil {
		return nil
	}
	c := *cfg
	c.PredefinedDrones = slices.Clone(cfg.PredefinedDrones)
	c.DetectionTargets = cfg.DetectionTargets.clone()
	c.AnalysisTargets = cfg.AnalysisTargets.clone()
	c.Detections = slices.Clone(cfg.Detections)
	c.Analysis.Hosts = slices.Clone(cfg.Analysis.Hosts)
	if cfg.GPS.Position != nil {
		position := *cfg.GPS.Position
		c.GPS.Position = &position
	}
	if cfg.DHYP.Position != nil {
		position := *cfg.DHYP.Position
		c.DHYP.Position = &position
	}
	c.FPV.Hosts = slices.Clone(cfg.FPV.Hosts)
	c.OmnidirectionalDefense.Hosts = slices.Clone(cfg.OmnidirectionalDefense.Hosts)
	c.JointDirection.Targets = slices.Clone(cfg.JointDirection.Targets)
	for i := range c.JointDirection.Targets {
		target := &c.JointDirection.Targets[i]
		target.Frequencies = slices.Clone(target.Frequencies)
		target.Faces = slices.Clone(target.Faces)
	}
	return &c
}

// Enabled checks the group switch separately from the device list. A legacy
// scene without the switch uses the individual devices as before.
func Enabled(cfg *Config, id string) bool {
	if cfg == nil {
		return false
	}
	switch id {
	case "detection":
		if cfg.DetectionDisabled {
			return false
		}
		if len(cfg.Detections) == 0 {
			return cfg.Detection.Enabled
		}
		return slices.ContainsFunc(cfg.Detections, func(d DetectionConfig) bool { return d.Enabled })
	case "analysis":
		return cfg.Analysis.Enabled
	case "gps":
		return cfg.GPS.Enabled
	case "dhyp":
		return cfg.DHYP.Enabled
	case "fpv":
		return cfg.FPV.Enabled
	case "precision_df":
		return cfg.PrecisionDF.Enabled
	case "directional_defense":
		return cfg.DirectionalDefense.Enabled
	case "directional_narrowband_defense":
		return cfg.DirectionalNarrowbandDefense.Enabled
	case "omnidirectional_defense":
		return cfg.OmnidirectionalDefense.Enabled
	default:
		return false
	}
}

// ModuleSnapshot isolates one module for Engine.Start, whose caller has
// already validated the scene. It also permits OS-assigned ports in tests.
func ModuleSnapshot(cfg *Config, id string) (*Config, error) {
	if !Enabled(cfg, id) {
		return nil, invalid(id, "模块 %q 不存在或未启用", id)
	}
	var selected Config
	selected.setTargets(cfg.targets())
	switch id {
	case "detection":
		selected.Detection = cfg.Detection
		selected.Detections = cfg.Detections
		selected.JointDirection = cfg.JointDirection
		if cfg.DetectionTargets != nil {
			selected.setTargets(*cfg.DetectionTargets)
		}
	case "analysis":
		selected.Analysis = cfg.Analysis
		if cfg.AnalysisTargets != nil {
			selected.setTargets(*cfg.AnalysisTargets)
		}
	case "gps":
		selected.GPS = cfg.resolvedGPS()
	case "dhyp":
		selected.DHYP = cfg.resolvedDHYP()
	case "fpv":
		selected.FPV = cfg.FPV
	case "precision_df":
		selected.PrecisionDF = cfg.PrecisionDF
	case "directional_defense":
		selected.DirectionalDefense = cfg.DirectionalDefense
	case "directional_narrowband_defense":
		selected.DirectionalNarrowbandDefense = cfg.DirectionalNarrowbandDefense
	case "omnidirectional_defense":
		selected.OmnidirectionalDefense = cfg.OmnidirectionalDefense
	}
	// Apply the shared station after selecting the module's own target profile.
	// Keep the fix even on a standalone snapshot that has GPS reporting off.
	selected.GPS.Position = cfg.stationPosition()
	selected.GPS.Altitude = cfg.GPS.Altitude
	selected.CenterPoint = *selected.GPS.Position
	snapshot := Clone(&selected)
	NormalizeConfig(snapshot)
	return snapshot, nil
}

// ForModule validates only the selected simulation so an unfinished edit in
// another tab cannot block starting this one.
func ForModule(cfg *Config, id string) (*Config, error) {
	snapshot, err := ModuleSnapshot(cfg, id)
	if err != nil {
		return nil, err
	}
	if err := validateConfig(snapshot); err != nil {
		return nil, err
	}
	return snapshot, nil
}
