package config

import (
	"slices"
	"strings"
	"unicode"
)

// DetectionSignalTypes returns a fresh copy in the editor's display order.
func DetectionSignalTypes() []string {
	return []string{
		"DJI_ID", "Lightbridge type1", "Lightbridge type2", "eWifi_5M", "eWifi_10M",
		"PAL Analog", "NTSC Analog", "DJI_OC123 10M", "DJI_OC123 20M", "DJI_O3+",
		"DJI_O4_type", "Autel_type1", "Autel_type2", "Autel_type3", "Autel_type4",
		"Datalink", "O3+_ofdm_datalink", "LTE_type0", "LORA", "Walksnail",
	}
}

var signalLabels = func() map[string]string {
	labels := map[string]string{
		"o4": "DJI_O4_type", "dji_o4": "DJI_O4_type",
		"dji_oc123_10m": "DJI_OC123 10M", "dji_oc123_20m": "DJI_OC123 20M",
		"datalink type1": "Datalink", "datalink type2": "Datalink", "datalink_type3": "Datalink",
	}
	for _, signal := range DetectionSignalTypes() {
		labels[strings.ToLower(signal)] = signal
	}
	return labels
}()

// CanonicalSignal resolves the editor's options and exact legacy aliases.
// Unknown names select automatic generation.
func CanonicalSignal(label string) string {
	if !safeTargetLabel(label) {
		return ""
	}
	return signalLabels[strings.ToLower(strings.TrimSpace(label))]
}

func SignalBandwidthOptions() []int {
	return []int{5, 10, 20, 40}
}

func validBandwidth(mhz int) bool {
	return mhz == 0 || slices.Contains(SignalBandwidthOptions(), mhz)
}

// SignalBandwidth keeps the simulated width consistent with the selected label.
func SignalBandwidth(signal string, selected int) int {
	switch CanonicalSignal(signal) {
	case "eWifi_5M":
		return 5
	case "eWifi_10M", "DJI_OC123 10M":
		return 10
	case "DJI_OC123 20M":
		return 20
	}
	if validBandwidth(selected) {
		return selected
	}
	return 0
}

// TargetLabels also recognizes legacy scenes that stored a signal in model.
func (d PredefinedDrone) TargetLabels() (signal, product string) {
	signal = CanonicalSignal(d.SignalType)
	if strings.TrimSpace(d.SignalType) == "" {
		signal = CanonicalSignal(d.Model)
	}
	return signal, CanonicalModel(d.Model)
}

func safeTargetLabel(label string) bool {
	return !strings.ContainsAny(label, ",=\u2028\u2029") && strings.IndexFunc(label, unicode.IsControl) == -1
}
