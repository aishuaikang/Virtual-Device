package config

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOmnidirectionalDefenseConfigRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		data string
	}{
		{"legacy", `{"deviceID":2345,"hosts":[" 127.0.0.1 "],"port":10003}`},
		{"disabled", `{"enabled":false,"deviceID":2345,"port":10003}`},
		{"faults", `{"enabled":true,"deviceID":2345,"hosts":["127.0.0.1"],"port":10003,"response_delay_ms":1000,"fault_mode":"stuck_on","fault_channel":10}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			if err := json.Unmarshal([]byte(tt.data), &cfg.OmnidirectionalDefense); err != nil {
				t.Fatal(err)
			}
			if err := ValidateConfig(cfg); err != nil {
				t.Fatal(err)
			}
			if tt.name == "legacy" && (!cfg.OmnidirectionalDefense.Enabled || cfg.OmnidirectionalDefense.FaultMode != OmnidirectionalDefenseFaultNormal || cfg.OmnidirectionalDefense.FaultChannel != 1) {
				t.Fatalf("legacy defaults: %+v", cfg.OmnidirectionalDefense)
			}
			if tt.name == "disabled" && cfg.OmnidirectionalDefense.Enabled {
				t.Fatal("explicit disabled flag was lost")
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			var restored Config
			if err := json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(restored.OmnidirectionalDefense, cfg.OmnidirectionalDefense) {
				t.Fatalf("round trip changed config: %+v, want %+v", restored.OmnidirectionalDefense, cfg.OmnidirectionalDefense)
			}
		})
	}
}

func TestOmnidirectionalDefenseConfigValidation(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{OmnidirectionalDefenseFaultNormal, OmnidirectionalDefenseFaultDropACK, OmnidirectionalDefenseFaultDropStatus, OmnidirectionalDefenseFaultSilent, OmnidirectionalDefenseFaultStuckOn, OmnidirectionalDefenseFaultPartialStatus, OmnidirectionalDefenseFaultDisconnected} {
		t.Run(mode, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.OmnidirectionalDefense.FaultMode = mode
			if err := ValidateConfig(cfg); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, tt := range []struct {
		name   string
		change func(*OmnidirectionalDefenseConfig)
	}{
		{"negative delay", func(c *OmnidirectionalDefenseConfig) { c.ResponseDelayMS = -1 }},
		{"excessive delay", func(c *OmnidirectionalDefenseConfig) { c.ResponseDelayMS = 10001 }},
		{"unknown fault", func(c *OmnidirectionalDefenseConfig) { c.FaultMode = "other" }},
		{"negative channel", func(c *OmnidirectionalDefenseConfig) { c.FaultChannel = -1 }},
		{"excessive channel", func(c *OmnidirectionalDefenseConfig) { c.FaultChannel = 11 }},
		{"excessive device ID", func(c *OmnidirectionalDefenseConfig) { c.DeviceID = 65536 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tt.change(&cfg.OmnidirectionalDefense)
			if err := ValidateConfig(cfg); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}
