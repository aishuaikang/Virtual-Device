package protocol

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"
	"unicode/utf8"
)

// DHYP uses one ASCII header and one JSON object per UDP datagram. Length is
// the byte count of the object alone, even for non-ASCII device IDs and keys.
const (
	DHYPStatus       = 600
	DHYPPosition     = 601
	DHYPSwitch       = 602
	DHYPDelay        = 604
	DHYPVelocity     = 608
	DHYPAcceleration = 609
	DHYPCircle       = 610
	DHYPTime         = 613
	DHYPMaxSpeed     = 701
	DHYPRandom       = 710

	DHYPMaxPacket = 9 + 9999
)

func dhypPacket(id int, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if len(body) > 9999 {
		return nil, fmt.Errorf("诱骗报文过长")
	}
	return append(fmt.Appendf(nil, "FF%04d%03d", len(body), id), body...), nil
}

type DHYPCommand struct {
	ID               int
	Key              string
	On               bool
	Lon, Lat, Alt    float64
	Radius, Cycle    float64
	CounterClockwise bool
	Speed, Heading   float64
	Delay            float64
	UTC              time.Time
}

// ParseDHYPCommand returns a zero ID for malformed or unsupported datagrams.
// A known command with bad parameters receives a negative ACK with the same
// key, but must never be applied. Missing numeric fields are distinct from 0.
func ParseDHYPCommand(data []byte) (DHYPCommand, bool) {
	if len(data) < 9 || string(data[:2]) != "FF" || !utf8.Valid(data) {
		return DHYPCommand{}, false
	}
	for _, b := range data[2:9] {
		if b < '0' || b > '9' {
			return DHYPCommand{}, false
		}
	}
	size, _ := strconv.Atoi(string(data[2:6]))
	id, _ := strconv.Atoi(string(data[6:9]))
	var fields map[string]any
	if size != len(data)-9 || json.Unmarshal(data[9:], &fields) != nil || fields == nil {
		return DHYPCommand{}, false
	}
	c := DHYPCommand{ID: id}
	if key, exists := fields["sKey"]; exists {
		var ok bool
		if c.Key, ok = key.(string); !ok || len(c.Key) > 256 {
			return DHYPCommand{}, false
		}
	}

	valid := true
	number := func(key string, low, high float64) float64 {
		n, ok := fields[key].(float64)
		if !ok || n < low || n > high {
			valid = false
		}
		return n
	}
	integer := func(key string, low, high int) int {
		n := number(key, float64(low), float64(high))
		if math.Trunc(n) != n {
			valid = false
		}
		return int(n)
	}
	switch id {
	case DHYPPosition:
		c.Lon = number("dbLon", -180, 180)
		c.Lat = number("dbLat", -90, 90)
		c.Alt = number("dbAlt", -math.MaxFloat32, math.MaxFloat32)
	case DHYPSwitch:
		c.On = integer("iSwitch", 0, 1) == 1
		if _, exists := fields["iWorkMode"]; exists {
			integer("iWorkMode", 0, 1)
		}
	case DHYPDelay:
		// The platform sends the same value for all channels, plus both
		// generations of per-band aliases. Only the common setting is needed.
		if _, exists := fields["iType"]; exists {
			integer("iType", 0, 0)
		}
		c.Delay = number("iDelay", 0, math.MaxInt32)
	case DHYPVelocity:
		c.Speed = number("fInitSpeedVal", 0, math.MaxFloat32)
		c.Heading = number("fInitSpeedHead", 0, 360)
	case DHYPAcceleration:
		c.Speed = number("fAccSpeedVal", 0, math.MaxFloat32)
		c.Heading = number("fAccSpeedHead", 0, 360)
	case DHYPCircle:
		c.Radius = number("fCirRadius", math.SmallestNonzeroFloat32, math.MaxFloat32)
		c.Cycle = number("fCirCycle", math.SmallestNonzeroFloat32, math.MaxFloat32)
		c.CounterClockwise = integer("iCirRotDir", 0, 1) == 1
	case DHYPTime:
		y := integer("iYear", 1, 9999)
		month := time.Month(integer("iMonth", 1, 12))
		day := integer("iDay", 1, 31)
		hour := integer("iHour", 0, 23)
		minute := integer("iMin", 0, 59)
		second := integer("iSec", 0, 59)
		if valid {
			c.UTC = time.Date(y, month, day, hour, minute, second, 0, time.UTC)
			valid = c.UTC.Day() == day // time.Date normalizes invalid dates.
		}
	case DHYPMaxSpeed:
		c.Speed = number("fMaxSpeed", 0, math.MaxFloat32)
	case DHYPRandom:
		c.On = integer("iSwitch", 0, 1) == 1
		if c.On {
			c.Radius = number("fCirRadius", math.SmallestNonzeroFloat32, math.MaxFloat32)
			c.Cycle = number("fCirCycle", math.SmallestNonzeroFloat32, math.MaxFloat32)
		}
	default:
		return DHYPCommand{}, false
	}
	return c, valid
}

