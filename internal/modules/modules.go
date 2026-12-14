package modules

type ModuleType string

const (
	ModuleTypeAnalysis                     ModuleType = "analysis"
	ModuleTypeDetection                    ModuleType = "detection"
	ModuleTypeFPV                          ModuleType = "fpv"
	ModuleTypeOmnidirectionalDefense       ModuleType = "omnidirectional_defense"
	ModuleTypeDirectionalDefense           ModuleType = "directional_defense"
	ModuleTypeDirectionalNarrowbandDefense ModuleType = "directional_narrowband_defense"
	ModuleTypePrecisionDF                  ModuleType = "precision_df"
)
