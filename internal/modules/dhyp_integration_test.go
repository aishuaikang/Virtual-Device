//go:build integration

package modules

import (
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

func TestDHYPUDPPlatform(t *testing.T) {
	for _, protocol := range []string{config.DHYPProtocolModern, config.DHYPProtocolLegacy} {
		t.Run(protocol, func(t *testing.T) {
			t.Parallel()
			exerciseDHYPPlatform(t, protocol)
		})
	}
}

func exerciseDHYPPlatform(t *testing.T, protocol string) {
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	cfg := config.DefaultConfig().DHYP
	cfg.Host, cfg.Port = "127.0.0.1", server.LocalAddr().(*net.UDPAddr).Port
	cfg.SourceIP, cfg.DeviceID, cfg.Protocol = "127.0.0.1", "模拟-001", protocol
	cfg.Position, cfg.Altitude = &config.GPS{Lat: 28, Lng: 117}, 42
	module, err := NewDHYPModule(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var peer netip.AddrPort
	done := make(chan struct{})
	start := time.Now()
	go func() { module.Start(); close(done) }()
	t.Cleanup(func() {
		module.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("DHYP simulator did not stop")
			return
		}
		if peer.IsValid() {
			rebound, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(peer))
			if err != nil {
				t.Errorf("DHYP source port not released: %v", err)
				return
			}
			rebound.Close()
		}
	})

	// Decode independently of the simulator. The platform discovers the device
	// from the first 600 report and uses that endpoint for all subsequent ACKs.
	read := func(want int, timeout time.Duration) map[string]any {
		t.Helper()
		if err := server.SetReadDeadline(time.Now().Add(timeout)); err != nil {
			t.Fatal(err)
		}
		var buf [65536]byte
		for {
			n, addr, err := server.ReadFromUDPAddrPort(buf[:])
			if err != nil {
				t.Fatalf("waiting for %d: %v", want, err)
			}
			if !peer.IsValid() {
				peer = addr
			}
			if addr != peer || addr.Addr().String() != cfg.SourceIP {
				t.Fatalf("unexpected UDP source %s, want %s", addr, peer)
			}
			if n < 9 || string(buf[:6]) != fmt.Sprintf("FF%04d", n-9) {
				t.Fatalf("invalid DHYP header for %d bytes: %q", n, buf[:min(n, 9)])
			}
			var body map[string]any
			if err := json.Unmarshal(buf[9:n], &body); err != nil {
				t.Fatal(err)
			}
			cmd := string(buf[6:9])
			if cmd == "600" {
				stamp, _ := body["sTime"].(string)
				if _, err := strconv.ParseUint(stamp, 10, 64); len(stamp) != 17 || err != nil || body["sDevNum"] != cfg.DeviceID {
					t.Fatalf("invalid report identity/time: %v, %q", body["sDevNum"], stamp)
				}
				if want != 600 {
					continue // a periodic report can arrive before an ACK
				}
			}
			if cmd != strconv.Itoa(want) {
				t.Fatalf("received %q, want %d", cmd, want)
			}
			return body
		}
	}
	first := read(600, 750*time.Millisecond)
	band, delay := "sWorkStaL1", "fDelayB1I"
	if protocol == config.DHYPProtocolLegacy {
		band, delay = "sWorkStaGPS_L1CA", "fDelayBDS_B1I"
		if _, modern := first["sWorkStaL1"]; modern {
			t.Fatal("legacy report incorrectly identifies a modern device")
		}
	}
	if status, _ := first[band].(string); status == "" || first["dbFixLat"] != 28.0 ||
		first["dbFixLon"] != 117.0 || first["dbFixAlt"] != 42.0 || first["iPASwitch"] != 0.0 {
		t.Fatalf("unexpected initial status: %v", first)
	}
	read(600, 2*time.Second)
	if elapsed := time.Since(start); elapsed < 750*time.Millisecond {
		t.Fatalf("second status arrived after only %v", elapsed)
	}

	sequence := 0
	send := func(cmd int, args map[string]any, wantState int) {
		t.Helper()
		// The platform can also correlate an ACK by endpoint and command alone.
		if cmd != 701 {
			sequence++
			args["sKey"] = fmt.Sprintf("%016x", sequence)
		}
		body, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		packet := fmt.Appendf(nil, "FF%04d%03d%s", len(body), cmd, body)
		if _, err := server.WriteToUDPAddrPort(packet, peer); err != nil {
			t.Fatal(err)
		}
		ack := read(cmd+50, 2*time.Second)
		if ack["iState"] != float64(wantState) || (args["sKey"] != nil && ack["sKey"] != args["sKey"]) {
			t.Fatalf("unexpected ACK for %d: %v", cmd, ack)
		}
	}
	switchPA := func(value int) {
		t.Helper()
		args := map[string]any{"iSwitch": value}
		if protocol == config.DHYPProtocolModern {
			args["iWorkMode"] = value
		}
		send(602, args, 1)
	}
	check := func(fields map[string]float64) {
		t.Helper()
		report := read(600, 2*time.Second)
		for key, want := range fields {
			if report[key] != want {
				t.Fatalf("reported %s = %v, want %v", key, report[key], want)
			}
		}
	}
	send(610, map[string]any{"fCirRadius": 75, "fCirCycle": 90, "iCirRotDir": 1}, 1)
	switchPA(1)
	check(map[string]float64{"iPASwitch": 1, "fCirRadius": 75, "fCirCycle": 90, "iCirRotDir": 1})
	send(602, map[string]any{"iSwitch": 2}, 0)
	switchPA(0)
	check(map[string]float64{"iPASwitch": 0})

	send(608, map[string]any{"fInitSpeedVal": 7, "fInitSpeedHead": 270}, 1)
	switchPA(1)
	check(map[string]float64{"iPASwitch": 1, "fInitSpeedVal": 7, "fInitSpeedHead": 270})
	switchPA(0)

	send(601, map[string]any{"dbLon": 116.2, "dbLat": 39.5, "dbAlt": -10}, 1)
	if protocol == config.DHYPProtocolLegacy {
		send(710, map[string]any{"iSwitch": 0, "fCirRadius": 0, "fCirCycle": 0}, 1)
	}
	switchPA(1)
	check(map[string]float64{"iPASwitch": 1, "dbSimuLon": 116.2, "dbSimuLat": 39.5, "dbSimuAlt": -10})
	send(604, map[string]any{"iType": 0, "iDelay": 333}, 1)
	send(701, map[string]any{"fMaxSpeed": 12}, 1)
	check(map[string]float64{"iPASwitch": 1, "fMaxSpeed": 12, delay: 333})
	send(613, map[string]any{"iYear": 2027, "iMonth": 1, "iDay": 2, "iHour": 3, "iMin": 4, "iSec": 5}, 1)
	switchPA(0)
	check(map[string]float64{"iPASwitch": 0})
}
