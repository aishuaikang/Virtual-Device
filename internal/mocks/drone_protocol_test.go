package mocks

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
)

// Check the serialized report as well as the snapshot used by both windows.
func checkDroneReport(t *testing.T, packet fmt.Stringer, row DroneSnapshot) {
	t.Helper()
	if packet == nil {
		t.Fatal("missing target report")
	}
	count := 0
	for line := range strings.SplitSeq(packet.String(), "\r\n") {
		if line == "" || strings.HasPrefix(line, "wifi mac=") {
			continue
		}
		want := "num="
		if row.Protocol == "RID" {
			want = "RID ssid=" + row.Serial + ","
		}
		if !strings.HasPrefix(line, want) || !strings.Contains(line, "serial="+row.Serial+", model="+row.Model+",") ||
			!strings.Contains(line, "drone_GPS=") {
			t.Fatalf("report disagrees with %+v: %q", row, line)
		}
		count++
	}
	if count == 0 {
		t.Fatal("no target in report")
	}
}

func TestDroneProtocolAcrossModelsAndPacketFormats(t *testing.T) {
	for _, model := range config.AnalysisModels() {
		t.Run(model, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Analysis.EmptyPacketProbability = 0
			cfg.PredefinedDrones = []config.PredefinedDrone{{Serial: "B000001S0002", Model: model, Type: "DID"}}
			g := newMockDataGenerator(cfg, 1)
			id := g.DroneSnapshots(3000)[0].ID
			for _, protocol := range []string{"DID", "RID", "DID", "RID"} {
				if found, err := g.SetDroneProtocol(id, protocol); !found || err != nil {
					t.Fatalf("setting %s: found=%v err=%v", protocol, found, err)
				}
				serial := "B000001S0002"
				if protocol == "RID" && strings.HasPrefix(model, "DJI ") {
					serial = "1581" + serial
				}
				checkSnapshot := func(reported bool) DroneSnapshot {
					t.Helper()
					row := g.DroneSnapshots(3000)[0]
					if row.ID != id || row.Model != model || row.Protocol != protocol || row.Serial != serial ||
						row.Position == nil || (row.SampleAt != "") != reported {
						t.Fatalf("want %s %s reported=%v, got %+v", protocol, serial, reported, row)
					}
					return row
				}
				checkSnapshot(false)
				packet := g.GenerateAnalysisData(3000)
				row := checkSnapshot(true)
				checkDroneReport(t, packet, row)
				checkDroneReport(t, g.generateMixedPacket(g.droneList[0], 3000), row)
			}
		})
	}
}

func TestDroneProtocolKeepsFlightAndReportingSchedule(t *testing.T) {
	now := time.Unix(1000, 0)
	g := flightGenerator(&now, 2, true)
	id := g.DroneSnapshots(3000)[1].ID
	speed := 12.0
	if found, err := g.SetDroneFlight(id, 90, &speed, true); !found || err != nil {
		t.Fatalf("flight: found=%v err=%v", found, err)
	}
	if found, err := g.SetDroneReporting(id, reportFixed, 4); !found || err != nil {
		t.Fatalf("fixed rate: found=%v err=%v", found, err)
	}
	reports := NewDroneReports(g)
	g.SampleFlights()
	checkDroneReport(t, reports.Generate(3000), g.DroneSnapshots(3000)[1])
	now = now.Add(100 * time.Millisecond)
	request := map[string]int64{id: 0}
	before := g.FlightTracks(request)[id]
	if found, err := g.SetDroneProtocol(id, " rid "); !found || err != nil {
		t.Fatalf("switch: found=%v err=%v", found, err)
	}
	row := g.DroneSnapshots(3000)[1]
	if row.ID != id || row.Protocol != "RID" || row.SampleAt != "" ||
		!row.Manual || row.Speed == nil || *row.Speed != speed || row.Heading == nil || *row.Heading != 90 ||
		row.ReportMode != reportFixed || row.ReportHz != 4 || len(before) == 0 || !slices.Equal(before, g.FlightTracks(request)[id]) {
		t.Fatalf("switch disrupted flight or reporting: %+v", row)
	}
	if packet := reports.Generate(3000); packet != nil {
		t.Fatalf("switch caused an early report: %s", packet)
	}
	now = now.Add(150 * time.Millisecond)
	packet := reports.Generate(3000)
	after := g.DroneSnapshots(3000)[1]
	if after.Protocol != "RID" || after.SampleAt != now.Format(time.RFC3339Nano) {
		t.Fatalf("expected a new RID report on schedule: %+v", after)
	}
	checkDroneReport(t, packet, after)
	for _, value := range []string{"RID", "AUTO", " ", "unknown"} {
		if found, err := g.SetDroneProtocol(id, value); !found || (err == nil) != (value == "RID") {
			t.Fatalf("%q: found=%v err=%v", value, found, err)
		}
		if !reflect.DeepEqual(after, g.DroneSnapshots(3000)[1]) {
			t.Fatalf("unchanged or invalid selection %q cleared the last report", value)
		}
	}
}

func TestDroneProtocolFollowsRuntimeID(t *testing.T) {
	cfg := config.DefaultConfig()
	target := config.PredefinedDrone{Model: "DJI Mavic 3 Classic", Serial: "1581SAME00000001", Type: "DID"}
	cfg.PredefinedDrones = []config.PredefinedDrone{target, target}
	g, other := newMockDataGenerator(cfg, 3), newMockDataGenerator(cfg, 3)
	rows := g.DroneSnapshots(3000)
	if found, err := g.SetDroneProtocol(rows[1].ID, "RID"); !found || err != nil {
		t.Fatalf("switch: found=%v err=%v", found, err)
	}
	if found, err := other.SetDroneProtocol(rows[1].ID, "RID"); found || err != nil {
		t.Fatal("a different session accepted the target ID")
	}
	g.RefreshRandomDrones()
	if found, err := g.SetDroneProtocol(rows[2].ID, "RID"); found || err != nil {
		t.Fatal("a replaced target still accepts changes")
	}
	got := g.DroneSnapshots(3000)
	if got[1].ID != rows[1].ID || got[1].Protocol != "RID" || got[1].Serial != target.Serial ||
		got[0].Protocol != "DID" || other.DroneSnapshots(3000)[1].Protocol != "DID" || cfg.PredefinedDrones[1] != target {
		t.Fatalf("protocol leaked or was lost on refresh: %+v", got)
	}
}
