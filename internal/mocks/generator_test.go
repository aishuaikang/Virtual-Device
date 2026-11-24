package mocks

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"

	"github.com/brianvoe/gofakeit/v7"
)

func TestGenerateSerialWithBatchUsesRIDCompatibleFormat(t *testing.T) {
	generator := &mockDataGenerator{}
	tests := []struct {
		name    string
		batchNo int
		seqNo   int
		want    string
	}{
		{name: "first batch", batchNo: 1, seqNo: 1, want: "B000001S0001"},
		{name: "later batch", batchNo: 42, seqNo: 99, want: "B000042S0099"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := generator.generateSerialWithBatch(tt.batchNo, tt.seqNo)
			if got != tt.want {
				t.Fatalf("generateSerialWithBatch(%d, %d) = %q, want %q", tt.batchNo, tt.seqNo, got, tt.want)
			}
			assertBackendCompatibleRIDSerial(t, got)
		})
	}
}

func TestGenerateRIDAddsDJIPrefixOnce(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	config.SetGlobalConfig(config.DefaultConfig())

	tests := []struct {
		name   string
		model  string
		serial string
		want   string
	}{
		{name: "non-DJI keeps base serial", model: "EVO Nano+", serial: "B000001S0001", want: "B000001S0001"},
		{name: "DJI gets prefix", model: "Mini 3 Pro", serial: "B000001S0002", want: "1581B000001S0002"},
		{name: "DJI keeps existing prefix", model: "Mini 3 Pro", serial: "1581B000001S0003", want: "1581B000001S0003"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			generator := &mockDataGenerator{faker: gofakeit.New(1)}
			rid := generator.generateRID(&DroneInfo{
				Serial:   tt.serial,
				Model:    tt.model,
				Freq:     2437,
				RSSI:     -70,
				DroneGPS: GPS{Lat: 28.2378405, Lng: 117.1143221},
			})

			if rid.Serial != tt.want {
				t.Fatalf("RID serial = %q, want %q", rid.Serial, tt.want)
			}
			if rid.SSID != tt.want {
				t.Fatalf("RID SSID = %q, want %q", rid.SSID, tt.want)
			}
			assertBackendCompatibleRIDSerial(t, rid.Serial)
		})
	}
}

func assertBackendCompatibleRIDSerial(t *testing.T, serial string) {
	t.Helper()

	normalized := serial
	if !strings.HasPrefix(normalized, ridSerialPrefix) {
		normalized = ridSerialPrefix + normalized
	}

	suffix := strings.TrimPrefix(normalized, ridSerialPrefix)
	if len(suffix) < 12 {
		t.Fatalf("RID serial suffix %q is shorter than 12 characters", suffix)
	}
	for _, r := range suffix {
		if (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			t.Fatalf("RID serial %q contains non-alphanumeric suffix character %q", serial, r)
		}
	}
}

func TestDetectionDroneDistanceUsesElapsedTime(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	config.SetGlobalConfig(config.DefaultConfig())

	for _, tt := range []struct {
		name    string
		count   int
		elapsed time.Duration
	}{
		{name: "single target with fast reports", count: 1, elapsed: 250 * time.Millisecond},
		{name: "three targets taking turns", count: 3, elapsed: 2 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Unix(100, 0)
			g := newMockDataGenerator(tt.count, true)
			g.now = func() time.Time { return now }
			for range tt.count {
				g.GenerateDetectionData(2000, nil)
			}
			positions := make([]GPS, tt.count)
			for i, drone := range g.droneList {
				positions[i] = drone.DroneGPS
			}

			now = now.Add(tt.elapsed)
			for range tt.count {
				g.GenerateDetectionData(2000, nil)
			}
			for i, drone := range g.droneList {
				start, end := positions[i], drone.DroneGPS
				got := utils.CalculateDistance(start.Lat, start.Lng, end.Lat, end.Lng)
				want := drone.Speed * tt.elapsed.Seconds()
				if math.Abs(got-want) > 0.001 {
					t.Errorf("drone %d moved %.3f m in %s, want %.3f m", i, got, tt.elapsed, want)
				}
			}
		})
	}
}

