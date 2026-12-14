package config

import (
	"encoding/json"
	"fmt"
)

const (
	OmnidirectionalDefenseFaultNormal        = "normal"
	OmnidirectionalDefenseFaultDropACK       = "drop_ack"
	OmnidirectionalDefenseFaultDropStatus    = "drop_status"
	OmnidirectionalDefenseFaultSilent        = "silent"
	OmnidirectionalDefenseFaultStuckOn       = "stuck_on"
	OmnidirectionalDefenseFaultPartialStatus = "partial_status"
	OmnidirectionalDefenseFaultDisconnected  = "disconnected"
)

type OmnidirectionalDefenseConfig struct {
	Enabled         bool     `json:"enabled"`
	DeviceID        int      `json:"deviceID"`
	Hosts           []string `json:"hosts"`
	Port            int      `json:"port"`
	ResponseDelayMS int      `json:"response_delay_ms"`
	FaultMode       string   `json:"fault_mode"`
	FaultChannel    int      `json:"fault_channel"`
}

func (c *OmnidirectionalDefenseConfig) UnmarshalJSON(data []byte) error {
	type plain OmnidirectionalDefenseConfig
	value := plain{Enabled: true, FaultMode: OmnidirectionalDefenseFaultNormal, FaultChannel: 1}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*c = OmnidirectionalDefenseConfig(value)
	c.normalize()
	return nil
}

func (c *OmnidirectionalDefenseConfig) normalize() {
	c.Hosts = normalizeHosts(c.Hosts)
	if c.FaultMode == "" {
		c.FaultMode = OmnidirectionalDefenseFaultNormal
	}
	if c.FaultChannel == 0 {
		c.FaultChannel = 1
	}
}

func ValidateOmnidirectionalDefenseSimulation(c OmnidirectionalDefenseConfig) error {
	if c.ResponseDelayMS < 0 || c.ResponseDelayMS > 10000 {
		return fmt.Errorf("应答延迟必须在0到10000毫秒之间")
	}
	if c.FaultChannel < 1 || c.FaultChannel > 10 {
		return fmt.Errorf("故障通道必须在1到10之间")
	}
	switch c.FaultMode {
	case OmnidirectionalDefenseFaultNormal, OmnidirectionalDefenseFaultDropACK, OmnidirectionalDefenseFaultDropStatus,
		OmnidirectionalDefenseFaultSilent, OmnidirectionalDefenseFaultStuckOn, OmnidirectionalDefenseFaultPartialStatus, OmnidirectionalDefenseFaultDisconnected:
		return nil
	default:
		return fmt.Errorf("未知的全向防御故障模式: %s", c.FaultMode)
	}
}

func validateOmnidirectionalDefenseConfig(c OmnidirectionalDefenseConfig) error {
	if !c.Enabled {
		return nil
	}
	base := BaseConfig{Enabled: c.Enabled, DeviceID: c.DeviceID, Hosts: c.Hosts, Port: c.Port}
	if err := validateBaseConfig(&base, "全向防御"); err != nil {
		return err
	}
	if c.DeviceID > 65535 {
		return fmt.Errorf("设备ID不能超过65535")
	}
	return ValidateOmnidirectionalDefenseSimulation(c)
}