func (c DHYPCommand) Ack(accepted bool) ([]byte, error) {
	payload := struct {
		Key   string `json:"sKey,omitempty"`
		State int    `json:"iState"`
	}{Key: c.Key}
	if accepted {
		payload.State = 1
	}
	return dhypPacket(c.ID+50, payload)
}

// DHYPReport contains the settings and the instantaneous position sampled
// from the virtual device, independently of the analysis module's flight clock.
type DHYPReport struct {
	DeviceID                 string
	Legacy                   bool
	UTC                      time.Time
	Uptime                   int
	Active                   bool
	FixLat, FixLon, FixAlt   float64
	Lat, Lon, Alt            float64
	Speed, Heading, MaxSpeed float64
	Acceleration, AccHeading float64
	Radius, Cycle            float64
	CounterClockwise         bool
	Delay                    float64
}

func (r DHYPReport) Packet() ([]byte, error) {
	on, direction := 0, 0
	if r.Active {
		on = 1
	}
	if r.CounterClockwise {
		direction = 1
	}
	fields := map[string]any{
		"sDevNum": r.DeviceID, "sTime": r.UTC.UTC().Format("20060102150405") + "000",
		"iSysRunTime": r.Uptime, "iSysSta": 1, "iPASwitch": on,
		"iOcxoSta": 3, "sTsSyncSta": "00000000", "fEnvTemp": 35.5,
		"dbFixLat": r.FixLat, "dbFixLon": r.FixLon, "dbFixAlt": r.FixAlt,
		"dbSimuLat": r.Lat, "dbSimuLon": r.Lon, "dbSimuAlt": r.Alt,
		"fInitSpeedVal": r.Speed, "fInitSpeedHead": r.Heading, "fMaxSpeed": r.MaxSpeed,
		"fAccSpeedVal": r.Acceleration, "fAccSpeedHead": r.AccHeading,
		"fCirRadius": r.Radius, "fCirCycle": r.Cycle, "iCirRotDir": direction,
	}
	// Presence of sWorkStaL1 selects the platform's modern command sequence.
	// Never mix the two sets of flat keys in the same report.
	bands := []string{"L1", "L2", "L5", "B1I", "B2I", "G1", "G2", "E1", "E5A", "QZSSL1CA"}
	if r.Legacy {
		fields["iDevtype"] = 1
		bands = []string{"GPS_L1CA", "GPS_L2C", "GPS_L5", "BDS_B1I", "BDS_B2I", "GLO_L1", "GLO_L2", "GAL_E1", "GAL_E5A", "QZSS_L1CA"}
	} else {
		fields["iDevType"] = 1
	}
	for _, band := range bands {
		fields["sWorkSta"+band] = "00000000"
		fields["iSatNum"+band] = 8
		fields["iSwitch"+band] = on
		fields["fDelay"+band] = r.Delay
		fields["fAtten"+band] = 0
	}
	return dhypPacket(DHYPStatus, fields)
}
