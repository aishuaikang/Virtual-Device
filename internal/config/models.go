package config

import "strings"

// AnalysisModels returns a fresh list sorted by the full product name.
// Legacy unbranded names are accepted on input only.
func AnalysisModels() []string {
	return []string{
		"Autel EVO II", "Autel EVO II Pro", "Autel EVO Lite", "Autel EVO Lite+",
		"Autel EVO Max 4N", "Autel EVO Max 4T", "Autel EVO Nano", "Autel EVO Nano+",
		"DJI Air 2S", "DJI Air 3", "DJI Air 3S", "DJI Avata", "DJI Avata 2",
		"DJI FPV", "DJI Flip", "DJI Matrice 200", "DJI Matrice 210", "DJI Matrice 300 RTK",
		"DJI Matrice 4E", "DJI Matrice 4T", "DJI Matrice 600 Pro", "DJI Mavic 2 Pro",
		"DJI Mavic 2 Zoom", "DJI Mavic 3", "DJI Mavic 3 Classic", "DJI Mavic 3 Pro",
		"DJI Mavic Air", "DJI Mavic Air 2", "DJI Mavic Pro", "DJI Mini 2", "DJI Mini 2 SE",
		"DJI Mini 3", "DJI Mini 3 Pro", "DJI Mini 4 Pro", "DJI Mini 4K", "DJI Mini SE", "DJI Neo",
	}
}

var modelLabels = func() map[string]string {
	labels := map[string]string{
		"air": "DJI Mavic Air", "dji air": "DJI Mavic Air",
		"air 2": "DJI Mavic Air 2", "dji air 2": "DJI Mavic Air 2",
	}
	for _, model := range AnalysisModels() {
		_, bare, _ := strings.Cut(model, " ")
		labels[strings.ToLower(model)] = model
		labels[strings.ToLower(bare)] = model
	}
	return labels
}()

// CanonicalModel returns the branded product name, or "" for automatic selection.
func CanonicalModel(label string) string {
	if !safeTargetLabel(label) {
		return ""
	}
	return modelLabels[strings.ToLower(strings.TrimSpace(label))]
}
