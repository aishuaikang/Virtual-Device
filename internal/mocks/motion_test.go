package mocks

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"
)

func TestFlightSpeedSettlesPreviousRateAtCommandTime(t *testing.T) {
	start := time.Unix(1700000000, 0)
	now := start
	g := flightGenerator(&now, 1, false)
	d := g.droneList[0]
	origin := d.DroneGPS
	speed := 10.0
	if found, err := g.SetDroneFlight(d.runtimeID, 90, &speed, true); !found || err != nil {
		t.Fatalf("manual flight: %v", err)
	}
	if _, err := g.SetDroneReporting(d.runtimeID, reportFixed, 5); err != nil {
		t.Fatal(err)
	}
	reports := NewDroneReports(g)
	if reports.Generate(1) == nil {
		t.Fatal("expected initial report")
	}
	changed := g.reportingChanged
	change := func(wallMS int, multiplier int, distance float64) {
		t.Helper()
		now = start.Add(time.Duration(wallMS) * time.Millisecond)
		if err := g.SetFlightSpeed(multiplier); err != nil {
			t.Fatal(err)
		}
		if got := distanceBetween(origin, d.DroneGPS); math.Abs(got-distance) > 1e-5 {
			t.Fatalf("at %d ms: moved %.6f m, want %.6f m", wallMS, got, distance)
		}
		if d.Speed != speed || d.Direction != 90 || g.reportingChanged != changed || d.reportFrequency() != 5 {
			t.Fatal("speed multiplier changed a flight command or report schedule")
		}
	}
	change(100, 2, 1) // initial rate is 1×
	if reports.Generate(1) != nil {
		t.Fatal("flight acceleration sent an early report")
	}
	change(200, 5, 3)
	if reports.Generate(1) == nil || d.lastSample.at != now || d.lastSample.position != d.DroneGPS {
		t.Fatal("real-time report did not use the current simulated position")
	}
	now = start.Add(260 * time.Millisecond)
	for _, rate := range []int{-1, 0, 3, 9, 11} {
		if err := g.SetFlightSpeed(rate); err == nil {
			t.Fatalf("accepted %d×", rate)
		}
	}
	change(340, 10, 10)
	change(340, 10, 10)
	change(540, 1, 30)
	change(1540, 1, 40)
	if !d.lastSample.at.Equal(start.Add(200 * time.Millisecond)) {
		t.Fatal("changing speed fabricated another report")
	}
	points := g.FlightTracks(map[string]int64{d.runtimeID: start.UnixMilli()})[d.runtimeID]
	if len(points) != 4 {
		t.Fatalf("got %d points at a fractional rate boundary", len(points))
	}
	for i, ms := range []int64{340, 440, 540, 1540} {
		p := points[i]
		want := destination(origin, 10*float64(i+1), 90)
		if p.At != start.UnixMilli()+ms || p.SimulatedAt != start.UnixMilli()+int64(i+1)*1000 ||
			p.Lat != want.Lat || p.Lng != want.Lng {
			t.Errorf("point %d: %+v, want %+v at +%d ms", i, p, want, ms)
		}
	}
}

