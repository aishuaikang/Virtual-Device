package protocol

import (
	"bytes"
	"errors"
	"fmt"
)

const (
	DirectionalDefenseFrameStart byte = 0x7E
	DirectionalDefenseFrameEnd   byte = 0x7F

	DirectionalDefenseFuncBroadcast byte = 0x15

	DirectionalDefenseCmdPTZStop                byte = 0x00
	DirectionalDefenseCmdPTZRight               byte = 0x02
	DirectionalDefenseCmdPTZSetPreset0          byte = 0x03
	DirectionalDefenseCmdPTZLeft                byte = 0x04
	DirectionalDefenseCmdPTZUp                  byte = 0x08
	DirectionalDefenseCmdHeartbeat              byte = 0x0A
	DirectionalDefenseCmdPTZDown                byte = 0x10
	DirectionalDefenseCmdAmpStatusQuery         byte = 0x13
	DirectionalDefenseCmdSignalSource           byte = 0x21
	DirectionalDefenseCmdAmpAttenuation         byte = 0x24
	DirectionalDefenseCmdWriteFrequency         byte = 0x28
	DirectionalDefenseCmdNarrowbandAmpEnable    byte = 0x2C
	DirectionalDefenseCmdPTZHorizontalLocate    byte = 0x4B
	DirectionalDefenseCmdPTZPitchLocate         byte = 0x4D
	DirectionalDefenseCmdPTZHorizontalQuery     byte = 0x51
	DirectionalDefenseCmdPTZPitchQuery          byte = 0x53
	DirectionalDefenseCmdPTZHorizontalResponse  byte = 0x59
	DirectionalDefenseCmdPTZPitchResponse       byte = 0x5B
	DirectionalDefenseCmdPTZSpeedSet            byte = 0x5F
	DirectionalDefenseCmdPTZSpeedQuery          byte = 0x73
	DirectionalDefenseResponseSuccess           byte = 0x00
	DirectionalDefenseOperationPowerRetain      byte = 0x01
	DirectionalDefenseOperationPowerLoss        byte = 0x02
	DirectionalDefenseSwitchOn                  byte = 0x01
	DirectionalDefenseAmpFaultOverTemperature   byte = 1 << 0
	DirectionalDefenseAmpFaultStandingWave      byte = 1 << 1
	DirectionalDefenseAmpFaultCommunicationLost byte = 1 << 2

	directionalDefenseEscapeByte    byte = 0x5E
	directionalDefenseEscapedStart  byte = 0x7D
	directionalDefenseEscapedEscape byte = 0x5D
)

var (
	ErrDirectionalDefenseFrameTooShort = errors.New("directional defense frame is too short")
	ErrDirectionalDefenseFrameHeader   = errors.New("invalid directional defense frame header")
	ErrDirectionalDefenseFrameTail     = errors.New("invalid directional defense frame tail")
	ErrDirectionalDefenseFrameLength   = errors.New("invalid directional defense frame length")
	ErrDirectionalDefenseFrameChecksum = errors.New("invalid directional defense frame checksum")
)

// DirectionalDefenseFrame is the decoded 0x7E/0x7F directional defense wire frame.
type DirectionalDefenseFrame struct {
	Function   byte
	DeviceAddr byte
	Command    byte
	Response   byte
	Data       []byte
}

// IsDirectionalDefenseFrameComplete reports whether a candidate ending in 0x7F
// contains the number of unescaped bytes declared by its length field.
// Payload and checksum bytes may also be 0x7F, so the marker alone is not
// sufficient to identify the end of a frame on a TCP stream.
func IsDirectionalDefenseFrameComplete(raw []byte) bool {
	if len(raw) < 2 || raw[0] != DirectionalDefenseFrameStart || raw[len(raw)-1] != DirectionalDefenseFrameEnd {
		return false
	}

	middle := unescapeDirectionalDefense(raw[1 : len(raw)-1])
	if len(middle) < 5 {
		return false
	}

	expectedLength := 6 + int(middle[4])
	return len(middle) >= expectedLength
}