func TestGenerateDetectionDataMixesSignalSNAndMovingGPSWithLegacyPackets(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{Serial: "03Z1549901", Model: "Mini 3 Pro", Freq: 5745, RSSI: -56, DroneGPS: config.GPS{Lng: 121.513321, Lat: 31.334805}},
		{Serial: "03Z1549902", Model: "Mini 3 Pro", Freq: 5745, RSSI: -60, DroneGPS: config.GPS{Lng: 121.513322, Lat: 31.334806}},
	}
	config.SetGlobalConfig(cfg)
	generator := newMockDataGenerator(2, false)
	now := time.Unix(100, 0)
	generator.now = func() time.Time { return now }
	var previousGPS string
	positioned, legacy := 0, 0
	for range 4 {
		now = now.Add(time.Second)
		packet := generator.GenerateDetectionData(32538, nil).(*SpectrumData)
		fields := make(map[string]string)
		for _, field := range packet.ExtraFields {
			fields[field.Key] = field.Value
		}
		if fields["sn"] == "" {
			legacy++
			if fields["drone_GPS"] != "" {
				t.Fatalf("GPS packet must always include a signal SN: %q", packet.String())
			}
			continue
		}
		positioned++
		if fields["sn"] != "03Z1549901" {
			t.Fatalf("signal SN changed between packets: %q", packet.String())
		}
		var wantGPS GPS
		for _, drone := range generator.droneList {
			if drone.Serial == fields["sn"] {
				wantGPS = drone.DroneGPS
			}
		}
		want := fmt.Sprintf("%.6f,%.6f", wantGPS.Lng, wantGPS.Lat)
		if fields["drone_GPS"] != want || !strings.Contains(packet.String(), "drone_GPS="+want+",") {
			t.Fatalf("packet must use current longitude,latitude: %q, want %q", packet.String(), want)
		}
		if previousGPS == want {
			t.Fatalf("GPS did not move between packets: %q", want)
		}
		previousGPS = want
	}
	if positioned != 2 || legacy != 2 {
		t.Fatalf("want both packet formats in each scan round, got positioned=%d, legacy=%d", positioned, legacy)
	}
}

func TestGenerateDetectionDataKeepsPacketFormatsAfterRefresh(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = nil
	config.SetGlobalConfig(cfg)
	generator := NewMockDataGenerator(2)
	for round := range 2 {
		positioned := 0
		for range 2 {
			packet := generator.GenerateDetectionData(32538, nil).String()
			if strings.Contains(packet, "drone_GPS=") {
				positioned++
				if !strings.Contains(packet, "sn=") {
					t.Fatalf("round %d GPS packet has no signal SN: %q", round, packet)
				}
			}
		}
		if positioned != 1 {
			t.Fatalf("round %d has %d GPS packets, want 1", round, positioned)
		}
		generator.RefreshRandomDrones()
	}
}

func TestManualHeadingSurvivesPredefinedDroneRefresh(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.MaxDistanceFromCenterPoint = 1
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{Serial: "TEST-0001", Model: "Mini 3 Pro", Freq: 5745, RSSI: -56, DroneGPS: config.GPS{Lng: 121.513321, Lat: 31.334805}},
	}
	config.SetGlobalConfig(cfg)
	g := newMockDataGenerator(3, true)
	now := time.Unix(100, 0)
	g.now = func() time.Time { return now }
	initial := g.DroneSnapshots(2000)
	if initial[1].Position != nil || initial[1].SignalID == "" {
		t.Fatalf("expected a signal-only target with an ID, got %+v", initial[1])
	}
	if found, err := g.SetDroneFlight(initial[1].ID, 90, nil, true); !found || err == nil {
		t.Fatalf("signal-only target accepted heading: found=%v err=%v", found, err)
	}
	for _, invalid := range []float64{-1, 361, math.NaN(), math.Inf(1)} {
		if found, err := g.SetDroneFlight(initial[0].ID, invalid, nil, true); !found || err == nil {
			t.Fatalf("accepted heading %v: found=%v err=%v", invalid, found, err)
		}
	}
	const heading = 137.5
	if found, err := g.SetDroneFlight(initial[0].ID, heading, nil, true); !found || err != nil {
		t.Fatalf("set heading: found=%v err=%v", found, err)
	}
	now = now.Add(time.Second)
	for range len(initial) {
		g.GenerateDetectionData(2000, nil)
	}
	before := g.DroneSnapshots(2000)[0]
	if before.Heading == nil || *before.Heading != heading || !before.Manual {
		t.Fatalf("first report did not retain the selected heading: %+v", before)
	}
	if bearing := utils.CalculateBearing(initial[0].Position.Lat, initial[0].Position.Lng, before.Position.Lat, before.Position.Lng); math.Abs(bearing-heading) > 0.01 {
		t.Fatalf("position moved toward %.2f°, want %.2f°", bearing, heading)
	}
	g.RefreshRandomDrones()
	after := g.DroneSnapshots(2000)
	if after[0].ID != before.ID || !after[0].Manual || after[0].Position == nil || *after[0].Position != *before.Position {
		t.Fatalf("refresh changed the predefined target: before=%+v after=%+v", before, after[0])
	}
	if found, err := g.SetDroneFlight(initial[2].ID, 180, nil, true); found || err != nil {
		t.Fatalf("expired target accepted heading: found=%v err=%v", found, err)
	}
	if found, err := g.SetDroneFlight(before.ID, 0, nil, false); !found || err != nil || g.DroneSnapshots(2000)[0].Manual {
		t.Fatalf("resume automatic flight: found=%v err=%v", found, err)
	}
}