func TestAcceleratedOrbitMatchesRealTimeDespiteIntermediateReports(t *testing.T) {
	start := time.Unix(1700000000, 123456789)
	slowNow, fastNow := start, start
	slow, fast := flightGenerator(&slowNow, 1, false), flightGenerator(&fastNow, 1, false)
	slow.SampleFlights()
	if err := fast.SetFlightSpeed(10); err != nil {
		t.Fatal(err)
	}
	for range 36 {
		for range 10 {
			slowNow = slowNow.Add(time.Second)
			slow.SampleFlights()
		}
		fastNow = fastNow.Add(337 * time.Millisecond)
		fast.GenerateAnalysisData(1)
		fastNow = fastNow.Add(663 * time.Millisecond)
		fast.SampleFlights()
		fast.GenerateAnalysisData(1)
		if fast.droneList[0].lastSample.position != slow.droneList[0].DroneGPS {
			t.Fatal("wire position diverged from the sampled trajectory")
		}
	}
	read := func(g *mockDataGenerator, after int64) []FlightPoint {
		id := g.droneList[0].runtimeID
		return g.FlightTracks(map[string]int64{id: after})[id]
	}
	a, b := read(slow, 0), read(fast, 0)
	if len(a) != flightLimit || len(b) != flightLimit || cap(fast.droneList[0].flight.points) > flightLimit {
		t.Fatalf("history size at 1× and 10×: %d, %d", len(a), len(b))
	}
	for i, p := range b {
		if p.At != start.UnixMilli()+int64(60+i)*100 || p.SimulatedAt != start.UnixMilli()+int64(60+i)*1000 {
			t.Fatalf("point %d has incorrect timestamps: %+v", i, p)
		}
		p.At = a[i].At
		if p != a[i] {
			t.Fatalf("trajectory depends on polling cadence at %d: %+v vs %+v", i, p, a[i])
		}
	}
	if delta := read(fast, b[290].At); len(delta) != 10 || delta[0] != b[291] {
		t.Fatal("a 10× cursor lost points or resent the cursor")
	}
	fastNow = fastNow.Add(30*time.Second + time.Millisecond)
	if len(read(fast, 0)) != 0 {
		t.Fatal("the history retained more than five simulated minutes")
	}
}

func TestGeneratedFlightRoutesAreSeparateAndSmooth(t *testing.T) {
	for _, tc := range []struct {
		name   string
		center config.GPS
		radius float64
		count  int
	}{
		{"single", config.GPS{Lat: 31, Lng: 120}, 100, 1},
		{"default", config.GPS{Lat: 31, Lng: 120}, 100, 3},
		{"equator", config.GPS{}, 0.5, 32},
		{"date line", config.GPS{Lat: -23, Lng: 179.9999}, 20000, 32},
		{"north pole", config.GPS{Lat: 90, Lng: -40}, 120, 12},
		{"south pole", config.GPS{Lat: -90, Lng: 60}, 350, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.CenterPoint, cfg.MaxDistanceFromCenterPoint = tc.center, tc.radius
			// An unspecified preset stays in its slot across random batch refreshes.
			cfg.PredefinedDrones = []config.PredefinedDrone{{Serial: "PERSISTENT"}}
			g := newMockDataGenerator(cfg, tc.count)
			now := time.Unix(1700000000, 0)
			g.now = func() time.Time { return now }
			if err := g.SetFlightSpeed(10); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				g.RefreshRandomDrones()
				g.SampleFlights()
				for i, d := range g.droneList {
					r := d.motion.route
					for _, other := range g.droneList[:i] {
						o := other.motion.route
						if distanceBetween(o.origin, r.origin) <= r.major+o.major {
							t.Fatalf("slot %d intersects another route", i)
						}
					}
				}
				for range 12 {
					now = now.Add(time.Second)
					g.SampleFlights()
				}
				for _, d := range g.droneList {
					points := g.FlightTracks(map[string]int64{d.runtimeID: now.Add(-12 * time.Second).UnixMilli()})[d.runtimeID]
					if len(points) != 120 {
						t.Fatalf("lost accelerated samples: %d", len(points))
					}
					for i, p := range points {
						pos := GPS{Lat: p.Lat, Lng: p.Lng}
						if !validFlightPosition(pos) || distanceBetween(pos, GPS(tc.center)) > tc.radius+1e-5 ||
							distanceBetween(pos, d.motion.route.origin) > d.motion.route.major+1e-5 ||
							p.Speed <= 0 || p.Speed > 10 || math.IsNaN(p.Heading) {
							t.Fatalf("out-of-bounds position or speed: %+v", p)
						}
						if i == 0 {
							continue
						}
						last := points[i-1]
						travel := distanceBetween(pos, GPS{Lat: last.Lat, Lng: last.Lng})
						if math.Abs(travel-p.Speed) > 1e-5 {
							t.Fatalf("step moved %.8f m at %.8f m/s", travel, p.Speed)
						}
						if math.Abs(tc.center.Lat) < 89 && utils.AngleDifference(last.Heading, p.Heading) > 7.1 {
							t.Fatalf("abrupt turn: %.3f° to %.3f°", last.Heading, p.Heading)
						}
					}
				}
			}
		})
	}
}

