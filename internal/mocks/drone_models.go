package mocks

import (
	"strings"

	"virtual-device-ui/internal/config"
)

func modelsByBrand(prefix string) []string {
	var models []string
	for _, model := range config.AnalysisModels() {
		if strings.HasPrefix(model, prefix) {
			models = append(models, model)
		}
	}
	return models
}

func GetAllDJIModels() []string   { return modelsByBrand("DJI ") }
func GetAllAutelModels() []string { return modelsByBrand("Autel ") }
func GetAllModels() []string      { return config.AnalysisModels() }

// IsRemoteIDModel preserves the simulator's default packet selection.
func IsRemoteIDModel(model string) bool { return IsAutelModel(model) }

func IsDJIModel(model string) bool {
	return strings.HasPrefix(config.CanonicalModel(model), "DJI ")
}

func IsAutelModel(model string) bool {
	return strings.HasPrefix(config.CanonicalModel(model), "Autel ")
}