func TestManualDroneFlightChangesSpeedAndHeadingAtCommandTime(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.Analysis.EmptyPacketProbability = 0
	start := config.GPS{Lng: 121.513321, Lat: 31.334805}
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{Serial: "TEST-0001", Model: "Air 2S", Type: "DID", Freq: 5745, RSSI: -56, DroneGPS: start},
	}
	config.SetGlobalConfig(cfg)
	now := time.Unix(100, 0)
	g := newMockDataGenerator(1, false)
	g.now = func() time.Time { return now }
	g.GenerateAnalysisData(2000)
	id := g.DroneSnapshots(2000)[0].ID
	setFlight := func(heading, speed float64) {
		t.Helper()
		if found, err := g.SetDroneFlight(id, heading, &speed, true); !found || err != nil {
			t.Fatalf("set flight: found=%v err=%v", found, err)
		}
	}

	for _, invalid := range []float64{-1, 31, math.NaN(), math.Inf(1)} {
		if found, err := g.SetDroneFlight(id, 0, &invalid, true); !found || err == nil {
			t.Fatalf("accepted invalid speed %v: found=%v err=%v", invalid, found, err)
		}
	}
	reports := NewDroneReports(g)
	setFlight(90, 20)
	now = now.Add(500 * time.Millisecond)
	setFlight(0, 24)
	if live := g.DroneSnapshots(2000)[0]; live.Position == nil || *live.Position != start || live.Speed == nil || *live.Speed != 24 {
		t.Fatalf("unexpected status before next report: %+v", live)
	}
	now = now.Add(500 * time.Millisecond)
	packet := reports.Generate(2000).String()
	live := g.DroneSnapshots(2000)[0]
	if live.Position == nil {
		t.Fatal("missing reported position")
	}
	lat, lng := utils.CalculateDestination(start.Lat, start.Lng, 10, 90)
	lat, lng = utils.CalculateDestination(lat, lng, 12, 0)
	if distance := utils.CalculateDistance(live.Position.Lat, live.Position.Lng, lat, lng); distance > 0.001 {
		t.Fatalf("position after changing direction and speed was %.3f m from expected", distance)
	}
	if !strings.Contains(packet, "EastV=0.0, NothV=24.0,UpV=0.0,") {
		t.Fatalf("DID report did not carry the commanded velocity: %s", packet)
	}

	setFlight(0, 0)
	now = now.Add(2 * time.Second)
	reports.Generate(2000)
	hover := g.DroneSnapshots(2000)[0]
	if *hover.Position != *live.Position || hover.Speed == nil || *hover.Speed != 0 {
		t.Fatalf("hover should hold position at zero speed: %+v", hover)
	}
	if found, err := g.SetDroneFlight(id, 0, nil, false); !found || err != nil {
		t.Fatalf("resume automatic flight: found=%v err=%v", found, err)
	}
	now = now.Add(time.Minute)
	reports.Generate(2000)
	reconnected := g.DroneSnapshots(2000)[0]
	if *reconnected.Position != *hover.Position || reconnected.Manual {
		t.Fatalf("resume after a reporting gap should retain position: %+v", reconnected)
	}
	now = now.Add(time.Second)
	reports.Generate(2000)
	if next := g.DroneSnapshots(2000)[0]; *next.Position == *reconnected.Position || next.Manual || next.Speed == nil || *next.Speed < 1 || *next.Speed > 10 {
		t.Fatalf("automatic flight did not resume: %+v", next)
	}
}