func TestFlightRateConcurrentWithSamplingAndReports(t *testing.T) {
	now := time.Unix(1700000000, 0)
	g := flightGenerator(&now, 2, false)
	var wall atomic.Int64
	wall.Store(now.UnixMilli())
	g.now = func() time.Time { return time.UnixMilli(wall.Load()) }
	request := map[string]int64{g.droneList[0].runtimeID: 0}
	var group sync.WaitGroup
	group.Go(func() {
		for i := range 160 {
			wall.Add(25)
			if err := g.SetFlightSpeed([]int{1, 2, 5, 10}[i%4]); err != nil {
				t.Error(err)
			}
		}
	})
	group.Go(func() {
		for range 100 {
			g.SampleFlights()
			g.FlightTracks(request)
		}
	})
	group.Go(func() {
		for range 120 {
			g.GenerateAnalysisData(1)
			g.DroneSnapshots(1)
		}
	})
	group.Wait()
	points := g.FlightTracks(request)[g.droneList[0].runtimeID]
	if len(points) < 2 {
		t.Fatal("concurrent sampling produced no motion")
	}
	for i := 1; i < len(points); i++ {
		if points[i].At <= points[i-1].At || points[i].SimulatedAt-points[i-1].SimulatedAt != 1000 {
			t.Fatalf("unordered samples: %+v", points)
		}
	}
}

func TestFlightHistoryLongScanAndReplacement(t *testing.T) {
	start := time.Unix(1700000000, 0)
	now := start
	g := flightGenerator(&now, 2, false)
	g.cfg.MaxPushSpeed = 60000
	if err := g.SetFlightSpeed(10); err != nil {
		t.Fatal(err)
	}
	now = now.Add(40*time.Second + 50*time.Millisecond)
	g.SampleFlights()
	id := g.droneList[0].runtimeID
	points := g.FlightTracks(map[string]int64{id: 0})[id]
	if len(points) != 300 || points[0].SimulatedAt != start.UnixMilli()+101000 ||
		points[len(points)-1].At != start.UnixMilli()+40000 || g.droneList[0].motion.routeTime != 400500*time.Millisecond {
		t.Fatalf("unexpected history or motion after a slow scan: %d samples, elapsed %v", len(points), g.droneList[0].motion.routeTime)
	}
	g.RefreshRandomDrones()
	g.SampleFlights()
	id = g.droneList[1].runtimeID
	fresh := g.FlightTracks(map[string]int64{id: 0})[id]
	if len(fresh) != 1 || fresh[0].At != now.UnixMilli() || fresh[0].SimulatedAt != start.UnixMilli()+400500 {
		t.Fatalf("replacement did not join the running clock: %+v", fresh)
	}
}

func TestFlightRateCannotRewindAnEmittedPosition(t *testing.T) {
	start := time.Unix(1700000000, 0)
	now := start
	g := flightGenerator(&now, 1, false)
	g.SampleFlights()
	now = start.Add(time.Second)
	if err := g.SetFlightSpeed(5); err != nil {
		t.Fatal(err)
	}
	now = start.Add(750 * time.Millisecond)
	if err := g.SetFlightSpeed(10); err != nil {
		t.Fatal(err)
	}
	now = start.Add(1100 * time.Millisecond)
	g.SampleFlights()
	if got := g.droneList[0].motion.routeTime; got != 2*time.Second {
		t.Fatalf("clock correction retroactively changed the route to %v", got)
	}
}

func TestFlightTurnLimitAppliesPerSimulatedSecond(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.MaxDirectionChange = 0.5
	g := newMockDataGenerator(cfg, 1)
	now := time.Unix(1700000000, 0)
	g.now = func() time.Time { return now }
	if err := g.SetFlightSpeed(10); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Second)
	g.SampleFlights()
	id := g.droneList[0].runtimeID
	points := g.FlightTracks(map[string]int64{id: 0})[id]
	if len(points) != 101 {
		t.Fatalf("got %d samples", len(points))
	}
	for i := 1; i < len(points); i++ {
		if delta := utils.AngleDifference(points[i-1].Heading, points[i].Heading); delta > cfg.MaxDirectionChange+1e-4 {
			t.Fatalf("turn %.6f° exceeds configured limit %.6f°", delta, cfg.MaxDirectionChange)
		}
	}
}
