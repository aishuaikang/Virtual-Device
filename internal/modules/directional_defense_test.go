package modules

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"virtual-device-ui/internal/protocol"
)

func TestReadDirectionalDefenseFrameKeepsEmbeddedFrameEndByte(t *testing.T) {
	t.Parallel()

	raw := protocol.BuildDirectionalDefenseResponse(0x02, protocol.DirectionalDefenseCmdAmpStatusQuery, protocol.DirectionalDefenseResponseSuccess, []byte{
		0x7F, 0x01, 0x06, 0x23,
		0x6D, 0x60,
		0x13, 0x88,
		0x01, 0x2C,
		0x00, 0x05, 0xDB, 0x06, 0x05, 0x02, 0x00, 0x64, 0x00, 0x00,
	})

	got, err := readDirectionalDefenseFrame(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		t.Fatalf("readDirectionalDefenseFrame returned error: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("read frame mismatch:\n got: % X\nwant: % X", got, raw)
	}
}

func TestDirectionalDefenseModuleRejectsConnectionAfterStop(t *testing.T) {
	moduleValue, err := NewDirectionalDefenseModule("127.0.0.1:0", 0)
	if err != nil {
		t.Fatalf("NewDirectionalDefenseModule returned error: %v", err)
	}
	module := moduleValue.(*directionalDefense)
	module.Stop()

	client, server := net.Pipe()
	defer client.Close()
	if module.registerConnection(server) {
		t.Fatal("expected connection registration after stop to be rejected")
	}
	if snapshot := module.Snapshot(); snapshot.ActiveConnections != 0 {
		t.Fatalf("expected no registered connections after stop, got %d", snapshot.ActiveConnections)
	}
}

func TestDirectionalDefenseModuleProtocolFlow(t *testing.T) {
	moduleValue, err := NewDirectionalDefenseModule("127.0.0.1:0", 0)
	if err != nil {
		t.Fatalf("NewDirectionalDefenseModule returned error: %v", err)
	}
	module := moduleValue.(*directionalDefense)
	done := make(chan struct{})
	go func() {
		module.Start()
		close(done)
	}()
	t.Cleanup(func() {
		module.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("directional defense module did not stop")
		}
	})

	connection, err := net.DialTimeout("tcp", module.Snapshot().ListenAddress, time.Second)
	if err != nil {
		t.Fatalf("dial directional defense module: %v", err)
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set connection deadline: %v", err)
	}
	reader := bufio.NewReader(connection)

	tests := []struct {
		name            string
		command         byte
		deviceAddress   byte
		data            []byte
		responseCommand byte
		responseData    []byte
	}{
		{
			name:            "heartbeat",
			command:         protocol.DirectionalDefenseCmdHeartbeat,
			deviceAddress:   0x00,
			responseCommand: protocol.DirectionalDefenseCmdHeartbeat,
		},
		{
			name:            "enable signal source",
			command:         protocol.DirectionalDefenseCmdSignalSource,
			deviceAddress:   0xFF,
			data:            []byte{protocol.DirectionalDefenseOperationPowerLoss, 0x05, protocol.DirectionalDefenseSwitchOn},
			responseCommand: protocol.DirectionalDefenseCmdSignalSource,
		},
		{
			name:            "write wideband frequency",
			command:         protocol.DirectionalDefenseCmdWriteFrequency,
			deviceAddress:   0xFF,
			data:            []byte{protocol.DirectionalDefenseOperationPowerRetain, 0x05, 0x07, 0x08, 0x07, 0x08},
			responseCommand: protocol.DirectionalDefenseCmdWriteFrequency,
		},
		{
			name: "read default attenuation", command: 0x24, deviceAddress: 0x02,
			data: []byte{0x00, 0x02, 0x00}, responseCommand: 0x24, responseData: []byte{0x00, 0x00},
		},
		{
			name: "set attenuation", command: 0x24, deviceAddress: 0x03,
			data: []byte{0x01, 0x03, 0x05}, responseCommand: 0x24, responseData: []byte{0x03, 0x05},
		},
		{
			name: "read back attenuation", command: 0x24, deviceAddress: 0x03,
			data: []byte{0x00, 0x03, 0x00}, responseCommand: 0x24, responseData: []byte{0x00, 0x05},
		},
		{
			name: "set maximum attenuation", command: 0x24, deviceAddress: 0x05,
			data: []byte{0x01, 0x05, 0x0A}, responseCommand: 0x24, responseData: []byte{0x05, 0x0A},
		},
		{
			name: "read another source independently", command: 0x24, deviceAddress: 0x02,
			data: []byte{0x00, 0x02, 0x00}, responseCommand: 0x24, responseData: []byte{0x00, 0x00},
		},
		{
			name: "set zero attenuation", command: 0x24, deviceAddress: 0x03,
			data: []byte{0x01, 0x03, 0x00}, responseCommand: 0x24, responseData: []byte{0x03, 0x00},
		},
		{
			name: "read back zero attenuation", command: 0x24, deviceAddress: 0x03,
			data: []byte{0x00, 0x03, 0x00}, responseCommand: 0x24, responseData: []byte{0x00, 0x00},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := protocol.BuildDirectionalDefenseFrame(
				protocol.DirectionalDefenseFuncBroadcast,
				test.deviceAddress,
				test.command,
				0x00,
				test.data,
			)
			if _, err := connection.Write(request); err != nil {
				t.Fatalf("write request: %v", err)
			}
			responseRaw, err := readDirectionalDefenseFrame(reader)
			if err != nil {
				t.Fatalf("read response: %v", err)
			}
			response, err := protocol.ParseDirectionalDefenseFrame(responseRaw)
			if err != nil {
				t.Fatalf("parse response: %v", err)
			}
			if response.Command != test.responseCommand || response.Response != protocol.DirectionalDefenseResponseSuccess {
				t.Fatalf("unexpected response: %#v", response)
			}
			if test.responseData != nil && (!bytes.Equal(response.Data, test.responseData) || response.DeviceAddr != test.deviceAddress) {
				t.Fatalf("unexpected response address/payload: %#v, want address=%02X data=% X", response, test.deviceAddress, test.responseData)
			}
		})
	}

	snapshot := module.Snapshot()
	if snapshot.HeartbeatCount != 1 {
		t.Fatalf("expected one heartbeat, got %d", snapshot.HeartbeatCount)
	}
	if snapshot.ReceivedFrames != uint64(len(tests)) || snapshot.SentFrames != uint64(len(tests)) {
		t.Fatalf("unexpected frame counts: rx=%d tx=%d", snapshot.ReceivedFrames, snapshot.SentFrames)
	}
	if len(snapshot.SignalSources) != 4 || !snapshot.SignalSources[3].Enabled {
		t.Fatalf("expected source 0x05 to be enabled: %#v", snapshot.SignalSources)
	}
	if len(snapshot.WidebandConfigs) != 1 || snapshot.WidebandConfigs[0].StartFreqMHz != 6800 {
		t.Fatalf("unexpected frequency snapshot: %#v", snapshot.WidebandConfigs)
	}
}

