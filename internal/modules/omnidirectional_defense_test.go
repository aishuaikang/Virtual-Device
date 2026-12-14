package modules

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/mocks"
	"virtual-device-ui/internal/protocol"
)

func newOmnidirectionalDefensePipeTest(t *testing.T) (*omnidirectionalDefense, *omnidirectionalDefenseClientSession, net.Conn, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	module := &omnidirectionalDefense{
		deviceId:   2345,
		title:      "test omnidirectional defense",
		config:     &config.Config{},
		generator:  mocks.NewOmnidirectionalDefenseDataGenerator(2345, 10),
		ctx:        ctx,
		cancel:     cancel,
		clients:    make(map[string]*omnidirectionalDefenseClientSession),
		simulation: config.OmnidirectionalDefenseConfig{FaultMode: config.OmnidirectionalDefenseFaultNormal, FaultChannel: 1},
	}
	session, created := module.getOrCreateSession("test-server")
	if !created {
		t.Fatal("session was not created")
	}
	client, server := net.Pipe()
	if !module.attachSessionConn("test-server", session, client) {
		t.Fatal("connection was not attached")
	}
	moduleDone := make(chan struct{})
	go func() {
		module.Start()
		close(moduleDone)
	}()
	return module, session, server, func() {
		module.Stop()
		server.Close()
		<-moduleDone
	}
}

func startOmnidirectionalDefensePipeReceiver(module *omnidirectionalDefense, session *omnidirectionalDefenseClientSession) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		module.handleDataReception("test-server", session)
		close(done)
	}()
	return done
}

func sendOmnidirectionalDefensePowerCommand(t *testing.T, server net.Conn, enabled byte) {
	t.Helper()
	if err := server.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	request := (&protocol.OmnidirectionalDefensePacket{
		Header: protocol.ProtocolHeader,
		ID:     2345,
		Length: 8,
		Cmd:    protocol.CmdSetPower,
		Data:   []byte{enabled, 0x21},
		Tail:   protocol.ProtocolTail,
	}).ToBytes()
	if _, err := server.Write(request); err != nil {
		t.Fatalf("write power command after idle: %v", err)
	}
	response := make([]byte, 7)
	if _, err := io.ReadFull(server, response); err != nil {
		t.Fatalf("read power response: %v", err)
	}
	packet, err := protocol.ParseOmnidirectionalDefensePacket(response)
	if err != nil || packet.Cmd != protocol.CmdSetPower || packet.Data[0] != 0 {
		t.Fatalf("unexpected power response: %x, error=%v", response, err)
	}
}

func TestOmnidirectionalDefenseIdleConnectionSurvivesUnattendedCycles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		synctest.Wait()

		// A connected device can wait for targets without receiving any commands.
		time.Sleep(2 * time.Minute)
		if got := module.ConnectedCount(); got != 1 {
			t.Fatalf("idle connection was removed: connected=%d", got)
		}

		done := startOmnidirectionalDefensePipeReceiver(module, session)
		for range 2 {
			sendOmnidirectionalDefensePowerCommand(t, server, 1)
			time.Sleep(time.Minute)
			sendOmnidirectionalDefensePowerCommand(t, server, 0)
			time.Sleep(time.Minute)
		}
		// Read deadlines must also allow long standby on the same connection.
		time.Sleep(10 * time.Minute)
		sendOmnidirectionalDefensePowerCommand(t, server, 1)
		module.Stop()
		<-done
	})
}

func TestOmnidirectionalDefenseStopInterruptsBlockedIO(t *testing.T) {
	for _, blockedWrite := range []bool{false, true} {
		name := "read"
		if blockedWrite {
			name = "write"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
				defer stop()
				done := startOmnidirectionalDefensePipeReceiver(module, session)
				if blockedWrite {
					request := (&protocol.OmnidirectionalDefensePacket{
						Header: protocol.ProtocolHeader, ID: 2345, Length: 8,
						Cmd: protocol.CmdSetPower, Data: []byte{1, 0x21}, Tail: protocol.ProtocolTail,
					}).ToBytes()
					if _, err := server.Write(request); err != nil {
						t.Fatal(err)
					}
				}
				synctest.Wait()
				stopped := make(chan struct{})
				go func() {
					module.Stop()
					close(stopped)
				}()
				select {
				case <-stopped:
				case <-time.After(time.Second):
					t.Fatal("Stop was blocked by network I/O")
				}
				<-done
				if got := module.ConnectedCount(); got != 0 {
					t.Fatalf("connections remain after Stop: %d", got)
				}
			})
		})
	}
}