func TestAnalysisDroneSnapshotUsesRIDReportIdentity(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.Analysis.EmptyPacketProbability = 0
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{Serial: "TEST00000001", Model: "Mini 3 Pro", Type: "RID", Freq: 2437, RSSI: -55},
	}
	config.SetGlobalConfig(cfg)
	g := NewMockDataGenerator(1)
	id := g.DroneSnapshots(2000)[0].ID
	speed := 18.5
	if found, err := g.SetDroneFlight(id, 360, &speed, true); !found || err != nil {
		t.Fatalf("set heading: found=%v err=%v", found, err)
	}
	packet := NewDroneReports(g).Generate(2000).String()
	drone := g.DroneSnapshots(2000)[0]
	if drone.ID != id || drone.Serial != "1581TEST00000001" || drone.Protocol != "RID" || drone.SampleAt == "" || drone.Position == nil || drone.Heading == nil || *drone.Heading != 0 || drone.Speed == nil || *drone.Speed != speed {
		t.Fatalf("unexpected RID snapshot: %+v", drone)
	}
	for _, field := range []string{
		"serial=" + drone.Serial + ",",
		fmt.Sprintf("drone_GPS=%.6f,%.6f,", drone.Position.Lng, drone.Position.Lat),
		fmt.Sprintf("rssi=%.0f, freq=%.1f", drone.RSSI, drone.Freq),
		"speed=18.5, Vspeed=0.0, direc=0,",
	} {
		if !strings.Contains(packet, field) {
			t.Fatalf("latest RID report missing %q: %s", field, packet)
		}
	}
}

func TestDroneRSSIFollowsDistanceToReceiver(t *testing.T) {
	const baseRSSI = -60
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.Analysis.EmptyPacketProbability = 0
	cfg.Analysis.O3PlusO4DataFile = nil
	config.SetGlobalConfig(cfg)

	center := cfg.CenterPoint
	near := config.GPS{Lat: center.Lat + 0.002, Lng: center.Lng}
	far := config.GPS{Lat: center.Lat + 0.02, Lng: center.Lng}
	for _, tt := range []struct {
		name, protocol, model string
		detection             bool
	}{
		{name: "detection", protocol: "RID", model: "Air 2S", detection: true},
		{name: "RID", protocol: "RID", model: "Air 2S"},
		{name: "DID", protocol: "DID", model: "Air 2S"},
		{name: "encrypted DID", protocol: "DID", model: "Mini 3 Pro"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg.PredefinedDrones = []config.PredefinedDrone{{
				Serial: "TEST00000001", Model: tt.model, Type: tt.protocol,
				Freq: 2437, RSSI: baseRSSI, DroneGPS: far,
			}}
			g := newMockDataGenerator(1, tt.detection)
			g.faker = gofakeit.New(1)
			g.now = func() time.Time { return time.Unix(100, 0) }
			initial := g.DroneSnapshots(2000)[0].RSSI
			sampleAt := func(position config.GPS) float64 {
				t.Helper()
				g.droneList[0].DroneGPS = GPS{Lat: position.Lat, Lng: position.Lng}
				var packet fmt.Stringer
				precision := 0
				if tt.detection {
					packet = g.GenerateDetectionData(2000, nil)
					precision = 1
				} else {
					packet = g.GenerateAnalysisData(2000)
				}
				rssi := g.DroneSnapshots(2000)[0].RSSI
				wire := packet.String()
				want := fmt.Sprintf("rssi=%.*f,", precision, rssi)
				if i := strings.LastIndex(wire, "rssi="); i < 0 || !strings.HasPrefix(wire[i:], want) {
					t.Fatalf("report does not match list RSSI %s: %s", want, wire)
				}
				return rssi
			}

			farRSSI, nearRSSI, centerRSSI := sampleAt(far), sampleAt(near), sampleAt(center)
			if !(farRSSI < nearRSSI && nearRSSI < centerRSSI) || centerRSSI != baseRSSI {
				t.Fatalf("want signal to rise to %d dBm at receiver, got far=%g near=%g center=%g",
					baseRSSI, farRSSI, nearRSSI, centerRSSI)
			}
			if again := sampleAt(far); initial != farRSSI || again != farRSSI {
				t.Fatalf("same position has different RSSI: initial=%g first=%g again=%g", initial, farRSSI, again)
			}
		})
	}
}