// ParseDirectionalDefenseFrame validates escaping, payload length, and checksum.
func ParseDirectionalDefenseFrame(raw []byte) (DirectionalDefenseFrame, error) {
	if len(raw) < 8 {
		return DirectionalDefenseFrame{}, ErrDirectionalDefenseFrameTooShort
	}
	if raw[0] != DirectionalDefenseFrameStart {
		return DirectionalDefenseFrame{}, ErrDirectionalDefenseFrameHeader
	}
	if raw[len(raw)-1] != DirectionalDefenseFrameEnd {
		return DirectionalDefenseFrame{}, ErrDirectionalDefenseFrameTail
	}

	middle := unescapeDirectionalDefense(raw[1 : len(raw)-1])
	if len(middle) < 6 {
		return DirectionalDefenseFrame{}, ErrDirectionalDefenseFrameTooShort
	}

	body := middle[:len(middle)-1]
	checksum := middle[len(middle)-1]
	if DirectionalDefenseChecksum(body) != checksum {
		return DirectionalDefenseFrame{}, ErrDirectionalDefenseFrameChecksum
	}

	dataLength := int(body[4])
	if len(body) != 5+dataLength {
		return DirectionalDefenseFrame{}, fmt.Errorf("%w: declared=%d actual=%d", ErrDirectionalDefenseFrameLength, dataLength, len(body)-5)
	}

	data := make([]byte, dataLength)
	copy(data, body[5:])
	return DirectionalDefenseFrame{
		Function:   body[0],
		DeviceAddr: body[1],
		Command:    body[2],
		Response:   body[3],
		Data:       data,
	}, nil
}

// BuildDirectionalDefenseFrame builds a wire frame and is shared by responses and tests.
func BuildDirectionalDefenseFrame(function, deviceAddr, command, response byte, data []byte) []byte {
	if len(data) > 0xFF {
		return nil
	}

	body := make([]byte, 0, 6+len(data))
	body = append(body, function, deviceAddr, command, response, byte(len(data)))
	body = append(body, data...)
	body = append(body, DirectionalDefenseChecksum(body))

	escaped := escapeDirectionalDefense(body)
	raw := make([]byte, 0, len(escaped)+2)
	raw = append(raw, DirectionalDefenseFrameStart)
	raw = append(raw, escaped...)
	raw = append(raw, DirectionalDefenseFrameEnd)
	return raw
}

// BuildDirectionalDefenseResponse builds a normal broadcast response frame.
func BuildDirectionalDefenseResponse(deviceAddr, command, response byte, data []byte) []byte {
	return BuildDirectionalDefenseFrame(DirectionalDefenseFuncBroadcast, deviceAddr, command, response, data)
}

// DirectionalDefenseChecksum returns the one-byte two's-complement checksum.
func DirectionalDefenseChecksum(data []byte) byte {
	var sum byte
	for _, value := range data {
		sum += value
	}
	return -sum
}

func escapeDirectionalDefense(data []byte) []byte {
	var result bytes.Buffer
	result.Grow(len(data))
	for _, value := range data {
		switch value {
		case DirectionalDefenseFrameStart:
			result.WriteByte(directionalDefenseEscapeByte)
			result.WriteByte(directionalDefenseEscapedStart)
		case directionalDefenseEscapeByte:
			result.WriteByte(directionalDefenseEscapeByte)
			result.WriteByte(directionalDefenseEscapedEscape)
		default:
			result.WriteByte(value)
		}
	}
	return result.Bytes()
}

func unescapeDirectionalDefense(data []byte) []byte {
	var result bytes.Buffer
	result.Grow(len(data))
	for index := 0; index < len(data); index++ {
		if data[index] != directionalDefenseEscapeByte || index+1 >= len(data) {
			result.WriteByte(data[index])
			continue
		}

		switch data[index+1] {
		case directionalDefenseEscapedStart:
			result.WriteByte(DirectionalDefenseFrameStart)
			index++
		case directionalDefenseEscapedEscape:
			result.WriteByte(directionalDefenseEscapeByte)
			index++
		default:
			result.WriteByte(data[index])
		}
	}
	return result.Bytes()
}