func TestOmnidirectionalDefenseDisconnectAllowsNewSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		done := startOmnidirectionalDefensePipeReceiver(module, session)
		synctest.Wait()
		server.Close()
		<-done
		if got := module.ConnectedCount(); got != 0 {
			t.Fatalf("disconnected session remains active: %d", got)
		}
		replacement, created := module.getOrCreateSession("test-server")
		if !created || replacement == session || replacement.ctx.Err() != nil {
			t.Fatal("could not create a fresh session after disconnect")
		}
		client, nextServer := net.Pipe()
		defer nextServer.Close()
		if !module.attachSessionConn("test-server", replacement, client) {
			t.Fatal("could not attach replacement connection")
		}
		nextDone := startOmnidirectionalDefensePipeReceiver(module, replacement)
		// Late cleanup from the old receiver must not remove its replacement.
		module.markSessionDisconnected("test-server", session)
		sendOmnidirectionalDefensePowerCommand(t, nextServer, 1)
		module.Stop()
		<-nextDone
	})
}

func TestOmnidirectionalDefenseStoppedModuleRejectsLateConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, _, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		module.Stop()
		client, server := net.Pipe()
		defer client.Close()
		defer server.Close()
		if module.attachSessionConn("test-server", session, client) {
			t.Fatal("stopped module accepted an old session connection")
		}
		if _, created := module.getOrCreateSession("test-server"); created {
			t.Fatal("stopped module created a new session")
		}
	})
}

func omnidirectionalDefenseTestWire(cmd byte, data []byte) []byte {
	return (&protocol.OmnidirectionalDefensePacket{
		Header: protocol.ProtocolHeader, ID: 2345, Length: uint8(6 + len(data)),
		Cmd: cmd, Data: data, Tail: protocol.ProtocolTail,
	}).ToBytes()
}

func readOmnidirectionalDefenseResponse(t *testing.T, server net.Conn) *protocol.OmnidirectionalDefensePacket {
	t.Helper()
	server.SetReadDeadline(time.Now().Add(time.Second))
	header := make([]byte, 4)
	if _, err := io.ReadFull(server, header); err != nil {
		t.Fatal(err)
	}
	if header[3] < 6 {
		t.Fatalf("invalid response header: %x", header)
	}
	wire := make([]byte, int(header[3]))
	copy(wire, header)
	if _, err := io.ReadFull(server, wire[4:]); err != nil {
		t.Fatal(err)
	}
	packet, err := protocol.ParseOmnidirectionalDefensePacket(wire)
	if err != nil {
		t.Fatal(err)
	}
	return packet
}

func assertOmnidirectionalDefenseChannels(t *testing.T, packet *protocol.OmnidirectionalDefensePacket, stuckChannel int, enabled byte) {
	t.Helper()
	if packet.Cmd != protocol.CmdQueryModules || len(packet.Data) != 110 {
		t.Fatalf("expected full ten-channel status: %+v", packet)
	}
	for i := range 10 {
		want := enabled
		if i+1 == stuckChannel {
			want = 1
		}
		data := packet.Data[i*11 : (i+1)*11]
		if data[6] != want || data[8] != 8 || (want == 0 && data[4] != 0) {
			t.Fatalf("channel %d = %x, expected switch %d and normal alarm", i+1, data, want)
		}
	}
}

func TestOmnidirectionalDefenseFragmentedCommand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		done := startOmnidirectionalDefensePipeReceiver(module, session)
		wire := omnidirectionalDefenseTestWire(protocol.CmdSetPower, bytes.Repeat([]byte{1, 0x30}, 10))
		for _, value := range wire {
			if _, err := server.Write([]byte{value}); err != nil {
				t.Fatal(err)
			}
		}
		if ack := readOmnidirectionalDefenseResponse(t, server); ack.Cmd != 4 || ack.Data[0] != 0 {
			t.Fatalf("unexpected ACK: %+v", ack)
		}
		server.Write(omnidirectionalDefenseTestWire(protocol.CmdQueryModules, nil))
		assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, server), 0, 1)
		module.Stop()
		<-done
	})
}

