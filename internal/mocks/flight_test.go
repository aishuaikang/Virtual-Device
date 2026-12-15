package mocks

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"

	"github.com/brianvoe/gofakeit/v7"
)

func flightGenerator(now *time.Time, count int, secondPreset bool) *mockDataGenerator {
	cfg := config.DefaultConfig()
	cfg.Analysis.EmptyPacketProbability = 0
	cfg.PredefinedDrones = []config.PredefinedDrone{{
		Serial: "SIM-TEST", Model: "DJI Air 2S", Type: "DID",
		DroneGPS: cfg.CenterPoint, PilotGPS: cfg.CenterPoint,
	}}
	if secondPreset {
		cfg.PredefinedDrones = append(cfg.PredefinedDrones, config.PredefinedDrone{Model: "DJI Mini 3 Pro", Type: "DID"})
	}
	g := newMockDataGenerator(cfg, count)
	g.faker = gofakeit.New(1)
	g.now = func() time.Time { return *now }
	return g
}

func TestFlightMotionWithoutReports(t *testing.T) {
	now := time.Unix(1000, 0)
	g := flightGenerator(&now, 1, false)
	drone := g.droneList[0]
	id := drone.runtimeID
	request := map[string]int64{id: 0}
	if len(g.FlightTracks(request)) != 0 || drone.LastGPS != nil || drone.flight.points != nil {
		t.Fatal("reading a new target should not initialize its motion or history")
	}
	g.SampleFlights()
	start := g.FlightTracks(request)[id]
	if len(start) != 1 || start[0].At != now.UnixMilli() || start[0].Lat != g.cfg.CenterPoint.Lat || start[0].Lng != g.cfg.CenterPoint.Lng {
		t.Fatalf("unexpected initial point: %+v", start)
	}
	if cap(drone.flight.points) >= flightLimit {
		t.Fatal("allocated full track for one point")
	}

	step := func(speed float64, manual bool) FlightPoint {
		t.Helper()
		if found, err := g.SetDroneFlight(id, 90, &speed, manual); !found || err != nil {
			t.Fatalf("flight command: found=%v err=%v", found, err)
		}
		cursor := now.UnixMilli()
		now = now.Add(time.Second)
		g.SampleFlights()
		points := g.FlightTracks(map[string]int64{id: cursor})[id]
		if len(points) != 1 || points[0].At != now.UnixMilli() {
			t.Fatalf("unexpected update: %+v", points)
		}
		return points[0]
	}
	east := step(15, true)
	lat, lng := utils.CalculateDestination(start[0].Lat, start[0].Lng, 15, 90)
	if east.Speed != 15 || east.Heading != 90 || east.Lat != lat || east.Lng != lng || drone.DroneGPS != (GPS{Lat: lat, Lng: lng}) {
		t.Fatalf("unexpected simulated motion: %+v", east)
	}
	hover := step(0, true)
	if hover.Lat != east.Lat || hover.Lng != east.Lng || hover.Speed != 0 {
		t.Fatalf("hover changed position: %+v", hover)
	}
	auto := step(0, false)
	if auto.Speed <= 0 || (auto.Lat == hover.Lat && auto.Lng == hover.Lng) || drone.manualHeading {
		t.Fatalf("automatic motion did not resume: %+v", auto)
	}
	if !drone.lastSample.at.IsZero() || g.DroneSnapshots(1)[0].SampleAt != "" {
		t.Fatal("sampling without a recipient fabricated a report")
	}

	if found, err := g.SetDroneReporting(id, reportByModule, 0); !found || err != nil {
		t.Fatal("could not restore module reporting")
	}
	g.GenerateAnalysisData(1)
	sent := drone.lastSample
	if sent.at != now || sent.position != drone.DroneGPS {
		t.Fatalf("report did not use the current simulated position: %+v", sent)
	}
	now = now.Add(time.Second)
	g.SampleFlights()
	if drone.lastSample != sent || drone.DroneGPS == sent.position {
		t.Fatal("motion should continue without changing the last report")
	}
}

func TestFlightTracksUseOnlyRequestedSimulatedPositions(t *testing.T) {
	now := time.Unix(1000, 0)
	g := flightGenerator(&now, 2, true)
	rows := g.DroneSnapshots(1)
	if rows[1].Position == nil || rows[1].Protocol != "DID" {
		t.Fatal("expected DID coordinates for the second target")
	}
	g.SampleFlights()
	id := rows[1].ID
	request := map[string]int64{id: 0, "unknown": 0}
	tracks := g.FlightTracks(request)
	if len(tracks) != 1 || len(tracks[id]) != 1 || len(g.FlightTracks(nil)) != 0 || g.DroneSnapshots(1)[1].Position == nil {
		t.Fatalf("wrong target scope: %+v", tracks)
	}
	point := tracks[id][0]
	if point.Lat != g.droneList[1].DroneGPS.Lat || point.Lng != g.droneList[1].DroneGPS.Lng {
		t.Fatal("track should use the simulated position")
	}
	tracks[id][0].Lat = 999
	now = now.Add(time.Second)
	if got := g.FlightTracks(request)[id]; len(got) != 1 || got[0] != point || g.droneList[1].lastMotionAt.UnixMilli() != point.At {
		t.Fatal("a read changed the history or clock")
	}
	if _, ok := NewJointDirectionGenerator(g, nil, 0, now).(FlightSource); ok {
		t.Fatal("a generator with no simulated motion should not expose tracks")
	}
}

