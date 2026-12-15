package main

import (
	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
)

// TargetCatalog is the authoritative list of selectable signals and aircraft.
type TargetCatalog struct {
	Detection           []string       `json:"detection"`
	Analysis            []string       `json:"analysis"`
	FixedBandwidthMHz   map[string]int `json:"fixedBandwidthMHz"`
	BandwidthOptionsMHz []int          `json:"bandwidthOptionsMHz"`
}

func (a *App) GetTargetCatalog() TargetCatalog {
	signals := config.DetectionSignalTypes()
	fixed := make(map[string]int)
	for _, name := range signals {
		if width := config.SignalBandwidth(name, 0); width > 0 {
			fixed[name] = width
		}
	}
	return TargetCatalog{
		Detection:           signals,
		Analysis:            mocks.GetAllModels(),
		FixedBandwidthMHz:   fixed,
		BandwidthOptionsMHz: config.SignalBandwidthOptions(),
	}
}