func TestOmnidirectionalDefenseInstantSwitchBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		done := startOmnidirectionalDefensePipeReceiver(module, session)
		var burst []byte
		for range 100 {
			// No wait, ACK or query between ON and OFF: send them in the same burst.
			burst = append(burst, omnidirectionalDefenseTestWire(4, bytes.Repeat([]byte{1, 0x30}, 10))...)
			burst = append(burst, omnidirectionalDefenseTestWire(4, bytes.Repeat([]byte{0, 0x30}, 10))...)
			burst = append(burst, omnidirectionalDefenseTestWire(5, nil)...)
		}
		written := make(chan error, 1)
		go func() {
			_, err := server.Write(burst)
			written <- err
		}()
		for range 100 {
			for range 2 {
				if ack := readOmnidirectionalDefenseResponse(t, server); ack.Cmd != 4 || len(ack.Data) != 1 || ack.Data[0] != 0 {
					t.Fatalf("unexpected ACK: %+v", ack)
				}
			}
			assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, server), 0, 0)
		}
		if err := <-written; err != nil {
			t.Fatal(err)
		}
		module.Stop()
		<-done
	})
}

func TestOmnidirectionalDefenseDroppedResponsesPreserveExecution(t *testing.T) {
	for _, mode := range []string{config.OmnidirectionalDefenseFaultDropACK, config.OmnidirectionalDefenseFaultDropStatus, config.OmnidirectionalDefenseFaultSilent} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
				defer stop()
				done := startOmnidirectionalDefensePipeReceiver(module, session)
				settings := module.simulation
				settings.FaultMode = mode
				if err := module.UpdateSimulation(settings); err != nil {
					t.Fatal(err)
				}
				server.Write(omnidirectionalDefenseTestWire(4, bytes.Repeat([]byte{1, 0x30}, 10)))
				if mode == config.OmnidirectionalDefenseFaultDropStatus {
					readOmnidirectionalDefenseResponse(t, server)
					server.Write(omnidirectionalDefenseTestWire(5, nil))
				}
				server.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
				var data [1]byte
				if _, err := server.Read(data[:]); err == nil {
					t.Fatal("fault mode returned a suppressed response")
				} else if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
					t.Fatalf("expected silence on a live connection: %v", err)
				}
				settings.FaultMode = config.OmnidirectionalDefenseFaultNormal
				if err := module.UpdateSimulation(settings); err != nil {
					t.Fatal(err)
				}
				server.Write(omnidirectionalDefenseTestWire(5, nil))
				assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, server), 0, 1)
				module.Stop()
				<-done
			})
		})
	}
}

func TestOmnidirectionalDefenseReadbackFaults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		done := startOmnidirectionalDefensePipeReceiver(module, session)
		settings := module.simulation
		settings.FaultMode, settings.FaultChannel = config.OmnidirectionalDefenseFaultStuckOn, 3
		if err := module.UpdateSimulation(settings); err != nil {
			t.Fatal(err)
		}
		server.Write(omnidirectionalDefenseTestWire(4, bytes.Repeat([]byte{0, 0x30}, 10)))
		if ack := readOmnidirectionalDefenseResponse(t, server); ack.Data[0] != 0 {
			t.Fatal("stuck-on fault should ACK the command before readback exposes it")
		}
		server.Write(omnidirectionalDefenseTestWire(5, nil))
		assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, server), 3, 0)

		settings.FaultMode = config.OmnidirectionalDefenseFaultPartialStatus
		if err := module.UpdateSimulation(settings); err != nil {
			t.Fatal(err)
		}
		server.Write(omnidirectionalDefenseTestWire(5, nil))
		if packet := readOmnidirectionalDefenseResponse(t, server); packet.Length != 105 || len(packet.Data) != 99 {
			t.Fatalf("partial status must contain nine complete channels: %+v", packet)
		}
		settings.FaultMode = config.OmnidirectionalDefenseFaultNormal
		if err := module.UpdateSimulation(settings); err != nil {
			t.Fatal(err)
		}
		server.Write(omnidirectionalDefenseTestWire(5, nil))
		assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, server), 3, 0)
		server.Write(omnidirectionalDefenseTestWire(4, bytes.Repeat([]byte{0, 0x30}, 10)))
		readOmnidirectionalDefenseResponse(t, server)
		server.Write(omnidirectionalDefenseTestWire(5, nil))
		assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, server), 0, 0)
		module.Stop()
		<-done
	})
}

