package mocks

import (
	"math"
	"testing"
	"time"

	"virtual-device-ui/internal/config"
	"virtual-device-ui/internal/utils"
)

func TestRandomStartsAndRefreshUseSceneRadius(t *testing.T) {
	for _, tc := range []struct {
		name   string
		center config.GPS
		radius float64
	}{
		{"default", config.DefaultConfig().CenterPoint, 100},
		{"small equator", config.GPS{Lat: 0, Lng: 0}, 0.5},
		{"date line", config.GPS{Lat: 50, Lng: 179.9999}, 20000},
		{"north pole", config.GPS{Lat: 90, Lng: 160}, 120},
		{"south pole", config.GPS{Lat: -90, Lng: 0}, 870},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.CenterPoint = tc.center
			cfg.MaxDistanceFromCenterPoint = tc.radius
			g := newMockDataGenerator(cfg, 32)
			now := time.Unix(1000, 0)
			g.now = func() time.Time { return now }
			distance := func(p GPS) float64 {
				t.Helper()
				d := utils.CalculateDistance(tc.center.Lat, tc.center.Lng, p.Lat, p.Lng)
				if !validFlightPosition(p) || math.IsNaN(d) || d > tc.radius+1e-5 {
					t.Fatalf("point %+v is %.3f m from center %+v, radius %.3f m", p, d, tc.center, tc.radius)
				}
				return d
			}
			for round := range 3 {
				if round != 0 {
					g.RefreshRandomDrones()
				}
				var near, far bool
				positions := map[GPS]bool{}
				for _, drone := range g.droneList {
					d := distance(drone.DroneGPS)
					near = near || d < 0.25*tc.radius
					far = far || d > 0.75*tc.radius
					positions[drone.DroneGPS] = true
					if drone.PilotGPS != (GPS{}) {
						distance(drone.PilotGPS)
					}
				}
				if !near || !far || len(positions) != len(g.droneList) {
					t.Fatal("generated targets should span the activity area without stacking")
				}
				for range 15 {
					g.SampleFlights()
					for _, drone := range g.droneList {
						distance(drone.DroneGPS)
					}
					now = now.Add(time.Second)
				}
			}
		})
	}
}

func TestSelectedModelsUseSeparateAutomaticStarts(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{Model: "DJI Air 3"}, {Model: "Autel EVO Nano+"}, {Model: "DJI Mini 4 Pro"},
	}
	g := newMockDataGenerator(cfg, len(cfg.PredefinedDrones))
	for i, drone := range g.droneList {
		if !drone.sceneBound || drone.Model != cfg.PredefinedDrones[i].Model {
			t.Fatalf("preset %d lost the aircraft model or automatic start", i)
		}
		for _, previous := range g.droneList[:i] {
			if distanceBetween(previous.DroneGPS, drone.DroneGPS) < 1 {
				t.Fatal("preset starts stacked on top of each other")
			}
		}
	}
}

func TestFixedStartsAndMissingPositions(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{DroneGPS: config.GPS{Lat: 0, Lng: 125}},
		{DroneGPS: config.GPS{Lat: 20, Lng: 0}, PilotGPS: config.GPS{Lat: 20, Lng: 0}},
		{DroneGPS: config.GPS{Lat: math.NaN()}, PilotGPS: config.GPS{Lng: 185}},
		{},
	}
	g := newMockDataGenerator(cfg, 5)
	for range 3 {
		g.RefreshRandomDrones()
		for i, target := range cfg.PredefinedDrones {
			drone := g.droneList[i]
			if i < 2 {
				if drone.DroneGPS != GPS(target.DroneGPS) || drone.PilotGPS != GPS(target.PilotGPS) {
					t.Fatalf("changed fixed or missing position: target=%+v drone=%+v pilot=%+v", target, drone.DroneGPS, drone.PilotGPS)
				}
			} else if p := drone.DroneGPS; !validFlightPosition(p) || utils.CalculateDistance(p.Lat, p.Lng, cfg.CenterPoint.Lat, cfg.CenterPoint.Lng) > cfg.MaxDistanceFromCenterPoint || drone.PilotGPS != (GPS{}) {
				t.Fatalf("did not recover missing or invalid coordinates: drone=%+v pilot=%+v", p, drone.PilotGPS)
			}
		}
	}
}

func TestManualFlightReturnsWithoutAJump(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.CenterPoint = config.GPS{Lat: 0, Lng: 179.99995}
	cfg.MaxDistanceFromCenterPoint = 5
	g := newMockDataGenerator(cfg, 1)
	now := time.Unix(1000, 0)
	g.now = func() time.Time { return now }
	d := g.droneList[0]
	d.protocol = "RID"
	d.PilotGPS = GPS{}
	start := d.DroneGPS
	speed := 25.0
	if found, err := g.SetDroneFlight(d.runtimeID, 90, &speed, true); !found || err != nil {
		t.Fatalf("manual flight: found=%t err=%v", found, err)
	}
	now = now.Add(time.Second)
	g.SampleFlights()
	distance := func(a, b GPS) float64 { return utils.CalculateDistance(a.Lat, a.Lng, b.Lat, b.Lng) }
	if got := distance(start, d.DroneGPS); !validFlightPosition(d.DroneGPS) || math.Abs(got-speed) > 1e-5 || d.DroneGPS.Lng >= 0 {
		t.Fatalf("manual flight across date line: moved %g m from %+v to %+v", got, start, d.DroneGPS)
	}
	if found, err := g.SetDroneFlight(d.runtimeID, 0, nil, false); !found || err != nil {
		t.Fatalf("automatic flight: found=%t err=%v", found, err)
	}
	center := GPS(cfg.CenterPoint)
	for range 6 {
		before := d.DroneGPS
		now = now.Add(time.Second)
		g.SampleFlights()
		if moved := distance(before, d.DroneGPS); !validFlightPosition(d.DroneGPS) || moved > 10.00001 || math.Abs(moved-d.Speed) > 1e-5 || d.PilotGPS != (GPS{}) {
			t.Fatalf("position jumped by %g m at %g m/s, pilot=%+v", moved, d.Speed, d.PilotGPS)
		}
	}
	if distance(center, d.DroneGPS) > cfg.MaxDistanceFromCenterPoint {
		t.Fatal("automatic flight did not return inside the scene radius")
	}
	g.RefreshRandomDrones()
	if g.droneList[0].PilotGPS != (GPS{}) {
		t.Fatal("refresh introduced a previously absent pilot")
	}
}