func TestDirectionalDefenseModuleAttenuationRejectsInvalidRequests(t *testing.T) {
	module, err := NewDirectionalDefenseModule("127.0.0.1:0", 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(module.Stop)
	device := module.(*directionalDefense)
	tests := []struct {
		name    string
		address byte
		data    []byte
	}{
		{name: "missing payload", address: 0x02},
		{name: "short payload", address: 0x02, data: []byte{0x01, 0x02}},
		{name: "long payload", address: 0x02, data: []byte{0x01, 0x02, 0x05, 0x00}},
		{name: "invalid source", address: 0x01, data: []byte{0x01, 0x01, 0x05}},
		{name: "source above range", address: 0x06, data: []byte{0x01, 0x06, 0x05}},
		{name: "mismatched address", address: 0x02, data: []byte{0x01, 0x03, 0x05}},
		{name: "attenuation above range", address: 0x02, data: []byte{0x01, 0x02, 0x0B}},
		{name: "unknown operation", address: 0x02, data: []byte{0x02, 0x02, 0x05}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			responses, err := device.handleFrame(protocol.DirectionalDefenseFrame{
				Command: 0x24, DeviceAddr: tt.address, Data: tt.data,
			})
			if err == nil || len(responses) != 0 {
				t.Fatalf("invalid request returned responses=% X error=%v", responses, err)
			}
		})
	}
	for _, address := range directionalDefenseSourceAddresses {
		responses, err := device.handleFrame(protocol.DirectionalDefenseFrame{
			Command: 0x24, DeviceAddr: address, Data: []byte{0x00, address, 0x00},
		})
		if err != nil {
			t.Fatal(err)
		}
		response := parseSingleDirectionalDefenseResponse(t, responses)
		if !bytes.Equal(response.Data, []byte{0x00, 0x00}) {
			t.Fatalf("invalid requests changed source %02X attenuation: % X", address, response.Data)
		}
	}
}