func TestOmnidirectionalDefenseNetworkFaultPreservesStateUntilRecoveryOFF(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		done := startOmnidirectionalDefensePipeReceiver(module, session)
		server.Write(omnidirectionalDefenseTestWire(4, bytes.Repeat([]byte{1, 0x30}, 10)))
		readOmnidirectionalDefenseResponse(t, server)
		settings := module.simulation
		settings.FaultMode = config.OmnidirectionalDefenseFaultDisconnected
		if err := module.UpdateSimulation(settings); err != nil {
			t.Fatal(err)
		}
		<-done
		if module.ConnectedCount() != 0 {
			t.Fatal("disconnected mode kept the old socket")
		}
		if _, created := module.getOrCreateSession("test-server"); created {
			t.Fatal("network fault allowed a reconnect")
		}
		assertOmnidirectionalDefenseChannels(t, module.generator.GenerateModuleInfoPacket(), 0, 1)
		settings.FaultMode = config.OmnidirectionalDefenseFaultNormal
		if err := module.UpdateSimulation(settings); err != nil {
			t.Fatal(err)
		}
		replacement, created := module.getOrCreateSession("test-server")
		if !created {
			t.Fatal("reconnect was rejected after network recovery")
		}
		client, nextServer := net.Pipe()
		defer nextServer.Close()
		if !module.attachSessionConn("test-server", replacement, client) {
			t.Fatal("could not attach the new socket")
		}
		nextDone := startOmnidirectionalDefensePipeReceiver(module, replacement)
		module.markSessionDisconnected("test-server", session)
		nextServer.Write(omnidirectionalDefenseTestWire(5, nil))
		assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, nextServer), 0, 1)
		nextServer.Write(omnidirectionalDefenseTestWire(4, bytes.Repeat([]byte{0, 0x30}, 10)))
		readOmnidirectionalDefenseResponse(t, nextServer)
		nextServer.Write(omnidirectionalDefenseTestWire(5, nil))
		assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, nextServer), 0, 0)
		module.Stop()
		<-nextDone
	})
}

func TestOmnidirectionalDefenseStopCancelsResponseDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		settings := module.simulation
		settings.ResponseDelayMS = 10000
		if err := module.UpdateSimulation(settings); err != nil {
			t.Fatal(err)
		}
		done := startOmnidirectionalDefensePipeReceiver(module, session)
		server.Write(omnidirectionalDefenseTestWire(5, nil))
		synctest.Wait()
		before := time.Now()
		module.Stop()
		<-done
		if time.Since(before) >= time.Second {
			t.Fatal("Stop waited for the artificial response delay")
		}
	})
}

func TestOmnidirectionalDefenseResponseDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		module, session, server, stop := newOmnidirectionalDefensePipeTest(t)
		defer stop()
		settings := module.simulation
		settings.ResponseDelayMS = 500
		if err := module.UpdateSimulation(settings); err != nil {
			t.Fatal(err)
		}
		done := startOmnidirectionalDefensePipeReceiver(module, session)
		before := time.Now()
		server.Write(omnidirectionalDefenseTestWire(5, nil))
		assertOmnidirectionalDefenseChannels(t, readOmnidirectionalDefenseResponse(t, server), 0, 0)
		if elapsed := time.Since(before); elapsed != 500*time.Millisecond {
			t.Fatalf("response delay = %v, want 500ms", elapsed)
		}
		module.Stop()
		<-done
	})
}

func TestOmnidirectionalDefenseRejectsRuntimeConnectionChanges(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*config.OmnidirectionalDefenseConfig)
	}{
		{"device ID", func(c *config.OmnidirectionalDefenseConfig) { c.DeviceID++ }},
		{"hosts", func(c *config.OmnidirectionalDefenseConfig) { c.Hosts = []string{"other-server"} }},
		{"port", func(c *config.OmnidirectionalDefenseConfig) { c.Port++ }},
		{"enabled", func(c *config.OmnidirectionalDefenseConfig) { c.Enabled = !c.Enabled }},
		{"invalid delay", func(c *config.OmnidirectionalDefenseConfig) { c.ResponseDelayMS = -1 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			module, _, _, stop := newOmnidirectionalDefensePipeTest(t)
			defer stop()
			settings := module.simulation
			settings.FaultMode = config.OmnidirectionalDefenseFaultDisconnected
			tt.change(&settings)
			if err := module.UpdateSimulation(settings); err == nil {
				t.Fatal("invalid runtime edit was accepted")
			}
			if module.ConnectedCount() != 1 {
				t.Fatal("rejected edit disconnected the module")
			}
		})
	}
}

func TestOmnidirectionalDefenseRejectsUnknownCommands(t *testing.T) {
	module, _, _, stop := newOmnidirectionalDefensePipeTest(t)
	defer stop()
	for _, cmd := range []byte{0, 0xff} {
		if response := module.handleCommand(&protocol.OmnidirectionalDefensePacket{Cmd: cmd}); response != nil {
			t.Fatalf("unknown command 0x%02x returned a fake ACK: %+v", cmd, response)
		}
	}
}