func TestGenerateDetectionDataSimulatesDirectionInternally(t *testing.T) {
	originalCfg := config.GetConfig()
	defer config.SetGlobalConfig(originalCfg)

	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{
			Serial: "TEST-DIRECTION-001",
			Model:  "Autel EVO II",
			Freq:   2450,
			RSSI:   -65,
			Type:   "AUTO",
		},
	}
	config.SetGlobalConfig(cfg)

	generator := NewMockDataGenerator(1)
	command := &utils.DetectionCommand{
		Action: utils.ActionStart,
		Freq:   2450,
		Switch: 1,
	}

	first := generator.GenerateDetectionData(2000, command).String()
	second := generator.GenerateDetectionData(2000, command).String()

	for _, data := range []string{first, second} {
		if !strings.Contains(data, "device=2000") ||
			!strings.Contains(data, "freq=2450.0") ||
			!strings.Contains(data, "rssi=") ||
			!strings.Contains(data, "gpio=") {
			t.Fatalf("expected internally generated direction sample, got %q", data)
		}
	}

	if first == second {
		t.Fatalf("expected direction samples to vary across GPIO/RSSI values, got identical samples %q", first)
	}
}

func TestDetectionRSSIUsesHeartbeatPosition(t *testing.T) {
	originalCfg := config.GetConfig()
	t.Cleanup(func() { config.SetGlobalConfig(originalCfg) })
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{{
		Serial: "TEST00000001", Model: "Air 2S", Type: "RID", Freq: 2437, RSSI: -60,
	}}
	config.SetGlobalConfig(cfg)
	g := newMockDataGenerator(1, true)
	g.faker = gofakeit.New(1)

	heartbeat := g.GenerateDirectionHeartbeatData(2000).(*DirectionHeart)
	drone := g.droneList[0]
	drone.DroneGPS = GPS{Lat: heartbeat.Latitude, Lng: heartbeat.Longitude}
	if packet := g.GenerateDetectionData(2000, nil).(*SpectrumData); packet.RSSI != -60 {
		t.Fatalf("RSSI at the reported receiver position = %g, want -60", packet.RSSI)
	}

	command := &utils.DetectionCommand{Action: utils.ActionStart, Freq: 2437, Switch: 1}
	near := g.GenerateDetectionData(2000, command).(*SpectrumData)
	drone.DroneGPS.Lat += 0.02
	for range 7 {
		g.GenerateDetectionData(2000, command)
	}
	far := g.GenerateDetectionData(2000, command).(*SpectrumData)
	if near.RSSI <= far.RSSI {
		t.Fatalf("same antenna should report stronger signal near the receiver: near=%g far=%g", near.RSSI, far.RSSI)
	}
}

func TestGenerateSpectrumFrameMatchesDetectorProtocol(t *testing.T) {
	generator := NewMockDataGenerator(0)
	command := &utils.DetectionCommand{
		Action:    utils.ActionStart,
		FFTSize:   64,
		BandStart: 3600,
		BandStop:  5800,
	}

	frame := generator.GenerateSpectrumFrame(command)
	if len(frame) != 4+64*2 {
		t.Fatalf("expected spectrum frame length 132, got %d", len(frame))
	}

	freqKHz := binary.BigEndian.Uint32(frame[:4])
	if freqKHz != 3600*1000+2320 {
		t.Fatalf("expected frequency header 3602320kHz, got %d", freqKHz)
	}

	for i := 0; i < 64; i++ {
		raw := binary.BigEndian.Uint16(frame[4+i*2 : 6+i*2])
		power := int(raw)/100 - 180
		if power < -105 || power > -30 {
			t.Fatalf("unexpected power at point %d: raw=%d power=%d", i, raw, power)
		}
	}
}

func TestGenerateSpectrumFrameAdvancesLikeRealDetector(t *testing.T) {
	generator := NewMockDataGenerator(0)
	command := &utils.DetectionCommand{
		Action:    utils.ActionStart,
		FFTSize:   64,
		BandStart: 70,
		BandStop:  6000,
	}

	first := generator.GenerateSpectrumFrame(command)
	second := generator.GenerateSpectrumFrame(command)

	firstFreq := binary.BigEndian.Uint32(first[:4])
	secondFreq := binary.BigEndian.Uint32(second[:4])

	if firstFreq != 70*1000+2320 {
		t.Fatalf("expected first spectrum frame to start at 72.32MHz, got %d", firstFreq)
	}
	if secondFreq-firstFreq != 30*1000 {
		t.Fatalf("expected consecutive spectrum frames to advance by 30MHz, got first=%d second=%d", firstFreq, secondFreq)
	}
}