func TestDirectionalDefenseModulePTZAndAmpResponses(t *testing.T) {
	moduleValue, err := NewDirectionalDefenseModule("127.0.0.1:0", 0)
	if err != nil {
		t.Fatalf("NewDirectionalDefenseModule returned error: %v", err)
	}
	module := moduleValue.(*directionalDefense)
	t.Cleanup(module.Stop)

	module.mu.Lock()
	module.signalSources[0x02] = true
	module.ptz.horizontalAngle = 123.45
	module.ptz.pitchAngle = -12.3
	module.ptz.motionUpdatedAt = time.Now()
	module.mu.Unlock()

	ampResponses, err := module.handleFrame(protocol.DirectionalDefenseFrame{
		DeviceAddr: 0x02,
		Command:    protocol.DirectionalDefenseCmdAmpStatusQuery,
	})
	if err != nil {
		t.Fatalf("handle amplifier status query: %v", err)
	}
	ampResponse := parseSingleDirectionalDefenseResponse(t, ampResponses)
	if len(ampResponse.Data) != 20 || ampResponse.Data[1] != protocol.DirectionalDefenseSwitchOn {
		t.Fatalf("unexpected amplifier response: %#v", ampResponse)
	}

	horizontalResponses, err := module.handleFrame(protocol.DirectionalDefenseFrame{
		DeviceAddr: 0x01,
		Command:    protocol.DirectionalDefenseCmdPTZHorizontalQuery,
	})
	if err != nil {
		t.Fatalf("handle horizontal query: %v", err)
	}
	horizontalResponse := parseSingleDirectionalDefenseResponse(t, horizontalResponses)
	if horizontalResponse.Command != protocol.DirectionalDefenseCmdPTZHorizontalResponse || len(horizontalResponse.Data) != 2 {
		t.Fatalf("unexpected horizontal response: %#v", horizontalResponse)
	}
	if got := binary.BigEndian.Uint16(horizontalResponse.Data); got != 12345 {
		t.Fatalf("unexpected horizontal angle encoding: got=%d want=12345", got)
	}

	pitchResponses, err := module.handleFrame(protocol.DirectionalDefenseFrame{
		DeviceAddr: 0x01,
		Command:    protocol.DirectionalDefenseCmdPTZPitchQuery,
	})
	if err != nil {
		t.Fatalf("handle pitch query: %v", err)
	}
	pitchResponse := parseSingleDirectionalDefenseResponse(t, pitchResponses)
	if pitchResponse.Command != protocol.DirectionalDefenseCmdPTZPitchResponse || len(pitchResponse.Data) != 2 {
		t.Fatalf("unexpected pitch response: %#v", pitchResponse)
	}
	if got := binary.BigEndian.Uint16(pitchResponse.Data); got != 1230 {
		t.Fatalf("unexpected pitch angle encoding: got=%d want=1230", got)
	}

	noResponses, err := module.handleFrame(protocol.DirectionalDefenseFrame{
		DeviceAddr: 0x01,
		Command:    protocol.DirectionalDefenseCmdPTZSpeedSet,
		Data:       []byte{18, 20},
	})
	if err != nil {
		t.Fatalf("handle PTZ speed set: %v", err)
	}
	if len(noResponses) != 0 {
		t.Fatalf("PTZ speed set should not respond, got %d frames", len(noResponses))
	}

	speedResponses, err := module.handleFrame(protocol.DirectionalDefenseFrame{
		DeviceAddr: 0x01,
		Command:    protocol.DirectionalDefenseCmdPTZSpeedQuery,
	})
	if err != nil {
		t.Fatalf("handle PTZ speed query: %v", err)
	}
	speedResponse := parseSingleDirectionalDefenseResponse(t, speedResponses)
	if len(speedResponse.Data) != 2 || speedResponse.Data[0] != 18 || speedResponse.Data[1] != 20 {
		t.Fatalf("unexpected PTZ speed response: %#v", speedResponse)
	}
}

func parseSingleDirectionalDefenseResponse(t *testing.T, responses [][]byte) protocol.DirectionalDefenseFrame {
	t.Helper()
	if len(responses) != 1 {
		t.Fatalf("expected one response, got %d", len(responses))
	}
	response, err := protocol.ParseDirectionalDefenseFrame(responses[0])
	if err != nil {
		t.Fatalf("parse response: %v", err)
	}
	return response
}