func TestFlightTracksRingAndCursors(t *testing.T) {
	now := time.Unix(1000, 0)
	g := flightGenerator(&now, 1, false)
	drone := g.droneList[0]
	id := drone.runtimeID
	read := func(after int64) []FlightPoint {
		return g.FlightTracks(map[string]int64{id: after})[id]
	}
	for range 951 {
		now = now.Add(time.Second)
		g.SampleFlights()
	}
	points := read(0)
	if len(points) != 301 || cap(drone.flight.points) > 301 {
		t.Fatalf("unbounded history: length=%d storage=%d", len(points), cap(drone.flight.points))
	}
	for i, p := range points {
		if p.At != now.UnixMilli()-int64(300-i)*1000 {
			t.Fatalf("unexpected timestamp at %d: %d", i, p.At)
		}
	}
	if !slices.Equal(read(points[250].At), points[251:]) || len(read(now.UnixMilli())) != 0 || len(read(math.MaxInt64)) != 0 {
		t.Fatal("cursor was not exclusive or points were out of order")
	}
	latest := now
	g.SampleFlights()
	now = now.Add(-time.Second)
	g.SampleFlights()
	if !slices.Equal(points, read(0)) || drone.lastMotionAt != latest {
		t.Fatal("duplicate or backwards time changed history or motion")
	}
	now = latest.Add(5*time.Minute + time.Millisecond)
	if len(read(0)) != 0 {
		t.Fatal("old samples survived a long pause")
	}
	g.SampleFlights()
	if fresh := read(0); len(fresh) != 1 || fresh[0].At != now.UnixMilli() {
		t.Fatalf("stale history after resuming: %+v", fresh)
	}
}

func TestFlightTracksFollowTargetLifetime(t *testing.T) {
	now := time.Unix(1000, 0)
	g := flightGenerator(&now, 2, false)
	persistent, retired := g.droneList[0].runtimeID, g.droneList[1].runtimeID
	g.SampleFlights()
	g.RefreshRandomDrones()
	newID := g.droneList[1].runtimeID
	request := map[string]int64{persistent: 0, retired: 0, newID: 0}
	if tracks := g.FlightTracks(request); len(tracks) != 2 || len(tracks[persistent]) != 1 ||
		len(tracks[retired]) != 0 || len(tracks[newID]) != 1 || tracks[newID][0].At != now.UnixMilli() {
		t.Fatalf("refresh kept old history or lost the preset: %+v", tracks)
	}
	now = now.Add(time.Second)
	g.SampleFlights()
	if tracks := g.FlightTracks(request); len(tracks) != 2 || len(tracks[persistent]) != 2 || len(tracks[newID]) != 2 || len(tracks[retired]) != 0 {
		t.Fatalf("unexpected tracks after replacement: %+v", tracks)
	}
	if tracks := flightGenerator(&now, 2, false).FlightTracks(request); len(tracks) != 0 {
		t.Fatalf("new generator retained old history: %+v", tracks)
	}
}

func TestFlightTracksSkipInvalidCoordinates(t *testing.T) {
	now := time.Unix(1000, 0)
	g := flightGenerator(&now, 1, false)
	drone := g.droneList[0]
	for _, position := range []GPS{
		{Lat: math.NaN()}, {Lng: math.NaN()}, {Lat: math.Inf(1)}, {Lng: math.Inf(-1)},
		{Lat: -90.1}, {Lat: 91}, {Lng: -180.1}, {Lng: 181},
	} {
		drone.DroneGPS = position
		now = now.Add(time.Second)
		g.SampleFlights()
	}
	if len(g.FlightTracks(map[string]int64{drone.runtimeID: 0})) != 0 || drone.LastGPS != nil {
		t.Fatal("invalid coordinates entered the simulation history")
	}
}

func TestFlightTracksConcurrentAccess(t *testing.T) {
	now := time.Unix(1000, 0)
	g := flightGenerator(&now, 2, false)
	var clock atomic.Int64
	clock.Store(now.UnixMilli())
	g.now = func() time.Time { return time.UnixMilli(clock.Load()) }
	id := g.droneList[0].runtimeID
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 400 {
			clock.Add(1000)
			g.SampleFlights()
		}
	})
	wg.Go(func() {
		for range 100 {
			g.GenerateAnalysisData(1)
			g.DroneSnapshots(1)
		}
	})
	wg.Go(func() {
		for range 50 {
			for _, protocol := range []string{"RID", "DID"} {
				if found, err := g.SetDroneProtocol(id, protocol); !found || err != nil {
					t.Errorf("concurrent protocol change: found=%v err=%v", found, err)
					return
				}
			}
		}
	})
	wg.Go(func() {
		for range 10 {
			g.RefreshRandomDrones()
		}
	})
	wg.Go(func() {
		cursor := int64(0)
		for range 400 {
			for _, p := range g.FlightTracks(map[string]int64{id: cursor})[id] {
				if p.At <= cursor {
					t.Error("non-increasing track timestamps")
					return
				}
				cursor = p.At
			}
		}
	})
	wg.Wait()
}
