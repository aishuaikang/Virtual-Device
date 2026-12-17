package modules

import "virtual-device-ui/internal/simlog"

type ModuleType string

const (
	ModuleTypeAnalysis                     ModuleType = "analysis"
	ModuleTypeGPS                          ModuleType = "gps"
	ModuleTypeDetection                    ModuleType = "detection"
	ModuleTypeFPV                          ModuleType = "fpv"
	ModuleTypeOmnidirectionalDefense       ModuleType = "omnidirectional_defense"
	ModuleTypeDirectionalDefense           ModuleType = "directional_defense"
	ModuleTypeDirectionalNarrowbandDefense ModuleType = "directional_narrowband_defense"
	ModuleTypePrecisionDF                  ModuleType = "precision_df"
	ModuleTypeDHYP                         ModuleType = "dhyp"
)

var moduleLabels = map[ModuleType]string{
	ModuleTypeAnalysis:                     "解析",
	ModuleTypeGPS:                          "GPS",
	ModuleTypeDetection:                    "侦测",
	ModuleTypeFPV:                          "FPV",
	ModuleTypeOmnidirectionalDefense:       "全向防御",
	ModuleTypeDirectionalDefense:           "定向防御",
	ModuleTypeDirectionalNarrowbandDefense: "定向窄带防御",
	ModuleTypePrecisionDF:                  "精准测向",
	ModuleTypeDHYP:                         "导航诱骗",
}

func (id ModuleType) Label() string {
	return moduleLabels[id]
}

func (id ModuleType) Logger(devices ...int) *simlog.Logger {
	label := id.Label()
	if label == "" {
		return simlog.New("engine", "模拟", "module", string(id))
	}
	switch len(devices) {
	case 0:
		return simlog.New(string(id), label)
	case 1:
		return simlog.New(string(id), label, "device", devices[0])
	default:
		return simlog.New(string(id), label, "devices", devices)
	}
}
